package billing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// model_family_test.go verifies model-family classification, rate
// normalization and settlement priority (family > group > default),
// including mixed general/exclusive/balance allocation.

func TestModelFamilyOf_Aliases(t *testing.T) {
	cases := map[string]string{
		"gpt-6.3-sol":                ModelFamilyGPT,
		"GPT-5.6-Terra":              ModelFamilyGPT,
		"openai/gpt-image-2":         ModelFamilyGPT,
		"codex-mini-latest":          ModelFamilyGPT,
		"chatgpt-4o-latest":          ModelFamilyGPT,
		"o3-deep-research":           ModelFamilyGPT,
		"claude-opus-5-6":            ModelFamilyClaude,
		"anthropic/claude-sonnet-5":  ModelFamilyClaude,
		"opus-4-5":                   ModelFamilyClaude,
		"DeepSeek-V4.1-Flash":        ModelFamilyDomestic,
		"deepseek-v4.1-flash[free]":  ModelFamilyDomestic,
		"glm-5.3":                    ModelFamilyDomestic,
		"chatglm-4":                  ModelFamilyDomestic,
		"kimi-k3":                    ModelFamilyDomestic,
		"moonshot-v1-128k":           ModelFamilyDomestic,
		"MiniMax-M3":                 ModelFamilyDomestic,
		"grok-4.5":                   ModelFamilyGrok,
		"x-ai/grok-4-fast":           ModelFamilyGrok,
		"gemini-3.8-flash":           ModelFamilyOther,
		"qwen3.8-27b":                ModelFamilyOther,
		"llama-4-maverick":           ModelFamilyOther,
		"":                           ModelFamilyOther,
		"some-unknown-model-free":    ModelFamilyOther,
		"vendor/sensenova-6.8-flash": ModelFamilyOther,
	}
	for model, want := range cases {
		require.Equal(t, want, ModelFamilyOf(model), model)
	}
}

func TestNormalizePlanGroupModelFamilyRates(t *testing.T) {
	got, err := NormalizePlanGroupModelFamilyRates([]int64{166}, []PlanGroupModelFamilyRate{
		{GroupID: 166, ModelFamily: "other", RateMultiplier: 7},
		{GroupID: 166, ModelFamily: " GPT ", RateMultiplier: 3.5},
		{GroupID: 166, ModelFamily: "gpt", RateMultiplier: 3.5},
		{GroupID: 999, ModelFamily: "claude", RateMultiplier: 5},
		{GroupID: 166, ModelFamily: "claude", RateMultiplier: 5},
	})
	require.NoError(t, err)
	require.Equal(t, []PlanGroupModelFamilyRate{
		{GroupID: 166, ModelFamily: ModelFamilyGPT, RateMultiplier: 3.5},
		{GroupID: 166, ModelFamily: ModelFamilyClaude, RateMultiplier: 5},
		{GroupID: 166, ModelFamily: ModelFamilyOther, RateMultiplier: 7},
	}, got)

	_, err = NormalizePlanGroupModelFamilyRates([]int64{166}, []PlanGroupModelFamilyRate{
		{GroupID: 166, ModelFamily: "gemini", RateMultiplier: 2},
	})
	require.Error(t, err)
	_, err = NormalizePlanGroupModelFamilyRates([]int64{166}, []PlanGroupModelFamilyRate{
		{GroupID: 166, ModelFamily: "gpt", RateMultiplier: 0},
	})
	require.Error(t, err)
}

// exclusiveFamilyRates mirrors the approved exclusive-bucket configuration.
func exclusiveFamilyRates(groupID int64) []PlanGroupModelFamilyRate {
	return []PlanGroupModelFamilyRate{
		{GroupID: groupID, ModelFamily: ModelFamilyGPT, RateMultiplier: 3.5},
		{GroupID: groupID, ModelFamily: ModelFamilyClaude, RateMultiplier: 5},
		{GroupID: groupID, ModelFamily: ModelFamilyDomestic, RateMultiplier: 2},
		{GroupID: groupID, ModelFamily: ModelFamilyGrok, RateMultiplier: 1.5},
		{GroupID: groupID, ModelFamily: ModelFamilyOther, RateMultiplier: 7},
	}
}

func TestSettlementRateMultiplier_FamilyBeatsGroupBeatsDefault(t *testing.T) {
	groupID := int64(166)
	row := SettlementSubscription{
		PlanGroupRateMultipliers:  map[int64]float64{166: 7},
		PlanGroupModelFamilyRates: exclusiveFamilyRates(166),
	}
	require.Equal(t, 3.5, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "gpt-6.3-sol", 1, 1))
	require.Equal(t, 5.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "claude-opus-5-6", 1, 1))
	require.Equal(t, 2.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "deepseek-v4.1-flash", 1, 1))
	require.Equal(t, 1.5, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "grok-4.5", 1, 1))
	require.Equal(t, 7.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "gemini-3.8-flash", 1, 1))
	// Peak scale applies to the family override.
	require.Equal(t, 7.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "gpt-6.3-sol", 1, 2))

	// Without an "other" row the unclassified model falls back to group rate.
	row.PlanGroupModelFamilyRates = exclusiveFamilyRates(166)[:4]
	require.Equal(t, 7.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "gemini-3.8-flash", 1, 1))
	// Without any override the command default applies, unscaled.
	row.PlanGroupModelFamilyRates = nil
	row.PlanGroupRateMultipliers = nil
	require.Equal(t, 1.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "gpt-6.3-sol", 1, 2))
	// Family rates for another group do not leak.
	row.PlanGroupModelFamilyRates = exclusiveFamilyRates(999)
	require.Equal(t, 1.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "gpt-6.3-sol", 1, 1))
}

func allocationRow(id, planID int64, monthlyLimit float64, now time.Time) SettlementSubscription {
	return SettlementSubscription{
		ID:              id,
		PlanID:          planID,
		StartsAt:        now.Add(-24 * time.Hour),
		ExpiresAt:       now.Add(30 * 24 * time.Hour),
		MonthlyLimitUSD: &monthlyLimit,
	}
}

func TestAllocateSubscriptions_ModelFamilyRates(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	groupID := int64(166)
	cases := []struct {
		model string
		rate  float64
	}{
		{"gpt-6.3-sol", 3.5},
		{"codex-mini", 3.5},
		{"claude-sonnet-5-6", 5},
		{"glm-5.3", 2},
		{"kimi-k3", 2},
		{"minimax-m3", 2},
		{"grok-4.5", 1.5},
		{"gemini-3.8-flash", 7},
	}
	for _, tc := range cases {
		exclusive := allocationRow(2, 8, 700, now)
		exclusive.PlanGroupRateMultipliers = map[int64]float64{166: 7}
		exclusive.PlanGroupModelFamilyRates = exclusiveFamilyRates(166)
		plan, err := AllocateSubscriptions(&UsageBillingCommand{
			APIKeyBillingMode:               APIKeyBillingModeAuto,
			GroupID:                         &groupID,
			Model:                           tc.model,
			BaseAmountUSD:                   2,
			SubscriptionRateMultiplier:      1,
			SubscriptionRateMultiplierScale: 1,
			BalanceRateMultiplier:           1,
		}, []SettlementSubscription{exclusive}, now)
		require.NoError(t, err, tc.model)
		require.InDelta(t, 2*tc.rate, plan.SubscriptionAmount, 1e-9, tc.model)
		require.InDelta(t, 0, plan.Remaining, 1e-9, tc.model)
	}
}

// General bucket spends first at the default rate, the exclusive bucket
// covers the rest at the family rate, and any remainder is left for balance
// at the group multiplier.
func TestAllocateSubscriptions_GeneralExclusiveBalanceMix(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	groupID := int64(166)
	general := allocationRow(1, 7, 4, now)
	exclusive := allocationRow(2, 8, 700, now)
	exclusive.PlanGroupRateMultipliers = map[int64]float64{166: 7}
	exclusive.PlanGroupModelFamilyRates = exclusiveFamilyRates(166)

	plan, err := AllocateSubscriptions(&UsageBillingCommand{
		APIKeyBillingMode:               APIKeyBillingModeAuto,
		GroupID:                         &groupID,
		Model:                           "gpt-6.3-sol",
		BaseAmountUSD:                   10,
		SubscriptionRateMultiplier:      1,
		SubscriptionRateMultiplierScale: 1,
		BalanceRateMultiplier:           1,
	}, []SettlementSubscription{general, exclusive}, now)
	require.NoError(t, err)
	require.Len(t, plan.Allocations, 2)
	require.InDelta(t, 4, plan.Allocations[0].AmountUSD, 1e-9)  // general: base 4 x1
	require.InDelta(t, 21, plan.Allocations[1].AmountUSD, 1e-9) // exclusive: base 6 x3.5
	require.InDelta(t, 0, plan.Remaining, 1e-9)

	// Exclusive quota nearly exhausted: remainder stays for balance.
	exclusive.MonthlyLimitUSD = func() *float64 { v := 7.0; return &v }()
	plan, err = AllocateSubscriptions(&UsageBillingCommand{
		APIKeyBillingMode:               APIKeyBillingModeAuto,
		GroupID:                         &groupID,
		Model:                           "gpt-6.3-sol",
		BaseAmountUSD:                   10,
		SubscriptionRateMultiplier:      1,
		SubscriptionRateMultiplierScale: 1,
		BalanceRateMultiplier:           1,
	}, []SettlementSubscription{general, exclusive}, now)
	require.NoError(t, err)
	require.InDelta(t, 11, plan.SubscriptionAmount, 1e-9) // 4 + 7
	require.InDelta(t, 4, plan.Remaining, 1e-9)           // base left for balance x1
}

// Annual exclusive bucket: quota points scaled x7 with the same family
// rates, so a GPT charge deducts family rate against the enlarged quota.
func TestAllocateSubscriptions_AnnualExclusiveFamilyRate(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	groupID := int64(166)
	weekly, monthly := 560.0, 1400.0
	annual := SettlementSubscription{
		ID:                        3,
		PlanID:                    16,
		StartsAt:                  now.Add(-24 * time.Hour),
		ExpiresAt:                 now.Add(365 * 24 * time.Hour),
		WeeklyLimitUSD:            &weekly,
		MonthlyLimitUSD:           &monthly,
		PlanGroupRateMultipliers:  map[int64]float64{166: 7},
		PlanGroupModelFamilyRates: exclusiveFamilyRates(166),
	}
	plan, err := AllocateSubscriptions(&UsageBillingCommand{
		APIKeyBillingMode:               APIKeyBillingModeAuto,
		GroupID:                         &groupID,
		Model:                           "claude-opus-5-6",
		BaseAmountUSD:                   10,
		SubscriptionRateMultiplier:      1,
		SubscriptionRateMultiplierScale: 1,
		BalanceRateMultiplier:           1,
	}, []SettlementSubscription{annual}, now)
	require.NoError(t, err)
	require.InDelta(t, 50, plan.SubscriptionAmount, 1e-9) // base 10 x5
	require.Len(t, plan.Updates, 1)
	require.InDelta(t, 50, plan.Updates[0].WeeklyUsageUSD, 1e-9)
	require.InDelta(t, 50, plan.Updates[0].MonthlyUsageUSD, 1e-9)
}

// TestSettlementSubscriptionRateMultiplier_ExplicitZeroWinsOverPlanRates
// supplies a zero default (stars-funded group) with positive plan family and
// group rates. Settlement must keep zero so quota is not double-charged.
func TestSettlementSubscriptionRateMultiplier_ExplicitZeroWinsOverPlanRates(t *testing.T) {
	groupID := int64(64)
	row := SettlementSubscription{
		PlanGroupRateMultipliers: map[int64]float64{groupID: 7},
		PlanGroupModelFamilyRates: []PlanGroupModelFamilyRate{
			{GroupID: groupID, ModelFamily: ModelFamilyGPT, RateMultiplier: 3},
		},
	}
	require.Equal(t, 0.0, SettlementSubscriptionRateMultiplierForModel(row, &groupID, "gpt-6.3-astra", 0, 1))
}
