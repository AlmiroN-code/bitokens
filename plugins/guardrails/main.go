package guardrails

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"gorm.io/gorm"
)

const PluginName = "guardrails"

const (
	PhaseInput  = "input"
	PhaseOutput = "output"

	ActionBlock  = "block"
	ActionRedact = "redact"

	rulesRefreshInterval = 3 * time.Second
)

type Config struct{}

type compiledRule struct {
	id            uint
	name          string
	phase         string
	action        string
	pattern       string
	isRegex       bool
	caseSensitive bool
	re            *regexp.Regexp
}

type GuardrailsPlugin struct {
	db       *gorm.DB
	logger   schemas.Logger
	rules    atomic.Pointer[[]compiledRule]
	stopCh   chan struct{}
	stopOnce sync.Once
}

var active atomic.Pointer[GuardrailsPlugin]

func Active() *GuardrailsPlugin { return active.Load() }

func Init(ctx context.Context, _ *Config, logger schemas.Logger, store configstore.ConfigStore) (*GuardrailsPlugin, error) {
	p := &GuardrailsPlugin{logger: logger, stopCh: make(chan struct{})}
	if rdb, ok := store.(*configstore.RDBConfigStore); ok {
		p.db = rdb.DB()
	}
	p.reload()
	if p.db != nil {
		go p.refreshLoop()
	}
	active.Store(p)
	return p, nil
}

func (p *GuardrailsPlugin) GetName() string { return PluginName }

func (p *GuardrailsPlugin) Cleanup() error {
	p.stopOnce.Do(func() { close(p.stopCh) })
	return nil
}

func (p *GuardrailsPlugin) refreshLoop() {
	ticker := time.NewTicker(rulesRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopCh:
			return
		case <-ticker.C:
			p.reload()
		}
	}
}

func (p *GuardrailsPlugin) reload() {
	if p.db == nil {
		return
	}
	var rows []tables.TableGuardrailRule
	if err := p.db.Where("enabled = ?", true).Find(&rows).Error; err != nil {
		if p.logger != nil {
			p.logger.Error("guardrails: failed to load rules: %v", err)
		}
		return
	}
	rules := make([]compiledRule, 0, len(rows))
	for _, r := range rows {
		if r.Pattern == "" {
			continue
		}
		cr := compiledRule{
			id: r.ID, name: r.Name, phase: r.Phase, action: r.Action,
			pattern: r.Pattern, isRegex: r.IsRegex, caseSensitive: r.CaseSensitive,
		}
		if r.IsRegex {
			pat := r.Pattern
			if !r.CaseSensitive {
				pat = "(?i)" + pat
			}
			re, err := regexp.Compile(pat)
			if err != nil {
				if p.logger != nil {
					p.logger.Error("guardrails: invalid regex in rule %s: %v", r.Name, err)
				}
				continue
			}
			cr.re = re
		}
		rules = append(rules, cr)
	}
	p.rules.Store(&rules)
}

func (p *GuardrailsPlugin) ReloadRules() { p.reload() }

func (p *GuardrailsPlugin) currentRules() []compiledRule {
	if r := p.rules.Load(); r != nil {
		return *r
	}
	return nil
}

func (r *compiledRule) match(text string) (string, bool) {
	if r.re != nil {
		if loc := r.re.FindStringIndex(text); loc != nil {
			return text[loc[0]:loc[1]], true
		}
		return "", false
	}
	haystack := text
	needle := r.pattern
	if !r.caseSensitive {
		haystack = strings.ToLower(haystack)
		needle = strings.ToLower(needle)
	}
	if idx := strings.Index(haystack, needle); idx >= 0 {
		return text[idx : idx+len(needle)], true
	}
	return "", false
}

func (p *GuardrailsPlugin) PreRequestHook(_ *schemas.BifrostContext, _ *schemas.BifrostRequest) error {
	return nil
}

func (p *GuardrailsPlugin) PreLLMHook(ctx *schemas.BifrostContext, req *schemas.BifrostRequest) (*schemas.BifrostRequest, *schemas.LLMPluginShortCircuit, error) {
	if ctx == nil || req == nil {
		return req, nil, nil
	}
	rules := p.currentRules()
	if len(rules) == 0 {
		return req, nil, nil
	}
	provider, model, _ := req.GetRequestFields()
	text := extractInputText(req)
	if text == "" {
		return req, nil, nil
	}
	requestID, _ := ctx.Value(schemas.BifrostContextKeyRequestID).(string)

	for i := range rules {
		rule := &rules[i]
		if rule.phase != PhaseInput {
			continue
		}
		matched, ok := rule.match(text)
		if !ok {
			continue
		}
		p.recordIncident(rule, PhaseInput, requestID, string(provider), model, matched)
		if rule.action == ActionBlock {
			return req, &schemas.LLMPluginShortCircuit{
				Error: &schemas.BifrostError{
					IsBifrostError: true,
					StatusCode:     schemas.Ptr(400),
					Type:           schemas.Ptr("guardrail_violation"),
					Error: &schemas.ErrorField{
						Message: "request blocked by guardrail rule: " + rule.name,
						Code:    schemas.Ptr("guardrail_blocked"),
					},
				},
			}, nil
		}
	}
	return req, nil, nil
}

func (p *GuardrailsPlugin) PostLLMHook(ctx *schemas.BifrostContext, resp *schemas.BifrostResponse, bifrostErr *schemas.BifrostError) (*schemas.BifrostResponse, *schemas.BifrostError, error) {
	if ctx == nil || resp == nil {
		return resp, bifrostErr, nil
	}
	rules := p.currentRules()
	if len(rules) == 0 {
		return resp, bifrostErr, nil
	}
	text := extractOutputText(resp)
	if text == "" {
		return resp, bifrostErr, nil
	}
	requestID, _ := ctx.Value(schemas.BifrostContextKeyRequestID).(string)
	for i := range rules {
		rule := &rules[i]
		if rule.phase != PhaseOutput {
			continue
		}
		matched, ok := rule.match(text)
		if !ok {
			continue
		}
		p.recordIncident(rule, PhaseOutput, requestID, "", "", matched)
		if rule.action == ActionBlock {
			return nil, &schemas.BifrostError{
				IsBifrostError: true,
				StatusCode:     schemas.Ptr(400),
				Type:           schemas.Ptr("guardrail_violation"),
				Error: &schemas.ErrorField{
					Message: "response blocked by guardrail rule: " + rule.name,
					Code:    schemas.Ptr("guardrail_blocked"),
				},
			}, nil
		}
	}
	return resp, bifrostErr, nil
}

func (p *GuardrailsPlugin) recordIncident(rule *compiledRule, phase, requestID, provider, model, matched string) {
	if p.db == nil {
		return
	}
	inc := tables.TableGuardrailIncident{
		RuleID:      &rule.id,
		RuleName:    rule.name,
		Phase:       phase,
		Action:      rule.action,
		RequestID:   requestID,
		Provider:    provider,
		Model:       model,
		MatchedText: matched,
		CreatedAt:   time.Now().UTC(),
	}
	if err := p.db.Create(&inc).Error; err != nil && p.logger != nil {
		p.logger.Error("guardrails: failed to record incident: %v", err)
	}
}

func extractInputText(req *schemas.BifrostRequest) string {
	if req.ChatRequest != nil {
		var b strings.Builder
		for _, msg := range req.ChatRequest.Input {
			if msg.Content == nil {
				continue
			}
			if msg.Content.ContentStr != nil {
				b.WriteString(*msg.Content.ContentStr)
				b.WriteString("\n")
			}
			for _, block := range msg.Content.ContentBlocks {
				if block.Text != nil {
					b.WriteString(*block.Text)
					b.WriteString("\n")
				}
			}
		}
		return b.String()
	}
	if req.TextCompletionRequest != nil && req.TextCompletionRequest.Input != nil {
		in := req.TextCompletionRequest.Input
		if in.PromptStr != nil {
			return *in.PromptStr
		}
		return strings.Join(in.PromptArray, "\n")
	}
	return ""
}

func extractOutputText(resp *schemas.BifrostResponse) string {
	if resp.ChatResponse != nil && len(resp.ChatResponse.Choices) > 0 {
		var b strings.Builder
		for _, choice := range resp.ChatResponse.Choices {
			if choice.ChatNonStreamResponseChoice != nil && choice.ChatNonStreamResponseChoice.Message != nil {
				msg := choice.ChatNonStreamResponseChoice.Message
				if msg.Content != nil {
					if msg.Content.ContentStr != nil {
						b.WriteString(*msg.Content.ContentStr)
						b.WriteString("\n")
					}
					for _, block := range msg.Content.ContentBlocks {
						if block.Text != nil {
							b.WriteString(*block.Text)
							b.WriteString("\n")
						}
					}
				}
			}
		}
		return b.String()
	}
	if resp.TextCompletionResponse != nil && len(resp.TextCompletionResponse.Choices) > 0 {
		var b strings.Builder
		for _, choice := range resp.TextCompletionResponse.Choices {
			if choice.TextCompletionResponseChoice != nil && choice.TextCompletionResponseChoice.Text != nil {
				b.WriteString(*choice.TextCompletionResponseChoice.Text)
				b.WriteString("\n")
			}
		}
		return b.String()
	}
	return ""
}
