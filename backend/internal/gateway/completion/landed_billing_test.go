package completion

// landed_billing_test.go covers preliminary funding, pricing-group selection,
// snapshot copying, and usage/command stamping for routing-only entry groups
// whose landed provider binding names a separate billing group. Coverage stays
// on the entry group while rates resolve from the billing group.

import (
	"context"
	"testing"

	"github.com/TokenFlux/TokenRouter/internal/billing"
)

// landedRateReader records user-override lookups and returns a fixed rate.
type landedRateReader struct {
	calls []struct {
		userID, groupID int64
		fallback        float64
	}
	rate float64
}

// Resolve records the lookup arguments and returns the configured override rate for funding assertions.
func (r *landedRateReader) Resolve(_ context.Context, userID, groupID int64, fallback float64) float64 {
	r.calls = append(r.calls, struct {
		userID, groupID int64
		fallback        float64
	}{userID, groupID, fallback})
	return r.rate
}

// landedSubscriptionReader records coverage lookups by entry group.
type landedSubscriptionReader struct {
	groups []int64
	sub    *billing.UserSubscription
}

// ResolveUsableSubscriptionForGroup records the coverage group and returns the configured subscription without error.
func (r *landedSubscriptionReader) ResolveUsableSubscriptionForGroup(_ context.Context, _, groupID int64) (*billing.UserSubscription, error) {
	r.groups = append(r.groups, groupID)
	return r.sub, nil
}

// landedKey builds a key snapshot whose entry and billing groups carry distinct rates for unambiguous assertions.
func landedKey() *KeySnapshot {
	entryID := int64(10)
	return &KeySnapshot{
		ID:           1,
		GroupID:      &entryID,
		Group:        &GroupSnapshot{ID: 10, RateMultiplier: 9},
		BillingGroup: &GroupSnapshot{ID: 20, RateMultiplier: 0.5},
	}
}

// TestLandedPreliminaryFundingBalanceOverrideUsesBillingGroup resolves balance funding for a landed request without a subscription. It checks coverage lookup uses the entry group while the user override and defaults use the billing group.
func TestLandedPreliminaryFundingBalanceOverrideUsesBillingGroup(t *testing.T) {
	rates := &landedRateReader{rate: 0.4}
	subs := &landedSubscriptionReader{}
	recorder := &Recorder{rates: rates, subscriptions: subs, defaultMultiplier: 1}
	funding := recorder.resolvePreliminaryFunding(context.Background(), landedKey(), nil, 7, "")
	if len(subs.groups) != 1 || subs.groups[0] != 10 {
		t.Fatalf("coverage lookup groups = %v, want entry group 10", subs.groups)
	}
	if len(rates.calls) != 1 || rates.calls[0].groupID != 20 || rates.calls[0].fallback != 0.5 {
		t.Fatalf("override calls = %+v, want billing group 20 fallback 0.5", rates.calls)
	}
	if funding.baseMultiplier != 0.4 || funding.balanceMultiplier != 0.4 || funding.subscriptionMultiplier != 0.5 {
		t.Fatalf("funding = %+v, want base/balance 0.4 subscription default 0.5", funding)
	}
}

// TestLandedPreliminaryFundingPlanRateUsesBillingGroupWhenPlanCoversEntry supplies a plan covering the entry group with distinct entry and billing rates. It checks the preliminary base uses the billing-group plan rate.
func TestLandedPreliminaryFundingPlanRateUsesBillingGroupWhenPlanCoversEntry(t *testing.T) {
	sub := &billing.UserSubscription{ID: 3, Plan: &billing.SubscriptionPlan{
		GroupIDs:             []int64{10},
		GroupRateMultipliers: map[int64]float64{10: 0.9, 20: 0.3},
	}}
	recorder := &Recorder{defaultMultiplier: 1}
	funding := recorder.resolvePreliminaryFunding(context.Background(), landedKey(), sub, 7, "")
	if funding.baseMultiplier != 0.3 {
		t.Fatalf("base = %v, want plan rate for billing group 0.3", funding.baseMultiplier)
	}
	if funding.subscriptionMultiplier != 0.5 || funding.balanceMultiplier != 0.5 {
		t.Fatalf("defaults = %+v, want billing group rate 0.5", funding)
	}
}

// TestLandedPreliminaryFundingPlanExcludingEntryFallsBackToBillingRate supplies a plan that excludes the entry group. It checks the base falls back to the billing group multiplier instead of any plan, entry, or default rate.
func TestLandedPreliminaryFundingPlanExcludingEntryFallsBackToBillingRate(t *testing.T) {
	sub := &billing.UserSubscription{ID: 3, Plan: &billing.SubscriptionPlan{
		GroupIDs:             []int64{99},
		GroupRateMultipliers: map[int64]float64{20: 0.3},
	}}
	recorder := &Recorder{defaultMultiplier: 1}
	funding := recorder.resolvePreliminaryFunding(context.Background(), landedKey(), sub, 7, "")
	if funding.baseMultiplier != 0.5 {
		t.Fatalf("base = %v, want billing group rate 0.5 (not plan, entry, or default)", funding.baseMultiplier)
	}
}

// TestLandedPreliminaryFundingPlanCoveringEntryWithoutBillingRateFallsBack supplies a covering plan with only an entry-group rate. It checks the base uses the billing group multiplier rather than the entry plan rate.
func TestLandedPreliminaryFundingPlanCoveringEntryWithoutBillingRateFallsBack(t *testing.T) {
	sub := &billing.UserSubscription{ID: 3, Plan: &billing.SubscriptionPlan{
		GroupIDs:             []int64{10},
		GroupRateMultipliers: map[int64]float64{10: 0.9},
	}}
	recorder := &Recorder{defaultMultiplier: 1}
	funding := recorder.resolvePreliminaryFunding(context.Background(), landedKey(), sub, 7, "")
	if funding.baseMultiplier != 0.5 {
		t.Fatalf("base = %v, want billing group rate 0.5", funding.baseMultiplier)
	}
}

// TestPricingGroupSelection checks pricing-group selection with and without a landed billing group. Entry-only keys keep entry pricing and a nil key yields nil.
func TestPricingGroupSelection(t *testing.T) {
	if got := pricingGroup(landedKey()); got == nil || got.ID != 20 {
		t.Fatalf("pricingGroup landed = %+v, want billing group 20", got)
	}
	entryOnly := landedKey()
	entryOnly.BillingGroup = nil
	if got := pricingGroup(entryOnly); got == nil || got.ID != 10 {
		t.Fatalf("pricingGroup entry = %+v, want entry group 10", got)
	}
	if pricingGroup(nil) != nil {
		t.Fatal("pricingGroup(nil) must be nil")
	}
}

// TestSnapshotKeyCopiesBillingGroup snapshots a key carrying a landed billing group with mutable price pointers. It checks later snapshot mutation cannot leak into the source group.
func TestSnapshotKeyCopiesBillingGroup(t *testing.T) {
	key := landedKey()
	price := 1.5
	key.BillingGroup.SearchPricePer1k = &price
	snapshot := SnapshotKey(key)
	if snapshot.BillingGroup == nil || snapshot.BillingGroup.ID != 20 {
		t.Fatalf("snapshot billing group = %+v", snapshot.BillingGroup)
	}
	*snapshot.BillingGroup.SearchPricePer1k = 2.5
	snapshot.BillingGroup.RateMultiplier = 3
	if *key.BillingGroup.SearchPricePer1k != 1.5 || key.BillingGroup.RateMultiplier != 0.5 {
		t.Fatal("snapshot mutation leaked into source billing group")
	}
}

// TestBuildRecordUsageLogStampsEntryAndBillingGroups builds a usage row for a landed request. It checks group_id stays on the entry group while billing_group_id records the pricing group.
func TestBuildRecordUsageLogStampsEntryAndBillingGroups(t *testing.T) {
	recorder := &Recorder{}
	log := recorder.BuildRecordUsageLog(context.Background(), &Input{}, &Result{Model: "m"}, landedKey(),
		&PayerSnapshot{ID: 7}, &ProviderSnapshot{ID: 5}, nil, "m", 0.5, 0.5, 1, BillingTypeBalance, false, nil, &PricingOptions{})
	if log.GroupID == nil || *log.GroupID != 10 {
		t.Fatalf("usage group = %v, want entry 10", log.GroupID)
	}
	if log.BillingGroupID == nil || *log.BillingGroupID != 20 {
		t.Fatalf("usage billing group = %v, want 20", log.BillingGroupID)
	}
}

// TestBuildCommandCarriesBillingGroupSeparately builds a settlement command for a landed request. It checks coverage identity and landed billing identity travel as separate fields.
func TestBuildCommandCarriesBillingGroupSeparately(t *testing.T) {
	cmd := BuildCommand("req-1", &UsageLog{Model: "m"}, &usageBillingParams{
		Cost:     &CostBreakdown{TotalCost: 10, ActualCost: 5},
		User:     &PayerSnapshot{ID: 7},
		APIKey:   landedKey(),
		Provider: &ProviderSnapshot{ID: 5},
	})
	if cmd == nil || cmd.GroupID == nil || *cmd.GroupID != 10 {
		t.Fatalf("command group = %+v, want entry 10", cmd)
	}
	if cmd.BillingGroupID == nil || *cmd.BillingGroupID != 20 {
		t.Fatalf("command billing group = %v, want 20", cmd.BillingGroupID)
	}
}
