<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import GroupMonitorCard from '@/components/common/GroupMonitorCard.vue'
import GroupAvailabilityBar from '@/components/marketplace/GroupAvailabilityBar.vue'
import type { MarketplaceGroup } from '@/api/marketplace.types'
import type { MonitoringSnapshot } from '@/api/monitoring'

// MarketplaceGroupPicker.vue renders searchable routing comparisons inside the
// catalog's dialog. Its monitoring cards and probe history load only when that
// dialog opens. The page retains search and selection state, while this panel
// displays the same authorized groups and shared observation window. Routing-only
// groups report landed-group billing instead of a reference multiplier.

// props supplies permission-filtered choices and the existing group snapshot;
// the picker emits browsing actions while the page owns reads and selection.
const props = defineProps<{
  groups: MarketplaceGroup[] // Search-filtered authorized routing groups.
  selectedGroup: number | 'all' // Current catalog group filter.
  search: string // Parent-retained group search text.
  snapshot: MonitoringSnapshot | null // Shared group observation window.
  failed: boolean // Failed group observation read.
  authenticated: boolean // Whether private observations are available.
}>()
const emit = defineEmits<{
  'update:search': [query: string] // Updates retained search text.
  choose: [id: number | 'all'] // Applies catalog group filtering.
  refresh: [] // Retries shared group observations.
}>()
const { t } = useI18n()

// byID indexes the shared snapshot without creating another monitoring request
// or assigning another group's observations to an unmeasured catalog choice.
const byID = computed(() => new Map(props.snapshot?.groups.map((group) => [group.id, group])))
</script>

<template>
  <label class="sr-only" for="marketplace-group-picker-search">{{
    t('marketplace.searchGroups')
  }}</label>
  <input
    id="marketplace-group-picker-search"
    :value="search"
    class="input mb-4 text-base"
    :placeholder="t('marketplace.searchGroups')"
    @input="emit('update:search', ($event.target as HTMLInputElement).value)"
  />
  <div
    v-if="failed"
    class="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-control border border-red-200 bg-red-50/70 px-4 py-3 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-950/30 dark:text-red-400"
    role="alert"
  >
    <span>{{ t('monitoring.refreshFailed') }}</span>
    <button type="button" class="btn btn-secondary" @click="emit('refresh')">
      {{ t('common.retry') }}
    </button>
  </div>
  <button type="button" class="btn btn-secondary mb-4 w-full" @click="emit('choose', 'all')">
    {{ t('marketplace.allGroups') }}
  </button>
  <div class="catalog-group-grid grid grid-cols-1 gap-4 sm:grid-cols-2">
    <button
      v-for="group in groups"
      :key="group.id"
      type="button"
      class="min-w-0 rounded-surface text-left"
      @click="emit('choose', group.id)"
    >
      <GroupMonitorCard
        :name="group.name"
        :description="group.description"
        :multiplier="
          group.routing_only || group.hide_rate_multiplier ? null : group.rate_multiplier
        "
        :routing-only="group.routing_only"
        :reference-multiplier="group.hide_max_discount ? null : group.official_price_ratio"
        :model-count="group.model_count"
        :stats="byID.get(group.id)"
        :window-end="snapshot?.end"
        :window-start="snapshot?.start"
        :bucket-minutes="snapshot?.bucket_minutes"
        :selected="selectedGroup === group.id"
      />
      <GroupAvailabilityBar
        v-if="!authenticated && group.availability"
        :availability="group.availability"
        class="mt-2"
      />
    </button>
  </div>
  <p v-if="!groups.length" class="py-8 text-center text-sm text-gray-500 dark:text-dark-300">
    {{ t('marketplace.noMatchingGroups') }}
  </p>
</template>
