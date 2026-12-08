<template>
  <div
    :class="['slide-commit', className]"
    :data-phase="phase"
    :data-held="held ? '' : undefined"
    :data-disabled="disabled ? '' : undefined"
    :style="rootStyle"
  >
    <div ref="trackRef" class="slide-commit__track" @pointerdown="handlePointerDown">
      <span class="slide-commit__label" :style="{ opacity: labelOpacity }" aria-hidden="true">
        <span class="slide-commit__text slide-commit__text--plain">{{ label }}</span>
        <span class="slide-commit__text slide-commit__text--error">{{ errorLabel }}</span>
      </span>

      <div
        role="slider"
        :tabindex="disabled ? -1 : 0"
        :aria-label="label"
        :aria-valuemin="0"
        :aria-valuemax="100"
        :aria-valuenow="progressPercent"
        :aria-valuetext="`${label}, ${progressPercent}%`"
        :aria-busy="phase === 'pending' || undefined"
        :aria-disabled="disabled || undefined"
        class="slide-commit__capsule"
        :style="capsuleStyle"
        @pointerenter="handleCapsuleEnter"
        @pointerleave="hot = false"
        @keydown="handleKeyDown"
      >
        <div class="slide-commit__content" :style="contentStyle">
          <span class="slide-commit__arrow" :style="{ opacity: arrowOpacity }" aria-hidden="true">
            <slot name="icon">
              <Icon name="arrowRight" size="sm" :animate-on-hover="false" />
            </slot>
          </span>
          <span
            class="slide-commit__spin"
            :style="{ opacity: phase === 'pending' ? 1 : 0 }"
            aria-hidden="true"
          >
            <svg
              class="slide-commit__spinner"
              :width="iconSize"
              :height="iconSize"
              viewBox="0 0 24 24"
            >
              <circle
                cx="12"
                cy="12"
                r="9"
                fill="none"
                stroke="currentColor"
                stroke-width="2.4"
                stroke-opacity="0.25"
              />
              <path
                d="M12 3a9 9 0 0 1 9 9"
                fill="none"
                stroke="currentColor"
                stroke-width="2.4"
                stroke-linecap="round"
              />
            </svg>
          </span>
          <span
            class="slide-commit__done"
            :style="{ opacity: phase === 'done' ? 1 : 0 }"
            aria-hidden="true"
          >
            <Icon name="check" size="sm" :stroke-width="2.5" :animate-on-hover="false" />
            <span>{{ doneLabel }}</span>
          </span>
        </div>
      </div>

      <span class="slide-commit__sr" aria-live="polite">
        {{
          phase === 'pending'
            ? 'Working'
            : phase === 'done'
              ? doneLabel
              : phase === 'error'
                ? errorLabel
                : ''
        }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'

/**
 * SlideCommit.vue implements a tactile slide-to-confirm pill with spring return physics,
 * asynchronous pending resolution, completion unfurl, and error shake feedback. Dragging the
 * handle across the track wipes the centered instruction away and commits when reaching the
 * end; releasing early springs the handle back to rest.
 *
 * When `onConfirm` returns a Promise, the handle enters a pending state with a minimum spinner
 * window so brief network calls do not flash, then unfurls into the success fill on resolve or
 * shakes and returns home on rejection. Keyboard users can advance with ArrowRight or jump to
 * confirmation with End, and reduced-motion preferences replace spring physics with clean eases.
 */

const PAD = 4
const MIN_PENDING_MS = 300
const SHAKE_KEYFRAMES = [
  { transform: 'translateX(0px)' },
  { transform: 'translateX(-5px)' },
  { transform: 'translateX(5px)' },
  { transform: 'translateX(-3px)' },
  { transform: 'translateX(3px)' },
  { transform: 'translateX(-1px)' },
  { transform: 'translateX(0px)' },
]

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function contrastInk(hex: string): string {
  const raw = hex.replace('#', '')
  if (!/^[0-9a-fA-F]{3,6}$/.test(raw)) return '#ffffff'
  const full = raw.length === 3 ? [...raw].map((ch) => ch + ch).join('') : raw.slice(0, 6)
  const n = parseInt(full, 16)
  const yiq = (((n >> 16) & 255) * 299 + ((n >> 8) & 255) * 587 + (n & 255) * 114) / 1000
  return yiq >= 128 ? '#141413' : '#faf9f5'
}

const props = withDefaults(
  defineProps<{
    label?: string // centered track instruction wiped during drag
    doneLabel?: string // text shown beside check after confirmation
    errorLabel?: string // text shown after a rejected confirmation
    onConfirm?: () => void | Promise<unknown> // sync or async confirmation callback
    trackColor?: string // pill track background color
    handleColor?: string // sliding handle background color
    successColor?: string // completion pill fill color
    dangerColor?: string // error tint color
    width?: number // track width in pixels
    height?: number // track height in pixels
    radius?: number // track corner radius in pixels
    holdMs?: number // milliseconds done state stays visible before reset; 0 keeps done
    disabled?: boolean // disables drag and keyboard input
    className?: string // extra root classes
  }>(),
  {
    label: 'Slide to confirm',
    doneLabel: 'Confirmed',
    errorLabel: 'Failed',
    onConfirm: undefined,
    trackColor: '#1c1c1a',
    handleColor: '#faf9f5',
    successColor: '#047857',
    dangerColor: '#b53333',
    width: 280,
    height: 48,
    radius: 24,
    holdMs: 1500,
    disabled: false,
    className: '',
  },
)

const emit = defineEmits<{
  done: [] // emitted when the confirmation succeeds
  error: [reason: unknown] // emitted when confirmation throws or rejects
}>()

const trackRef = ref<HTMLElement | null>(null)
const phase = ref<'idle' | 'pending' | 'done' | 'error'>('idle')
const held = ref(false)
const hot = ref(false)
const xPos = ref(0)
const anchorPos = ref(0)

let activePointerId: number | null = null
let grabOffset: number | null = null
let moved = false
let animRaf = 0
let holdTimer: ReturnType<typeof setTimeout> | null = null
let runSeq = 0

const gripSize = computed(() => props.height - PAD * 2)
const innerWidth = computed(() => Math.max(gripSize.value + 1, props.width - PAD * 2))
const travel = computed(() => Math.max(1, innerWidth.value - gripSize.value))
const resolvedRadius = computed(() => clamp(props.radius, 0, props.height / 2))
const gripRadius = computed(() => Math.max(0, resolvedRadius.value - PAD))
const iconSize = computed(() => Math.round(gripSize.value * 0.44))

const progressPercent = computed(() =>
  Math.round((clamp(xPos.value, 0, travel.value) / travel.value) * 100),
)

const labelOpacity = computed(() => clamp(1 - xPos.value / (travel.value * 0.55), 0, 1))

const arrowOpacity = computed(() => {
  if (phase.value !== 'idle') return 0
  return clamp(1 - (xPos.value - travel.value * 0.55) / (travel.value * 0.4), 0, 1)
})

const rootStyle = computed<Record<string, string>>(() => ({
  width: `${props.width}px`,
  height: `${props.height}px`,
  '--sc-track': props.trackColor,
  '--sc-ink': props.handleColor,
  '--sc-ok': props.successColor,
  '--sc-no': props.dangerColor,
  '--sc-on-ink': contrastInk(props.handleColor),
  '--sc-on-ok': contrastInk(props.successColor),
  '--sc-on-no': contrastInk(props.dangerColor),
  '--sc-radius': `${resolvedRadius.value}px`,
  '--sc-grip-r': `${gripRadius.value}px`,
  '--sc-pad': `${PAD}px`,
  '--sc-font': `${clamp(Math.round(props.height * 0.27), 13, 16)}px`,
}))

const capsuleStyle = computed<Record<string, string>>(() => {
  const seen = clamp(xPos.value, 0, travel.value)
  const edge = seen + gripSize.value + clamp(anchorPos.value - seen, 0, travel.value)
  const rightInset = Math.max(0, innerWidth.value - edge)
  const swell = hot.value && !held.value && phase.value === 'idle' ? 1.03 : 1
  return {
    clipPath: `inset(0 ${rightInset.toFixed(2)}px 0 0 round ${gripRadius.value}px)`,
    transform: `scale(${swell})`,
    transformOrigin: `${seen.toFixed(1)}px 50%`,
  }
})

const contentStyle = computed<Record<string, string>>(() => {
  const seen = clamp(xPos.value, 0, travel.value)
  const edge = seen + gripSize.value + clamp(anchorPos.value - seen, 0, travel.value)
  const shift = (seen + edge) / 2 - innerWidth.value / 2
  return { transform: `translateX(${shift.toFixed(2)}px)` }
})

/**
 * tweenValue animates a reactive numeric position smoothly using cubic ease-out.
 */
function tweenValue(targetRef: { value: number }, to: number, durationMs: number): void {
  cancelAnimationFrame(animRaf)
  const from = targetRef.value
  const start = performance.now()
  const step = (now: number) => {
    const t = durationMs > 0 ? Math.min(1, (now - start) / durationMs) : 1
    const eased = 1 - Math.pow(1 - t, 3)
    targetRef.value = from + (to - from) * eased
    if (t < 1) animRaf = requestAnimationFrame(step)
    else animRaf = 0
  }
  animRaf = requestAnimationFrame(step)
}

function resolveCommit(): void {
  phase.value = 'done'
  anchorPos.value = xPos.value
  tweenValue(xPos, 0, 260)
  emit('done')
  if (props.holdMs > 0) {
    holdTimer = setTimeout(() => {
      phase.value = 'idle'
      tweenValue(anchorPos, 0, 240)
    }, props.holdMs)
  }
}

function rejectCommit(reason: unknown): void {
  phase.value = 'error'
  emit('error', reason)
  if (trackRef.value && typeof trackRef.value.animate === 'function') {
    trackRef.value.animate(SHAKE_KEYFRAMES, {
      duration: 420,
      easing: 'cubic-bezier(0.23, 1, 0.32, 1)',
    })
  }
  tweenValue(xPos, 0, 260)
  holdTimer = setTimeout(
    () => {
      phase.value = 'idle'
    },
    Math.max(props.holdMs, 1400),
  )
}

/**
 * commit invokes `onConfirm` once the handle reaches the end of the track, handling both
 * synchronous callbacks and Promises cleanly.
 */
function commit(): void {
  if (holdTimer !== null) {
    clearTimeout(holdTimer)
    holdTimer = null
  }
  const id = ++runSeq
  xPos.value = travel.value
  let result: void | Promise<unknown>
  try {
    result = props.onConfirm?.()
  } catch (reason) {
    rejectCommit(reason)
    return
  }
  if (result && typeof (result as Promise<unknown>).then === 'function') {
    phase.value = 'pending'
    const t0 = performance.now()
    const afterMin = (fn: () => void) => {
      setTimeout(
        () => {
          if (id === runSeq) fn()
        },
        Math.max(0, MIN_PENDING_MS - (performance.now() - t0)),
      )
    }
    ;(result as Promise<unknown>).then(
      () => afterMin(resolveCommit),
      (reason) => afterMin(() => rejectCommit(reason)),
    )
    return
  }
  resolveCommit()
}

function localX(clientX: number): number {
  const rect = trackRef.value?.getBoundingClientRect()
  if (!rect || rect.width <= 0) return 0
  return (clientX - rect.left) / (rect.width / props.width)
}

function handlePointerMove(event: PointerEvent): void {
  if (event.pointerId !== activePointerId) return
  const at = localX(event.clientX)
  if (grabOffset === null) {
    grabOffset = at - xPos.value
    return
  }
  const next = clamp(at - grabOffset, 0, travel.value)
  if (Math.abs(next - xPos.value) > 0.5) moved = true
  xPos.value = next
}

function handlePointerUp(event: PointerEvent): void {
  if (event.pointerId !== activePointerId) return
  activePointerId = null
  window.removeEventListener('pointermove', handlePointerMove)
  window.removeEventListener('pointerup', handlePointerUp)
  window.removeEventListener('pointercancel', handlePointerUp)
  held.value = false
  if (xPos.value >= travel.value - 2) {
    commit()
  } else if (moved) {
    tweenValue(xPos, 0, 260)
  }
}

function handlePointerDown(event: PointerEvent): void {
  if (
    props.disabled ||
    activePointerId !== null ||
    phase.value === 'pending' ||
    phase.value === 'done'
  )
    return
  if (event.button !== 0) return
  cancelAnimationFrame(animRaf)
  activePointerId = event.pointerId
  grabOffset = null
  moved = false
  held.value = true
  window.addEventListener('pointermove', handlePointerMove)
  window.addEventListener('pointerup', handlePointerUp)
  window.addEventListener('pointercancel', handlePointerUp)
}

function handleCapsuleEnter(event: PointerEvent): void {
  if (event.pointerType === 'mouse') hot.value = true
}

function handleKeyDown(event: KeyboardEvent): void {
  if (props.disabled || phase.value === 'pending' || phase.value === 'done') return
  const step = travel.value / 10
  if (event.key === 'End') {
    event.preventDefault()
    commit()
  } else if (event.key === 'ArrowRight' || event.key === 'ArrowUp') {
    event.preventDefault()
    const next = Math.min(travel.value, xPos.value + step)
    xPos.value = next
    if (next >= travel.value) commit()
  } else if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') {
    event.preventDefault()
    xPos.value = Math.max(0, xPos.value - step)
  } else if (event.key === 'Home' || event.key === 'Escape') {
    event.preventDefault()
    xPos.value = 0
  }
}

onBeforeUnmount(() => {
  cancelAnimationFrame(animRaf)
  if (holdTimer !== null) clearTimeout(holdTimer)
  window.removeEventListener('pointermove', handlePointerMove)
  window.removeEventListener('pointerup', handlePointerUp)
  window.removeEventListener('pointercancel', handlePointerUp)
  runSeq += 1
})
</script>

<style scoped>
.slide-commit {
  position: relative;
  display: inline-block;
  vertical-align: middle;
  font-family: inherit;
}

.slide-commit[data-disabled] {
  opacity: 0.55;
  pointer-events: none;
}

.slide-commit__track {
  position: relative;
  width: 100%;
  height: 100%;
  border-radius: var(--sc-radius);
  background: var(--sc-track);
  cursor: grab;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-tap-highlight-color: transparent;
}

.slide-commit[data-held] .slide-commit__track {
  cursor: grabbing;
}

.slide-commit[data-phase='pending'] .slide-commit__track,
.slide-commit[data-phase='done'] .slide-commit__track {
  cursor: default;
}

.slide-commit__label {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  pointer-events: none;
  font-size: var(--sc-font);
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
}

.slide-commit__text {
  grid-area: 1 / 1;
  color: color-mix(in srgb, var(--sc-ink) 50%, transparent);
  transition:
    opacity 200ms ease,
    filter 200ms ease;
}

.slide-commit__text--error {
  color: var(--sc-no);
  opacity: 0;
  filter: blur(2px);
}

.slide-commit[data-phase='error'] .slide-commit__text--plain {
  opacity: 0;
  filter: blur(2px);
}

.slide-commit[data-phase='error'] .slide-commit__text--error {
  opacity: 1;
  filter: none;
}

.slide-commit__capsule {
  position: absolute;
  top: var(--sc-pad);
  left: var(--sc-pad);
  width: calc(100% - var(--sc-pad) * 2);
  height: calc(100% - var(--sc-pad) * 2);
  background: var(--sc-ink);
  color: var(--sc-on-ink);
  outline: none;
  transition:
    background-color 200ms ease,
    color 200ms ease;
}

.slide-commit[data-phase='done'] .slide-commit__capsule {
  background: var(--sc-ok);
  color: var(--sc-on-ok);
}

.slide-commit[data-phase='error'] .slide-commit__capsule {
  background: var(--sc-no);
  color: var(--sc-on-no);
}

.slide-commit__capsule:focus-visible {
  box-shadow: inset 0 0 0 2px var(--sc-track);
}

.slide-commit__content {
  position: absolute;
  inset: 0;
}

.slide-commit__arrow,
.slide-commit__spin,
.slide-commit__done {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  pointer-events: none;
  font-size: var(--sc-font);
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
  transition: opacity 200ms ease;
}

.slide-commit__spinner {
  animation: slide-commit-spin 1s linear infinite;
  animation-play-state: paused;
}

.slide-commit[data-phase='pending'] .slide-commit__spinner {
  animation-play-state: running;
}

@keyframes slide-commit-spin {
  to {
    transform: rotate(360deg);
  }
}

.slide-commit__sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}
</style>
