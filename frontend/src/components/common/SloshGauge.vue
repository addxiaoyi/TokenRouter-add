<template>
  <div
    ref="rootRef"
    :class="['slosh-gauge', className]"
    :role="interactive ? 'slider' : 'meter'"
    :tabindex="interactive && !disabled ? 0 : undefined"
    :aria-label="ariaLabel"
    :aria-valuemin="0"
    :aria-valuemax="100"
    :aria-valuenow="roundedLevel"
    :aria-orientation="interactive ? 'vertical' : undefined"
    :aria-disabled="disabled || undefined"
    :data-interactive="interactive ? 'true' : 'false'"
    :data-held="held ? 'true' : 'false'"
    :data-disabled="disabled ? 'true' : 'false'"
    :style="rootStyle"
    @pointerdown="handlePointerDown"
    @pointermove="handlePointerMove"
    @pointerup="handlePointerUp"
    @pointercancel="handlePointerUp"
    @lostpointercapture="handlePointerUp"
    @keydown="handleKeyDown"
  >
    <span v-if="showValue" class="slosh-gauge__value" aria-hidden="true">
      {{ readout }}
    </span>
    <div ref="liquidRef" class="slosh-gauge__liquid" aria-hidden="true">
      <span v-if="showValue" class="slosh-gauge__value">{{ readout }}</span>
    </div>
    <div v-if="ticks > 0" class="slosh-gauge__ticks" aria-hidden="true" />
    <div
      v-if="interactive && !disabled"
      ref="markerRef"
      class="slosh-gauge__marker"
      aria-hidden="true"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

/**
 * SloshGauge.vue renders a vertical liquid-physics quota or level meter with a dual-layer
 * inverted-ink readout. A damped spring integrator tilts the liquid surface proportionally to
 * vertical velocity and rebounds softly off top and bottom walls when `splash` is nonzero.
 *
 * When `interactive` is true, dragging or stepping with arrow keys adjusts the level between
 * 0 and 100 and emits `update:modelValue`. Reduced-motion preferences keep the surface flat
 * while retaining smooth level updates.
 */

const STEP_DT = 1 / 120
const DT_MAX = 0.05
const TILT_GAIN = 0.07
const TILT_MAX = 30

function clamp(v: number, lo: number, hi: number): number {
  return Math.min(hi, Math.max(lo, v))
}

function contrastInk(hex: string): string {
  const raw = hex.replace('#', '')
  if (!/^[0-9a-fA-F]{3,6}$/.test(raw)) return '#faf9f5'
  const full = raw.length === 3 ? [...raw].map((ch) => ch + ch).join('') : raw.slice(0, 6)
  const n = parseInt(full, 16)
  const yiq = (((n >> 16) & 255) * 299 + ((n >> 8) & 255) * 587 + (n & 255) * 114) / 1000
  return yiq >= 150 ? '#141413' : '#faf9f5'
}

const props = withDefaults(
  defineProps<{
    modelValue?: number // controlled 0..100 fill level
    defaultValue?: number // initial uncontrolled level
    interactive?: boolean // enables vertical dragging and keyboard stepping
    showValue?: boolean // renders inverted-ink numeric readout
    disabled?: boolean // disables interaction while allowing passive animation
    liquidColor?: string // liquid fill color
    glassColor?: string // outer tank surface color
    width?: number // tank width in pixels
    height?: number // tank height in pixels
    radius?: number // corner radius in pixels
    ticks?: number // right-edge graduation count
    viscosity?: number // 0 rigid; higher overshoots and settles slower
    tilt?: number // surface lean per unit velocity
    splash?: number // wall rebound restitution
    unit?: string // readout unit suffix
    ariaLabel?: string // accessible meter or slider name
    className?: string // extra CSS classes
  }>(),
  {
    modelValue: undefined,
    defaultValue: 60,
    interactive: false,
    showValue: true,
    disabled: false,
    liquidColor: '#c96442',
    glassColor: 'var(--tr-color-surface)',
    width: 76,
    height: 148,
    radius: 6,
    ticks: 4,
    viscosity: 0.15,
    tilt: 0.45,
    splash: 0.35,
    unit: '%',
    ariaLabel: 'Level',
    className: '',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: number] // emitted when interactive user adjusts level
}>()

const rootRef = ref<HTMLElement | null>(null)
const liquidRef = ref<HTMLElement | null>(null)
const markerRef = ref<HTMLElement | null>(null)
const held = ref(false)
const targetLevel = ref(clamp(props.modelValue ?? props.defaultValue, 0, 100))

let x = targetLevel.value
let vel = 0
let raf = 0
let lastNow = 0
let activePointerId: number | null = null

const roundedLevel = computed(() => Math.round(targetLevel.value))
const readout = computed(() => `${roundedLevel.value}${props.unit}`)
const resolvedRadius = computed(() => Math.min(props.radius, props.width / 2, props.height / 2))

const rootStyle = computed<Record<string, string | number>>(() => ({
  '--sg-w': `${props.width}px`,
  '--sg-h': `${props.height}px`,
  '--sg-r': `${resolvedRadius.value}px`,
  '--sg-glass': props.glassColor,
  '--sg-liquid': props.liquidColor,
  '--sg-on-liquid': contrastInk(props.liquidColor),
  '--sg-ticks': props.ticks,
  '--sg-font': `${clamp(Math.round(props.width * 0.18), 12, 18)}px`,
}))

function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
  )
}

function paint(): void {
  const reduced = prefersReducedMotion()
  const theta = reduced ? 0 : clamp(props.tilt * vel * TILT_GAIN, -TILT_MAX, TILT_MAX)
  const lean = (Math.tan((theta * Math.PI) / 180) * props.width) / 2
  const top = 100 - x
  if (liquidRef.value) {
    liquidRef.value.style.clipPath = `polygon(0 calc(${top.toFixed(2)}% + ${lean.toFixed(2)}px), 100% calc(${top.toFixed(2)}% - ${lean.toFixed(2)}px), 100% 100%, 0 100%)`
  }
  if (markerRef.value) {
    markerRef.value.style.transform = `translateY(${(((100 - targetLevel.value) * props.height) / 100).toFixed(2)}px)`
  }
}

function tick(now: number): void {
  const dt = lastNow ? Math.min((now - lastNow) / 1000, DT_MAX) : STEP_DT
  lastNow = now
  const reduced = prefersReducedMotion()
  if (props.viscosity <= 0) {
    x = targetLevel.value
    vel = 0
  } else {
    const k = 1224 - 1044 * props.viscosity
    const zeta = reduced ? 1 : 0.26 - 0.17 * props.viscosity
    const c = 2 * zeta * Math.sqrt(k)
    const rest = reduced ? 0 : props.splash
    const steps = Math.ceil(dt / STEP_DT)
    const h = dt / steps
    for (let i = 0; i < steps; i += 1) {
      vel = vel * Math.exp(-c * h) + k * (targetLevel.value - x) * h
      x += vel * h
      if (x > 100) {
        x = 100
        vel = -vel * rest
      } else if (x < 0) {
        x = 0
        vel = -vel * rest
      }
    }
    if (!held.value && Math.abs(targetLevel.value - x) < 0.05 && Math.abs(vel) < 2) {
      x = targetLevel.value
      vel = 0
    }
  }
  paint()
  if (!held.value && x === targetLevel.value && vel === 0) {
    raf = 0
    lastNow = 0
    return
  }
  raf = requestAnimationFrame(tick)
}

function wake(): void {
  if (!raf) raf = requestAnimationFrame(tick)
}

function updateFromPointer(clientY: number): void {
  const rect = rootRef.value?.getBoundingClientRect()
  if (!rect || rect.height <= 0) return
  const next = Math.round(clamp(((rect.bottom - clientY) / rect.height) * 100, 0, 100))
  if (next !== roundedLevel.value) {
    targetLevel.value = next
    emit('update:modelValue', next)
    wake()
  }
}

function handlePointerDown(event: PointerEvent): void {
  if (!props.interactive || props.disabled || event.button !== 0) return
  activePointerId = event.pointerId
  held.value = true
  try {
    ;(event.currentTarget as HTMLElement)?.setPointerCapture(event.pointerId)
  } catch {
    // Ignore pointer capture errors on synthetic events.
  }
  updateFromPointer(event.clientY)
}

function handlePointerMove(event: PointerEvent): void {
  if (event.pointerId === activePointerId) updateFromPointer(event.clientY)
}

function handlePointerUp(event: PointerEvent): void {
  if (event.pointerId !== activePointerId) return
  activePointerId = null
  held.value = false
  wake()
}

function handleKeyDown(event: KeyboardEvent): void {
  if (!props.interactive || props.disabled) return
  const step = event.shiftKey ? 10 : 2
  const map: Record<string, number> = {
    ArrowUp: targetLevel.value + step,
    ArrowRight: targetLevel.value + step,
    ArrowDown: targetLevel.value - step,
    ArrowLeft: targetLevel.value - step,
    Home: 0,
    End: 100,
  }
  if (!(event.key in map)) return
  event.preventDefault()
  const next = Math.round(clamp(map[event.key], 0, 100))
  targetLevel.value = next
  x = next
  vel = 0
  paint()
  emit('update:modelValue', next)
}

watch(
  () => props.modelValue,
  (next) => {
    if (next !== undefined && !held.value) {
      targetLevel.value = clamp(next, 0, 100)
      wake()
    }
  },
)

onMounted(() => {
  paint()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(raf)
})
</script>

<style scoped>
.slosh-gauge {
  position: relative;
  display: inline-block;
  box-sizing: border-box;
  width: var(--sg-w);
  height: var(--sg-h);
  border-radius: var(--sg-r);
  border: 1px solid var(--tr-color-border);
  overflow: clip;
  isolation: isolate;
  background: var(--sg-glass);
  color: var(--tr-color-text);
  font-size: var(--sg-font);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  outline: none;
  user-select: none;
  -webkit-user-select: none;
}

.slosh-gauge[data-interactive='true'] {
  cursor: ns-resize;
  touch-action: none;
}

.slosh-gauge[data-disabled='true'] {
  opacity: 0.5;
  cursor: not-allowed;
}

.slosh-gauge__value {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  color: color-mix(in srgb, currentColor 65%, transparent);
  pointer-events: none;
}

.slosh-gauge__liquid {
  position: absolute;
  inset: 0;
  background: var(--sg-liquid);
  clip-path: polygon(0 100%, 100% 100%, 100% 100%, 0 100%);
}

.slosh-gauge__liquid .slosh-gauge__value {
  color: var(--sg-on-liquid);
}

.slosh-gauge__ticks {
  position: absolute;
  right: 0;
  bottom: 0;
  width: 22%;
  height: 100%;
  background-image: linear-gradient(
    to top,
    color-mix(in srgb, currentColor 22%, transparent) 0 1px,
    transparent 1px
  );
  background-size: 100% calc(100% / var(--sg-ticks));
  background-repeat: repeat-y;
  background-position: bottom;
  pointer-events: none;
}

.slosh-gauge__marker {
  position: absolute;
  top: 0;
  right: 10%;
  left: 10%;
  height: 2px;
  margin-top: -1px;
  background: currentColor;
  opacity: 0;
  transition: opacity 150ms ease;
  pointer-events: none;
}

.slosh-gauge[data-held='true'] .slosh-gauge__marker {
  opacity: 1;
}
</style>
