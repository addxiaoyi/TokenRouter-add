<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import type { ModelPriceSummary } from '@/utils/marketplaceCatalog'
import { formatPriceNumber } from '@/utils/marketplacePricing'

// ModelPriceSummary.vue renders a model's comparable primary quote without hiding its unit.
// Catalog indexing selects the cheapest offer within one billing kind; varying
// quotes carry a visible starting-price label. Missing cache-read prices stay
// omitted, while explicit zero amounts remain valid free quotes.

// Props retains the indexed quote and the caller's preferred token display unit;
// changing that unit converts presentation only and never modifies billing rates.
const props = withDefaults(
  defineProps<{
    price: ModelPriceSummary // Indexed comparable quote summary.
    tokenUnit?: 'M' | 'K' // Displayed token scale preference.
    inline?: boolean // Compact comparison-row presentation.
  }>(),
  { tokenUnit: 'M' },
)
const { t } = useI18n()
const { balanceUnitName } = useBalanceDisplay()
// tokenScale converts per-token quotes to the caller's display unit without
// modifying the selected offer or its monetary values retained by the catalog.
const tokenScale = computed(() => (props.tokenUnit === 'M' ? 1000000 : 1000))

// amount scales observed quotes to the selected display unit, retaining absence explicitly.
// Only token prices use the K/M conversion. Media and request quotes keep their
// original unit and use the same localized numeric formatter as other prices.
function amount(value: number | null, scale = 1): string {
  if (value == null) return '—'
  return `${formatPriceNumber(value * scale)} ${balanceUnitName.value}`
}
</script>

<template>
  <div
    v-if="price.kind === 'routing_only'"
    class="text-sm text-gray-600 dark:text-dark-300"
    data-testid="routing-only-price"
  >
    {{ t('common.routingOnly') }}
  </div>
  <div v-else-if="inline && price.kind !== 'unpriced'" class="price-inline">
    <template v-if="price.kind === 'token'">
      <span
        >{{ t('marketplace.input') }} <strong>{{ amount(price.input, tokenScale) }}</strong
        >/1{{ tokenUnit }}</span
      >
      <span
        >{{ t('marketplace.output') }} <strong>{{ amount(price.output, tokenScale) }}</strong
        >/1{{ tokenUnit }}</span
      >
      <span v-if="price.cacheRead != null"
        >{{ t('marketplace.referenceCacheRead') }}
        <strong>{{ amount(price.cacheRead, tokenScale) }}</strong
        >/1{{ tokenUnit }}</span
      >
    </template>
    <span v-else
      ><strong>{{ amount(price.amount) }}</strong
      >{{ t(`marketplace.catalogUnit.${price.kind}`) }}</span
    >
  </div>
  <div v-else-if="price.kind === 'unpriced'" class="text-sm text-gray-600 dark:text-dark-300">{{
    t('marketplace.pricingUnavailable')
  }}</div>
  <div v-else class="space-y-2">
    <p class="text-xs text-gray-600 dark:text-dark-300"
      >{{ t(price.varies ? 'marketplace.catalogStartingPrice' : 'marketplace.catalogPrice') }} ·
      {{
        price.kind === 'token'
          ? `/${tokenUnit === 'M' ? '1M' : '1K'} tokens`
          : t(`marketplace.catalogUnit.${price.kind}`)
      }}</p
    >
    <dl v-if="price.kind === 'token'" class="grid grid-cols-2 gap-3 text-sm">
      <div
        ><dt class="text-xs text-gray-600 dark:text-dark-300">{{ t('marketplace.input') }}</dt
        ><dd class="mt-1 font-semibold tabular-nums">{{ amount(price.input, tokenScale) }}</dd></div
      >
      <div
        ><dt class="text-xs text-gray-600 dark:text-dark-300">{{ t('marketplace.output') }}</dt
        ><dd class="mt-1 font-semibold tabular-nums">{{
          amount(price.output, tokenScale)
        }}</dd></div
      >
      <div v-if="price.cacheRead != null" class="col-span-2"
        ><dt class="text-xs text-gray-600 dark:text-dark-300">{{
          t('marketplace.referenceCacheRead')
        }}</dt
        ><dd class="mt-1 font-semibold tabular-nums">{{
          amount(price.cacheRead, tokenScale)
        }}</dd></div
      >
    </dl>
    <p v-else class="text-sm font-semibold tabular-nums">{{ amount(price.amount) }}</p>
  </div>
</template>

<style scoped>
/* Compact rows keep billing amounts and their units adjacent while allowing
   long currencies and token scales to reflow inside narrow comparison cards. */
.price-inline {
  @apply flex flex-wrap items-baseline gap-x-4 gap-y-1.5 text-label leading-6 text-gray-600 dark:text-dark-300;
}
.price-inline strong {
  @apply font-serif text-[1.15rem] font-normal leading-none tracking-[-0.025em] tabular-nums text-gray-950 dark:text-white;
}
</style>
