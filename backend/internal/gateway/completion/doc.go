// Package completion records captured gateway usage, calculates user charges and provider statistics, and settles completed requests.
// Protocol entrypoints supply normalized usage and pricing context; committed allocations replace provisional funding before the completion usage row is written.
// Start here:
//   - record.go: coordinates usage pricing, financial settlement, and completion records.
//   - pricing.go: selects charge modes and calculates usage costs.
//   - settlement.go: builds billing commands and applies committed allocations.
//
// File groups:
//   - context.go and request_identity.go: retain request and accounting identities.
//   - normalize.go and usage_correction.go: normalize observed usage before pricing.
//   - record_types.go, record_helpers.go, snapshot.go, and log_snapshot.go:
//     define, copy, and format completion records.
//   - pricing.go: select price modes and derive charges from observed usage.
//   - record.go: apply completion pricing and persist request results.
//   - settlement.go and usage_writer.go: settle funding and write usage rows.
//   - submission.go and worker.go: queue and process completion work.
//   - effects.go: apply committed accounting and refresh side effects.
package completion
