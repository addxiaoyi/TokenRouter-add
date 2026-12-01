import { onBeforeUnmount, onMounted } from 'vue'
import { gsap } from 'gsap'
import { motionDuration, motionEase } from '@/utils/motion'

// useControlMotion.ts supplies shared press feedback for buttons and navigation
// controls through document event delegation. Newly mounted pages and teleported
// dialogs receive the same feedback without registering a listener per control.
// Pointer and keyboard activation affect only presentation; native click behavior,
// focus ownership, and form submission remain with the original control.
//
// Every moving control retains its original inline styles until release completes.
// A second press interrupts the return tween at its current position. Disabled or
// inert controls and reduced-motion preferences suppress playback. Pointer release,
// cancellation, focus loss, hidden documents, and unmount release the owned effects,
// so interrupted interaction leaves the control at its authored resting state.

// PressEffect owns one control's saved styles and interruptible press or return tween.
interface PressEffect {
  // context retains authored styles while tween is replaced between held and released
  // phases; pressed prevents duplicate release events from restarting the return effect.
  context: gsap.Context // Authored inline style ownership.
  tween?: gsap.core.Tween // Current press or release tween.
  pressed: boolean // Active pointer or keyboard press.
  scaleX: number // Authored horizontal resting scale.
  scaleY: number // Authored vertical resting scale.
}

// PRESS_SELECTOR covers shared buttons and navigation controls, including plugin
// buttons that adopt the host's existing button class and interaction contract.
const PRESS_SELECTOR =
  '.btn, .btn-icon, .btn-icon-sm, .sidebar-link, .header-status-icon-button, .sub-toggle-btn'

// useControlMotion installs delegated feedback during the root shell's mounted
// lifetime. Call it once from application setup; unmount restores every touched
// control and removes all listeners installed by that instance.
//
// Each control keeps its original style context across interrupted presses, while
// release completion removes only its own effect. Delegation lets subsequently mounted
// and teleported controls participate without per-page setup. Pointer release ends
// held feedback globally; focus loss releases only the control losing focus, so moving
// focus after another button's pointerdown preserves that new button's held state.
export function useControlMotion() {
  let cleanup: (() => void) | undefined

  onMounted(() => {
    const media = window.matchMedia('(prefers-reduced-motion: reduce)')
    const effects = new Map<HTMLElement, PressEffect>()

    // press animates an enabled control while preserving its original transform.
    // Keyboard callers filter activation keys before dispatch; document delegation
    // also reaches controls rendered later inside teleported dialogs and plugins.
    // Repeated presses kill the current interpolation but retain the first style-saving
    // context, keeping release anchored to the authored resting scale. A primary pointer
    // button and an enabled, visible document are required before any owned effect is created.
    const press = (event: Event) => {
      if (event instanceof MouseEvent && event.button !== 0) return
      const element = event.target instanceof Element ? event.target.closest(PRESS_SELECTOR) : null
      if (!(element instanceof HTMLElement)) return
      if (element.closest(':disabled, [aria-disabled="true"], [inert], [aria-busy="true"]')) return
      const duration = motionDuration(element, 'fast')
      if (!duration) return
      const effect: PressEffect = effects.get(element) ?? {
        context: gsap.context(() => {}),
        pressed: false,
        scaleX: Number(gsap.getProperty(element, 'scaleX')),
        scaleY: Number(gsap.getProperty(element, 'scaleY')),
      }
      effect.tween?.kill()
      effect.pressed = true
      effect.context.add(() => {
        // Keep a completed style-saving set outside the interruptible tween. Killing
        // that tween clears GSAP's property records, while this set retains authored styles.
        if (!effects.has(element)) {
          gsap.set(element, { scaleX: effect.scaleX, scaleY: effect.scaleY })
        }
        effect.tween = gsap.to(element, {
          scaleX: effect.scaleX * 0.98,
          scaleY: effect.scaleY * 0.98,
          duration,
          ease: motionEase(element),
        })
      })
      effects.set(element, effect)
    }

    // release returns pressed controls to rest and restores their saved inline styles.
    // Repeated release events leave an existing return tween alone; another press
    // may interrupt it without losing the original style context.
    // Focus changes apply only to the control losing focus because pointerdown precedes
    // the browser's focus transfer to a different control. Pointer and activation-key
    // releases finish held effects globally, and completion restores the retained styles
    // before removing that control's ownership record.
    const release = (event?: Event) => {
      const previousFocus =
        event?.type === 'focusout' && event.target instanceof Node ? event.target : null
      effects.forEach((effect, element) => {
        if (previousFocus && !element.contains(previousFocus)) return
        if (!effect.pressed) return
        effect.pressed = false
        effect.tween?.kill()
        const duration = motionDuration(element, 'normal')
        if (!duration) {
          effect.context.revert()
          effects.delete(element)
          return
        }
        effect.context.add(() => {
          effect.tween = gsap.to(element, {
            scaleX: effect.scaleX,
            scaleY: effect.scaleY,
            duration,
            ease: motionEase(element),
            onComplete: () => {
              effect.context.revert()
              effects.delete(element)
            },
          })
        })
      })
    }

    // keyPress mirrors native button activation without intercepting editing keys.
    // Repeated keydown events keep one press active until its keyup or focus change.
    const keyPress = (event: KeyboardEvent) => {
      if (event.repeat || (event.key !== 'Enter' && event.key !== ' ')) return
      if (
        !(event.target instanceof Element) ||
        !event.target.matches('button, a[href], [role="button"]')
      )
        return
      if (event.key === ' ' && event.target.matches('a[href]')) return
      press(event)
    }

    // keyRelease ends feedback only for activation keys, preserving pointer feedback
    // when unrelated keyboard input arrives while a control remains pressed.
    // The original keyboard event continues to reach the control's native handlers.
    const keyRelease = (event: KeyboardEvent) => {
      if (event.key === 'Enter' || event.key === ' ') release()
    }

    // reset restores owned styles immediately when motion becomes suppressed or the
    // shell is disposed. It kills both held presses and unfinished return tweens.
    // Clearing ownership follows restoration for every retained control.
    const reset = () => {
      effects.forEach((effect) => effect.context.revert())
      effects.clear()
    }

    // suppress restores feedback when preferences or visibility suppress decorative
    // work. Notifications for a visible document with motion enabled preserve the
    // current press and its normal release lifecycle.
    const suppress = () => {
      if (media.matches || document.visibilityState === 'hidden') reset()
    }

    document.addEventListener('pointerdown', press, true)
    document.addEventListener('pointerup', release, true)
    document.addEventListener('pointercancel', release, true)
    document.addEventListener('keydown', keyPress, true)
    document.addEventListener('keyup', keyRelease, true)
    document.addEventListener('focusout', release, true)
    document.addEventListener('visibilitychange', suppress)
    window.addEventListener('blur', reset)
    media.addEventListener('change', suppress)
    cleanup = () => {
      reset()
      document.removeEventListener('pointerdown', press, true)
      document.removeEventListener('pointerup', release, true)
      document.removeEventListener('pointercancel', release, true)
      document.removeEventListener('keydown', keyPress, true)
      document.removeEventListener('keyup', keyRelease, true)
      document.removeEventListener('focusout', release, true)
      document.removeEventListener('visibilitychange', suppress)
      window.removeEventListener('blur', reset)
      media.removeEventListener('change', suppress)
    }
  })

  onBeforeUnmount(() => cleanup?.())
}
