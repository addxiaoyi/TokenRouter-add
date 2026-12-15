import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import { useAuthStore } from '@/stores/auth'
import {
  readModelMonitoring,
  type ModelMonitoringSnapshot,
  type MonitoringModelOffer,
} from '@/api/monitoring'

// useModelMonitoring.ts reads observations for the selected catalog model offers.
// Every measurement keeps its exact group and model identity, independently of
// the group summaries used by the sidebar. Callers request a bounded offer set,
// so seldom-used models and models with failures alone receive their own results.
// Missing observations remain distinct from unavailable or disabled monitoring.
//
// Changing the account or quoted offers clears the old snapshot synchronously and
// cancels its request. A generation check also retires completions from transports
// that finish during cancellation. Vue batches replacement reads until synchronous
// filter and pagination updates settle, so only the final visible offers are sent.
// Same-scope refresh failures retain their known timestamp and expose a warning,
// while visible mounted pages refresh each minute.

// useModelMonitoring owns request lifetimes for authenticated model observations.
// Call during setup with at most twenty-four exact offers. An empty set pauses
// reads, allowing detail dialogs to observe their selected quote independently.
// Scope changes retire pending
// requests before clearing observations, so filters and pagination cannot publish
// another group's measurements. The endpoint owns authorization; the caller owns
// loading, failure, and disabled presentation. Automatic refresh runs only while
// the document is visible, and unmount releases its timer and current request.
export function useModelMonitoring(offers: Ref<readonly MonitoringModelOffer[]>) {
  const auth = useAuthStore()
  const snapshot = ref<ModelMonitoringSnapshot | null>(null)
  const loading = ref(false)
  const failed = ref(false)
  let generation = 0
  let controller: AbortController | undefined
  let timer: ReturnType<typeof setInterval> | undefined

  // scope identifies the account and ordered offers, sharing one invalidation
  // identity between immediate retirement and the batched replacement request.
  const scope = computed(() => JSON.stringify([auth.user?.id, auth.isAuthenticated, offers.value]))

  // Read state distinguishes authentication, availability, and request failures
  // from successful reads whose quoted models have no measured requests yet.
  const state = computed<'guest' | 'loading' | 'failed' | 'disabled' | 'ready'>(() => {
    if (!auth.isAuthenticated) return 'guest'
    if (failed.value) return 'failed'
    if (snapshot.value?.enabled === false) return 'disabled'
    return snapshot.value || !offers.value.length ? 'ready' : 'loading'
  })

  // Model keys retain the first numeric group separator and the complete model
  // suffix, preserving vendor slashes and colons that are part of public names.
  const byOffer = computed(
    () =>
      new Map(
        snapshot.value?.models?.map((model) => [`${model.group_id}:${model.model}`, model]) ?? [],
      ),
  )

  // refresh publishes only the latest request for the current account and offers.
  // Explicit refresh retires pending work. A failed same-scope read retains its
  // previous snapshot and marks it stale instead of converting failure to no samples.
  async function refresh(): Promise<void> {
    if (!auth.isAuthenticated || !auth.user?.id || !offers.value.length) return
    const current = ++generation
    const userID = auth.user.id
    // Cancel retired work before starting another read, keeping rapid filter changes
    // from filling the server's heavy-query budget with observations nobody can see.
    controller?.abort()
    controller = new AbortController()
    loading.value = true
    failed.value = false
    try {
      const observed = await readModelMonitoring(offers.value, controller.signal)
      if (current === generation && userID === auth.user?.id) snapshot.value = observed
    } catch {
      if (current === generation) failed.value = true
    } finally {
      if (current === generation) loading.value = false
    }
  }

  watch(
    scope,
    () => {
      // Invalidate observations before rendering a new catalog scope; a model's
      // previous quote must never supply the next quote's performance measurements.
      generation++
      controller?.abort()
      snapshot.value = null
      loading.value = false
      failed.value = false
    },
    { flush: 'sync' },
  )
  // Filters can reset the page in the same update. Read after Vue batches those
  // changes so intermediate offers never start a request that immediately cancels.
  watch(scope, () => void refresh(), { immediate: true })
  onMounted(() => {
    // The observation window advances only on a read, so visible pages refresh
    // periodically rather than showing yesterday's samples under today's time label.
    timer = setInterval(() => {
      if (document.visibilityState === 'visible' && !loading.value) void refresh()
    }, 60000)
  })
  onBeforeUnmount(() => {
    // Retire response ownership before cancellation and timer cleanup so neither
    // completion path can publish private metrics after this catalog is removed.
    generation++
    controller?.abort()
    if (timer !== undefined) clearInterval(timer)
  })

  return { snapshot, byOffer, loading, failed, state, refresh }
}
