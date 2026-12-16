package handlers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fasthttp/router"
	"github.com/maximhq/bifrost/core/network"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/plugins/circuitbreaker"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
	"gorm.io/gorm"
)

var alertingHTTPClientFactory *network.HTTPClientFactory

func SetAlertingHTTPClientFactory(f *network.HTTPClientFactory) { alertingHTTPClientFactory = f }

func (s *AlertingService) Trigger(info circuitbreaker.TransitionInfo) {
	if s == nil || s.db == nil || info.To != circuitbreaker.StateOpen {
		return
	}
	var rules []tables.TableAlertRule
	if err := s.db.WithContext(s.ctx).Where("enabled = ? AND metric = ?", true, "circuit_breaker_open").Find(&rules).Error; err != nil {
		return
	}
	for i := range rules {
		r := &rules[i]
		if r.Provider != "" && r.Provider != info.Provider {
			continue
		}
		if r.Model != "" && r.Model != info.Model && r.Model != "*" {
			continue
		}
		now := time.Now().UTC()
		value := 1.0
		title := fmt.Sprintf("Circuit breaker opened: %s", info.Name)
		msg := fmt.Sprintf("Rule %q for %s/%s transitioned %s -> %s: %s", info.Name, info.Provider, info.Model, info.From, info.To, info.Reason)
		if info.Error != "" {
			msg += fmt.Sprintf(" (last error: %s)", info.Error)
		}
		s.db.WithContext(s.ctx).Model(&tables.TableAlertRule{}).Where("id = ?", r.ID).Updates(map[string]any{"last_state": "alerting", "last_value": value, "last_triggered_at": now})
		s.dispatch(r, title, msg, value, now)
	}
}

var (
	validChannelTypes = map[string]bool{"slack": true, "discord": true, "webhook": true, "email": true, "pagerduty": true, "opsgenie": true}
	validMetrics      = map[string]bool{
		"error_rate":         true,
		"request_count":      true,
		"error_count":        true,
		"latency_avg_ms":     true,
		"latency_max_ms":     true,
		"circuit_breaker_open": true,
	}
	validConditions = map[string]bool{"gt": true, "gte": true, "lt": true, "lte": true, "eq": true}
	validSeverities = map[string]bool{"info": true, "warning": true, "critical": true}
	severityRank    = map[string]int{"info": 0, "warning": 1, "critical": 2}
	secretKeys      = map[string]bool{"url": true, "webhook_url": true, "token": true, "key": true, "api_key": true, "secret": true, "password": true, "headers": true, "routing_key": true}
)

type AlertingService struct {
	db       *gorm.DB
	store    configstore.ConfigStore
	logger   schemas.Logger
	publish  schemas.NotificationPublisher
	strict   *http.Client
	private  *http.Client
	stopCh   chan struct{}
	once     sync.Once
	ctx      context.Context
}

func NewAlertingService(ctx context.Context, store configstore.ConfigStore, publisher schemas.NotificationPublisher, logger schemas.Logger, factory *network.HTTPClientFactory) *AlertingService {
	if factory == nil {
		factory = alertingHTTPClientFactory
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s := &AlertingService{
		store:    store,
		logger:   logger,
		publish:  publisher,
		stopCh:   make(chan struct{}),
		ctx:      ctx,
	}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		s.db = rdb.DB()
	}
	build := func(policy *network.DialPolicy, dial func(ctx context.Context, netw, addr string) (net.Conn, error)) *http.Client {
		var transport http.RoundTripper = &http.Transport{
			DialContext:     dial,
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		}
		if factory != nil {
			transport = factory.PolicyTransport(network.ClientPurposeAPI, policy)
		}
		return &http.Client{
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	strictDial := network.SSRFSafeDialContext(0)
	privateDial := network.PrivateNetworkDialContext(0)
	s.strict = build(network.SSRFPolicy(nil), strictDial)
	s.private = build(network.NewDialPolicy(privateDial, network.ResolvePrivateNetworkTarget), privateDial)
	return s
}

func (s *AlertingService) Start() {
	if s.db == nil {
		return
	}
	go s.loop()
}

func (s *AlertingService) Stop() {
	s.once.Do(func() { close(s.stopCh) })
}

func (s *AlertingService) loop() {
	s.tick()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.tick()
		}
	}
}

func (s *AlertingService) tick() {
	var rules []tables.TableAlertRule
	if err := s.db.WithContext(s.ctx).Where("enabled = ?", true).Find(&rules).Error; err != nil {
		return
	}
	for i := range rules {
		if s.ctx.Err() != nil {
			return
		}
		s.evaluateRule(&rules[i])
	}
}

type metricSummary struct {
	total  int64
	errors int64
}

func (m metricSummary) errorRate() float64 {
	if m.total == 0 {
		return 0
	}
	return float64(m.errors) / float64(m.total) * 100
}

func (s *AlertingService) evaluateRule(rule *tables.TableAlertRule) {
	if rule.Metric == "circuit_breaker_open" {
		s.evaluateBreakerRule(rule)
		return
	}
	window := rule.WindowSeconds
	if window <= 0 {
		window = 60
	}
	since := time.Now().UTC().Add(-time.Duration(window) * time.Second)
	var rows []struct {
		GroupValue string
		Total      int64
		Errors     int64
	}
	tx := s.db.WithContext(s.ctx).Table("logs").
		Select("provider, COUNT(*) AS total, SUM(CASE WHEN status != 'success' THEN 1 ELSE 0 END) AS errors").
		Where("timestamp >= ?", since)
	if rule.Provider != "" {
		tx = tx.Where("provider = ?", rule.Provider)
	}
	if rule.Model != "" {
		tx = tx.Where("model = ?", rule.Model)
	}
	if err := tx.Group("provider").Scan(&rows).Error; err != nil {
		return
	}
	var sum metricSummary
	for _, r := range rows {
		sum.total += r.Total
		sum.errors += r.Errors
	}
	var value float64
	switch rule.Metric {
	case "error_rate":
		value = sum.errorRate()
	case "error_count":
		value = float64(sum.errors)
	case "request_count":
		value = float64(sum.total)
	case "latency_avg_ms", "latency_max_ms":
		var agg *float64
		lq := s.db.WithContext(s.ctx).Table("logs").Where("timestamp >= ?", since)
		if rule.Provider != "" {
			lq = lq.Where("provider = ?", rule.Provider)
		}
		if rule.Model != "" {
			lq = lq.Where("model = ?", rule.Model)
		}
		if rule.Metric == "latency_avg_ms" {
			lq.Select("AVG(latency)").Row().Scan(&agg)
		} else {
			lq.Select("MAX(latency)").Row().Scan(&agg)
		}
		if agg != nil {
			value = *agg
		}
	default:
		return
	}
	s.fireIfBreached(rule, value, sum.total, sum.errors)
}

func (s *AlertingService) evaluateBreakerRule(rule *tables.TableAlertRule) {
	var states []tables.TableCircuitBreakerState
	q := s.db.WithContext(s.ctx).Where("state IN ?", []string{circuitbreaker.StateOpen, circuitbreaker.StateHalfOpen})
	if rule.Provider != "" {
		q = q.Where("provider = ?", rule.Provider)
	}
	if rule.Model != "" {
		q = q.Where("model = ?", rule.Model)
	}
	if err := q.Find(&states).Error; err != nil {
		return
	}
	value := 0.0
	if len(states) > 0 {
		value = float64(len(states))
	}
	s.fireIfBreached(rule, value, 0, 0)
}

func compareMetrics(cond string, value, threshold float64) bool {
	switch cond {
	case "gt":
		return value > threshold
	case "gte":
		return value >= threshold
	case "lt":
		return value < threshold
	case "lte":
		return value <= threshold
	case "eq":
		return value == threshold
	}
	return false
}

func (s *AlertingService) fireIfBreached(rule *tables.TableAlertRule, value float64, total, errors int64) {
	breached := compareMetrics(rule.Condition, value, rule.Threshold)
	now := time.Now().UTC()
	updates := map[string]any{"last_value": value}
	if breached {
		updates["last_state"] = "alerting"
	} else {
		updates["last_state"] = "ok"
	}
	s.db.WithContext(s.ctx).Model(&tables.TableAlertRule{}).Where("id = ?", rule.ID).Updates(updates)
	if !breached || rule.LastState == "alerting" {
		return
	}
	if rule.LastTriggeredAt != nil && rule.CooldownSeconds > 0 && now.Sub(*rule.LastTriggeredAt) < time.Duration(rule.CooldownSeconds)*time.Second {
		return
	}
	s.db.WithContext(s.ctx).Model(&tables.TableAlertRule{}).Where("id = ?", rule.ID).Update("last_triggered_at", now)
	rule.LastTriggeredAt = &now
	rule.LastState = "alerting"

	title := fmt.Sprintf("Alert: %s", rule.Name)
	msg := fmt.Sprintf("%s %s %g (current value %g) over the last %ds", rule.Metric, rule.Condition, rule.Threshold, value, rule.WindowSeconds)
	if rule.Provider != "" || rule.Model != "" {
		msg += fmt.Sprintf(" for %s %s", rule.Provider, rule.Model)
	}
	if rule.Metric == "error_rate" {
		msg += fmt.Sprintf(" (%d errors of %d requests)", errors, total)
	}
	s.dispatch(rule, title, msg, value, now)
}

func (s *AlertingService) dispatch(rule *tables.TableAlertRule, title, msg string, value float64, now time.Time) {
	if s.publish != nil {
		if len(title) > 160 {
			title = title[:157] + "..."
		}
		if len(msg) > 4000 {
			msg = msg[:3997] + "..."
		}
		sev := schemas.NotificationSeverityWarning
		if rule.Severity == "critical" {
			sev = schemas.NotificationSeverityError
		}
		_, _ = s.publish(s.ctx, schemas.NotificationInput{
			Audience:    schemas.NotificationAudienceAll,
			Severity:    sev,
			Title:       title,
			Message:     msg,
			ActionLabel: "View alerts",
			ActionPath:  "/workspace/alerting/history",
			SubjectType: "alert_rule",
			SubjectID:   strconv.FormatUint(uint64(rule.ID), 10),
		})
	}
	channelIDs := parseUintList(rule.ChannelIDsJSON)
	if len(channelIDs) == 0 {
		s.writeHistory(rule, nil, "", "", nil, title, msg, "no_channels", "no channels configured for rule", now)
		return
	}
	var channels []tables.TableAlertChannel
	s.db.WithContext(s.ctx).Where("id IN ?", channelIDs).Find(&channels)
	byID := map[uint]*tables.TableAlertChannel{}
	for i := range channels {
		c := &channels[i]
		c.Config = parseJSONMap(c.ConfigJSON)
		byID[c.ID] = c
	}
	for _, id := range channelIDs {
		ch, ok := byID[id]
		if !ok || !ch.Enabled {
			continue
		}
		minSev := severityRank[ch.MinSeverity]
		ruleSev := severityRank[rule.Severity]
		if minSev > 0 && ruleSev < minSev {
			continue
		}
		status, errMsg := "delivered", ""
		if err := s.deliverChannel(s.ctx, ch, map[string]any{
			"title":     title,
			"message":   msg,
			"severity":  rule.Severity,
			"rule":      rule.Name,
			"metric":    rule.Metric,
			"value":     value,
			"threshold": rule.Threshold,
			"provider":  rule.Provider,
			"model":     rule.Model,
			"timestamp": now,
		}); err != nil {
			status = "failed"
			errMsg = err.Error()
		}
		chID := ch.ID
		s.writeHistory(rule, &chID, ch.Name, ch.Type, &value, title, msg, status, errMsg, now)
		upd := map[string]any{"updated_at": now}
		if status == "delivered" {
			upd["last_success_at"] = now
		} else {
			upd["last_failure_at"] = now
			upd["last_error"] = errMsg
		}
		s.db.WithContext(s.ctx).Model(&tables.TableAlertChannel{}).Where("id = ?", ch.ID).Updates(upd)
	}
}


func (s *AlertingService) writeHistory(rule *tables.TableAlertRule, channelID *uint, chName, chType string, value *float64, title, msg, status, errMsg string, now time.Time) {
	var delivered *time.Time
	if status == "delivered" {
		delivered = &now
	}
	threshold := rule.Threshold
	row := &tables.TableAlertHistory{
		RuleID:      &rule.ID,
		RuleName:    rule.Name,
		ChannelID:   channelID,
		ChannelName: chName,
		ChannelType: chType,
		Severity:    rule.Severity,
		Status:      status,
		Metric:      rule.Metric,
		Value:       value,
		Threshold:   &threshold,
		Title:       title,
		Message:     msg,
		Provider:    rule.Provider,
		Model:       rule.Model,
		Error:       errMsg,
		TriggeredAt: now,
		DeliveredAt: delivered,
	}
	if err := s.db.WithContext(s.ctx).Create(row).Error; err != nil {
		s.logger.Debug("alert history write failed: %v", err)
	}
}

func (s *AlertingService) deliverChannel(ctx context.Context, ch *tables.TableAlertChannel, payload map[string]any) error {
	cfg := ch.Config
	if cfg == nil {
		return errors.New("channel has no config")
	}
	httpCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	switch ch.Type {
	case "slack":
		target := strField(cfg, "url", "webhook_url")
		if target == "" {
			return errors.New("slack channel requires url")
		}
		title := stringField(payload, "title")
		msg := stringField(payload, "message")
		return s.postJSON(httpCtx, ch, target, map[string]any{
			"text": fmt.Sprintf("*%s*\n%s", title, msg),
		})
	case "discord":
		target := strField(cfg, "url", "webhook_url")
		if target == "" {
			return errors.New("discord channel requires url")
		}
		return s.postJSON(httpCtx, ch, target, map[string]any{
			"content": fmt.Sprintf("**%s**\n%s", stringField(payload, "title"), stringField(payload, "message")),
		})
	case "webhook":
		target := strField(cfg, "url", "webhook_url")
		if target == "" {
			return errors.New("webhook channel requires url")
		}
		return s.postJSON(httpCtx, ch, target, payload)
	case "pagerduty":
		integrationKey := strField(cfg, "integration_key", "routing_key")
		if integrationKey == "" {
			return errors.New("pagerduty channel requires integration_key")
		}
		return s.postJSON(httpCtx, ch, "https://events.pagerduty.com/v2/enqueue", map[string]any{
			"routing_key":  integrationKey,
			"event_action": "trigger",
			"payload": map[string]any{
				"summary":  stringField(payload, "title"),
				"source":   "bitokens",
				"severity": payloadSeverity(payload),
				"custom_details": payload,
			},
		})
	case "opsgenie":
		apiKey := strField(cfg, "api_key", "token")
		if apiKey == "" {
			return errors.New("opsgenie channel requires api_key")
		}
		req, err := http.NewRequestWithContext(httpCtx, http.MethodPost, "https://api.opsgenie.com/v2/alerts", jsonReader(map[string]any{
			"message":     stringField(payload, "title"),
			"description": stringField(payload, "message"),
			"priority":    "P3",
		}))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "GenieKey "+apiKey)
		return s.doRequest(ch, req)
	case "email":
		to := strField(cfg, "to", "recipient", "address")
		if to == "" {
			return errors.New("email channel requires to")
		}
		s.logger.Info("alert email to %s: %s - %s", to, stringField(payload, "title"), stringField(payload, "message"))
		return nil
	default:
		return fmt.Errorf("unsupported channel type %q", ch.Type)
	}
}

func payloadSeverity(payload map[string]any) string {
	if sev, ok := payload["severity"].(string); ok && sev == "critical" {
		return "critical"
	}
	if sev, ok := payload["severity"].(string); ok && sev == "info" {
		return "info"
	}
	return "warning"
}

func jsonReader(v any) io.Reader {
	b, _ := json.Marshal(v)
	return bytes.NewReader(b)
}

func (s *AlertingService) postJSON(ctx context.Context, ch *tables.TableAlertChannel, target string, body any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, jsonReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "biTokens-Alerting/1.0")
	for k, v := range headersFromConfig(ch.Config) {
		req.Header.Set(k, v)
	}
	return s.doRequest(ch, req)
}

func (s *AlertingService) doRequest(ch *tables.TableAlertChannel, req *http.Request) error {
	parsed, err := url.Parse(req.URL.String())
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("invalid webhook URL scheme")
	}
	allowPrivate, _ := ch.Config["allow_private_network"].(bool)
	client := s.strict
	if allowPrivate {
		client = s.private
	} else if parsed.Scheme == "http" {
		return errors.New("https is required unless allow_private_network is set")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("channel returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func headersFromConfig(cfg map[string]any) map[string]string {
	out := map[string]string{}
	for _, key := range []string{"headers", "custom_headers"} {
		if raw, ok := cfg[key]; ok {
			switch v := raw.(type) {
			case map[string]any:
				for k, val := range v {
					if s, ok := val.(string); ok {
						out[k] = s
					}
				}
			case map[string]string:
				for k, val := range v {
					out[k] = val
				}
			}
		}
	}
	return out
}

func strField(cfg map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := cfg[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func stringField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func parseJSONMap(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return map[string]any{}
	}
	return m
}

func parseUintList(raw string) []uint {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []uint
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

// ---- HTTP handlers ----

type AlertingHandler struct {
	db       *gorm.DB
	store    configstore.ConfigStore
	service  *AlertingService
	logger   schemas.Logger
}

func NewAlertingHandler(store configstore.ConfigStore, logger schemas.Logger) *AlertingHandler {
	h := &AlertingHandler{store: store, logger: logger}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		h.db = rdb.DB()
	}
	return h
}

func (h *AlertingHandler) SetService(svc *AlertingService) { h.service = svc }

func (h *AlertingHandler) ctx() context.Context { return context.Background() }

func (h *AlertingHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	if h.db == nil {
		return
	}
	wrap := func(fn fasthttp.RequestHandler) fasthttp.RequestHandler {
		return lib.ChainMiddlewares(fn, middlewares...)
	}
	r.GET("/api/alerting/channels", wrap(h.listChannels))
	r.POST("/api/alerting/channels", wrap(h.createChannel))
	r.GET("/api/alerting/channels/{id}", wrap(h.getChannel))
	r.PUT("/api/alerting/channels/{id}", wrap(h.updateChannel))
	r.DELETE("/api/alerting/channels/{id}", wrap(h.deleteChannel))
	r.POST("/api/alerting/channels/{id}/test", wrap(h.testChannel))

	r.GET("/api/alerting/rules", wrap(h.listRules))
	r.POST("/api/alerting/rules", wrap(h.createRule))
	r.GET("/api/alerting/rules/{id}", wrap(h.getRule))
	r.PUT("/api/alerting/rules/{id}", wrap(h.updateRule))
	r.DELETE("/api/alerting/rules/{id}", wrap(h.deleteRule))

	r.GET("/api/alerting/history", wrap(h.listHistory))
	r.GET("/api/alerting/history/{id}", wrap(h.getHistory))
}

type alertChannelInput struct {
	Name        string         `json:"name"`
	Type        string         `json:"type"`
	Enabled     *bool          `json:"enabled"`
	Config      map[string]any `json:"config"`
	MinSeverity string         `json:"min_severity"`
}

func channelToMap(ch *tables.TableAlertChannel, maskSecrets bool) map[string]any {
	cfg := parseJSONMap(ch.ConfigJSON)
	if maskSecrets {
		masked := map[string]any{}
		for k, v := range cfg {
			if secretKeys[strings.ToLower(k)] {
				if s, ok := v.(string); ok && s != "" {
					masked[k] = maskSecret(s)
				}
				continue
			}
			masked[k] = v
		}
		cfg = masked
	}
	return map[string]any{
		"id":              ch.ID,
		"name":            ch.Name,
		"type":            ch.Type,
		"enabled":         ch.Enabled,
		"config":          cfg,
		"min_severity":    ch.MinSeverity,
		"last_success_at": ch.LastSuccessAt,
		"last_failure_at": ch.LastFailureAt,
		"last_error":      ch.LastError,
		"created_at":      ch.CreatedAt,
		"updated_at":      ch.UpdatedAt,
	}
}

func maskSecret(s string) string {
	if len(s) <= 4 {
		return "••••"
	}
	return "••••" + s[len(s)-4:]
}

func applyChannelInput(ch *tables.TableAlertChannel, in *alertChannelInput, creating bool) string {
	if creating {
		ch.Enabled = true
		ch.MinSeverity = "info"
	}
	if strings.TrimSpace(in.Name) != "" {
		ch.Name = strings.TrimSpace(in.Name)
	}
	if in.Type != "" || creating {
		ch.Type = strings.ToLower(strings.TrimSpace(in.Type))
	}
	if in.MinSeverity != "" {
		ch.MinSeverity = strings.ToLower(strings.TrimSpace(in.MinSeverity))
	}
	if in.Enabled != nil {
		ch.Enabled = *in.Enabled
	}
	if ch.Name == "" {
		return "name is required"
	}
	if !validChannelTypes[ch.Type] {
		return fmt.Sprintf("unsupported channel type %q", ch.Type)
	}
	if !validSeverities[ch.MinSeverity] {
		ch.MinSeverity = "info"
	}
	existing := parseJSONMap(ch.ConfigJSON)
	if in.Config != nil {
		merged := map[string]any{}
		for k, v := range existing {
			merged[k] = v
		}
		for k, v := range in.Config {
			if s, ok := v.(string); ok && secretKeys[strings.ToLower(k)] && strings.HasPrefix(s, "••••") {
				continue
			}
			merged[k] = v
		}
		if creating || merged == nil || len(merged) == 0 {
			merged = in.Config
		}
		b, _ := json.Marshal(merged)
		ch.ConfigJSON = string(b)
	}
	if strings.TrimSpace(ch.ConfigJSON) == "" || strings.TrimSpace(ch.ConfigJSON) == "null" {
		ch.ConfigJSON = "{}"
	}
	return ""
}

func (h *AlertingHandler) listChannels(ctx *fasthttp.RequestCtx) {
	var rows []tables.TableAlertChannel
	if err := h.db.WithContext(h.ctx()).Order("id asc").Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list alert channels")
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		out = append(out, channelToMap(&rows[i], true))
	}
	SendJSON(ctx, map[string]any{"channels": out, "total_count": len(out)})
}

func (h *AlertingHandler) getChannel(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid channel id")
		return
	}
	var row tables.TableAlertChannel
	if err := h.db.WithContext(h.ctx()).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "channel not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get channel")
		return
	}
	SendJSON(ctx, map[string]any{"channel": channelToMap(&row, true)})
}

func (h *AlertingHandler) createChannel(ctx *fasthttp.RequestCtx) {
	var in alertChannelInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	row := tables.TableAlertChannel{}
	if msg := applyChannelInput(&row, &in, true); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	now := time.Now().UTC()
	row.CreatedAt, row.UpdatedAt = now, now
	if err := h.db.WithContext(h.ctx()).Create(&row).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			SendError(ctx, fasthttp.StatusConflict, "channel with this name already exists")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create channel")
		return
	}
	ctx.SetStatusCode(fasthttp.StatusCreated)
	SendJSON(ctx, map[string]any{"channel": channelToMap(&row, true)})
}

func (h *AlertingHandler) updateChannel(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid channel id")
		return
	}
	var row tables.TableAlertChannel
	if err := h.db.WithContext(h.ctx()).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "channel not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get channel")
		return
	}
	var in alertChannelInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	if msg := applyChannelInput(&row, &in, false); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	row.UpdatedAt = time.Now().UTC()
	if err := h.db.WithContext(h.ctx()).Save(&row).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to update channel")
		return
	}
	SendJSON(ctx, map[string]any{"channel": channelToMap(&row, true)})
}

func (h *AlertingHandler) deleteChannel(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid channel id")
		return
	}
	if err := h.db.WithContext(h.ctx()).Delete(&tables.TableAlertChannel{}, id).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete channel")
		return
	}
	SendJSON(ctx, map[string]any{"status": "deleted", "id": id})
}

func (h *AlertingHandler) testChannel(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid channel id")
		return
	}
	var row tables.TableAlertChannel
	if err := h.db.WithContext(h.ctx()).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "channel not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get channel")
		return
	}
	if h.service == nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, "alerting service unavailable")
		return
	}
	row.Config = parseJSONMap(row.ConfigJSON)
	now := time.Now().UTC()
	err = h.service.deliverChannel(context.Background(), &row, map[string]any{
		"title":     "Test notification",
		"message":   "This is a test alert from biTokens alerting.",
		"severity":  "info",
		"timestamp": now,
	})
	if err != nil {
		h.db.WithContext(h.ctx()).Model(&tables.TableAlertChannel{}).Where("id = ?", row.ID).Updates(map[string]any{
			"last_failure_at": now,
			"last_error":      err.Error(),
		})
		SendJSON(ctx, map[string]any{"success": false, "error": err.Error()})
		return
	}
	h.db.WithContext(h.ctx()).Model(&tables.TableAlertChannel{}).Where("id = ?", row.ID).Updates(map[string]any{
		"last_success_at": now,
		"last_error":      "",
	})
	SendJSON(ctx, map[string]any{"success": true})
}

type alertRuleInput struct {
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	Metric          string  `json:"metric"`
	Condition       string  `json:"condition"`
	Threshold       *float64 `json:"threshold"`
	WindowSeconds   *int    `json:"window_seconds"`
	Severity        string  `json:"severity"`
	Enabled         *bool   `json:"enabled"`
	CooldownSeconds *int    `json:"cooldown_seconds"`
	ChannelIDs      []uint  `json:"channel_ids"`
	Provider        string  `json:"provider"`
	Model           string  `json:"model"`
}

func ruleToJSON(rule *tables.TableAlertRule) map[string]any {
	return map[string]any{
		"id":                rule.ID,
		"name":              rule.Name,
		"description":       rule.Description,
		"metric":            rule.Metric,
		"condition":         rule.Condition,
		"threshold":         rule.Threshold,
		"window_seconds":    rule.WindowSeconds,
		"severity":          rule.Severity,
		"enabled":           rule.Enabled,
		"cooldown_seconds":  rule.CooldownSeconds,
		"channel_ids":       parseUintList(rule.ChannelIDsJSON),
		"provider":          rule.Provider,
		"model":             rule.Model,
		"last_triggered_at": rule.LastTriggeredAt,
		"last_state":        rule.LastState,
		"last_value":        rule.LastValue,
		"created_at":        rule.CreatedAt,
		"updated_at":        rule.UpdatedAt,
	}
}

func applyRulePayload(rule *tables.TableAlertRule, in *alertRuleInput, creating bool) string {
	if creating {
		rule.Enabled = true
		rule.Condition = "gt"
		rule.WindowSeconds = 60
		rule.Severity = "warning"
		rule.CooldownSeconds = 300
		rule.LastState = "ok"
	}
	if strings.TrimSpace(in.Name) != "" {
		rule.Name = strings.TrimSpace(in.Name)
	}
	if in.Description != "" {
		rule.Description = in.Description
	}
	if in.Metric != "" || creating {
		rule.Metric = in.Metric
	}
	if in.Condition != "" {
		rule.Condition = strings.ToLower(in.Condition)
	}
	if in.Threshold != nil {
		rule.Threshold = *in.Threshold
	}
	if in.WindowSeconds != nil {
		rule.WindowSeconds = *in.WindowSeconds
	}
	if in.Severity != "" {
		rule.Severity = strings.ToLower(in.Severity)
	}
	if in.Enabled != nil {
		rule.Enabled = *in.Enabled
	}
	if in.CooldownSeconds != nil {
		rule.CooldownSeconds = *in.CooldownSeconds
	}
	if in.ChannelIDs != nil {
		b, _ := json.Marshal(in.ChannelIDs)
		rule.ChannelIDsJSON = string(b)
	}
	if creating || in.Provider != "" {
		rule.Provider = strings.TrimSpace(in.Provider)
	}
	if creating || in.Model != "" {
		rule.Model = strings.TrimSpace(in.Model)
	}
	if rule.Name == "" {
		return "name is required"
	}
	if !validMetrics[rule.Metric] {
		return fmt.Sprintf("unsupported metric %q", rule.Metric)
	}
	if !validConditions[rule.Condition] {
		return "condition must be one of gt, gte, lt, lte, eq"
	}
	if !validSeverities[rule.Severity] {
		return "severity must be one of info, warning, critical"
	}
	if rule.WindowSeconds < 1 {
		return "window_seconds must be >= 1"
	}
	if rule.CooldownSeconds < 0 {
		return "cooldown_seconds must be >= 0"
	}
	return ""
}

func (h *AlertingHandler) listRules(ctx *fasthttp.RequestCtx) {
	var rows []tables.TableAlertRule
	if err := h.db.WithContext(h.ctx()).Order("id asc").Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list alert rules")
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		out = append(out, ruleToJSON(&rows[i]))
	}
	SendJSON(ctx, map[string]any{"rules": out, "total_count": len(out)})
}

func (h *AlertingHandler) getRule(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	var row tables.TableAlertRule
	if err := h.db.WithContext(h.ctx()).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "rule not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get rule")
		return
	}
	SendJSON(ctx, map[string]any{"rule": ruleToJSON(&row)})
}

func (h *AlertingHandler) createRule(ctx *fasthttp.RequestCtx) {
	var in alertRuleInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	row := tables.TableAlertRule{}
	if msg := applyRulePayload(&row, &in, true); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	if row.ChannelIDsJSON == "" {
		row.ChannelIDsJSON = "[]"
	}
	now := time.Now().UTC()
	row.CreatedAt, row.UpdatedAt = now, now
	if err := h.db.WithContext(h.ctx()).Create(&row).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to create alert rule")
		return
	}
	ctx.SetStatusCode(fasthttp.StatusCreated)
	SendJSON(ctx, map[string]any{"rule": ruleToJSON(&row)})
}

func (h *AlertingHandler) updateRule(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	var row tables.TableAlertRule
	if err := h.db.WithContext(h.ctx()).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "rule not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get rule")
		return
	}
	var in alertRuleInput
	if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request body")
		return
	}
	if msg := applyRulePayload(&row, &in, false); msg != "" {
		SendError(ctx, fasthttp.StatusBadRequest, msg)
		return
	}
	row.UpdatedAt = time.Now().UTC()
	if err := h.db.WithContext(h.ctx()).Save(&row).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to update rule")
		return
	}
	SendJSON(ctx, map[string]any{"rule": ruleToJSON(&row)})
}

func (h *AlertingHandler) deleteRule(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid rule id")
		return
	}
	if err := h.db.WithContext(h.ctx()).Delete(&tables.TableAlertRule{}, id).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to delete rule")
		return
	}
	SendJSON(ctx, map[string]any{"status": "deleted", "id": id})
}

func historyToMap(row *tables.TableAlertHistory) map[string]any {
	return map[string]any{
		"id":           row.ID,
		"rule_id":      row.RuleID,
		"rule_name":    row.RuleName,
		"channel_id":   row.ChannelID,
		"channel_name": row.ChannelName,
		"channel_type": row.ChannelType,
		"severity":     row.Severity,
		"status":       row.Status,
		"metric":       row.Metric,
		"value":        row.Value,
		"threshold":    row.Threshold,
		"title":        row.Title,
		"message":      row.Message,
		"provider":     row.Provider,
		"model":        row.Model,
		"error":        row.Error,
		"triggered_at": row.TriggeredAt,
		"delivered_at": row.DeliveredAt,
	}
}

func (h *AlertingHandler) listHistory(ctx *fasthttp.RequestCtx) {
	q := ctx.QueryArgs()
	query := h.db.WithContext(h.ctx()).Model(&tables.TableAlertHistory{})
	if v := strings.TrimSpace(string(q.Peek("severity"))); v != "" {
		query = query.Where("severity = ?", v)
	}
	if v := strings.TrimSpace(string(q.Peek("status"))); v != "" {
		query = query.Where("status = ?", v)
	}
	if v := strings.TrimSpace(string(q.Peek("channel_type"))); v != "" {
		query = query.Where("channel_type = ?", v)
	}
	if v, err := strconv.ParseUint(string(q.Peek("rule_id")), 10, 64); err == nil {
		query = query.Where("rule_id = ?", uint(v))
	}
	if v := strings.TrimSpace(string(q.Peek("q"))); v != "" {
		like := "%" + strings.ToLower(v) + "%"
		query = query.Where("LOWER(title) LIKE ? OR LOWER(message) LIKE ? OR LOWER(rule_name) LIKE ?", like, like, like)
	}
	if t, ok := parseAuditTime(string(q.Peek("start_time"))); ok {
		query = query.Where("triggered_at >= ?", t)
	}
	if t, ok := parseAuditTime(string(q.Peek("end_time"))); ok {
		query = query.Where("triggered_at <= ?", t)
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
	var rows []tables.TableAlertHistory
	if err := query.Order("triggered_at desc, id desc").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to list alert history")
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		out = append(out, historyToMap(&rows[i]))
	}
	SendJSON(ctx, map[string]any{"history": out, "total_count": total, "limit": limit, "offset": offset})
}

func (h *AlertingHandler) getHistory(ctx *fasthttp.RequestCtx) {
	id, err := parseUintParam(ctx)
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid history id")
		return
	}
	var row tables.TableAlertHistory
	if err := h.db.WithContext(h.ctx()).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			SendError(ctx, fasthttp.StatusNotFound, "alert history not found")
			return
		}
		SendError(ctx, fasthttp.StatusInternalServerError, "failed to get alert history")
		return
	}
	SendJSON(ctx, map[string]any{"entry": historyToMap(&row)})
}

