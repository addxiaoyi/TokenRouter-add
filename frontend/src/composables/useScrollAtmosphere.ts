import { computed, onBeforeUnmount, onMounted, readonly, ref } from 'vue'

// useScrollAtmosphere.ts shares one document scroll source across every mounted consumer.
// The first consumer attaches passive scroll and resize listeners plus the reduced-motion
// media listener, and the last consumer detaches them. Burst events coalesce into a
// single requestAnimationFrame measurement, so a page whose header, hero, and auth shell
// all read scroll depth still performs one layout read per frame.
//
// Each consumer derives its own bounded parallax offset from the shared scroll depth.
// Reduced-motion preference forces parallax to zero while keeping the non-spatial
// progress ratio and raw scroll depth available for thin reading-progress indicators
// and header elevation states.

// UseScrollAtmosphereOptions configures optional parallax displacement scaling and clamping.
export interface UseScrollAtmosphereOptions {
  parallaxFactor?: number // Multiplier applied to scrollY for background layer shift
  maxParallaxPx?: number // Maximum vertical parallax travel in pixels
}

// DEFAULT_PARALLAX_FACTOR and DEFAULT_MAX_PARALLAX_PX bound background artwork drift so
// full-bleed hero plates preserve their feathered framing across tall viewports.
const DEFAULT_PARALLAX_FACTOR = 0.12
const DEFAULT_MAX_PARALLAX_PX = 72

// Shared reactive measurements written by the single frame loop and read by consumers.
const sharedScrollY = ref(0)
const sharedScrollProgress = ref(0)
const sharedReducedMotion = ref(false)

// Listener bookkeeping: consumerCount gates attach and detach, rafId marks a queued
// measurement, and motionQuery holds the reduced-motion media query while attached.
let consumerCount = 0
let rafId = 0
let motionQuery: MediaQueryList | null = null

// measure reads current document geometry once and publishes scroll depth, normalized
// progress, and the reduced-motion preference for all consumers.
function measure(): void {
  rafId = 0
  if (typeof window === 'undefined' || typeof document === 'undefined') return

  const scrollY = Math.max(0, window.scrollY || 0)
  const maxScroll = Math.max(0, document.documentElement.scrollHeight - window.innerHeight)
  sharedScrollY.value = scrollY
  sharedScrollProgress.value = maxScroll > 0 ? Math.min(1, scrollY / maxScroll) : 0
  sharedReducedMotion.value = Boolean(motionQuery?.matches)
}

// schedule queues one animation frame when no measurement is already pending, preventing
// redundant scroll-event measurements within the same browser frame.
function schedule(): void {
  if (rafId || typeof window === 'undefined') return
  rafId = window.requestAnimationFrame(measure)
}

// attach registers the shared listeners and takes an immediate measurement so the first
// consumer renders with current scroll depth instead of waiting for a scroll event.
function attach(): void {
  if (typeof window === 'undefined') return
  if (typeof window.matchMedia === 'function') {
    motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    motionQuery.addEventListener?.('change', measure)
  }
  measure()
  window.addEventListener('scroll', schedule, { passive: true })
  window.addEventListener('resize', schedule, { passive: true })
}

// detach cancels any queued frame and removes every shared listener once no consumer
// remains, leaving idle pages with no scroll work.
function detach(): void {
  if (typeof window === 'undefined') return
  if (rafId) {
    window.cancelAnimationFrame(rafId)
    rafId = 0
  }
  window.removeEventListener('scroll', schedule)
  window.removeEventListener('resize', schedule)
  motionQuery?.removeEventListener?.('change', measure)
  motionQuery = null
}

// useScrollAtmosphere exposes read-only scrollY (px), scrollProgress (0 to 1), and a
// per-consumer parallaxOffset (px). Call during component setup; mounting joins the
// shared source and unmounting leaves it, detaching listeners after the last consumer.
export function useScrollAtmosphere(options: UseScrollAtmosphereOptions = {}) {
  const parallaxFactor = options.parallaxFactor ?? DEFAULT_PARALLAX_FACTOR
  const maxParallaxPx = options.maxParallaxPx ?? DEFAULT_MAX_PARALLAX_PX

  // parallaxOffset rounds to tenths of a pixel so tiny scroll deltas do not re-render
  // the hero plate, and reduced motion pins it at rest.
  const parallaxOffset = computed(() => {
    if (sharedReducedMotion.value || parallaxFactor <= 0) return 0
    const travel = Math.round(sharedScrollY.value * parallaxFactor * 10) / 10
    return Math.min(maxParallaxPx, travel)
  })

  onMounted(() => {
    consumerCount += 1
    if (consumerCount === 1) {
      attach()
    } else if (!rafId) {
      // Later consumers refresh the shared values unless a frame is already queued.
      measure()
    }
  })

  onBeforeUnmount(() => {
    consumerCount = Math.max(0, consumerCount - 1)
    if (consumerCount === 0) detach()
  })

  return {
    scrollY: readonly(sharedScrollY),
    scrollProgress: readonly(sharedScrollProgress),
    parallaxOffset,
  }
}
