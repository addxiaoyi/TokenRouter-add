<template>
  <span
    ref="rootRef"
    role="status"
    :aria-busy="status === 'running' || undefined"
    :data-status="status"
    :data-mounted="mounted ? '' : undefined"
    :data-pressed="pressed ? '' : undefined"
    :class="['call-chip', className]"
    :style="rootStyle"
  >
    <span ref="fillRef" class="call-chip__fill" aria-hidden="true" />
    <span class="call-chip__slot" aria-hidden="true">
      <span class="call-chip__glyph" :data-state="glyphState('tool')">
        <slot name="icon">
          <Icon :name="toolIconName" size="xs" :animate-on-hover="false" />
        </slot>
      </span>
      <span class="call-chip__glyph" :data-state="glyphState('check')">
        <Icon name="check" size="xs" :stroke-width="2.2" :animate-on-hover="false" />
      </span>
      <span class="call-chip__glyph" :data-state="glyphState('retry')">
        <Icon name="refresh" size="xs" :animate-on-hover="false" />
      </span>
    </span>
    <span class="call-chip__name" aria-hidden="true">{{ name }}</span>
    <span v-if="argument" class="call-chip__arg" aria-hidden="true">{{ argument }}</span>
    <span v-if="showTimer" ref="timerRef" class="call-chip__timer" aria-hidden="true">0 ms</span>
    <button
      v-if="status === 'error' && retryable"
      type="button"
      class="call-chip__retry"
      :aria-label="`Retry ${name} ${argument}`"
      @click="emit('retry')"
      @pointerdown="pressed = true"
      @pointerup="pressed = false"
      @pointercancel="pressed = false"
    />
    <span class="call-chip__sr">{{ announcement }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'

/**
 * CallChip.vue displays a compact live execution chip for tool calls, gateway probes, and
 * background API invocations. While running, a background fill sweeps toward 90% over
 * `expectedMs` alongside a live millisecond counter; completion flushes a success wash and
 * rolls the tool icon into a check, while error freezes the fill, shakes horizontally, and
 * optionally exposes an accessible retry overlay button.
 *
 * All transitions respect `prefers-reduced-motion` by replacing the shake and glyph roll with
 * simple opacity changes and updating the elapsed timer at a calm 100ms cadence.
 */

const HOLD_AT = 0.9
const SHAKE_OFFSETS = [0, -1, 1, -0.66, 0.66, -0.33, 0]
const STATUS_WORDS: Record<CallChipStatus, string> = {
  running: 'running',
  done: 'done',
  error: 'failed',
  idle: 'queued',
}
const ICON_MAP = {
  terminal: 'terminal',
  file: 'document',
  search: 'search',
  edit: 'edit',
} as const

export type CallChipStatus = 'idle' | 'running' | 'done' | 'error'
export type CallChipIcon = 'terminal' | 'file' | 'search' | 'edit'

function formatMs(ms: number): string {
  return ms < 10000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(1)} s`
}

function glyphOf(status: CallChipStatus): 'tool' | 'check' | 'retry' {
  if (status === 'done') return 'check'
  if (status === 'error') return 'retry'
  return 'tool'
}

const props = withDefaults(
  defineProps<{
    icon?: CallChipIcon // leading glyph preset
    name?: string // tool or endpoint name
    argument?: string // concise parameter summary
    status?: CallChipStatus // current execution lifecycle state
    expectedMs?: number // expected run time driving progress fill sweep
    size?: number // chip height in pixels
    radius?: number // corner radius in pixels
    color?: string // foreground ink color
    surfaceColor?: string // chip background color
    progressColor?: string // running progress bar color
    progressOpacity?: number // running progress bar opacity
    doneColor?: string // completion tint and checkmark color
    errorColor?: string // error tint and retry icon color
    washOpacity?: number // strength of done/error background wash
    shake?: number // horizontal shake amplitude on error in pixels
    showTimer?: boolean // renders live elapsed time counter
    retryable?: boolean // enables clickable retry overlay on error
    className?: string // extra CSS classes
  }>(),
  {
    icon: 'terminal',
    name: 'tool',
    argument: '',
    status: 'running',
    expectedMs: 2500,
    size: 32,
    radius: 4,
    color: 'var(--tr-color-text)',
    surfaceColor: 'var(--tr-color-surface)',
    progressColor: 'rgb(var(--color-primary-500))',
    progressOpacity: 0.12,
    doneColor: '#047857',
    errorColor: '#b53333',
    washOpacity: 0.14,
    shake: 5,
    showTimer: true,
    retryable: false,
    className: '',
  },
)

const emit = defineEmits<{
  retry: [] // emitted when the user activates the failed chip retry button
}>()

const rootRef = ref<HTMLElement | null>(null)
const fillRef = ref<HTMLElement | null>(null)
const timerRef = ref<HTMLElement | null>(null)
const mounted = ref(false)
const pressed = ref(false)
const currentGlyph = ref<'tool' | 'check' | 'retry'>(glyphOf(props.status))
const previousGlyph = ref<'tool' | 'check' | 'retry' | null>(null)

let elapsedMs = 0
let timerRaf = 0
let timerInterval: ReturnType<typeof setInterval> | null = null
let shakeAnim: Animation | null = null

const fontPx = computed(() => Math.max(12, Math.round(props.size * 0.39)))
const toolIconName = computed(() => ICON_MAP[props.icon] ?? 'terminal')

const rootStyle = computed<Record<string, string>>(() => ({
  '--cc-size': `${props.size}px`,
  '--cc-font': `${fontPx.value}px`,
  '--cc-pad': `${Math.round(props.size * 0.35)}px`,
  '--cc-gap': `${Math.round(fontPx.value * 0.55)}px`,
  '--cc-radius': `${props.radius}px`,
  '--cc-color': props.color,
  '--cc-surface': props.surfaceColor,
  '--cc-progress': props.progressColor,
  '--cc-progress-pct': `${props.progressOpacity * 100}%`,
  '--cc-done': props.doneColor,
  '--cc-error': props.errorColor,
  '--cc-wash-pct': `${props.washOpacity * 100}%`,
  '--cc-expected': `${props.expectedMs}ms`,
}))

const announcement = computed(() => {
  const ms = props.showTimer && elapsedMs ? Math.round(elapsedMs) : 0
  const when =
    props.status === 'done' && ms
      ? ` in ${ms} ms`
      : props.status === 'error' && ms
        ? ` after ${ms} ms`
        : ''
  return `${props.name} ${props.argument}, ${STATUS_WORDS[props.status]}${when}`.trim()
})

function glyphState(glyph: 'tool' | 'check' | 'retry'): 'in' | 'out' | undefined {
  if (glyph === currentGlyph.value) return 'in'
  if (glyph === previousGlyph.value) return 'out'
  return undefined
}

function setFillFraction(fraction: number, instant: boolean): void {
  const fill = fillRef.value
  if (!fill) return
  if (instant) fill.style.transition = 'none'
  fill.style.transform = `scaleX(${fraction})`
  if (instant) {
    void fill.getBoundingClientRect()
    fill.style.transition = ''
  }
}

function stopTimer(): void {
  cancelAnimationFrame(timerRaf)
  timerRaf = 0
  if (timerInterval !== null) {
    clearInterval(timerInterval)
    timerInterval = null
  }
}

function applyStatus(status: CallChipStatus, animateTransition: boolean): void {
  const nextGlyph = glyphOf(status)
  if (nextGlyph !== currentGlyph.value) {
    previousGlyph.value = currentGlyph.value
    currentGlyph.value = nextGlyph
  }
  stopTimer()
  if (status === 'running') {
    shakeAnim?.cancel()
    setFillFraction(0, true)
    if (animateTransition) setFillFraction(HOLD_AT, false)
    const startedAt = performance.now()
    const write = (ms: number) => {
      elapsedMs = ms
      if (timerRef.value) timerRef.value.textContent = formatMs(ms)
    }
    write(0)
    const reduced =
      typeof window !== 'undefined' &&
      Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
    if (reduced) {
      timerInterval = setInterval(() => write(performance.now() - startedAt), 100)
    } else {
      const tick = () => {
        write(performance.now() - startedAt)
        timerRaf = requestAnimationFrame(tick)
      }
      timerRaf = requestAnimationFrame(tick)
    }
  } else if (status === 'done') {
    setFillFraction(1, !animateTransition)
  } else if (status === 'error') {
    setFillFraction(HOLD_AT, true)
    const reduced =
      typeof window !== 'undefined' &&
      Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
    if (
      animateTransition &&
      props.shake > 0 &&
      !reduced &&
      rootRef.value &&
      typeof rootRef.value.animate === 'function'
    ) {
      shakeAnim = rootRef.value.animate(
        SHAKE_OFFSETS.map((k) => ({
          transform: `translateX(${k * props.shake}px)`,
          easing: 'cubic-bezier(0.77, 0, 0.175, 1)',
        })),
        { duration: 420 },
      )
    }
  } else {
    setFillFraction(0, true)
    if (timerRef.value) timerRef.value.textContent = '-'
  }
}

watch(
  () => props.status,
  (next) => {
    if (mounted.value) void nextTick(() => applyStatus(next, true))
  },
)

onMounted(() => {
  mounted.value = true
  applyStatus(props.status, props.status === 'running')
})

onBeforeUnmount(() => {
  stopTimer()
  shakeAnim?.cancel()
})
</script>

<style scoped>
.call-chip {
  --cc-ease-out: cubic-bezier(0.23, 1, 0.32, 1);

  position: relative;
  display: inline-flex;
  align-items: center;
  gap: var(--cc-gap);
  box-sizing: border-box;
  height: var(--cc-size);
  padding: 0 var(--cc-pad);
  border-radius: var(--cc-radius);
  border: 1px solid var(--tr-color-border);
  overflow: hidden;
  background: var(--cc-surface);
  color: var(--cc-color);
  font-size: var(--cc-font);
  line-height: 1;
  white-space: nowrap;
  user-select: none;
  -webkit-user-select: none;
  transition: transform 160ms var(--cc-ease-out);
}

.call-chip[data-status='error'] {
  cursor: pointer;
}

.call-chip[data-pressed] {
  transform: scale(0.97);
}

.call-chip__fill {
  position: absolute;
  inset: 0;
  background: color-mix(in srgb, var(--cc-progress) var(--cc-progress-pct), transparent);
  transform: scaleX(0);
  transform-origin: left center;
  clip-path: inset(0 0 0 0);
  pointer-events: none;
}

.call-chip[data-status='running'] .call-chip__fill {
  transition: transform var(--cc-expected) linear;
}

.call-chip[data-status='done'] .call-chip__fill {
  background: color-mix(in srgb, var(--cc-done) var(--cc-wash-pct), transparent);
  clip-path: inset(100% 0 0 0);
  transition:
    transform 200ms var(--cc-ease-out),
    background-color 120ms ease,
    clip-path 400ms var(--cc-ease-out) 200ms;
}

.call-chip[data-status='error'] .call-chip__fill {
  background: color-mix(in srgb, var(--cc-error) var(--cc-wash-pct), transparent);
  transition: background-color 200ms ease;
}

.call-chip:not([data-mounted]) .call-chip__fill,
.call-chip:not([data-mounted]) .call-chip__glyph {
  transition: none !important;
}

.call-chip__slot {
  position: relative;
  flex: none;
  width: calc(var(--cc-font) + 2px);
  height: calc(var(--cc-font) + 2px);
  overflow: hidden;
}

.call-chip__glyph {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  opacity: 0;
  transform: translateY(70%);
  filter: blur(3px);
}

.call-chip__glyph[data-state='in'] {
  opacity: 1;
  transform: none;
  filter: blur(0);
  transition:
    opacity 240ms var(--cc-ease-out),
    transform 240ms var(--cc-ease-out),
    filter 240ms var(--cc-ease-out);
}

.call-chip__glyph[data-state='out'] {
  transform: translateY(-70%);
  transition:
    opacity 160ms var(--cc-ease-out),
    transform 160ms var(--cc-ease-out),
    filter 160ms var(--cc-ease-out);
}

.call-chip[data-status='done'] .call-chip__glyph[data-state='in'] {
  color: var(--cc-done);
}

.call-chip[data-status='error'] .call-chip__glyph[data-state='in'] {
  color: var(--cc-error);
}

.call-chip__name,
.call-chip__arg,
.call-chip__timer {
  position: relative;
}

.call-chip__name {
  font-weight: 500;
}

.call-chip__arg {
  opacity: 0.7;
  max-width: 24ch;
  overflow: hidden;
  text-overflow: ellipsis;
}

.call-chip__timer {
  min-width: 6ch;
  font-variant-numeric: tabular-nums;
  text-align: right;
  opacity: 0.55;
}

.call-chip__retry {
  position: absolute;
  inset: 0;
  margin: 0;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
}

.call-chip__sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

@media (prefers-reduced-motion: reduce) {
  .call-chip[data-status='done'] .call-chip__fill {
    clip-path: inset(0 0 0 0);
    transition: background-color 120ms ease;
  }

  .call-chip__glyph {
    transform: none !important;
    filter: none !important;
  }

  .call-chip[data-pressed] {
    transform: none;
  }
}
</style>
