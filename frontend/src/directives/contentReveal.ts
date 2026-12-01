import type { ObjectDirective } from 'vue'
import { gsap } from 'gsap'
import { motionDuration, motionEase } from '@/utils/motion'

// contentReveal.ts animates opacity for already mounted content when its directive value
// changes. Each element owns its media-query listener and current GSAP context,
// allowing rapid changes to cancel the earlier effect before another begins.
//
// Reduced-motion preferences suppress new effects and cancel an active effect when the
// preference changes or the document changes visibility. Completion releases the
// animation reference only if that animation still owns the element, so an older
// completion cannot clear a replacement. Unmount
// cancels the effect, removes the media listener, and releases state. Opacity is
// decorative: the directive keeps existing content and interactive elements mounted
// throughout the animation.

// RevealState owns one mounted element's animation and reduced-motion listener cleanup.
interface RevealState {
  // animation holds the currently owned effect; completion clears it only when the
  // finishing animation still matches that reference.
  animation?: gsap.Context // Currently owned opacity effect.
  media: MediaQueryList // Observed reduced-motion preference query.
  // stop cancels the current animation and releases its element-owned reference. The
  // same closure handles preference, visibility, and unmount, so repeated cleanup safely
  // leaves the element without an active effect.
  stop: () => void // Owned animation cancellation callback.
}

// states associates mounted elements with their owned animation and media-listener
// resources until directive cleanup releases them.
const states = new WeakMap<HTMLElement, RevealState>()

// reveal restarts the decorative opacity animation for an element with registered
// directive state. Existing animation work is cancelled before checking reduced motion
// and the configured duration. A usable duration creates an animation
// whose completion clears the state reference only when it still owns that element.
// The initial opacity keeps the previous reading context visible instead of flashing
// the entire page blank. Completion restores the element's authored inline styles.
function reveal(element: HTMLElement) {
  const state = states.get(element)
  // Cancel the previous effect before checking current preferences, so a disabled
  // binding or reduced-motion change cannot leave an earlier animation running.
  state?.stop()
  if (!state || state.media.matches) return
  const duration = motionDuration(element, 'fast')
  if (!duration) return
  const context = gsap.context(() => {})
  state.animation = context
  context.add(() => {
    gsap.fromTo(
      element,
      { opacity: 0.65 },
      {
        opacity: 1,
        duration,
        ease: motionEase(element),
        onComplete: () => {
          if (state.animation !== context) return
          state.stop()
        },
      },
    )
  })
}

// @project-doc docs/architecture/frontend_ui_conventions.md#ui_motion
// vContentReveal binds opacity animation and reduced-motion observation to a mounted
// element. Changing the binding restarts the effect unless the new value is false;
// unmount cancels work and removes the listener.
export const vContentReveal: ObjectDirective<HTMLElement, unknown> = {
  // mounted registers the element's reduced-motion listener and starts eligible content
  // feedback. A false initial binding keeps the listener active while skipping the
  // initial animation, ready for later updates.
  mounted(element, binding) {
    const media = window.matchMedia('(prefers-reduced-motion: reduce)')
    const state: RevealState = {
      media,
      stop: () => {
        state.animation?.revert()
        state.animation = undefined
      },
    }
    states.set(element, state)
    media.addEventListener('change', state.stop)
    document.addEventListener('visibilitychange', state.stop)
    if (binding.value !== false) reveal(element)
  },
  // updated restarts content feedback when the binding changes by Object.is comparison.
  // A false value cancels the current animation, while an unchanged binding keeps the
  // existing effect and content state.
  updated(element, binding) {
    if (Object.is(binding.value, binding.oldValue)) return
    if (binding.value === false) states.get(element)?.stop()
    else reveal(element)
  },
  // beforeUnmount cancels the element's animation and removes its media listener. It
  // then deletes the state entry so neither later preference events nor directive
  // updates retain those owned resources.
  beforeUnmount(element) {
    const state = states.get(element)
    state?.stop()
    state?.media.removeEventListener('change', state.stop)
    if (state) document.removeEventListener('visibilitychange', state.stop)
    states.delete(element)
  },
}
