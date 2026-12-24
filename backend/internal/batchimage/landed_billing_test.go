package batchimage

// landed_billing_test.go covers landed billing resolution for batch image
// submissions. A routing-only entry group prices from the serving binding's
// billing group while subscription coverage stays on the entry group.

import (
	"context"
	"testing"

	"github.com/TokenFlux/TokenRouter/internal/billing"
)

// landedBatchGroupReader serves fixed group views by ID for pricing tests.
type landedBatchGroupReader struct {
	views map[int64]*GroupView
}

// GetByIDLite returns the configured view for one group ID.
func (r landedBatchGroupReader) GetByIDLite(_ context.Context, id int64) (*GroupView, error) {
	return r.views[id], nil
}

// landedBatchPricer records the group used for unit-price lookup.
type landedBatchPricer struct {
	groupID *int64
}

// BatchImageUnitPrice records the requested group and returns a fixed price.
func (p *landedBatchPricer) BatchImageUnitPrice(_ context.Context, input BatchImagePriceInput) (float64, error) {
	p.groupID = input.GroupID
	return 2, nil
}

// landedBatchRateRepo records user-override lookups by group.
type landedBatchRateRepo struct {
	groupID int64
	rate    float64
}

// GetByUserAndGroup records the lookup group and returns the fixed override.
func (r *landedBatchRateRepo) GetByUserAndGroup(_ context.Context, _, groupID int64) (*float64, error) {
	r.groupID = groupID
	return &r.rate, nil
}

// landedBatchRules supplies inert candidate rules for pricing tests.
type landedBatchRules struct{}

// IsSchedulable reports the fixture candidate as available.
func (landedBatchRules) IsSchedulable() bool { return true }

// IsModelSupported reports every model as supported by the fixture.
func (landedBatchRules) IsModelSupported(string) bool { return true }

// GetModelMapping returns no model mapping for the fixture.
func (landedBatchRules) GetModelMapping() map[string]string { return nil }

// ResolveMappedModel reports no mapping rule for the fixture.
func (landedBatchRules) ResolveMappedModel(string) (string, bool) { return "", false }

// BillingRateMultiplier returns the neutral provider multiplier.
func (landedBatchRules) BillingRateMultiplier() float64 { return 1 }

// TestResolvePricingSnapshotUsesLandedBillingGroup submits pricing for a
// routing-only entry group whose candidate binding names a billing group. It
// checks unit price, group rate, and user override resolve from the billing
// group while the snapshot records it for persistence.
func TestResolvePricingSnapshotUsesLandedBillingGroup(t *testing.T) {
	entryID, billingID := int64(10), int64(20)
	pricer := &landedBatchPricer{}
	rates := &landedBatchRateRepo{rate: 0.4}
	public := &Public{
		GroupRepo: landedBatchGroupReader{views: map[int64]*GroupView{
			10: {ID: 10, AllowBatchImageGeneration: true, RoutingOnly: true, RateMultiplier: 9, BatchImageDiscountMultiplier: 1, BatchImageHoldMultiplier: 1},
			20: {ID: 20, AllowBatchImageGeneration: true, RateMultiplier: 0.5, BatchImageDiscountMultiplier: 0.5, BatchImageHoldMultiplier: 0.6},
		}},
		UserGroupRateRepo: rates,
		Pricing:           pricer,
		AutoSubscription: func(context.Context, int64, *int64) *billing.UserSubscription {
			return nil
		},
		SubscriptionMultiplier: func(context.Context, BatchImageOwner, *GroupView, float64, *billing.UserSubscription) float64 {
			t.Fatal("landed pricing must not use the entry subscription multiplier callback")
			return 0
		},
	}
	owner := BatchImageOwner{UserID: 7, APIKeyID: 1, GroupID: &entryID}
	candidate := &Candidate{ID: 5, CandidateRules: landedBatchRules{}, BillingBindings: []BillingBinding{{GroupID: 10, BillingGroupID: &billingID}}}
	snapshot, err := public.ResolvePricingSnapshot(context.Background(), owner,
		BatchImageSubmitRequest{Model: "img", Items: []BatchImageSubmitItem{{Prompt: "x"}}}, "vertex", candidate)
	if err != nil {
		t.Fatalf("ResolvePricingSnapshot error: %v", err)
	}
	if snapshot.BillingGroupID == nil || *snapshot.BillingGroupID != 20 {
		t.Fatalf("snapshot billing group = %v, want 20", snapshot.BillingGroupID)
	}
	if pricer.groupID == nil || *pricer.groupID != 20 {
		t.Fatalf("unit price group = %v, want billing group 20", pricer.groupID)
	}
	if rates.groupID != 20 {
		t.Fatalf("user override group = %d, want billing group 20", rates.groupID)
	}
	if snapshot.BalanceRateMultiplier != 0.4 || snapshot.SubscriptionRateMultiplier != 0.5 {
		t.Fatalf("rates = balance %v subscription %v, want 0.4 and billing default 0.5",
			snapshot.BalanceRateMultiplier, snapshot.SubscriptionRateMultiplier)
	}
	if snapshot.BatchDiscountMultiplier != 0.5 || snapshot.HoldMultiplier != 0.6 {
		t.Fatalf("discount/hold = %v/%v, want billing group settings 0.5/0.6",
			snapshot.BatchDiscountMultiplier, snapshot.HoldMultiplier)
	}
}

// TestResolvePricingSnapshotUnsetBindingKeepsEntryPricing submits pricing
// for a routing-only entry group whose candidate has no billing binding. It
// checks entry-group pricing applies instead of failing submission.
func TestResolvePricingSnapshotUnsetBindingKeepsEntryPricing(t *testing.T) {
	entryID := int64(10)
	pricer := &landedBatchPricer{}
	public := &Public{
		GroupRepo: landedBatchGroupReader{views: map[int64]*GroupView{
			10: {ID: 10, AllowBatchImageGeneration: true, RoutingOnly: true, RateMultiplier: 0.8, BatchImageDiscountMultiplier: 1, BatchImageHoldMultiplier: 1},
		}},
		Pricing: pricer,
		AutoSubscription: func(context.Context, int64, *int64) *billing.UserSubscription {
			return nil
		},
	}
	owner := BatchImageOwner{UserID: 7, APIKeyID: 1, GroupID: &entryID}
	snapshot, err := public.ResolvePricingSnapshot(context.Background(), owner,
		BatchImageSubmitRequest{Model: "img", Items: []BatchImageSubmitItem{{Prompt: "x"}}}, "vertex", &Candidate{ID: 5, CandidateRules: landedBatchRules{}})
	if err != nil {
		t.Fatalf("ResolvePricingSnapshot error: %v", err)
	}
	if snapshot.BillingGroupID != nil {
		t.Fatalf("snapshot billing group = %v, want nil entry pricing", snapshot.BillingGroupID)
	}
	if pricer.groupID == nil || *pricer.groupID != 10 || snapshot.GroupRateMultiplier != 0.8 {
		t.Fatalf("entry pricing = group %v rate %v, want group 10 rate 0.8", pricer.groupID, snapshot.GroupRateMultiplier)
	}
}

// TestLandedSubscriptionMultiplier checks plan-rate selection for landed
// batch pricing. The billing-group rate applies only when the plan covers
// the entry group, with the billing multiplier as fallback.
func TestLandedSubscriptionMultiplier(t *testing.T) {
	covering := &billing.UserSubscription{Plan: &billing.SubscriptionPlan{
		GroupIDs:             []int64{10},
		GroupRateMultipliers: map[int64]float64{10: 0.9, 20: 0.3},
	}}
	if got := landedSubscriptionMultiplier(covering, 10, 20, 0.5, ""); got != 0.3 {
		t.Fatalf("covering plan = %v, want billing plan rate 0.3", got)
	}
	excluding := &billing.UserSubscription{Plan: &billing.SubscriptionPlan{
		GroupIDs:             []int64{99},
		GroupRateMultipliers: map[int64]float64{20: 0.3},
	}}
	if got := landedSubscriptionMultiplier(excluding, 10, 20, 0.5, ""); got != 0.5 {
		t.Fatalf("excluding plan = %v, want billing fallback 0.5", got)
	}
	if got := landedSubscriptionMultiplier(nil, 10, 20, 0.5, ""); got != 0.5 {
		t.Fatalf("nil subscription = %v, want billing fallback 0.5", got)
	}
}
