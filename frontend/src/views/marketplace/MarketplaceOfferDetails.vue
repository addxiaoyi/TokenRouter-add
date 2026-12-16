<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import GroupMonitorCard from '@/components/common/GroupMonitorCard.vue'
import ModelAttributeDetails from '@/components/marketplace/ModelAttributeDetails.vue'
import ModelCapabilityTags from '@/components/marketplace/ModelCapabilityTags.vue'
import ModelPriceSummary from '@/components/marketplace/ModelPriceSummary.vue'
import ModelPricingPanel from '@/components/marketplace/ModelPricingPanel.vue'
import type { MonitoringSnapshot } from '@/api/monitoring'
import { getMarketplaceOffer } from '@/api/marketplace'
import type { MarketplaceModel } from '@/api/marketplace.types'
import type { MarketplaceOffer } from '@/composables/useMarketplaceCatalog'
import { useModelMonitoring } from '@/composables/useModelMonitoring'
import { useClipboard } from '@/composables/useClipboard'
import { useAuthStore } from '@/stores/auth'
import { modelPriceSummary } from '@/utils/marketplaceCatalog'

// MarketplaceOfferDetails.vue renders one authorized model offer and its pricing,
// capabilities, and observations. The catalog loads this panel only inside an
// open dialog, keeping detailed price controls outside its initial dependency
// graph. The page owns the selected routing offer; the panel publishes group
// choices and derives every displayed price from that original offer. A routing-only
// offer retains its provider choices while reporting landed-group billing instead of
// displaying reference amounts that the entry group does not charge.
//
// Model observations belong to this mounted panel and track the selected group
// and model together. Closing the dialog unmounts the reader and releases its
// timer and pending request. Group summaries reuse the page's snapshot, retaining
// its window instead of fetching a second, potentially different group summary.
// Protocol ranges follow the same selection but load independently. Only the
// capability panel consumes the detailed record, so a late or failed request
// cannot change the price displayed for the quote that opened the dialog.

// props retains the catalog's authorized offer identities and shared group window;
// only the selected model's measurement scope is owned by this lazy panel.
const props = defineProps<{
  offer: MarketplaceOffer // Currently selected original offer.
  offers: MarketplaceOffer[] // Authorized alternative routing offers.
  snapshot: MonitoringSnapshot | null // Shared group observation window.
  tokenUnit: 'M' | 'K' // Selected token display scale.
}>()
const emit = defineEmits<{
  choose: [id: number] // Changes the selected routing group.
}>()
const { t } = useI18n()
const auth = useAuthStore()
const { copyToClipboard } = useClipboard()

// The mounted dialog owns one detail request. The summary stays readable during
// loading and on failure, with an explicit retry for the current selection.
const protocolModel = shallowRef<MarketplaceModel>()
const protocolState = ref<'loading' | 'ready' | 'failed' | 'missing'>('ready')
const protocolRetry = ref(0)

// A new catalog may reuse the same IDs after an account or language change.
// Watch the offer reference too, and retire the previous request before publishing
// any replacement. The signal also guards clients that resolve after cancellation.
watch(
  [() => props.offer, () => auth.user?.id, () => auth.isAuthenticated, protocolRetry],
  async ([offer, , authenticated], _, onCleanup) => {
    protocolModel.value = undefined
    if (offer.model.protocol_attributes || !offer.model.protocols?.length) {
      protocolState.value = 'ready'
      return
    }
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    protocolState.value = 'loading'
    try {
      const model = await getMarketplaceOffer(
        offer.group.id,
        offer.model.id,
        authenticated,
        controller.signal,
      )
      if (controller.signal.aborted) return
      protocolModel.value = model
      protocolState.value = model ? 'ready' : 'missing'
    } catch {
      // Changing offers cancels the old read; only the active request may show a retry.
      if (!controller.signal.aborted) protocolState.value = 'failed'
    }
  },
  { immediate: true },
)

// The selected offer defines both pricing and model-level observations; group
// statistics retain their separate group scope and existing shared window.
const selectedQuote = computed(() =>
  props.offer.group.routing_only
    ? { kind: 'routing_only' as const }
    : modelPriceSummary(props.offer.model.pricing),
)
const groupStats = computed(() =>
  props.snapshot?.groups.find((group) => group.id === props.offer.group.id),
)
const detailOffers = computed(() => [
  { group_id: props.offer.group.id, model: props.offer.model.id },
])
const detailMonitoring = useModelMonitoring(detailOffers)
const detailStats = computed(() => detailMonitoring.snapshot.value?.models[0])
const detailMessage = computed(() => {
  switch (detailMonitoring.state.value) {
    case 'guest':
      return t('monitoring.signInForModels')
    case 'loading':
      return t('common.loading')
    case 'failed':
      return t('monitoring.refreshFailed')
    case 'disabled':
      return t('monitoring.disabled')
    default:
      return detailStats.value ? '' : t('monitoring.noSamples')
  }
})
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center gap-3">
      <code class="min-w-0 break-all text-sm">{{ offer.model.id }}</code>
      <button type="button" class="btn btn-secondary" @click="copyToClipboard(offer.model.id)">
        {{ t('common.copy') }}
      </button>
      <ModelAttributeDetails :model="protocolModel ?? offer.model" />
      <span v-if="protocolState === 'loading'" role="status" class="text-sm">
        {{ t('common.loading') }}
      </span>
      <span v-else-if="protocolState === 'missing'" role="status" class="text-sm">
        {{ t('marketplace.offerUnavailable') }}
      </span>
      <div
        v-else-if="protocolState === 'failed'"
        role="alert"
        class="flex items-center gap-2 text-sm"
      >
        {{ t('marketplace.protocolLoadFailed') }}
        <button type="button" class="btn btn-secondary" @click="protocolRetry++">
          {{ t('common.retry') }}
        </button>
      </div>
    </div>
    <ModelCapabilityTags :model="offer.model" />
    <label for="catalog-offer" class="input-label">{{ t('marketplace.filterGroup') }}</label>
    <Select
      id="catalog-offer"
      :model-value="offer.group.id"
      :options="offers.map((entry) => ({ value: entry.group.id, label: entry.group.name }))"
      :aria-label="t('marketplace.filterGroup')"
      @update:model-value="emit('choose', Number($event))"
    />
    <section
      class="space-y-4 rounded-surface border border-gray-200 p-4 dark:border-dark-600"
      aria-labelledby="catalog-model-performance"
      :aria-busy="detailMonitoring.loading.value"
    >
      <div class="flex flex-wrap items-end justify-between gap-2">
        <div class="min-w-0 space-y-2">
          <h3 id="catalog-model-performance" class="text-sm font-medium">
            {{ t('monitoring.modelPerformance') }}
          </h3>
          <p class="break-all text-sm text-gray-500 dark:text-dark-300">
            {{ offer.group.name }} · {{ offer.model.id }}
          </p>
        </div>
        <button
          v-if="auth.isAuthenticated"
          type="button"
          class="btn btn-secondary"
          :disabled="detailMonitoring.loading.value"
          @click="detailMonitoring.refresh"
        >
          {{ t(detailMonitoring.failed.value ? 'common.retry' : 'common.refresh') }}
        </button>
      </div>
      <p
        v-if="detailMessage"
        class="text-sm text-gray-500 dark:text-dark-300"
        :role="detailMonitoring.failed.value ? 'alert' : 'status'"
      >
        {{ detailMessage }}
      </p>
      <!-- Timings convert milliseconds to seconds and cache fractions become
           percentages; missing measurements retain their explicit empty labels. -->
      <dl v-if="detailStats" class="grid grid-cols-2 gap-4 text-sm sm:grid-cols-3">
        <div>
          <dt class="text-gray-500 dark:text-dark-300">{{ t('monitoring.modelSuccessRate') }}</dt>
          <dd class="mt-2 font-mono tabular-nums">
            {{
              detailStats.success_rate == null
                ? t('monitoring.idle')
                : `${detailStats.success_rate.toFixed(1)}%`
            }}
          </dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-dark-300">{{ t('monitoring.requests') }}</dt>
          <dd class="mt-2 font-mono tabular-nums">
            {{ (detailStats.success + detailStats.errors).toLocaleString() }}
          </dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-dark-300">{{ t('monitoring.latency') }}</dt>
          <dd class="mt-2 font-mono tabular-nums">
            {{
              detailStats.avg_duration_ms == null
                ? '—'
                : `${(detailStats.avg_duration_ms / 1000).toFixed(2)}s`
            }}
          </dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-dark-300">{{ t('monitoring.ttft') }}</dt>
          <dd class="mt-2 font-mono tabular-nums">
            {{
              detailStats.avg_ttft_ms == null
                ? '—'
                : `${(detailStats.avg_ttft_ms / 1000).toFixed(2)}s`
            }}
          </dd>
        </div>
        <div :title="t('monitoring.tpsHint')">
          <dt class="text-gray-500 dark:text-dark-300">TPS</dt>
          <dd class="mt-2 font-mono tabular-nums">
            {{ detailStats.avg_tps == null ? '—' : `${detailStats.avg_tps.toFixed(1)} t/s` }}
          </dd>
        </div>
        <div :title="t('monitoring.cacheHitRateHint')">
          <dt class="text-gray-500 dark:text-dark-300">{{ t('monitoring.cacheHitRate') }}</dt>
          <dd class="mt-2 font-mono tabular-nums">
            {{
              detailStats.cache_hit_rate == null
                ? t('monitoring.noCacheSamples')
                : `${(detailStats.cache_hit_rate * 100).toFixed(1)}%`
            }}
          </dd>
        </div>
      </dl>
      <p
        v-if="detailStats && detailMonitoring.snapshot.value"
        class="text-xs text-gray-500 dark:text-dark-300"
      >
        {{ new Date(detailMonitoring.snapshot.value.start).toLocaleString() }}
        · {{ new Date(detailMonitoring.snapshot.value.end).toLocaleString() }}
      </p>
    </section>
    <h3 class="text-sm font-medium">{{ t('monitoring.groupSummary') }}</h3>
    <GroupMonitorCard
      :name="offer.group.name"
      :description="offer.group.description"
      :multiplier="
        offer.group.routing_only || offer.group.hide_rate_multiplier
          ? null
          : offer.group.rate_multiplier
      "
      :routing-only="offer.group.routing_only"
      :reference-multiplier="
        offer.group.hide_max_discount ? null : offer.group.official_price_ratio
      "
      :stats="groupStats"
      :window-end="snapshot?.end"
      :window-start="snapshot?.start"
      :bucket-minutes="snapshot?.bucket_minutes"
    />
    <ModelPriceSummary :price="selectedQuote" :token-unit="tokenUnit" />
    <ModelPricingPanel
      v-if="!offer.group.routing_only"
      :key="offer.group.id"
      :model="offer.model"
    />
  </div>
</template>
