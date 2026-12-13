package provider

// record_usage_correction.go reads the per-provider usage correction policy
// from Extra. Some upstreams scale reported input tokens for long-context
// requests (for example by 1.4x) instead of applying a price multiplier.
// The gateway divides reported input buckets by the configured factor when
// total input exceeds the threshold, so billing and logs use real tokens.

const (
	// ExtraUsageCorrectionFactorKey stores the divisor applied to scaled
	// upstream input token counts. Missing or invalid values mean 1 (off).
	ExtraUsageCorrectionFactorKey = "usage_correction_factor"
	// ExtraUsageCorrectionThresholdKey stores the total-input token count
	// above which correction applies.
	ExtraUsageCorrectionThresholdKey = "usage_correction_threshold"
	// DefaultUsageCorrectionThreshold matches the common 272K long-context
	// boundary used by GPT-family pricing.
	DefaultUsageCorrectionThreshold = 272000
)

// UsageCorrectionFactor returns the configured divisor for scaled upstream
// input tokens. Values at or below 1, and missing configuration, return 1
// so correction stays off unless an administrator opts in per provider.
func (r *Record) UsageCorrectionFactor() float64 {
	if r == nil || r.Extra == nil {
		return 1
	}
	factor := ParseExtraFloat64(r.Extra[ExtraUsageCorrectionFactorKey])
	if factor <= 1 {
		return 1
	}
	return factor
}

// UsageCorrectionThreshold returns the total-input threshold above which
// correction applies. Missing or nonpositive values use the default.
func (r *Record) UsageCorrectionThreshold() int {
	if r == nil || r.Extra == nil {
		return DefaultUsageCorrectionThreshold
	}
	threshold := int(ParseExtraFloat64(r.Extra[ExtraUsageCorrectionThresholdKey]))
	if threshold <= 0 {
		return DefaultUsageCorrectionThreshold
	}
	return threshold
}
