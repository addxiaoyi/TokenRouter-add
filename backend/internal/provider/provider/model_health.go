package provider

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/TokenFlux/TokenRouter/internal/provider"
	"github.com/TokenFlux/TokenRouter/internal/upstream"
	"github.com/TokenFlux/TokenRouter/internal/upstream/grok"
	"github.com/TokenFlux/TokenRouter/internal/upstream/openai"
)

// model_health.go resolves failed model identities and forwards
// unavailable-model and Spark limit observations to health services. OpenAI
// and Grok inputs already name the mapped target, while Antigravity can still
// resolve a request model through its thinking-aware rules; other platforms
// use the provider mapping.
//
// LimitKey retains the trimmed input when resolution produces no usable
// target, preventing a blank cooldown key from replacing a known request
// identity. ObserveCapability passes that key with the unified capability
// classification before any provider-wide policy can run, while Observe keeps
// plan-gating classification for the remaining model failures. Spark
// rate-limit handling uses the same key resolution with the current attempt's
// thinking setting.

// ModelHealth translates model identities and platform errors into provider
// health observations.
type ModelHealth struct {
	// ImageOutput supplies final-route output evidence for cooldown classification.
	// Missing readers leave explicit image endpoint observations as the available evidence.
	ImageOutput func(context.Context, *provider.Record, string) bool
	Health      *provider.HealthService // provider health rule service
}

// LimitKey resolves the model identity used by provider cooldown state. A nil
// record or empty trimmed input returns that trimmed input immediately. OpenAI
// and Grok callers supply already mapped upstream names, with Grok applying its
// platform normalization.
//
// Antigravity resolution includes the attempt's thinking setting, and remaining
// platforms resolve one provider mapping. If either resolution yields an empty
// result, the original trimmed name remains the key, so model health does not
// lose the identity that the caller observed.
func (s *ModelHealth) LimitKey(value *provider.Record, requested string, thinking *bool) string {
	key := strings.TrimSpace(requested)
	if value == nil || key == "" {
		return key
	}
	if value.Platform == provider.PlatformAntigravity {
		mapped := FinalAntigravityModel(value, key, thinking)
		if mapped = strings.TrimSpace(mapped); mapped != "" {
			return mapped
		}
		// An empty Antigravity target leaves the observed input available as the
		// cooldown identity, including the name supplied for this thinking setting.
		return key
	}
	// These callers have already applied provider mapping to the upstream model.
	// Reapplying an alias chain would associate the observed failure with another
	// model's cooldown.
	if value.Platform == provider.PlatformOpenAI || value.Platform == provider.PlatformGrok {
		normalized := key
		if value.IsGrok() {
			normalized = grok.NormalizeModelID(key)
		}
		if normalized = strings.TrimSpace(normalized); normalized != "" {
			return normalized
		}
		// An empty normalization cannot replace the failed upstream identity. Keep
		// that input for health state associated with this attempt's model.
		return key
	}
	mapped, _ := provider.ResolveMappedModel(provider.ResolveModelMapping(value, ModelDefaults()), key)
	if mapped = strings.TrimSpace(mapped); mapped != "" {
		return mapped
	}
	// A blank configured target supplies no usable cooldown name. Retain the
	// observed request identity so model state can still reference this failure.
	return key
}

// ObserveCapability classifies a capability rejection and installs only its
// model or media cooldown. Codex plan gating uses the same isolation with its
// endpoint-specific image semantics. It returns false for other failures so
// ordinary policy can classify them, and true for every recognized capability
// rejection even when no model key or storage is available. Callers run it
// before pool, custom-code, temporary-rule, and forbidden handling so none of
// those policies can widen the named scope to the whole provider.
func (s *ModelHealth) ObserveCapability(ctx context.Context, value *provider.Record, model string, status int, body []byte, thinking *bool, imagesEndpoint bool) bool {
	if value == nil {
		return false
	}
	kind := upstream.ClassifyCapabilityError(status, body)
	if kind == upstream.CapabilityErrorNone {
		if !value.IsOpenAIOAuthLike() || !openai.IsCodexPlanGatedModelError(status, body) {
			return false
		}
		if s == nil || s.Health == nil {
			return true
		}
		key := s.LimitKey(value, model, thinking)
		image := imagesEndpoint
		if !image && s.ImageOutput != nil {
			image = s.ImageOutput(ctx, value, key)
		}
		return s.Health.ApplyModelUnavailable(ctx, value, status, provider.ModelFailureObservation{CodexPlanGated: true, ModelKey: key, ImageModel: image, ImagesEndpoint: imagesEndpoint})
	}
	if s == nil || s.Health == nil {
		return true
	}
	key := s.LimitKey(value, model, thinking)
	reason := ""
	if upstream.IsModelNotFoundError(status, body) {
		reason = provider.ModelNotFoundReason
	}
	return s.Health.ApplyCapabilityCooldown(ctx, value, provider.CapabilityFailureObservation{
		ModelKey:        key,
		ImageCapability: kind == upstream.CapabilityErrorImageGeneration,
		Reason:          reason,
	})
}

// Observe classifies a model failure and returns whether Health handled it.
// Capability rejections are handled first at model scope; remaining failures
// use plan-gating classification with endpoint intent or resolved output
// evidence. Health must be configured before observations are submitted.
func (s *ModelHealth) Observe(ctx context.Context, value *provider.Record, model string, status int, body []byte, thinking *bool, imagesEndpoint bool) bool {
	if s.ObserveCapability(ctx, value, model, status, body, thinking, imagesEndpoint) {
		return true
	}
	if s == nil || s.Health == nil {
		return false
	}
	key := s.LimitKey(value, model, thinking)
	image := imagesEndpoint
	if !image && s.ImageOutput != nil {
		image = s.ImageOutput(ctx, value, key)
	}
	return s.Health.ApplyModelUnavailable(ctx, value, status, provider.ModelFailureObservation{NotFound: upstream.IsModelNotFoundError(status, body), CodexPlanGated: openai.IsCodexPlanGatedModelError(status, body), ModelKey: key, ImageModel: image, ImagesEndpoint: imagesEndpoint})
}

// ObserveSparkRateLimit passes the resolved model key and Spark classification
// to Health and returns whether it handled the limit. Callers supply this
// attempt's model, thinking setting, headers, and body for reset
// classification.
func (s *ModelHealth) ObserveSparkRateLimit(ctx context.Context, value *provider.Record, model string, status int, headers http.Header, body []byte, thinking *bool) bool {
	key := s.LimitKey(value, model, thinking)
	return s.Health.ApplySparkRateLimit(ctx, value, key, status, openai.IsCodexSparkModel(model), func() (provider.OpenAI429Disposition, *time.Time) { return ClassifyOpenAI429(headers, body) })
}
