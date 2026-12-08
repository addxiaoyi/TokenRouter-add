<template>
  <span
    :class="['status-mark', className]"
    :data-status="status"
    :data-indeterminate="indeterminate ? '' : undefined"
    :data-strike="strike ? '' : undefined"
    :style="rootStyle"
  >
    <svg
      class="status-mark__glyph"
      viewBox="0 0 24 24"
      :width="size"
      :height="size"
      :role="hasLabel ? undefined : 'img'"
      :aria-label="hasLabel ? undefined : spokenText"
      :aria-hidden="hasLabel || undefined"
    >
      <circle
        class="status-mark__track"
        cx="12"
        cy="12"
        :r="ringRadius"
        transform="rotate(-90 12 12)"
      />
      <circle
        ref="ringRef"
        class="status-mark__ring"
        cx="12"
        cy="12"
        :r="ringRadius"
        transform="rotate(-90 12 12)"
      />
      <path class="status-mark__check" :d="CHECK_PATH" pathLength="1" />
      <path class="status-mark__cross" :d="CROSS_PATH" pathLength="1" />
    </svg>
    <span v-if="hasLabel" class="status-mark__sr">{{ spokenText }}: </span>
    <span v-if="hasLabel" class="status-mark__label">
      {{ label }}
      <span class="status-mark__strike" aria-hidden="true" />
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

/**
 * StatusMark.vue renders an in-place morphing SVG lifecycle glyph across pending, running,
 * done, failed, and cancelled states. Idle and cancelled states draw a segmented dashed ring
 * that fuses smoothly into a spinning or determinate progress arc when running, then draws
 * a check or cross stroke with an optional label strikethrough on completion.
 *
 * Dash geometry and rotation animate via requestAnimationFrame without third-party motion
 * runtimes, honoring `prefers-reduced-motion` by jumping stroke geometry immediately and
 * switching the indeterminate spinner to a calm opacity breath.
 */

const CHECK_PATH = 'M7.5 12.25 10.5 15.25 16.75 8.75'
const CROSS_PATH = 'M8.5 8.5 15.5 15.5M15.5 8.5 8.5 15.5'
const IDLE_DASH = 0.3
const STATUS_TEXT: Record<StatusMarkState, string> = {
  pending: 'Pending',
  running: 'In progress',
  done: 'Completed',
  failed: 'Failed',
  cancelled: 'Cancelled',
}

export type StatusMarkState = 'pending' | 'running' | 'done' | 'failed' | 'cancelled'

const props = withDefaults(
  defineProps<{
    status?: StatusMarkState // lifecycle state controlling glyph morph
    progress?: number // optional 0..1 determinate progress while running
    label?: string // optional text beside the glyph
    color?: string // base ink for ring, arc, and label
    doneColor?: string // color for completed ring and checkmark
    errorColor?: string // color for failed ring and cross
    size?: number // glyph width and height in pixels
    strokeWidth?: number // stroke thickness in the 24-unit viewBox
    dashes?: number // segment count for the idle dashed ring
    fontSize?: number // label font size in pixels
    spinDuration?: number // milliseconds per revolution while indeterminate
    arcLength?: number // fraction of ring covered by indeterminate arc
    drawDuration?: number // milliseconds to draw check or cross stroke
    fillOpacity?: number // interior wash opacity on finished ring
    strike?: boolean // strikes label through when done
    strikeDelay?: number // delay in milliseconds before strike wipes in
    className?: string // extra CSS classes
  }>(),
  {
    status: 'pending',
    progress: undefined,
    label: undefined,
    color: 'currentColor',
    doneColor: '#047857',
    errorColor: '#b53333',
    size: 18,
    strokeWidth: 2,
    dashes: 8,
    fontSize: 13,
    spinDuration: 1100,
    arcLength: 0.68,
    drawDuration: 240,
    fillOpacity: 0.08,
    strike: false,
    strikeDelay: 60,
    className: '',
  },
)

const ringRef = ref<SVGCircleElement | null>(null)
const ringRadius = computed(() => 10 - props.strokeWidth / 2)
const circumference = computed(() => 2 * Math.PI * ringRadius.value)
const period = computed(() => circumference.value / Math.max(1, props.dashes))
const determinate = computed(
  () =>
    props.status === 'running' &&
    typeof props.progress === 'number' &&
    Number.isFinite(props.progress),
)
const indeterminate = computed(() => props.status === 'running' && !determinate.value)
const solid = computed(
  () => props.status === 'running' || props.status === 'done' || props.status === 'failed',
)
const targetArc = computed(() => {
  if (indeterminate.value) return props.arcLength
  if (determinate.value) return Math.min(1, Math.max(0, props.progress ?? 0))
  return 1
})
const hasLabel = computed(
  () => props.label !== undefined && props.label !== null && props.label !== '',
)
const spokenText = computed(() => {
  const base = STATUS_TEXT[props.status]
  if (!determinate.value) return base
  return `${base}, ${Math.round(Math.min(1, Math.max(0, props.progress ?? 0)) * 100)}%`
})

const rootStyle = computed<Record<string, string | number>>(() => ({
  '--sm-size': `${props.size}px`,
  '--sm-stroke': props.strokeWidth,
  '--sm-color': props.color,
  '--sm-done': props.doneColor,
  '--sm-error': props.errorColor,
  '--sm-fill': props.fillOpacity,
  '--sm-font': `${props.fontSize}px`,
  '--sm-draw': `${props.drawDuration}ms`,
  '--sm-strike-delay': `${120 + props.strikeDelay}ms`,
}))

let modeVal = solid.value ? 1 : 0
let arcVal = targetArc.value
let travelVal = 0
let animRaf = 0
let lastFrame = 0

function applyStroke(): void {
  const ring = ringRef.value
  if (!ring) return
  const C = circumference.value
  const P = period.value
  const dash = IDLE_DASH * P + (arcVal * C - IDLE_DASH * P) * modeVal
  const gap = (1 - IDLE_DASH) * P + ((1 - arcVal) * C - (1 - IDLE_DASH) * P) * modeVal
  ring.setAttribute(
    'stroke-dasharray',
    `${Math.max(0, dash).toFixed(2)} ${Math.max(0, gap).toFixed(2)}`,
  )
  ring.setAttribute('stroke-dashoffset', travelVal.toFixed(2))
}

function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
  )
}

function tick(now: number): void {
  const dt = lastFrame ? Math.min(0.05, (now - lastFrame) / 1000) : 1 / 60
  lastFrame = now
  const targetMode = solid.value ? 1 : 0
  const alpha = Math.min(1, dt * 12)
  modeVal += (targetMode - modeVal) * alpha
  arcVal += (targetArc.value - arcVal) * alpha
  if (indeterminate.value) {
    travelVal -= (circumference.value * dt * 1000) / Math.max(200, props.spinDuration)
    if (travelVal <= -circumference.value) travelVal += circumference.value
  } else {
    travelVal *= 1 - alpha
  }
  applyStroke()
  const settled =
    !indeterminate.value &&
    Math.abs(targetMode - modeVal) < 0.005 &&
    Math.abs(targetArc.value - arcVal) < 0.005 &&
    Math.abs(travelVal) < 0.1
  if (settled) {
    modeVal = targetMode
    arcVal = targetArc.value
    travelVal = 0
    applyStroke()
    animRaf = 0
    lastFrame = 0
    return
  }
  animRaf = requestAnimationFrame(tick)
}

function syncAnimation(): void {
  if (prefersReducedMotion()) {
    cancelAnimationFrame(animRaf)
    animRaf = 0
    modeVal = solid.value ? 1 : 0
    arcVal = targetArc.value
    travelVal = 0
    applyStroke()
    return
  }
  if (!animRaf) {
    lastFrame = 0
    animRaf = requestAnimationFrame(tick)
  }
}

watch([() => props.status, () => props.progress, circumference, period], () => {
  syncAnimation()
})

onMounted(() => {
  applyStroke()
  syncAnimation()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(animRaf)
})
</script>

<style scoped>
.status-mark {
  --sm-muted: 0.55;
  --sm-check-delay: 120ms;
  --sm-label-o: 0.85;
  --sm-ease-out: cubic-bezier(0.23, 1, 0.32, 1);

  position: relative;
  display: inline-flex;
  align-items: center;
  gap: calc(var(--sm-size) * 0.45);
  vertical-align: middle;
  line-height: 1;
}

.status-mark__glyph {
  flex: none;
  overflow: visible;
  color: var(--sm-color);
  transition: color 200ms ease;
}

.status-mark[data-status='done'] .status-mark__glyph {
  color: var(--sm-done);
}

.status-mark[data-status='failed'] .status-mark__glyph {
  color: var(--sm-error);
}

.status-mark__track {
  fill: currentColor;
  stroke: currentColor;
  stroke-width: var(--sm-stroke);
  fill-opacity: 0;
  stroke-opacity: 0;
  transition:
    fill-opacity 180ms ease,
    stroke-opacity 200ms ease;
}

.status-mark[data-status='running'] .status-mark__track {
  stroke-opacity: 0.2;
}

.status-mark[data-status='done'] .status-mark__track,
.status-mark[data-status='failed'] .status-mark__track {
  fill-opacity: var(--sm-fill);
}

.status-mark__ring {
  fill: none;
  stroke: currentColor;
  stroke-width: var(--sm-stroke);
  stroke-linecap: round;
  opacity: var(--sm-muted);
  transition: opacity 200ms ease;
}

.status-mark[data-status='running'] .status-mark__ring,
.status-mark[data-status='done'] .status-mark__ring,
.status-mark[data-status='failed'] .status-mark__ring {
  opacity: 1;
}

.status-mark__check,
.status-mark__cross {
  fill: none;
  stroke: currentColor;
  stroke-width: var(--sm-stroke);
  stroke-linecap: round;
  stroke-linejoin: round;
  stroke-dasharray: 1 2;
  stroke-dashoffset: 1.05;
  opacity: 0;
  transition:
    stroke-dashoffset 160ms var(--sm-ease-out),
    opacity 0ms linear 160ms;
}

.status-mark[data-status='done'] .status-mark__check,
.status-mark[data-status='failed'] .status-mark__cross,
.status-mark[data-status='cancelled'] .status-mark__cross {
  stroke-dashoffset: 0;
  opacity: 1;
  transition:
    stroke-dashoffset var(--sm-draw) var(--sm-ease-out) var(--sm-check-delay),
    opacity 0ms linear var(--sm-check-delay);
}

.status-mark__label {
  position: relative;
  color: var(--sm-color);
  font-size: var(--sm-font);
  line-height: 1.25;
  opacity: var(--sm-label-o);
  transition: opacity 200ms ease;
}

.status-mark[data-status='running'],
.status-mark[data-status='failed'] {
  --sm-label-o: 1;
}

.status-mark[data-status='done'] {
  --sm-label-o: 0.85;
}

.status-mark[data-status='cancelled'] {
  --sm-label-o: 0.6;
}

.status-mark__strike {
  position: absolute;
  top: 50%;
  right: 0;
  left: 0;
  height: 1px;
  background: currentColor;
  transform: scaleX(0);
  transform-origin: left center;
  translate: 0 -50%;
  pointer-events: none;
  transition: transform 160ms var(--sm-ease-out);
}

.status-mark[data-status='done'][data-strike] .status-mark__strike {
  transform: scaleX(1);
  transition: transform 280ms var(--sm-ease-out) var(--sm-strike-delay);
}

.status-mark__sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

@media (prefers-reduced-motion: reduce) {
  .status-mark__check,
  .status-mark__cross {
    stroke-dashoffset: 0;
    transition: opacity 200ms ease;
  }

  .status-mark__strike {
    opacity: 0;
    transform: scaleX(1) !important;
    transition: opacity 200ms ease;
  }

  .status-mark[data-status='done'][data-strike] .status-mark__strike {
    opacity: 1;
  }
}
</style>
