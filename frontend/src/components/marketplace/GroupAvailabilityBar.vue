<template>
  <div class="flex w-full min-w-0 items-center gap-2" :title="tooltip">
    <div
      ref="barElement"
      class="h-8 min-w-0 flex-1 overflow-hidden"
      role="img"
      :aria-label="ariaLabel"
    >
      <svg
        v-if="barWidth > 0"
        class="h-full w-full"
        :viewBox="`0 0 ${barWidth} ${STRIP_HEIGHT}`"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path
          v-for="[stroke, path] in bucketPaths"
          :key="stroke"
          :class="stroke"
          :d="path"
          :stroke-width="bucketWidth"
          stroke-linecap="round"
          fill="none"
        />
      </svg>
    </div>
    <div class="w-[96px] shrink-0 text-left">
      <div class="text-base font-semibold leading-5 text-gray-900 dark:text-white">
        {{ rateLabel }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useElementSize } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { monitoringRateStatus } from '@/utils/monitoring'
import type {
  MarketplaceGroupAvailability,
  MarketplaceGroupAvailabilityDay,
} from '@/api/marketplace.types'

// GroupAvailabilityBar.vue renders a bounded history of group request outcomes beside
// its aggregate availability rate. The summary uses the server aggregate; each visible
// bar keeps its own sample state and chronological position. Missing observations stay
// neutral, measured zero remains a failure, and absent rates remain unavailable.
//
// Long response histories can contain hundreds of buckets, so one layout element per
// sample adds avoidable work to pages with many groups. The component measures its bar
// width and groups equal-status strokes into SVG paths. Each path retains the existing
// width, gap, and color, while empty buckets keep their positions and the accessible
// summary describes the aggregate rather than treating missing history as a failure.

// Strip dimensions preserve the existing eight-pixel outer space around twenty-four-pixel
// bars, with rounded stroke ends contained inside that original visual footprint.
const STRIP_HEIGHT = 32
const BAR_HEIGHT = 24
const BAR_TOP = (STRIP_HEIGHT - BAR_HEIGHT) / 2

// props accepts the optional server aggregate; missing data still produces the
// default window and empty cells so neighboring groups retain comparable geometry.
const props = defineProps<{
  // Server aggregate and buckets; null or omission uses an empty one-day window.
  availability?: MarketplaceGroupAvailability | null
}>()

// Localized labels describe the displayed measurement window and distinguish
// empty history from a numerical rate in both visible and accessible text.
const { t } = useI18n()

// The measured content width preserves pixel-sized bars and gaps across layouts.
// useElementSize owns its resize subscription and releases it with this component.
const barElement = ref<HTMLElement | null>(null)
const { width: barWidth } = useElementSize(barElement)

// Window and bucket durations determine the target cell count; each duration is
// clamped to one or more before converting the day window into minutes.
const windowDays = computed(() => Math.max(props.availability?.window_days ?? 1, 1))
const bucketMinutes = computed(() => Math.max(props.availability?.bucket_minutes ?? 30, 1))
const targetBucketCount = computed(() =>
  Math.max(Math.ceil((windowDays.value * 24 * 60) / bucketMinutes.value), 1),
)

// normalizedBuckets keeps the newest target-sized suffix, padding missing older
// observations on the left without changing the supplied server bucket objects.
const normalizedBuckets = computed<MarketplaceGroupAvailabilityDay[]>(() => {
  const buckets = props.availability?.days ?? []
  const target = targetBucketCount.value
  if (buckets.length >= target) {
    return buckets.slice(buckets.length - target)
  }
  return [
    ...Array.from({ length: target - buckets.length }, () => ({
      date: '',
      success_count: 0,
      total_count: 0,
      availability_rate: null,
    })),
    ...buckets,
  ]
})

// Bucket gaps and widths retain the grid's density rules in measured pixels;
// each path visits the same cell centers without allocating individual boxes.
const bucketGap = computed(() => {
  const count = normalizedBuckets.value.length
  return count > 360 ? 0 : count > 180 ? 1 : 2
})
const cellWidth = computed(() =>
  Math.max(
    0,
    (barWidth.value - (normalizedBuckets.value.length - 1) * bucketGap.value) /
      normalizedBuckets.value.length,
  ),
)
const bucketWidth = computed(() => {
  const count = normalizedBuckets.value.length
  const maximum = count <= 30 ? 8 : count <= 90 ? 5 : count <= 180 ? 4 : cellWidth.value
  return Math.min(maximum, cellWidth.value)
})
const bucketPaths = computed(() => {
  const paths = new Map<string, string>()
  if (!bucketWidth.value) return []
  for (const [index, bucket] of normalizedBuckets.value.entries()) {
    const stroke = bucketStroke(bucket.availability_rate, bucket.total_count)
    const center = index * (cellWidth.value + bucketGap.value) + cellWidth.value / 2
    // Rounded stroke ends fit inside the original twenty-four-pixel bar height.
    const path = `M${center} ${BAR_TOP + bucketWidth.value / 2}V${BAR_TOP + BAR_HEIGHT - bucketWidth.value / 2}`
    paths.set(stroke, (paths.get(stroke) ?? '') + path)
  }
  return [...paths]
})

// Summary labels use the aggregate rate rather than averaging the visible cells;
// inaccessible measurements receive the translated no-data wording and window hint.
const rateLabel = computed(() => {
  const rate = props.availability?.availability_rate
  if (typeof rate !== 'number') {
    return t('marketplace.availabilityNoData')
  }
  return `${(rate * 100).toFixed(2)}%`
})

const tooltip = computed(() => {
  const availability = props.availability
  if (!availability || typeof availability.availability_rate !== 'number') {
    return t('marketplace.availabilityHintNoData', {
      days: windowDays.value,
    })
  }
  return t('marketplace.availabilityHint', {
    days: windowDays.value,
    rate: rateLabel.value,
    success: availability.success_count,
    total: availability.total_count,
  })
})

const ariaLabel = computed(
  () => `${t('marketplace.availabilityWindow', { days: windowDays.value })}: ${rateLabel.value}`,
)

// bucketStroke maps measured success rates to the shared availability color bands.
// A zero or missing request count, or a nonnumeric rate, uses the empty color.
// Populated buckets share monitoring's mixed-result and all-failed interpretation.
function bucketStroke(rate?: number | null, totalCount?: number): string {
  if (!totalCount || typeof rate !== 'number') {
    return 'stroke-gray-200 dark:stroke-dark-700'
  }
  const status = monitoringRateStatus(rate * 100)
  if (status === 'healthy') {
    return 'stroke-emerald-500'
  }
  if (status === 'degraded') {
    return 'stroke-amber-400'
  }
  return status === 'incident' ? 'stroke-rose-400' : 'stroke-gray-200 dark:stroke-dark-700'
}
</script>
