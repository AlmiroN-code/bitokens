package handlers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/fasthttp/router"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
)

const ConfigBrandingKey = "custom_branding"

const maxBrandingAssetBytes = 2 << 20

type brandingAsset struct {
	MIME string `json:"mime"`
	Data []byte `json:"data"`
}

type brandingStore struct {
	Logo      *brandingAsset `json:"logo,omitempty"`
	Icon      *brandingAsset `json:"icon,omitempty"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type brandingStateResponse struct {
	Enabled   bool   `json:"enabled"`
	HasLogo   bool   `json:"has_logo"`
	HasIcon   bool   `json:"has_icon"`
	LogoURL   string `json:"logo_url,omitempty"`
	IconURL   string `json:"icon_url,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type brandingPayload struct {
	Logo     *string `json:"logo"`
	LogoMIME string  `json:"logo_mime"`
	Icon     *string `json:"icon"`
	IconMIME string  `json:"icon_mime"`
}

// BrandingHandler stores a custom dashboard logo/icon in governance_config and serves it publicly.
type BrandingHandler struct {
	audit *AuditHandler
	store    configstore.ConfigStore
	basePath string

	mu     sync.RWMutex
	cached *brandingStore
}

func NewBrandingHandler(store configstore.ConfigStore, basePath string) *BrandingHandler {
	return &BrandingHandler{store: store, basePath: basePath}
}

func (h *BrandingHandler) SetAuditHandler(a *AuditHandler) {
	h.audit = a
}

func (h *BrandingHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	r.GET("/api/branding", h.getState)
	r.PUT("/api/branding", lib.ChainMiddlewares(h.update, middlewares...))
	r.DELETE("/api/branding", lib.ChainMiddlewares(h.reset, middlewares...))
	r.GET("/api/branding/logo", h.serveLogo)
	r.GET("/api/branding/icon", h.serveIcon)
}

func allowedBrandingMIME(mime string) bool {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/svg+xml", "image/x-icon", "image/vnd.microsoft.icon":
		return true
	}
	return false
}

func normalizeImageMIME(b []byte, declared string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(declared))
	if m == "image/jpg" {
		m = "image/jpeg"
	}
	detected := http.DetectContentType(b)
	if strings.HasPrefix(detected, "image/") && detected != "image/svg+xml" {
		return detected, nil
	}
	if m == "" || m == "text/plain" || m == "application/octet-stream" {
		m = "image/svg+xml"
	}
	if !allowedBrandingMIME(m) {
		return "", errors.New("unsupported image type")
	}
	return m, nil
}

func decodeBrandingImage(raw string, declaredMIME string) (*brandingAsset, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	if strings.HasPrefix(v, "data:") {
		comma := strings.IndexByte(v, ',')
		if comma < 0 {
			return nil, errors.New("invalid data URI")
		}
		meta := v[len("data:"):comma]
		if semi := strings.IndexByte(meta, ';'); semi >= 0 {
			if declaredMIME == "" {
				declaredMIME = meta[:semi]
			}
		}
		v = v[comma+1:]
	}
	declared := strings.ToLower(strings.TrimSpace(declaredMIME))
	if len(v) > base64.StdEncoding.EncodedLen(maxBrandingAssetBytes)+8 {
		return nil, fmt.Errorf("image exceeds %d bytes", maxBrandingAssetBytes)
	}
	decoded, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		if decoded, err = base64.RawStdEncoding.DecodeString(v); err != nil {
			return nil, errors.New("invalid base64 image data")
		}
	}
	if len(decoded) == 0 {
		return nil, errors.New("empty image data")
	}
	if len(decoded) > maxBrandingAssetBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxBrandingAssetBytes)
	}
	mime, err := normalizeImageMIME(decoded, declared)
	if err != nil {
		return nil, err
	}
	return &brandingAsset{MIME: mime, Data: decoded}, nil
}

func (h *BrandingHandler) load(ctx context.Context) (*brandingStore, error) {
	h.mu.RLock()
	if h.cached != nil {
		s := h.cached
		h.mu.RUnlock()
		return s, nil
	}
	h.mu.RUnlock()
	if h.store == nil {
		return nil, nil
	}
	row, err := h.store.GetConfig(ctx, ConfigBrandingKey)
	if err != nil {
		if errors.Is(err, configstore.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if row == nil || row.Value == "" {
		return nil, nil
	}
	var s brandingStore
	if err := json.Unmarshal([]byte(row.Value), &s); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", ConfigBrandingKey, err)
	}
	h.mu.Lock()
	h.cached = &s
	h.mu.Unlock()
	return &s, nil
}

func (h *BrandingHandler) save(ctx context.Context, s *brandingStore) error {
	if h.store == nil {
		return errors.New("config store is not available")
	}
	var raw []byte
	if s == nil || (s.Logo == nil && s.Icon == nil) {
		raw = []byte("{}")
	} else {
		var err error
		raw, err = json.Marshal(s)
		if err != nil {
			return err
		}
	}
	if err := h.store.UpdateConfig(ctx, &tables.TableGovernanceConfig{Key: ConfigBrandingKey, Value: string(raw)}); err != nil {
		return err
	}
	h.mu.Lock()
	h.cached = s
	h.mu.Unlock()
	return nil
}

func assetVersion(a *brandingAsset) string {
	sum := sha256.Sum256(a.Data)
	return hex.EncodeToString(sum[:4])
}

func toBrandingState(s *brandingStore) brandingStateResponse {
	resp := brandingStateResponse{}
	if s == nil {
		return resp
	}
	if s.Logo != nil {
		resp.HasLogo = true
		resp.LogoURL = "/api/branding/logo?v=" + assetVersion(s.Logo)
	}
	if s.Icon != nil {
		resp.HasIcon = true
		resp.IconURL = "/api/branding/icon?v=" + assetVersion(s.Icon)
	}
	resp.Enabled = resp.HasLogo || resp.HasIcon
	if !s.UpdatedAt.IsZero() {
		resp.UpdatedAt = s.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return resp
}

func (h *BrandingHandler) getState(ctx *fasthttp.RequestCtx) {
	s, err := h.load(context.Background())
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	ctx.SetContentType("application/json")
	ctx.Response.Header.Set("Cache-Control", "no-store")
	body, _ := json.Marshal(toBrandingState(s))
	ctx.SetBody(body)
}

func (h *BrandingHandler) update(ctx *fasthttp.RequestCtx) {
	if h.store == nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, "config store is not available")
		return
	}
	if len(ctx.PostBody()) > 4*maxBrandingAssetBytes {
		SendError(ctx, fasthttp.StatusRequestEntityTooLarge, "payload too large")
		return
	}
	var payload brandingPayload
	if err := json.Unmarshal(ctx.PostBody(), &payload); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request payload")
		return
	}
	ctxBg := context.Background()
	s, err := h.load(ctxBg)
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	var next brandingStore
	if s != nil {
		next = *s
	}
	changed := false
	if payload.Logo != nil {
		a, err := decodeBrandingImage(*payload.Logo, payload.LogoMIME)
		if err != nil {
			SendError(ctx, fasthttp.StatusBadRequest, "logo: "+err.Error())
			return
		}
		next.Logo = a
		changed = true
	}
	if payload.Icon != nil {
		a, err := decodeBrandingImage(*payload.Icon, payload.IconMIME)
		if err != nil {
			SendError(ctx, fasthttp.StatusBadRequest, "icon: "+err.Error())
			return
		}
		next.Icon = a
		changed = true
	}
	if !changed {
		SendError(ctx, fasthttp.StatusBadRequest, "nothing to update")
		return
	}
	next.UpdatedAt = time.Now().UTC()
	if err := h.save(ctxBg, &next); err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	if h.audit != nil {
		h.audit.RecordEvent(ctx, "branding.updated", "branding", "", "branding", "success", map[string]any{"logo": next.Logo != nil, "icon": next.Icon != nil})
	}
	ctx.SetContentType("application/json")
	ctx.Response.Header.Set("Cache-Control", "no-store")
	body, _ := json.Marshal(toBrandingState(&next))
	ctx.SetBody(body)
}

func (h *BrandingHandler) reset(ctx *fasthttp.RequestCtx) {
	if h.store == nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, "config store is not available")
		return
	}
	if err := h.save(context.Background(), &brandingStore{UpdatedAt: time.Now().UTC()}); err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	if h.audit != nil {
		h.audit.RecordEvent(ctx, "branding.reset", "branding", "", "branding", "success", nil)
	}
	ctx.SetContentType("application/json")
	ctx.Response.Header.Set("Cache-Control", "no-store")
	body, _ := json.Marshal(toBrandingState(nil))
	ctx.SetBody(body)
}

func (h *BrandingHandler) serveAsset(ctx *fasthttp.RequestCtx, pick func(*brandingStore) *brandingAsset) {
	s, err := h.load(context.Background())
	if err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	var a *brandingAsset
	if s != nil {
		a = pick(s)
	}
	if a == nil {
		ctx.SetStatusCode(fasthttp.StatusNotFound)
		return
	}
	ctx.SetContentType(a.MIME)
	if q := string(ctx.QueryArgs().Peek("v")); q != "" && q == assetVersion(a) {
		ctx.Response.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		ctx.Response.Header.Set("Cache-Control", "no-cache")
	}
	ctx.Response.Header.Set("X-Content-Type-Options", "nosniff")
	if a.MIME == "image/svg+xml" {
		ctx.Response.Header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	ctx.SetBody(a.Data)
}

func (h *BrandingHandler) serveLogo(ctx *fasthttp.RequestCtx) {
	h.serveAsset(ctx, func(s *brandingStore) *brandingAsset { return s.Logo })
}

func (h *BrandingHandler) serveIcon(ctx *fasthttp.RequestCtx) {
	h.serveAsset(ctx, func(s *brandingStore) *brandingAsset { return s.Icon })
}

func escapeAttr(s string) string {
	r := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

// RewriteShell swaps the bundled logo/icon references in the pre-hydration HTML
// for the stored custom assets so the custom mark paints before the bundle boots.
func (h *BrandingHandler) RewriteShell(ctx *fasthttp.RequestCtx, data []byte) []byte {
	s, err := h.load(context.Background())
	if err != nil || s == nil || (s.Logo == nil && s.Icon == nil) {
		return data
	}
	logoURL := ""
	iconURL := ""
	bp := escapeAttr(h.basePath)
	if s.Logo != nil {
		logoURL = bp + "/api/branding/logo?v=" + assetVersion(s.Logo)
	}
	if s.Icon != nil {
		iconURL = bp + "/api/branding/icon?v=" + assetVersion(s.Icon)
	}
	out := data
	if logoURL != "" {
		l := logoURL
		for _, name := range []string{"bitokens-logo.png", "bitokens-logo-dark.png"} {
			src := bp + "/" + name
			out = bytes.ReplaceAll(out, []byte(`src="`+src+`"`), []byte(`src="`+l+`"`))
			out = bytes.ReplaceAll(out, []byte(`src=`+src+` `), []byte(`src="`+l+`" `))
		}
	}
	if iconURL != "" {
		i := iconURL
		for _, name := range []string{"bitokens-icon.png", "bitokens-icon-dark.png"} {
			href := bp + "/" + name
			out = bytes.ReplaceAll(out, []byte(`href="`+href+`"`), []byte(`href="`+i+`"`))
		}
	}
	return out
}
