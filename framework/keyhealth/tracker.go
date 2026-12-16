package keyhealth

import (
	"context"
	"sync"
	"time"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
)

const (
	StateHealthy   = "healthy"
	StateDegraded  = "degraded"
	StateCooling   = "cooling_down"
	StateDisabled  = "disabled"
)

type cooldownPolicy struct {
	base    time.Duration
	backoff bool
	cap     time.Duration
}

var cooldownPolicies = map[schemas.FailureClass]cooldownPolicy{
	schemas.FailureClassCredential:    {base: 30 * time.Minute, backoff: false, cap: 30 * time.Minute},
	schemas.FailureClassQuota:         {base: 30 * time.Minute, backoff: false, cap: 30 * time.Minute},
	schemas.FailureClassRateLimit:     {base: 60 * time.Second, backoff: true, cap: 15 * time.Minute},
	schemas.FailureClassModelAccess:   {base: 5 * time.Minute, backoff: false, cap: 5 * time.Minute},
	schemas.FailureClassModelGone:     {base: 10 * time.Minute, backoff: false, cap: 10 * time.Minute},
	schemas.FailureClassRegionBlocked: {base: 10 * time.Minute, backoff: false, cap: 10 * time.Minute},
}

type entry struct {
	provider            string
	state               string
	failureClass        schemas.FailureClass
	lastError           string
	consecutiveFailures int
	cooldownUntil       time.Time
	lastFailureAt       time.Time
	lastSuccessAt       time.Time
}

type Tracker struct {
	mu      sync.RWMutex
	entries map[string]*entry
	store   configstore.ConfigStore
	logger  schemas.Logger
	now     func() time.Time
}

func NewTracker(store configstore.ConfigStore, logger schemas.Logger) *Tracker {
	t := &Tracker{
		entries: make(map[string]*entry),
		store:   store,
		logger:  logger,
		now:     time.Now,
	}
	t.load()
	return t
}

func (t *Tracker) load() {
	if t.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var rows []tables.TableKeyHealth
	if err := t.store.DB().WithContext(ctx).Find(&rows).Error; err != nil {
		if t.logger != nil {
			t.logger.Warn("[keyhealth] failed to load key_health: %v", err)
		}
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range rows {
		e := &entry{
			provider:            r.Provider,
			state:               r.State,
			failureClass:        schemas.FailureClass(r.FailureClass),
			lastError:           r.LastError,
			consecutiveFailures: r.ConsecutiveFailures,
			lastFailureAt:       derefTime(r.LastFailureAt),
			lastSuccessAt:       derefTime(r.LastSuccessAt),
		}
		if r.CooldownUntil != nil {
			e.cooldownUntil = *r.CooldownUntil
		}
		t.entries[r.KeyID] = e
	}
}

func (t *Tracker) RecordFailure(keyID, provider string, class schemas.FailureClass, errMsg string) {
	if keyID == "" {
		return
	}
	now := t.now()
	t.mu.Lock()
	e := t.entries[keyID]
	if e == nil {
		e = &entry{provider: provider, state: StateHealthy}
		t.entries[keyID] = e
	}
	e.provider = provider
	e.consecutiveFailures++
	e.lastFailureAt = now
	e.failureClass = class
	e.lastError = errMsg

	if pol, ok := cooldownPolicies[class]; ok {
		d := pol.base
		if pol.backoff && e.consecutiveFailures > 1 {
			mult := 1 << uint(min(e.consecutiveFailures-1, 10))
			d = pol.base * time.Duration(mult)
		}
		if d > pol.cap {
			d = pol.cap
		}
		e.cooldownUntil = now.Add(d)
		e.state = StateCooling
	} else {
		e.state = StateDegraded
	}
	snap := *e
	t.mu.Unlock()

	t.persist(keyID, snap)
}

func (t *Tracker) RecordSuccess(keyID string) {
	if keyID == "" {
		return
	}
	now := t.now()
	t.mu.Lock()
	e := t.entries[keyID]
	if e == nil {
		e = &entry{state: StateHealthy}
		t.entries[keyID] = e
	}
	e.state = StateHealthy
	e.consecutiveFailures = 0
	e.failureClass = ""
	e.lastError = ""
	e.cooldownUntil = time.Time{}
	e.lastSuccessAt = now
	snap := *e
	t.mu.Unlock()

	t.persist(keyID, snap)
}

func (t *Tracker) Reset(keyID string) {
	t.mu.Lock()
	delete(t.entries, keyID)
	t.mu.Unlock()
	if t.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := t.store.DB().WithContext(ctx).Where("key_id = ?", keyID).Delete(&tables.TableKeyHealth{}).Error; err != nil {
			if t.logger != nil {
				t.logger.Warn("[keyhealth] failed to delete key_health %s: %v", keyID, err)
			}
		}
	}
}

func (t *Tracker) IsCoolingDown(keyID string) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	e := t.entries[keyID]
	if e == nil {
		return false
	}
	return t.now().Before(e.cooldownUntil)
}

// Filter implements schemas.KeyPoolFilter. It drops keys currently cooling down,
// but never empties the pool: if every candidate is cooling down it returns the
// original set, so a single-key provider is not starved by its own cooldown.
func (t *Tracker) Filter(_ *schemas.BifrostContext, _ schemas.ModelProvider, _ string, keys []schemas.Key) ([]schemas.Key, error) {
	now := t.now()
	t.mu.RLock()
	defer t.mu.RUnlock()
	healthy := make([]schemas.Key, 0, len(keys))
	for _, k := range keys {
		e := t.entries[k.ID]
		if e != nil && now.Before(e.cooldownUntil) {
			continue
		}
		healthy = append(healthy, k)
	}
	if len(healthy) == 0 {
		return keys, nil
	}
	return healthy, nil
}

func (t *Tracker) Snapshot() []tables.TableKeyHealth {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]tables.TableKeyHealth, 0, len(t.entries))
	for id, e := range t.entries {
		out = append(out, t.toRow(id, e))
	}
	return out
}

func (t *Tracker) SnapshotForKey(keyID string) (tables.TableKeyHealth, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	e := t.entries[keyID]
	if e == nil {
		return tables.TableKeyHealth{}, false
	}
	return t.toRow(keyID, e), true
}

func (t *Tracker) toRow(id string, e *entry) tables.TableKeyHealth {
	row := tables.TableKeyHealth{
		KeyID:               id,
		Provider:            e.provider,
		State:               e.state,
		FailureClass:        string(e.failureClass),
		LastError:           e.lastError,
		ConsecutiveFailures: e.consecutiveFailures,
		UpdatedAt:           t.now(),
	}
	if !e.cooldownUntil.IsZero() {
		c := e.cooldownUntil
		row.CooldownUntil = &c
	}
	if !e.lastFailureAt.IsZero() {
		f := e.lastFailureAt
		row.LastFailureAt = &f
	}
	if !e.lastSuccessAt.IsZero() {
		s := e.lastSuccessAt
		row.LastSuccessAt = &s
	}
	return row
}

func (t *Tracker) persist(keyID string, e entry) {
	if t.store == nil {
		return
	}
	row := t.toRow(keyID, &e)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := t.store.DB().WithContext(ctx).Save(&row).Error
	if err != nil && t.logger != nil {
		t.logger.Warn("[keyhealth] failed to persist key_health %s: %v", keyID, err)
	}
}

func derefTime(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}
