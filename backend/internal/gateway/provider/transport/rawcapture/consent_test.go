package rawcapture

import (
	"context"
	"testing"
)

// TestTrainingConsentContextRoundTrip stores affirmative and refused consent
// decisions and reads them back. Both must report ok with their exact user
// ID and decision so refusal stays distinguishable from absence.
func TestTrainingConsentContextRoundTrip(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		ctx := WithTrainingConsent(context.Background(), 42, allowed)
		userID, got, ok := TrainingConsentFromContext(ctx)
		if !ok || userID != 42 || got != allowed {
			t.Fatalf("allowed=%v: got userID=%d allowed=%v ok=%v", allowed, userID, got, ok)
		}
	}
}

// TestTrainingConsentContextAbsentIsFailClosed reads consent from contexts
// that never stored a decision, including a nil context. Every read must
// report ok=false so capture refuses non-user traffic by default.
func TestTrainingConsentContextAbsentIsFailClosed(t *testing.T) {
	if _, _, ok := TrainingConsentFromContext(context.Background()); ok {
		t.Fatal("absent consent reported ok")
	}
	if _, _, ok := TrainingConsentFromContext(nil); ok {
		t.Fatal("nil context reported ok")
	}
}

// TestTrainingConsentContextSurvivesWrapping derives child contexts the way
// access-snapshot and policy helpers do, by wrapping the parent. The stored
// decision must remain readable through every derived context.
func TestTrainingConsentContextSurvivesWrapping(t *testing.T) {
	ctx := WithTrainingConsent(context.Background(), 7, true)
	type otherKey struct{}
	ctx = context.WithValue(ctx, otherKey{}, "snapshot")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	userID, allowed, ok := TrainingConsentFromContext(ctx)
	if !ok || userID != 7 || !allowed {
		t.Fatalf("got userID=%d allowed=%v ok=%v", userID, allowed, ok)
	}
	// A later decision replaces the earlier one for its subtree only.
	revoked := WithTrainingConsent(ctx, 7, false)
	if _, allowed, _ := TrainingConsentFromContext(revoked); allowed {
		t.Fatal("replacement consent not applied")
	}
	if _, allowed, _ := TrainingConsentFromContext(ctx); !allowed {
		t.Fatal("parent consent mutated by child replacement")
	}
}

// TestWithTrainingConsentNilContext stores a decision on a nil context. It
// must return a usable context carrying the decision instead of panicking.
func TestWithTrainingConsentNilContext(t *testing.T) {
	ctx := WithTrainingConsent(nil, 9, true)
	userID, allowed, ok := TrainingConsentFromContext(ctx)
	if !ok || userID != 9 || !allowed {
		t.Fatalf("got userID=%d allowed=%v ok=%v", userID, allowed, ok)
	}
}
