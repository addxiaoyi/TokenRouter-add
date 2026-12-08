<template>
  <div
    class="relative flex min-h-screen items-center justify-center overflow-hidden bg-[var(--page-bg)] px-6 py-16"
  >
    <div v-content-reveal="motionRoute?.path" class="relative z-10 w-full max-w-lg text-center">
      <!-- Sculptural serif 404 paired with a broken orbital route line echoes the gateway motif. -->
      <div class="relative mx-auto mb-8 flex flex-col items-center justify-center">
        <span
          aria-hidden="true"
          class="select-none font-serif text-[clamp(6.5rem,18vw,11rem)] font-light leading-none tracking-[-0.05em] text-gray-950/[0.08] dark:text-white/[0.09]"
        >
          404
        </span>
        <svg
          viewBox="0 0 280 48"
          class="pointer-events-none -mt-10 h-12 w-72 text-gray-900 dark:text-dark-100"
          aria-hidden="true"
        >
          <path
            d="M 12 24 C 54 12, 92 14, 118 22"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.28"
            stroke-width="1.2"
            stroke-linecap="round"
          />
          <path
            d="M 162 26 C 188 34, 226 36, 268 24"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.28"
            stroke-width="1.2"
            stroke-dasharray="3 5"
            stroke-linecap="round"
          />
          <circle cx="118" cy="22" r="3" class="fill-primary-600 dark:fill-primary-400" />
          <circle
            cx="162"
            cy="26"
            r="3"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.45"
            stroke-width="1.2"
          />
        </svg>
      </div>

      <div class="mb-9">
        <h1 class="page-title mb-3">
          {{ t('errors.pageNotFound') }}
        </h1>
        <p class="mx-auto max-w-[40ch] text-sm leading-relaxed text-gray-600 dark:text-dark-300">
          {{ t('notFoundPage.description') }}
        </p>
      </div>

      <div class="flex flex-col justify-center gap-3 sm:flex-row">
        <button type="button" class="btn btn-secondary" @click="goBack">
          <Icon name="arrowLeft" size="sm" class="mr-2" />
          {{ t('notFoundPage.back') }}
        </button>
        <router-link to="/dashboard" class="btn btn-primary">
          <Icon name="home" size="sm" class="mr-2" />
          {{ t('notFoundPage.dashboard') }}
        </router-link>
      </div>

      <p class="mt-10 text-label text-gray-500 dark:text-dark-400">
        {{ t('notFoundPage.help') }}
        <router-link to="/support" class="text-link">
          {{ t('notFoundPage.support') }}
        </router-link>
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { vContentReveal } from '@/directives/contentReveal'
import { useRoute as useMotionRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'

// NotFoundView.vue renders the missing-page message with a broken orbital route graphic
// over the page canvas. Unmatched routes offer browser-history navigation, a dashboard
// link, and a support link while reusing the shared route-driven reveal animation.

// Route state supplies the content-reveal trigger, while translation and router
// services provide the missing-page labels and browser-history action for this view.
const motionRoute = useMotionRoute()
const { t } = useI18n()
const router = useRouter()

// goBack requests the previous browser-history entry through the active router.
function goBack(): void {
  router.back()
}
</script>
