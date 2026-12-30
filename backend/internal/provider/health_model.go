package provider

import (
	"context"
	"strings"
	"time"
)

// health_model.go selects model-specific cooldowns for capability rejections,
// missing models, and Codex plan restrictions.
// An unavailable model pauses a provider/model pair while other model scopes
// remain selectable. Capability rejections name that narrow scope directly, so
// pool mode and administrator error-code policy never widen them into a
// provider pause or a forbidden-response count. A not-found classification
// takes precedence over an OAuth-like Codex plan restriction.
//
// Endpoint intent matters for plan-gated image models. A rejection through a
// text endpoint is handled without installing a model cooldown because it does
// not establish that the same model's Images endpoint is unavailable. Image
// capability rejections also cool the dedicated image scope, which remains
// writable when the attempt has no model name. A logged write failure retains
// the handled result, letting the caller keep the failure scoped.

// Model-unavailability durations and reason values pair not-found or Codex
// plan-gated observations with their dedicated stored model cooldowns.
const (
	ModelNotFoundCooldown       = 30 * time.Minute
	ModelNotFoundReason         = "upstream_404_model_not_found"
	CodexPlanGatedModelCooldown = 30 * time.Minute
	CodexPlanGatedModelReason   = "upstream_400_codex_plan_gated_model"
	CapabilityCooldown          = 30 * time.Minute
	CapabilityReason            = "upstream_capability_unavailable"
)

// ModelFailureObservation holds a canonical model key and classified
// failure/endpoint intent for one attempt.
type ModelFailureObservation struct {
	// NotFound and CodexPlanGated supply ordered classification. NotFound selects
	// its cooldown first; a plan-gated observation requires an OAuth-like OpenAI
	// record before it selects its own reason.
	NotFound       bool // missing model classification
	CodexPlanGated bool // subscription plan restriction
	// ModelKey identifies the normalized scheduling scope. ApplyModelUnavailable
	// requires a nonempty key before its write or handled image-endpoint exception
	// can be selected.
	ModelKey string
	// ImageModel and ImagesEndpoint keep plan-gated text observations separate
	// from native image intent. Their text/image combination can return handled
	// before writing the model scope.
	ImageModel     bool // image model classification
	ImagesEndpoint bool // native image endpoint
}

// CapabilityFailureObservation holds the canonical model key and media scope
// classified from one upstream capability rejection.
type CapabilityFailureObservation struct {
	// ModelKey identifies the normalized scheduling scope. An empty key writes
	// no model cooldown; image capability can still write its dedicated scope,
	// and other capability kinds remain handled without any provider pause.
	ModelKey string
	// ImageCapability adds the dedicated image-generation scope beside any
	// model scope. Scheduling checks that scope only for image requests, so
	// text models on the same provider remain selectable.
	ImageCapability bool
	// Reason overrides the stored model-scope diagnostic when the classifier
	// recognized a more specific established failure, such as a 404 model
	// not found. Empty selects CapabilityReason.
	Reason string
}

// ApplyCapabilityCooldown installs the fixed model-scope cooldown for a
// classified capability rejection and reports it handled. Pool mode, custom
// error codes, and temporary-rule configuration do not participate: the
// upstream response already named the unavailable model or media scope, and
// widening it would pause unrelated models on the provider.
//
// A nonempty model key writes that provider/model scope. Image capability
// also writes the dedicated image scope, including when no model key is
// known. Other capability kinds without a model key write nothing rather
// than guessing a scope. Missing storage still returns true after logging,
// so callers cannot fall through to provider-wide forbidden handling.
func (s *HealthService) ApplyCapabilityCooldown(ctx context.Context, value *Record, observation CapabilityFailureObservation) bool {
	if value == nil {
		return false
	}
	type scopedCooldown struct {
		scope  string // model or media scheduling key
		reason string // stored cooldown diagnostic
	}
	var scopes []scopedCooldown
	if key := strings.TrimSpace(observation.ModelKey); key != "" {
		reason := strings.TrimSpace(observation.Reason)
		if reason == "" {
			reason = CapabilityReason
		}
		scopes = append(scopes, scopedCooldown{scope: key, reason: reason})
	}
	if observation.ImageCapability && strings.TrimSpace(observation.ModelKey) != OpenAIImageGenerationRateLimitKey {
		scopes = append(scopes, scopedCooldown{scope: OpenAIImageGenerationRateLimitKey, reason: OpenAIImageCapabilityLossReason})
	}
	if len(scopes) == 0 {
		return true
	}
	if s == nil || s.providerRepo == nil {
		return true
	}
	reset := s.options.Now().Add(CapabilityCooldown)
	for _, scoped := range scopes {
		// A failed scoped write must not widen into provider handling. Log the
		// scope and keep the handled result for the remaining scopes.
		if err := s.providerRepo.SetModelRateLimit(ctx, value.ID, scoped.scope, reset, scoped.reason); err != nil {
			s.options.Warn("upstream_capability_set_model_rate_limit_failed", "provider_id", value.ID, "scope", scoped.scope, "reason", scoped.reason, "error", err)
			continue
		}
		s.options.Info("upstream_capability_model_rate_limited", "provider_id", value.ID, "scope", scoped.scope, "reason", scoped.reason, "reset_at", reset)
	}
	return true
}

// ApplyModelUnavailable selects a model cooldown from the current attempt's
// classified failure. Missing dependencies, an unmatched classification or an
// empty canonical ModelKey return false. Pool mode and custom error codes do
// not suppress this model scope, because neither may widen a named model
// failure into provider handling. NotFound takes precedence; CodexPlanGated
// qualifies only for OAuth-like OpenAI records.
//
// A plan-gated image model seen through a text endpoint returns true before
// persistence, retaining the separate Images route. Other selected cases write
// the model scope with its fixed duration and reason. Logged storage failure
// still returns true, allowing the caller to retain this known model rejection
// without promoting it to provider-wide classification.
func (s *HealthService) ApplyModelUnavailable(ctx context.Context, value *Record, _ int, observation ModelFailureObservation) bool {
	if s == nil || s.providerRepo == nil || value == nil {
		return false
	}
	var cooldown time.Duration
	var reason string
	switch {
	case observation.NotFound:
		cooldown, reason = ModelNotFoundCooldown, ModelNotFoundReason
	case value.IsOpenAIOAuthLike() && observation.CodexPlanGated:
		cooldown, reason = CodexPlanGatedModelCooldown, CodexPlanGatedModelReason
	default:
		return false
	}
	if observation.ModelKey == "" {
		return false
	}
	// A text-endpoint plan rejection for an image model does not establish failure
	// of its Images endpoint. Keep the handled result while leaving that model's
	// native image eligibility available.
	if reason == CodexPlanGatedModelReason && !observation.ImagesEndpoint && observation.ImageModel {
		return true
	}
	reset := s.options.Now().Add(cooldown)
	// A failed model-limit write still leaves the upstream rejection classified.
	// Log persistence failure and keep the true result so the caller retains the
	// selected model scope.
	if err := s.providerRepo.SetModelRateLimit(ctx, value.ID, observation.ModelKey, reset, reason); err != nil {
		s.options.Warn("upstream_model_not_found_set_model_rate_limit_failed", "provider_id", value.ID, "model", observation.ModelKey, "reason", reason, "error", err)
		return true
	}
	s.options.Info("upstream_model_not_found_model_rate_limited", "provider_id", value.ID, "model", observation.ModelKey, "reason", reason, "reset_at", reset)
	return true
}
