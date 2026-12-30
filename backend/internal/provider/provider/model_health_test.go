package provider

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	providercore "github.com/TokenFlux/TokenRouter/internal/provider"
	"github.com/TokenFlux/TokenRouter/internal/routing/capability"
)

// capabilityHealthStore captures scoped model cooldowns separately from every
// provider-wide write capability handling must never perform.
type capabilityHealthStore struct {
	providercore.HealthStore                           // unimplemented provider health methods
	tempCalls                int                       // captured provider suspension writes
	setErrorCalls            int                       // captured provider error-state writes
	rateLimitCalls           int                       // captured provider-wide limit writes
	modelCalls               []capabilityModelCooldown // captured scoped cooldown writes
}

// capabilityModelCooldown records one scoped cooldown write for assertions.
type capabilityModelCooldown struct {
	scope   string    // model or media scheduling key
	resetAt time.Time // captured cooldown deadline
	reason  string    // stored cooldown diagnostic
}

// capabilityForbiddenCounter captures forbidden-response counting that
// capability handling must never trigger.
type capabilityForbiddenCounter struct {
	increments int // captured 403 count increments
}

// SetTempUnschedulable counts provider-wide suspension writes.
func (s *capabilityHealthStore) SetTempUnschedulable(context.Context, int64, time.Time, string) error {
	s.tempCalls++
	return nil
}

// SetError counts provider error-state writes.
func (s *capabilityHealthStore) SetError(context.Context, int64, string) error {
	s.setErrorCalls++
	return nil
}

// SetRateLimited counts provider-wide rate-limit writes.
func (s *capabilityHealthStore) SetRateLimited(context.Context, int64, time.Time) error {
	s.rateLimitCalls++
	return nil
}

// SetModelRateLimit captures one scoped cooldown write.
func (s *capabilityHealthStore) SetModelRateLimit(_ context.Context, _ int64, scope string, resetAt time.Time, reasons ...string) error {
	reason := ""
	if len(reasons) > 0 {
		reason = reasons[0]
	}
	s.modelCalls = append(s.modelCalls, capabilityModelCooldown{scope: scope, resetAt: resetAt, reason: reason})
	return nil
}

// IncrementOpenAI403Count counts forbidden-response increments.
func (c *capabilityForbiddenCounter) IncrementOpenAI403Count(context.Context, int64, int) (int64, error) {
	c.increments++
	return int64(c.increments), nil
}

// ResetOpenAI403Count accepts counter resets without recording them.
func (c *capabilityForbiddenCounter) ResetOpenAI403Count(context.Context, int64) error {
	return nil
}

// newCapabilityHealthObserver binds production health rules to capture stores.
func newCapabilityHealthObserver(store *capabilityHealthStore, counter *capabilityForbiddenCounter) *UpstreamHealth {
	core := providercore.NewHealthService(store, nil, providercore.HealthOptions{ForbiddenCounter: counter})
	return &UpstreamHealth{Core: core, Models: &ModelHealth{Health: core}, Limits: &RateLimitObserver{Health: core}}
}

// requireCapabilityIsolation asserts no provider-wide write or 403 count ran.
func requireCapabilityIsolation(t *testing.T, store *capabilityHealthStore, counter *capabilityForbiddenCounter) {
	t.Helper()
	require.Zero(t, store.tempCalls, "capability error must not temp-unschedule the provider")
	require.Zero(t, store.setErrorCalls, "capability error must not set provider error state")
	require.Zero(t, store.rateLimitCalls, "capability error must not rate-limit the provider")
	require.Zero(t, counter.increments, "capability error must not count toward 403 disable")
}

// capabilityScopes returns the captured cooldown scopes in write order.
func capabilityScopes(store *capabilityHealthStore) []string {
	scopes := make([]string, 0, len(store.modelCalls))
	for _, call := range store.modelCalls {
		scopes = append(scopes, call.scope)
	}
	return scopes
}

// TestCapabilityHealthIsolationAcrossEntries sends recognized capability
// rejections through the generic, OpenAI, and Grok health entries. Every
// entry must write only scoped cooldowns and leave provider state untouched.
func TestCapabilityHealthIsolationAcrossEntries(t *testing.T) {
	tests := []struct {
		name       string   // capability entry scenario
		entry      string   // health entry under test
		platform   string   // provider platform fixture
		status     int      // upstream HTTP response status
		body       string   // raw upstream error fixture
		model      string   // attempted upstream model
		wantScopes []string // expected scoped cooldown keys
	}{
		{"generic image not enabled", "generic", capability.PlatformOpenAI, http.StatusForbidden, `{"error":{"message":"Image generation is not enabled for this group"}}`, "gpt-image-2", []string{"gpt-image-2", providercore.OpenAIImageGenerationRateLimitKey}},
		{"generic group unsupported model", "generic", capability.PlatformOpenAI, http.StatusForbidden, `{"error":{"message":"The current group does not support the requested model"}}`, "gpt-5.5", []string{"gpt-5.5"}},
		{"generic configured provider missing model", "generic", capability.PlatformAnthropic, http.StatusNotFound, `{"error":{"message":"Model claude-x is not supported by any configured provider/account in this group"}}`, "claude-x", []string{"claude-x"}},
		{"generic chinese media endpoint", "generic", capability.PlatformOpenAI, http.StatusBadRequest, `{"error":{"message":"该模型是媒体能力模型，请改用 /v1/images/generations"}}`, "gpt-image-2", []string{"gpt-image-2", providercore.OpenAIImageGenerationRateLimitKey}},
		{"generic chinese video endpoint", "generic", capability.PlatformOpenAI, http.StatusBadRequest, `{"error":{"message":"是 video 模型请使用 /v1/videos"}}`, "video-x", []string{"video-x"}},
		{"openai image not enabled", "openai", capability.PlatformOpenAI, http.StatusForbidden, `{"error":{"message":"Image generation is not enabled for this group"}}`, "gpt-image-2", []string{"gpt-image-2", providercore.OpenAIImageGenerationRateLimitKey}},
		{"grok group unsupported model", "grok", capability.PlatformGrok, http.StatusForbidden, `{"error":{"message":"The current group does not support the requested model"}}`, "grok-4.5", []string{"grok-4.5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &capabilityHealthStore{}
			counter := &capabilityForbiddenCounter{}
			observer := newCapabilityHealthObserver(store, counter)
			record := &providercore.Record{ID: 77, Platform: tt.platform, Type: capability.ProviderTypeAPIKey, Credentials: map[string]any{}}
			observation := HealthObservation{Status: tt.status, Body: []byte(tt.body), Model: tt.model, ModelProvided: true, EffectiveModel: tt.model}
			before := time.Now()
			var decision providercore.UpstreamErrorDecision
			switch tt.entry {
			case "openai":
				health := &OpenAIResponseHealth{Health: observer, Runtime: providercore.NewRuntimeBlockState(time.Now)}
				decision = health.Apply(context.Background(), record, OpenAIResponseHealthInput{Observation: observation, Models: []string{tt.model}})
			case "grok":
				health := &GrokHealth{Health: observer, Runtime: providercore.NewRuntimeBlockState(time.Now), NormalizeModel: func(_ *providercore.Record, model string) string { return model }}
				decision = health.ObserveError(context.Background(), record, GrokHealthInput{Observation: observation, Models: []string{tt.model}})
			default:
				decision = observer.ApplyUpstreamError(context.Background(), record, observation)
			}
			require.True(t, decision.StopScheduling)
			require.Equal(t, tt.wantScopes, capabilityScopes(store))
			for _, call := range store.modelCalls {
				require.WithinDuration(t, before.Add(providercore.CapabilityCooldown), call.resetAt, 5*time.Second)
			}
			requireCapabilityIsolation(t, store, counter)
		})
	}
}

// TestCapabilityHealthPoolAndCustomCodesStayScoped enables pool mode and a
// matching custom error code for a capability rejection. Neither explicit
// policy may upgrade the named model scope into provider disable state.
func TestCapabilityHealthPoolAndCustomCodesStayScoped(t *testing.T) {
	for _, tt := range []struct {
		name        string         // explicit policy scenario
		credentials map[string]any // provider policy fixture
	}{
		{"pool mode", map[string]any{"pool_mode": true}},
		{"custom code matched", map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(http.StatusForbidden)}}},
		{"custom code skipped", map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(http.StatusServiceUnavailable)}}},
		{"pool and custom matched", map[string]any{"pool_mode": true, "custom_error_codes_enabled": true, "custom_error_codes": []any{float64(http.StatusForbidden)}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &capabilityHealthStore{}
			counter := &capabilityForbiddenCounter{}
			observer := newCapabilityHealthObserver(store, counter)
			record := &providercore.Record{ID: 78, Platform: capability.PlatformOpenAI, Type: capability.ProviderTypeAPIKey, Credentials: tt.credentials}
			decision := observer.ApplyUpstreamError(context.Background(), record, HealthObservation{
				Status: http.StatusForbidden, Body: []byte(`{"error":{"message":"The current group does not support the requested model"}}`),
				Model: "gpt-5.5", ModelProvided: true, EffectiveModel: "gpt-5.5",
			})
			require.True(t, decision.StopScheduling)
			require.Equal(t, []string{"gpt-5.5"}, capabilityScopes(store))
			requireCapabilityIsolation(t, store, counter)
		})
	}
}

// TestCapabilityHealthEmptyModelScopes covers capability rejections without a
// model name. Image capability writes its dedicated scope, while other kinds
// remain handled with no guessed cooldown and no provider punishment.
func TestCapabilityHealthEmptyModelScopes(t *testing.T) {
	store := &capabilityHealthStore{}
	counter := &capabilityForbiddenCounter{}
	observer := newCapabilityHealthObserver(store, counter)
	record := &providercore.Record{ID: 79, Platform: capability.PlatformOpenAI, Type: capability.ProviderTypeAPIKey, Credentials: map[string]any{}}

	decision := observer.ApplyUpstreamError(context.Background(), record, HealthObservation{
		Status: http.StatusForbidden, Body: []byte(`{"error":{"message":"Image generation is not enabled for this group"}}`),
	})
	require.True(t, decision.StopScheduling)
	require.Equal(t, []string{providercore.OpenAIImageGenerationRateLimitKey}, capabilityScopes(store))

	decision = observer.ApplyUpstreamError(context.Background(), record, HealthObservation{
		Status: http.StatusForbidden, Body: []byte(`{"error":{"message":"The current group does not support the requested model"}}`),
	})
	require.True(t, decision.StopScheduling)
	require.Len(t, store.modelCalls, 1, "model capability without a model name must not guess a scope")
	requireCapabilityIsolation(t, store, counter)
}

// TestCapabilityHealthExclusionsKeepOrdinaryHandling sends balance and
// parameter failures through generic health. They must not receive capability
// cooldowns, so their established account and request handling still applies.
func TestCapabilityHealthExclusionsKeepOrdinaryHandling(t *testing.T) {
	for _, tt := range []struct {
		name   string // excluded failure scenario
		status int    // upstream HTTP response status
		body   string // raw upstream error fixture
	}{
		{"balance 403", http.StatusForbidden, `{"error":{"message":"insufficient balance"}}`},
		{"reasoning effort 400", http.StatusBadRequest, `{"error":{"message":"model does not support reasoning effort xhigh"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &capabilityHealthStore{}
			counter := &capabilityForbiddenCounter{}
			observer := newCapabilityHealthObserver(store, counter)
			record := &providercore.Record{ID: 80, Platform: capability.PlatformOpenAI, Type: capability.ProviderTypeAPIKey, Credentials: map[string]any{}}
			observer.ApplyUpstreamError(context.Background(), record, HealthObservation{
				Status: tt.status, Body: []byte(tt.body), Model: "gpt-5.5", ModelProvided: true, EffectiveModel: "gpt-5.5",
			})
			require.Empty(t, store.modelCalls, "excluded failure must not receive a capability cooldown")
		})
	}
}

// TestCapabilityHealthGeminiAndAntigravityEntries sends capability rejections
// through the platform observers that previously filtered by status policy.
// Both must delegate to scoped health even when custom codes exclude the
// status, and neither may write provider-wide state.
func TestCapabilityHealthGeminiAndAntigravityEntries(t *testing.T) {
	credentials := map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(http.StatusServiceUnavailable)}}
	body := []byte(`{"error":{"message":"The current group does not support the requested model"}}`)

	store := &capabilityHealthStore{}
	counter := &capabilityForbiddenCounter{}
	gemini := &GeminiErrorObserver{Other: newCapabilityHealthObserver(store, counter)}
	record := &providercore.Record{ID: 81, Platform: capability.PlatformGemini, Type: capability.ProviderTypeAPIKey, Credentials: credentials}
	updated := gemini.Observe(context.Background(), record, http.StatusForbidden, http.Header{}, body, HealthObservation{
		Status: http.StatusForbidden, Body: body, Model: "gemini-x", ModelProvided: true, EffectiveModel: "gemini-x",
	})
	require.Same(t, record, updated)
	require.Equal(t, []string{"gemini-x"}, capabilityScopes(store))
	requireCapabilityIsolation(t, store, counter)

	store = &capabilityHealthStore{}
	counter = &capabilityForbiddenCounter{}
	antigravity := &AntigravityErrorObserver{Other: newCapabilityHealthObserver(store, counter)}
	record = &providercore.Record{ID: 82, Platform: capability.PlatformAntigravity, Type: capability.ProviderTypeOAuth, Credentials: credentials}
	result := antigravity.Observe(AntigravityErrorInput{
		Context: context.Background(), Provider: record, Status: http.StatusForbidden, Body: body,
		RequestedModel: "claude-x", OtherObservation: HealthObservation{Status: http.StatusForbidden, Body: body},
	})
	require.Nil(t, result)
	require.Equal(t, []string{"claude-x"}, capabilityScopes(store))
	requireCapabilityIsolation(t, store, counter)
}
