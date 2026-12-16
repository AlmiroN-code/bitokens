package handlers

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/fasthttp/router"
	"github.com/google/uuid"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
	"gorm.io/gorm"
)

const scimListSchema = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
const scimUserSchema = "urn:ietf:params:scim:schemas:core:2.0:User"
const scimGroupSchema = "urn:ietf:params:scim:schemas:core:2.0:Group"
const scimErrorSchema = "urn:ietf:params:scim:api:messages:2.0:Error"
const scimPatchSchema = "urn:ietf:params:scim:api:messages:2.0:PatchOp"

type SCIMHandler struct {
	db     *gorm.DB
	store  configstore.ConfigStore
	logger schemas.Logger
}

func NewSCIMHandler(store configstore.ConfigStore, logger schemas.Logger) *SCIMHandler {
	h := &SCIMHandler{store: store, logger: logger}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		h.db = rdb.DB()
	}
	return h
}

func (h *SCIMHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	if h.db == nil {
		return
	}
	wrap := func(fn fasthttp.RequestHandler) fasthttp.RequestHandler {
		return lib.ChainMiddlewares(fn, middlewares...)
	}
	r.GET("/api/scim/v2/ServiceProviderConfig", wrap(h.serviceProviderConfig))
	r.GET("/api/scim/v2/ResourceTypes", wrap(h.resourceTypes))
	r.GET("/api/scim/v2/Schemas", wrap(h.schemasList))

	r.GET("/api/scim/v2/Users", wrap(h.listUsers))
	r.POST("/api/scim/v2/Users", wrap(h.createUser))
	r.GET("/api/scim/v2/Users/{id}", wrap(h.getUser))
	r.PUT("/api/scim/v2/Users/{id}", wrap(h.replaceUser))
	r.PATCH("/api/scim/v2/Users/{id}", wrap(h.patchUser))
	r.DELETE("/api/scim/v2/Users/{id}", wrap(h.deleteUser))

	r.GET("/api/scim/v2/Groups", wrap(h.listGroups))
	r.POST("/api/scim/v2/Groups", wrap(h.createGroup))
	r.GET("/api/scim/v2/Groups/{id}", wrap(h.getGroup))
	r.PUT("/api/scim/v2/Groups/{id}", wrap(h.replaceGroup))
	r.PATCH("/api/scim/v2/Groups/{id}", wrap(h.patchGroup))
	r.DELETE("/api/scim/v2/Groups/{id}", wrap(h.deleteGroup))
}

func scimSend(ctx *fasthttp.RequestCtx, status int, data any) {
	ctx.SetContentType("application/scim+json")
	ctx.SetStatusCode(status)
	body, err := json.Marshal(data)
	if err != nil {
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		return
	}
	ctx.SetBody(body)
}

func scimError(ctx *fasthttp.RequestCtx, status int, detail string) {
	scimSend(ctx, status, map[string]any{
		"schemas": []string{scimErrorSchema},
		"status":  strconv.Itoa(status),
		"detail":  detail,
	})
}

func (h *SCIMHandler) serviceProviderConfig(ctx *fasthttp.RequestCtx) {
	scimSend(ctx, fasthttp.StatusOK, map[string]any{
		"schemas":          []string{"urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"},
		"documentationUri": "https://docs.getbifrost.ai/enterprise/advanced-governance",
		"patch":            map[string]any{"supported": true},
		"bulk":             map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":           map[string]any{"supported": true, "maxResults": 200},
		"changePassword":   map[string]any{"supported": false},
		"sort":             map[string]any{"supported": true},
		"etag":             map[string]any{"supported": false},
		"authenticationSchemes": []map[string]any{
			{"type": "oauthbearertoken", "name": "OAuth Bearer Token", "primary": true},
		},
	})
}

func (h *SCIMHandler) resourceTypes(ctx *fasthttp.RequestCtx) {
	scimSend(ctx, fasthttp.StatusOK, map[string]any{
		"schemas":    []string{scimListSchema},
		"totalResults": 2,
		"Resources": []map[string]any{
			{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:ResourceType"}, "id": "User", "name": "User", "endpoint": "/Users", "schema": scimUserSchema},
			{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:ResourceType"}, "id": "Group", "name": "Group", "endpoint": "/Groups", "schema": scimGroupSchema},
		},
	})
}

func (h *SCIMHandler) schemasList(ctx *fasthttp.RequestCtx) {
	scimSend(ctx, fasthttp.StatusOK, map[string]any{
		"schemas":      []string{scimListSchema},
		"totalResults": 0,
		"Resources":    []any{},
	})
}

// ---- Users ----

type scimName struct {
	Formatted  string `json:"formatted,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

type scimEmail struct {
	Value   string `json:"value"`
	Primary bool   `json:"primary,omitempty"`
	Type    string `json:"type,omitempty"`
}

type scimUser struct {
	Schemas    []string    `json:"schemas,omitempty"`
	ID         string      `json:"id,omitempty"`
	ExternalID string      `json:"externalId,omitempty"`
	UserName   string      `json:"userName"`
	Name       *scimName   `json:"name,omitempty"`
	DisplayName string     `json:"displayName,omitempty"`
	Emails     []scimEmail `json:"emails,omitempty"`
	Active     *bool       `json:"active,omitempty"`
	Meta       map[string]any `json:"meta,omitempty"`
}

func userToSCIM(u *tables.TableGovernanceUser) map[string]any {
	active := true
	if u.Active != nil {
		active = *u.Active
	}
	m := map[string]any{
		"schemas":  []string{scimUserSchema},
		"id":       u.ID,
		"userName": u.Email,
		"active":   active,
		"meta": map[string]any{
			"resourceType": "User",
			"created":      u.CreatedAt.UTC().Format(time.RFC3339),
			"lastModified": u.UpdatedAt.UTC().Format(time.RFC3339),
		},
	}
	if u.Name != "" {
		m["displayName"] = u.Name
		m["name"] = map[string]any{"formatted": u.Name}
	}
	if u.Email != "" {
		m["emails"] = []map[string]any{{"value": u.Email, "primary": true, "type": "work"}}
	}
	return m
}

func (h *SCIMHandler) listUsers(ctx *fasthttp.RequestCtx) {
	startIndex := 1
	if v, err := strconv.Atoi(string(ctx.QueryArgs().Peek("startIndex"))); err == nil && v > 0 {
		startIndex = v
	}
	count := 100
	if v, err := strconv.Atoi(string(ctx.QueryArgs().Peek("count"))); err == nil && v > 0 {
		count = min(v, 200)
	}
	q := h.db.WithContext(ctx).Model(&tables.TableGovernanceUser{})
	if filter := strings.TrimSpace(string(ctx.QueryArgs().Peek("filter"))); filter != "" {
		q = applySCIMUserFilter(q, filter)
	}
	var total int64
	q.Count(&total)
	var users []tables.TableGovernanceUser
	q.Order("created_at asc").Limit(count).Offset(startIndex - 1).Find(&users)
	resources := make([]map[string]any, 0, len(users))
	for i := range users {
		resources = append(resources, userToSCIM(&users[i]))
	}
	scimSend(ctx, fasthttp.StatusOK, map[string]any{
		"schemas":      []string{scimListSchema},
		"totalResults": total,
		"startIndex":   startIndex,
		"itemsPerPage": len(resources),
		"Resources":    resources,
	})
}

func applySCIMUserFilter(q *gorm.DB, filter string) *gorm.DB {
	f := strings.TrimSpace(filter)
	// Supports: userName eq "x"  |  emails.value eq "x"  |  active eq true/false
	lower := strings.ToLower(f)
	if idx := strings.Index(lower, " eq "); idx >= 0 {
		attr := strings.TrimSpace(lower[:idx])
		val := strings.TrimSpace(f[idx+4:])
		val = strings.Trim(val, "\"")
		switch attr {
		case "username", "emails.value", "emails", "email":
			return q.Where("LOWER(email) = LOWER(?)", val)
		case "active":
			return q.Where("active = ?", strings.EqualFold(val, "true"))
		case "displayname", "name.formatted":
			return q.Where("LOWER(name) = LOWER(?)", val)
		case "id":
			return q.Where("id = ?", val)
		}
	}
	return q
}

func (h *SCIMHandler) createUser(ctx *fasthttp.RequestCtx) {
	var in scimUser
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		scimError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	email := strings.TrimSpace(in.UserName)
	if email == "" && len(in.Emails) > 0 {
		email = strings.TrimSpace(in.Emails[0].Value)
	}
	if email == "" {
		scimError(ctx, fasthttp.StatusBadRequest, "userName is required")
		return
	}
	var existing tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("LOWER(email) = LOWER(?)", email).First(&existing).Error; err == nil {
		scimError(ctx, fasthttp.StatusConflict, "user with this userName already exists")
		return
	}
	name := email
	if in.DisplayName != "" {
		name = strings.TrimSpace(in.DisplayName)
	} else if in.Name != nil && in.Name.Formatted != "" {
		name = strings.TrimSpace(in.Name.Formatted)
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	u := tables.TableGovernanceUser{ID: uuid.NewString(), Name: name, Email: email, Active: &active}
	if err := h.db.WithContext(ctx).Create(&u).Error; err != nil {
		scimError(ctx, fasthttp.StatusInternalServerError, "failed to create user")
		return
	}
	scimSend(ctx, fasthttp.StatusCreated, userToSCIM(&u))
}

func (h *SCIMHandler) getUser(ctx *fasthttp.RequestCtx) {
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", string(ctx.UserValue("id").(string))).First(&u).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	scimSend(ctx, fasthttp.StatusOK, userToSCIM(&u))
}

func (h *SCIMHandler) replaceUser(ctx *fasthttp.RequestCtx) {
	id := string(ctx.UserValue("id").(string))
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	var in scimUser
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		scimError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	updates := map[string]any{}
	if in.UserName != "" {
		updates["email"] = strings.TrimSpace(in.UserName)
	} else if len(in.Emails) > 0 && in.Emails[0].Value != "" {
		updates["email"] = strings.TrimSpace(in.Emails[0].Value)
	}
	if in.DisplayName != "" {
		updates["name"] = strings.TrimSpace(in.DisplayName)
	} else if in.Name != nil && in.Name.Formatted != "" {
		updates["name"] = strings.TrimSpace(in.Name.Formatted)
	}
	if in.Active != nil {
		updates["active"] = *in.Active
	}
	if len(updates) > 0 {
		if err := h.db.WithContext(ctx).Model(&u).Updates(updates).Error; err != nil {
			scimError(ctx, fasthttp.StatusInternalServerError, "failed to update user")
			return
		}
	}
	h.db.WithContext(ctx).Where("id = ?", id).First(&u)
	scimSend(ctx, fasthttp.StatusOK, userToSCIM(&u))
}

func (h *SCIMHandler) patchUser(ctx *fasthttp.RequestCtx) {
	id := string(ctx.UserValue("id").(string))
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	var in struct {
		Operations []struct {
			Op    string          `json:"op"`
			Path  string          `json:"path"`
			Value json.RawMessage `json:"value"`
		} `json:"Operations"`
	}
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		scimError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	updates := map[string]any{}
	for _, op := range in.Operations {
		if !strings.EqualFold(op.Op, "replace") && !strings.EqualFold(op.Op, "add") {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(op.Path)) {
		case "active":
			var b bool
			if json.Unmarshal(op.Value, &b) == nil {
				updates["active"] = b
			}
		case "displayname", "name.formatted":
			var s string
			if json.Unmarshal(op.Value, &s) == nil {
				updates["name"] = s
			}
		case "username", "emails.value", "emails":
			var s string
			if json.Unmarshal(op.Value, &s) == nil {
				updates["email"] = s
			} else {
				var emails []scimEmail
				if json.Unmarshal(op.Value, &emails) == nil && len(emails) > 0 {
					updates["email"] = emails[0].Value
				}
			}
		}
	}
	if len(updates) > 0 {
		if err := h.db.WithContext(ctx).Model(&u).Updates(updates).Error; err != nil {
			scimError(ctx, fasthttp.StatusInternalServerError, "failed to update user")
			return
		}
	}
	h.db.WithContext(ctx).Where("id = ?", id).First(&u)
	scimSend(ctx, fasthttp.StatusOK, userToSCIM(&u))
}

func (h *SCIMHandler) deleteUser(ctx *fasthttp.RequestCtx) {
	id := string(ctx.UserValue("id").(string))
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		tx.Where("user_id = ?", id).Delete(&tables.TableGovernanceUserTeam{})
		tx.Where("user_id = ?", id).Delete(&tables.TableBusinessUnitUser{})
		tx.Where("user_id = ?", id).Delete(&tables.TableProjectMember{})
		return tx.Delete(&u).Error
	})
	if err != nil {
		scimError(ctx, fasthttp.StatusInternalServerError, "failed to delete user")
		return
	}
	ctx.SetStatusCode(fasthttp.StatusNoContent)
}

// ---- Groups (mapped to governance teams) ----

func (h *SCIMHandler) listGroups(ctx *fasthttp.RequestCtx) {
	startIndex := 1
	if v, err := strconv.Atoi(string(ctx.QueryArgs().Peek("startIndex"))); err == nil && v > 0 {
		startIndex = v
	}
	count := 100
	if v, err := strconv.Atoi(string(ctx.QueryArgs().Peek("count"))); err == nil && v > 0 {
		count = min(v, 200)
	}
	q := h.db.WithContext(ctx).Model(&tables.TableTeam{})
	var total int64
	q.Count(&total)
	var teams []tables.TableTeam
	q.Order("created_at asc").Limit(count).Offset(startIndex - 1).Find(&teams)
	resources := make([]map[string]any, 0, len(teams))
	for i := range teams {
		resources = append(resources, h.groupToSCIM(ctx, &teams[i]))
	}
	scimSend(ctx, fasthttp.StatusOK, map[string]any{
		"schemas":      []string{scimListSchema},
		"totalResults": total,
		"startIndex":   startIndex,
		"itemsPerPage": len(resources),
		"Resources":    resources,
	})
}

func (h *SCIMHandler) groupToSCIM(ctx *fasthttp.RequestCtx, t *tables.TableTeam) map[string]any {
	var links []tables.TableGovernanceUserTeam
	h.db.WithContext(ctx).Where("team_id = ?", t.ID).Find(&links)
	members := make([]map[string]any, 0, len(links))
	for _, l := range links {
		members = append(members, map[string]any{"value": l.UserID})
	}
	return map[string]any{
		"schemas":     []string{scimGroupSchema},
		"id":          t.ID,
		"displayName": t.Name,
		"members":     members,
		"meta": map[string]any{
			"resourceType": "Group",
			"created":      t.CreatedAt.UTC().Format(time.RFC3339),
			"lastModified": t.UpdatedAt.UTC().Format(time.RFC3339),
		},
	}
}

func (h *SCIMHandler) getGroup(ctx *fasthttp.RequestCtx) {
	var t tables.TableTeam
	if err := h.db.WithContext(ctx).Where("id = ?", string(ctx.UserValue("id").(string))).First(&t).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "group not found")
		return
	}
	scimSend(ctx, fasthttp.StatusOK, h.groupToSCIM(ctx, &t))
}

func (h *SCIMHandler) createGroup(ctx *fasthttp.RequestCtx) {
	var in struct {
		DisplayName string `json:"displayName"`
		Members     []struct {
			Value string `json:"value"`
		} `json:"members"`
	}
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		scimError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	name := strings.TrimSpace(in.DisplayName)
	if name == "" {
		scimError(ctx, fasthttp.StatusBadRequest, "displayName is required")
		return
	}
	t := tables.TableTeam{ID: uuid.NewString(), Name: name}
	if err := h.db.WithContext(ctx).Create(&t).Error; err != nil {
		scimError(ctx, fasthttp.StatusInternalServerError, "failed to create group")
		return
	}
	h.setGroupMembers(ctx, t.ID, memberIDs(in.Members))
	scimSend(ctx, fasthttp.StatusCreated, h.groupToSCIM(ctx, &t))
}

func (h *SCIMHandler) replaceGroup(ctx *fasthttp.RequestCtx) {
	id := string(ctx.UserValue("id").(string))
	var t tables.TableTeam
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&t).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "group not found")
		return
	}
	var in struct {
		DisplayName string `json:"displayName"`
		Members     []struct {
			Value string `json:"value"`
		} `json:"members"`
	}
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		scimError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	if name := strings.TrimSpace(in.DisplayName); name != "" {
		h.db.WithContext(ctx).Model(&t).Update("name", name)
	}
	h.setGroupMembers(ctx, id, memberIDs(in.Members))
	h.db.WithContext(ctx).Where("id = ?", id).First(&t)
	scimSend(ctx, fasthttp.StatusOK, h.groupToSCIM(ctx, &t))
}

func (h *SCIMHandler) patchGroup(ctx *fasthttp.RequestCtx) {
	id := string(ctx.UserValue("id").(string))
	var t tables.TableTeam
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&t).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "group not found")
		return
	}
	var in struct {
		Operations []struct {
			Op    string          `json:"op"`
			Path  string          `json:"path"`
			Value json.RawMessage `json:"value"`
		} `json:"Operations"`
	}
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		scimError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	current := h.groupMemberIDs(ctx, id)
	for _, op := range in.Operations {
		path := strings.ToLower(strings.TrimSpace(op.Path))
		switch {
		case strings.EqualFold(op.Op, "add") && strings.HasPrefix(path, "members"):
			var add []struct {
				Value string `json:"value"`
			}
			if json.Unmarshal(op.Value, &add) == nil {
				for _, m := range add {
					if m.Value != "" {
						current[m.Value] = true
					}
				}
			}
		case strings.EqualFold(op.Op, "remove") && strings.HasPrefix(path, "members"):
			// path like members[value eq "id"]
			if i := strings.Index(path, "value eq"); i >= 0 {
				val := strings.Trim(strings.TrimSpace(path[i+len("value eq"):]), "\"] ")
				delete(current, val)
			}
		case strings.EqualFold(op.Op, "replace") && strings.HasPrefix(path, "displayname"):
			var s string
			if json.Unmarshal(op.Value, &s) == nil && s != "" {
				h.db.WithContext(ctx).Model(&t).Update("name", s)
			}
		case strings.EqualFold(op.Op, "replace") && strings.HasPrefix(path, "members"):
			current = map[string]bool{}
			var repl []struct {
				Value string `json:"value"`
			}
			if json.Unmarshal(op.Value, &repl) == nil {
				for _, m := range repl {
					if m.Value != "" {
						current[m.Value] = true
					}
				}
			}
		}
	}
	ids := make([]string, 0, len(current))
	for k := range current {
		ids = append(ids, k)
	}
	h.setGroupMembers(ctx, id, ids)
	h.db.WithContext(ctx).Where("id = ?", id).First(&t)
	scimSend(ctx, fasthttp.StatusOK, h.groupToSCIM(ctx, &t))
}

func (h *SCIMHandler) deleteGroup(ctx *fasthttp.RequestCtx) {
	id := string(ctx.UserValue("id").(string))
	var t tables.TableTeam
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&t).Error; err != nil {
		scimError(ctx, fasthttp.StatusNotFound, "group not found")
		return
	}
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("team_id = ?", id).Delete(&tables.TableGovernanceUserTeam{}).Error; err != nil {
			return err
		}
		return tx.Delete(&t).Error
	})
	if err != nil {
		scimError(ctx, fasthttp.StatusInternalServerError, "failed to delete group")
		return
	}
	ctx.SetStatusCode(fasthttp.StatusNoContent)
}

func (h *SCIMHandler) groupMemberIDs(ctx *fasthttp.RequestCtx, teamID string) map[string]bool {
	var links []tables.TableGovernanceUserTeam
	h.db.WithContext(ctx).Where("team_id = ?", teamID).Find(&links)
	out := make(map[string]bool, len(links))
	for _, l := range links {
		out[l.UserID] = true
	}
	return out
}

func (h *SCIMHandler) setGroupMembers(ctx *fasthttp.RequestCtx, teamID string, userIDs []string) {
	links := make([]tables.TableGovernanceUserTeam, 0, len(userIDs))
	seen := map[string]bool{}
	for _, uid := range userIDs {
		uid = strings.TrimSpace(uid)
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		links = append(links, tables.TableGovernanceUserTeam{UserID: uid, TeamID: teamID, Source: "scim"})
	}
	h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("team_id = ?", teamID).Delete(&tables.TableGovernanceUserTeam{}).Error; err != nil {
			return err
		}
		if len(links) == 0 {
			return nil
		}
		return tx.Create(&links).Error
	})
}

func memberIDs(members []struct {
	Value string `json:"value"`
}) []string {
	out := make([]string, 0, len(members))
	for _, m := range members {
		out = append(out, m.Value)
	}
	return out
}
