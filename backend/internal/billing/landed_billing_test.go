package billing

// landed_billing_test.go covers settlement allocation and fingerprint
// behavior for landed billing groups. Plan rates resolve from the billing
// group while fingerprints ignore it exactly like the entry group.

import (
	"testing"
	"time"
)

// TestAllocateSubscriptionsUsesBillingGroupPlanRate allocates a landed
// charge whose plan carries distinct entry and billing group rates. It checks
// the billed subscription amount uses the billing-group rate.
func TestAllocateSubscriptionsUsesBillingGroupPlanRate(t *testing.T) {
	entryID, billingID := int64(10), int64(20)
	cmd := &UsageBillingCommand{
		GroupID:                    &entryID,
		BillingGroupID:             &billingID,
		BaseAmountUSD:              100,
		SubscriptionRateMultiplier: 0.5,
	}
	now := time.Now()
	rows := []SettlementSubscription{{
		ID:                       1,
		PlanID:                   2,
		StartsAt:                 now.Add(-time.Hour),
		ExpiresAt:                now.Add(time.Hour),
		PlanGroupRateMultipliers: map[int64]float64{10: 0.9, 20: 0.3},
	}}
	plan, err := AllocateSubscriptions(cmd, rows, now)
	if err != nil {
		t.Fatalf("AllocateSubscriptions error: %v", err)
	}
	if plan.SubscriptionAmount != 30 || plan.Remaining != 0 {
		t.Fatalf("plan = %+v, want subscription 30 remaining 0 at billing rate 0.3", plan)
	}
}

// TestAllocateSubscriptionsWithoutBillingGroupKeepsEntryPlanRate allocates
// the same charge without a landed billing group. It checks the entry-group
// plan rate still applies, preserving pre-existing behavior.
func TestAllocateSubscriptionsWithoutBillingGroupKeepsEntryPlanRate(t *testing.T) {
	entryID := int64(10)
	cmd := &UsageBillingCommand{
		GroupID:                    &entryID,
		BaseAmountUSD:              100,
		SubscriptionRateMultiplier: 0.5,
	}
	now := time.Now()
	rows := []SettlementSubscription{{
		ID:                       1,
		PlanID:                   2,
		StartsAt:                 now.Add(-time.Hour),
		ExpiresAt:                now.Add(time.Hour),
		PlanGroupRateMultipliers: map[int64]float64{10: 0.9, 20: 0.3},
	}}
	plan, err := AllocateSubscriptions(cmd, rows, now)
	if err != nil {
		t.Fatalf("AllocateSubscriptions error: %v", err)
	}
	if plan.SubscriptionAmount != 90 || plan.Remaining != 0 {
		t.Fatalf("plan = %+v, want subscription 90 remaining 0 at entry rate 0.9", plan)
	}
}

// TestUsageBillingFingerprintIgnoresBillingGroup normalizes identical
// commands with and without a landed billing group. It checks both produce
// the same replay fingerprint, matching entry-group exclusion.
func TestUsageBillingFingerprintIgnoresBillingGroup(t *testing.T) {
	entryID, billingID := int64(10), int64(20)
	base := UsageBillingCommand{
		RequestID:     "req-1",
		UserID:        7,
		APIKeyID:      1,
		ProviderID:    5,
		GroupID:       &entryID,
		BaseAmountUSD: 100,
	}
	landed := base
	landed.BillingGroupID = &billingID
	base.Normalize()
	landed.Normalize()
	if base.RequestFingerprint == "" || base.RequestFingerprint != landed.RequestFingerprint {
		t.Fatalf("fingerprints differ: %q vs %q", base.RequestFingerprint, landed.RequestFingerprint)
	}
}

// TestTaskFundsFingerprintIgnoresBillingGroup normalizes identical task
// commands with and without a landed billing group. It checks reservation
// replay identity stays stable across the new field.
func TestTaskFundsFingerprintIgnoresBillingGroup(t *testing.T) {
	entryID, billingID := int64(10), int64(20)
	base := TaskFundsCommand{
		RequestID:              "hold-1",
		UserID:                 7,
		APIKeyID:               1,
		GroupID:                &entryID,
		PricingSnapshotVersion: 3,
		BaseAmountUSD:          100,
		ReservedAt:             time.Unix(1700000000, 0),
		Task:                   TaskReference{Scope: "batch_image", ID: "job-1"},
	}
	landed := base
	landed.BillingGroupID = &billingID
	base.Normalize()
	landed.Normalize()
	if base.RequestFingerprint == "" || base.RequestFingerprint != landed.RequestFingerprint {
		t.Fatalf("fingerprints differ: %q vs %q", base.RequestFingerprint, landed.RequestFingerprint)
	}
}
