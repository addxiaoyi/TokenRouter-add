package rawcapture

import "context"

// consent.go carries the acting user's training-data consent decision in the
// standard request context from gateway authorization to the provider
// transport. The value is deliberately separate from the access snapshot so
// snapshot-copying helpers that wrap the context cannot drop or overwrite it.
// Absence of the value means the traffic is not attributable to a consenting
// user, and capture treats that as a refusal (fail-closed).

// trainingConsentContextKey identifies training-consent values in standard
// request contexts.
type trainingConsentContextKey struct{}

// trainingConsent is the stored consent decision for one acting user.
type trainingConsent struct {
	userID  int64 // acting user the decision belongs to
	allowed bool  // whether that user consented to training-data capture
}

// WithTrainingConsent stores userID's training-data consent decision in ctx
// for the provider transport to read at exchange time. A nil ctx starts from
// context.Background. The decision is recorded exactly as supplied, including
// an explicit refusal, so downstream readers can distinguish "user declined"
// from "no user traffic"; both refuse capture.
func WithTrainingConsent(ctx context.Context, userID int64, allowed bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, trainingConsentContextKey{}, trainingConsent{userID: userID, allowed: allowed})
}

// TrainingConsentFromContext reads the consent decision stored by
// WithTrainingConsent. ok is false when ctx is nil or carries no decision,
// which callers must treat as no consent; when ok is true, allowed reports
// the stored decision and userID the acting user it belongs to.
func TrainingConsentFromContext(ctx context.Context) (userID int64, allowed bool, ok bool) {
	if ctx == nil {
		return 0, false, false
	}
	consent, ok := ctx.Value(trainingConsentContextKey{}).(trainingConsent)
	if !ok {
		return 0, false, false
	}
	return consent.userID, consent.allowed, true
}
