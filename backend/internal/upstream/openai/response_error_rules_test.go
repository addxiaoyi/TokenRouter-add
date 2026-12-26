package openai

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	protocolopenai "github.com/TokenFlux/TokenRouter/internal/protocol/openai"
)

// TestIsOpenAICodexPlanGatedModelError compares detail and nested-message plan
// rejection with unrelated, empty, and different-status bodies. It checks
// supported Codex plan evidence qualifies only under the expected 400 status.
func TestIsOpenAICodexPlanGatedModelError(t *testing.T) {
	tests := []struct {
		name       string // plan rejection case description
		statusCode int    // upstream fixture HTTP status
		body       []byte // upstream plan rejection bytes
		want       bool   // expected plan rejection result
	}{
		{
			name:       "400 codex plan gated detail payload",
			statusCode: http.StatusBadRequest,
			body:       []byte(`{"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT provider."}`),
			want:       true,
		},
		{
			name:       "400 codex plan gated error message payload",
			statusCode: http.StatusBadRequest,
			body:       []byte(`{"error":{"message":"The 'gpt-5.4' model is not supported when using Codex with a ChatGPT provider."}}`),
			want:       true,
		},
		{
			name:       "400 unrelated invalid request does not match",
			statusCode: http.StatusBadRequest,
			body:       []byte(`{"error":{"message":"Invalid schema for response_format 'agentic_plan'"}}`),
			want:       false,
		},
		{
			name:       "404 with plan gated message does not match",
			statusCode: http.StatusNotFound,
			body:       []byte(`{"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT provider."}`),
			want:       false,
		},
		{
			name:       "400 empty body does not match",
			statusCode: http.StatusBadRequest,
			body:       nil,
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsCodexPlanGatedModelError(tt.statusCode, tt.body); got != tt.want {
				t.Fatalf("IsCodexPlanGatedModelError() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestExtractOpenAISSETerminalEventUsesEventField supplies an error frame whose
// JSON omits its event type. It checks the event line supplies terminal
// classification and the nested failure message remains readable.
func TestExtractOpenAISSETerminalEventUsesEventField(t *testing.T) {
	t.Parallel()

	body := "event: error\n" +
		"data: {\"error\":{\"message\":\"provider failed\"}}\n\n" +
		"data: [DONE]\n\n"
	eventType, payload, ok := protocolopenai.ExtractOpenAISSETerminalEvent(body)
	require.True(t, ok)
	require.Equal(t, "error", eventType)
	require.Equal(t, "provider failed", ExtractOpenAISSEErrorMessage(payload))
}

// TestIsOpenAIProviderScopedBadRequest supplies lane-scoped 400/404
// rejections seen in heterogeneous pools alongside generic client errors.
// It checks only provider-scoped evidence qualifies for provider switching,
// and echoed request content outside error fields cannot manufacture a match.
func TestIsOpenAIProviderScopedBadRequest(t *testing.T) {
	tests := []struct {
		name       string // rejection case description
		statusCode int    // upstream fixture HTTP status
		msg        string // caller-extracted upstream message
		body       []byte // upstream error bytes
		want       bool   // expected provider-scoped result
	}{
		{
			name:       "400 model_not_found in message",
			statusCode: http.StatusBadRequest,
			msg:        "DeepAI lane rejected the request (400 model_not_found).",
			want:       true,
		},
		{
			name:       "404 model_not_found code",
			statusCode: http.StatusNotFound,
			body:       []byte(`{"error":{"code":"model_not_found","message":"nope"}}`),
			want:       true,
		},
		{
			name:       "400 free tier prompt cap",
			statusCode: http.StatusBadRequest,
			body:       []byte(`{"error":{"message":"This prompt is longer than the free tier allows for a single request. Shorten it, or add credits to use this model without the cap."}}`),
			want:       true,
		},
		{
			name:       "400 reasoning_effort enum differs by lane",
			statusCode: http.StatusBadRequest,
			msg:        "reasoning_effort must be one of: none, low, high, max",
			want:       true,
		},
		{
			name:       "400 unsupported parameter",
			statusCode: http.StatusBadRequest,
			body:       []byte(`{"error":{"code":"unsupported_parameter","message":"bad param"}}`),
			want:       true,
		},
		{
			name:       "400 generic invalid request stays client error",
			statusCode: http.StatusBadRequest,
			body:       []byte(`{"error":{"type":"invalid_request_error","message":"messages[0].content is required"}}`),
			want:       false,
		},
		{
			name:       "400 echoed user content does not match",
			statusCode: http.StatusBadRequest,
			body:       []byte(`{"error":{"message":"invalid schema"},"echo":"model_not_found reasoning_effort must be"}`),
			want:       false,
		},
		{
			name:       "500 model_not_found is not this classifier",
			statusCode: http.StatusInternalServerError,
			msg:        "model_not_found",
			want:       false,
		},
		{
			name:       "400 empty evidence",
			statusCode: http.StatusBadRequest,
			want:       false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want,
				IsOpenAIProviderScopedBadRequest(tt.statusCode, tt.msg, tt.body))
		})
	}
}
