package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/fasthttp/router"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
	"gorm.io/gorm"
)

const (
	AuditActorContextKey = "bifrost-audit-actor"
	auditMaxListLimit    = 500
	auditDefaultLimit    = 50
	auditRetentionDays   = 90
)

type auditActor struct {
	Name string
	Type string
}

type AuditHandler struct {
	db         *gorm.DB
	store      configstore.ConfigStore
	adminUser  func() string
	authBypass func() bool
}

func NewAuditHandler(store configstore.ConfigStore) *AuditHandler {
	h := &AuditHandler{store: store}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		h.db = rdb.DB()
	}
	return h
}

// SetActorResolver wires in admin-username and auth-disabled lookups from the
// server so audit rows carry the real actor name instead of a placeholder.
func (h *AuditHandler) SetActorResolver(adminUser func() string, authDisabled func() bool) {
	h.adminUser = adminUser
	h.authBypass = authDisabled
}

func (h *AuditHandler) resolveActor(ctx *fasthttp.RequestCtx) auditActor {
	if v, ok := ctx.UserValue(AuditActorContextKey).(auditActor); ok && v.Name != "" {
		return v
	}
	adminName := ""
	if h.adminUser != nil {
		adminName = h.adminUser()
	}
	if tok, ok := ctx.UserValue(schemas.BifrostContextKeySessionToken).(string); ok && tok != "" {
		if adminName != "" {
			return auditActor{Name: adminName, Type: "session"}
		}
		return auditActor{Name: "admin", Type: "session"}
	}
	if _, ok := ctx.UserValue(schemas.IsLocalAdminContextKey).(bool); ok {
		if bypassed, _ := ctx.UserValue(schemas.BifrostContextKeyAuthBypassed).(bool); bypassed {
			return auditActor{Name: "anonymous", Type: "anonymous"}
		}
		if adminName != "" {
			return auditActor{Name: adminName, Type: "basic"}
		}
		return auditActor{Name: "admin", Type: "basic"}
	}
	if h.authBypass != nil && h.authBypass() {
		return auditActor{Name: "anonymous", Type: "anonymous"}
	}
	return auditActor{Name: "anonymous", Type: "unknown"}
}

// Middleware returns the request audit middleware: it runs after auth so the
// actor and session token are resolved, then drains audit changes recorded by
// handlers during the request and records explicit request-level events.
func (h *AuditHandler) Middleware() schemas.BifrostHTTPMiddleware {
	return func(next fasthttp.RequestHandler) fasthttp.RequestHandler {
		return func(ctx *fasthttp.RequestCtx) {
			method := string(ctx.Method())
			path := string(ctx.Request.URI().PathOriginal())
			if h.db == nil || method == fasthttp.MethodGet || method == fasthttp.MethodHead || method == fasthttp.MethodOptions || !strings.HasPrefix(path, "/api/") {
				next(ctx)
				return
			}
			next(ctx)
			status := ctx.Response.StatusCode()
			if isPublicAuditPath(path, method) {
				return
			}
			actor := h.resolveActor(ctx)
			stamp := time.Now().UTC()
			changes, _ := ctx.UserValue(configstore.AuditChangesUserValueKey).([]configstore.AuditChange)
			if len(changes) > 0 {
				for _, ch := range changes {
					details := map[string]any{}
					if len(ch.Before) > 0 {
						details["before"] = json.RawMessage(ch.Before)
					}
					if len(ch.After) > 0 {
						details["after"] = json.RawMessage(ch.After)
					}
					raw, _ := json.Marshal(details)
					h.record(&tables.TableAuditLog{
						Timestamp:    stamp,
						Actor:        actor.Name,
						ActorType:    actor.Type,
						Action:       ch.EventName,
						ResourceType: ch.TargetType,
						ResourceID:   ch.TargetID,
						ResourceName: ch.TargetName,
						Status:       "success",
						Details:      string(raw),
						Method:       method,
						Path:         path,
						StatusCode:   status,
						IP:           string(ctx.RemoteIP()),
						UserAgent:    string(ctx.Request.Header.UserAgent()),
					})
				}
				return
			}
			if status < 400 && !strings.HasPrefix(path, "/api/session/") {
				return
			}
			action, resourceType, resourceID := deriveAuditAction(method, path)
			entry := &tables.TableAuditLog{
				Timestamp:    stamp,
				Actor:        actor.Name,
				ActorType:    actor.Type,
				Action:       action,
				ResourceType: resourceType,
				ResourceID:   resourceID,
				Status:       auditStatusFromCode(status),
				Method:       method,
				Path:         path,
				StatusCode:   status,
				IP:           string(ctx.RemoteIP()),
				UserAgent:    string(ctx.Request.Header.UserAgent()),
			}
			h.record(entry)
		}
	}
}

func (h *AuditHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	if h.db == nil {
		return
	}
	r.GET("/api/audit-logs", lib.ChainMiddlewares(h.list, middlewares...))
	r.GET("/api/audit-logs/filters", lib.ChainMiddlewares(h.filterOptions, middlewares...))
	r.GET("/api/audit-logs/{id}", lib.ChainMiddlewares(h.get, middlewares...))
	r.GET("/api/audit-logs/export", lib.ChainMiddlewares(h.exportCSV, middlewares...))
}

func SetAuditActor(ctx *fasthttp.RequestCtx, name, actorType string) {
	if ctx == nil || name == "" {
		return
	}
	ctx.SetUserValue(AuditActorContextKey, auditActor{Name: name, Type: actorType})
}

func (h *AuditHandler) record(entry *tables.TableAuditLog) {
	if h.db == nil || entry == nil {
		return
	}
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	db := h.db
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.WithContext(ctx).Create(entry).Error; err != nil {
			logger.Warn("audit log write failed: %v", err)
			return
		}
		cutoff := time.Now().UTC().AddDate(0, 0, -auditRetentionDays)
		if err := db.WithContext(ctx).Where("timestamp < ?", cutoff).Delete(&tables.TableAuditLog{}).Error; err != nil {
			logger.Warn("audit log cleanup failed: %v", err)
		}
	}()
}

func (h *AuditHandler) RecordEntry(entry *tables.TableAuditLog) {
	if h == nil || entry == nil {
		return
	}
	h.record(entry)
}

func (h *AuditHandler) RecordEvent(ctx *fasthttp.RequestCtx, action, resourceType, resourceID, resourceName, status string, details any) {
	if h == nil || ctx == nil {
		return
	}
	actor := h.resolveActor(ctx)
	var detailsJSON string
	if details != nil {
		if b, err := json.Marshal(details); err == nil {
			detailsJSON = string(b)
		}
	}
	entry := &tables.TableAuditLog{
		Actor:        actor.Name,
		ActorType:    actor.Type,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		ResourceName: resourceName,
		Status:       status,
		Details:      detailsJSON,
		IP:           string(ctx.RemoteIP()),
		UserAgent:    string(ctx.Request.Header.UserAgent()),
	}
	entry.Method = string(ctx.Method())
	entry.Path = string(ctx.Request.URI().PathOriginal())
	entry.StatusCode = ctx.Response.StatusCode()
	h.record(entry)
}

func isPublicAuditPath(path, _ string) bool {
	switch path {
	case "/api/session/login", "/api/session/logout", "/api/session/setup":
		return true
	case "/api/sso/login", "/api/sso/callback":
		return true
	case "/api/scim/oauth/callback", "/api/oauth/callback":
		return true
	}
	return false
}

func auditStatusFromCode(code int) string {
	switch {
	case code >= 500:
		return "error"
	case code >= 400:
		return "denied"
	default:
		return "success"
	}
}

func deriveAuditAction(method, path string) (action, resourceType, resourceID string) {
	rest := strings.TrimPrefix(path, "/api/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return strings.ToLower(method), "api", ""
	}
	resourceType = strings.TrimSuffix(parts[0], "s")
	if parts[0] == "session" {
		resourceType = "session"
	}
	if len(parts) == 2 && parts[1] == "login" {
		return "login", "session", ""
	}
	if len(parts) == 2 && parts[1] == "logout" {
		return "logout", "session", ""
	}
	prefix := parts[0]
	if parts[0] == "session" || parts[0] == "sso" || parts[0] == "oauth" || parts[0] == "oauth2" {
		prefix = parts[0]
		resourceType = parts[0]
		if len(parts) >= 2 {
			resourceType = strings.TrimSuffix(parts[1], "s")
		}
	}
	id := ""
	for _, p := range parts {
		if len(p) >= 16 && strings.Contains(p, "-") {
			id = p
			break
		}
	}
	verb := map[string]string{
		fasthttp.MethodGet:    "read",
		fasthttp.MethodPost:   "created",
		fasthttp.MethodPut:    "updated",
		fasthttp.MethodPatch:  "updated",
		fasthttp.MethodDelete: "deleted",
	}[method]
	return prefix + "." + verb, resourceType, id
}

// ---- list / detail handlers ----

type auditLogRow struct {
	ID           int64           `json:"id"`
	Timestamp    time.Time       `json:"timestamp"`
	Actor        string          `json:"actor"`
	ActorType    string          `json:"actor_type"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	ResourceName string          `json:"resource_name"`
	Status       string          `json:"status"`
	Details      json.RawMessage `json:"details,omitempty"`
	Method       string          `json:"method"`
	Path         string          `json:"path"`
	StatusCode   int             `json:"status_code"`
	IP           string          `json:"ip"`
	UserAgent    string          `json:"user_agent"`
}

func toAuditLogRow(t *tables.TableAuditLog) auditLogRow {
	row := auditLogRow{
		ID:           t.ID,
		Timestamp:    t.Timestamp,
		Actor:        t.Actor,
		ActorType:    t.ActorType,
		Action:       t.Action,
		ResourceType: t.ResourceType,
		ResourceID:   t.ResourceID,
		ResourceName: t.ResourceName,
		Status:       t.Status,
		Method:       t.Method,
		Path:         t.Path,
		StatusCode:   t.StatusCode,
		IP:           t.IP,
		UserAgent:    t.UserAgent,
	}
	if t.Details != "" && json.Valid([]byte(t.Details)) {
		row.Details = json.RawMessage(t.Details)
	}
	return row
}

func parseAuditTime(v string) (time.Time, bool) {
	if v == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	if unix, err := strconv.ParseInt(v, 10, 64); err == nil {
		if unix > 1e12 {
			return time.UnixMilli(unix), true
		}
		return time.Unix(unix, 0), true
	}
	return time.Time{}, false
}

func (h *AuditHandler) list(ctx *fasthttp.RequestCtx) {
	q := ctx.QueryArgs()
	query := h.db.WithContext(ctx).Model(&tables.TableAuditLog{})
	if v := strings.TrimSpace(string(q.Peek("q"))); v != "" {
		like := "%" + strings.ToLower(v) + "%"
		query = query.Where("LOWER(actor) LIKE ? OR LOWER(action) LIKE ? OR LOWER(resource_name) LIKE ? OR LOWER(resource_id) LIKE ? OR LOWER(path) LIKE ?", like, like, like, like, like)
	}
	if v := string(q.Peek("actor")); v != "" {
		query = query.Where("actor = ?", v)
	}
	if v := string(q.Peek("action")); v != "" {
		if strings.HasSuffix(v, "*") {
			query = query.Where("action LIKE ?", strings.TrimSuffix(v, "*")+"%")
		} else {
			query = query.Where("action = ?", v)
		}
	}
	if v := string(q.Peek("action_prefix")); v != "" {
		query = query.Where("action LIKE ?", v+"%")
	}
	if v := string(q.Peek("resource_type")); v != "" {
		query = query.Where("resource_type = ?", v)
	}
	if v := string(q.Peek("resource_id")); v != "" {
		query = query.Where("resource_id = ?", v)
	}
	if v := string(q.Peek("status")); v != "" {
		query = query.Where("status = ?", v)
	}
	if t, ok := parseAuditTime(string(q.Peek("start_time"))); ok {
		query = query.Where("timestamp >= ?", t)
	}
	if t, ok := parseAuditTime(string(q.Peek("end_time"))); ok {
		query = query.Where("timestamp <= ?", t)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to count audit logs")
		return
	}
	limit := auditDefaultLimit
	if v, err := strconv.Atoi(string(q.Peek("limit"))); err == nil && v > 0 {
		limit = min(v, auditMaxListLimit)
	}
	offset := 0
	if v, err := strconv.Atoi(string(q.Peek("offset"))); err == nil && v > 0 {
		offset = v
	}
	sortBy := "timestamp"
	switch string(q.Peek("sort_by")) {
	case "timestamp", "actor", "action", "resource_type", "status", "id":
		sortBy = string(q.Peek("sort_by"))
	}
	order := "DESC"
	if strings.EqualFold(string(q.Peek("order")), "asc") {
		order = "ASC"
	}
	var rows []tables.TableAuditLog
	if err := query.Order(fmt.Sprintf("%s %s, id %s", sortBy, order, order)).Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list audit logs")
		return
	}
	out := make([]auditLogRow, 0, len(rows))
	for i := range rows {
		out = append(out, toAuditLogRow(&rows[i]))
	}
	SendJSON(ctx, map[string]any{
		"logs":        out,
		"total_count": total,
		"limit":       limit,
		"offset":      offset,
	})
}

func (h *AuditHandler) filterOptions(ctx *fasthttp.RequestCtx) {
	ctxBg := context.Background()
	var actions, resourceTypes, actors, statuses []string
	h.db.WithContext(ctxBg).Model(&tables.TableAuditLog{}).Distinct().Order("action").Pluck("action", &actions)
	h.db.WithContext(ctxBg).Model(&tables.TableAuditLog{}).Distinct().Order("resource_type").Pluck("resource_type", &resourceTypes)
	h.db.WithContext(ctxBg).Model(&tables.TableAuditLog{}).Distinct().Order("actor").Limit(100).Pluck("actor", &actors)
	h.db.WithContext(ctxBg).Model(&tables.TableAuditLog{}).Distinct().Order("status").Pluck("status", &statuses)
	SendJSON(ctx, map[string]any{
		"actions":        actions,
		"resource_types": resourceTypes,
		"actors":         actors,
		"statuses":       statuses,
	})
}

func (h *AuditHandler) get(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseInt(string(ctx.UserValue("id").(string)), 10, 64)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid audit log id")
		return
	}
	var row tables.TableAuditLog
	if err := h.db.WithContext(ctx).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "audit log not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get audit log")
		return
	}
	SendJSON(ctx, toAuditLogRow(&row))
}

func (h *AuditHandler) exportCSV(ctx *fasthttp.RequestCtx) {
	q := ctx.QueryArgs()
	query := h.db.WithContext(ctx).Model(&tables.TableAuditLog{})
	if v := strings.TrimSpace(string(q.Peek("q"))); v != "" {
		like := "%" + strings.ToLower(v) + "%"
		query = query.Where("LOWER(actor) LIKE ? OR LOWER(action) LIKE ? OR LOWER(resource_name) LIKE ? OR LOWER(resource_id) LIKE ? OR LOWER(path) LIKE ?", like, like, like, like, like)
	}
	if v := string(q.Peek("actor")); v != "" {
		query = query.Where("actor = ?", v)
	}
	if v := string(q.Peek("action")); v != "" {
		query = query.Where("action = ?", v)
	}
	if v := string(q.Peek("resource_type")); v != "" {
		query = query.Where("resource_type = ?", v)
	}
	if v := string(q.Peek("status")); v != "" {
		query = query.Where("status = ?", v)
	}
	if t, ok := parseAuditTime(string(q.Peek("start_time"))); ok {
		query = query.Where("timestamp >= ?", t)
	}
	if t, ok := parseAuditTime(string(q.Peek("end_time"))); ok {
		query = query.Where("timestamp <= ?", t)
	}
	var rows []tables.TableAuditLog
	if err := query.Order("timestamp DESC, id DESC").Limit(50000).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to export audit logs")
		return
	}
	var b strings.Builder
	b.WriteString("id,timestamp,actor,actor_type,action,resource_type,resource_id,resource_name,status,method,path,status_code,ip\n")
	esc := func(v string) string {
		return "\"" + strings.ReplaceAll(v, "\"", "\"\"") + "\""
	}
	for i := range rows {
		r := &rows[i]
		fmt.Fprintf(&b, "%d,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%d,%s\n",
			r.ID, r.Timestamp.UTC().Format(time.RFC3339),
			esc(r.Actor), esc(r.ActorType), esc(r.Action), esc(r.ResourceType),
			esc(r.ResourceID), esc(r.ResourceName), esc(r.Status), esc(r.Method),
			esc(r.Path), r.StatusCode, esc(r.IP))
	}
	ctx.SetContentType("text/csv")
	ctx.Response.Header.Set("Content-Disposition", `attachment; filename="audit-logs.csv"`)
	ctx.SetBodyString(b.String())
}
