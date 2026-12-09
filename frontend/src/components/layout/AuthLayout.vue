<template>
  <div class="ba-theme-shell relative min-h-dvh text-gray-900 dark:text-dark-50">
    <!-- Non-home architectural topography backdrop masked to the lower viewport so auth forms stay crisp. -->
    <LazyVisual
      class="auth-backdrop pointer-events-none fixed inset-0 overflow-hidden bg-[var(--page-bg)]"
    >
      <Topography
        :color="topographyColor"
        :line-count="18"
        :line-width="1.05"
        :major-lines="true"
        :elevation="0.85"
        :foreground="0.18"
        :scale="1.15"
        :detail="0.3"
        :tilt="34"
        :speed="0.25"
        direction="forward"
        :morph="0.2"
        :glow="0.6"
        :depth-of-field="0.4"
        :fog="0.4"
        :brightness="isDark ? 0.85 : 0.95"
        :opacity="isDark ? 0.36 : 0.32"
        :mouse-interaction="true"
        hover-effect="lift"
        :mouse-radius="1.2"
        :mouse-strength="0.85"
        :trail="0.45"
        :parallax="0.65"
        click-effect="pulse"
        :intro="false"
        :light-mode="!isDark"
        :dpr="1"
        :max-fps="30"
        :max-cells="42000"
      />
    </LazyVisual>

    <!--
      Borderless floating header over the architectural stage. Once the page scrolls (the
      stacked mobile form), the scrolled state restores a frosted surface so controls stay legible.
    -->
    <header
      class="site-header site-header-hero fixed inset-x-0 top-0 z-header"
      :class="{ 'site-header-scrolled': isHeaderScrolled }"
    >
      <div class="flex h-[var(--header-h)] items-center justify-between px-6 lg:px-10">
        <router-link
          to="/home"
          class="inline-flex items-center gap-2.5 text-lg font-semibold tracking-[-0.025em] text-gray-950 transition-colors hover:opacity-80 dark:text-white"
          :class="{ 'lg:text-white': !isHeaderScrolled }"
        >
          <span
            class="flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-control border border-white/80 bg-white/85 p-0.5 shadow-sm lg:border-white/25 lg:bg-white/15 lg:backdrop-blur-md dark:border-white/[0.14] dark:bg-white/[0.08]"
          >
            <img
              :src="siteLogo || '/logo.svg'"
              :alt="siteName"
              class="h-full w-full object-contain"
            />
          </span>
          <span>{{ siteName }}</span>
        </router-link>

        <div class="flex items-center gap-2">
          <LocaleSwitcher variant="text" />
          <button
            type="button"
            data-testid="auth-theme-toggle"
            class="header-status-icon-button"
            :aria-label="isDark ? t('nav.lightMode') : t('nav.darkMode')"
            :title="isDark ? t('nav.lightMode') : t('nav.darkMode')"
            @click="toggleTheme"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="md" />
          </button>
        </div>
      </div>
    </header>

    <!--
      Full-bleed split canvas starting at y = 0: edge-to-edge orbital monolith artwork on
      the left, frameless sunlit form workspace on the right with zero dividing seam.
    -->
    <div v-content-reveal="motionRoute?.path" class="relative z-10 grid min-h-dvh lg:grid-cols-12">
      <!-- Left 7 columns: edge-to-edge orbital monolith and planetary horizon artwork. -->
      <section
        class="relative hidden flex-col justify-end overflow-hidden bg-gray-950 p-12 lg:col-span-7 lg:flex xl:p-16"
      >
        <img
          :src="heroDitherArt"
          alt=""
          decoding="async"
          fetchpriority="high"
          class="pointer-events-none absolute inset-0 h-full w-full object-cover object-center"
          aria-hidden="true"
        />
        <!-- Directional edge veil protects header brand contrast at top and monumental headline at bottom. -->
        <div
          class="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/80 via-black/20 to-black/35"
          aria-hidden="true"
        ></div>

        <div class="relative z-10 max-w-xl pb-2">
          <h1
            class="text-balance text-4xl font-light leading-[1.06] tracking-[-0.04em] text-white xl:text-[3.35rem]"
          >
            {{ t('auth.heroTitle') }}
          </h1>
          <p
            class="mt-4 max-w-[44ch] text-pretty text-sm leading-relaxed text-white/75 sm:text-base"
          >
            {{ siteSubtitle }}
          </p>
        </div>
      </section>

      <!-- Right 5 columns: frameless sunlit form workspace floating directly over the canvas. -->
      <section
        class="flex flex-col justify-between px-6 pb-10 pt-[calc(var(--header-h)+1.5rem)] sm:px-10 lg:col-span-5 lg:px-14 lg:pb-12"
      >
        <!-- Compact mobile orbital horizon band preserves the day-night threshold without pushing the form offscreen. -->
        <div
          aria-hidden="true"
          class="relative -mx-6 -mt-6 mb-7 h-28 overflow-hidden bg-gray-950 sm:-mx-10 lg:hidden"
        >
          <img
            :src="heroDitherArt"
            alt=""
            decoding="async"
            class="h-full w-full object-cover object-center opacity-85"
          />
          <div
            class="absolute inset-0 bg-gradient-to-b from-black/40 via-transparent to-[var(--page-bg)]"
          />
        </div>
        <div class="mx-auto my-auto w-full max-w-[420px]">
          <slot />

          <div class="mt-9 space-y-3 border-t border-black/[0.08] pt-5 dark:border-white/[0.09]">
            <div class="text-left text-sm">
              <slot name="footer" />
            </div>
            <div class="text-left text-label text-gray-900/60 dark:text-dark-50/60">
              &copy; {{ currentYear }} {{ siteName }}. {{ t('common.rightsReserved') }}
            </div>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { vContentReveal } from '@/directives/contentReveal'
import { useRoute as useMotionRoute } from 'vue-router'
import { computed, defineAsyncComponent, onMounted } from 'vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import LazyVisual from '@/components/common/LazyVisual.vue'
import StaticTopography from '@/components/common/StaticTopography.vue'
import { FIREFOX_ENGINE } from '@/utils/visualActivity'
import heroDitherArt from '@/assets/hero-dither-art.jpg'
import { useTheme } from '@/composables/useTheme'
import { useScrollAtmosphere } from '@/composables/useScrollAtmosphere'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'

// AuthLayout.vue frames authentication forms with site branding, a minimal top bar,
// a background, and footer slots. Public settings supply the site name and sanitized
// logo. The localized heading keeps authentication copy concise, the supporting line
// honors the admin site_subtitle override, and mounting
// requests current branding so custom settings replace defaults when available.

// Topography selects lightweight Firefox artwork before the async loader runs.
// Other engines retain the existing deferred WebGL renderer and its interaction settings.
const Topography = FIREFOX_ENGINE
  ? StaticTopography
  : defineAsyncComponent(() => import('@/components/common/Topography.vue'))

// t supplies authentication layout translations using the installed application locale;
// form content and footer links arrive through the component slots.
const { t } = useI18n()

// motionRoute supplies the path used to reveal authentication content again when
// navigation changes between pages that share this layout.
const motionRoute = useMotionRoute()

// appStore supplies cached public branding and its loading status, while useTheme
// powers the floating header theme toggle on public auth pages.
const appStore = useAppStore()
const { isDark, themePalette, toggleTheme } = useTheme()

// topographyColor picks muted cartographic ink tones without neon saturation.
const topographyColor = computed(() => {
  const palette = themePalette.value
  if (isDark.value) {
    if (palette === 'indigo') return '#7682a4'
    return '#827e74'
  }
  if (palette === 'indigo') return '#64748b'
  return '#87867f'
})

// Branding values use configured public settings, while the logo passes URL sanitization
// before the shared authentication header displays it.
const siteName = computed(() => appStore.siteName || 'TokenRouter')
const siteLogo = computed(() =>
  sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }),
)

// siteSubtitle honors an admin-configured site_subtitle override, matching HomeView, and
// falls back to the localized hero description when no override is enabled.
const siteSubtitle = computed(() =>
  appStore.cachedPublicSettings?.site_text_overrides?.includes('site_subtitle')
    ? appStore.cachedPublicSettings.site_subtitle || ''
    : t('home.heroDescription'),
)

// isHeaderScrolled switches the transparent hero header to its frosted scrolled state
// once the document scrolls past a small threshold; parallax is disabled because only
// the shared scroll depth is read.
const { scrollY } = useScrollAtmosphere({ parallaxFactor: 0 })
const isHeaderScrolled = computed(() => scrollY.value > 8)

// currentYear evaluates the local calendar year when the computed value is first read
// for the copyright line; it has no reactive clock source.
const currentYear = computed(() => new Date().getFullYear())

// Request public settings on mount so the branding block can become visible after the
// store completes its configured loading process.
onMounted(() => {
  appStore.fetchPublicSettings()
})
</script>

<style scoped>
/*
 * Mask the topography backdrop to the lower viewport so authentication inputs and
 * headings sit on clean parchment without contour lines crossing form labels.
 */
.auth-backdrop {
  -webkit-mask-image: linear-gradient(to top, #000 0%, rgb(0 0 0 / 0.5) 22%, transparent 56%);
  mask-image: linear-gradient(to top, #000 0%, rgb(0 0 0 / 0.5) 22%, transparent 56%);
}
</style>
