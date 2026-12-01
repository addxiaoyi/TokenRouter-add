<template>
  <Transition v-bind="transitionBindings()">
    <slot />
  </Transition>
</template>

<script setup lang="ts">
import { mergeProps, onBeforeUnmount, onMounted, useAttrs } from 'vue'
import { gsap } from 'gsap'
import { isolateLeavingElement, restoreEnteringElement } from '@/utils/leavingElement'
import { motionDuration, motionEase } from '@/utils/motion'

// MotionTransition.vue animates shared fades, menus, and dialogs with GSAP while
// forwarding Vue transition attributes and lifecycle events. Each transitioning root
// owns its effects and original inline styles. Custom named transitions continue to
// use their component-defined geometry, and explicit css=false retains the caller's
// immediate-switch behavior. Exiting content becomes inert before visual playback.
//
// Cancellation stops playback at its current position so an opposite transition can
// continue from that frame. Only the current effect may report completion; completing
// or unmounting restores the original styles. A live reduced-motion change or hidden
// document completes pending effects, including the callbacks that release dialog
// scroll locks and advance announcement queues.

defineOptions({ inheritAttrs: false })

// props selects the existing transition name and preserves the caller's explicit visual
// animation opt-outs while retaining the shared interaction-isolation lifecycle hooks.
const props = withDefaults(
  defineProps<{
    name?: string // Caller-selected transition geometry.
    css?: boolean // Enables the selected visual transition.
  }>(),
  { name: 'v', css: true },
)

// TransitionEffect retains GSAP ownership and Vue's completion callback for one root.
interface TransitionEffect {
  // context survives phase reversal while tweens is replaced; finish belongs to the
  // current phase and checks map identity before restoring styles or notifying Vue.
  context: gsap.Context // Original inline style ownership.
  tweens: gsap.core.Tween[] // Current visual interpolation work.
  finish: () => void // Current Vue completion callback.
}

// Shared names use script-driven playback; specialized page transitions keep their
// existing local geometry. Effects belong exclusively to this mounted wrapper instance.
const names = new Set(['fade', 'fade-slow', 'dropdown-fade', 'pop-float', 'modal', 'pop-fade'])
const effects = new Map<Element, TransitionEffect>()
const attrs = useAttrs()
const media = window.matchMedia('(prefers-reduced-motion: reduce)')

// cancel stops an interrupted effect without reverting its current visual frame.
// Vue owns cancellation notification; retaining the context lets the opposite phase
// continue smoothly and eventually restore the original inline styles.
function cancel(element: Element) {
  effects.get(element)?.tweens.forEach((tween) => tween.kill())
}

// animate runs the named visibility transition and reports completion to Vue.
// Reopening an exiting region reuses its saved style context and starts from the
// currently displayed frame. Finishing checks effect ownership before restoring
// styles, preventing an interrupted callback from ending its replacement.
//
// Reduced motion and hidden documents finish immediately. Dialog roots fade while
// their panel alone scales, preserving the overlay's viewport geometry; plain fades
// leave positioning transforms intact for anchored tooltips and fixed descendants.
function animate(element: Element, phase: 'enter' | 'leave', done: () => void) {
  cancel(element)
  const previous = effects.get(element)
  const entering = phase === 'enter'
  const dialog = props.name === 'modal' || props.name === 'pop-fade'
  const floating = props.name === 'dropdown-fade' || props.name === 'pop-float'
  const token = entering ? (dialog ? 'layout' : floating ? 'normal' : 'fast') : 'exit'
  const duration = motionDuration(element, token)
  if (!duration) {
    previous?.context.revert()
    effects.delete(element)
    done()
    return
  }

  const effect: TransitionEffect = {
    context: previous?.context ?? gsap.context(() => {}),
    tweens: [],
    finish: () => {
      if (effects.get(element) !== effect) return
      effects.delete(element)
      effect.context.revert()
      done()
    },
  }
  effects.set(element, effect)
  const style = getComputedStyle(element)
  const shift = Number.parseFloat(style.getPropertyValue('--motion-shift')) || 0
  const offset = floating
    ? Number.parseFloat(
        style.getPropertyValue(props.name === 'dropdown-fade' ? '--dropdown-shift' : '--pop-shift'),
      ) || (props.name === 'dropdown-fade' ? -shift : shift)
    : 0
  const ease = motionEase(element, phase)

  effect.context.add(() => {
    // A completed set retains authored styles even when interruption kills a tween's
    // property records. Reusing the context keeps that original restoration point intact.
    if (!previous) {
      gsap.set(element, {
        opacity: entering ? 0 : gsap.getProperty(element, 'opacity'),
        ...(floating ? { y: entering ? offset : gsap.getProperty(element, 'y') } : {}),
      })
    }
    const panel = dialog
      ? element.querySelector('.modal-content, .auth-dialog-content, :scope > section')
      : null
    if (panel) {
      if (!previous) {
        gsap.set(panel, {
          scale: entering ? 0.98 : gsap.getProperty(panel, 'scale'),
          y: entering ? shift : gsap.getProperty(panel, 'y'),
        })
      }
      effect.tweens.push(
        gsap.to(panel, {
          scale: entering ? 1 : 0.98,
          y: entering ? 0 : shift,
          duration,
          ease,
        }),
      )
    }
    effect.tweens.push(
      gsap.to(element, {
        opacity: entering ? 1 : 0,
        ...(floating ? { y: entering ? 0 : offset } : {}),
        duration,
        ease,
        onComplete: effect.finish,
      }),
    )
  })
}

// enter restores visibility using the selected shared transition geometry. Vue supplies
// the completion callback, which the current effect invokes after playback or motion
// suppression finishes its owned transition.
function enter(element: Element, done: () => void) {
  animate(element, 'enter', done)
}

// leave plays the exit before Vue removes or hides the element. Its completion callback
// remains pending across playback so callers retain dialog resources until the shared
// transition reports its actual completion.
function leave(element: Element, done: () => void) {
  animate(element, 'leave', done)
}

// transitionBindings merges current caller listeners with shared interaction hooks.
// Specialized transition names and explicit css=false preserve native Vue behavior;
// recognized names use GSAP completion callbacks instead of CSS timing detection.
function transitionBindings() {
  const scripted = props.css && names.has(props.name)
  return mergeProps(
    attrs,
    {
      name: props.name,
      css: scripted ? false : props.css,
      onBeforeEnter: restoreEnteringElement,
      onBeforeLeave: isolateLeavingElement,
    },
    scripted
      ? {
          onEnter: enter,
          onLeave: leave,
          onEnterCancelled: cancel,
          onLeaveCancelled: cancel,
        }
      : {},
  )
}

// finishSuppressed completes current effects when motion becomes suppressed. Completing
// rather than only killing them preserves Vue's leave notifications and dialog cleanup.
function finishSuppressed() {
  if (!media.matches && document.visibilityState !== 'hidden') return
  Array.from(effects.values()).forEach((effect) => effect.finish())
}

onMounted(() => {
  media.addEventListener('change', finishSuppressed)
  document.addEventListener('visibilitychange', finishSuppressed)
})
onBeforeUnmount(() => {
  // Restore owned inline styles before detaching listeners so route disposal cannot
  // leave reused DOM faded, scaled, or retained by an active animation callback.
  effects.forEach((effect) => effect.context.revert())
  effects.clear()
  media.removeEventListener('change', finishSuppressed)
  document.removeEventListener('visibilitychange', finishSuppressed)
})
</script>
