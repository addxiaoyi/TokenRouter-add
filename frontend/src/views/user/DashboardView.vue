<template>
  <AppLayout hide-page-heading>
    <div ref="dashboard" class="min-w-0 space-y-5 sm:space-y-6" data-testid="dashboard-root">
      <header class="flex min-w-0 flex-wrap items-center justify-between gap-3">
        <h1
          class="text-2xl font-semibold tracking-tight text-gray-950 dark:text-dark-50 sm:text-3xl"
        >
          {{ pageTitle }}
        </h1>
        <UserDashboardUsageToolbar :refreshing="refreshing" @refresh="refreshAll" />
        <UserDashboardLiveStats ref="liveStatsRef" />
      </header>
      <UserDashboardUsageChart ref="usageChartRef">
        <template #below-chart>
          <UserDashboardHeatmap ref="heatmapRef" @select-day="revealChart" />
          <UserDashboardAnnouncements />
        </template>
        <template #rail-footer>
          <UserDashboardQuickActions />
          <UserDashboardContact />
        </template>
      </UserDashboardUsageChart>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { useLocaleRefresh } from '@/composables/useLocaleRefresh'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { gsap } from 'gsap'
import { motionDuration, motionEase } from '@/utils/motion'
import { useAuthStore } from '@/stores/auth'
import { useAnnouncementStore } from '@/stores/announcements'
import { usePageMeta } from '@/composables/usePageMeta'
import AppLayout from '@/components/layout/AppLayout.vue'
import UserDashboardUsageChart from '@/components/user/dashboard/UserDashboardUsageChart.vue'
import UserDashboardUsageToolbar from '@/components/user/dashboard/UserDashboardUsageToolbar.vue'
import UserDashboardLiveStats from '@/components/user/dashboard/UserDashboardLiveStats.vue'
import { provideUsageChartState } from '@/components/user/dashboard/usageChartState'
import UserDashboardHeatmap from '@/components/user/dashboard/UserDashboardHeatmap.vue'
import UserDashboardAnnouncements from '@/components/user/dashboard/UserDashboardAnnouncements.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import UserDashboardContact from '@/components/user/dashboard/UserDashboardContact.vue'

// Account and announcement stores support the page-wide refresh while each dashboard visual
// section owns its displayed result state.
const authStore = useAuthStore()
const announcementStore = useAnnouncementStore()
const { pageTitle } = usePageMeta()

// usageState is provided once by this page so the heading toolbar and body chart share
// filter and interval selections.
const usageState = provideUsageChartState()
// Section refs expose refresh or scrolling operations; refreshing tracks the full refresh
// batch rather than any one section request.
const heatmapRef = ref<InstanceType<typeof UserDashboardHeatmap> | null>(null)
const liveStatsRef = ref<InstanceType<typeof UserDashboardLiveStats> | null>(null)
const usageChartRef = ref<InstanceType<typeof UserDashboardUsageChart> | null>(null)
const refreshing = ref(false)
const dashboard = ref<HTMLElement | null>(null)
let entrance: gsap.core.Tween | undefined

// refreshUser reloads account information so the shared heading balance updates. Errors are
// logged here and resolve normally, allowing the remaining dashboard refresh operations to
// finish independently.
const refreshUser = async () => {
  try {
    await authStore.refreshUser()
  } catch (error) {
    // Keep the dashboard refresh promise resolved after account refresh failure;
    // other sections can still complete and retain their own error reporting.
    console.error('Failed to refresh user:', error)
  }
}

// refreshAll starts account, usage, heatmap, live-statistics, and forced announcement
// refreshes together. It waits for every operation to settle before clearing the page
// refresh indicator, with each section retaining its own request-error behavior.
const refreshAll = async () => {
  refreshing.value = true
  try {
    // Each section owns its failure display. Wait for every request to settle so
    // the toolbar does not stop indicating refresh while a slower section remains busy.
    await Promise.allSettled([
      refreshUser(),
      usageState.load(),
      heatmapRef.value?.reload(),
      liveStatsRef.value?.reload(),
      announcementStore.fetchAnnouncements(true),
    ])
  } finally {
    refreshing.value = false
  }
}

useLocaleRefresh(() => Promise.all([usageState.loadFilterOptions(), usageState.load()]))

// revealChart scrolls the trend card into view after a heatmap date selection. Missing chart
// refs are ignored, and reduced-motion preference chooses immediate scrolling instead of a
// smooth transition.
const revealChart = () => {
  const card = usageChartRef.value?.chartCardRef
  if (!card) return
  const reduced =
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  card.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'center' })
}

onMounted(() => {
  void refreshUser()
  void usageState.load()
  void usageState.loadFilterOptions()

  const root = dashboard.value
  if (!root) return
  const duration = motionDuration(root, 'layout')
  if (!duration) return
  entrance = gsap.from(root.querySelectorAll('[data-dashboard-section]'), {
    y: 8,
    opacity: 0,
    stagger: 0.045,
    duration,
    ease: motionEase(root),
    clearProps: 'transform,opacity',
  })
})

onBeforeUnmount(() => entrance?.revert())
</script>
