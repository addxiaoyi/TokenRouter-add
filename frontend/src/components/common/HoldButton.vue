<template>
  <button
    ref="buttonRef"
    type="button"
    :disabled="disabled"
    :class="['hold-button', `hold-button--${size}`, className]"
    :data-phase="phase"
    :data-input="inputKind ?? undefined"
    :data-direction="resolvedDirection"
    :data-glow="glow ? 'true' : undefined"
    :aria-describedby="hintId"
    :style="rootStyle"
    @pointerdown="handlePointerDown"
    @pointermove="handlePointerMove"
    @pointerup="endPointer($event)"
    @pointercancel="endPointer($event, { drifted: true })"
    @lostpointercapture="endPointer($event, { drifted: true })"
    @pointerleave="handlePointerLeave"
    @keydown="handleKeyDown"
    @keyup="handleKeyUp"
    @contextmenu.prevent
  >
    <span class="hold-button__pulse" aria-hidden="true" />
    <span class="hold-button__label">
      <span class="hold-button__idle" :aria-hidden="phase === 'done'">
        <span v-if="$slots.icon" class="hold-button__icon"><slot name="icon" /></span>
        <slot>{{ label }}</slot>
      </span>
      <span class="hold-button__done" :aria-hidden="phase !== 'done'">
        <span v-if="$slots.doneIcon" class="hold-button__icon"><slot name="doneIcon" /></span>
        {{ doneLabel }}
      </span>
    </span>
    <span class="hold-button__clip" aria-hidden="true">
      <span class="hold-button__fill">
        <span class="hold-button__label hold-button__label--fill">
          <span class="hold-button__idle">
            <span v-if="$slots.icon" class="hold-button__icon"><slot name="icon" /></span>
            <slot>{{ label }}</slot>
          </span>
          <span class="hold-button__done">
            <span v-if="$slots.doneIcon" class="hold-button__icon"><slot name="doneIcon" /></span>
            {{ doneLabel }}
          </span>
        </span>
      </span>
      <span class="hold-button__crest" aria-hidden="true">
        <span class="hold-button__label hold-button__label--fill">
          <span class="hold-button__idle">
            <span v-if="$slots.icon" class="hold-button__icon"><slot name="icon" /></span>
            <slot>{{ label }}</slot>
          </span>
          <span class="hold-button__done">
            <span v-if="$slots.doneIcon" class="hold-button__icon"><slot name="doneIcon" /></span>
            {{ doneLabel }}
          </span>
        </span>
      </span>
    </span>
    <span :id="hintId" class="hold-button__sr">
      Press and hold for {{ Math.round(holdTime / 100) / 10 }} seconds to confirm
    </span>
  </button>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'

/**
 * HoldButton.vue implements a liquid-fill press-and-hold confirmation button that protects
 * destructive or irreversible actions from accidental single clicks. A continuous requestAnimationFrame
 * progress driver sweeps a clipped fill and optional meniscus wave across the button body while
 * inverting label ink at the leading edge, emitting `hold` only when the press survives the full
 * configured duration.
 *
 * Pointer capture, hit-box drift tolerance, window blur, and document visibility changes coordinate
 * cancellation so releasing early, sliding off the button, or switching tabs snaps the fill back
 * cleanly without firing `hold`. Short non-drifting taps emit `tap` so callers can show a hint,
 * keyboard users can hold Space or Enter and cancel with Escape, and reduced-motion preferences
 * switch the wave sweep to a simple opacity crossfade.
 */

// Shared timing, pointer drift tolerance, and easing curves govern tap detection and fill return.
const TAP_MS = 250
const HIT_PAD = 10
const LINEAR = (t: number) => t
const EASE_OUT = (t: number) => 1 - Math.pow(1 - t, 3)

export type HoldButtonSize = 'sm' | 'md' | 'lg'
export type HoldButtonDirection = 'right' | 'up'

const props = withDefaults(
  defineProps<{
    label?: string // fallback idle label when no default slot is passed
    doneLabel?: string // confirmation label shown after hold completes
    backgroundColor?: string // button body fill color
    fillColor?: string // liquid fill, wave, glow, and focus ring color
    textColor?: string // label ink outside the fill
    fillTextColor?: string // label ink inside the fill
    size?: HoldButtonSize // button height and padding preset
    radius?: number // corner radius in pixels
    fillDirection?: HoldButtonDirection // liquid sweep orientation
    holdTime?: number // required press duration in milliseconds
    releaseTime?: number // snap-back duration in milliseconds
    pressScale?: number // subtle squash scale during pointer hold
    wave?: boolean // enables scrolling meniscus wave mask
    waveAmplitude?: number // meniscus wave crest height in pixels
    glow?: boolean // enables charging glow and completion pulse
    resetAfter?: number // milliseconds before returning to idle; 0 stays done
    disabled?: boolean // disables pointer and keyboard input
    className?: string // extra CSS classes merged onto root button
  }>(),
  {
    label: 'Hold to confirm',
    doneLabel: 'Confirmed',
    backgroundColor: 'var(--tr-color-brand)',
    fillColor: '#b53333',
    textColor: 'var(--tr-color-brand-contrast)',
    fillTextColor: '#faf9f5',
    size: 'md',
    radius: 4,
    fillDirection: 'right',
    holdTime: 1600,
    releaseTime: 200,
    pressScale: 0.97,
    wave: true,
    waveAmplitude: 6,
    glow: true,
    resetAfter: 1200,
    disabled: false,
    className: '',
  },
)

const emit = defineEmits<{
  hold: [] // emitted once when the hold reaches completion
  tap: [] // emitted on a short non-drifted press under TAP_MS
}>()

const hintId = useId()
const buttonRef = ref<HTMLButtonElement | null>(null)
const phase = ref<'idle' | 'holding' | 'done'>('idle')
const inputKind = ref<'pointer' | 'key' | null>(null)

// Mutable gesture, timer, and animation state stays non-reactive to avoid per-frame Vue overhead.
let activePointerId: number | null = null
let gestureStart = 0
let gestureRect: DOMRect | null = null
let completeTimer: ReturnType<typeof setTimeout> | null = null
let resetTimer: ReturnType<typeof setTimeout> | null = null
let resizeObserver: ResizeObserver | null = null
const motion = { raf: 0, p: 0, from: 0, to: 0, start: 0 }

const resolvedDirection = computed<HoldButtonDirection>(() =>
  props.fillDirection === 'up' ? 'up' : 'right',
)

const rootStyle = computed<Record<string, string | number>>(() => ({
  '--hb-radius': `${props.radius}px`,
  '--hb-bg': props.backgroundColor,
  '--hb-fill': props.fillColor,
  '--hb-text': props.textColor,
  '--hb-fill-text': props.fillTextColor,
  '--hb-hold': `${props.holdTime}ms`,
  '--hb-cycles': props.holdTime / 1100,
  '--hb-release': `${props.releaseTime}ms`,
  '--hb-press': props.pressScale,
  '--hb-wave': `${props.wave ? props.waveAmplitude : 0}px`,
}))

/**
 * clearTimers cancels pending completion and auto-reset timeouts before any phase transition.
 */
function clearTimers(): void {
  if (completeTimer !== null) {
    clearTimeout(completeTimer)
    completeTimer = null
  }
  if (resetTimer !== null) {
    clearTimeout(resetTimer)
    resetTimer = null
  }
}

/**
 * setPhase updates the reactive button phase and active input modality together.
 */
function setPhase(next: 'idle' | 'holding' | 'done', kind: 'pointer' | 'key' | null = null): void {
  phase.value = next
  inputKind.value = kind
}

/**
 * drive interpolates the `--hb-p` CSS progress custom property via requestAnimationFrame
 * and triggers completion when reaching 1.
 */
function drive(to: number, duration: number, ease: (t: number) => number): void {
  cancelAnimationFrame(motion.raf)
  motion.from = motion.p
  motion.to = to
  motion.start = performance.now()
  const step = (now: number) => {
    const t = duration > 0 ? Math.min(1, (now - motion.start) / duration) : 1
    motion.p = motion.from + (motion.to - motion.from) * ease(t)
    buttonRef.value?.style.setProperty('--hb-p', motion.p.toFixed(4))
    if (t < 1) {
      motion.raf = requestAnimationFrame(step)
      return
    }
    motion.raf = 0
    if (motion.to === 1) complete()
  }
  motion.raf = requestAnimationFrame(step)
}

/**
 * complete transitions an active hold to the done state, emits `hold`, and schedules
 * the optional automatic reset back to idle.
 */
function complete(): void {
  if (phase.value !== 'holding') return
  if (performance.now() - gestureStart < props.holdTime - 50) return
  clearTimers()
  setPhase('done', inputKind.value)
  emit('hold')
  if (props.resetAfter > 0) {
    resetTimer = setTimeout(() => {
      setPhase('idle')
      drive(0, props.releaseTime, EASE_OUT)
    }, props.resetAfter)
  }
}

/**
 * begin starts a hold sequence from idle, capturing the bounding box and launching the
 * linear fill progression.
 */
function begin(kind: 'pointer' | 'key'): boolean {
  if (props.disabled || phase.value !== 'idle') return false
  const button = buttonRef.value
  if (!button) return false
  gestureStart = performance.now()
  gestureRect = button.getBoundingClientRect()
  setPhase('holding', kind)
  drive(1, props.holdTime, LINEAR)
  completeTimer = setTimeout(complete, props.holdTime + 100)
  return true
}

/**
 * release aborts an active hold, eases the fill back to zero, and emits `tap` when the
 * press ended quickly inside the hit area.
 */
function release(options: { drifted?: boolean } = {}): void {
  if (phase.value !== 'holding') return
  clearTimers()
  const held = performance.now() - gestureStart
  setPhase('idle')
  drive(0, props.releaseTime, EASE_OUT)
  if (!options.drifted && held < TAP_MS) emit('tap')
}

/**
 * handlePointerDown initiates a primary-button pointer hold and captures pointer events.
 */
function handlePointerDown(event: PointerEvent): void {
  if (event.button !== 0 || !event.isPrimary || activePointerId !== null) return
  if (!begin('pointer')) return
  activePointerId = event.pointerId
  try {
    ;(event.currentTarget as HTMLElement)?.setPointerCapture(event.pointerId)
  } catch {
    // Pointer capture can throw on synthetic test events; drift tracking still bounds movement.
  }
}

/**
 * endPointer releases pointer capture for the active pointer and terminates the hold.
 */
function endPointer(event: PointerEvent, options?: { drifted?: boolean }): void {
  if (event.pointerId !== activePointerId) return
  activePointerId = null
  try {
    const el = event.currentTarget as HTMLElement | null
    if (el?.hasPointerCapture(event.pointerId)) el.releasePointerCapture(event.pointerId)
  } catch {
    // Ignore release errors when the browser has already revoked pointer capture.
  }
  release(options)
}

/**
 * handlePointerMove cancels the hold as a drift once the pointer leaves the padded hit box.
 */
function handlePointerMove(event: PointerEvent): void {
  if (event.pointerId !== activePointerId || !gestureRect) return
  const out =
    event.clientX < gestureRect.left - HIT_PAD ||
    event.clientX > gestureRect.right + HIT_PAD ||
    event.clientY < gestureRect.top - HIT_PAD ||
    event.clientY > gestureRect.bottom + HIT_PAD
  if (out) endPointer(event, { drifted: true })
}

/**
 * handlePointerLeave cancels non-touch pointer holds when the cursor exits the control.
 */
function handlePointerLeave(event: PointerEvent): void {
  if (event.pointerType !== 'touch') endPointer(event, { drifted: true })
}

/**
 * handleKeyDown starts keyboard holds on Space or Enter and cancels them on Escape.
 */
function handleKeyDown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    if (inputKind.value === 'key') release({ drifted: true })
    return
  }
  if (event.key === ' ' || event.key === 'Enter') {
    event.preventDefault()
    if (!event.repeat) begin('key')
  }
}

/**
 * handleKeyUp ends an active keyboard hold when Space or Enter is released.
 */
function handleKeyUp(event: KeyboardEvent): void {
  if (event.key === ' ' || event.key === 'Enter') {
    event.preventDefault()
    if (inputKind.value === 'key') release()
  }
}

// Cancel active holds when the browser window loses focus or becomes hidden.
function handleWindowCancel(): void {
  release({ drifted: true })
}

function handleVisibilityChange(): void {
  if (document.hidden) release({ drifted: true })
}

watch(phase, (next, prev) => {
  if (next === 'holding') {
    window.addEventListener('blur', handleWindowCancel)
    document.addEventListener('visibilitychange', handleVisibilityChange)
  } else if (prev === 'holding') {
    window.removeEventListener('blur', handleWindowCancel)
    document.removeEventListener('visibilitychange', handleVisibilityChange)
  }
})

onMounted(() => {
  const button = buttonRef.value
  if (!button) return
  const measure = () => {
    button.style.setProperty('--hb-w', `${button.offsetWidth}px`)
    button.style.setProperty('--hb-h', `${button.offsetHeight}px`)
  }
  measure()
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(measure)
    resizeObserver.observe(button)
  }
})

onBeforeUnmount(() => {
  clearTimers()
  cancelAnimationFrame(motion.raf)
  resizeObserver?.disconnect()
  window.removeEventListener('blur', handleWindowCancel)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
.hold-button {
  --hb-radius: 4px;
  --hb-bg: var(--tr-color-brand);
  --hb-fill: #b53333;
  --hb-text: var(--tr-color-brand-contrast);
  --hb-fill-text: #faf9f5;
  --hb-hold: 1600ms;
  --hb-release: 200ms;
  --hb-press: 0.97;
  --hb-wave: 6px;
  --hb-w: 0px;
  --hb-h: 0px;
  --hb-cycles: 1.5;
  --hb-p: 0;
  --hb-ease-out: cubic-bezier(0.23, 1, 0.32, 1);
  --hb-shadow: inset 0 1px 0 rgb(255 255 255 / 0.06);
  --hb-glow:
    inset 0 1px 0 rgb(255 255 255 / 0.06),
    0 10px 28px -6px color-mix(in srgb, var(--hb-fill) 62%, transparent);

  position: relative;
  display: inline-grid;
  place-items: center;
  isolation: isolate;
  margin: 0;
  border: 0;
  border-radius: var(--hb-radius);
  background: var(--hb-bg);
  color: var(--hb-text);
  font-family: inherit;
  font-weight: 500;
  letter-spacing: 0.01em;
  line-height: 1;
  box-shadow: var(--hb-shadow);
  cursor: pointer;
  outline: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
  -webkit-tap-highlight-color: transparent;
  touch-action: manipulation;
  transition:
    transform 160ms var(--hb-ease-out),
    background-color 160ms ease,
    box-shadow var(--hb-release) var(--hb-ease-out);
}

.hold-button--sm {
  height: 32px;
  padding: 0 14px;
  font-size: 13px;
}

.hold-button--md {
  height: 36px;
  padding: 0 18px;
  font-size: 14px;
}

.hold-button--lg {
  height: 44px;
  padding: 0 24px;
  font-size: 15px;
}

@media (hover: hover) and (pointer: fine) {
  .hold-button:not(:disabled):hover {
    background: color-mix(in srgb, var(--hb-bg) 92%, #fff);
  }
}

.hold-button[data-phase='holding'][data-input='pointer'] {
  transform: scale(var(--hb-press));
}

.hold-button[data-glow='true'][data-phase='holding'],
.hold-button[data-glow='true'][data-phase='done'] {
  box-shadow: var(--hb-glow);
}

.hold-button[data-glow='true'][data-phase='holding'] {
  transition:
    transform 160ms var(--hb-ease-out),
    background-color 160ms ease,
    box-shadow var(--hb-hold) linear;
}

.hold-button:focus-visible {
  outline: 2px solid var(--hb-fill);
  outline-offset: 2px;
}

.hold-button:disabled {
  opacity: 0.5;
  cursor: default;
  pointer-events: none;
}

.hold-button__pulse {
  position: absolute;
  inset: 0;
  z-index: auto;
  border-radius: var(--hb-radius);
  pointer-events: none;
  opacity: 0;
}

.hold-button[data-glow='true'][data-phase='done'] .hold-button__pulse {
  animation: hb-pulse 560ms var(--hb-ease-out) forwards;
}

@keyframes hb-pulse {
  from {
    opacity: 1;
    box-shadow: 0 0 0 0 color-mix(in srgb, var(--hb-fill) 55%, transparent);
  }
  to {
    opacity: 0;
    box-shadow: 0 0 0 12px color-mix(in srgb, var(--hb-fill) 0%, transparent);
  }
}

.hold-button__label {
  position: relative;
  z-index: var(--hb-label-layer, 2);
  display: grid;
  place-items: center;
}

.hold-button__label > span {
  grid-area: 1 / 1;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  white-space: nowrap;
  transition:
    opacity 200ms ease,
    filter 200ms ease;
}

.hold-button__icon {
  display: inline-flex;
  flex: none;
}

.hold-button__done {
  opacity: 0;
  filter: blur(2px);
}

.hold-button[data-phase='done'] .hold-button__idle {
  opacity: 0;
  filter: blur(2px);
}

.hold-button[data-phase='done'] .hold-button__done {
  opacity: 1;
  filter: blur(0);
}

.hold-button__clip {
  position: absolute;
  inset: 0;
  z-index: var(--hb-fill-layer, 3);
  clip-path: inset(0 round var(--hb-radius));
  pointer-events: none;
}

.hold-button__fill {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  background: var(--hb-fill);
  color: var(--hb-fill-text);
  clip-path: inset(
    0 calc((1 - var(--hb-p)) * (100% + 0.75 * var(--hb-wave)) - var(--hb-p) * 0.25 * var(--hb-wave))
      0 0
  );
}

.hold-button[data-direction='up'] .hold-button__fill {
  clip-path: inset(
    calc((1 - var(--hb-p)) * (100% + 0.75 * var(--hb-wave)) - var(--hb-p) * 0.25 * var(--hb-wave)) 0
      0 0
  );
}

.hold-button__crest {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  background: var(--hb-fill);
  color: var(--hb-fill-text);
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='20' height='200' viewBox='0 0 20 200' preserveAspectRatio='none'%3E%3Cpath d='M0 0H10C18 8 18 25.3 10 33.3S2 58.7 10 66.7S18 92 10 100S2 125.3 10 133.3S18 158.7 10 166.7S2 192 10 200H0Z'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='20' height='200' viewBox='0 0 20 200' preserveAspectRatio='none'%3E%3Cpath d='M0 0H10C18 8 18 25.3 10 33.3S2 58.7 10 66.7S18 92 10 100S2 125.3 10 133.3S18 158.7 10 166.7S2 192 10 200H0Z'/%3E%3C/svg%3E");
  -webkit-mask-repeat: repeat-y;
  mask-repeat: repeat-y;
  -webkit-mask-size: var(--hb-wave) calc(var(--hb-h) * 2);
  mask-size: var(--hb-wave) calc(var(--hb-h) * 2);
  -webkit-mask-position-x: calc(-1 * var(--hb-wave) + var(--hb-p) * (var(--hb-w) + var(--hb-wave)));
  mask-position-x: calc(-1 * var(--hb-wave) + var(--hb-p) * (var(--hb-w) + var(--hb-wave)));
  -webkit-mask-position-y: calc(-1 * var(--hb-p) * var(--hb-cycles) * var(--hb-h));
  mask-position-y: calc(-1 * var(--hb-p) * var(--hb-cycles) * var(--hb-h));
}

.hold-button[data-direction='up'] .hold-button__crest {
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='200' height='20' viewBox='0 0 200 20' preserveAspectRatio='none'%3E%3Cpath d='M0 20V10C12 2 38 2 50 10S88 18 100 10S138 2 150 10S188 18 200 10V20Z'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='200' height='20' viewBox='0 0 200 20' preserveAspectRatio='none'%3E%3Cpath d='M0 20V10C12 2 38 2 50 10S88 18 100 10S138 2 150 10S188 18 200 10V20Z'/%3E%3C/svg%3E");
  -webkit-mask-repeat: repeat-x;
  mask-repeat: repeat-x;
  -webkit-mask-size: calc(var(--hb-w) * 2) var(--hb-wave);
  mask-size: calc(var(--hb-w) * 2) var(--hb-wave);
  -webkit-mask-position-x: calc(-1 * var(--hb-p) * var(--hb-cycles) * var(--hb-w));
  mask-position-x: calc(-1 * var(--hb-p) * var(--hb-cycles) * var(--hb-w));
  -webkit-mask-position-y: calc(var(--hb-h) - var(--hb-p) * (var(--hb-h) + var(--hb-wave)));
  mask-position-y: calc(var(--hb-h) - var(--hb-p) * (var(--hb-h) + var(--hb-wave)));
}

.hold-button__label--fill {
  z-index: auto;
}

.hold-button__sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

@media (prefers-contrast: more) {
  .hold-button {
    outline: 1px solid var(--hb-text);
  }
}

@media (prefers-reduced-motion: reduce) {
  .hold-button {
    transition:
      background-color 160ms ease,
      box-shadow var(--hb-release) ease;
    transform: none !important;
  }

  .hold-button__fill,
  .hold-button[data-direction='up'] .hold-button__fill {
    clip-path: inset(0);
    opacity: 0;
    transition: opacity var(--hb-release) ease;
  }

  .hold-button__crest {
    display: none;
  }

  .hold-button[data-phase='holding'] .hold-button__fill,
  .hold-button[data-phase='done'] .hold-button__fill {
    opacity: 1;
    transition: opacity var(--hb-hold) linear;
  }

  .hold-button__pulse {
    animation: none !important;
  }

  .hold-button__label > span {
    transition: opacity 200ms ease;
    filter: none !important;
  }
}
</style>
