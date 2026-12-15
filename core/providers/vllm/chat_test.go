package vllm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	schemas "github.com/maximhq/bifrost/core/schemas"
)

// TestChatCompletion_ExtraParamsForwardedAutomatically verifies that provider-specific
// extra params (e.g. chat_template_kwargs) are forwarded to vLLM without requiring
// the caller to set BifrostContextKeyPassthroughExtraParams on the context.
func TestChatCompletion_ExtraParamsForwardedAutomatically(t *testing.T) {
	t.Parallel()

	var capturedBody map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read error", http.StatusInternalServerError)
			return
		}
		if err := json.Unmarshal(body, &capturedBody); err != nil {
			http.Error(w, "json error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"id": "chatcmpl-test",
			"object": "chat.completion",
			"created": 1234567890,
			"model": "gemma",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "Hello!"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8}
		}`)
	}))
	defer server.Close()

	provider := newTestVLLMProvider()
	key := schemas.Key{
		ID:    "test-key",
		Value: schemas.SecretVar{Val: "test-api-key"},
		VLLMKeyConfig: &schemas.VLLMKeyConfig{
			URL: schemas.SecretVar{Val: server.URL},
		},
	}

	// Intentionally do NOT set BifrostContextKeyPassthroughExtraParams — the provider
	// should set it automatically.
	ctx := schemas.NewBifrostContext(context.Background(), schemas.NoDeadline)

	hello := "Hello"
	req := &schemas.BifrostChatRequest{
		Provider: schemas.VLLM,
		Model:    "gemma",
		Input: []schemas.ChatMessage{
			{
				Role:    schemas.ChatMessageRoleUser,
				Content: &schemas.ChatMessageContent{ContentStr: &hello},
			},
		},
		Params: &schemas.ChatParameters{
			ExtraParams: map[string]interface{}{
				"chat_template_kwargs": map[string]interface{}{
					"enable_thinking": true,
				},
			},
		},
	}

	_, bifrostErr := provider.ChatCompletion(ctx, key, req)
	if bifrostErr != nil {
		t.Fatalf("ChatCompletion returned error: %v", bifrostErr.Error.Message)
	}

	if capturedBody == nil {
		t.Fatal("mock server did not receive a request body")
	}

	rawKwargs, ok := capturedBody["chat_template_kwargs"]
	if !ok {
		t.Fatalf("chat_template_kwargs missing from outgoing request body; got keys: %v", keys(capturedBody))
	}

	kwargsMap, ok := rawKwargs.(map[string]interface{})
	if !ok {
		t.Fatalf("expected chat_template_kwargs to be an object, got %T", rawKwargs)
	}
	if kwargsMap["enable_thinking"] != true {
		t.Fatalf("expected enable_thinking=true, got %v", kwargsMap["enable_thinking"])
	}
}

func keys(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestChatCompletion_XHighReasoningEffortPreserved(t *testing.T) {
	t.Parallel()

	var capturedBody map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read error", http.StatusInternalServerError)
			return
		}
		if err := json.Unmarshal(body, &capturedBody); err != nil {
			http.Error(w, "json error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := fmt.Fprint(w, `{
			"id": "chatcmpl-test",
			"object": "chat.completion",
			"created": 1234567890,
			"model": "qwen/qwen3.8-27b",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "Hello!"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8}
		}`); err != nil {
			t.Errorf("write mock response: %v", err)
		}
	}))
	defer server.Close()

	provider := newTestVLLMProvider()
	key := schemas.Key{
		ID:    "test-key",
		Value: schemas.SecretVar{Val: "test-api-key"},
		VLLMKeyConfig: &schemas.VLLMKeyConfig{
			URL: schemas.SecretVar{Val: server.URL},
		},
	}

	ctx := schemas.NewBifrostContext(context.Background(), schemas.NoDeadline)

	hello := "Hello"
	xhigh := "xhigh"
	req := &schemas.BifrostChatRequest{
		Provider: schemas.VLLM,
		Model:    "qwen/qwen3.8-27b",
		Input: []schemas.ChatMessage{
			{
				Role:    schemas.ChatMessageRoleUser,
				Content: &schemas.ChatMessageContent{ContentStr: &hello},
			},
		},
		Params: &schemas.ChatParameters{
			Reasoning: &schemas.ChatReasoning{
				Effort: &xhigh,
			},
		},
	}

	_, bifrostErr := provider.ChatCompletion(ctx, key, req)
	if bifrostErr != nil {
		t.Fatalf("ChatCompletion returned error: %v", bifrostErr.Error.Message)
	}

	if capturedBody == nil {
		t.Fatal("mock server did not receive a request body")
	}

	rawEffort, ok := capturedBody["reasoning_effort"]
	if !ok {
		t.Fatalf("reasoning_effort missing from outgoing request body; got keys: %v", keys(capturedBody))
	}

	effortStr, ok := rawEffort.(string)
	if !ok {
		t.Fatalf("expected reasoning_effort to be a string, got %T", rawEffort)
	}

	if effortStr != "xhigh" {
		t.Fatalf("expected reasoning_effort=xhigh, got %q", effortStr)
	}
}

func TestResponses_XHighReasoningEffortPreserved(t *testing.T) {
	t.Parallel()

	var capturedBody map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read error", http.StatusInternalServerError)
			return
		}
		if err := json.Unmarshal(body, &capturedBody); err != nil {
			http.Error(w, "json error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := fmt.Fprint(w, `{
			"id": "resp-test",
			"object": "response",
			"created_at": 1234567890,
			"model": "qwen/qwen3.8-27b",
			"status": "completed",
			"output": [{
				"type": "message",
				"id": "msg_01",
				"role": "assistant",
				"content": [{"type": "text", "text": "Hello!"}]
			}],
			"usage": {"input_tokens": 5, "output_tokens": 3, "total_tokens": 8}
		}`); err != nil {
			t.Errorf("write mock response: %v", err)
		}
	}))
	defer server.Close()

	provider := newTestVLLMProvider()
	key := schemas.Key{
		ID:    "test-key",
		Value: schemas.SecretVar{Val: "test-api-key"},
		VLLMKeyConfig: &schemas.VLLMKeyConfig{
			URL: schemas.SecretVar{Val: server.URL},
		},
	}

	ctx := schemas.NewBifrostContext(context.Background(), schemas.NoDeadline)

	hello := "Hello"
	xhigh := "xhigh"
	req := &schemas.BifrostResponsesRequest{
		Provider: schemas.VLLM,
		Model:    "qwen/qwen3.8-27b",
		Input: []schemas.ResponsesMessage{
			{
				Role:    schemas.Ptr(schemas.ResponsesInputMessageRoleUser),
				Content: &schemas.ResponsesMessageContent{ContentStr: &hello},
			},
		},
		Params: &schemas.ResponsesParameters{
			Reasoning: &schemas.ResponsesParametersReasoning{
				Effort: &xhigh,
			},
		},
	}

	_, bifrostErr := provider.Responses(ctx, key, req)
	if bifrostErr != nil {
		t.Fatalf("Responses returned error: %v", bifrostErr.Error.Message)
	}

	if capturedBody == nil {
		t.Fatal("mock server did not receive a request body")
	}

	// Responses API format uses reasoning: { effort: "xhigh" }
	rawReasoning, ok := capturedBody["reasoning"]
	if !ok {
		t.Fatalf("reasoning missing from outgoing request body; got keys: %v", keys(capturedBody))
	}

	reasoningMap, ok := rawReasoning.(map[string]interface{})
	if !ok {
		t.Fatalf("expected reasoning to be an object, got %T", rawReasoning)
	}

	rawEffort, ok := reasoningMap["effort"]
	if !ok {
		t.Fatalf("effort missing from reasoning object; got keys: %v", keys(reasoningMap))
	}

	effortStr, ok := rawEffort.(string)
	if !ok {
		t.Fatalf("expected effort to be a string, got %T", rawEffort)
	}

	if effortStr != "xhigh" {
		t.Fatalf("expected reasoning.effort=xhigh, got %q", effortStr)
	}
}

// vLLM reports the matched stop string, or an integer stop token id, in the choice's stop_reason.
// Both must pass through, a string match must also fill stop_sequence, and a token id must not
// fail the response.
func TestChatCompletion_StopReasonPassthrough(t *testing.T) {
	tests := []struct {
		name          string
		stopReason    string
		wantReason    string
		wantNonString bool
		wantSeq       *string
	}{
		{"matched stop string", `"\nObservation:"`, "\nObservation:", false, schemas.Ptr("\nObservation:")},
		{"stop token id", `128001`, "128001", true, nil},
		{"natural end", `null`, "", false, nil},
	}
	key := func(url string) schemas.Key {
		return schemas.Key{ID: "k", Value: schemas.SecretVar{Val: "test"}, VLLMKeyConfig: &schemas.VLLMKeyConfig{URL: schemas.SecretVar{Val: url}}}
	}
	request := func() *schemas.BifrostChatRequest {
		return &schemas.BifrostChatRequest{Provider: schemas.VLLM, Model: "fake-model", Input: []schemas.ChatMessage{
			{Role: schemas.ChatMessageRoleUser, Content: &schemas.ChatMessageContent{ContentStr: schemas.Ptr("go")}},
		}}
	}
	check := func(t *testing.T, choice schemas.BifrostResponseChoice, wantReason string, wantNonString bool, wantSeq *string) {
		t.Helper()
		if wantReason == "" {
			if choice.StopReason != nil {
				t.Fatalf("stop_reason = %+v, want nil", choice.StopReason)
			}
		} else if choice.StopReason == nil || choice.StopReason.Value != wantReason || choice.StopReason.NonString != wantNonString {
			t.Fatalf("stop_reason = %+v, want %q (non-string %v)", choice.StopReason, wantReason, wantNonString)
		}
		if (wantSeq == nil) != (choice.StopSequence == nil) || (wantSeq != nil && *choice.StopSequence != *wantSeq) {
			t.Fatalf("stop_sequence = %v, want %v", choice.StopSequence, wantSeq)
		}
	}

	for _, tt := range tests {
		t.Run(tt.name+"/non-stream", func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"id":"c","object":"chat.completion","created":1,"model":"fake-model","choices":[{"index":0,"message":{"role":"assistant","content":"Thought"},"finish_reason":"stop","stop_reason":%s}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`, tt.stopReason)
			}))
			defer server.Close()
			resp, bifrostErr := newTestVLLMProvider().ChatCompletion(schemas.NewBifrostContext(context.Background(), schemas.NoDeadline), key(server.URL), request())
			if bifrostErr != nil {
				t.Fatalf("ChatCompletion error: %v", bifrostErr.Error.Message)
			}
			check(t, resp.Choices[0], tt.wantReason, tt.wantNonString, tt.wantSeq)
			if (tt.wantSeq == nil) != (resp.Choices[0].StopString == nil) {
				t.Fatalf("deprecated stop = %v, want it to mirror stop_sequence %v", resp.Choices[0].StopString, tt.wantSeq)
			}
		})
		t.Run(tt.name+"/stream", func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, `data: {"id":"c","object":"chat.completion.chunk","created":1,"model":"fake-model","choices":[{"index":0,"delta":{"role":"assistant","content":"Thought"},"finish_reason":null}]}`+"\n\n")
				fmt.Fprintf(w, `data: {"id":"c","object":"chat.completion.chunk","created":1,"model":"fake-model","choices":[{"index":0,"delta":{},"finish_reason":"stop","stop_reason":%s}]}`+"\n\n", tt.stopReason)
				fmt.Fprint(w, "data: [DONE]\n\n")
			}))
			defer server.Close()
			provider := newTestVLLMResponsesStreamProvider(t, false, false)
			stream, bifrostErr := provider.ChatCompletionStream(schemas.NewBifrostContext(context.Background(), schemas.NoDeadline), noopPostHookRunner, nil, key(server.URL), request())
			if bifrostErr != nil {
				t.Fatalf("ChatCompletionStream error: %v", bifrostErr.Error.Message)
			}
			var terminal *schemas.BifrostResponseChoice
			for _, chunk := range drainStreamWithTimeout(t, stream, 10*time.Second) {
				if chunk.BifrostError != nil {
					t.Fatalf("stream error: %v", chunk.BifrostError.Error.Message)
				}
				if chunk.BifrostChatResponse != nil {
					for i := range chunk.BifrostChatResponse.Choices {
						if c := chunk.BifrostChatResponse.Choices[i]; c.FinishReason != nil {
							terminal = &c
						}
					}
				}
			}
			if terminal == nil {
				t.Fatal("no chunk carried finish_reason")
			}
			check(t, *terminal, tt.wantReason, tt.wantNonString, tt.wantSeq)
		})
	}
}
