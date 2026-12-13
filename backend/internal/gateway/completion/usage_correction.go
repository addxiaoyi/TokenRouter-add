package completion

import "math"

// usage_correction.go undoes per-provider upstream input-token scaling.
// Some upstreams report long-context usage with input tokens multiplied by
// a fixed factor (for example 1.4x) instead of charging a price multiplier.
// When a provider configures a correction factor above 1 and total reported
// input exceeds the threshold, input buckets are divided by the factor
// before pricing, settlement, and usage logging so users pay for real
// tokens. Output tokens are never corrected: observed scaling applies to
// input only.
//
// Bucket layout differs by protocol. OpenAI results report inclusive total
// input with cache reads and writes as subsets, so the threshold compares
// InputTokens alone and every subset is divided by the same factor to keep
// the later subtraction consistent. Anthropic results report separate
// uncached, cache-read, and cache-write buckets, so the threshold compares
// their sum and each bucket is divided.

// applyUsageCorrection divides reported input buckets by the provider
// correction factor when total input exceeds the configured threshold.
// It reports whether correction was applied. A nil provider or usage, a
// factor at or below 1, and totals at or below the threshold leave usage
// unchanged.
func applyUsageCorrection(usage *TokenUsage, provider *ProviderSnapshot, openAI bool) bool {
	if usage == nil || provider == nil {
		return false
	}
	factor := provider.UsageCorrectionFactor
	if factor <= 1 {
		return false
	}
	threshold := provider.UsageCorrectionThreshold
	if threshold <= 0 {
		threshold = 272000
	}
	total := usage.InputTokens
	if !openAI {
		total += usage.CacheReadInputTokens + usage.CacheCreationInputTokens
	}
	if total <= threshold {
		return false
	}
	usage.InputTokens = divideTokens(usage.InputTokens, factor)
	usage.CacheReadInputTokens = divideTokens(usage.CacheReadInputTokens, factor)
	usage.CacheCreationInputTokens = divideTokens(usage.CacheCreationInputTokens, factor)
	usage.CacheCreation5mTokens = divideTokens(usage.CacheCreation5mTokens, factor)
	usage.CacheCreation1hTokens = divideTokens(usage.CacheCreation1hTokens, factor)
	if usage.CacheCreation30mTokens != nil {
		v := divideTokens(*usage.CacheCreation30mTokens, factor)
		usage.CacheCreation30mTokens = &v
	}
	if usage.CacheCreation12hTokens != nil {
		v := divideTokens(*usage.CacheCreation12hTokens, factor)
		usage.CacheCreation12hTokens = &v
	}
	usage.ImageInputTokens = divideTokens(usage.ImageInputTokens, factor)
	usage.ImageCacheReadTokens = divideTokens(usage.ImageCacheReadTokens, factor)
	return true
}

// divideTokens returns tokens divided by factor, rounded to the nearest
// integer. Nonpositive counts stay unchanged.
func divideTokens(tokens int, factor float64) int {
	if tokens <= 0 {
		return tokens
	}
	return int(math.Round(float64(tokens) / factor))
}
