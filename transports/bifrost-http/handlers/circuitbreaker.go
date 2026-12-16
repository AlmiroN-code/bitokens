package handlers

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/fasthttp/router"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/plugins/circuitbreaker"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
	"gorm.io/gorm"
)

type CircuitBreakerHandler struct {
	db    *gorm.DB
	store configstore.ConfigStore
	alert *AlertingService
}

func NewCircuitBreakerHandler(store configstore.ConfigStore) *CircuitBreakerHandler {
	h := &CircuitBreakerHandler{store: store}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		h.db = rdb.DB()
	}
	return h
}

func (h *CircuitBreakerHandler) SetAlertingService(svc *AlertingService) { h.alert = svc }

func (h *CircuitBreakerHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	if h.db == nil {
		return
	}
	wrap := func(fn fasthttp.RequestHandler) fasthttp.RequestHandler {
		return lib.ChainMiddlewares(fn, middlewares...)
	}
	r.GET("/api/circuit-breaker/rules", wrap(h.listRules))
	r.POST("/api/circuit-breaker/rules", wrap(h.createRule))
	r.GET("/api/circuit-breaker/rules/{id}", wrap(h.getRule))
	r.PUT("/api/circuit-breaker/rules/{id}", wrap(h.updateRule))
	r.DELETE("/api/circuit-breaker/rules/{id}", wrap(h.deleteRule))
	r.POST("/api/circuit-breaker/rules/{id}/reset", wrap(h.resetRule))
	r.GET("/api/circuit-breaker/states", wrap(h.listStates))
	r.GET("/api/circuit-breaker/events", wrap(h.listEvents))
	r.GET("/api/circuit-breaker/status", wrap(h.status))
}

type circuitBreakerRuleInput struct {
	Name                string `json:"name"`
	Provider            string `json:"provider"`
	Model               string `json:"model"`
	Enabled             *bool  `json:"enabled"`
	FailureThreshold    *int   `json:"failure_threshold"`
	SuccessThreshold    *int   `json:"success_threshold"`
	TimeoutSeconds      *int   `json:"timeout_seconds"`
	HalfOpenMaxRequests *int   `json:"half_open_max_requests"`
	WindowSeconds       *int   `json:"window_seconds"`
	AutoRecover         *bool  `json:"auto_recover"`
	Description         string `json:"description"`
}

func parseUintParam(ctx *fasthttp.RequestCtx) (uint, error) {
	v, err := strconv.ParseUint(string(ctx.UserValue("id").(string)), 10, 64)
	return uint(v), err
}

func (h *CircuitBreakerHandler) listRules(ctx *fasthttp.RequestCtx) {
	var rules []tables.TableCircuitBreakerRule
	q := h.db.WithContext(ctx).Order("id asc")
	if prov := strings.TrimSpace(string(ctx.QueryArgs().Peek("provider"))); prov != "" {
		q = q.Where("provider = ?", prov)
	}
	if err := q.Find(&rules).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list circuit breaker rules")
		return
	}
	states := map[uint]tables.TableCircuitBreakerState{}
	var rows []tables.TableCircuitBreakerState
	h.db.WithContext(ctx).Find(&rows)
	for _, r := range rows {
		states[r.RuleID] = r
	}
	plugin := circuitbreaker.Active()
	out := make([]map[string]any, 0, len(rules))
	for i := range rules {
		rule := &rules[i]
		m := ruleToMap(rule)
		if st, ok := states[rule.ID]; ok {
			m["total_requests"] = st.TotalRequests
			m["total_failures"] = st.TotalFailures
			m["total_rejected"] = st.TotalRejected
		}
		if plugin != nil {
			if state, openedAt, retryAfter, _ := plugin.StateForRule(rule.ID); state != "" {
				m["state"] = state
				if !openedAt.IsZero() {
					m["opened_at"] = openedAt
				}
				if !retryAfter.IsZero() {
					m["retry_after"] = retryAfter
				}
			}
		}
		out = append(out, m)
	}
	SendJSON(ctx, map[string]any{"rules": out, "total_count": len(out)})
}

func ruleToMap(rule *tables.TableCircuitBreakerRule) map[string]any {
	return map[string]any{
		"id":                      rule.ID,
		"name":                    rule.Name,
		"provider":                rule.Provider,
		"model":                   rule.Model,
		"enabled":                 rule.Enabled,
		"failure_threshold":       rule.FailureThreshold,
		"success_threshold":       rule.SuccessThreshold,
		"timeout_seconds":         rule.TimeoutSeconds,
		"half_open_max_requests":  rule.HalfOpenMaxRequests,
		"window_seconds":          rule.WindowSeconds,
		"auto_recover":            rule.AutoRecover,
		"description":             rule.Description,
		"created_at":              rule.CreatedAt,
		"updated_at":              rule.UpdatedAt,
		"last_state_change_at":    rule.LastStateChangeAt,
	}
}

func applyRuleInput(rule *tables.TableCircuitBreakerRule, in *circuitBreakerRuleInput, creating bool) string {
	if creating {
		rule.Enabled = true
		rule.FailureThreshold = 5
		rule.SuccessThreshold = 2
		rule.TimeoutSeconds = 30
		rule.HalfOpenMaxRequests = 1
		rule.WindowSeconds = 60
		rule.AutoRecover = true
	}
	if strings.TrimSpace(in.Name) != "" {
		rule.Name = strings.TrimSpace(in.Name)
	}
	if in.Provider != "" || creating {
		rule.Provider = strings.TrimSpace(in.Provider)
	}
	if in.Model != "" || creating {
		rule.Model = strings.TrimSpace(in.Model)
	}
	if in.Description != "" {
		rule.Description = in.Description
	}
	if in.Enabled != nil {
		rule.Enabled = *in.Enabled
	}
	if in.FailureThreshold != nil {
		rule.FailureThreshold = *in.FailureThreshold
	}
	if in.SuccessThreshold != nil {
		rule.SuccessThreshold = *in.SuccessThreshold
	}
	if in.TimeoutSeconds != nil {
		rule.TimeoutSeconds = *in.TimeoutSeconds
	}
	if in.HalfOpenMaxRequests != nil {
		rule.HalfOpenMaxRequests = *in.HalfOpenMaxRequests
	}
	if in.WindowSeconds != nil {
		rule.WindowSeconds = *in.WindowSeconds
	}
	if in.AutoRecover != nil {
		rule.AutoRecover = *in.AutoRecover
	}
	if rule.Name == "" {
		return "name is required"
	}
	if rule.FailureThreshold < 1 || rule.SuccessThreshold < 1 || rule.TimeoutSeconds < 1 || rule.HalfOpenMaxRequests < 1 || rule.WindowSeconds < 1 {
		return "thresholds must be >= 1"
	}
	return ""
}

func (h *CircuitBreakerHandler) createRule(ctx *fasthttp.RequestCtx) {
	var in circuitBreakerRuleInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	rule := tables.TableCircuitBreakerRule{}
	if msg := applyRuleInput(&rule, &in, true); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	now := time.Now().UTC()
	rule.CreatedAt = now
	rule.UpdatedAt = now
	rule.LastStateChangeAt = &now
	if err := h.db.WithContext(ctx).Create(&rule).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create circuit breaker rule")
		return
	}
	reloadCircuitBreaker()
	ctx.SetStatusCode(fasthttp.StatusCreated)
	SendJSON(ctx, map[string]any{"rule": ruleToMap(&rule)})
}

func (h *CircuitBreakerHandler) getRule(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	var rule tables.TableCircuitBreakerRule
	if err := h.db.WithContext(ctx).First(&rule, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "rule not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get rule")
		return
	}
	SendJSON(ctx, map[string]any{"rule": ruleToMap(&rule)})
}

func (h *CircuitBreakerHandler) updateRule(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	var rule tables.TableCircuitBreakerRule
	if err := h.db.WithContext(ctx).First(&rule, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "rule not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get rule")
		return
	}
	var in circuitBreakerRuleInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	if msg := applyRuleInput(&rule, &in, false); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	rule.UpdatedAt = time.Now().UTC()
	if err := h.db.WithContext(ctx).Save(&rule).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to update rule")
		return
	}
	reloadCircuitBreaker()
	SendJSON(ctx, map[string]any{"rule": ruleToMap(&rule)})
}

func (h *CircuitBreakerHandler) deleteRule(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	if err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&tables.TableCircuitBreakerRule{}, id).Error; err != nil {
			return err
		}
		if err := tx.Where("rule_id = ?", id).Delete(&tables.TableCircuitBreakerState{}).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete rule")
		return
	}
	reloadCircuitBreaker()
	SendJSON(ctx, map[string]any{"status": "deleted", "id": id})
}

func (h *CircuitBreakerHandler) resetRule(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	var rule tables.TableCircuitBreakerRule
	if err := h.db.WithContext(ctx).First(&rule, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "rule not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get rule")
		return
	}
	if plugin := circuitbreaker.Active(); plugin != nil {
		_ = plugin.ResetRule(id)
	}
	now := time.Now().UTC()
	h.db.WithContext(ctx).Where("rule_id = ?", id).Updates(map[string]any{
		"state":             circuitbreaker.StateClosed,
		"consecutive_fails": 0,
		"failure_count":     0,
		"success_count":     0,
		"opened_at":         nil,
		"tripped_at":        nil,
		"retry_after":       nil,
		"updated_at":        now,
	})
	h.db.WithContext(ctx).Model(&rule).Update("last_state_change_at", now)
	SendJSON(ctx, map[string]any{"status": "reset", "id": id})
}

func (h *CircuitBreakerHandler) listStates(ctx *fasthttp.RequestCtx) {
	var rows []tables.TableCircuitBreakerState
	q := h.db.WithContext(ctx).Order("rule_id asc")
	if st := strings.TrimSpace(string(ctx.QueryArgs().Peek("state"))); st != "" {
		q = q.Where("state = ?", st)
	}
	if err := q.Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list circuit breaker states")
		return
	}
	plugin := circuitbreaker.Active()
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		row := rows[i]
		m := map[string]any{
			"rule_id":           row.RuleID,
			"provider":          row.Provider,
			"model":             row.Model,
			"state":             row.State,
			"failure_count":     row.FailureCount,
			"success_count":     row.SuccessCount,
			"consecutive_fails": row.ConsecutiveFails,
			"opened_at":         row.OpenedAt,
			"retry_after":       row.RetryAfter,
			"last_failure_at":   row.LastFailureAt,
			"last_success_at":   row.LastSuccessAt,
			"last_error":        row.LastError,
			"total_requests":    row.TotalRequests,
			"total_failures":    row.TotalFailures,
			"total_rejected":    row.TotalRejected,
			"updated_at":        row.UpdatedAt,
		}
		if plugin != nil {
			if state, openedAt, retryAfter, _ := plugin.StateForRule(row.RuleID); state != "" {
				m["state"] = state
				if !openedAt.IsZero() {
					m["opened_at"] = openedAt
				}
				if !retryAfter.IsZero() {
					m["retry_after"] = retryAfter
				}
			}
		}
		out = append(out, m)
	}
	SendJSON(ctx, map[string]any{"states": out, "total_count": len(out)})
}

func (h *CircuitBreakerHandler) listEvents(ctx *fasthttp.RequestCtx) {
	q := ctx.QueryArgs()
	query := h.db.WithContext(ctx).Model(&tables.TableCircuitBreakerEvent{})
	if v := strings.TrimSpace(string(q.Peek("provider"))); v != "" {
		query = query.Where("provider = ?", v)
	}
	if v := strings.TrimSpace(string(q.Peek("model"))); v != "" {
		query = query.Where("model = ?", v)
	}
	if v := strings.TrimSpace(string(q.Peek("to_state"))); v != "" {
		query = query.Where("to_state = ?", v)
	}
	if v, err := strconv.ParseUint(string(q.Peek("rule_id")), 10, 64); err == nil {
		query = query.Where("rule_id = ?", uint(v))
	}
	if t, ok := parseAuditTime(string(q.Peek("start_time"))); ok {
		query = query.Where("timestamp >= ?", t)
	}
	if t, ok := parseAuditTime(string(q.Peek("end_time"))); ok {
		query = query.Where("timestamp <= ?", t)
	}
	var total int64
	query.Count(&total)
	limit := 50
	if v, err := strconv.Atoi(string(q.Peek("limit"))); err == nil && v > 0 {
		limit = min(v, 500)
	}
	offset := 0
	if v, err := strconv.Atoi(string(q.Peek("offset"))); err == nil && v > 0 {
		offset = v
	}
	var rows []tables.TableCircuitBreakerEvent
	if err := query.Order("timestamp desc, id desc").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list circuit breaker events")
		return
	}
	names := h.ruleNames(ctx)
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		row := rows[i]
		out = append(out, map[string]any{
			"id":            row.ID,
			"rule_id":       row.RuleID,
			"rule_name":     names[row.RuleID],
			"provider":      row.Provider,
			"model":         row.Model,
			"from_state":    row.FromState,
			"to_state":      row.ToState,
			"reason":        row.Reason,
			"error_message": row.ErrorMessage,
			"timestamp":     row.Timestamp,
		})
	}
	SendJSON(ctx, map[string]any{"events": out, "total_count": total, "limit": limit, "offset": offset})
}

func (h *CircuitBreakerHandler) ruleNames(ctx *fasthttp.RequestCtx) map[uint]string {
	var rules []tables.TableCircuitBreakerRule
	h.db.WithContext(ctx).Select("id", "name").Find(&rules)
	m := make(map[uint]string, len(rules))
	for _, r := range rules {
		m[r.ID] = r.Name
	}
	return m
}

func (h *CircuitBreakerHandler) status(ctx *fasthttp.RequestCtx) {
	var total, enabled int64
	h.db.WithContext(ctx).Model(&tables.TableCircuitBreakerRule{}).Count(&total)
	h.db.WithContext(ctx).Model(&tables.TableCircuitBreakerRule{}).Where("enabled = ?", true).Count(&enabled)
	var open, halfOpen int64
	h.db.WithContext(ctx).Model(&tables.TableCircuitBreakerState{}).Where("state = ?", circuitbreaker.StateOpen).Count(&open)
	h.db.WithContext(ctx).Model(&tables.TableCircuitBreakerState{}).Where("state = ?", circuitbreaker.StateHalfOpen).Count(&halfOpen)
	SendJSON(ctx, map[string]any{
		"plugin_active": circuitbreaker.Active() != nil,
		"rules_total":   total,
		"rules_enabled": enabled,
		"open_count":    open,
		"half_open_count": halfOpen,
	})
}

func reloadCircuitBreaker() {
	if p := circuitbreaker.Active(); p != nil {
		p.ReloadRules()
	}
}
