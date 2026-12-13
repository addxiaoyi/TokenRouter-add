package provider

// landed_billing_test.go covers landed billing group resolution at capture
// time. Only a routing-only entry group whose serving provider binding names
// a billing group resolves one; every other shape keeps entry-group billing.

import (
	"context"
	"testing"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	forwardcore "github.com/TokenFlux/TokenRouter/internal/gateway/forward"
	"github.com/TokenFlux/TokenRouter/internal/identity"
	"github.com/TokenFlux/TokenRouter/internal/provider"
	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// landedTestKey builds an API key in entry group 10 with the given
// routing-only flag for capture resolution assertions.
func landedTestKey(routingOnly bool) *apikey.APIKey {
	entryID := int64(10)
	return &apikey.APIKey{
		ID:      1,
		GroupID: &entryID,
		Group:   &routing.Group{ID: 10, RateMultiplier: 9, RoutingOnly: routingOnly},
		User:    &identity.User{ID: 7},
	}
}

// landedTestProvider builds a provider whose entry-group binding optionally
// names billing group 20 at rate 0.5.
func landedTestProvider(withBinding bool) *provider.Record {
	membership := provider.GroupMembership{ProviderID: 5, GroupID: 10}
	if withBinding {
		billingID := int64(20)
		membership.BillingGroupID = &billingID
		membership.BillingGroupRateMultiplier = 0.5
	}
	return &provider.Record{ID: 5, ProviderGroups: []provider.GroupMembership{membership}}
}

// TestLandedBillingGroupResolution checks the routing-only flag and binding
// combinations that do and do not resolve a landed billing group. Unset
// bindings fall back to entry billing instead of failing resolution.
func TestLandedBillingGroupResolution(t *testing.T) {
	if got := LandedBillingGroup(landedTestKey(true), landedTestProvider(true)); got == nil || got.ID != 20 || got.RateMultiplier != 0.5 {
		t.Fatalf("routing-only with binding = %+v, want billing group 20 at 0.5", got)
	}
	if got := LandedBillingGroup(landedTestKey(false), landedTestProvider(true)); got != nil {
		t.Fatalf("flag off = %+v, want nil entry billing", got)
	}
	if got := LandedBillingGroup(landedTestKey(true), landedTestProvider(false)); got != nil {
		t.Fatalf("unset binding = %+v, want nil entry fallback", got)
	}
	if got := LandedBillingGroup(nil, landedTestProvider(true)); got != nil {
		t.Fatalf("nil key = %+v, want nil", got)
	}
	if got := LandedBillingGroup(landedTestKey(true), nil); got != nil {
		t.Fatalf("nil provider = %+v, want nil", got)
	}
	other := landedTestProvider(true)
	other.ProviderGroups[0].GroupID = 99
	if got := LandedBillingGroup(landedTestKey(true), other); got != nil {
		t.Fatalf("binding for another group = %+v, want nil", got)
	}
}

// TestCaptureOpenAIStampsLandedBillingGroup captures an OpenAI completion for
// a routing-only entry group. It checks the key snapshot carries the billing
// group while entry identity remains on the entry group.
func TestCaptureOpenAIStampsLandedBillingGroup(t *testing.T) {
	key := landedTestKey(true)
	input := CaptureOpenAI(context.Background(), &OpenAICapture{
		Result:   &forwardcore.OpenAIResult{RequestID: "req-1", Model: "m"},
		APIKey:   key,
		User:     key.User,
		Provider: landedTestProvider(true),
	})
	if input == nil || input.APIKey == nil {
		t.Fatal("capture returned no key snapshot")
	}
	if input.APIKey.BillingGroup == nil || input.APIKey.BillingGroup.ID != 20 {
		t.Fatalf("captured billing group = %+v, want 20", input.APIKey.BillingGroup)
	}
	if input.APIKey.GroupID == nil || *input.APIKey.GroupID != 10 || input.APIKey.Group == nil || input.APIKey.Group.ID != 10 {
		t.Fatalf("captured entry group = %+v, want 10", input.APIKey.Group)
	}
}

// TestExecutionCompletionRecordKeepsMemberships checks the completion record
// projection retains provider group memberships. Capture needs the serving
// binding to resolve landed billing for routing-only entry groups.
func TestExecutionCompletionRecordKeepsMemberships(t *testing.T) {
	target := &ExecutionProvider{Record: *landedTestProvider(true)}
	record := ExecutionCompletionRecord(target)
	if record == nil || len(record.ProviderGroups) != 1 || record.ProviderGroups[0].BillingGroupID == nil {
		t.Fatalf("completion record memberships = %+v, want billing binding retained", record)
	}
}
