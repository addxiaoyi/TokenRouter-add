package completion

import "testing"

// TestApplyUsageCorrectionFactorOneLeavesUsageUnchanged verifies that a
// factor of 1 (the default) never alters reported usage.
func TestApplyUsageCorrectionFactorOneLeavesUsageUnchanged(t *testing.T) {
	usage := TokenUsage{InputTokens: 713131, CacheReadInputTokens: 1000}
	provider := &ProviderSnapshot{UsageCorrectionFactor: 1, UsageCorrectionThreshold: 272000}
	if applyUsageCorrection(&usage, provider, true) {
		t.Fatal("factor 1 must not apply correction")
	}
	if usage.InputTokens != 713131 || usage.CacheReadInputTokens != 1000 {
		t.Fatalf("usage changed: %+v", usage)
	}
}

// TestApplyUsageCorrectionShortContextUnchanged verifies totals at or
// below the threshold keep upstream counts even with a factor configured.
func TestApplyUsageCorrectionShortContextUnchanged(t *testing.T) {
	usage := TokenUsage{InputTokens: 272000, CacheReadInputTokens: 50000}
	provider := &ProviderSnapshot{UsageCorrectionFactor: 1.4, UsageCorrectionThreshold: 272000}
	if applyUsageCorrection(&usage, provider, true) {
		t.Fatal("at-threshold total must not apply correction")
	}
	if usage.InputTokens != 272000 {
		t.Fatalf("input changed: %d", usage.InputTokens)
	}
}

// TestApplyUsageCorrectionLongContextOpenAI verifies the observed 1.4x
// scaling case: 713131 reported input corrects back to 509379, and cache
// subsets divide by the same factor so proportions hold.
func TestApplyUsageCorrectionLongContextOpenAI(t *testing.T) {
	usage := TokenUsage{InputTokens: 713131, CacheReadInputTokens: 140000, CacheCreationInputTokens: 7000, OutputTokens: 85}
	provider := &ProviderSnapshot{UsageCorrectionFactor: 1.4, UsageCorrectionThreshold: 272000}
	if !applyUsageCorrection(&usage, provider, true) {
		t.Fatal("long context must apply correction")
	}
	if usage.InputTokens != 509379 {
		t.Fatalf("input = %d, want 509379", usage.InputTokens)
	}
	if usage.CacheReadInputTokens != 100000 {
		t.Fatalf("cache read = %d, want 100000", usage.CacheReadInputTokens)
	}
	if usage.CacheCreationInputTokens != 5000 {
		t.Fatalf("cache creation = %d, want 5000", usage.CacheCreationInputTokens)
	}
	if usage.OutputTokens != 85 {
		t.Fatalf("output must not be corrected: %d", usage.OutputTokens)
	}
}

// TestApplyUsageCorrectionAnthropicBuckets verifies separate buckets sum
// for the threshold and each divides by the factor.
func TestApplyUsageCorrectionAnthropicBuckets(t *testing.T) {
	usage := TokenUsage{InputTokens: 140000, CacheReadInputTokens: 280000, CacheCreationInputTokens: 14000}
	provider := &ProviderSnapshot{UsageCorrectionFactor: 1.4, UsageCorrectionThreshold: 272000}
	if !applyUsageCorrection(&usage, provider, false) {
		t.Fatal("bucket sum above threshold must apply correction")
	}
	if usage.InputTokens != 100000 || usage.CacheReadInputTokens != 200000 || usage.CacheCreationInputTokens != 10000 {
		t.Fatalf("buckets not corrected proportionally: %+v", usage)
	}
}

// TestApplyUsageCorrectionNilInputs verifies nil usage or provider is a
// no-op instead of a panic.
func TestApplyUsageCorrectionNilInputs(t *testing.T) {
	if applyUsageCorrection(nil, &ProviderSnapshot{UsageCorrectionFactor: 1.4}, true) {
		t.Fatal("nil usage must not apply")
	}
	usage := TokenUsage{InputTokens: 713131}
	if applyUsageCorrection(&usage, nil, true) {
		t.Fatal("nil provider must not apply")
	}
}
