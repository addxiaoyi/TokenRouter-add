<template>
  <div
    ref="chipRef"
    :class="['scrub-field', className]"
    :data-dirty="isDirty ? 'true' : 'false'"
    :data-dragging="dragging ? 'true' : 'false'"
    :data-typing="draft !== null ? 'true' : 'false'"
    :data-disabled="disabled ? 'true' : 'false'"
    :data-over="isOverBound ? 'true' : 'false'"
    :aria-disabled="disabled || undefined"
    :style="rootStyle"
    @pointerdown="handlePointerDown"
    @pointermove="handlePointerMove"
    @pointerup="endDrag(false)"
    @pointercancel="endDrag(true)"
    @lostpointercapture="endDrag(false)"
  >
    <span v-if="showFill" class="scrub-field__track" aria-hidden="true">
      <span class="scrub-field__fill" :style="{ transform: `scaleX(${fillRatio})` }" />
    </span>
    <label :for="inputId" class="scrub-field__handle" @click="handleLabelClick">
      {{ label }}
    </label>
    <input
      ref="inputRef"
      :id="inputId"
      class="scrub-field__input"
      type="text"
      inputmode="decimal"
      role="spinbutton"
      :aria-valuenow="currentValue"
      :aria-valuemin="min"
      :aria-valuemax="max"
      :aria-valuetext="`${formatValue(currentValue)}${suffix ? ` ${suffix}` : ''}`"
      :value="draft !== null ? draft : formatValue(displayValue)"
      :disabled="disabled"
      @focus="handleFocus"
      @input="handleTextInput"
      @keydown="handleKeyDown"
      @blur="handleBlur"
    />
    <span v-if="suffix" class="scrub-field__suffix" aria-hidden="true">{{ suffix }}</span>
    <span v-if="showDelta" ref="ghostRef" class="scrub-field__ghost" aria-hidden="true" />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'

/**
 * ScrubField.vue implements a compact numeric chip that supports horizontal pointer scrubbing
 * with soft logarithmic rubber-banding past bounds, Shift/Alt coarse and fine multipliers, a
 * floating signed-delta pill, and click-without-drag direct keyboard typing.
 *
 * The chip maintains a continuous `displayValue` alongside the clamped `modelValue` so dragging
 * past `min` or `max` leans the control softly and snaps back cleanly on release. Pressing
 * Escape during a scrub reverts to the pre-drag baseline without emitting `commit`.
 */

const LEAN_PX = 4
const SIZES = {
  sm: { height: 28, font: 12, radius: 4, width: 108 },
  md: { height: 34, font: 13, radius: 4, width: 132 },
  lg: { height: 42, font: 15, radius: 4, width: 164 },
} as const

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function decimalsOf(n: number): number {
  const s = String(n)
  const idx = s.indexOf('.')
  return idx < 0 ? 0 : s.length - idx - 1
}

export type ScrubFieldSize = keyof typeof SIZES

const props = withDefaults(
  defineProps<{
    label?: string // field name shown on the drag handle
    suffix?: string // optional unit suffix after the value
    modelValue?: number // controlled numeric value
    defaultValue?: number // initial value and dirty baseline
    min?: number // inclusive lower bound
    max?: number // inclusive upper bound
    step?: number // base increment granularity
    size?: ScrubFieldSize // chip height and width preset
    sensitivity?: number // pixels of horizontal travel per step
    rubberReach?: number // percent of range permitted for rubber-band overshoot
    coarseMultiplier?: number // Shift / PageUp multiplier
    fineMultiplier?: number // Alt / Option precision multiplier
    showDelta?: boolean // displays signed delta pill while dragging
    showDirty?: boolean // highlights border when value differs from defaultValue
    showFill?: boolean // draws proportional background fill bar
    accent?: string // fill band and delta pill accent color
    chipColor?: string // chip surface background color
    disabled?: boolean // disables scrubbing and typing
    className?: string // extra CSS classes
  }>(),
  {
    label: 'Value',
    suffix: '',
    modelValue: undefined,
    defaultValue: 0,
    min: 0,
    max: 100,
    step: 1,
    size: 'md',
    sensitivity: 2,
    rubberReach: 8,
    coarseMultiplier: 10,
    fineMultiplier: 0.1,
    showDelta: true,
    showDirty: false,
    showFill: true,
    accent: 'rgb(var(--color-primary-500))',
    chipColor: 'var(--tr-color-surface)',
    disabled: false,
    className: '',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: number] // emitted on every value change
  commit: [value: number] // emitted on pointer release, key step, or input blur
}>()

const inputId = useId()
const chipRef = ref<HTMLElement | null>(null)
const inputRef = ref<HTMLInputElement | null>(null)
const ghostRef = ref<HTMLElement | null>(null)
const innerValue = ref(clamp(props.modelValue ?? props.defaultValue, props.min, props.max))
const displayValue = ref(innerValue.value)
const dragging = ref(false)
const draft = ref<string | null>(null)

interface DragState {
  pointerId: number
  startX: number
  raw: number
  mult: number
  moved: boolean
  before: number
  slack: number
  left: number
}

let drag: DragState | null = null
let movedRecently = false
let snapRaf = 0

const currentValue = computed(() =>
  props.modelValue !== undefined ? clamp(props.modelValue, props.min, props.max) : innerValue.value,
)
const baseDecimals = computed(() => decimalsOf(props.step))
const fineDecimals = computed(() =>
  Math.min(6, baseDecimals.value + decimalsOf(props.fineMultiplier)),
)
const preset = computed(() => SIZES[props.size] ?? SIZES.md)
const reach = computed(
  () => (props.rubberReach / 100) * Math.max(props.max - props.min, Number.EPSILON),
)
const isOverBound = computed(() => displayValue.value < props.min || displayValue.value > props.max)
const isDirty = computed(() => props.showDirty && currentValue.value !== props.defaultValue)

const fillRatio = computed(() => {
  const clamped = clamp(displayValue.value, props.min, props.max)
  return (clamped - props.min) / Math.max(props.max - props.min, Number.EPSILON)
})

const leanPx = computed(() => {
  if (!reach.value) return 0
  const clamped = clamp(displayValue.value, props.min, props.max)
  return clamp((displayValue.value - clamped) / reach.value, -1, 1) * LEAN_PX
})

const rootStyle = computed<Record<string, string>>(() => ({
  '--sf-accent': props.accent,
  '--sf-chip': props.chipColor,
  '--sf-h': `${preset.value.height}px`,
  '--sf-fs': `${preset.value.font}px`,
  '--sf-r': `${preset.value.radius}px`,
  '--sf-w': `${preset.value.width}px`,
  transform: `translateX(${leanPx.value.toFixed(2)}px)`,
}))

function formatValue(v: number): string {
  const scaled = v * 10 ** baseDecimals.value
  return v.toFixed(
    Math.abs(scaled - Math.round(scaled)) < 1e-6 ? baseDecimals.value : fineDecimals.value,
  )
}

function bend(over: number): number {
  return reach.value ? Math.sign(over) * reach.value * Math.log1p(Math.abs(over) / reach.value) : 0
}

function unbend(over: number): number {
  return reach.value ? Math.sign(over) * reach.value * Math.expm1(Math.abs(over) / reach.value) : 0
}

function toShown(raw: number): number {
  const c = clamp(raw, props.min, props.max)
  return c + bend(raw - c)
}

function toRaw(shown: number): number {
  const c = clamp(shown, props.min, props.max)
  return c + unbend(shown - c)
}

function multiplierOf(event: PointerEvent | KeyboardEvent): number {
  return event.shiftKey ? props.coarseMultiplier : event.altKey ? props.fineMultiplier : 1
}

function updateValue(next: number): number {
  const snappedValue = clamp(Number(next.toFixed(fineDecimals.value)), props.min, props.max)
  if (snappedValue === currentValue.value) return snappedValue
  innerValue.value = snappedValue
  emit('update:modelValue', snappedValue)
  return snappedValue
}

function snapDisplayTo(target: number): void {
  cancelAnimationFrame(snapRaf)
  const from = displayValue.value
  const start = performance.now()
  const step = (now: number) => {
    const t = Math.min(1, (now - start) / 260)
    displayValue.value = from + (target - from) * (1 - Math.pow(1 - t, 3))
    if (t < 1) snapRaf = requestAnimationFrame(step)
    else snapRaf = 0
  }
  snapRaf = requestAnimationFrame(step)
}

function handleEscapeKey(event: KeyboardEvent): void {
  if (event.key === 'Escape') endDrag(true)
}

function handlePointerDown(event: PointerEvent): void {
  if (props.disabled || drag || event.button !== 0 || draft.value !== null) return
  if (event.pointerType !== 'touch') event.preventDefault()
  cancelAnimationFrame(snapRaf)
  movedRecently = false
  drag = {
    pointerId: event.pointerId,
    startX: event.clientX,
    raw: toRaw(displayValue.value),
    mult: multiplierOf(event),
    moved: false,
    before: currentValue.value,
    slack: event.pointerType === 'touch' ? 8 : 3,
    left: chipRef.value ? chipRef.value.getBoundingClientRect().left : 0,
  }
  try {
    ;(event.currentTarget as HTMLElement)?.setPointerCapture(event.pointerId)
  } catch {
    // Ignore pointer capture errors on synthetic test events.
  }
  window.addEventListener('keydown', handleEscapeKey)
}

function handlePointerMove(event: PointerEvent): void {
  if (!drag || event.pointerId !== drag.pointerId) return
  if (!drag.moved) {
    if (Math.abs(event.clientX - drag.startX) < drag.slack) return
    drag.moved = true
    movedRecently = true
    drag.startX = event.clientX
    dragging.value = true
    document.documentElement.style.cursor = 'ew-resize'
  }
  const m = multiplierOf(event)
  if (m !== drag.mult) {
    drag.mult = m
    drag.raw = toRaw(displayValue.value)
    drag.startX = event.clientX
  }
  const raw =
    drag.raw + Math.round((event.clientX - drag.startX) / props.sensitivity) * props.step * m
  const shown = toShown(raw)
  displayValue.value = shown
  updateValue(raw)
  if (ghostRef.value) {
    const delta = shown - drag.before
    ghostRef.value.style.translate = `calc(${event.clientX - drag.left}px - 50%) -100%`
    ghostRef.value.textContent = `${delta < 0 ? '-' : '+'}${formatValue(Math.abs(delta))}`
  }
}

function endDrag(cancel: boolean): void {
  if (!drag) return
  const active = drag
  drag = null
  dragging.value = false
  document.documentElement.style.cursor = ''
  window.removeEventListener('keydown', handleEscapeKey)
  if (cancel) {
    updateValue(active.before)
    displayValue.value = active.before
    return
  }
  if (!active.moved) {
    inputRef.value?.focus()
    return
  }
  const bound = clamp(displayValue.value, props.min, props.max)
  if (displayValue.value !== bound) snapDisplayTo(bound)
  if (currentValue.value !== active.before) emit('commit', currentValue.value)
}

function handleLabelClick(event: MouseEvent): void {
  if (movedRecently) event.preventDefault()
}

function handleFocus(event: FocusEvent): void {
  const target = event.target as HTMLInputElement
  draft.value = target.value
  target.select()
}

function handleTextInput(event: Event): void {
  draft.value = (event.target as HTMLInputElement).value
}

function handleKeyDown(event: KeyboardEvent): void {
  const parsed = draft.value !== null && draft.value.trim() !== '' ? Number(draft.value) : NaN
  const from = Number.isNaN(parsed) ? currentValue.value : parsed
  const deltas: Record<string, number> = {
    ArrowUp: props.step * multiplierOf(event),
    ArrowDown: -props.step * multiplierOf(event),
    PageUp: props.step * props.coarseMultiplier,
    PageDown: -props.step * props.coarseMultiplier,
  }
  const delta = deltas[event.key]
  if (delta !== undefined || event.key === 'Home' || event.key === 'End') {
    event.preventDefault()
    draft.value = null
    const next = updateValue(
      delta !== undefined ? from + delta : event.key === 'Home' ? props.min : props.max,
    )
    displayValue.value = next
    emit('commit', next)
  } else if (event.key === 'Enter') {
    event.preventDefault()
    ;(event.currentTarget as HTMLInputElement).blur()
  } else if (event.key === 'Escape') {
    event.preventDefault()
    draft.value = null
    ;(event.currentTarget as HTMLInputElement).blur()
  }
}

function handleBlur(): void {
  const n = draft.value === null ? NaN : parseFloat(draft.value.replace(/[^\d.-]/g, ''))
  if (!Number.isNaN(n)) {
    const next = updateValue(n)
    emit('commit', next)
    displayValue.value = next
  } else {
    displayValue.value = currentValue.value
  }
  draft.value = null
}

watch(
  () => props.modelValue,
  (next) => {
    if (next !== undefined && !drag) {
      const clamped = clamp(next, props.min, props.max)
      innerValue.value = clamped
      displayValue.value = clamped
    }
  },
)

onBeforeUnmount(() => {
  cancelAnimationFrame(snapRaf)
  document.documentElement.style.cursor = ''
  window.removeEventListener('keydown', handleEscapeKey)
})
</script>

<style scoped>
.scrub-field {
  --sf-accent: rgb(var(--color-primary-500));
  --sf-chip: var(--tr-color-surface);
  --sf-h: 34px;
  --sf-fs: 13px;
  --sf-r: 4px;
  --sf-w: 132px;
  --sf-ease-out: cubic-bezier(0.23, 1, 0.32, 1);

  position: relative;
  isolation: isolate;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  width: var(--sf-w);
  height: var(--sf-h);
  padding: 0 8px 0 4px;
  border-radius: var(--sf-r);
  border: 1px solid var(--tr-color-border);
  background: var(--sf-chip);
  color: var(--tr-color-text);
  font-family: inherit;
  font-size: var(--sf-fs);
  line-height: 1;
  cursor: ew-resize;
  touch-action: pan-y;
  user-select: none;
  -webkit-user-select: none;
  -webkit-tap-highlight-color: transparent;
  transition:
    background-color 200ms ease,
    border-color 200ms ease;
}

.scrub-field[data-dirty='true'] {
  border-color: color-mix(in srgb, var(--sf-accent) 60%, transparent);
}

.scrub-field[data-typing='true'] {
  border-color: var(--sf-accent);
  cursor: text;
}

.scrub-field__track {
  position: absolute;
  inset: 0;
  z-index: -1;
  border-radius: inherit;
  overflow: hidden;
  pointer-events: none;
}

.scrub-field__fill {
  position: absolute;
  inset: 0;
  background: color-mix(in srgb, var(--sf-accent) 14%, transparent);
  transform-origin: left center;
}

.scrub-field[data-disabled='true'] {
  opacity: 0.5;
  cursor: default;
}

.scrub-field__handle {
  display: inline-flex;
  align-items: center;
  height: 100%;
  padding: 0 6px;
  color: var(--tr-color-text-muted);
  font-weight: 500;
  white-space: nowrap;
  cursor: inherit;
  transition: color 120ms ease;
}

.scrub-field[data-dragging='true'] .scrub-field__handle {
  color: var(--tr-color-text);
}

.scrub-field__input {
  flex: 1;
  width: 100%;
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
  outline: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  text-align: right;
  cursor: inherit;
}

.scrub-field[data-typing='true'] .scrub-field__input {
  cursor: text;
}

.scrub-field__suffix {
  color: var(--tr-color-text-muted);
  font-weight: 500;
}

.scrub-field__ghost {
  position: absolute;
  top: -6px;
  left: 0;
  translate: 0 -100%;
  padding: 2px 7px;
  border-radius: 9999px;
  background: var(--tr-color-brand);
  color: var(--tr-color-brand-contrast);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.4;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  pointer-events: none;
  opacity: 0;
  scale: 0.95;
  transition:
    opacity 125ms var(--sf-ease-out),
    scale 125ms var(--sf-ease-out);
}

.scrub-field[data-dragging='true'] .scrub-field__ghost {
  opacity: 1;
  scale: 1;
}
</style>
