<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Disclosure from '@/components/common/Disclosure.vue'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import ModelPriceSummary from './ModelPriceSummary.vue'
import type { ModelSearchEntry } from '@/utils/marketplaceCatalog'
import type { CatalogQuote } from '@/utils/catalogQuote'
import type { MonitoringModelStats } from '@/api/monitoring'
import { monitoringBuckets, monitoringRateStatus } from '@/utils/monitoring'

// ModelOfferCard.vue presents an indexed model with its quoted price and observed
// request success in the first scan. Compact input, output, and cache prices share
// that offer's routing identity, while capability and secondary performance
// details mount when the disclosure opens. The page displays shared group descriptions
// once above the catalog and in the selected offer's details, keeping group-wide
// notes outside each model's capability summary.
//
// The footer keeps request success beside the exact quoted group, while latency,
// cache share, and interval history stay in a disclosure to reduce card scanning
// load. Missing observations remain empty, and cache hits use the same input-token
// denominator as service monitoring. Keeping group identity beside each measure
// prevents a merged model row from implying universal performance across its
// independently priced and authorized routing offers. Summary rates and interval
// history share the server's complete observation window; observed request counts
// distinguish sparse measurements from busy routes.

// Props supplies immutable catalog and observation values; actions remain owned
// by the page so this card cannot alter routing or fetch additional private groups.
const props = defineProps<{
  entry: ModelSearchEntry // Merged model display identity.
  quote?: CatalogQuote // Original offer behind displayed prices.
  stats?: MonitoringModelStats // Exact quoted-model observations.
  monitoringState: 'guest' | 'loading' | 'failed' | 'disabled' | 'ready' // Observation read state.
  tokenUnit: 'M' | 'K' // Token display scale preference.
  windowStart?: string // Inclusive shared observation window start.
  windowEnd?: string // Exclusive observation window endpoint.
  bucketMinutes?: number // Server-declared observation interval in minutes.
}>()
const emit = defineEmits<{
  details: [id: string] // Opens original routing offers.
  copy: [id: string] // Copies the requested model identifier.
}>()
const { t } = useI18n()

// Capability facts and price metadata retain their original catalog sources;
// omitted attributes and absent measurements do not become affirmative claims.
const facts = computed(() => {
  const attributes = props.quote?.model.attributes
  const labels: string[] = []
  if (attributes?.reasoning) labels.push(t('marketplace.referenceReasoning'))
  if (attributes?.tool_call) labels.push(t('marketplace.referenceTools'))
  if (attributes?.structured_output) labels.push(t('marketplace.referenceStructured'))
  if (attributes?.context)
    labels.push(t('marketplace.referenceContext', { count: attributes.context.toLocaleString() }))
  return labels
})
const cacheRead = computed(() => {
  const pricing = props.quote?.model.pricing
  if (!pricing || props.entry.price.kind !== 'token' || props.quote?.group.routing_only)
    return undefined
  // Match the index's primary price source before reading cache prices, keeping
  // base quotes separate from context-specific intervals even inside one group.
  const hasBaseRate = [pricing.input_price_per_token, pricing.output_price_per_token].some(
    (rate) => typeof rate === 'number' && Number.isFinite(rate) && rate >= 0,
  )
  const source = hasBaseRate ? pricing : (pricing.context_intervals?.[0] ?? pricing)
  return source.cache_read_price_per_token
})
// Cache fractions become percentages, while durations convert from milliseconds
// to seconds; absence stays distinct from a measured zero in both summaries.
const cacheHit = computed(() =>
  props.stats?.cache_hit_rate == null ? '—' : `${(props.stats.cache_hit_rate * 100).toFixed(1)}%`,
)
const latency = computed(() =>
  props.stats?.avg_duration_ms == null
    ? '—'
    : `${(props.stats.avg_duration_ms / 1000).toFixed(2)}s`,
)
// Counts and missing-state labels describe the quoted model's observation scope;
// a failed read and an empty successful response have separate user-facing copy.
const requests = computed(() => (props.stats?.success ?? 0) + (props.stats?.errors ?? 0))
const windowHours = computed(() =>
  props.windowStart && props.windowEnd
    ? (Date.parse(props.windowEnd) - Date.parse(props.windowStart)) / 3600000
    : null,
)
const rateLabel = computed(() => {
  if (props.stats && requests.value && props.stats.success_rate != null)
    return `${props.stats.success_rate.toFixed(1)}%`
  if (props.monitoringState === 'loading') return t('common.loading')
  if (props.monitoringState === 'guest') return t('monitoring.signInForModels')
  if (props.monitoringState === 'failed') return t('monitoring.loadFailed')
  if (props.monitoringState === 'disabled') return t('monitoring.disabled')
  return t('monitoring.idle')
})
const buckets = computed(() => {
  if (!props.windowStart || !props.windowEnd) return []
  return monitoringBuckets(
    props.stats?.trend ?? [],
    props.windowStart,
    props.windowEnd,
    props.bucketMinutes,
  )
})

// bucketTitle labels an observed interval with local time and request-weighted success.
function bucketTitle(time: number, rate: number | null, count: number): string {
  return `${new Date(time).toLocaleString()} · ${rate == null ? t('monitoring.noSamples') : `${(rate * 100).toFixed(1)}% · ${t('monitoring.requestCount', { count })}`}`
}

// openDetails delegates model selection without changing the quoted group identity.
function openDetails(): void {
  emit('details', props.entry.id)
}

// copyID delegates copying the requested identifier to the page's clipboard owner.
function copyID(): void {
  emit('copy', props.entry.id)
}
</script>

<template>
  <article class="offer-card card card-hover" :data-model-id="entry.id">
    <div class="offer-heading">
      <span class="offer-icon" aria-hidden="true"><ModelIcon :model="entry.id" size="30px" /></span>
      <h2 class="offer-name" :title="entry.id">{{ entry.id }}</h2>
      <div class="offer-actions"
        ><button
          type="button"
          class="offer-action catalog-detail-button"
          :aria-label="`${t('marketplace.catalogDetails')} ${entry.id}`"
          @click="openDetails"
          ><span class="offer-detail-label">{{ t('marketplace.catalogDetails') }}</span
          ><Icon name="chevronRight" size="sm" /></button
        ><button
          type="button"
          class="offer-action offer-copy"
          :aria-label="`${t('common.copy')} ${entry.id}`"
          @click="copyID"
          ><Icon name="copy" size="sm" /></button
      ></div>
    </div>
    <div class="offer-pricing">
      <span class="offer-price-kind">
        <strong>{{
          entry.price.kind === 'routing_only'
            ? t('common.routingOnlyShort')
            : t(
                entry.price.kind !== 'unpriced' && entry.price.varies
                  ? 'marketplace.catalogStartingPrice'
                  : 'marketplace.catalogPrice',
              )
        }}</strong>
        <span>· {{ t(`marketplace.referenceBilling.${entry.price.kind}`) }}</span>
      </span>
      <ModelPriceSummary
        :price="entry.price"
        :token-unit="tokenUnit"
        :cache-read="cacheRead"
        inline
      />
    </div>
    <div class="offer-footer">
      <p class="offer-route">
        <span>{{ entry.brands.join(' · ') }}</span>
        <span v-if="quote"> · {{ quote.group.name }}</span>
        <span> · {{ t('marketplace.catalogOffers', { count: entry.groupCount }) }}</span>
      </p>
      <div class="offer-primary-health">
        <span>{{ t('monitoring.modelSuccessRate') }}</span>
        <strong :title="t('monitoring.statusHint')">{{ rateLabel }}</strong>
        <span v-if="requests">{{
          t('monitoring.successfulRequests', { success: stats?.success ?? 0, total: requests })
        }}</span>
      </div>
      <Disclosure
        class="offer-observation-details"
        summary-class="offer-observation-summary"
        unmount-on-hide
      >
        <template #summary>{{ t('marketplace.detailsAndPerformance') }}</template>
        <p v-if="facts.length" class="offer-description">{{ facts.join(' · ') }}</p>
        <dl class="offer-performance">
          <div>
            <dt>{{ t('marketplace.referenceModelLatency') }}</dt>
            <dd>{{ latency }}</dd>
          </div>
          <div>
            <dt>{{ t('monitoring.cacheHitRate') }}</dt>
            <dd>{{ cacheHit }}</dd>
          </div>
          <div>
            <dt>{{ t('monitoring.window') }}</dt>
            <dd>{{ windowHours ? t('monitoring.windowHours', { count: windowHours }) : '—' }}</dd>
          </div>
        </dl>
        <div v-if="buckets.length" class="offer-health-strip">
          <div
            class="offer-mini-bars"
            role="img"
            :aria-label="`${entry.id} · ${quote?.group.name ?? ''}: ${rateLabel}${windowHours ? ` · ${t('monitoring.windowHours', { count: windowHours })}` : ''}`"
          >
            <span
              v-for="(bucket, index) in buckets"
              :key="index"
              :data-state="bucket.rate == null ? 'empty' : monitoringRateStatus(bucket.rate * 100)"
              :title="bucketTitle(bucket.time, bucket.rate, bucket.requests)"
            />
          </div>
          <div v-if="windowEnd" class="offer-sample-meta">
            <span>{{ t('monitoring.windowHours', { count: windowHours }) }}</span>
            <span :title="new Date(windowEnd).toLocaleString()">{{
              t('monitoring.updated', { time: new Date(windowEnd).toLocaleTimeString() })
            }}</span>
          </div>
        </div>
      </Disclosure>
    </div>
  </article>
</template>

<style scoped>
/*
 * Feathered gallery folio sheet inherits the shared `.card` / `.card-hover` mist wash
 * and dark-mode adaptation while keeping compact inline container queries intact.
 */
.offer-card {
  @apply flex min-w-0 flex-col px-4 pb-5 pt-5;
  container-type: inline-size;
}
.offer-heading {
  @apply mb-3.5 grid min-w-0 items-center gap-2.5;
  grid-template-columns: 2.25rem minmax(0, 1fr) auto;
}
.offer-pricing {
  @apply space-y-1;
}
.offer-icon {
  @apply flex h-9 w-9 shrink-0 items-center justify-center rounded-control bg-white/75 dark:bg-white/[0.06];
}
.offer-name {
  @apply min-w-0 break-words font-mono text-base font-semibold leading-6;
  overflow-wrap: anywhere;
}
.offer-actions {
  @apply flex shrink-0 gap-1;
}
.offer-action {
  @apply inline-flex min-h-8 cursor-pointer items-center gap-1 rounded-compact border border-transparent px-2 text-xs text-gray-600 transition-colors duration-fast ease-standard hover:border-black/[0.1] hover:bg-white/75 hover:text-gray-950 dark:text-dark-200 dark:hover:border-white/[0.12] dark:hover:bg-white/[0.07] dark:hover:text-white;
}
.offer-copy {
  @apply min-w-8 justify-center px-1;
}
.offer-description {
  @apply mb-3 text-[13px] leading-5 text-gray-600 dark:text-dark-300;
}
.offer-footer {
  @apply mt-auto space-y-3 border-t border-black/[0.07] pt-3.5 dark:border-white/[0.08];
}
.offer-metadata {
  @apply flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-xs leading-5 text-gray-500 dark:text-dark-400;
}
.offer-price-kind {
  @apply inline-flex items-center gap-1;
}
.offer-price-kind strong {
  @apply font-medium text-gray-700 dark:text-dark-200;
}
.offer-route {
  @apply min-w-0 truncate text-gray-600 dark:text-dark-300;
}
.offer-performance {
  @apply grid grid-cols-3 gap-2 text-left text-xs text-gray-500 dark:text-dark-400;
}
.offer-performance dd {
  @apply mt-0.5 font-mono text-[13px] tabular-nums text-gray-900 dark:text-dark-100;
}
.offer-primary-health {
  @apply flex flex-wrap items-baseline gap-x-2 gap-y-1 text-xs text-gray-500 dark:text-dark-400;
}
.offer-primary-health strong {
  @apply font-mono text-sm tabular-nums text-gray-900 dark:text-dark-100;
}
.offer-observation-details {
  @apply border-t border-black/[0.07] pt-1 dark:border-white/[0.08];
}
.offer-observation-summary {
  @apply inline-flex min-h-9 items-center gap-1 text-xs font-medium text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white;
}
.offer-observation-details .offer-performance {
  @apply pb-2;
}
.offer-health-strip {
  @apply space-y-1.5 pt-0.5;
}
.offer-mini-bars {
  @apply flex h-3.5 w-full items-end gap-[2px];
}
.offer-mini-bars span {
  flex: 1 1 0;
  min-width: 0;
  height: 100%;
  border-radius: var(--radius-compact);
}
.offer-sample-meta {
  @apply flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 text-xs tabular-nums text-gray-500 dark:text-dark-400;
}
[data-state='healthy'] {
  @apply bg-emerald-500/85;
}
[data-state='degraded'] {
  @apply bg-amber-400/90;
}
[data-state='incident'] {
  @apply bg-red-500/90;
}
[data-state='empty'] {
  @apply bg-black/[0.08] dark:bg-white/[0.09];
}
/* Below twenty-two rem of card content, icon actions reserve model-name space.
   Their accessible labels still name the complete model and requested action. */
@container (max-width: 22rem) {
  .offer-detail-label {
    display: none;
  }
}
.offer-action:focus-visible {
  outline: 2px solid var(--tr-color-brand);
  outline-offset: 2px;
}
/* Match the shared sm breakpoint while preserving touch-sized card actions. */
@media (max-width: 639px) {
  .offer-action {
    @apply min-h-11;
  }
}
</style>
