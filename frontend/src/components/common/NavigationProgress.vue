<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { gsap } from 'gsap'
import { useI18n } from 'vue-i18n'
import { useNavigationLoadingState } from '@/composables/useNavigationLoading'
import { motionDuration, motionEase } from '@/utils/motion'

/**
 * NavigationProgress.vue renders navigation loading state as an indeterminate progress
 * line with GSAP-driven advancement and completion. The shared controller owns request
 * identity; completion captures that identifier before playback so an older effect
 * cannot hide a newer navigation. The visible line reaches full width as it fades.
 *
 * Each navigation owns its animation context and restores its inline styles on removal.
 * Phase changes continue from the displayed width so completion avoids a full-width jump.
 * Reduced motion displays a static loading line and completes immediately; hidden
 * documents use the same completion path. Unmount and navigation replacement cancel
 * owned work, while the controller still decides whether a completion identifier is
 * current and whether route loading has actually ended.
 */

/**
 * The i18n translator resolves this component's message keys using the current
 * application locale and its configured translation catalog.
 */
const { t } = useI18n()
/**
 * The shared navigation state controls visibility, progress phase, and identity; this
 * component reports completion for the rendered identifier.
 */
const { isLoading, isNavigating, navigationId, finishNavigation } = useNavigationLoadingState()

// ProgressEffect retains the saved styles and current playback for one navigation line.
interface ProgressEffect {
  element: HTMLElement // Navigation line DOM identity.
  context: gsap.Context // Original inline style ownership.
  tween?: gsap.core.Tween // Current advancement or completion tween.
}

// The bar ref follows keyed navigation DOM. Its effect owns inline styles, and
// the media listener switches between advancing feedback and immediate completion.
const bar = ref<HTMLElement | null>(null)
const media = window.matchMedia('(prefers-reduced-motion: reduce)')
const ADVANCE_SECONDS = 8
let progress: ProgressEffect | undefined

// renderProgress displays the current navigation phase and cancels prior playback.
// Completion captures the rendered navigation identity before starting its tween;
// the shared controller rejects it if another navigation starts meanwhile.
//
// Loading feedback stays indeterminate below full width. Motion suppression uses a
// static line while loading and immediately finishes a completed navigation, retaining
// the controller's distinction between route resolution and decorative feedback.
function renderProgress() {
  const element = bar.value
  if (progress?.element !== element) {
    progress?.context.revert()
    progress = undefined
  }
  if (!element) return
  const id = navigationId.value
  const duration = motionDuration(element, 'fast')
  const effect: ProgressEffect = progress ?? { element, context: gsap.context(() => {}) }
  const advancing = progress?.tween !== undefined
  progress = effect
  effect.tween?.kill()
  if (!isNavigating.value && !duration) {
    finishNavigation(id)
    return
  }
  effect.context.add(() => {
    if (isNavigating.value) {
      if (!duration) gsap.set(element, { scaleX: 0.35 })
      else {
        if (!advancing) gsap.set(element, { scaleX: 0.08 })
        effect.tween = gsap.to(element, {
          scaleX: 0.9,
          duration: ADVANCE_SECONDS,
          ease: motionEase(element),
        })
      }
      return
    }
    effect.tween = gsap.to(element, {
      scaleX: 1,
      opacity: 0,
      duration,
      ease: motionEase(element),
      onComplete: () => finishNavigation(id),
    })
  })
}

watch([bar, isNavigating, navigationId], renderProgress, { flush: 'post' })
onMounted(() => {
  media.addEventListener('change', renderProgress)
  document.addEventListener('visibilitychange', renderProgress)
})
onBeforeUnmount(() => {
  progress?.context.revert()
  media.removeEventListener('change', renderProgress)
  document.removeEventListener('visibilitychange', renderProgress)
})
</script>

<template>
  <div
    v-if="isLoading"
    :key="navigationId"
    class="navigation-progress"
    :class="{ 'is-complete': !isNavigating }"
    role="progressbar"
    :aria-label="t('common.loading')"
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div ref="bar" class="navigation-progress-bar" :data-navigation-id="navigationId" />
  </div>
</template>

<style scoped>
.navigation-progress {
  position: fixed;
  inset: 0 0 auto;
  height: 2px;
  z-index: var(--z-toast);
  overflow: hidden;
  pointer-events: none;
}

.navigation-progress-bar {
  height: 100%;
  background: theme('colors.primary.500');
  transform-origin: left;
}
</style>
