package circuitbreaker

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"gorm.io/gorm"
)

const PluginName = "circuitbreaker"

const (
	StateClosed   = "closed"
	StateOpen     = "open"
	StateHalfOpen = "half_open"

	rulesRefreshInterval = 2 * time.Second
	persistInterval      = 2 * time.Second
)

type Config struct{}

type TransitionFunc func(info TransitionInfo)

type TransitionInfo struct {
	RuleID   uint
	Name     string
	Provider string
	Model    string
	From     string
	To       string
	Reason   string
	Error    string
	At       time.Time
}

type ruleSnapshot struct {
	id          uint
	name        string
	provider    string
	model       string
	failure     int
	success     int
	timeout     time.Duration
	halfOpenMax int
	window      time.Duration
	autoRecover bool
}

func (r *ruleSnapshot) matches(provider, model string) bool {
	if r.provider != "" && r.provider != provider {
		return false
	}
	if r.model != "" {
		return r.model == model || r.model == "*"
	}
	return true
}

func (r *ruleSnapshot) specificity() int {
	s := 0
	if r.provider != "" {
		s += 1000
	}
	if r.model != "" && r.model != "*" {
		s += 10000 + len(r.model)
	}
	return s
}

type runtimeState struct {
	state            string
	consecutiveFails int
	consecutiveOK    int
	halfOpenActive   int
	windowStart      time.Time
	windowFails      int
	openedAt         time.Time
	retryAfter       time.Time
	lastFailure      time.Time
	lastSuccess      time.Time
	lastError        string
	totalRequests    int64
	totalFailures    int64
	totalRejected    int64
	updatedAt        time.Time
	dirty            bool
}

type CircuitBreakerPlugin struct {
	store        configstore.ConfigStore
	db           *gorm.DB
	logger       schemas.Logger
	eventBroad   schemas.EventBroadcaster
	handlerMu    sync.RWMutex
	onTransition TransitionFunc

	rulesMu sync.RWMutex
	rules   []ruleSnapshot
	ruleIDs map[uint]ruleSnapshot

	statesMu sync.Mutex
	states   map[uint]*runtimeState

	stopCh chan struct{}
	once   sync.Once

	now func() time.Time
}

var active atomic.Pointer[CircuitBreakerPlugin]

func Active() *CircuitBreakerPlugin { return active.Load() }

func Init(ctx context.Context, _ *Config, logger schemas.Logger, store configstore.ConfigStore, broadcaster schemas.EventBroadcaster) (*CircuitBreakerPlugin, error) {
	if logger == nil {
		return nil, fmt.Errorf("logger cannot be nil")
	}
	p := &CircuitBreakerPlugin{
		store:      store,
		logger:     logger,
		eventBroad: broadcaster,
		rules:      []ruleSnapshot{},
		ruleIDs:    map[uint]ruleSnapshot{},
		states:     make(map[uint]*runtimeState),
		stopCh:     make(chan struct{}),
		now:        func() time.Time { return time.Now().UTC() },
	}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		p.db = rdb.DB()
	}
	if p.db != nil {
		p.refreshRules(ctx)
		go p.backgroundSync(ctx)
	}
	active.Store(p)
	return p, nil
}

func (p *CircuitBreakerPlugin) SetTransitionHandler(fn TransitionFunc) {
	p.handlerMu.Lock()
	p.onTransition = fn
	p.handlerMu.Unlock()
}

func (p *CircuitBreakerPlugin) GetName() string { return PluginName }

func (p *CircuitBreakerPlugin) Cleanup() error {
	p.once.Do(func() { close(p.stopCh) })
	active.CompareAndSwap(p, nil)
	return nil
}

func (p *CircuitBreakerPlugin) backgroundSync(ctx context.Context) {
	rulesTicker := time.NewTicker(rulesRefreshInterval)
	persistTicker := time.NewTicker(persistInterval)
	defer rulesTicker.Stop()
	defer persistTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.stopCh:
			return
		case <-rulesTicker.C:
			p.refreshRules(ctx)
		case <-persistTicker.C:
			p.persistDirty(ctx)
		}
	}
}

// ReloadRules forces an immediate reload of rules from the database.
func (p *CircuitBreakerPlugin) ReloadRules() {
	p.refreshRules(context.Background())
}

func (p *CircuitBreakerPlugin) refreshRules(ctx context.Context) {
	if p.db == nil {
		return
	}
	dbCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var rules []tables.TableCircuitBreakerRule
	if err := p.db.WithContext(dbCtx).Where("enabled = ?", true).Order("id asc").Find(&rules).Error; err != nil {
		p.logger.Debug("circuit breaker: failed to load rules: %v", err)
		return
	}
	snap := make([]ruleSnapshot, 0, len(rules))
	ruleIDs := make(map[uint]ruleSnapshot, len(rules))
	var existing []tables.TableCircuitBreakerState
	p.db.WithContext(dbCtx).Find(&existing)
	dbStates := make(map[uint]*tables.TableCircuitBreakerState, len(existing))
	for i := range existing {
		dbStates[existing[i].RuleID] = &existing[i]
	}
	p.statesMu.Lock()
	for k := range p.states {
		found := false
		for _, r := range rules {
			if r.ID == k {
				found = true
				break
			}
		}
		if !found {
			delete(p.states, k)
		}
	}
	for _, r := range rules {
		rs := ruleSnapshot{
			id:          r.ID,
			name:        r.Name,
			provider:    r.Provider,
			model:       r.Model,
			failure:     clamp(r.FailureThreshold, 5),
			success:     clamp(r.SuccessThreshold, 2),
			timeout:     time.Duration(clamp(r.TimeoutSeconds, 30)) * time.Second,
			halfOpenMax: clamp(r.HalfOpenMaxRequests, 1),
			window:      time.Duration(clamp(r.WindowSeconds, 60)) * time.Second,
			autoRecover: r.AutoRecover,
		}
		snap = append(snap, rs)
		ruleIDs[r.ID] = rs
		st, ok := p.states[r.ID]
		if !ok {
			if row, has := dbStates[r.ID]; has {
				st = stateFromRow(row)
				if rs.autoRecover && st.state == StateOpen && st.retryAfter.IsZero() && !st.openedAt.IsZero() {
					st.retryAfter = st.openedAt.Add(rs.timeout)
				}
			} else {
				st = &runtimeState{state: StateClosed, updatedAt: p.now()}
			}
			p.states[r.ID] = st
		}
		if st.state == StateOpen && !rs.autoRecover {
			st.retryAfter = time.Time{}
		}
	}
	p.statesMu.Unlock()

	p.rulesMu.Lock()
	p.rules = snap
	p.ruleIDs = ruleIDs
	p.rulesMu.Unlock()
}

func clamp(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

func (p *CircuitBreakerPlugin) persistDirty(ctx context.Context) {
	if p.db == nil {
		return
	}
	type snap struct {
		rule ruleSnapshot
		st   runtimeState
	}
	var pending []snap
	p.rulesMu.RLock()
	ruleMap := p.ruleIDs
	p.rulesMu.RUnlock()
	p.statesMu.Lock()
	for id, st := range p.states {
		if !st.dirty {
			continue
		}
		rule, ok := ruleMap[id]
		if !ok {
			continue
		}
		st.dirty = false
		pending = append(pending, snap{rule: rule, st: *st})
	}
	p.statesMu.Unlock()
	for _, item := range pending {
		p.persistState(ctx, item.rule, &item.st)
	}
}

func (p *CircuitBreakerPlugin) persistState(ctx context.Context, rule ruleSnapshot, st *runtimeState) {
	dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	row := tables.TableCircuitBreakerState{
		RuleID:           rule.id,
		Provider:         rule.provider,
		Model:            rule.model,
		State:            st.state,
		FailureCount:     st.consecutiveFails,
		SuccessCount:     st.consecutiveOK,
		ConsecutiveFails: st.consecutiveFails,
		LastFailureAt:    nullableTime(st.lastFailure),
		LastSuccessAt:    nullableTime(st.lastSuccess),
		LastError:        st.lastError,
		TotalRequests:    st.totalRequests,
		TotalFailures:    st.totalFailures,
		TotalRejected:    st.totalRejected,
		UpdatedAt:        p.now(),
	}
	if !st.openedAt.IsZero() {
		row.OpenedAt = nullableTime(st.openedAt)
		row.TrippedAt = nullableTime(st.openedAt)
	}
	if !st.retryAfter.IsZero() {
		row.RetryAfter = nullableTime(st.retryAfter)
	}
	var existing tables.TableCircuitBreakerState
	err := p.db.WithContext(dbCtx).Where("rule_id = ?", rule.id).First(&existing).Error
	if err == nil {
		row.ID = existing.ID
		row.CreatedAt = existing.CreatedAt
		if err := p.db.WithContext(dbCtx).Save(&row).Error; err != nil {
			p.logger.Debug("circuit breaker: persist state failed: %v", err)
		}
		return
	}
	if err := p.db.WithContext(dbCtx).Create(&row).Error; err != nil {
		p.logger.Debug("circuit breaker: persist state failed: %v", err)
	}
}

func stateFromRow(row *tables.TableCircuitBreakerState) *runtimeState {
	st := &runtimeState{
		state:            row.State,
		consecutiveFails: row.ConsecutiveFails,
		consecutiveOK:    row.SuccessCount,
		lastError:        row.LastError,
		totalRequests:    row.TotalRequests,
		totalFailures:    row.TotalFailures,
		totalRejected:    row.TotalRejected,
		updatedAt:        row.UpdatedAt,
	}
	if st.state == "" {
		st.state = StateClosed
	}
	if row.LastFailureAt != nil {
		st.lastFailure = *row.LastFailureAt
	}
	if row.LastSuccessAt != nil {
		st.lastSuccess = *row.LastSuccessAt
	}
	if row.OpenedAt != nil {
		st.openedAt = *row.OpenedAt
	}
	if row.RetryAfter != nil {
		st.retryAfter = *row.RetryAfter
	}
	return st
}

func nullableTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (p *CircuitBreakerPlugin) matchingRule(provider, model string) (ruleSnapshot, bool) {
	p.rulesMu.RLock()
	defer p.rulesMu.RUnlock()
	var best ruleSnapshot
	found := false
	bestSpec := -1
	for _, r := range p.rules {
		if r.matches(provider, model) {
			if s := r.specificity(); s > bestSpec {
				best, bestSpec, found = r, s, true
			}
		}
	}
	return best, found
}

func (p *CircuitBreakerPlugin) PreRequestHook(_ *schemas.BifrostContext, _ *schemas.BifrostRequest) error {
	return nil
}

func (p *CircuitBreakerPlugin) PreLLMHook(ctx *schemas.BifrostContext, req *schemas.BifrostRequest) (*schemas.BifrostRequest, *schemas.LLMPluginShortCircuit, error) {
	if req == nil || ctx == nil {
		return req, nil, nil
	}
	provider, model, _ := req.GetRequestFields()
	if provider == "" || model == "" {
		return req, nil, nil
	}
	rule, ok := p.matchingRule(string(provider), model)
	if !ok {
		return req, nil, nil
	}
	now := p.now()

	p.statesMu.Lock()
	st, exists := p.states[rule.id]
	if !exists {
		st = &runtimeState{state: StateClosed, updatedAt: now}
		p.states[rule.id] = st
	}
	if st.state == StateOpen && rule.autoRecover && !st.retryAfter.IsZero() && !now.Before(st.retryAfter) {
		p.transitionLocked(rule, st, StateHalfOpen, "timeout elapsed", "")
	}
	st.totalRequests++
	st.updatedAt = now
	st.dirty = true
	reject := false
	switch st.state {
	case StateOpen:
		st.totalRejected++
		reject = true
	case StateHalfOpen:
		if st.halfOpenActive >= rule.halfOpenMax {
			st.totalRejected++
			reject = true
		} else {
			st.halfOpenActive++
		}
	}
	retryAfter := st.retryAfter
	p.statesMu.Unlock()

	if !reject {
		ctx.SetValue(attemptKey, circuitAttempt{ruleID: rule.id})
		return req, nil, nil
	}

	status := 503
	msg := fmt.Sprintf("circuit breaker open for %s/%s: request rejected", provider, model)
	if !retryAfter.IsZero() {
		msg = fmt.Sprintf("circuit breaker open for %s/%s: retry after %s", provider, model, retryAfter.Format(time.RFC3339))
	}
	sc := &schemas.LLMPluginShortCircuit{
		Error: &schemas.BifrostError{
			IsBifrostError: true,
			StatusCode:     &status,
			AllowFallbacks: schemas.Ptr(true),
			Type:           schemas.Ptr("circuit_breaker_error"),
			Error: &schemas.ErrorField{
				Message: msg,
				Code:    schemas.Ptr("circuit_breaker_open"),
			},
		},
	}
	return req, sc, nil
}

func (p *CircuitBreakerPlugin) PostLLMHook(ctx *schemas.BifrostContext, resp *schemas.BifrostResponse, bifrostErr *schemas.BifrostError) (*schemas.BifrostResponse, *schemas.BifrostError, error) {
	if ctx == nil {
		return resp, bifrostErr, nil
	}
	att, ok := ctx.Value(attemptKey).(circuitAttempt)
	if !ok {
		return resp, bifrostErr, nil
	}
	if bifrostErr == nil && ctx.Value(schemas.BifrostContextKeyStreamStartTime) != nil {
		if end, _ := ctx.Value(schemas.BifrostContextKeyStreamEndIndicator).(bool); !end {
			return resp, bifrostErr, nil
		}
	}
	if bifrostErr != nil && bifrostErr.Error != nil && bifrostErr.Error.Code != nil && *bifrostErr.Error.Code == "circuit_breaker_open" {
		ctx.SetValue(attemptKey, nil)
		return resp, bifrostErr, nil
	}
	ctx.SetValue(attemptKey, nil)
	p.record(att.ruleID, bifrostErr)
	return resp, bifrostErr, nil
}

type circuitAttempt struct {
	ruleID uint
}

type attemptCtxKey string

const attemptKey attemptCtxKey = "cb-attempt"

func (p *CircuitBreakerPlugin) record(ruleID uint, bifrostErr *schemas.BifrostError) {
	p.rulesMu.RLock()
	rule, ok := p.ruleIDs[ruleID]
	p.rulesMu.RUnlock()
	if !ok {
		return
	}
	now := p.now()
	key := rule.id
	p.statesMu.Lock()
	st, exists := p.states[key]
	if !exists {
		st = &runtimeState{state: StateClosed, updatedAt: now}
		p.states[key] = st
	}
	st.updatedAt = now
	st.dirty = true
	if bifrostErr != nil {
		st.lastFailure = now
		st.lastError = errorMessage(bifrostErr)
		st.totalFailures++
		st.consecutiveOK = 0
		switch st.state {
		case StateClosed:
			if st.windowStart.IsZero() || now.Sub(st.windowStart) > rule.window {
				st.windowStart = now
				st.windowFails = 0
			}
			st.windowFails++
			st.consecutiveFails++
			if st.windowFails >= rule.failure {
				p.transitionLocked(rule, st, StateOpen, fmt.Sprintf("failure threshold reached (%d/%d failures in window)", st.windowFails, rule.failure), errorMessage(bifrostErr))
			}
		case StateHalfOpen:
			if st.halfOpenActive > 0 {
				st.halfOpenActive--
			}
			p.transitionLocked(rule, st, StateOpen, "half-open probe failed", errorMessage(bifrostErr))
		}
		p.statesMu.Unlock()
		return
	}
	st.lastSuccess = now
	st.lastError = ""
	switch st.state {
	case StateClosed:
		st.consecutiveFails = 0
		st.consecutiveOK++
	case StateHalfOpen:
		if st.halfOpenActive > 0 {
			st.halfOpenActive--
		}
		st.consecutiveOK++
		if st.consecutiveOK >= rule.success {
			p.transitionLocked(rule, st, StateClosed, fmt.Sprintf("recovered after %d successful probes", st.consecutiveOK), "")
		}
	}
	p.statesMu.Unlock()
}

func errorMessage(err *schemas.BifrostError) string {
	if err == nil || err.Error == nil {
		return ""
	}
	return err.Error.Message
}

func (p *CircuitBreakerPlugin) transitionLocked(rule ruleSnapshot, st *runtimeState, to, reason, errMsg string) {
	from := st.state
	if from == to {
		return
	}
	now := p.now()
	st.state = to
	st.updatedAt = now
	st.dirty = true
	switch to {
	case StateOpen:
		st.openedAt = now
		st.consecutiveFails = 0
		st.windowFails = 0
		st.windowStart = time.Time{}
		st.consecutiveOK = 0
		st.halfOpenActive = 0
		if rule.autoRecover {
			st.retryAfter = now.Add(rule.timeout)
		} else {
			st.retryAfter = time.Time{}
		}
	case StateHalfOpen:
		st.consecutiveFails = 0
		st.consecutiveOK = 0
		st.halfOpenActive = 0
	case StateClosed:
		st.consecutiveFails = 0
		st.windowFails = 0
		st.windowStart = time.Time{}
		st.retryAfter = time.Time{}
		st.consecutiveOK = 0
		st.halfOpenActive = 0
	}
	event := tables.TableCircuitBreakerEvent{
		RuleID:       rule.id,
		Provider:     rule.provider,
		Model:        rule.model,
		FromState:    from,
		ToState:      to,
		Reason:       reason,
		ErrorMessage: errMsg,
		Timestamp:    now,
	}
	if p.db != nil {
		ev := event
		go func() {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := p.db.WithContext(c).Create(&ev).Error; err != nil {
				p.logger.Debug("circuit breaker: failed to persist event: %v", err)
			}
		}()
	}
	if p.eventBroad != nil {
		p.eventBroad("circuit_breaker", event)
	}
	p.handlerMu.RLock()
	cb := p.onTransition
	p.handlerMu.RUnlock()
	if cb != nil {
		info := TransitionInfo{
			RuleID:   rule.id,
			Name:     rule.name,
			Provider: rule.provider,
			Model:    rule.model,
			From:     from,
			To:       to,
			Reason:   reason,
			Error:    errMsg,
			At:       now,
		}
		go cb(info)
	}
}

func (p *CircuitBreakerPlugin) ResetRule(ruleID uint) error {
	p.statesMu.Lock()
	st := p.states[ruleID]
	rule, ok := p.ruleIDs[ruleID]
	if st != nil {
		st.state = StateClosed
		st.consecutiveFails = 0
		st.consecutiveOK = 0
		st.halfOpenActive = 0
		st.windowFails = 0
		st.windowStart = time.Time{}
		st.openedAt = time.Time{}
		st.retryAfter = time.Time{}
		st.updatedAt = p.now()
		st.dirty = true
		if ok {
			p.transitionLocked(rule, st, StateClosed, "manually reset", "")
		}
	}
	p.statesMu.Unlock()
	if st == nil {
		return nil
	}
	if p.db != nil && ok {
		snapshot := *st
		p.persistState(context.Background(), rule, &snapshot)
	}
	return nil
}

func (p *CircuitBreakerPlugin) StateForRule(ruleID uint) (state string, openedAt, retryAfter time.Time, opens int) {
	p.statesMu.Lock()
	defer p.statesMu.Unlock()
	st := p.states[ruleID]
	if st == nil {
		return StateClosed, time.Time{}, time.Time{}, 0
	}
	return st.state, st.openedAt, st.retryAfter, 0
}
