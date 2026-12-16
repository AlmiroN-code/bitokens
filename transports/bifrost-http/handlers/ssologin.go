package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/fasthttp/router"
	"github.com/google/uuid"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
)

// ConfigSSOLoginKey stores the dashboard SSO login config in governance_config.
const ConfigSSOLoginKey = "sso_login_config"

const (
	ssoStateCookie = "bf_sso_state"
	ssoStateTTL    = 10 * time.Minute
	ssoSessionTTL  = 24 * time.Hour
)

// SSOLoginConfig is the operator-configured OIDC dashboard login. The client secret is
// kept in plaintext alongside the admin password hash, matching GetAuthConfig.
type SSOLoginConfig struct {
	Enabled             bool     `json:"enabled"`
	DisplayName         string   `json:"display_name"`
	IssuerURL           string   `json:"issuer_url"`
	ClientID            string   `json:"client_id"`
	ClientSecret        string   `json:"client_secret"`
	Scopes              []string `json:"scopes"`
	AllowedEmails       []string `json:"allowed_emails"`
	AllowedDomains      []string `json:"allowed_domains"`
	GroupClaim          string   `json:"group_claim"`
	AllowedGroups       []string `json:"allowed_groups"`
	RedirectURL         string   `json:"redirect_url"`
	AllowPasswordLogin  bool     `json:"allow_password_login"`
	DefaultRole         string   `json:"default_role"`
	AdminGroups         []string `json:"admin_groups"`
	Audience            string   `json:"audience"`
}

type oidcDiscovery struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	Issuer                string `json:"issuer"`
}

type ssoState struct {
	Nonce     string
	Verifier  string
	Next      string
	CreatedAt time.Time
}

// SSOLoginHandler implements OIDC (authorization code + PKCE) login for the dashboard.
type SSOLoginHandler struct {
	store  configstore.ConfigStore
	client *http.Client
	audit  *AuditHandler

	mu          sync.Mutex
	states      map[string]ssoState
	discovery   *oidcDiscovery
	discoveryAt time.Time
}

func NewSSOLoginHandler(store configstore.ConfigStore) *SSOLoginHandler {
	return &SSOLoginHandler{
		store:  store,
		client: &http.Client{Timeout: 15 * time.Second},
		states: make(map[string]ssoState),
	}
}

func (h *SSOLoginHandler) LoadConfig(ctx context.Context) (*SSOLoginConfig, error) {
	if h.store == nil {
		return nil, nil
	}
	row, err := h.store.GetConfig(ctx, ConfigSSOLoginKey)
	if err != nil {
		if errors.Is(err, configstore.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if row == nil || row.Value == "" {
		return nil, nil
	}
	raw := row.Value
	var cfg SSOLoginConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", ConfigSSOLoginKey, err)
	}
	return &cfg, nil
}

func (h *SSOLoginHandler) SaveConfig(ctx context.Context, cfg *SSOLoginConfig) error {
	if h.store == nil {
		return fmt.Errorf("config store is not available")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := h.store.UpdateConfig(ctx, &tables.TableGovernanceConfig{Key: ConfigSSOLoginKey, Value: string(raw)}); err != nil {
		return err
	}
	h.mu.Lock()
	h.discovery = nil
	h.mu.Unlock()
	return nil
}

func (h *SSOLoginHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	r.GET("/api/sso/config", lib.ChainMiddlewares(h.getPublicConfig, middlewares...))
	r.GET("/api/sso/login", h.login)
	r.GET("/api/sso/callback", h.callback)
	r.PUT("/api/sso/admin/config", lib.ChainMiddlewares(h.putAdminConfig, middlewares...))
}

func (h *SSOLoginHandler) SetAuditHandler(a *AuditHandler) {
	h.audit = a
}

func (h *SSOLoginHandler) recordAudit(ctx *fasthttp.RequestCtx, action, actor, status string, details any) {
	if h.audit == nil {
		return
	}
	var detailsJSON string
	if details != nil {
		if b, err := json.Marshal(details); err == nil {
			detailsJSON = string(b)
		}
	}
	h.audit.RecordEntry(&tables.TableAuditLog{
		Timestamp:    time.Now().UTC(),
		Actor:        actor,
		ActorType:    "sso",
		Action:       action,
		ResourceType: "sso",
		ResourceName: "sso",
		Status:       status,
		Details:      detailsJSON,
		Method:       string(ctx.Method()),
		Path:         string(ctx.Request.URI().PathOriginal()),
		StatusCode:   ctx.Response.StatusCode(),
		IP:           string(ctx.RemoteIP()),
		UserAgent:    string(ctx.Request.Header.UserAgent()),
	})
}

func (h *SSOLoginHandler) getPublicConfig(ctx *fasthttp.RequestCtx) {
	cfg, err := h.LoadConfig(context.Background())
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	if cfg == nil || !cfg.Enabled {
		SendJSON(ctx, map[string]any{"enabled": false})
		return
	}
	name := cfg.DisplayName
	if name == "" {
		name = "SSO"
	}
	SendJSON(ctx, map[string]any{"enabled": true, "display_name": name})
}

func (h *SSOLoginHandler) putAdminConfig(ctx *fasthttp.RequestCtx) {
	var cfg SSOLoginConfig
	if err := json.Unmarshal(ctx.PostBody(), &cfg); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request payload")
		return
	}
	if cfg.Enabled {
		if cfg.IssuerURL == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
			SendError(ctx, fasthttp.StatusBadRequest, "issuer_url, client_id and client_secret are required")
			return
		}
	}
	if err := h.SaveConfig(context.Background(), &cfg); err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	h.recordAudit(ctx, "sso.config_updated", "", "success", map[string]any{"enabled": cfg.Enabled, "issuer_url": cfg.IssuerURL, "client_id": cfg.ClientID, "display_name": cfg.DisplayName})
	SendJSON(ctx, map[string]any{"message": "sso config saved"})
}

func (h *SSOLoginHandler) discover(ctx context.Context, cfg *SSOLoginConfig) (*oidcDiscovery, error) {
	h.mu.Lock()
	if h.discovery != nil && time.Since(h.discoveryAt) < 10*time.Minute {
		d := h.discovery
		h.mu.Unlock()
		return d, nil
	}
	h.mu.Unlock()
	url := strings.TrimRight(cfg.IssuerURL, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oidc discovery returned status %d", resp.StatusCode)
	}
	var d oidcDiscovery
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil {
		return nil, fmt.Errorf("invalid oidc discovery document: %w", err)
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" {
		return nil, fmt.Errorf("oidc discovery document is missing required endpoints")
	}
	h.mu.Lock()
	h.discovery = &d
	h.discoveryAt = time.Now()
	h.mu.Unlock()
	return &d, nil
}

func (h *SSOLoginHandler) redirectURL(ctx *fasthttp.RequestCtx, cfg *SSOLoginConfig) string {
	if cfg.RedirectURL != "" {
		return cfg.RedirectURL
	}
	scheme := "http"
	if lib.RequestIsHTTPS(ctx) {
		scheme = "https"
	}
	return scheme + "://" + string(ctx.Request.Host()) + "/api/sso/callback"
}

func (h *SSOLoginHandler) login(ctx *fasthttp.RequestCtx) {
	cfg, err := h.LoadConfig(context.Background())
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	if cfg == nil || !cfg.Enabled {
		SendError(ctx, fasthttp.StatusNotFound, "SSO login is not enabled")
		return
	}
	d, err := h.discover(context.Background(), cfg)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadGateway, err.Error())
		return
	}
	bytesOf := func(n int) string {
		b := make([]byte, n)
		_, _ = rand.Read(b)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	stateID, nonce, verifier := bytesOf(24), bytesOf(24), bytesOf(48)
	challenge := pkceS256(verifier)
	next := sanitizeNextPath(string(ctx.QueryArgs().Peek("next")))

	now := time.Now()
	h.mu.Lock()
	for k, v := range h.states {
		if now.Sub(v.CreatedAt) > ssoStateTTL {
			delete(h.states, k)
		}
	}
	h.states[stateID] = ssoState{Nonce: nonce, Verifier: verifier, Next: next, CreatedAt: now}
	h.mu.Unlock()

	setSSOStateCookie(ctx, stateID, time.Now().Add(ssoStateTTL))

	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{"openid", "email", "profile"}
	}
	q := "response_type=code" +
		"&client_id=" + urlQueryEscape(cfg.ClientID) +
		"&redirect_uri=" + urlQueryEscape(h.redirectURL(ctx, cfg)) +
		"&scope=" + urlQueryEscape(strings.Join(scopes, " ")) +
		"&state=" + urlQueryEscape(stateID) +
		"&nonce=" + urlQueryEscape(nonce) +
		"&code_challenge=" + urlQueryEscape(challenge) +
		"&code_challenge_method=S256"
	if cfg.Audience != "" {
		q += "&audience=" + urlQueryEscape(cfg.Audience)
	}
	sep := "?"
	if strings.Contains(d.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	ctx.Redirect(d.AuthorizationEndpoint+sep+q, fasthttp.StatusFound)
}

func (h *SSOLoginHandler) callback(ctx *fasthttp.RequestCtx) {
	cfg, err := h.LoadConfig(context.Background())
	if err != nil || cfg == nil || !cfg.Enabled {
		SendError(ctx, fasthttp.StatusNotFound, "SSO login is not enabled")
		return
	}
	if errMsg := string(ctx.QueryArgs().Peek("error")); errMsg != "" {
		SendError(ctx, fasthttp.StatusUnauthorized, "sso provider error: "+errMsg)
		return
	}
	code := string(ctx.QueryArgs().Peek("code"))
	stateID := string(ctx.QueryArgs().Peek("state"))
	cookieState := string(ctx.Request.Header.Cookie(ssoStateCookie))
	if code == "" || stateID == "" || cookieState == "" || subtle.ConstantTimeCompare([]byte(stateID), []byte(cookieState)) != 1 {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid sso state")
		return
	}
	h.mu.Lock()
	st, ok := h.states[stateID]
	delete(h.states, stateID)
	h.mu.Unlock()
	if !ok || time.Since(st.CreatedAt) > ssoStateTTL {
		SendError(ctx, fasthttp.StatusBadRequest, "sso state expired")
		return
	}
	setSSOStateCookie(ctx, "", time.Now().Add(-time.Hour))

	d, err := h.discover(context.Background(), cfg)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadGateway, err.Error())
		return
	}
	claims, err := h.exchangeAndFetchClaims(context.Background(), cfg, d, code, st.Verifier, h.redirectURL(ctx, cfg))
	if err != nil {
		SendError(ctx, fasthttp.StatusUnauthorized, err.Error())
		return
	}
	if err := checkSSOClaims(cfg, claims, st.Nonce); err != nil {
		SendError(ctx, fasthttp.StatusForbidden, err.Error())
		return
	}

	token := uuid.New().String()
	now := time.Now()
	session := &tables.SessionsTable{
		Token:     token,
		ExpiresAt: now.Add(ssoSessionTTL),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := h.store.CreateSession(context.Background(), session); err != nil {
		h.recordAudit(ctx, "sso.login", ssoActorName(claims), "failed", nil)
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create session")
		return
	}
	setSessionTokenCookie(ctx, token, now.Add(ssoSessionTTL))
	h.recordAudit(ctx, "sso.login", ssoActorName(claims), "success", nil)
	next := st.Next
	if next == "" {
		next = "/"
	}
	ctx.Redirect(next, fasthttp.StatusFound)
}

func (h *SSOLoginHandler) exchangeAndFetchClaims(ctx context.Context, cfg *SSOLoginConfig, d *oidcDiscovery, code, verifier, redirect string) (map[string]any, error) {
	form := "grant_type=authorization_code" +
		"&code=" + urlQueryEscape(code) +
		"&redirect_uri=" + urlQueryEscape(redirect) +
		"&client_id=" + urlQueryEscape(cfg.ClientID) +
		"&client_secret=" + urlQueryEscape(cfg.ClientSecret) +
		"&code_verifier=" + urlQueryEscape(verifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token exchange failed with status %d", resp.StatusCode)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return nil, fmt.Errorf("invalid token response")
	}
	claims := decodeJWTClaims(tok.IDToken)
	if len(claims) == 0 && d.UserinfoEndpoint != "" && tok.AccessToken != "" {
		claims, _ = h.fetchUserinfo(ctx, d.UserinfoEndpoint, tok.AccessToken)
	}
	if len(claims) == 0 {
		return nil, fmt.Errorf("could not determine user identity from provider")
	}
	return claims, nil
}

func (h *SSOLoginHandler) fetchUserinfo(ctx context.Context, endpoint, accessToken string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo returned status %d", resp.StatusCode)
	}
	var claims map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&claims); err != nil {
		return nil, err
	}
	return claims, nil
}

func checkSSOClaims(cfg *SSOLoginConfig, claims map[string]any, nonce string) error {
	email := strings.ToLower(claimString(claims, "email"))
	if email == "" {
		return fmt.Errorf("sso provider did not return an email")
	}
	if nonce != "" {
		if n := claimString(claims, "nonce"); n != "" && n != nonce {
			return fmt.Errorf("invalid sso nonce")
		}
	}
	if len(cfg.AllowedEmails) > 0 && !containsFold(cfg.AllowedEmails, email) {
		return fmt.Errorf("email is not allowed")
	}
	if len(cfg.AllowedDomains) > 0 {
		domain := ""
		if at := strings.LastIndex(email, "@"); at >= 0 {
			domain = email[at+1:]
		}
		if !containsFold(cfg.AllowedDomains, domain) {
			return fmt.Errorf("email domain is not allowed")
		}
	}
	if len(cfg.AllowedGroups) > 0 {
		groups := claimList(claims, cfg.GroupClaim)
		matched := false
		for _, g := range groups {
			if containsFold(cfg.AllowedGroups, g) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("user is not in an allowed group")
		}
	}
	return nil
}

func ssoActorName(claims map[string]any) string {
	for _, k := range []string{"preferred_username", "email", "sub"} {
		if v := claimString(claims, k); v != "" {
			return v
		}
	}
	return "sso"
}

func claimString(claims map[string]any, key string) string {
	v, ok := claims[key]
	if !ok {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func claimList(claims map[string]any, key string) []string {
	if key == "" {
		key = "groups"
	}
	v, ok := claims[key]
	if !ok {
		return nil
	}
	var out []string
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	case string:
		out = append(out, t)
	}
	return out
}

func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(value)) {
			return true
		}
	}
	return false
}

func decodeJWTClaims(jwt string) map[string]any {
	parts := strings.Split(jwt, ".")
	if len(parts) < 2 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil
	}
	return claims
}

func pkceS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func urlQueryEscape(s string) string { return url.QueryEscape(s) }

func sanitizeNextPath(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") {
		return "/"
	}
	return next
}

func setSSOStateCookie(ctx *fasthttp.RequestCtx, value string, expires time.Time) {
	cookie := fasthttp.AcquireCookie()
	defer fasthttp.ReleaseCookie(cookie)
	cookie.SetKey(ssoStateCookie)
	cookie.SetValue(value)
	cookie.SetExpire(expires)
	cookie.SetPath("/")
	cookie.SetHTTPOnly(true)
	cookie.SetSameSite(fasthttp.CookieSameSiteLaxMode)
	if lib.RequestIsHTTPS(ctx) {
		cookie.SetSecure(true)
	}
	ctx.Response.Header.SetCookie(cookie)
}
