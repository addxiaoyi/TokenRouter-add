package rawcapture

import (
	"context"
	"time"
)

// consent.go carries the acting user's training-data consent decision and
// the ingress identity of one logical gateway request in the standard
// request context, from gateway authorization to the provider transport.
// The value is deliberately separate from the access snapshot so
// snapshot-copying helpers that wrap the context cannot drop or overwrite
// it. Absence of the value means the traffic is not attributable to a
// consenting user, and capture treats that as a refusal (fail-closed).
// The identity fields exist because the transport only sees the converted
// upstream exchange: without them a captured file cannot be tied back to
// the station request, group, or inbound protocol that produced it.

// trainingConsentContextKey identifies capture metadata values in standard
// request contexts.
type trainingConsentContextKey struct{}

// Meta is the consent decision plus ingress identity for one logical
// gateway request. Authorization fills it once; every upstream attempt of
// that request (including failover retries) shares the same Meta, which is
// what lets the capturer number attempts and deduplicate retries.
type Meta struct {
	// UserID is the acting user the consent decision belongs to.
	UserID int64
	// Allowed reports whether that user consented to training-data capture.
	Allowed bool
	// RequestID is the station-internal logical request identifier.
	RequestID string
	// RequestStartedAt is when the logical client request entered the
	// gateway, before authorization and upstream dispatch. Zero when the
	// caller did not observe ingress; records then omit the field rather
	// than substituting a later timestamp.
	RequestStartedAt time.Time
	// GroupID is the admitted key group, zero when unknown.
	GroupID int64
	// GroupName is the admitted key group display name.
	GroupName string
	// InboundEndpoint is the client-facing request path, such as
	// /v1/messages or /v1/responses.
	InboundEndpoint string
	// SessionHint is a client-supplied session identifier taken from
	// ingress headers, empty when the client sent none. It is only ever
	// stored hashed on captured records.
	SessionHint string
}

// WithCaptureMeta stores meta in ctx for the provider transport to read at
// exchange time. A nil ctx starts from context.Background. The decision is
// recorded exactly as supplied, including an explicit refusal, so
// downstream readers can distinguish "user declined" from "no user
// traffic"; both refuse capture.
func WithCaptureMeta(ctx context.Context, meta Meta) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, trainingConsentContextKey{}, meta)
}

// WithTrainingConsent stores userID's training-data consent decision in ctx
// without ingress identity. It remains for callers that only know the
// decision; gateway authorization uses WithCaptureMeta so captured records
// carry request, group, and protocol identity.
func WithTrainingConsent(ctx context.Context, userID int64, allowed bool) context.Context {
	return WithCaptureMeta(ctx, Meta{UserID: userID, Allowed: allowed})
}

// CaptureMetaFromContext reads the metadata stored by WithCaptureMeta. ok
// is false when ctx is nil or carries no decision, which callers must
// treat as no consent.
func CaptureMetaFromContext(ctx context.Context) (Meta, bool) {
	if ctx == nil {
		return Meta{}, false
	}
	meta, ok := ctx.Value(trainingConsentContextKey{}).(Meta)
	return meta, ok
}

// TrainingConsentFromContext reads only the consent decision stored by
// WithCaptureMeta or WithTrainingConsent. ok is false when ctx is nil or
// carries no decision, which callers must treat as no consent; when ok is
// true, allowed reports the stored decision and userID the acting user it
// belongs to.
func TrainingConsentFromContext(ctx context.Context) (userID int64, allowed bool, ok bool) {
	meta, ok := CaptureMetaFromContext(ctx)
	if !ok {
		return 0, false, false
	}
	return meta.UserID, meta.Allowed, true
}
