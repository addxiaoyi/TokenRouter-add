<template>
  <div
    ref="rootRef"
    :class="['wake-slider', className]"
    :aria-disabled="disabled || undefined"
    :style="rootStyle"
  >
    <div
      ref="trackRef"
      class="wake-slider__track"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="endDrag"
      @pointercancel="endDrag"
      @lostpointercapture="endDrag"
    >
      <span
        v-for="index in bars"
        :key="index - 1"
        :ref="(el) => setBarRef(index - 1, el as HTMLElement | null)"
        class="wake-slider__bar"
      >
        <span
          v-if="crestColor"
          :ref="(el) => setCrestRef(index - 1, el as HTMLElement | null)"
          class="wake-slider__crest"
        />
      </span>
      <button
        ref="handleRef"
        type="button"
        role="slider"
        class="wake-slider__handle"
        :tabindex="disabled ? -1 : 0"
        :aria-label="ariaLabel"
        :aria-valuemin="min"
        :aria-valuemax="max"
        :aria-valuenow="currentValue"
        :aria-valuetext="formattedValue"
        :aria-disabled="disabled || undefined"
        @keydown="onKeyDown"
      />
    </div>
    <span v-if="showValue" class="wake-slider__value" aria-hidden="true">
      {{ formattedValue }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

/**
 * WakeSlider.vue renders a velocity-reactive bar-wave slider whose vertical bars rise in a
 * directional wake behind the moving thumb. A critically damped spring tracks the pointer
 * target in requestAnimationFrame while a smoothed velocity estimate lifts nearby bars using
 * a skewed cosine envelope and optional crest tint.
 *
 * Keyboard navigation snaps cleanly across step increments and jumps the spring immediately
 * without residual wake overshoot, while reduced-motion preferences keep bars at rest height
 * and update only the active fill threshold.
 */

const FULL_SPEED = 320
const MIN_REACH = 1.5
const FLAT = 0.002

function clamp(v: number, lo: number, hi: number): number {
  return Math.min(hi, Math.max(lo, v))
}

function smoothstep(s: number): number {
  return s * s * (3 - 2 * s)
}

function toPct(v: number, min: number, max: number): number {
  return max > min ? ((v - min) / (max - min)) * 100 : 0
}

function snapValue(v: number, min: number, max: number, step: number): number {
  if (!(max > min)) return min
  if (!(step > 0)) return clamp(v, min, max)
  const lastWhole = min + Math.floor(Number(((max - min) / step).toFixed(6))) * step
  const grid = clamp(Math.round((v - min) / step) * step + min, min, lastWhole)
  return Number(
    (lastWhole < max && Math.abs(v - max) <= Math.abs(v - grid) ? max : grid).toFixed(6),
  )
}

const props = withDefaults(
  defineProps<{
    modelValue?: number // controlled numeric value
    defaultValue?: number // initial uncontrolled value
    min?: number // inclusive lower bound
    max?: number // inclusive upper bound
    step?: number // snapping increment
    bars?: number // number of vertical track bars
    height?: number // ceiling height of raised wake bars in pixels
    restHeight?: number // bar height at rest in pixels
    gap?: number // spacing between bars in pixels
    fillColor?: string // color of lit bars up to the active value
    trackColor?: string // color of unlit bars
    crestColor?: string // optional tint applied to lifted wake bars
    sensitivity?: number // multiplier for velocity-driven wake lift
    reach?: number // half-width of the wake in bars at full speed
    skew?: number // directional asymmetry trailing behind movement
    showValue?: boolean // renders numeric readout beside the track
    formatValue?: (value: number) => string // custom value formatter
    disabled?: boolean // disables pointer and keyboard input
    ariaLabel?: string // accessible slider label
    className?: string // extra CSS classes
  }>(),
  {
    modelValue: undefined,
    defaultValue: 50,
    min: 0,
    max: 100,
    step: 1,
    bars: 32,
    height: 44,
    restHeight: 12,
    gap: 4,
    fillColor: 'rgb(var(--color-primary-500))',
    trackColor: 'var(--tr-color-border)',
    crestColor: '',
    sensitivity: 1,
    reach: 6,
    skew: 0.6,
    showValue: false,
    formatValue: undefined,
    disabled: false,
    ariaLabel: 'Value',
    className: '',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: number] // emitted on every committed value change
}>()

const rootRef = ref<HTMLElement | null>(null)
const trackRef = ref<HTMLElement | null>(null)
const handleRef = ref<HTMLButtonElement | null>(null)
const innerValue = ref(props.defaultValue)
const barEls: Array<HTMLElement | null> = []
const crestEls: Array<HTMLElement | null> = []

const currentValue = computed(() =>
  clamp(props.modelValue ?? innerValue.value, props.min, props.max),
)
const targetPct = computed(() => toPct(currentValue.value, props.min, props.max))
const restRatio = computed(() => Math.min(props.restHeight, props.height - 1) / props.height)
const formattedValue = computed(() =>
  props.formatValue ? props.formatValue(currentValue.value) : String(currentValue.value),
)

const rootStyle = computed<Record<string, string | number>>(() => ({
  '--ws-fill': props.fillColor,
  '--ws-track': props.trackColor,
  '--ws-crest': props.crestColor || props.fillColor,
  '--ws-height': `${props.height}px`,
  '--ws-gap': `${props.gap}px`,
  '--ws-rest': restRatio.value,
}))

let activePointerId: number | null = null
let simRaf = 0
let lastTime = 0
let headPct = targetPct.value
let headVel = 0
let smoothVel = 0
let lastAmp = 0

function setBarRef(index: number, el: HTMLElement | null): void {
  barEls[index] = el
}

function setCrestRef(index: number, el: HTMLElement | null): void {
  crestEls[index] = el
}

function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
  )
}

function paintBars(force = false): void {
  const reduced = prefersReducedMotion()
  const h = ((reduced ? targetPct.value : headPct) / 100) * Math.max(1, props.bars - 1)
  const v = reduced ? 0 : smoothVel
  const amp = smoothstep(clamp((Math.abs(v) * props.sensitivity) / FULL_SPEED, 0, 1))
  const dir = Math.sign(v) || 1
  const r = MIN_REACH + (props.reach - MIN_REACH) * amp
  const behind = r * (1 + props.skew)
  const ahead = r * (1 - 0.5 * props.skew)
  const lit = Math.round(h)
  const flat = !force && amp < FLAT && lastAmp < FLAT
  const rest = restRatio.value

  for (let i = 0; i < props.bars; i += 1) {
    const el = barEls[i]
    if (!el) continue
    const on = i <= lit ? 'true' : 'false'
    if (el.dataset.on !== on) el.dataset.on = on
    if (flat) continue
    const d = i - h
    const radius = d * dir < 0 ? behind : ahead
    const lift = Math.abs(d) < radius ? amp * Math.cos((Math.PI * d) / (2 * radius)) ** 2 : 0
    el.style.transform = `scaleY(${(rest + lift * (1 - rest)).toFixed(4)})`
    const crest = crestEls[i]
    if (crest) crest.style.opacity = lift.toFixed(3)
  }
  lastAmp = amp
}

function stepSim(now: number): void {
  const dt = lastTime ? Math.min(0.05, (now - lastTime) / 1000) : 1 / 60
  lastTime = now
  const w0 = 30
  const accel = w0 * w0 * (targetPct.value - headPct) - 2 * w0 * headVel
  headVel += accel * dt
  headPct += headVel * dt
  smoothVel += (headVel - smoothVel) * Math.min(1, dt * 14)
  paintBars(false)
  if (
    Math.abs(targetPct.value - headPct) < 0.05 &&
    Math.abs(headVel) < 0.2 &&
    Math.abs(smoothVel) < 0.5
  ) {
    headPct = targetPct.value
    headVel = 0
    smoothVel = 0
    paintBars(true)
    simRaf = 0
    lastTime = 0
    return
  }
  simRaf = requestAnimationFrame(stepSim)
}

function wakeSim(): void {
  if (!simRaf) simRaf = requestAnimationFrame(stepSim)
}

function commitValue(next: number): void {
  const clean = snapValue(next, props.min, props.max, props.step)
  if (clean === currentValue.value) return
  if (props.modelValue === undefined) innerValue.value = clean
  emit('update:modelValue', clean)
}

function commitFromClientX(clientX: number): void {
  const track = trackRef.value
  if (!track) return
  const rect = track.getBoundingClientRect()
  if (!rect.width) return
  const ratio = clamp((clientX - rect.left) / rect.width, 0, 1)
  commitValue(props.min + ratio * (props.max - props.min))
}

function onPointerDown(event: PointerEvent): void {
  if (props.disabled || activePointerId !== null) return
  activePointerId = event.pointerId
  try {
    ;(event.currentTarget as HTMLElement)?.setPointerCapture(event.pointerId)
  } catch {
    // Ignore pointer capture errors on synthetic events.
  }
  rootRef.value?.removeAttribute('data-instant')
  handleRef.value?.focus({ preventScroll: true })
  commitFromClientX(event.clientX)
}

function onPointerMove(event: PointerEvent): void {
  if (event.pointerId === activePointerId) commitFromClientX(event.clientX)
}

function endDrag(event: PointerEvent): void {
  if (event.pointerId !== activePointerId) return
  try {
    ;(event.currentTarget as HTMLElement)?.releasePointerCapture(event.pointerId)
  } catch {
    // Ignore release errors when pointer capture was already revoked.
  }
  activePointerId = null
}

function onKeyDown(event: KeyboardEvent): void {
  if (props.disabled) return
  const jumps: Record<string, number> = {
    ArrowRight: currentValue.value + props.step,
    ArrowUp: currentValue.value + props.step,
    ArrowLeft: currentValue.value - props.step,
    ArrowDown: currentValue.value - props.step,
    PageUp: currentValue.value + props.step * 10,
    PageDown: currentValue.value - props.step * 10,
    Home: props.min,
    End: props.max,
  }
  if (!(event.key in jumps)) return
  event.preventDefault()
  const clean = snapValue(jumps[event.key], props.min, props.max, props.step)
  rootRef.value?.setAttribute('data-instant', 'true')
  headPct = toPct(clean, props.min, props.max)
  headVel = 0
  smoothVel = 0
  commitValue(clean)
  paintBars(true)
}

watch(targetPct, () => {
  wakeSim()
})

onMounted(() => {
  paintBars(true)
})

onBeforeUnmount(() => {
  cancelAnimationFrame(simRaf)
})
</script>

<style scoped>
.wake-slider {
  display: inline-flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  color: inherit;
}

.wake-slider[aria-disabled='true'] {
  opacity: 0.5;
  pointer-events: none;
}

.wake-slider__track {
  position: relative;
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  gap: var(--ws-gap);
  height: var(--ws-height);
  min-height: 44px;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-tap-highlight-color: transparent;
}

@media (hover: hover) and (pointer: fine) {
  .wake-slider__track {
    cursor: grab;
  }

  .wake-slider__track:active {
    cursor: grabbing;
  }
}

.wake-slider__bar {
  position: relative;
  flex: 1 1 0;
  min-width: 0;
  height: var(--ws-height);
  border-radius: 9999px;
  background: var(--ws-track);
  transform: scaleY(var(--ws-rest));
  transform-origin: 50% 50%;
  transition: background-color 120ms ease;
}

.wake-slider__bar[data-on='true'] {
  background: var(--ws-fill);
}

.wake-slider[data-instant='true'] .wake-slider__bar {
  transition-duration: 0ms;
}

.wake-slider__crest {
  position: absolute;
  inset: 0;
  border-radius: inherit;
  background: var(--ws-crest);
  opacity: 0;
}

.wake-slider__handle {
  position: absolute;
  inset: 0;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: var(--radius-surface);
  background: transparent;
  outline: none;
  cursor: inherit;
  touch-action: none;
}

.wake-slider__value {
  min-width: 3ch;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  text-align: right;
  color: var(--tr-color-text-muted);
}

@media (prefers-reduced-motion: reduce) {
  .wake-slider__bar {
    transform: scaleY(var(--ws-rest)) !important;
  }
}
</style>
