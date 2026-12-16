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
	"github.com/maximhq/bifrost/plugins/guardrails"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
	"gorm.io/gorm"
)

type GuardrailsHandler struct {
	db    *gorm.DB
	store configstore.ConfigStore
}

func NewGuardrailsHandler(store configstore.ConfigStore) *GuardrailsHandler {
	h := &GuardrailsHandler{store: store}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		h.db = rdb.DB()
	}
	return h
}

func (h *GuardrailsHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	if h.db == nil {
		return
	}
	wrap := func(fn fasthttp.RequestHandler) fasthttp.RequestHandler {
		return lib.ChainMiddlewares(fn, middlewares...)
	}
	r.GET("/api/guardrails/rules", wrap(h.listRules))
	r.POST("/api/guardrails/rules", wrap(h.createRule))
	r.GET("/api/guardrails/rules/{id}", wrap(h.getRule))
	r.PUT("/api/guardrails/rules/{id}", wrap(h.updateRule))
	r.DELETE("/api/guardrails/rules/{id}", wrap(h.deleteRule))
	r.GET("/api/guardrails/incidents", wrap(h.listIncidents))
	r.GET("/api/guardrails/status", wrap(h.status))
}

type guardrailRuleInput struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	Enabled       *bool  `json:"enabled"`
	Phase         string `json:"phase"`
	Action        string `json:"action"`
	Pattern       string `json:"pattern"`
	IsRegex       *bool  `json:"is_regex"`
	CaseSensitive *bool  `json:"case_sensitive"`
}

func guardrailRuleToMap(rule *tables.TableGuardrailRule) map[string]any {
	return map[string]any{
		"id":             rule.ID,
		"name":           rule.Name,
		"description":    rule.Description,
		"enabled":        rule.Enabled,
		"phase":          rule.Phase,
		"action":         rule.Action,
		"pattern":        rule.Pattern,
		"is_regex":       rule.IsRegex,
		"case_sensitive": rule.CaseSensitive,
		"created_at":     rule.CreatedAt,
		"updated_at":     rule.UpdatedAt,
	}
}

func applyGuardrailInput(rule *tables.TableGuardrailRule, in *guardrailRuleInput, creating bool) string {
	if creating {
		rule.Enabled = true
		rule.Phase = "input"
		rule.Action = "block"
	}
	if strings.TrimSpace(in.Name) != "" {
		rule.Name = strings.TrimSpace(in.Name)
	}
	if in.Description != "" || creating {
		rule.Description = in.Description
	}
	if in.Pattern != "" || creating {
		rule.Pattern = in.Pattern
	}
	if in.Phase != "" {
		rule.Phase = in.Phase
	}
	if in.Action != "" {
		rule.Action = in.Action
	}
	if in.Enabled != nil {
		rule.Enabled = *in.Enabled
	}
	if in.IsRegex != nil {
		rule.IsRegex = *in.IsRegex
	}
	if in.CaseSensitive != nil {
		rule.CaseSensitive = *in.CaseSensitive
	}
	if rule.Name == "" {
		return "name is required"
	}
	if strings.TrimSpace(rule.Pattern) == "" {
		return "pattern is required"
	}
	if rule.Phase != "input" && rule.Phase != "output" {
		return "phase must be input or output"
	}
	if rule.Action != "block" && rule.Action != "flag" {
		return "action must be block or flag"
	}
	return ""
}

func (h *GuardrailsHandler) listRules(ctx *fasthttp.RequestCtx) {
	var rules []tables.TableGuardrailRule
	if err := h.db.WithContext(ctx).Order("id asc").Find(&rules).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list guardrail rules")
		return
	}
	out := make([]map[string]any, 0, len(rules))
	for i := range rules {
		out = append(out, guardrailRuleToMap(&rules[i]))
	}
	SendJSON(ctx, map[string]any{"rules": out, "total_count": len(out)})
}

func (h *GuardrailsHandler) createRule(ctx *fasthttp.RequestCtx) {
	var in guardrailRuleInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	rule := tables.TableGuardrailRule{}
	if msg := applyGuardrailInput(&rule, &in, true); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	now := time.Now().UTC()
	rule.CreatedAt = now
	rule.UpdatedAt = now
	if err := h.db.WithContext(ctx).Create(&rule).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create guardrail rule")
		return
	}
	reloadGuardrails()
	ctx.SetStatusCode(fasthttp.StatusCreated)
	SendJSON(ctx, map[string]any{"rule": guardrailRuleToMap(&rule)})
}

func (h *GuardrailsHandler) getRule(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseUint(string(ctx.UserValue("id").(string)), 10, 64)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	var rule tables.TableGuardrailRule
	if err := h.db.WithContext(ctx).First(&rule, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "rule not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get rule")
		return
	}
	SendJSON(ctx, map[string]any{"rule": guardrailRuleToMap(&rule)})
}

func (h *GuardrailsHandler) updateRule(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseUint(string(ctx.UserValue("id").(string)), 10, 64)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	var rule tables.TableGuardrailRule
	if err := h.db.WithContext(ctx).First(&rule, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "rule not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get rule")
		return
	}
	var in guardrailRuleInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	if msg := applyGuardrailInput(&rule, &in, false); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	rule.UpdatedAt = time.Now().UTC()
	if err := h.db.WithContext(ctx).Save(&rule).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to update rule")
		return
	}
	reloadGuardrails()
	SendJSON(ctx, map[string]any{"rule": guardrailRuleToMap(&rule)})
}

func (h *GuardrailsHandler) deleteRule(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseUint(string(ctx.UserValue("id").(string)), 10, 64)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	if err := h.db.WithContext(ctx).Delete(&tables.TableGuardrailRule{}, uint(id)).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete rule")
		return
	}
	reloadGuardrails()
	SendJSON(ctx, map[string]any{"status": "deleted", "id": uint(id)})
}

func (h *GuardrailsHandler) listIncidents(ctx *fasthttp.RequestCtx) {
	q := ctx.QueryArgs()
	query := h.db.WithContext(ctx).Model(&tables.TableGuardrailIncident{})
	if v := strings.TrimSpace(string(q.Peek("phase"))); v != "" {
		query = query.Where("phase = ?", v)
	}
	if v := strings.TrimSpace(string(q.Peek("action"))); v != "" {
		query = query.Where("action = ?", v)
	}
	if v, err := strconv.ParseUint(string(q.Peek("rule_id")), 10, 64); err == nil {
		query = query.Where("rule_id = ?", uint(v))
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
	var rows []tables.TableGuardrailIncident
	if err := query.Order("created_at desc, id desc").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list guardrail incidents")
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		r := rows[i]
		out = append(out, map[string]any{
			"id":           r.ID,
			"rule_id":      r.RuleID,
			"rule_name":    r.RuleName,
			"phase":        r.Phase,
			"action":       r.Action,
			"request_id":   r.RequestID,
			"provider":     r.Provider,
			"model":        r.Model,
			"matched_text": r.MatchedText,
			"created_at":   r.CreatedAt,
		})
	}
	SendJSON(ctx, map[string]any{"incidents": out, "total_count": total, "limit": limit, "offset": offset})
}

func (h *GuardrailsHandler) status(ctx *fasthttp.RequestCtx) {
	var total, enabled, incidents int64
	h.db.WithContext(ctx).Model(&tables.TableGuardrailRule{}).Count(&total)
	h.db.WithContext(ctx).Model(&tables.TableGuardrailRule{}).Where("enabled = ?", true).Count(&enabled)
	h.db.WithContext(ctx).Model(&tables.TableGuardrailIncident{}).Count(&incidents)
	SendJSON(ctx, map[string]any{
		"plugin_active":     guardrails.Active() != nil,
		"rules_total":       total,
		"rules_enabled":     enabled,
		"incidents_total":   incidents,
	})
}

func reloadGuardrails() {
	if p := guardrails.Active(); p != nil {
		p.ReloadRules()
	}
}
