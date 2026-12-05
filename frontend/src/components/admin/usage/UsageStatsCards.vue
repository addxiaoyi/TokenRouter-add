<template>
  <!-- Frameless staggered gallery metrics float directly over the Topography canvas. -->
  <div
    v-if="!stats && !loading"
    class="border-t border-black/[0.1] pt-4 text-sm text-gray-500 dark:border-white/[0.12] dark:text-dark-400"
    role="status"
  >
    {{ t('usage.summaryUnavailable') }}
  </div>
  <div
    v-else
    class="grid grid-cols-2 items-start gap-x-8 gap-y-8 lg:grid-cols-12 lg:gap-x-10"
    :aria-busy="!stats"
  >
    <span v-if="!stats" class="sr-only" role="status">{{ t('common.loading') }}</span>

    <div
      class="col-span-2 min-w-0 border-t border-primary-500/75 pt-4 lg:col-span-4 dark:border-primary-400/75"
    >
      <p class="text-[13px] tracking-[0.01em] text-gray-600 dark:text-dark-300">
        {{ t('usage.totalTokens') }}
      </p>
      <Skeleton v-if="!stats" :width="140" :height="44" class="my-2" />
      <p
        v-else
        class="mt-2 whitespace-nowrap font-serif text-4xl font-light leading-none tracking-[-0.045em] tabular-nums text-gray-950 lg:text-5xl dark:text-dark-50"
      >
        {{ formatTokens(stats?.total_tokens || 0) }}
      </p>
      <!-- Each detail segment stays together while wrapping is allowed between segments. -->
      <div v-if="!stats" class="mt-2 flex flex-wrap gap-x-1 gap-y-2" aria-hidden="true">
        <Skeleton v-for="detail in 3" :key="detail" :width="47" :height="12" class="shrink-0" />
      </div>
      <p
        v-else
        class="mt-2.5 flex flex-wrap items-center gap-x-1.5 text-xs text-gray-500 dark:text-dark-400"
      >
        <span class="whitespace-nowrap"
          >{{ t('usage.in') }}: {{ formatTokens(stats?.total_input_tokens || 0) }}</span
        >
        <span>/</span>
        <span class="whitespace-nowrap"
          >{{ t('usage.out') }}: {{ formatTokens(stats?.total_output_tokens || 0) }}</span
        >
        <span>/</span>
        <span
          class="group relative inline-flex cursor-help items-center gap-0.5 whitespace-nowrap"
          tabindex="0"
        >
          <span>{{ cacheLabel() }}: {{ formatTokens(stats?.total_cache_tokens || 0) }}</span>
          <Icon name="infoCircle" size="xs" class="text-gray-400" :stroke-width="2" />
          <span
            class="pointer-events-none absolute left-1/2 top-full z-30 mt-2 hidden w-56 -translate-x-1/2 rounded-surface border border-gray-200 bg-white p-3 text-left text-xs text-gray-700 shadow-lg group-hover:block group-focus:block dark:border-dark-600 dark:bg-dark-900 dark:text-dark-200"
          >
            <span class="mb-2 block font-medium text-gray-900 dark:text-white">
              {{ cacheDetailLabel() }}
            </span>
            <span class="flex items-center justify-between gap-3">
              <span>{{ t('usage.cacheCreationTokensLabel') }}</span>
              <span class="tabular-nums">
                {{ formatTokens(stats?.total_cache_creation_tokens || 0) }}
              </span>
            </span>
            <span class="mt-1 flex items-center justify-between gap-3">
              <span>{{ t('usage.cacheReadTokensLabel') }}</span>
              <span class="tabular-nums">
                {{ formatTokens(stats?.total_cache_read_tokens || 0) }}
              </span>
            </span>
          </span>
        </span>
      </p>
    </div>

    <div class="min-w-0 border-t border-black/[0.1] pt-4 lg:col-span-3 dark:border-white/[0.12]">
      <p class="text-[13px] tracking-[0.01em] text-gray-600 dark:text-dark-300">
        {{ t('usage.totalRequests') }}
      </p>
      <Skeleton v-if="!stats" :width="92" :height="32" class="my-2" />
      <p
        v-else
        class="mt-2 whitespace-nowrap font-serif text-3xl font-light leading-none tracking-[-0.04em] tabular-nums text-gray-950 dark:text-dark-50"
      >
        {{ stats?.total_requests?.toLocaleString() || '0' }}
      </p>
      <p class="mt-2 text-xs text-gray-400 dark:text-dark-400">{{ t('usage.inSelectedRange') }}</p>
    </div>

    <div class="min-w-0 border-t border-black/[0.1] pt-4 lg:col-span-3 dark:border-white/[0.12]">
      <p class="text-[13px] tracking-[0.01em] text-gray-600 dark:text-dark-300">
        {{ t('usage.totalCost') }}
      </p>
      <Skeleton v-if="!stats" :width="104" :height="32" class="my-2" />
      <p
        v-else
        class="mt-2 whitespace-nowrap font-serif text-3xl font-light leading-none tracking-[-0.04em] tabular-nums text-primary-600 dark:text-primary-400"
      >
        {{ formatBalanceAmount(stats?.total_actual_cost || 0, { fractionDigits: 4 }) }}
      </p>
      <!-- Cost segments remain unbroken so wrapping occurs between complete monetary values. -->
      <Skeleton
        v-if="!stats && showStandardCost"
        :width="96"
        :height="12"
        class="mt-2 max-w-full"
      />
      <div
        v-else-if="stats && (showStandardCost || (showProviderCost && totalProviderCost != null))"
        class="mt-2 flex flex-wrap items-center gap-x-1 text-xs text-gray-400 dark:text-dark-400"
      >
        <span
          v-if="showProviderCost && totalProviderCost != null"
          class="whitespace-nowrap text-orange-500"
          >{{ t('usage.providerCost') }}
          {{ formatUsdAmount(totalProviderCost, { fractionDigits: 4 }) }}</span
        >
        <span v-if="showProviderCost && totalProviderCost != null && showStandardCost">·</span>
        <span v-if="showStandardCost" class="whitespace-nowrap">
          {{ t('usage.standardCost') }}
          <span :class="{ 'line-through': strikeStandardCost }">{{
            formatUsdAmount(stats?.total_cost || 0, { fractionDigits: 4 })
          }}</span>
        </span>
      </div>
      <p
        v-if="showProviderCost && incompleteCostRequests > 0"
        class="mt-1 text-xs text-gray-500 dark:text-gray-400"
      >
        {{ t('usage.incompleteCosts', { count: incompleteCostRequests }) }}
      </p>
    </div>

    <div class="min-w-0 border-t border-black/[0.1] pt-4 lg:col-span-2 dark:border-white/[0.12]">
      <p class="text-[13px] tracking-[0.01em] text-gray-600 dark:text-dark-300">
        {{ t('usage.avgDuration') }}
      </p>
      <Skeleton v-if="!stats" :width="68" :height="32" class="my-2" />
      <p
        v-else
        class="mt-2 whitespace-nowrap font-serif text-3xl font-light leading-none tracking-[-0.04em] tabular-nums text-gray-950 dark:text-dark-50"
      >
        {{ formatDuration(stats?.average_duration_ms || 0) }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminUsageStatsResponse } from '@/api/admin/usage'
import Skeleton from '@/components/common/Skeleton.vue'
import type { UsageStatsResponse } from '@/api/usage.types'
import Icon from '@/components/icons/Icon.vue'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import { formatTokens } from '@/utils/format'

// UsageStatsCards.vue renders usage totals and cache details for administrator and user
// pages. Provider cost, standard cost visibility, and strike-through styling are caller
// choices, while actual charges use the configured balance formatter and provider charges
// use USD. A summary that is still being requested reserves the numeric fields
// within the cards. An unavailable initial summary displays its own status.

// props holds the summary record and caller-selected visibility rules used by the
// statistics cards.
const props = withDefaults(
  defineProps<{
    // stats holds the last successful summary, including its legitimate zero values.
    // Null leaves numeric fields pending or unavailable according to loading.
    stats: (AdminUsageStatsResponse | UsageStatsResponse) | null
    loading?: boolean // Summary request in progress.
    showProviderCost?: boolean // provider charge visibility flag
    strikeStandardCost?: boolean // standard cost strike-through flag
    showStandardCost?: boolean // standard cost visibility flag
  }>(),
  {
    showProviderCost: true,
    strikeStandardCost: false,
    showStandardCost: true,
  },
)

// Translation and currency formatters provide labels, account balance amounts, and USD
// amounts for these summary cards.
const { t } = useI18n()
const { formatBalanceAmount, formatUsdAmount } = useBalanceDisplay()

// totalProviderCost reads the optional provider charge while retaining null when the
// supplied summary has no such observation.
const totalProviderCost = computed(() => {
  const stats = props.stats as
    | (AdminUsageStatsResponse & {
        total_provider_cost?: number // optional aggregate provider charge
      })
    | null
  return stats?.total_provider_cost ?? null
})
// incompleteCostRequests identifies totals that omit some provider expense. An absent
// count retains the complete presentation used by summaries without system records.
const incompleteCostRequests = computed(() => props.stats?.incomplete_cost_requests ?? 0)
// The visibility computeds follow parent prop changes so each summary card updates its cost
// presentation reactively.
const showProviderCost = computed(() => props.showProviderCost)
const strikeStandardCost = computed(() => props.strikeStandardCost)
const showStandardCost = computed(() => props.showStandardCost)

// formatDuration renders milliseconds directly below one second and seconds above it.
// Seconds use two decimal places, while subsecond values round to integer milliseconds for
// the compact summary.
const formatDuration = (ms: number) =>
  // Keep whole milliseconds below one second and hundredths above it.
  ms < 1000 ? `${ms.toFixed(0)}ms` : `${(ms / 1000).toFixed(2)}s`

// cacheLabel returns the translated label for the combined cache token total.
const cacheLabel = () => t('usage.cacheTotal')
// cacheDetailLabel returns the translated heading for separate cache token counts.
const cacheDetailLabel = () => t('usage.cacheBreakdown')
</script>
