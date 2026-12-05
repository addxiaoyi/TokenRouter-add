import { apiClient } from './client'

// freewatch.ts reads gateway transport observations for the plugin's current
// synthetic requests. Probe timestamps and durations keep separate refreshes
// aligned, and missing measurements remain unavailable. Token counts come from
// recorded gateway usage rather than the plugin's historical speed estimates.

/** FreewatchPerformance identifies a probe and its observed transport rates. */
export interface FreewatchPerformance {
  model: string // Exact gateway model identifier.
  probe_ts: number // Probe start Unix seconds.
  probe_duration_ms: number // Whole client request milliseconds.
  output_tokens: number // Gateway recorded output tokens.
  output_events: number | null // Useful upstream output events.
  mode: 'buffered' | 'streaming' | 'unknown' // Observed content arrival mode.
  request_tps: number | null // Tokens per whole request second.
  delivery_tps: number | null // Tokens per observed output interval second.
  generation_tps: number | null // Unavailable without upstream generation timing.
}

/** readFreewatchPerformance reads original probe measurements with mount cancellation.
 * Errors reject the request so the page can distinguish unavailable measurements
 * from a measured zero. Authentication uses the normal host session, and the
 * component owns the signal for its polling lifecycle.
 */
export async function readFreewatchPerformance(
  signal: AbortSignal,
): Promise<FreewatchPerformance[]> {
  return (
    await apiClient.get<FreewatchPerformance[]>('/monitoring/freewatch/performance', { signal })
  ).data
}
