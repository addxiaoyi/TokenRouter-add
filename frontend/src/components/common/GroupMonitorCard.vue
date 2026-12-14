<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitoringGroup } from '@/api/monitoring'
import { formatCompactNumber } from '@/utils/format'
import { monitoringBuckets, monitoringRateStatus, monitoringStatus } from '@/utils/monitoring'

// GroupMonitorCard.vue presents routing metadata beside measured group performance.
// The caller supplies an authorized group and optional aggregate observations;
// this card cannot fetch or grant group access. Request success, input-token
// caching, and catalog model counts describe different observations and retain
// separate labels so a missing measurement never looks like healthy traffic.
//
// An aligned time strip uses the supplied observation range and bucket resolution.
// Missing intervals receive empty cells, while measured rates determine both bar
// height and status color. The headline uses weighted request counts rather than
// averaging interval rates, and cache percentages use the endpoint's input-token
// denominator. This keeps sparse groups comparable without filling their gaps. The
// compact variant keeps status and availability in group selectors without displacing
// a single-column scan with detailed performance metrics. Compact rows retain the
// group identity and show one responsive availability bar instead of a numeric rate
// or the full interval trend. Observed health labels use static dots because a
// group with failed requests does not represent an operation in progress. The
// time strip batches equal-status bars into SVG paths instead of creating a
// layout box for every interval; pointer position still selects its exact label.

// Props carries display metadata and nullable observations; the parent owns selection
// and persistence, while this presentation preserves explicit no-sample states.
const props = defineProps<{
  name: string // Authorized group display name.
  description?: string | null // Optional group purpose description.
  multiplier?: number | null // Displayed group billing multiplier.
  routingOnly?: boolean // Failover routing group billed by landed group; replaces multiplier.
  referenceMultiplier?: number | null // Effective official-price reference ratio.
  modelCount?: number // Catalog requestable model count.
  stats?: MonitoringGroup | null // Permission-scoped aggregate observation window.
  selected?: boolean // Parent-owned current group selection.
  compact?: boolean // Parent-owned status and availability-only selector row.
  // windowEnd anchors the strip to the observed endpoint; omission uses current
  // time so old samples cannot occupy the newest displayed hour by default.
  windowEnd?: string
  windowStart?: string // Inclusive observation window start.
  bucketMinutes?: number // Trend resolution; omitted historical responses use sixty.
}>()
const { t } = useI18n()

// Hour conversion labels observation windows without altering their declared
// bucket resolution or the timestamps returned by the monitoring endpoint.
const HOUR_MS = 3600000

// Summary and interval measurements retain their own denominators and availability;
// no-sample labels remain visible independently of the caller's selected state.
const rate = computed(() => props.stats?.success_rate)
const requestCount = computed(() => (props.stats?.success ?? 0) + (props.stats?.errors ?? 0))
// availabilityPercent clamps malformed upstream rates before they control bar width.
const availabilityPercent = computed(() =>
  rate.value == null || !Number.isFinite(rate.value)
    ? null
    : Math.min(100, Math.max(0, rate.value)),
)
const history = computed(() => {
  // Anchor missing recent intervals to the observation endpoint, rather than moving
  // the most recent request to now and hiding the following period without traffic.
  const end = props.windowEnd ? new Date(props.windowEnd).getTime() : Date.now()
  const step = (props.bucketMinutes ?? 60) * 60000
  const start =
    props.windowStart ?? new Date(Math.floor((end - 1) / step) * step - 23 * step).toISOString()
  return monitoringBuckets(
    props.stats?.trend ?? [],
    start,
    new Date(end).toISOString(),
    props.bucketMinutes,
  )
})
const windowHours = computed(() =>
  props.windowStart && props.windowEnd
    ? Math.round((Date.parse(props.windowEnd) - Date.parse(props.windowStart)) / HOUR_MS)
    : 24,
)
const status = computed(() => (props.stats ? monitoringStatus(props.stats) : 'idle'))

// Strip geometry reserves a gap between interval strokes and fits their rounded
// ends inside the viewport, preserving proportional heights across card widths.
const BAR_STEP = 10
const BAR_STROKE = 6
const STRIP_HEIGHT = 100
const EMPTY_HEIGHT = 16
const MIN_SAMPLE_HEIGHT = 25
const hoveredInterval = ref<number | null>(null)

// historyPaths batches interval strokes by observed state without changing their
// timeline positions. Empty intervals use a short neutral stroke; sampled bars
// retain the same success-fraction height used by their individual labels.
const historyPaths = computed(() => {
  const paths: Record<string, string> = { healthy: '', degraded: '', incident: '', empty: '' }
  history.value.forEach((bucket, index) => {
    const state = bucket.rate == null ? 'empty' : monitoringRateStatus(bucket.rate * 100)
    const height =
      bucket.rate == null
        ? EMPTY_HEIGHT
        : MIN_SAMPLE_HEIGHT + bucket.rate * (STRIP_HEIGHT - MIN_SAMPLE_HEIGHT)
    const x = index * BAR_STEP + BAR_STEP / 2
    paths[state] +=
      `M${x} ${STRIP_HEIGHT - height + BAR_STROKE / 2}V${STRIP_HEIGHT - BAR_STROKE / 2}`
  })
  return Object.entries(paths).filter(([, path]) => path)
})

// historyTitle preserves the exact time and success label for the pointed interval.
const historyTitle = computed(() => {
  const bucket = hoveredInterval.value == null ? null : history.value[hoveredInterval.value]
  return bucket ? bucketTitle(bucket.time, bucket.rate) : t('monitoring.trend')
})

// inspectInterval selects the bucket beneath the pointer using the strip's
// rendered width. SVG paths ignore pointer events so the same coordinate space
// covers bars and gaps, including the first and last interval edges.
function inspectInterval(event: MouseEvent): void {
  const strip = event.currentTarget as HTMLElement
  const bounds = strip.getBoundingClientRect()
  if (!bounds.width || !history.value.length) return
  const index = Math.floor(((event.clientX - bounds.left) / bounds.width) * history.value.length)
  hoveredInterval.value = Math.max(0, Math.min(history.value.length - 1, index))
}

// percent formats observed fractional cache rates without inventing missing samples.
// Missing or invalid values return an explicit no-sample label. Measured zero
// remains zero percent so users can distinguish cache misses from absent input.
function percent(value?: number | null): string {
  return value == null || !Number.isFinite(value)
    ? t('monitoring.noCacheSamples')
    : `${(value * 100).toFixed(2)}%`
}

// seconds formats observed request timing in seconds for compact monitoring cards.
// Missing and invalid timing remain unavailable. Millisecond observations are
// divided by one thousand for display without rounding the underlying snapshot.
function seconds(value?: number | null): string {
  return value == null || !Number.isFinite(value) ? '—' : `${(value / 1000).toFixed(2)}s`
}

// bucketTitle names a local interval and its measured success or absent sample state.
function bucketTitle(time: number, rate: number | null): string {
  return `${new Date(time).toLocaleString()} · ${rate == null ? t('monitoring.noSamples') : `${(rate * 100).toFixed(2)}%`}`
}
</script>

<template>
  <div
    class="group-monitor-card"
    :class="{ 'group-monitor-selected': selected, 'group-monitor-card-compact': compact }"
  >
    <div class="group-monitor-heading">
      <span class="group-monitor-name" :title="name">{{ name }}</span>
      <span
        v-if="routingOnly"
        class="shrink-0 text-xs text-gray-500 dark:text-dark-300"
        :title="t('common.routingOnly')"
        >{{ t('common.routingOnlyShort') }}</span
      >
      <span v-else-if="multiplier != null" class="shrink-0 text-xs text-gray-500 dark:text-dark-300"
        >×{{ multiplier }}</span
      >
      <span v-if="!compact" class="group-monitor-status" :data-status="status">
        <span class="group-monitor-dot" aria-hidden="true"></span>
        {{ t(`monitoring.${status}`) }}
      </span>
    </div>
    <p v-if="description && !compact" class="group-monitor-description" :title="description">{{
      description
    }}</p>
    <p class="sr-only">{{ t('monitoring.windowHours', { count: windowHours }) }}</p>
    <dl v-if="!compact" class="group-monitor-timings">
      <div
        ><dt>{{ t('monitoring.latency') }}</dt
        ><dd>{{ seconds(stats?.avg_duration_ms) }}</dd></div
      >
      <div
        ><dt>TTFT</dt><dd>{{ seconds(stats?.avg_ttft_ms) }}</dd></div
      >
      <div :title="t('monitoring.tpsHint')"
        ><dt>TPS</dt
        ><dd>{{ stats?.avg_tps == null ? '—' : `${stats.avg_tps.toFixed(1)} t/s` }}</dd></div
      >
    </dl>
    <div v-if="!compact" class="group-monitor-availability">
      <div class="flex flex-wrap items-end justify-between gap-2">
        <div class="text-left"
          ><p class="text-xs text-gray-500 dark:text-dark-300">{{ t('monitoring.availability') }}</p
          ><p class="mt-1 text-xs text-gray-500 dark:text-dark-300">{{
            requestCount
              ? t('monitoring.successfulRequests', {
                  success: (stats?.success ?? 0).toLocaleString(),
                  total: requestCount.toLocaleString(),
                })
              : t('monitoring.noSamples')
          }}</p></div
        >
        <strong class="group-monitor-rate" :data-status="status">{{
          rate == null ? '—' : `${rate.toFixed(2)}%`
        }}</strong>
      </div>
    </div>
    <div v-if="compact" class="group-monitor-trend group-monitor-trend-compact">
      <div
        class="group-monitor-availability-bar"
        role="img"
        :aria-label="`${name}: ${t('monitoring.availability')} ${availabilityPercent == null ? t('monitoring.noSamples') : `${availabilityPercent}%`}`"
      >
        <span
          v-if="availabilityPercent != null"
          class="group-monitor-availability-fill"
          :data-status="status"
          :style="{ width: `${availabilityPercent}%` }"
        />
      </div>
    </div>
    <div v-else class="group-monitor-trend">
      <div
        class="group-monitor-bars"
        role="img"
        :aria-label="`${name}: ${t('monitoring.trend')}`"
        :title="historyTitle"
        @mousemove="inspectInterval"
        @mouseleave="hoveredInterval = null"
      >
        <svg
          class="pointer-events-none h-full w-full"
          :viewBox="`0 0 ${Math.max(1, history.length) * BAR_STEP} ${STRIP_HEIGHT}`"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          <path
            v-for="[state, path] in historyPaths"
            :key="state"
            :data-state="state"
            :d="path"
            :stroke-width="BAR_STROKE"
            stroke-linecap="round"
            fill="none"
          />
        </svg>
      </div>
    </div>
    <div v-if="!compact" class="mt-1 flex justify-between text-xs text-gray-400 dark:text-dark-400"
      ><span>{{ t('monitoring.past') }}</span
      ><span>{{ t('monitoring.now') }}</span></div
    >
    <dl v-if="!compact" class="group-monitor-footer">
      <div :title="t('monitoring.cacheHitRateHint')"
        ><dt>{{ t('monitoring.cacheHitRate') }}</dt
        ><dd>{{ percent(stats?.cache_hit_rate) }}</dd></div
      >
      <!-- Compact totals keep large cache volumes on one line; the title retains
           the exact observed count for inspecting a rounded display. -->
      <div
        ><dt>{{ t('monitoring.cacheReadTokens') }}</dt
        ><dd class="whitespace-nowrap" :title="stats?.cache_read_tokens?.toLocaleString()">{{
          stats?.cache_read_tokens == null ? '—' : formatCompactNumber(stats.cache_read_tokens)
        }}</dd></div
      >
      <div v-if="referenceMultiplier != null"
        ><dt>{{ t('monitoring.referenceMultiplier') }}</dt
        ><dd>{{ referenceMultiplier.toFixed(3) }}×</dd></div
      >
      <div v-else-if="modelCount != null"
        ><dt>{{ t('monitoring.availableModels') }}</dt
        ><dd>{{ modelCount }}</dd></div
      >
      <div v-else
        ><dt>{{ t('monitoring.failures') }}</dt
        ><dd>{{ stats?.errors ?? '—' }}</dd></div
      >
    </dl>
    <div v-if="$slots.footer" class="group-monitor-actions"><slot name="footer" /></div>
  </div>
</template>

<style scoped>
/* Transparent cards expose the parent backdrop in monitoring and group selection.
   Borders and status colors preserve grouping without covering that surface. */
.group-monitor-card {
  @apply flex h-full min-w-0 flex-col border border-gray-200 bg-transparent p-5 text-left dark:border-dark-600;
  container-type: inline-size;
}
.group-monitor-selected {
  @apply ring-1;
  border-color: var(--tr-color-brand);
  --tw-ring-color: var(--tr-color-brand);
}
.group-monitor-card-compact {
  @apply flex-row items-center gap-3 border-0 p-2;
}
.group-monitor-card-compact .group-monitor-heading {
  @apply min-w-0 flex-1;
}
.group-monitor-card-compact .group-monitor-name {
  @apply text-sm;
}
.group-monitor-card-compact .group-monitor-status {
  @apply ml-0 px-1.5 py-0.5;
}
.group-monitor-heading {
  @apply flex min-w-0 flex-wrap items-center gap-2;
}
.group-monitor-name {
  @apply min-w-0 flex-1 truncate text-base font-semibold;
  color: var(--tr-color-brand);
}
.group-monitor-description {
  @apply mt-2 truncate text-left text-sm text-gray-500 dark:text-dark-300;
}
.group-monitor-status {
  @apply ml-auto inline-flex shrink-0 items-center gap-1.5 rounded-full border border-gray-200 px-2 py-1 text-xs dark:border-dark-600;
}
.group-monitor-dot {
  @apply h-1.5 w-1.5 rounded-full bg-current;
}
[data-status='healthy'] {
  @apply text-emerald-700 dark:text-emerald-400;
}
[data-status='degraded'] {
  @apply text-amber-700 dark:text-amber-400;
}
[data-status='incident'] {
  @apply text-red-600 dark:text-red-400;
}
[data-status='idle'] {
  @apply text-gray-500 dark:text-dark-400;
}
.group-monitor-timings {
  @apply mt-4 grid grid-cols-3 gap-2;
}
.group-monitor-timings > div {
  @apply min-w-0 border border-gray-200 bg-transparent p-3 dark:border-dark-600;
}
dt {
  @apply text-xs text-gray-500 dark:text-dark-300;
}
dd {
  @apply mt-1 break-words font-mono text-base font-semibold tabular-nums text-gray-900 dark:text-white;
}
.group-monitor-availability {
  @apply mt-4 border border-gray-200 bg-transparent p-4 dark:border-dark-600;
}
.group-monitor-rate {
  @apply font-mono text-3xl font-semibold tabular-nums;
}
.group-monitor-bars {
  @apply mt-4 h-12;
}
.group-monitor-trend {
  @apply min-w-0;
}
.group-monitor-trend-compact {
  @apply min-w-[4rem] flex-1;
}
.group-monitor-availability-bar {
  @apply h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-500;
}
.group-monitor-availability-fill {
  @apply block h-full rounded-full;
}
.group-monitor-availability-fill[data-status='healthy'] {
  @apply bg-emerald-500;
}
.group-monitor-availability-fill[data-status='degraded'] {
  @apply bg-amber-400;
}
.group-monitor-availability-fill[data-status='incident'] {
  @apply bg-red-400;
}
[data-state='healthy'] {
  @apply stroke-emerald-500;
}
[data-state='degraded'] {
  @apply stroke-amber-400;
}
[data-state='incident'] {
  @apply stroke-red-400;
}
[data-state='empty'] {
  @apply stroke-gray-200 dark:stroke-dark-500;
}
.group-monitor-footer {
  @apply mt-5 grid grid-cols-3 gap-3 border-t border-gray-200 pt-4 dark:border-dark-600;
}
.group-monitor-actions {
  @apply mt-auto flex min-w-0 flex-wrap items-center justify-between gap-2 pt-5 text-sm text-gray-500 dark:text-dark-300;
}
/* Short labels stay above their values when cards enter compact selection menus. */
@container (max-width: 20rem) {
  .group-monitor-card dd {
    @apply text-sm;
  }
  .group-monitor-timings > div {
    @apply p-2;
  }
  .group-monitor-footer {
    @apply grid-cols-2;
  }
  .group-monitor-status {
    @apply text-xs;
  }
}
</style>
