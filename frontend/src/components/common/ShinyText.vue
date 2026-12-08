<template>
  <span ref="rootRef" :class="['shiny-text', className]" :style="rootStyle">
    <slot>{{ text }}</slot>
    <span v-if="glow > 0" ref="glowRef" class="shiny-text__glow" aria-hidden="true">
      <slot>{{ text }}</slot>
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

/**
 * ShinyText.vue paints a moving band of light across inline text by redrawing a
 * text-clipped linear gradient on every animation frame. The band can loop, run once on
 * hover or when scrolled into view, sweep back and forth, follow the pointer with a
 * critically damped spring, and carry an optional blurred glow layer.
 *
 * Gradient stops are blended in linear light so the shine stays bright through the band
 * instead of passing through a muddy midtone. Colors accept CSS variables: the component
 * resolves them through computed style before parsing, which lets callers pass theme
 * tokens such as `var(--tr-color-text)`. Reduced motion keeps the plain base color, and
 * the frame loop stops whenever nothing is moving or the text is offscreen.
 */

// Easing curves shape one sweep; trigger names and falloff samples drive band softness.
const EASINGS = {
  linear: (t: number) => t,
  smooth: (t: number) => 0.5 - Math.cos(Math.PI * t) / 2,
  snappy: (t: number) => (t < 0.5 ? 16 * Math.pow(t, 5) : 1 - Math.pow(-2 * t + 2, 5) / 2),
} as const
const FALLOFF = [0, 0.2, 0.4, 0.6, 0.8, 1]
// FOLLOW_STIFFNESS sets the pointer-follow spring strength in per-second-squared units.
const FOLLOW_STIFFNESS = 220

type Rgba = [number, number, number, number]

export type ShinyTextEasing = keyof typeof EASINGS
export type ShinyTextTrigger = 'loop' | 'hover' | 'view'

const props = withDefaults(
  defineProps<{
    text?: string // fallback text when no default slot is passed
    color?: string // base text color, CSS variables allowed
    shineColor?: string // color of the passing light band
    speed?: number // seconds for one full sweep
    delay?: number // seconds of rest between looped sweeps
    angle?: number // band tilt in degrees
    shineWidth?: number // band width as a percent of the text box
    softness?: number // 0 crisp glint to 1 soft sheen
    bands?: number // number of trailing bands, clamped to 1..3
    glow?: number // 0..1 strength of the blurred bloom layer
    direction?: 'left' | 'right' // travel direction of the light
    easing?: ShinyTextEasing // feel of each sweep
    trigger?: ShinyTextTrigger // when the light runs
    yoyo?: boolean // alternates sweep direction each loop
    followPointer?: boolean // light follows the pointer while hovered
    pauseOnHover?: boolean // freezes a sweep while hovered
    disabled?: boolean // renders plain base-color text
    className?: string // extra classes for the root span
  }>(),
  {
    text: '',
    color: 'var(--tr-color-text-muted)',
    shineColor: 'var(--tr-color-text)',
    speed: 2,
    delay: 0,
    angle: 120,
    shineWidth: 40,
    softness: 0.8,
    bands: 1,
    glow: 0,
    direction: 'left',
    easing: 'smooth',
    trigger: 'loop',
    yoyo: false,
    followPointer: false,
    pauseOnHover: false,
    disabled: false,
    className: '',
  },
)

const rootRef = ref<HTMLElement | null>(null)
const glowRef = ref<HTMLElement | null>(null)

// rootStyle paints a flat base color before the first frame so text never flashes empty.
const rootStyle = computed(() => ({
  backgroundImage: `linear-gradient(${props.color}, ${props.color})`,
}))

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

// settings normalizes props once per change so the frame loop reads bounded values.
const settings = computed(() => ({
  speed: Math.max(0.1, props.speed),
  delay: Math.max(0, props.delay),
  shineWidth: clamp(props.shineWidth, 2, 200),
  softness: clamp(props.softness, 0, 1),
  bands: clamp(Math.round(props.bands), 1, 3),
  glow: clamp(props.glow, 0, 1),
  sign: props.direction === 'right' ? 1 : -1,
  ease: EASINGS[props.easing] ?? EASINGS.smooth,
}))

let paintContext: CanvasRenderingContext2D | null = null

/**
 * resolveColor turns a CSS color, including `var(...)` tokens, into an RGBA tuple using
 * the root element's computed style and a canvas normalizer. It returns null when the
 * environment cannot parse colors, and callers then fall back to a flat base fill.
 */
function resolveColor(value: string): Rgba | null {
  const root = rootRef.value
  if (!root || typeof document === 'undefined') return null
  let concrete = value
  if (value.includes('var(') || value.trim().toLowerCase() === 'currentcolor') {
    const previous = root.style.color
    root.style.color = value
    concrete = getComputedStyle(root).color
    root.style.color = previous
  }
  if (!paintContext) paintContext = document.createElement('canvas').getContext('2d')
  if (!paintContext) return null
  paintContext.fillStyle = '#000000'
  paintContext.fillStyle = concrete
  const normalized = String(paintContext.fillStyle)
  if (normalized.startsWith('#')) {
    const rgb = [1, 3, 5].map((i) => parseInt(normalized.slice(i, i + 2), 16))
    return [rgb[0], rgb[1], rgb[2], 1]
  }
  const parts = normalized.match(/[\d.]+/g)
  if (!parts || parts.length < 3) return null
  return [
    Number(parts[0]),
    Number(parts[1]),
    Number(parts[2]),
    parts.length > 3 ? Number(parts[3]) : 1,
  ]
}

/**
 * blend mixes two RGBA colors in linear light (gamma 2.2) and weights channels by alpha
 * when opacities differ, so a transparent glow layer fades without darkening its edge.
 */
function blend(from: Rgba, to: Rgba, amount: number): string {
  const channel = (a: number, b: number) =>
    Math.round(
      Math.pow(Math.pow(a / 255, 2.2) * (1 - amount) + Math.pow(b / 255, 2.2) * amount, 1 / 2.2) *
        255,
    )
  const alpha = from[3] * (1 - amount) + to[3] * amount
  if (alpha <= 0) return 'rgba(0, 0, 0, 0)'
  const weigh = (a: number, b: number) => (a * from[3] * (1 - amount) + b * to[3] * amount) / alpha
  const mix = (i: number) =>
    from[3] === to[3] ? channel(from[i], to[i]) : Math.round(weigh(from[i], to[i]))
  return `rgba(${mix(0)}, ${mix(1)}, ${mix(2)}, ${Math.round(alpha * 1000) / 1000})`
}

// Animation state stays outside Vue reactivity because it changes on every frame.
const state = {
  pos: null as number | null,
  vel: 0,
  phase: 'idle' as 'idle' | 'sweep' | 'wait' | 'follow',
  from: 0,
  to: 0,
  start: 0,
  duration: 1,
  resume: 0,
  flip: false,
  inside: false,
  target: 0,
  visible: true,
  seen: false,
  colorKey: '',
}
let base: Rgba | null = null
let shine: Rgba | null = null
let clearShine: Rgba | null = null
let raf = 0
let timer: ReturnType<typeof setTimeout> | null = null
let last = 0
let lastPaint = 0
let alive = false
let reduced = false
let observer: IntersectionObserver | null = null

// extent measures how far past the text edge the trailing bands reach, in percent.
function extent(): number {
  const s = settings.value
  return s.shineWidth / 2 + (s.bands - 1) * s.shineWidth * 1.3 + 2
}
function entry(): number {
  return settings.value.sign > 0 ? -extent() : 100 + extent()
}
function exit(): number {
  return settings.value.sign > 0 ? 100 + extent() : -extent()
}
function nearest(): number {
  return state.target < 50 ? -extent() : 100 + extent()
}

/**
 * gradient builds the full stop list for every band at position `pos`, sampling a
 * smoothstep falloff on both sides of each band core and sorting stops by offset.
 */
function gradient(pos: number, fill: Rgba): string {
  const s = settings.value
  const light = shine as Rgba
  const half = s.shineWidth / 2
  const core = half * (1 - s.softness)
  const fade = half - core
  const stops: Array<[number, number]> = []
  for (let band = 0; band < s.bands; band += 1) {
    const center = pos - s.sign * band * s.shineWidth * 1.3
    const strength = 1 - band * 0.28
    for (const side of [-1, 1]) {
      for (const f of FALLOFF) {
        stops.push([center + side * (core + fade * (1 - f)), f * f * (3 - 2 * f) * strength])
      }
    }
  }
  stops.sort((a, b) => a[0] - b[0])
  const list = stops.map(([at, amount]) => `${blend(fill, light, amount)} ${at.toFixed(2)}%`)
  const edge = blend(fill, light, 0)
  return `linear-gradient(${props.angle}deg, ${edge} 0%, ${list.join(', ')}, ${edge} 100%)`
}

// draw paints the current band position, or a flat fill when idle, disabled, or unparseable.
function draw(): void {
  const root = rootRef.value
  if (!root) return
  const key = `${props.color}|${props.shineColor}`
  if (key !== state.colorKey) {
    state.colorKey = key
    base = resolveColor(props.color)
    shine = resolveColor(props.shineColor)
    clearShine = shine ? [shine[0], shine[1], shine[2], 0] : null
  }
  if (!base || !shine || state.pos === null || props.disabled) {
    root.style.backgroundImage = `linear-gradient(${props.color}, ${props.color})`
    if (glowRef.value) glowRef.value.style.backgroundImage = 'none'
    return
  }
  root.style.backgroundImage = gradient(state.pos, base)
  if (glowRef.value && clearShine) {
    glowRef.value.style.backgroundImage = gradient(state.pos, clearShine)
    glowRef.value.style.opacity = String(settings.value.glow)
  }
}

// sweep schedules a band move, scaling duration by distance so partial sweeps keep pace.
function sweep(from: number, to: number, now: number): void {
  const span = Math.abs(exit() - entry()) || 1
  state.phase = 'sweep'
  state.from = from
  state.to = to
  state.start = now
  state.duration = settings.value.speed * 1000 * Math.max(0.15, Math.abs(to - from) / span)
}

// wake restarts the frame loop after an idle wait, cancelling any pending resume timer.
function wake(): void {
  if (raf || !alive) return
  if (timer !== null) {
    clearTimeout(timer)
    timer = null
  }
  last = performance.now()
  raf = requestAnimationFrame(tick)
}

/**
 * tick advances the state machine by one frame: pointer following, sweeping, waiting
 * between loops, and starting a loop from idle. It stops requesting frames when the
 * band is idle, waiting offscreen, or resting between loops, where a timer resumes it.
 */
function tick(now: number): void {
  raf = 0
  if (!alive) return
  if (typeof document !== 'undefined' && document.hidden) {
    last = now
    raf = requestAnimationFrame(tick)
    return
  }
  // Cap CSS gradient string repaints to ~30fps so ShinyText stays light on main-thread paint.
  if (lastPaint && now - lastPaint < 30 && state.phase === 'sweep') {
    raf = requestAnimationFrame(tick)
    return
  }
  lastPaint = now
  const s = settings.value
  const dt = Math.min(0.05, Math.max(0, (now - last) / 1000))
  last = now
  if (props.disabled) {
    state.pos = null
    state.phase = 'idle'
    draw()
    return
  }
  if (props.followPointer && state.inside) {
    if (state.pos === null) state.pos = nearest()
    state.vel +=
      ((state.target - state.pos) * FOLLOW_STIFFNESS -
        state.vel * 2 * Math.sqrt(FOLLOW_STIFFNESS)) *
      dt
    state.pos += state.vel * dt
    state.phase = 'follow'
    draw()
    raf = requestAnimationFrame(tick)
    return
  }
  // Leaving follow mode slides the band off the nearest edge instead of snapping away.
  if (state.phase === 'follow') {
    state.vel = 0
    sweep(state.pos ?? nearest(), nearest(), now)
  }
  if (state.phase === 'sweep') {
    // Pausing shifts the start time forward so the sweep resumes where it froze.
    if (props.pauseOnHover && state.inside) {
      state.start += dt * 1000
      raf = requestAnimationFrame(tick)
      return
    }
    const t = clamp((now - state.start) / state.duration, 0, 1)
    state.pos = state.from + (state.to - state.from) * s.ease(t)
    draw()
    if (t < 1) {
      raf = requestAnimationFrame(tick)
      return
    }
    if (props.trigger !== 'loop' || reduced) {
      state.phase = 'idle'
      state.pos = null
      draw()
      return
    }
    state.phase = 'wait'
    state.resume = now + s.delay * 1000
  }
  if (state.phase === 'wait') {
    if (!state.visible) return
    // A timer covers the rest period so no frames are spent while nothing moves.
    if (now < state.resume) {
      timer = setTimeout(wake, state.resume - now)
      return
    }
    if (props.yoyo) {
      state.flip = !state.flip
      sweep(state.flip ? exit() : entry(), state.flip ? entry() : exit(), now)
    } else {
      sweep(entry(), exit(), now)
    }
    raf = requestAnimationFrame(tick)
    return
  }
  if (state.phase === 'idle' && props.trigger === 'loop' && !reduced && state.visible) {
    state.flip = false
    sweep(entry(), exit(), now)
    raf = requestAnimationFrame(tick)
  }
}

// locate projects the pointer onto the band axis and returns its position in percent.
function locate(event: PointerEvent): number {
  const root = rootRef.value
  if (!root) return 50
  const rect = root.getBoundingClientRect()
  const radians = (props.angle * Math.PI) / 180
  const dx = Math.sin(radians)
  const dy = -Math.cos(radians)
  const length = Math.abs(rect.width * dx) + Math.abs(rect.height * dy) || 1
  const along =
    (event.clientX - rect.left - rect.width / 2) * dx +
    (event.clientY - rect.top - rect.height / 2) * dy
  return 50 + (along / length) * 100
}

function onEnter(event: PointerEvent): void {
  state.inside = true
  state.target = locate(event)
  if (props.disabled) return
  if (props.followPointer) {
    if (state.pos === null) state.pos = nearest()
  } else if (props.trigger === 'hover' && state.phase === 'idle' && !reduced) {
    sweep(entry(), exit(), performance.now())
  }
  wake()
}

function onMove(event: PointerEvent): void {
  state.target = locate(event)
  if (props.followPointer) wake()
}

function onLeave(): void {
  state.inside = false
  wake()
}

// Prop changes repaint immediately; leaving loop mode drops a pending rest period.
watch(
  () => [props.color, props.shineColor, props.disabled, props.trigger, props.angle, props.glow],
  () => {
    if (props.disabled) {
      state.pos = null
      state.phase = 'idle'
    } else if (props.trigger !== 'loop' && state.phase === 'wait') {
      state.phase = 'idle'
      state.pos = null
    }
    state.colorKey = ''
    draw()
    wake()
  },
)

onMounted(() => {
  const root = rootRef.value
  if (!root) return
  alive = true
  reduced = Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
  // Visibility gates looping, and the first view starts a one-shot sweep for trigger "view".
  if (typeof IntersectionObserver !== 'undefined') {
    observer = new IntersectionObserver((entries) => {
      state.visible = entries.some((item) => item.isIntersecting)
      if (!state.visible) return
      if (props.trigger === 'view' && !state.seen && !reduced && !props.disabled) {
        state.seen = true
        sweep(entry(), exit(), performance.now())
      }
      wake()
    })
    observer.observe(root)
  }
  root.addEventListener('pointerenter', onEnter)
  root.addEventListener('pointermove', onMove)
  root.addEventListener('pointerleave', onLeave)
  draw()
  wake()
})

onBeforeUnmount(() => {
  alive = false
  cancelAnimationFrame(raf)
  if (timer !== null) clearTimeout(timer)
  observer?.disconnect()
  const root = rootRef.value
  root?.removeEventListener('pointerenter', onEnter)
  root?.removeEventListener('pointermove', onMove)
  root?.removeEventListener('pointerleave', onLeave)
})
</script>

<style scoped>
.shiny-text {
  position: relative;
  display: inline-block;
  background-repeat: no-repeat;
  background-size: 100% 100%;
  -webkit-background-clip: text;
  background-clip: text;
  -webkit-text-fill-color: transparent;
}

.shiny-text__glow {
  position: absolute;
  inset: 0;
  background-repeat: no-repeat;
  background-size: 100% 100%;
  -webkit-background-clip: text;
  background-clip: text;
  filter: blur(0.14em);
  pointer-events: none;
  user-select: none;
}
</style>
