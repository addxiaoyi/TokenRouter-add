package upstream

import (
	"net/http"
	"testing"
)

// TestClassifyCapabilityError covers relay capability wording across statuses
// and media families. Each recognized case must name the narrow scope that
// health handling is allowed to cool.
func TestClassifyCapabilityError(t *testing.T) {
	tests := []struct {
		name       string              // capability wording scenario
		statusCode int                 // upstream HTTP response status
		body       string              // raw upstream error fixture
		want       CapabilityErrorKind // expected narrow capability scope
	}{
		{"image not enabled 403", http.StatusForbidden, `{"error":{"message":"Image generation is not enabled for this group"}}`, CapabilityErrorImageGeneration},
		{"video not enabled 400", http.StatusBadRequest, `{"error":{"message":"video generation is not enabled for this group"}}`, CapabilityErrorVideoGeneration},
		{"audio not enabled 422", http.StatusUnprocessableEntity, `{"error":{"message":"Audio generation not enabled"}}`, CapabilityErrorAudioGeneration},
		{"bare generation not enabled", http.StatusForbidden, `{"error":{"message":"generation is not enabled for this group"}}`, CapabilityErrorMediaEndpoint},
		{"group does not support model", http.StatusForbidden, `{"error":{"message":"The current group does not support the requested model"}}`, CapabilityErrorModel},
		{"model not supported by configured provider", http.StatusNotFound, `{"error":{"message":"Model gpt-x is not supported by any configured provider/account in this group"}}`, CapabilityErrorModel},
		{"unsupported model", http.StatusBadRequest, `{"error":{"message":"unsupported model: gpt-x"}}`, CapabilityErrorModel},
		{"model does not exist", http.StatusNotFound, `{"error":{"message":"The model gpt-x does not exist"}}`, CapabilityErrorModel},
		{"model not found code", http.StatusNotFound, `{"error":{"code":"model_not_found","message":"model not found"}}`, CapabilityErrorModel},
		{"chinese model offline", http.StatusBadRequest, `{"error":{"message":"模型不存在或已下线"}}`, CapabilityErrorModel},
		{"chinese group unsupported model", http.StatusForbidden, `{"error":{"message":"当前分组不支持该模型"}}`, CapabilityErrorModel},
		{"chinese image not enabled", http.StatusForbidden, `{"error":{"message":"生图未开通"}}`, CapabilityErrorImageGeneration},
		{"chinese media endpoint", http.StatusBadRequest, `{"error":{"message":"该模型是媒体能力模型，请改用 /v1/images/generations"}}`, CapabilityErrorImageGeneration},
		{"chinese video endpoint", http.StatusBadRequest, `{"error":{"message":"是 video 模型请使用 /v1/videos"}}`, CapabilityErrorVideoGeneration},
		{"english video endpoint", http.StatusBadRequest, `{"error":{"message":"please use the /v1/videos endpoint for this model"}}`, CapabilityErrorVideoGeneration},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClassifyCapabilityError(tt.statusCode, []byte(tt.body)); got != tt.want {
				t.Fatalf("ClassifyCapabilityError() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestClassifyCapabilityErrorExclusions keeps account, billing, content, and
// parameter failures out of capability scope. Those responses reuse words
// such as "not supported" but must retain their ordinary health handling.
func TestClassifyCapabilityErrorExclusions(t *testing.T) {
	tests := []struct {
		name       string // excluded failure scenario
		statusCode int    // upstream HTTP response status
		body       string // raw upstream error fixture
	}{
		{"balance 403", http.StatusForbidden, `{"error":{"message":"insufficient balance"}}`},
		{"quota 403", http.StatusForbidden, `{"error":{"message":"quota exceeded for image generation"}}`},
		{"account suspended", http.StatusForbidden, `{"error":{"message":"account suspended"}}`},
		{"content rejection", http.StatusBadRequest, `{"error":{"message":"image generation rejected by content policy"}}`},
		{"reasoning effort parameter", http.StatusBadRequest, `{"error":{"message":"model does not support reasoning effort xhigh"}}`},
		{"function call parameter", http.StatusBadRequest, `{"error":{"message":"function calling is not supported by this model"}}`},
		{"audio input parameter", http.StatusBadRequest, `{"error":{"message":"this model does not support audio input"}}`},
		{"video input parameter", http.StatusBadRequest, `{"error":{"message":"video input is not supported"}}`},
		{"thinking budget parameter", http.StatusBadRequest, `{"error":{"message":"thinking budget is not supported for this model"}}`},
		{"unsupported parameter", http.StatusBadRequest, `{"error":{"message":"unsupported parameter: model"}}`},
		{"endpoint not found", http.StatusNotFound, `{"error":{"message":"endpoint not found"}}`},
		{"generic forbidden", http.StatusForbidden, `{"error":{"message":"permission denied"}}`},
		{"capability wording on 429", http.StatusTooManyRequests, `{"error":{"message":"image generation is not enabled for this group"}}`},
		{"capability wording on 500", http.StatusInternalServerError, `{"error":{"message":"model not found"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClassifyCapabilityError(tt.statusCode, []byte(tt.body)); got != CapabilityErrorNone {
				t.Fatalf("ClassifyCapabilityError() = %v, want none", got)
			}
		})
	}
}
