<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import ContentSkeleton from '@/components/common/ContentSkeleton.vue'
import Icon from '@/components/icons/Icon.vue'
import { useHost } from '@/pluginHost/context'

// FreeWatchPage.vue presents the installed Free monitor's observations with their
// actual collection times. The plugin owns model discovery and scheduled requests.
// Its response includes complete daily counters but only a recent history tail,
// so daily availability uses those counters rather than recounting displayed bars.
// Expired observations retain their timestamps and lose their live status badge.
//
// History bars include only observations inside the current twenty-four-hour
// window. Their equal widths represent individual requests, rather than elapsed
// time, and the caption states the limited history size. One mounted page owns
// polling and cancellation; failed refreshes retain observations with a visible
// warning, while unmount aborts the request and releases its timer.

/** Probe describes one recorded request and its observed completion time. */
interface Probe {
  ts: number // Unix completion seconds.
  ok: boolean // Observed request success.
  ms: number // Request duration milliseconds.
}

/** WatchedModel carries daily counters and the plugin's limited recent history. */
interface WatchedModel {
  model: string // Gateway model identifier.
  kind: string // Chat or image probe.
  status: 'up' | 'down' | 'unknown' // Latest stored probe classification.
  last_ts: number // Latest probe Unix seconds.
  latency_ms: number // Latest request duration milliseconds.
  ttft_ms: number // First token delay milliseconds.
  tps: number // Output tokens per second.
  ok_24h: number // Successful daily probe count.
  total_24h: number // All daily probe attempts.
  last_error: string // Latest request failure description.
  // History contains at most forty-eight recent requests; daily counters can
  // include older observations that this response tail does not contain.
  history: Probe[]
}

/** Overview describes collection configuration and the plugin's current observations. */
interface Overview {
  enabled: boolean // Scheduled collection configuration flag.
  running: boolean // Active probe round flag.
  generated_at: number // Response creation Unix seconds.
  last_round_ts: number // Last successful discovery Unix seconds.
  interval_minutes: number // Configured collection interval minutes.
  last_note: string // Latest collection failure description.
  models: WatchedModel[] // Models in discovered order.
}

// This mount owns the polling clock and request signal. Daily counters remain
// server-owned, while presentation derives freshness from each observation's age.
const host = useHost()
const { t, locale } = useI18n()
const overview = shallowRef<Overview | null>(null)
const loading = ref(false)
const failed = ref(false)
const now = ref(Date.now() / 1000)
const request = new AbortController()
let poll: ReturnType<typeof setInterval> | undefined
const DAY_SECONDS = 86400
const POLL_MS = 60000
const cards = computed(() =>
  (overview.value?.models ?? []).map((model) => {
    // Image probes run less often than chat probes. A full daily window allows
    // that separate cadence, while chat freshness allows three configured intervals.
    const freshness = Math.max(
      (overview.value?.interval_minutes ?? 10) * 60 * 3,
      model.kind === 'image' ? DAY_SECONDS : 0,
    )
    const state = !model.last_ts
      ? 'unknown'
      : now.value - model.last_ts > freshness
        ? 'stale'
        : model.status
    return {
      ...model,
      state,
      recent: model.history.filter(
        (probe) => probe.ts > now.value - DAY_SECONDS && probe.ts <= now.value,
      ),
    }
  }),
)
const counts = computed(() => ({
  up: cards.value.filter((model) => model.state === 'up').length,
  down: cards.value.filter((model) => model.state === 'down').length,
  waiting: cards.value.filter((model) => model.state === 'stale' || model.state === 'unknown')
    .length,
}))
// Successful rounds store a count summary in last_note; only other notes describe
// collection problems, while the current card counts already present successful discovery.
const collectionError = computed(() => {
  const note = overview.value?.last_note ?? ''
  return /^\d+\/\d+ models up$/.test(note) ? '' : note
})

/** date formats a probe timestamp using the site's selected calendar timezone. */
function date(seconds: number): string {
  if (!seconds) return t('freewatch.never')
  return new Intl.DateTimeFormat(locale.value, {
    dateStyle: 'short',
    timeStyle: 'short',
    timeZone: host.site.timezone,
  }).format(seconds * 1000)
}

/** duration displays measured milliseconds with seconds for slower requests. */
function duration(milliseconds: number): string {
  if (milliseconds <= 0) return t('freewatch.noMeasurement')
  return milliseconds < 1000 ? `${milliseconds} ms` : `${(milliseconds / 1000).toFixed(2)} s`
}

/** availability formats the plugin's complete daily success and attempt counts. */
function availability(model: WatchedModel): string {
  if (!model.total_24h) return t('freewatch.noSamples')
  return new Intl.NumberFormat(locale.value, {
    style: 'percent',
    maximumFractionDigits: 1,
  }).format(model.ok_24h / model.total_24h)
}

/** refresh reads one plugin snapshot and preserves older observations on failure.
 * Concurrent refreshes leave the active request in charge of publication. The
 * mount owns cancellation, and every publication checks that signal so a retired
 * page cannot publish a late response. A successful response establishes the
 * server clock used to age observations; polling advances that clock even when
 * collection fails. Refresh errors retain the previous model counters and expose
 * a warning, allowing the user to distinguish collection age from transport errors.
 */
async function refresh(): Promise<void> {
  if (loading.value || request.signal.aborted) return
  loading.value = true
  try {
    const snapshot = await host.request<Overview>('GET', '/overview', { signal: request.signal })
    if (request.signal.aborted) return
    overview.value = snapshot
    now.value = snapshot.generated_at
    failed.value = false
  } catch {
    if (!request.signal.aborted) failed.value = true
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

onMounted(() => {
  void refresh()
  poll = setInterval(() => {
    now.value += POLL_MS / 1000
    void refresh()
  }, POLL_MS)
})
onBeforeUnmount(() => {
  // Abort publication before releasing the timer, since an in-flight response can
  // otherwise update observations after the plugin mount has left the current route.
  request.abort()
  clearInterval(poll)
})
</script>

<template>
  <section class="freewatch-page" :aria-busy="loading">
    <header class="freewatch-heading">
      <div>
        <h1 class="page-title">{{ t('freewatch.title') }}</h1>
        <p>{{ t('freewatch.description') }}</p>
      </div>
      <button class="btn btn-secondary" type="button" :disabled="loading" @click="refresh">
        <Icon name="refresh" size="sm" />{{ t('common.refresh') }}
      </button>
    </header>
    <p v-if="failed" class="freewatch-alert" role="alert">{{ t('freewatch.loadFailed') }}</p>
    <ContentSkeleton v-if="loading && !overview" :rows="6" />
    <template v-if="overview">
      <div class="freewatch-summary">
        <dl>
          <div class="is-up"
            ><dt>{{ t('freewatch.up') }}</dt
            ><dd>{{ counts.up }}</dd></div
          >
          <div class="is-down"
            ><dt>{{ t('freewatch.down') }}</dt
            ><dd>{{ counts.down }}</dd></div
          >
          <div
            ><dt>{{ t('freewatch.waiting') }}</dt
            ><dd>{{ counts.waiting }}</dd></div
          >
          <div
            ><dt>{{ t('freewatch.models') }}</dt
            ><dd>{{ cards.length }}</dd></div
          >
        </dl>
        <div class="freewatch-schedule">
          <span>{{
            t(
              overview.running
                ? 'freewatch.running'
                : overview.enabled
                  ? 'freewatch.enabled'
                  : 'freewatch.disabled',
              { minutes: overview.interval_minutes },
            )
          }}</span>
          <span>{{ t('freewatch.lastRound') }} {{ date(overview.last_round_ts) }}</span>
        </div>
      </div>
      <p v-if="collectionError" class="freewatch-alert" role="status">
        {{ t('freewatch.collectionError') }} {{ collectionError }}
      </p>
      <p v-if="counts.waiting" class="freewatch-note">{{ t('freewatch.freshnessHint') }}</p>
      <p v-if="!cards.length" class="freewatch-empty">{{ t('freewatch.empty') }}</p>
      <div class="freewatch-grid">
        <article
          v-for="model in cards"
          :key="`${model.kind}:${model.model}`"
          class="freewatch-model"
        >
          <header class="freewatch-model-heading">
            <div>
              <strong>{{ model.model }}</strong>
              <small>{{ t(model.kind === 'image' ? 'freewatch.image' : 'freewatch.chat') }}</small>
            </div>
            <span class="freewatch-badge" :class="`is-${model.state}`">{{
              t(`freewatch.${model.state}`)
            }}</span>
          </header>
          <dl class="freewatch-metrics" :class="{ 'is-image': model.kind === 'image' }">
            <div
              ><dt>{{ t('freewatch.latency') }}</dt
              ><dd>{{
                model.state === 'stale' ? t('freewatch.noMeasurement') : duration(model.latency_ms)
              }}</dd></div
            >
            <div v-if="model.kind === 'chat'"
              ><dt>TTFT</dt
              ><dd>{{
                model.state === 'up' ? duration(model.ttft_ms) : t('freewatch.noMeasurement')
              }}</dd></div
            >
            <div v-if="model.kind === 'chat'"
              ><dt>TPS</dt
              ><dd>{{
                model.state === 'up' && model.tps > 0
                  ? `${model.tps.toFixed(1)} t/s`
                  : t('freewatch.noMeasurement')
              }}</dd></div
            >
          </dl>
          <div class="freewatch-availability">
            <div
              ><span>{{ t('freewatch.availability') }}</span
              ><small>{{
                t('freewatch.samples', { ok: model.ok_24h, total: model.total_24h })
              }}</small></div
            >
            <strong>{{ availability(model) }}</strong>
          </div>
          <div class="freewatch-probes">
            <span>{{ t('freewatch.recent') }}</span>
            <svg
              v-if="model.recent.length"
              viewBox="0 0 480 32"
              role="img"
              :aria-label="t('freewatch.recent')"
              preserveAspectRatio="none"
            >
              <rect
                v-for="(probe, index) in model.recent"
                :key="`${probe.ts}:${index}`"
                :x="index * 10"
                y="4"
                width="7"
                height="24"
                :class="probe.ok ? 'probe-up' : 'probe-down'"
              >
                <title>
                  {{ date(probe.ts) }} · {{ t(probe.ok ? 'freewatch.up' : 'freewatch.down') }} ·
                  {{ duration(probe.ms) }}
                </title>
              </rect>
            </svg>
            <p v-else>{{ t('freewatch.noRecent') }}</p>
          </div>
          <footer
            >{{ t('freewatch.lastChecked') }} <time>{{ date(model.last_ts) }}</time></footer
          >
          <p v-if="model.state === 'down' && model.last_error" class="freewatch-error">{{
            model.last_error
          }}</p>
        </article>
      </div>
    </template>
  </section>
</template>

<style scoped>
.freewatch-page {
  display: grid;
  gap: 1rem;
  color: var(--tr-color-text);
  font-family: var(--font-app);
  font-size: 0.875rem;
  line-height: 1.6;
}
.freewatch-page p,
.freewatch-page dl,
.freewatch-page dd {
  margin: 0;
}
.freewatch-heading,
.freewatch-model-heading,
.freewatch-availability,
.freewatch-model footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}
.freewatch-heading {
  align-items: flex-start;
}
.freewatch-heading .btn {
  flex-shrink: 0;
}
.freewatch-heading p {
  margin-top: 0.5rem;
  color: var(--tr-color-text-muted);
}
.freewatch-summary,
.freewatch-model {
  min-width: 0;
  padding: 1.5rem;
  border: 1px solid var(--tr-color-border);
  border-radius: var(--radius-surface);
  background: var(--tr-color-surface);
}
.freewatch-summary dl {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1rem;
}
.freewatch-summary dd {
  margin-top: 0.25rem;
  font-size: 1.75rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.freewatch-summary dt,
.freewatch-metrics dt,
.freewatch-schedule,
.freewatch-model footer,
.freewatch-note,
.freewatch-probes {
  color: var(--tr-color-text-muted);
}
.freewatch-schedule {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem 1.5rem;
  margin-top: 1rem;
  padding-top: 1rem;
  border-top: 1px solid var(--tr-color-border);
  font-size: 0.75rem;
}
.freewatch-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 21rem), 1fr));
  gap: 1rem;
}
.freewatch-model {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  padding: 1.25rem;
}
.freewatch-model-heading {
  align-items: flex-start;
}
.freewatch-model-heading strong {
  overflow-wrap: anywhere;
  font-weight: 600;
}
.freewatch-model-heading small {
  display: block;
  margin-top: 0.25rem;
  color: var(--tr-color-text-muted);
  font-size: 0.75rem;
}
.freewatch-badge {
  flex-shrink: 0;
  padding: 0.25rem 0.5rem;
  border: 1px solid currentColor;
  border-radius: var(--radius-compact);
  font-size: 0.75rem;
}
.is-up {
  color: var(--tr-color-success);
}
.is-down,
.freewatch-error {
  color: var(--tr-color-danger);
}
.is-stale {
  color: var(--tr-color-warning);
}
.is-unknown {
  color: var(--tr-color-text-muted);
}
.freewatch-metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.5rem;
}
.freewatch-metrics.is-image {
  grid-template-columns: minmax(0, 1fr);
}
.freewatch-metrics > div {
  padding: 0.5rem;
  border-radius: var(--radius-compact);
  background: var(--tr-color-surface-muted);
}
.freewatch-metrics dt,
.freewatch-probes,
.freewatch-model footer {
  font-size: 0.75rem;
}
.freewatch-metrics dd {
  margin-top: 0.25rem;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}
.freewatch-availability {
  padding-top: 0.5rem;
  border-top: 1px solid var(--tr-color-border);
}
.freewatch-availability small {
  display: block;
  color: var(--tr-color-text-muted);
  font-size: 0.75rem;
}
.freewatch-availability strong {
  font-size: 1.25rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.freewatch-probes svg {
  display: block;
  width: 100%;
  height: 2rem;
  margin-top: 0.5rem;
}
.probe-up {
  fill: var(--tr-color-success);
}
.probe-down {
  fill: var(--tr-color-danger);
}
.freewatch-model .freewatch-probes p {
  padding-block: 0.5rem;
}
.freewatch-model footer {
  margin-top: auto;
  flex-wrap: wrap;
  gap: 0.25rem;
}
.freewatch-error {
  overflow-wrap: anywhere;
  font-size: 0.75rem;
}
.freewatch-alert {
  padding: 1rem;
  border: 1px solid var(--tr-color-warning);
  border-radius: var(--radius-control);
  background: var(--tr-color-surface);
  overflow-wrap: anywhere;
}
.freewatch-empty {
  padding-block: 2rem;
  color: var(--tr-color-text-muted);
  text-align: center;
}
@media (max-width: 639px) {
  .freewatch-summary,
  .freewatch-model {
    padding: 1rem;
  }
  .freewatch-summary dl {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
