<template>
  <span
    ref="rootRef"
    tabindex="-1"
    :class="['fuse-button', className]"
    :data-phase="phase"
    :data-fuse="fuse"
    :data-instant="instant ? '' : undefined"
    :aria-disabled="phase === 'settled' || undefined"
    :style="rootStyle"
    @pointerdown="handlePointerDown"
    @pointerup="releasePress"
    @pointercancel="releasePress"
    @pointerenter="handlePointerEnter"
    @pointerleave="handlePointerLeave"
    @keydown="handleKeyDown"
  >
    <button
      ref="idleRef"
      :type="type"
      class="fuse-button__face fuse-button__idle"
      :disabled="disabled"
      :inert="phase !== 'idle'"
      @click="arm"
    >
      <span class="fuse-button__icon" aria-hidden="true">
        <slot name="icon">
          <Icon name="x" size="sm" :animate-on-hover="false" />
        </slot>
      </span>
      {{ label }}
    </button>
    <button
      ref="undoRef"
      type="button"
      class="fuse-button__face fuse-button__undo"
      :aria-describedby="statusId"
      aria-keyshortcuts="Escape"
      :inert="phase !== 'armed'"
      @click="undo"
    >
      <span class="fuse-button__icon fuse-button__icon--undo" aria-hidden="true">
        <Icon name="refresh" size="sm" :animate-on-hover="false" />
      </span>
      {{ undoLabel }}
      <i v-if="fuse !== 'outline'" ref="lineRef" class="fuse-button__fuse" aria-hidden="true" />
    </button>
    <span class="fuse-button__face fuse-button__settled" :inert="phase !== 'settled'">
      <span class="fuse-button__icon" aria-hidden="true">
        <Icon name="check" size="sm" :animate-on-hover="false" />
      </span>
      {{ doneLabel }}
    </span>
    <svg v-if="fuse === 'outline'" class="fuse-button__rim" aria-hidden="true">
      <rect ref="rimRef" pathLength="1" />
    </svg>
    <span :id="statusId" class="fuse-button__status" role="status" aria-live="polite">
      {{ phase === 'idle' ? '' : doneLabel }}
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'

/**
 * FuseButton.vue implements a reversible action button with a timed Web Animations API fuse
 * and an immediate Undo face. Pressing the idle button arms the fuse and swaps to the Undo
 * face; clicking Undo or pressing Escape cancels the pending action before the fuse burns out.
 *
 * Callers choose whether `commit` fires immediately on press (with `undo` reverting) or only
 * after the fuse finishes (`commitOn: 'fuseEnd'`). Leaving and re-entering with a mouse pauses
 * the fuse while hovered when `pauseOnHover` is enabled, tab visibility pauses the timer while
 * hidden, and keyboard activation switches faces without blur crossfade for crisp focus transfer.
 */

const LINE_KEYFRAMES = [{ transform: 'scaleX(1)' }, { transform: 'scaleX(0)' }]
const OUTLINE_KEYFRAMES = [{ strokeDashoffset: 0 }, { strokeDashoffset: -1 }]
const SIZES = {
  sm: { height: 32, font: 13, icon: 14, px: 14 },
  md: { height: 36, font: 14, icon: 15, px: 18 },
  lg: { height: 44, font: 15, icon: 16, px: 22 },
} as const

export type FuseButtonSize = keyof typeof SIZES
export type FuseButtonPhase = 'idle' | 'armed' | 'settled'
export type FuseButtonStyle = 'outline' | 'bottom' | 'top'

const props = withDefaults(
  defineProps<{
    label?: string // idle action label
    undoLabel?: string // label shown while the fuse burns
    doneLabel?: string // label shown when settled and announced to assistive tech
    color?: string // ink color for labels and icons
    background?: string // button surface color
    fuseColor?: string // burning fuse line or rim color
    size?: FuseButtonSize // height and typography preset
    radius?: number // corner radius in pixels
    undoWindow?: number // fuse burn duration in milliseconds
    fuse?: FuseButtonStyle // outline rim or top/bottom edge fuse
    fuseThickness?: number // fuse stroke thickness in pixels
    crossfadeMs?: number // crossfade duration between faces in milliseconds
    commitOn?: 'press' | 'fuseEnd' // when commit fires relative to the fuse
    pauseOnHover?: boolean // freezes the fuse on mouse re-entry
    settle?: 'reset' | 'stay' // whether to reset to idle or stay on done after fuse ends
    disabled?: boolean // disables the idle face
    type?: 'button' | 'submit' | 'reset' // native button type for idle face
    className?: string // extra CSS classes for the root container
  }>(),
  {
    label: 'Archive',
    undoLabel: 'Undo',
    doneLabel: 'Done',
    color: 'var(--tr-color-text)',
    background: 'var(--tr-color-surface)',
    fuseColor: 'rgb(var(--color-primary-500))',
    size: 'md',
    radius: 4,
    undoWindow: 3500,
    fuse: 'outline',
    fuseThickness: 1.5,
    crossfadeMs: 200,
    commitOn: 'fuseEnd',
    pauseOnHover: true,
    settle: 'reset',
    disabled: false,
    type: 'button',
    className: '',
  },
)

const emit = defineEmits<{
  commit: [reason: 'press' | 'fuseEnd'] // emitted when the action commits
  undo: [] // emitted when the user cancels while armed
  fuseEnd: [] // emitted when the fuse window expires without undo
  phaseChange: [phase: FuseButtonPhase] // emitted on every phase transition
}>()

const statusId = useId()
const rootRef = ref<HTMLElement | null>(null)
const idleRef = ref<HTMLButtonElement | null>(null)
const undoRef = ref<HTMLButtonElement | null>(null)
const lineRef = ref<HTMLElement | null>(null)
const rimRef = ref<SVGRectElement | null>(null)
const phase = ref<FuseButtonPhase>('idle')
const instant = ref(false)

let fuseAnimation: Animation | null = null
let fallbackTimer: ReturnType<typeof setTimeout> | null = null
let lastInput: 'pointer' | 'keyboard' = 'pointer'
const pauseState = { hover: false, hidden: false, canHoverPause: false }

const preset = computed(() => SIZES[props.size] ?? SIZES.md)

const rootStyle = computed<Record<string, string>>(() => ({
  '--fb-ink': props.color,
  '--fb-bg': props.background,
  '--fb-fuse': props.fuseColor,
  '--fb-fuse-h': `${props.fuseThickness}px`,
  '--fb-radius': `${props.radius}px`,
  '--fb-fade': `${props.crossfadeMs}ms`,
  '--fb-h': `${preset.value.height}px`,
  '--fb-fs': `${preset.value.font}px`,
  '--fb-icon': `${preset.value.icon}px`,
  '--fb-px': `${preset.value.px}px`,
}))

/**
 * setPhase updates the active fuse phase and notifies parent listeners.
 */
function setPhase(next: FuseButtonPhase): void {
  instant.value = lastInput === 'keyboard'
  phase.value = next
  emit('phaseChange', next)
}

/**
 * syncPlayState pauses or resumes the running Web Animation based on hover and tab visibility.
 */
function syncPlayState(): void {
  if (!fuseAnimation) return
  if (pauseState.hover || pauseState.hidden) {
    if (fuseAnimation.playState === 'running') fuseAnimation.pause()
  } else if (fuseAnimation.playState === 'paused') {
    fuseAnimation.play()
  }
}

/**
 * finishFuse handles fuse expiration, emitting `fuseEnd` and deferred `commit` when configured.
 */
function finishFuse(): void {
  emit('fuseEnd')
  if (props.commitOn === 'fuseEnd') emit('commit', 'fuseEnd')
  lastInput = 'pointer'
  setPhase(props.settle === 'stay' ? 'settled' : 'idle')
}

/**
 * stopFuse cancels any active Web Animation or jsdom fallback timer without triggering completion.
 */
function stopFuse(): void {
  if (fuseAnimation) {
    fuseAnimation.onfinish = null
    fuseAnimation.cancel()
    fuseAnimation = null
  }
  if (fallbackTimer !== null) {
    clearTimeout(fallbackTimer)
    fallbackTimer = null
  }
}

/**
 * light starts the visual fuse countdown using the Web Animations API, falling back to a plain
 * timeout in environments without Element.prototype.animate (such as jsdom unit tests).
 */
function light(fromMs = 0): void {
  stopFuse()
  const el = props.fuse === 'outline' ? rimRef.value : lineRef.value
  if (el && typeof el.animate === 'function') {
    const anim = el.animate(props.fuse === 'outline' ? OUTLINE_KEYFRAMES : LINE_KEYFRAMES, {
      duration: props.undoWindow,
      easing: 'linear',
      fill: 'forwards',
    })
    if (fromMs > 0) anim.currentTime = fromMs
    anim.onfinish = () => {
      fuseAnimation = null
      finishFuse()
    }
    fuseAnimation = anim
    syncPlayState()
    return
  }
  fallbackTimer = setTimeout(
    () => {
      fallbackTimer = null
      finishFuse()
    },
    Math.max(0, props.undoWindow - fromMs),
  )
}

/**
 * arm activates the fuse from idle and immediately commits if `commitOn` is `'press'`.
 */
function arm(): void {
  if (props.disabled || phase.value !== 'idle') return
  pauseState.canHoverPause = false
  pauseState.hover = false
  if (props.commitOn === 'press') emit('commit', 'press')
  setPhase('armed')
  void nextTick(() => light())
}

/**
 * undo aborts the armed fuse, emits `undo`, and returns the control to idle.
 */
function undo(): void {
  if (phase.value !== 'armed') return
  stopFuse()
  emit('undo')
  setPhase('idle')
}

function handlePointerDown(event: PointerEvent): void {
  lastInput = 'pointer'
  const pressable = phase.value === 'armed' || (phase.value === 'idle' && !props.disabled)
  if (event.button === 0 && pressable && rootRef.value) rootRef.value.dataset.pressed = ''
}

function releasePress(): void {
  if (rootRef.value) delete rootRef.value.dataset.pressed
}

function handlePointerEnter(event: PointerEvent): void {
  if (props.pauseOnHover && event.pointerType === 'mouse' && pauseState.canHoverPause) {
    pauseState.hover = true
    syncPlayState()
  }
}

function handlePointerLeave(event: PointerEvent): void {
  releasePress()
  if (event.pointerType !== 'mouse') return
  pauseState.canHoverPause = true
  pauseState.hover = false
  syncPlayState()
}

function handleKeyDown(event: KeyboardEvent): void {
  if (event.key === 'Enter' || event.key === ' ') lastInput = 'keyboard'
  if (event.key === 'Escape' && phase.value === 'armed') {
    event.preventDefault()
    lastInput = 'keyboard'
    undo()
  }
}

function handleVisibilityChange(): void {
  pauseState.hidden = document.hidden
  syncPlayState()
}

watch(phase, async (next) => {
  const inside = Boolean(rootRef.value?.contains(document.activeElement))
  await nextTick()
  if (next === 'armed') {
    undoRef.value?.focus({ preventScroll: true })
  } else if (inside) {
    ;(next === 'idle' ? idleRef.value : rootRef.value)?.focus({ preventScroll: true })
  }
})

watch(
  () => props.pauseOnHover,
  (enabled) => {
    if (enabled) return
    pauseState.hover = false
    syncPlayState()
  },
)

onMounted(() => {
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  stopFuse()
})
</script>

<style scoped>
.fuse-button {
  --fb-ink: var(--tr-color-text);
  --fb-bg: var(--tr-color-surface);
  --fb-fuse: rgb(var(--color-primary-500));
  --fb-fuse-h: 1.5px;
  --fb-radius: 4px;
  --fb-fade: 200ms;
  --fb-press: 0.97;
  --fb-h: 36px;
  --fb-fs: 14px;
  --fb-icon: 15px;
  --fb-px: 18px;
  --fb-ease-out: cubic-bezier(0.23, 1, 0.32, 1);

  position: relative;
  display: inline-grid;
  grid-template-columns: minmax(0, 1fr);
  height: var(--fb-h);
  border-radius: var(--fb-radius);
  background: var(--fb-bg);
  color: var(--fb-ink);
  font-family: inherit;
  font-size: var(--fb-fs);
  font-weight: 500;
  line-height: 1;
  letter-spacing: 0.01em;
  overflow: hidden;
  isolation: isolate;
  outline: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
  -webkit-tap-highlight-color: transparent;
  touch-action: manipulation;
  transition: transform 160ms var(--fb-ease-out);
}

.fuse-button[data-pressed] {
  transform: scale(var(--fb-press));
}

.fuse-button:has(:focus-visible) {
  outline: 2px solid color-mix(in srgb, var(--fb-fuse) 70%, transparent);
  outline-offset: 2px;
}

.fuse-button__idle:focus-visible,
.fuse-button__undo:focus-visible {
  outline: none;
}

.fuse-button__face {
  position: relative;
  grid-area: 1 / 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  width: 100%;
  height: 100%;
  min-width: 0;
  margin: 0;
  padding: 0 var(--fb-px);
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  letter-spacing: inherit;
  white-space: nowrap;
  cursor: pointer;
  opacity: 0;
  filter: blur(2px);
  visibility: hidden;
  transition:
    opacity var(--fb-fade) ease,
    filter var(--fb-fade) ease,
    visibility 0s linear var(--fb-fade),
    background-color 160ms ease;
}

.fuse-button[data-phase='idle'] .fuse-button__idle,
.fuse-button[data-phase='armed'] .fuse-button__undo,
.fuse-button[data-phase='settled'] .fuse-button__settled {
  opacity: 1;
  filter: blur(0);
  visibility: visible;
  transition-delay: 0s;
}

.fuse-button[data-instant] .fuse-button__face {
  transition-duration: 0s;
}

.fuse-button__idle:disabled,
.fuse-button__settled {
  cursor: default;
}

.fuse-button[data-phase='idle']:has(.fuse-button__idle:disabled) {
  opacity: 0.55;
}

.fuse-button__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--fb-icon);
  height: var(--fb-icon);
}

.fuse-button__icon--undo {
  transform: rotate(-70deg);
  transition: transform var(--fb-fade) var(--fb-ease-out);
}

.fuse-button[data-phase='armed'] .fuse-button__icon--undo {
  transform: rotate(0deg);
}

.fuse-button__fuse {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: var(--fb-fuse-h);
  background: var(--fb-fuse);
  box-shadow: 0 0 6px color-mix(in srgb, var(--fb-fuse) 55%, transparent);
  transform-origin: left center;
  pointer-events: none;
}

.fuse-button[data-fuse='top'] .fuse-button__fuse {
  bottom: auto;
  top: 0;
}

.fuse-button__rim {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;
  opacity: 0;
  filter: drop-shadow(0 0 3px color-mix(in srgb, var(--fb-fuse) 55%, transparent));
  transition: opacity var(--fb-fade) ease;
}

.fuse-button[data-phase='armed'] .fuse-button__rim {
  opacity: 1;
}

.fuse-button[data-instant] .fuse-button__rim {
  transition-duration: 0s;
}

.fuse-button__rim rect {
  x: calc(var(--fb-fuse-h) / 2);
  y: calc(var(--fb-fuse-h) / 2);
  width: calc(100% - var(--fb-fuse-h));
  height: calc(100% - var(--fb-fuse-h));
  rx: max(0px, calc(var(--fb-radius) - var(--fb-fuse-h) / 2));
  fill: none;
  stroke: var(--fb-fuse);
  stroke-width: var(--fb-fuse-h);
  stroke-linecap: round;
  stroke-dasharray: 1;
}

.fuse-button__status {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: -1px;
  padding: 0;
  border: 0;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

@media (hover: hover) and (pointer: fine) {
  .fuse-button__idle:not(:disabled):hover,
  .fuse-button__undo:hover {
    background: color-mix(in srgb, var(--fb-ink) 7%, transparent);
  }
}

@media (prefers-reduced-motion: reduce) {
  .fuse-button[data-pressed] {
    transform: none;
  }

  .fuse-button .fuse-button__face {
    filter: none;
    transition:
      opacity var(--fb-fade) ease,
      visibility 0s linear var(--fb-fade);
  }

  .fuse-button .fuse-button__icon--undo {
    transform: none;
    transition: none;
  }
}
</style>
