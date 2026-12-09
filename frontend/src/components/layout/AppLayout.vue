<template>
  <div class="ba-theme-shell" :class="shellClass">
    <!-- Skip link lets keyboard users jump directly past fixed header and sidebar chrome. -->
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-3 focus:z-tooltip focus:rounded-control focus:bg-gray-950 focus:px-4 focus:py-2 focus:text-sm focus:font-medium focus:text-gray-50 focus:shadow-lg dark:focus:bg-dark-50 dark:focus:text-dark-950"
    >
      {{ t('common.skipToContent') }}
    </a>

    <!--
      Non-home architectural topography backdrop, static on Firefox. The
      console-backdrop mask keeps the terrain to the lower viewport edge so headings,
      amounts, and tables read on a clean surface.
    -->
    <LazyVisual
      class="console-backdrop pointer-events-none fixed inset-0 overflow-hidden bg-[var(--page-bg)]"
    >
      <Topography
        :color="topographyColor"
        :line-count="12"
        :line-width="1.15"
        :major-lines="true"
        :elevation="0.88"
        :foreground="0.2"
        :scale="1.15"
        :detail="0.25"
        :tilt="34"
        :speed="0.2"
        direction="forward"
        :morph="0.16"
        :glow="0.55"
        :depth-of-field="0.3"
        :fog="0.35"
        :brightness="isDarkTheme ? 0.9 : 0.96"
        :opacity="isDarkTheme ? 0.34 : 0.28"
        :mouse-interaction="false"
        :intro="false"
        :light-mode="!isDarkTheme"
        :dpr="1"
        :max-fps="15"
        :max-cells="10000"
      />
    </LazyVisual>

    <!--
      In console mode the contextual header spans the main column while the full-height
      Codex sidebar owns brand and account controls.
    -->
    <AppHeader :console-mode="!hideSidebar" />

    <!-- Sidebar and Main Content Area -->
    <AppSidebar v-if="!hideSidebar" />

    <!-- Main content column flows directly beside the mist-dissolved sidebar with zero wrapper div. -->
    <main
      id="main-content"
      tabindex="-1"
      v-content-reveal="route.path"
      class="app-main relative z-10 flex min-w-0 flex-1 flex-col pt-[var(--header-h)] outline-none transition-[margin-left] duration-layout"
      :class="[
        columnClass,
        hideSidebar
          ? ''
          : sidebarCollapsed
            ? 'lg:ml-[var(--sidebar-w-collapsed)]'
            : 'lg:ml-[var(--sidebar-w)]',
        mainClass,
      ]"
    >
      <!-- Unified exhibition masthead anchored by a delicate bottom hairline across all console views. -->
      <header
        v-if="pageTitle && !hidePageHeading"
        class="page-heading flex flex-shrink-0 flex-wrap items-end justify-between gap-x-8 gap-y-4 border-b border-black/[0.08] pb-5 dark:border-white/[0.09]"
        :class="fitViewport ? 'mb-5' : 'mb-8 lg:mb-10'"
      >
        <div class="min-w-0 flex-1">
          <h1 class="page-title">{{ pageTitle }}</h1>
          <p v-if="pageDescription" class="page-description">{{ pageDescription }}</p>
          <!-- Optional metadata appears below the description, such as dashboard live status. -->
          <div v-if="$slots['page-heading-meta']" class="mt-3">
            <slot name="page-heading-meta" />
          </div>
        </div>
        <div v-if="$slots['page-heading-actions']" class="shrink-0">
          <slot name="page-heading-actions" />
        </div>
      </header>
      <slot />
    </main>
  </div>
</template>

<script setup lang="ts">
import { vContentReveal } from '@/directives/contentReveal'

import '@/styles/onboarding.css'
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/onboarding/useOnboardingTour'
import { usePageMeta } from '@/composables/usePageMeta'
import { useTheme } from '@/composables/useTheme'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import LazyVisual from '@/components/common/LazyVisual.vue'
import StaticTopography from '@/components/common/StaticTopography.vue'
import { FIREFOX_ENGINE } from '@/utils/visualActivity'

// AppLayout.vue allocates space for the global header, optional sidebar, page heading,
// and slotted content. Its viewport modes choose whether the shell follows document
// height or supplies a fixed height through the flex chain. Full viewport mode also
// removes main padding and locks document scrolling during the mounted component
// lifetime.
//
// The scroll lock saves the document element and body inline overflow values separately.
// Unmount restores each saved value, including an empty string, so the next page can
// resume its preceding scrolling rules. Height selection remains reactive to props,
// while document locking runs at mount and cleanup runs at unmount.

// @project-doc docs/architecture/frontend_ui_conventions.md#layout_spacing

// Topography selects lightweight Firefox artwork before the async loader runs.
// Other engines retain the existing deferred WebGL renderer and its interaction settings.
const Topography = FIREFOX_ENGINE
  ? StaticTopography
  : defineAsyncComponent(() => import('@/components/common/Topography.vue'))

// Props selects viewport sizing and the shared page heading visibility.
interface Props {
  // fullViewport fixes the workspace to the dynamic viewport and locks document
  // scrolling when mounted with this flag enabled.
  fullViewport?: boolean
  // fitViewport keeps heading and padding; true locks height at lg, while all supplies
  // viewport height at every screen size.
  fitViewport?: boolean | 'all'
  // hidePageHeading suppresses the layout heading when the slotted page supplies its own
  // title and description.
  hidePageHeading?: boolean
}

// props defaults to document-flow layout with the shared heading visible, leaving
// viewport locking as a choice for each consuming page.
const props = withDefaults(defineProps<Props>(), {
  fullViewport: false,
  fitViewport: false,
  hidePageHeading: false,
})

// Application, authentication, and route state determine sidebar spacing, page metadata,
// and which onboarding guide is selected during component setup.
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const route = useRoute()
const { isDark: isDarkTheme, themePalette } = useTheme()
// topographyColor picks muted cartographic ink tones without neon saturation.
const topographyColor = computed(() => {
  const palette = themePalette.value
  if (isDarkTheme.value) {
    if (palette === 'indigo') return '#7682a4'
    return '#827e74'
  }
  if (palette === 'indigo') return '#64748b'
  return '#87867f'
})
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
// hideSidebar reads route metadata so workspace pages can hide navigation and remove the
// corresponding main-column offset.
const hideSidebar = computed(() => route.meta.hideSidebar === true)
const fullViewport = computed(() => props.fullViewport)

// shellClass supplies an explicit height in locked modes so descendant percentage
// heights and internal scrolling can resolve through the flex chain.
const shellClass = computed(() => {
  if (fullViewport.value) return 'fixed inset-0 h-[100dvh] overflow-hidden'
  if (props.fitViewport === 'all') return 'h-[100dvh] min-h-0 overflow-hidden'
  if (props.fitViewport) return 'min-h-dvh lg:h-[100dvh] lg:min-h-0 lg:overflow-hidden'
  return 'min-h-dvh'
})
// columnClass carries the shell height into the content column, retaining document-flow
// sizing below lg when desktop-only fitting is selected.
const columnClass = computed(() => {
  if (fullViewport.value || props.fitViewport === 'all') return 'h-full min-h-0'
  if (props.fitViewport) return 'min-h-dvh lg:h-full lg:min-h-0'
  return 'min-h-dvh'
})
// mainClass lets every console page breathe across the full fluid canvas beside the
// sidebar using responsive gutters instead of a fixed max-width box, while full-viewport
// workspaces remove inner padding and sit flush beneath the header. Leave width auto so
// desktop sidebar margin-left shrinks the main column cleanly without horizontal overflow.
const mainClass = computed(() => {
  if (fullViewport.value) return 'min-h-0 px-0 pb-0'
  if (props.fitViewport === 'all') {
    return 'app-main-fit pb-4 md:pb-6 min-h-0'
  }
  if (props.fitViewport) {
    return 'app-main-fit pb-4 md:pb-6 lg:min-h-0'
  }
  return 'app-main-fluid pb-10 lg:pb-14'
})
// isAdmin selects the onboarding storage key at setup, while saved overflow values below
// belong to this mounted layout instance.
const isAdmin = computed(() => authStore.user?.role === 'admin')

// previousHtmlOverflowY and previousBodyOverflowY hold separate pre-lock inline styles.
// Null means no saved value needs restoration; an empty string remains a meaningful
// saved style.
let previousHtmlOverflowY: string | null = null
let previousBodyOverflowY: string | null = null

// lockDocumentScroll saves root scrolling styles and hides document overflow. Call it
// once at mount when fullViewport is enabled; restoration depends on the saved values,
// so repeating the call would replace them with locked styles.
function lockDocumentScroll(): void {
  if (!fullViewport.value || typeof document === 'undefined') return
  previousHtmlOverflowY = document.documentElement.style.overflowY
  previousBodyOverflowY = document.body.style.overflowY
  document.documentElement.style.overflowY = 'hidden'
  document.body.style.overflowY = 'hidden'
}

// restoreDocumentScroll restores the inline overflow values captured by mounting. Each
// saved value is cleared after restoration, including saved empty strings, so repeated
// cleanup leaves document styles untouched after the first restore.
function restoreDocumentScroll(): void {
  if (typeof document === 'undefined') return
  // Restore each saved inline value before clearing its marker so an empty string can
  // correctly return control to stylesheet rules.
  if (previousHtmlOverflowY !== null) {
    document.documentElement.style.overflowY = previousHtmlOverflowY
    previousHtmlOverflowY = null
  }
  if (previousBodyOverflowY !== null) {
    document.body.style.overflowY = previousBodyOverflowY
    previousBodyOverflowY = null
  }
}

// Onboarding setup selects the role-specific storage key and enables automatic start;
// the store receives replay callbacks after the layout has mounted.
const { replayTour, startTeamTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true,
})

// The onboarding store publishes replay actions, while page metadata supplies the title
// and description rendered above the slotted page content.
const onboardingStore = useOnboardingStore()
const { pageTitle, pageDescription } = usePageMeta()

// Mount acquires the optional document scroll lock before publishing guide callbacks;
// unmount releases the captured document styles for subsequent pages.
onMounted(() => {
  lockDocumentScroll()
  onboardingStore.setReplayCallback(replayTour)
  onboardingStore.setTeamGuideCallback(startTeamTour)
})

onBeforeUnmount(() => {
  restoreDocumentScroll()
})

defineExpose({ replayTour })
</script>

<!--
  The flex chain allocates shell height directly to app-main, then the natural-height
  heading and slotted page. Pages that fill the remaining space provide flex-1 and
  min-h-0 on their own content container.
-->
<style scoped>
/*
 * Fluid and fitted console modes add vertical breathing room below the fixed header
 * directly on app-main so no extra wrapper element is needed around <main>.
 */
.app-main-fluid {
  padding-top: calc(var(--header-h) + 1.25rem);
}

.app-main-fit {
  padding-top: calc(var(--header-h) + 0.875rem);
}

/*
 * The topography canvas spans the whole viewport, so without a mask its contour lines
 * run behind page titles and large serif amounts and lower their legibility. The mask
 * fades the terrain out above the lower third; body keeps the same --page-bg color, so
 * the transparent upper region shows no seam.
 */
.console-backdrop {
  -webkit-mask-image: linear-gradient(to top, #000 0%, rgb(0 0 0 / 0.55) 22%, transparent 56%);
  mask-image: linear-gradient(to top, #000 0%, rgb(0 0 0 / 0.55) 22%, transparent 56%);
}
</style>
