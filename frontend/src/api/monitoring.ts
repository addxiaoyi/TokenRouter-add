import { apiClient } from './client'

// monitoring.ts defines user-visible aggregate service observations.
// Nullable rates and timings distinguish missing samples from measured zeros.
// The server derives accessible groups from authentication and never returns
// provider credentials, request bodies, or internal error diagnostics here.

// MonitoringPoint records observed successes and failures in one aligned time bucket.
export interface MonitoringPoint {
  time: string // UTC observation bucket boundary.
  success: number // Successful request count.
  errors: number // Final failed request count.
}

// MonitoringModel describes measured latency for a group's most-used models.
export interface MonitoringModel {
  model: string // Public model identifier.
  requests: number // Successful request observations.
  avg_duration_ms: number | null // Mean measured duration, or unavailable.
  avg_ttft_ms: number | null // Mean first-token delay, or unavailable.
  avg_tps?: number | null // Mean eligible stream output tokens per second.
}

// MonitoringModelOffer identifies an exact model in its quoted routing group.
export interface MonitoringModelOffer {
  group_id: number // Quoted routing group identity.
  model: string // Exact public model identifier.
}

// MonitoringModelStats retains measurements belonging to one quoted model offer.
export interface MonitoringModelStats extends MonitoringModelOffer {
  success: number // Successful user request count.
  errors: number // Final failed request count.
  success_rate: number | null // Percentage; null without requests.
  avg_duration_ms: number | null // Successful request duration.
  avg_ttft_ms: number | null // Measured first-token delay.
  avg_tps: number | null // Measured stream output speed.
  cache_hit_rate: number | null // Input token cache fraction.
  trend: MonitoringPoint[] // Aligned observed time buckets.
}

// ModelMonitoringSnapshot supplies one shared observation window for model offers.
export interface ModelMonitoringSnapshot {
  enabled: boolean // Monitoring collection availability.
  start: string // Inclusive observation window start.
  end: string // Exclusive observation window end.
  bucket_minutes: number // Aligned UTC bucket resolution.
  models: MonitoringModelStats[] // Authorized exact model offers.
}

// MonitoringGroup combines authorized group identity and observed service metrics.
export interface MonitoringGroup {
  id: number // Authorized group identifier.
  name: string // Current group display name.
  description?: string // Publicly displayed group description.
  rate_multiplier?: number | null // Null when group pricing metadata is hidden.
  routing_only?: boolean // Failover routing group billed by landed group; no own multiplier.
  success: number // Successful request observations.
  errors: number // Final failed request observations.
  success_rate: number | null // Percentage; null means no samples.
  avg_duration_ms: number | null // Mean measured request duration.
  avg_ttft_ms: number | null // Mean measured first-token delay.
  avg_tps?: number | null // Mean eligible stream output tokens per second.
  active_models?: number // Distinct models with successful observations.
  // Cache rates share the administrator token denominator; null marks windows
  // without any observed input-side tokens and never substitutes an observed zero.
  // Values are fractions from zero to one, converted to percentages by the view.
  cache_hit_rate: number | null
  input_tokens: number // Ordinary input token count.
  cache_creation_tokens: number // Cached input write count.
  cache_read_tokens: number // Cached input read count.
  trend: MonitoringPoint[] // Ordered observed time buckets.
  models: MonitoringModel[] // Bounded model-level summary.
}

// MonitoringSnapshot describes a bounded observation range and its availability.
export interface MonitoringSnapshot {
  enabled: boolean // Whether monitoring is enabled.
  start: string // Inclusive observation start.
  end: string // Exclusive observation end and refresh time.
  bucket_minutes?: number // UTC-aligned bucket duration; older responses use sixty.
  groups: MonitoringGroup[] // Groups accessible to the authenticated user.
}

// readMonitoring obtains a permission-scoped service snapshot for a supported window.
// Supply 1, 24, 72, or 168 hours. HTTP failures reject the read so the caller can
// retain its previous snapshot and display an explicit refresh warning.
export async function readMonitoring(
  hours: number,
  signal?: AbortSignal,
): Promise<MonitoringSnapshot> {
  return (await apiClient.get<MonitoringSnapshot>('/monitoring', { params: { hours }, signal }))
    .data
}

// readModelMonitoring reads the visible catalog page's exact quoted model offers.
// Supply at most twenty-four pairs. Cancellation retires requests when the user
// changes filters, pages, or accounts; errors remain explicit to the caller.
export async function readModelMonitoring(
  offers: readonly MonitoringModelOffer[],
  signal: AbortSignal,
): Promise<ModelMonitoringSnapshot> {
  const params = new URLSearchParams()
  for (const offer of offers) params.append('offer', `${offer.group_id}:${offer.model}`)
  return (await apiClient.get<ModelMonitoringSnapshot>('/monitoring/models', { params, signal }))
    .data
}
