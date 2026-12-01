import { gsap } from 'gsap'
import { CustomEase } from 'gsap/CustomEase'

// motion.ts translates the shared CSS motion tokens into GSAP timing values.
// Components retain their own animation lifetimes, while durations and easing follow
// the active theme. Reduced motion and hidden documents complete decorative work
// immediately, keeping interaction and lifecycle completion independent of playback.

// CustomEase translates the existing cubic-bezier tokens without maintaining a second
// set of script-specific curves. The cache shares each parsed curve across controls.
gsap.registerPlugin(CustomEase)
const eases = new Map<string, gsap.EaseFunction>()

// MotionDuration identifies the shared duration roles consumed by scripted feedback.
export type MotionDuration = 'fast' | 'normal' | 'layout' | 'exit'

// motionDuration reads a token as seconds for GSAP. Missing or disabled tokens,
// reduced motion, and hidden documents request immediate completion; callers still
// perform their normal state updates and cleanup.
export function motionDuration(element: Element, token: MotionDuration): number {
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  if (reduced || document.visibilityState === 'hidden') return 0
  const value = getComputedStyle(element).getPropertyValue(`--motion-${token}`).trim()
  const duration = Number.parseFloat(value)
  if (!Number.isFinite(duration) || duration <= 0) return 0
  // CSS tokens use milliseconds; GSAP consumes seconds for the same visible duration.
  return value.endsWith('ms') ? duration / 1000 : duration
}

// motionEase resolves the theme's entry or exit curve for GSAP. Cubic-bezier tokens
// retain their CSS shape, while standard CSS ease names use matching control points.
export function motionEase(element: Element, phase: 'enter' | 'leave' = 'enter') {
  const property = phase === 'leave' ? '--motion-ease-exit' : '--motion-ease'
  const curve = getComputedStyle(element).getPropertyValue(property).trim()
  const cached = eases.get(curve)
  if (cached) return cached
  const points = curve.match(/^cubic-bezier\(([^)]+)\)$/)?.[1]
  const standard: Record<string, string> = {
    ease: '0.25,0.1,0.25,1',
    'ease-in': '0.42,0,1,1',
    'ease-out': '0,0,0.58,1',
    'ease-in-out': '0.42,0,0.58,1',
  }
  // An unset token uses GSAP's standard easing while styles are still loading;
  // configured cubic-bezier curves remain the source of truth after stylesheet load.
  const ease =
    points || standard[curve]
      ? CustomEase.create('', points || standard[curve])
      : gsap.parseEase('power2.out')
  eases.set(curve, ease)
  return ease
}
