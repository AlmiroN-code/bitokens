package handlers

import (
	"encoding/json"
	"errors"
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
	"gorm.io/gorm/clause"
)

var orgRBACResources = []string{
	"GuardrailsConfig", "GuardrailsProviders", "GuardrailRules", "UserProvisioning", "Cluster", "Settings", "Users", "Logs",
	"Observability", "Dashboard", "VirtualKeys", "ModelProvider", "Plugins", "MCPGateway", "AgentGateway", "AgentLogs",
	"Relays", "RelayLogs", "MCPToolGroups", "VirtualMCPs", "MCPLogs", "AdaptiveRouter", "AuditLogs", "Customers", "BusinessUnits",
	"Teams", "RBAC", "Governance", "RoutingRules", "Routers", "PromptRepository", "PromptDeploymentStrategy", "AccessProfiles",
	"Projects", "APIKeys", "Inference", "Metrics", "FeatureFlags", "CircuitBreaker", "Devices", "Inventory", "EdgeConfig",
	"SkillsRepository", "Notifications", "Warp", "WarpSession", "BackgroundJobs", "Alerting", "Datasheet",
}

var orgRBACOperations = []string{"Read", "View", "Create", "Update", "Delete", "Reveal", "Download", "CreateStandalone", "ViewAs"}

var orgRBACDAC = map[string]bool{
	"own-data": true, "team-data": true, "business-unit-data": true, "customer-data": true, "all-data": true,
}

type OrgHandler struct {
	db     *gorm.DB
	store  configstore.ConfigStore
	logger schemas.Logger
}

func NewOrgHandler(store configstore.ConfigStore, logger schemas.Logger) *OrgHandler {
	h := &OrgHandler{store: store, logger: logger}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		h.db = rdb.DB()
	}
	return h
}

func (h *OrgHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	if h.db == nil {
		return
	}
	h.seedRBAC()
	wrap := func(fn fasthttp.RequestHandler) fasthttp.RequestHandler {
		return lib.ChainMiddlewares(fn, middlewares...)
	}
	r.GET("/api/governance/users", wrap(h.listUsers))
	r.POST("/api/governance/users", wrap(h.createUser))
	r.GET("/api/governance/users/me/permissions", wrap(h.mePermissions))
	r.GET("/api/governance/users/email/{email}", wrap(h.getUserByEmail))
	r.GET("/api/governance/users/{user_id}", wrap(h.getUser))
	r.PUT("/api/governance/users/{user_id}", wrap(h.updateUser))
	r.DELETE("/api/governance/users/{user_id}", wrap(h.deleteUser))
	r.PUT("/api/governance/users/{user_id}/role", wrap(h.assignUserRole))
	r.GET("/api/governance/users/{user_id}/teams", wrap(h.getUserTeams))
	r.PUT("/api/governance/users/{user_id}/teams", wrap(h.setUserTeams))

	r.GET("/api/governance/business-units", wrap(h.listBusinessUnits))
	r.POST("/api/governance/business-units", wrap(h.createBusinessUnit))
	r.GET("/api/governance/business-units/{id}", wrap(h.getBusinessUnit))
	r.PUT("/api/governance/business-units/{id}", wrap(h.updateBusinessUnit))
	r.DELETE("/api/governance/business-units/{id}", wrap(h.deleteBusinessUnit))
	r.GET("/api/governance/business-units/{id}/users", wrap(h.listBusinessUnitUsers))
	r.POST("/api/governance/business-units/{id}/users", wrap(h.addBusinessUnitUser))
	r.DELETE("/api/governance/business-units/{id}/users/{user_id}", wrap(h.removeBusinessUnitUser))

	r.GET("/api/governance/projects", wrap(h.listProjects))
	r.POST("/api/governance/projects", wrap(h.createProject))
	r.GET("/api/governance/projects/{id}", wrap(h.getProject))
	r.PUT("/api/governance/projects/{id}", wrap(h.updateProject))
	r.DELETE("/api/governance/projects/{id}", wrap(h.deleteProject))
	r.GET("/api/governance/projects/{id}/members", wrap(h.listProjectMembers))
	r.POST("/api/governance/projects/{id}/members", wrap(h.addProjectMembers))
	r.DELETE("/api/governance/projects/{id}/members/{member_id}", wrap(h.removeProjectMember))

	r.GET("/api/governance/rbac/roles", wrap(h.listRoles))
	r.POST("/api/governance/rbac/roles", wrap(h.createRole))
	r.GET("/api/governance/rbac/roles/{id}", wrap(h.getRole))
	r.PUT("/api/governance/rbac/roles/{id}", wrap(h.updateRole))
	r.DELETE("/api/governance/rbac/roles/{id}", wrap(h.deleteRole))
	r.GET("/api/governance/rbac/roles/{id}/permissions", wrap(h.getRolePermissions))
	r.PUT("/api/governance/rbac/roles/{id}/permissions", wrap(h.setRolePermissions))
	r.GET("/api/governance/rbac/permissions", wrap(h.listPermissions))
	r.GET("/api/governance/rbac/resources", wrap(h.listRBACResources))
	r.GET("/api/governance/rbac/operations", wrap(h.listRBACOperations))
}

func (h *OrgHandler) seedRBAC() {
	db := h.db
	var count int64
	if err := db.Model(&tables.TableRBACPermission{}).Count(&count).Error; err != nil {
		h.logger.Error("org rbac seed: %v", err)
		return
	}
	if count == 0 {
		perms := make([]tables.TableRBACPermission, 0, len(orgRBACResources)*len(orgRBACOperations))
		for _, res := range orgRBACResources {
			for _, op := range orgRBACOperations {
				perms = append(perms, tables.TableRBACPermission{Resource: res, Operation: op})
			}
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&perms, 100).Error; err != nil {
			h.logger.Error("org rbac seed permissions: %v", err)
			return
		}
	}
	roles := []tables.TableRBACRole{
		{Name: "Administrator", Description: "Full access to all resources", IsSystemRole: true, DAC: "all-data"},
		{Name: "Developer", Description: "Manage API keys, projects and own data", IsSystemRole: true, DAC: "own-data"},
		{Name: "Viewer", Description: "Read-only access", IsSystemRole: true, DAC: "own-data"},
	}
	for _, role := range roles {
		var existing tables.TableRBACRole
		err := db.Where("name = ?", role.Name).First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err := db.Create(&role).Error; err != nil {
			continue
		}
		if role.Name != "Administrator" {
			continue
		}
		var permIDs []uint
		db.Model(&tables.TableRBACPermission{}).Pluck("id", &permIDs)
		links := make([]tables.TableRBACRolePermission, 0, len(permIDs))
		for _, pid := range permIDs {
			links = append(links, tables.TableRBACRolePermission{RoleID: role.ID, PermissionID: pid})
		}
		if len(links) > 0 {
			db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&links, 100)
		}
	}
}

func orgQueryUint(ctx *fasthttp.RequestCtx, key string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(string(ctx.QueryArgs().Peek(key))))
	if err != nil {
		return def
	}
	return v
}

func orgBody(ctx *fasthttp.RequestCtx, out any) bool {
	if len(ctx.PostBody()) == 0 {
		SendError(ctx, fasthttp.StatusBadRequest, "request body is required")
		return false
	}
	if err := json.Unmarshal(ctx.PostBody(), out); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func orgPath(ctx *fasthttp.RequestCtx, key string) string {
	v, _ := ctx.UserValue(key).(string)
	return strings.TrimSpace(v)
}

func orgOrder(query *gorm.DB, sortBy, sortOrder, fallback, fallbackOrder string, allowed map[string]string) *gorm.DB {
	col, ok := allowed[sortBy]
	if !ok {
		return query.Order(fallback + " " + fallbackOrder)
	}
	if strings.EqualFold(sortOrder, "desc") {
		return query.Order(col + " desc")
	}
	return query.Order(col + " asc")
}

type orgRoleRef struct {
	ID           uint   `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	IsSystemRole bool   `json:"is_system_role"`
}

type orgNameRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type orgTeamRef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
}

type orgUserDTO struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	Email            string        `json:"email"`
	IsServiceAccount bool          `json:"is_service_account"`
	RoleID           *uint         `json:"role_id"`
	Role             *orgRoleRef   `json:"role"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
	Teams            []orgTeamRef  `json:"teams"`
	BusinessUnits    []orgNameRef  `json:"business_units"`
	AccessProfiles   []any         `json:"access_profiles"`
	AccessProfile    *any          `json:"access_profile"`
}

func (h *OrgHandler) buildUserDTOs(users []tables.TableGovernanceUser, ctxQuery *gorm.DB) []orgUserDTO {
	out := make([]orgUserDTO, 0, len(users))
	if len(users) == 0 {
		return out
	}
	ids := make([]string, 0, len(users))
	roleIDs := make([]uint, 0)
	seenRole := map[uint]bool{}
	for _, u := range users {
		ids = append(ids, u.ID)
		if u.RoleID != nil && !seenRole[*u.RoleID] {
			seenRole[*u.RoleID] = true
			roleIDs = append(roleIDs, *u.RoleID)
		}
	}

	roles := map[uint]orgRoleRef{}
	if len(roleIDs) > 0 {
		var rows []tables.TableRBACRole
		ctxQuery.Session(&gorm.Session{NewDB: true}).Where("id IN ?", roleIDs).Find(&rows)
		for _, r := range rows {
			roles[r.ID] = orgRoleRef{ID: r.ID, Name: r.Name, Description: r.Description, IsSystemRole: r.IsSystemRole}
		}
	}

	teamLinks := map[string][]orgTeamRef{}
	var uts []tables.TableGovernanceUserTeam
	ctxQuery.Session(&gorm.Session{NewDB: true}).Where("user_id IN ?", ids).Find(&uts)
	teamIDs := make([]string, 0, len(uts))
	for _, ut := range uts {
		teamIDs = append(teamIDs, ut.TeamID)
	}
	teamNames := map[string]string{}
	if len(teamIDs) > 0 {
		var teams []struct {
			ID   string
			Name string
		}
		ctxQuery.Session(&gorm.Session{NewDB: true}).Table("governance_teams").Select("id, name").Where("id IN ?", teamIDs).Scan(&teams)
		for _, t := range teams {
			teamNames[t.ID] = t.Name
		}
	}
	for _, ut := range uts {
		name := teamNames[ut.TeamID]
		if name == "" {
			name = ut.TeamID
		}
		teamLinks[ut.UserID] = append(teamLinks[ut.UserID], orgTeamRef{ID: ut.TeamID, Name: name, Source: ut.Source})
	}

	buLinks := map[string][]orgNameRef{}
	var bus []tables.TableBusinessUnitUser
	ctxQuery.Session(&gorm.Session{NewDB: true}).Where("user_id IN ?", ids).Find(&bus)
	buIDs := make([]string, 0, len(bus))
	for _, b := range bus {
		buIDs = append(buIDs, b.BusinessUnitID)
	}
	buNames := map[string]string{}
	if len(buIDs) > 0 {
		var units []tables.TableBusinessUnit
		ctxQuery.Session(&gorm.Session{NewDB: true}).Where("id IN ?", buIDs).Find(&units)
		for _, u := range units {
			buNames[u.ID] = u.Name
		}
	}
	for _, b := range bus {
		buLinks[b.UserID] = append(buLinks[b.UserID], orgNameRef{ID: b.BusinessUnitID, Name: buNames[b.BusinessUnitID]})
	}

	for _, u := range users {
		dto := orgUserDTO{
			ID: u.ID, Name: u.Name, Email: u.Email, IsServiceAccount: u.IsServiceAccount, RoleID: u.RoleID,
			CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
			Teams: nonNilTeamRefs(teamLinks[u.ID]), BusinessUnits: nonNilNameRefs(buLinks[u.ID]), AccessProfiles: []any{},
		}
		if u.RoleID != nil {
			if r, ok := roles[*u.RoleID]; ok {
				dto.Role = &r
			}
		}
		out = append(out, dto)
	}
	return out
}

func nonNilTeamRefs(v []orgTeamRef) []orgTeamRef {
	if v == nil {
		return []orgTeamRef{}
	}
	return v
}

func nonNilNameRefs(v []orgNameRef) []orgNameRef {
	if v == nil {
		return []orgNameRef{}
	}
	return v
}

func (h *OrgHandler) loadUserDTO(ctxQuery *gorm.DB, u tables.TableGovernanceUser) orgUserDTO {
	dtos := h.buildUserDTOs([]tables.TableGovernanceUser{u}, ctxQuery)
	if len(dtos) == 0 {
		return orgUserDTO{ID: u.ID, Name: u.Name, Email: u.Email, Teams: []orgTeamRef{}, BusinessUnits: []orgNameRef{}, AccessProfiles: []any{}}
	}
	return dtos[0]
}

func (h *OrgHandler) ensureGovernanceUser(id, name, email string) (*tables.TableGovernanceUser, error) {
	if strings.TrimSpace(id) == "" {
		id = uuid.NewString()
	}
	var existing tables.TableGovernanceUser
	err := h.db.Where("id = ?", id).First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	u := tables.TableGovernanceUser{ID: id, Name: strings.TrimSpace(name), Email: strings.TrimSpace(email)}
	if u.Name == "" {
		u.Name = u.Email
	}
	if err := h.db.Create(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (h *OrgHandler) listUsers(ctx *fasthttp.RequestCtx) {
	limit := orgQueryUint(ctx, "limit", 20)
	offset := orgQueryUint(ctx, "offset", 0)
	q := h.db.WithContext(ctx).Model(&tables.TableGovernanceUser{})

	if search := strings.TrimSpace(string(ctx.QueryArgs().Peek("search"))); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(email) LIKE ? OR LOWER(id) LIKE ?", like, like, like)
	}
	switch strings.TrimSpace(string(ctx.QueryArgs().Peek("user_type"))) {
	case "human":
		q = q.Where("is_service_account = ?", false)
	case "service_account":
		q = q.Where("is_service_account = ?", true)
	}
	if role := strings.TrimSpace(string(ctx.QueryArgs().Peek("role_id"))); role != "" {
		if role == "none" {
			q = q.Where("role_id IS NULL")
		} else if id, err := strconv.ParseUint(role, 10, 64); err == nil {
			q = q.Where("role_id = ?", uint(id))
		}
	}
	if teamID := strings.TrimSpace(string(ctx.QueryArgs().Peek("team_id"))); teamID != "" {
		q = q.Where("id IN (?)", h.db.Model(&tables.TableGovernanceUserTeam{}).Select("user_id").Where("team_id = ?", teamID))
	}
	if buID := strings.TrimSpace(string(ctx.QueryArgs().Peek("business_unit_id"))); buID != "" {
		q = q.Where("id IN (?)", h.db.Model(&tables.TableBusinessUnitUser{}).Select("user_id").Where("business_unit_id = ?", buID))
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list users")
		return
	}
	q = orgOrder(q, strings.TrimSpace(string(ctx.QueryArgs().Peek("sort_by"))), string(ctx.QueryArgs().Peek("sort_order")), "created_at", "desc", map[string]string{
		"name": "name", "email": "email", "created_at": "created_at", "updated_at": "updated_at",
	})
	var users []tables.TableGovernanceUser
	if err := q.Limit(limit).Offset(offset).Find(&users).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list users")
		return
	}
	dtos := h.buildUserDTOs(users, h.db.WithContext(ctx))
	SendJSON(ctx, map[string]any{
		"users": dtos, "count": len(dtos), "total_count": total, "limit": limit, "offset": offset,
	})
}

func (h *OrgHandler) createUser(ctx *fasthttp.RequestCtx) {
	var in struct {
		Name             string `json:"name"`
		Email            string `json:"email"`
		IsServiceAccount bool   `json:"is_service_account"`
		RoleID           *uint  `json:"role_id"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.TrimSpace(in.Email)
	if in.Name == "" && in.Email == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "name or email is required")
		return
	}
	if in.Email != "" {
		var existing tables.TableGovernanceUser
		if err := h.db.WithContext(ctx).Where("email = ?", in.Email).First(&existing).Error; err == nil {
			SendError(ctx, fasthttp.StatusConflict, "user with this email already exists")
			return
		}
	}
	if in.RoleID != nil {
		var role tables.TableRBACRole
		if err := h.db.WithContext(ctx).First(&role, *in.RoleID).Error; err != nil {
			SendError(ctx, fasthttp.StatusBadRequest, "role not found")
			return
		}
	}
	name := in.Name
	if name == "" {
		name = in.Email
	}
	u := tables.TableGovernanceUser{ID: uuid.NewString(), Name: name, Email: in.Email, IsServiceAccount: in.IsServiceAccount, RoleID: in.RoleID}
	if err := h.db.WithContext(ctx).Create(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create user")
		return
	}
	SendJSONWithStatus(ctx, map[string]any{"user": h.loadUserDTO(h.db.WithContext(ctx), u)}, fasthttp.StatusCreated)
}

func (h *OrgHandler) getUser(ctx *fasthttp.RequestCtx) {
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", orgPath(ctx, "user_id")).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	SendJSON(ctx, map[string]any{"user": h.loadUserDTO(h.db.WithContext(ctx), u)})
}

func (h *OrgHandler) getUserByEmail(ctx *fasthttp.RequestCtx) {
	email := orgPath(ctx, "email")
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("LOWER(email) = LOWER(?)", email).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	SendJSON(ctx, map[string]any{"user": h.loadUserDTO(h.db.WithContext(ctx), u)})
}

func (h *OrgHandler) updateUser(ctx *fasthttp.RequestCtx) {
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", orgPath(ctx, "user_id")).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	var in struct {
		Name             *string `json:"name"`
		Email            *string `json:"email"`
		IsServiceAccount *bool   `json:"is_service_account"`
		RoleID           *uint   `json:"role_id"`
		ClearRole        bool    `json:"clear_role"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	updates := map[string]any{}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		updates["name"] = strings.TrimSpace(*in.Name)
	}
	if in.Email != nil {
		email := strings.TrimSpace(*in.Email)
		if email != u.Email {
			var dup int64
			h.db.WithContext(ctx).Model(&tables.TableGovernanceUser{}).Where("LOWER(email) = LOWER(?) AND id <> ?", email, u.ID).Count(&dup)
			if dup > 0 {
				SendError(ctx, fasthttp.StatusConflict, "user with this email already exists")
				return
			}
		}
		updates["email"] = email
	}
	if in.IsServiceAccount != nil {
		updates["is_service_account"] = *in.IsServiceAccount
	}
	if in.ClearRole || (in.RoleID != nil && *in.RoleID == 0) {
		updates["role_id"] = nil
	} else if in.RoleID != nil {
		var role tables.TableRBACRole
		if err := h.db.WithContext(ctx).First(&role, *in.RoleID).Error; err != nil {
			SendError(ctx, fasthttp.StatusBadRequest, "role not found")
			return
		}
		updates["role_id"] = *in.RoleID
	}
	if len(updates) > 0 {
		if err := h.db.WithContext(ctx).Model(&u).Updates(updates).Error; err != nil {
			SendError(ctx, fasthttp.StatusInternalServerError, "failed to update user")
			return
		}
	}
	h.db.WithContext(ctx).Where("id = ?", u.ID).First(&u)
	SendJSON(ctx, map[string]any{"user": h.loadUserDTO(h.db.WithContext(ctx), u)})
}

func (h *OrgHandler) deleteUser(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "user_id")
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&tables.TableGovernanceUserTeam{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&tables.TableBusinessUnitUser{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&tables.TableProjectMember{}).Error; err != nil {
			return err
		}
		return tx.Delete(&u).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete user")
		return
	}
	SendJSON(ctx, map[string]any{"message": "user deleted", "redivision_job_ids": []string{}})
}

func (h *OrgHandler) assignUserRole(ctx *fasthttp.RequestCtx) {
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", orgPath(ctx, "user_id")).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	var in struct {
		RoleID *uint `json:"role_id"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	if in.RoleID == nil || *in.RoleID == 0 {
		if err := h.db.WithContext(ctx).Model(&u).Update("role_id", nil).Error; err != nil {
			SendError(ctx, fasthttp.StatusInternalServerError, "failed to update role")
			return
		}
		SendJSON(ctx, map[string]any{"message": "role updated"})
		return
	}
	var role tables.TableRBACRole
	if err := h.db.WithContext(ctx).First(&role, *in.RoleID).Error; err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "role not found")
		return
	}
	if err := h.db.WithContext(ctx).Model(&u).Update("role_id", role.ID).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to update role")
		return
	}
	SendJSON(ctx, map[string]any{"message": "role updated"})
}

func (h *OrgHandler) getUserTeams(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "user_id")
	var links []tables.TableGovernanceUserTeam
	if err := h.db.WithContext(ctx).Where("user_id = ?", id).Find(&links).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get user teams")
		return
	}
	ids := make([]string, 0, len(links))
	for _, l := range links {
		ids = append(ids, l.TeamID)
	}
	names := map[string]string{}
	if len(ids) > 0 {
		var teams []struct {
			ID   string
			Name string
		}
		h.db.WithContext(ctx).Table("governance_teams").Select("id, name").Where("id IN ?", ids).Scan(&teams)
		for _, t := range teams {
			names[t.ID] = t.Name
		}
	}
	out := make([]orgTeamRef, 0, len(links))
	for _, l := range links {
		name := names[l.TeamID]
		if name == "" {
			name = l.TeamID
		}
		out = append(out, orgTeamRef{ID: l.TeamID, Name: name, Source: l.Source})
	}
	SendJSON(ctx, map[string]any{"teams": out})
}

func (h *OrgHandler) setUserTeams(ctx *fasthttp.RequestCtx) {
	var u tables.TableGovernanceUser
	if err := h.db.WithContext(ctx).Where("id = ?", orgPath(ctx, "user_id")).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "user not found")
		return
	}
	var in struct {
		TeamIDs []string `json:"team_ids"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	seen := map[string]bool{}
	links := make([]tables.TableGovernanceUserTeam, 0, len(in.TeamIDs))
	for _, tid := range in.TeamIDs {
		tid = strings.TrimSpace(tid)
		if tid == "" || seen[tid] {
			continue
		}
		seen[tid] = true
		links = append(links, tables.TableGovernanceUserTeam{UserID: u.ID, TeamID: tid, Source: "manual"})
	}
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", u.ID).Delete(&tables.TableGovernanceUserTeam{}).Error; err != nil {
			return err
		}
		if len(links) == 0 {
			return nil
		}
		return tx.Create(&links).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to update user teams")
		return
	}
	SendJSON(ctx, map[string]any{"message": "teams updated"})
}

func (h *OrgHandler) mePermissions(ctx *fasthttp.RequestCtx) {
	var perms []tables.TableRBACPermission
	var roles []tables.TableRBACRole
	h.db.WithContext(ctx).Where("name = ?", "Administrator").Find(&roles)
	if len(roles) > 0 {
		h.db.WithContext(ctx).Table("rbac_permissions").
			Joins("JOIN rbac_role_permissions rp ON rp.permission_id = rbac_permissions.id").
			Where("rp.role_id = ?", roles[0].ID).Find(&perms)
	}
	out := map[string]map[string]bool{}
	for _, p := range perms {
		if out[p.Resource] == nil {
			out[p.Resource] = map[string]bool{}
		}
		out[p.Resource][p.Operation] = true
	}
	SendJSON(ctx, map[string]any{"permissions": out})
}

// ---- Business units ----

func (h *OrgHandler) listBusinessUnits(ctx *fasthttp.RequestCtx) {
	limit := orgQueryUint(ctx, "limit", 20)
	offset := orgQueryUint(ctx, "offset", 0)
	q := h.db.WithContext(ctx).Model(&tables.TableBusinessUnit{})
	if search := strings.TrimSpace(string(ctx.QueryArgs().Peek("search"))); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(id) LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list business units")
		return
	}
	q = orgOrder(q, strings.TrimSpace(string(ctx.QueryArgs().Peek("sort_by"))), string(ctx.QueryArgs().Peek("sort_order")), "created_at", "desc", map[string]string{
		"name": "name", "created_at": "created_at", "updated_at": "updated_at",
	})
	var units []tables.TableBusinessUnit
	if err := q.Limit(limit).Offset(offset).Find(&units).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list business units")
		return
	}
	ids := make([]string, 0, len(units))
	for _, u := range units {
		ids = append(ids, u.ID)
	}
	userCounts := map[string]int64{}
	if len(ids) > 0 {
		var rows []struct {
			BusinessUnitID string
			Total          int64
		}
		h.db.WithContext(ctx).Model(&tables.TableBusinessUnitUser{}).Select("business_unit_id, COUNT(*) AS total").
			Where("business_unit_id IN ?", ids).Group("business_unit_id").Scan(&rows)
		for _, r := range rows {
			userCounts[r.BusinessUnitID] = r.Total
		}
	}
	out := make([]map[string]any, 0, len(units))
	for _, u := range units {
		out = append(out, map[string]any{
			"id": u.ID, "name": u.Name, "user_count": userCounts[u.ID], "customer_count": 0,
			"created_at": u.CreatedAt, "updated_at": u.UpdatedAt,
		})
	}
	SendJSON(ctx, map[string]any{"business_units": out, "count": len(out), "total_count": total, "limit": limit, "offset": offset})
}

func (h *OrgHandler) createBusinessUnit(ctx *fasthttp.RequestCtx) {
	var in struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "name is required")
		return
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	var dup int64
	h.db.WithContext(ctx).Model(&tables.TableBusinessUnit{}).Where("name = ?", in.Name).Count(&dup)
	if dup > 0 {
		SendError(ctx, fasthttp.StatusConflict, "business unit with this name already exists")
		return
	}
	u := tables.TableBusinessUnit{ID: id, Name: in.Name}
	if err := h.db.WithContext(ctx).Create(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create business unit")
		return
	}
	SendJSONWithStatus(ctx, map[string]any{"id": u.ID, "name": u.Name}, fasthttp.StatusCreated)
}

func (h *OrgHandler) getBusinessUnit(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	var u tables.TableBusinessUnit
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "business unit not found")
		return
	}
	var userCount int64
	h.db.WithContext(ctx).Model(&tables.TableBusinessUnitUser{}).Where("business_unit_id = ?", id).Count(&userCount)
	SendJSON(ctx, map[string]any{
		"id": u.ID, "name": u.Name, "user_count": userCount, "budget": nil, "rate_limit": nil,
		"created_at": u.CreatedAt, "updated_at": u.UpdatedAt,
	})
}

func (h *OrgHandler) updateBusinessUnit(ctx *fasthttp.RequestCtx) {
	var u tables.TableBusinessUnit
	if err := h.db.WithContext(ctx).Where("id = ?", orgPath(ctx, "id")).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "business unit not found")
		return
	}
	var in struct {
		Name *string `json:"name"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			SendError(ctx, fasthttp.StatusBadRequest, "name cannot be empty")
			return
		}
		var dup int64
		h.db.WithContext(ctx).Model(&tables.TableBusinessUnit{}).Where("name = ? AND id <> ?", name, u.ID).Count(&dup)
		if dup > 0 {
			SendError(ctx, fasthttp.StatusConflict, "business unit with this name already exists")
			return
		}
		if err := h.db.WithContext(ctx).Model(&u).Update("name", name).Error; err != nil {
			SendError(ctx, fasthttp.StatusInternalServerError, "failed to update business unit")
			return
		}
		u.Name = name
	}
	SendJSON(ctx, map[string]any{"id": u.ID, "name": u.Name})
}

func (h *OrgHandler) deleteBusinessUnit(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	var u tables.TableBusinessUnit
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "business unit not found")
		return
	}
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("business_unit_id = ?", id).Delete(&tables.TableBusinessUnitUser{}).Error; err != nil {
			return err
		}
		return tx.Delete(&u).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete business unit")
		return
	}
	SendJSON(ctx, map[string]any{"message": "business unit deleted"})
}

func (h *OrgHandler) listBusinessUnitUsers(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	var u tables.TableBusinessUnit
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "business unit not found")
		return
	}
	limit := orgQueryUint(ctx, "limit", 20)
	offset := orgQueryUint(ctx, "offset", 0)
	q := h.db.WithContext(ctx).Table("business_unit_users bu").
		Select("bu.user_id AS id, COALESCE(gu.name, '') AS name, COALESCE(gu.email, '') AS email, bu.source AS source").
		Joins("LEFT JOIN governance_users gu ON gu.id = bu.user_id").
		Where("bu.business_unit_id = ?", id)
	if search := strings.TrimSpace(string(ctx.QueryArgs().Peek("search"))); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		q = q.Where("LOWER(gu.name) LIKE ? OR LOWER(gu.email) LIKE ? OR LOWER(bu.user_id) LIKE ?", like, like, like)
	}
	var total int64
	q.Count(&total)
	var users []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Email  string `json:"email"`
		Source string `json:"source"`
	}
	if err := q.Order("name asc, id asc").Limit(limit).Offset(offset).Scan(&users).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list business unit users")
		return
	}
	if users == nil {
		users = []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Email  string `json:"email"`
			Source string `json:"source"`
		}{}
	}
	SendJSON(ctx, map[string]any{"users": users, "count": len(users), "total_count": total, "limit": limit, "offset": offset})
}

func (h *OrgHandler) addBusinessUnitUser(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	var u tables.TableBusinessUnit
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "business unit not found")
		return
	}
	var in struct {
		UserID string `json:"user_id"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	in.UserID = strings.TrimSpace(in.UserID)
	if in.UserID == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "user_id is required")
		return
	}
	link := tables.TableBusinessUnitUser{BusinessUnitID: id, UserID: in.UserID, Source: "manual"}
	if err := h.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&link).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to add user to business unit")
		return
	}
	SendJSONWithStatus(ctx, map[string]any{"message": "user added to business unit"}, fasthttp.StatusCreated)
}

func (h *OrgHandler) removeBusinessUnitUser(ctx *fasthttp.RequestCtx) {
	res := h.db.WithContext(ctx).Where("business_unit_id = ? AND user_id = ?", orgPath(ctx, "id"), orgPath(ctx, "user_id")).
		Delete(&tables.TableBusinessUnitUser{})
	if res.Error != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to remove user from business unit")
		return
	}
	SendJSON(ctx, map[string]any{"message": "user removed from business unit"})
}

// ---- Projects ----

func (h *OrgHandler) projectDTO(p tables.TableProject) map[string]any {
	var members []tables.TableProjectMember
	h.db.Where("project_id = ?", p.ID).Find(&members)
	return map[string]any{
		"id": p.ID, "name": p.Name, "description": p.Description, "is_active": p.IsActive, "expires_at": p.ExpiresAt,
		"access_rule": p.AccessRule, "membership_mode": p.MembershipMode, "accounting_mode": "", "split_policy": "",
		"calendar_aligned": false, "allow_all_providers": true, "disable_content_logging": false,
		"budgets": nil, "rate_limit": nil, "provider_configs": nil, "mcp_configs": nil, "virtual_mcps": nil,
		"relay_configs": nil, "relay_grants": nil, "members": members,
		"created_by_user_id": p.CreatedByUserID, "created_at": p.CreatedAt, "updated_at": p.UpdatedAt,
	}
}

func (h *OrgHandler) listProjects(ctx *fasthttp.RequestCtx) {
	limit := orgQueryUint(ctx, "limit", 20)
	offset := orgQueryUint(ctx, "offset", 0)
	page := orgQueryUint(ctx, "page", 0)
	if offset == 0 && page > 1 {
		offset = (page - 1) * limit
	}
	q := h.db.WithContext(ctx).Model(&tables.TableProject{})
	if search := strings.TrimSpace(string(ctx.QueryArgs().Peek("search"))); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ?", like, like)
	}
	switch strings.TrimSpace(string(ctx.QueryArgs().Peek("is_active"))) {
	case "true":
		q = q.Where("is_active = ?", true)
	case "false":
		q = q.Where("is_active = ?", false)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list projects")
		return
	}
	var projects []tables.TableProject
	if err := q.Order("created_at desc").Limit(limit).Offset(offset).Find(&projects).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list projects")
		return
	}
	out := make([]map[string]any, 0, len(projects))
	for _, p := range projects {
		out = append(out, h.projectDTO(p))
	}
	SendJSON(ctx, map[string]any{"projects": out, "pagination": map[string]any{"total": total, "limit": limit, "offset": offset}})
}

func (h *OrgHandler) createProject(ctx *fasthttp.RequestCtx) {
	var in struct {
		Name          string     `json:"name"`
		Description   string     `json:"description"`
		IsActive      *bool      `json:"is_active"`
		ExpiresAt     *time.Time `json:"expires_at"`
		AccessRule    string     `json:"access_rule"`
		MembershipMode string    `json:"membership_mode"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "name is required")
		return
	}
	accessRule := in.AccessRule
	if accessRule != "union" && accessRule != "intersect" {
		accessRule = "union"
	}
	mode := in.MembershipMode
	if mode != "open" && mode != "explicit" {
		mode = "open"
	}
	var dup int64
	h.db.WithContext(ctx).Model(&tables.TableProject{}).Where("name = ?", in.Name).Count(&dup)
	if dup > 0 {
		SendError(ctx, fasthttp.StatusConflict, "project with this name already exists")
		return
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	p := tables.TableProject{
		ID: uuid.NewString(), Name: in.Name, Description: in.Description, IsActive: active, ExpiresAt: in.ExpiresAt,
		AccessRule: accessRule, MembershipMode: mode,
	}
	if err := h.db.WithContext(ctx).Create(&p).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create project")
		return
	}
	SendJSONWithStatus(ctx, map[string]any{"project": h.projectDTO(p)}, fasthttp.StatusCreated)
}

func (h *OrgHandler) getProject(ctx *fasthttp.RequestCtx) {
	var p tables.TableProject
	if err := h.db.WithContext(ctx).Where("id = ?", orgPath(ctx, "id")).First(&p).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "project not found")
		return
	}
	SendJSON(ctx, map[string]any{"project": h.projectDTO(p)})
}

func (h *OrgHandler) updateProject(ctx *fasthttp.RequestCtx) {
	var p tables.TableProject
	if err := h.db.WithContext(ctx).Where("id = ?", orgPath(ctx, "id")).First(&p).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "project not found")
		return
	}
	var in struct {
		Name           *string    `json:"name"`
		Description    *string    `json:"description"`
		IsActive       *bool      `json:"is_active"`
		ExpiresAt      *time.Time `json:"expires_at"`
		AccessRule     *string    `json:"access_rule"`
		MembershipMode *string    `json:"membership_mode"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	updates := map[string]any{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			SendError(ctx, fasthttp.StatusBadRequest, "name cannot be empty")
			return
		}
		var dup int64
		h.db.WithContext(ctx).Model(&tables.TableProject{}).Where("name = ? AND id <> ?", name, p.ID).Count(&dup)
		if dup > 0 {
			SendError(ctx, fasthttp.StatusConflict, "project with this name already exists")
			return
		}
		updates["name"] = name
	}
	if in.Description != nil {
		updates["description"] = *in.Description
	}
	if in.IsActive != nil {
		updates["is_active"] = *in.IsActive
	}
	if in.ExpiresAt != nil {
		updates["expires_at"] = in.ExpiresAt
	}
	if in.AccessRule != nil && (*in.AccessRule == "union" || *in.AccessRule == "intersect") {
		updates["access_rule"] = *in.AccessRule
	}
	if in.MembershipMode != nil && (*in.MembershipMode == "open" || *in.MembershipMode == "explicit") {
		updates["membership_mode"] = *in.MembershipMode
	}
	if len(updates) > 0 {
		if err := h.db.WithContext(ctx).Model(&p).Updates(updates).Error; err != nil {
			SendError(ctx, fasthttp.StatusInternalServerError, "failed to update project")
			return
		}
	}
	h.db.WithContext(ctx).Where("id = ?", p.ID).First(&p)
	SendJSON(ctx, map[string]any{"project": h.projectDTO(p), "redivision_job_id": nil})
}

func (h *OrgHandler) deleteProject(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	var p tables.TableProject
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&p).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "project not found")
		return
	}
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ?", id).Delete(&tables.TableProjectMember{}).Error; err != nil {
			return err
		}
		return tx.Delete(&p).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete project")
		return
	}
	SendJSON(ctx, map[string]any{"message": "project deleted"})
}

type orgProjectMemberDTO struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	UserName   string    `json:"user_name"`
	UserEmail  string    `json:"user_email"`
	Shares     any       `json:"budget_shares"`
	RateShares any       `json:"rate_limit_shares"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (h *OrgHandler) listProjectMembers(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	var p tables.TableProject
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&p).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "project not found")
		return
	}
	var rows []struct {
		ID        string
		UserID    string
		Name      string
		Email     string
		CreatedAt time.Time
		UpdatedAt time.Time
	}
	if err := h.db.WithContext(ctx).Table("governance_project_members m").
		Select("m.id, m.user_id, COALESCE(gu.name, '') AS name, COALESCE(gu.email, '') AS email, m.created_at, m.updated_at").
		Joins("LEFT JOIN governance_users gu ON gu.id = m.user_id").
		Where("m.project_id = ?", id).Order("m.created_at asc").Scan(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list project members")
		return
	}
	out := make([]orgProjectMemberDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, orgProjectMemberDTO{
			ID: r.ID, UserID: r.UserID, UserName: r.Name, UserEmail: r.Email,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
	}
	SendJSON(ctx, map[string]any{"members": out})
}

func (h *OrgHandler) addProjectMembers(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	var p tables.TableProject
	if err := h.db.WithContext(ctx).Where("id = ?", id).First(&p).Error; err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "project not found")
		return
	}
	var in struct {
		Members []struct {
			UserID string `json:"user_id"`
		} `json:"members"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	members := make([]tables.TableProjectMember, 0, len(in.Members))
	for _, m := range in.Members {
		uid := strings.TrimSpace(m.UserID)
		if uid == "" {
			continue
		}
		var existing tables.TableProjectMember
		if err := h.db.WithContext(ctx).Where("project_id = ? AND user_id = ?", id, uid).First(&existing).Error; err == nil {
			continue
		}
		members = append(members, tables.TableProjectMember{ID: uuid.NewString(), ProjectID: id, UserID: uid})
	}
	if len(members) > 0 {
		if err := h.db.WithContext(ctx).Create(&members).Error; err != nil {
			SendError(ctx, fasthttp.StatusInternalServerError, "failed to add project members")
			return
		}
	}
	SendJSONWithStatus(ctx, map[string]any{"message": "members added", "redivision_job_id": nil}, fasthttp.StatusCreated)
}

func (h *OrgHandler) removeProjectMember(ctx *fasthttp.RequestCtx) {
	id := orgPath(ctx, "id")
	memberID := orgPath(ctx, "member_id")
	var m tables.TableProjectMember
	err := h.db.WithContext(ctx).Where("project_id = ? AND (id = ? OR user_id = ?)", id, memberID, memberID).First(&m).Error
	if err != nil {
		SendError(ctx, fasthttp.StatusNotFound, "member not found")
		return
	}
	if err := h.db.WithContext(ctx).Delete(&m).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to remove project member")
		return
	}
	SendJSON(ctx, map[string]any{"message": "member removed", "redivision_job_id": nil})
}

// ---- RBAC ----

func (h *OrgHandler) listRoles(ctx *fasthttp.RequestCtx) {
	var roles []tables.TableRBACRole
	if err := h.db.WithContext(ctx).Order("id asc").Find(&roles).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list roles")
		return
	}
	if roles == nil {
		roles = []tables.TableRBACRole{}
	}
	SendJSON(ctx, map[string]any{"roles": roles})
}

func (h *OrgHandler) createRole(ctx *fasthttp.RequestCtx) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		DAC         string `json:"dac"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "name is required")
		return
	}
	if in.DAC == "" {
		in.DAC = "own-data"
	}
	if !orgRBACDAC[in.DAC] {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid dac")
		return
	}
	var dup int64
	h.db.WithContext(ctx).Model(&tables.TableRBACRole{}).Where("name = ?", in.Name).Count(&dup)
	if dup > 0 {
		SendError(ctx, fasthttp.StatusConflict, "role with this name already exists")
		return
	}
	role := tables.TableRBACRole{Name: in.Name, Description: in.Description, DAC: in.DAC}
	if err := h.db.WithContext(ctx).Create(&role).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create role")
		return
	}
	SendJSONWithStatus(ctx, map[string]any{"role": role}, fasthttp.StatusCreated)
}

func (h *OrgHandler) getRole(ctx *fasthttp.RequestCtx) {
	var role tables.TableRBACRole
	id, err := strconv.ParseUint(orgPath(ctx, "id"), 10, 64)
	if err != nil || h.db.WithContext(ctx).First(&role, uint(id)).Error != nil {
		SendError(ctx, fasthttp.StatusNotFound, "role not found")
		return
	}
	SendJSON(ctx, map[string]any{"role": role})
}

func (h *OrgHandler) updateRole(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseUint(orgPath(ctx, "id"), 10, 64)
	var role tables.TableRBACRole
	if err != nil || h.db.WithContext(ctx).First(&role, uint(id)).Error != nil {
		SendError(ctx, fasthttp.StatusNotFound, "role not found")
		return
	}
	var in struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		DAC         *string `json:"dac"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	updates := map[string]any{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			SendError(ctx, fasthttp.StatusBadRequest, "name cannot be empty")
			return
		}
		var dup int64
		h.db.WithContext(ctx).Model(&tables.TableRBACRole{}).Where("name = ? AND id <> ?", name, role.ID).Count(&dup)
		if dup > 0 {
			SendError(ctx, fasthttp.StatusConflict, "role with this name already exists")
			return
		}
		updates["name"] = name
	}
	if in.Description != nil {
		updates["description"] = *in.Description
	}
	if in.DAC != nil {
		if !orgRBACDAC[*in.DAC] {
			SendError(ctx, fasthttp.StatusBadRequest, "invalid dac")
			return
		}
		updates["dac"] = *in.DAC
	}
	if len(updates) > 0 {
		if err := h.db.WithContext(ctx).Model(&role).Updates(updates).Error; err != nil {
			SendError(ctx, fasthttp.StatusInternalServerError, "failed to update role")
			return
		}
	}
	h.db.WithContext(ctx).First(&role, role.ID)
	SendJSON(ctx, map[string]any{"role": role})
}

func (h *OrgHandler) deleteRole(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseUint(orgPath(ctx, "id"), 10, 64)
	var role tables.TableRBACRole
	if err != nil || h.db.WithContext(ctx).First(&role, uint(id)).Error != nil {
		SendError(ctx, fasthttp.StatusNotFound, "role not found")
		return
	}
	if role.IsSystemRole {
		SendError(ctx, fasthttp.StatusBadRequest, "system roles cannot be deleted")
		return
	}
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", role.ID).Delete(&tables.TableRBACRolePermission{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&tables.TableGovernanceUser{}).Where("role_id = ?", role.ID).Update("role_id", nil).Error; err != nil {
			return err
		}
		return tx.Delete(&role).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete role")
		return
	}
	SendJSON(ctx, map[string]any{"message": "role deleted"})
}

func (h *OrgHandler) getRolePermissions(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseUint(orgPath(ctx, "id"), 10, 64)
	var role tables.TableRBACRole
	if err != nil || h.db.WithContext(ctx).First(&role, uint(id)).Error != nil {
		SendError(ctx, fasthttp.StatusNotFound, "role not found")
		return
	}
	var perms []tables.TableRBACPermission
	if err := h.db.WithContext(ctx).Table("rbac_permissions p").
		Joins("JOIN rbac_role_permissions rp ON rp.permission_id = p.id").
		Where("rp.role_id = ?", role.ID).Order("p.resource asc, p.operation asc").Find(&perms).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get role permissions")
		return
	}
	if perms == nil {
		perms = []tables.TableRBACPermission{}
	}
	SendJSON(ctx, map[string]any{"permissions": perms})
}

func (h *OrgHandler) setRolePermissions(ctx *fasthttp.RequestCtx) {
	id, err := strconv.ParseUint(orgPath(ctx, "id"), 10, 64)
	var role tables.TableRBACRole
	if err != nil || h.db.WithContext(ctx).First(&role, uint(id)).Error != nil {
		SendError(ctx, fasthttp.StatusNotFound, "role not found")
		return
	}
	var in struct {
		PermissionIDs []uint `json:"permission_ids"`
		Permissions   []struct {
			Resource  string `json:"resource"`
			Operation string `json:"operation"`
		} `json:"permissions"`
	}
	if !orgBody(ctx, &in) {
		return
	}
	var permIDs []uint
	if len(in.Permissions) > 0 {
		keys := make([]string, 0, len(in.Permissions))
		for _, p := range in.Permissions {
			if p.Resource == "" || p.Operation == "" {
				continue
			}
			keys = append(keys, p.Resource+"\x00"+p.Operation)
		}
		if len(keys) > 0 {
			var found []tables.TableRBACPermission
			if err := h.db.WithContext(ctx).Find(&found).Error; err != nil {
				SendError(ctx, fasthttp.StatusInternalServerError, "failed to load permissions")
				return
			}
			want := map[string]bool{}
			for _, k := range keys {
				want[k] = true
			}
			for _, p := range found {
				if want[p.Resource+"\x00"+p.Operation] {
					permIDs = append(permIDs, p.ID)
				}
			}
		}
	} else {
		permIDs = in.PermissionIDs
	}
	seen := map[uint]bool{}
	links := make([]tables.TableRBACRolePermission, 0, len(permIDs))
	for _, pid := range permIDs {
		if pid == 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		links = append(links, tables.TableRBACRolePermission{RoleID: role.ID, PermissionID: pid})
	}
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", role.ID).Delete(&tables.TableRBACRolePermission{}).Error; err != nil {
			return err
		}
		if len(links) == 0 {
			return nil
		}
		return tx.Create(&links).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to update role permissions")
		return
	}
	SendJSON(ctx, map[string]any{"message": "permissions updated"})
}

func (h *OrgHandler) listPermissions(ctx *fasthttp.RequestCtx) {
	var perms []tables.TableRBACPermission
	if err := h.db.WithContext(ctx).Order("resource asc, operation asc").Find(&perms).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list permissions")
		return
	}
	if perms == nil {
		perms = []tables.TableRBACPermission{}
	}
	SendJSON(ctx, map[string]any{"permissions": perms})
}

func (h *OrgHandler) listRBACResources(ctx *fasthttp.RequestCtx) {
	SendJSON(ctx, map[string]any{"resources": orgRBACResources})
}

func (h *OrgHandler) listRBACOperations(ctx *fasthttp.RequestCtx) {
	SendJSON(ctx, map[string]any{"operations": orgRBACOperations})
}
