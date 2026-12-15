<template>
  <section
    ref="sectionRef"
    class="scroll-velocity"
    :style="sectionStyle"
    @pointerenter="hovered = true"
    @pointerleave="hovered = false"
  >
    <div
      v-for="(text, rowIndex) in texts"
      :key="rowIndex"
      :class="['scroll-velocity__parallax', parallaxClassName]"
      :style="parallaxRowStyle"
      @pointerdown="(event) => handlePointerDown(rowIndex, event)"
      @pointermove="(event) => handlePointerMove(rowIndex, event)"
      @pointerup="(event) => handlePointerUp(rowIndex, event)"
      @pointercancel="(event) => handlePointerUp(rowIndex, event)"
      @click.capture="(event) => handleClickCapture(rowIndex, event)"
    >
      <div
        :ref="(el) => setScrollerRef(rowIndex, el)"
        :class="['scroll-velocity__scroller', scrollerClassName]"
        :style="rowTypeStyle(rowIndex)"
      >
        <span
          v-for="copyIndex in copyCount"
          :key="copyIndex"
          :ref="(el) => copyIndex === 1 && setCopyRef(rowIndex, el)"
          :class="['scroll-velocity__copy', className]"
          :aria-hidden="copyIndex > 1 ? true : undefined"
          :style="!separator && gap > 0 ? { paddingRight: `${gap}px` } : undefined"
        >
          {{ text }}&nbsp;<template v-if="separator"
            ><span :style="gap > 0 ? { margin: `0 ${gap / 2}px` } : undefined">{{ separator }}</span
            >&nbsp;</template
          >
        </span>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, type ComponentPublicInstance } from 'vue'
import { gsap } from 'gsap'
import { observeReducedMotion, observeVisualActivity } from '@/utils/visualActivity'

/**
 * ScrollVelocity.vue renders horizontal kinetic typography bands whose speed, skew, and
 * vertical stretch respond to page scroll velocity and direct pointer flinging. Odd rows
 * travel opposite even rows and can render as outlined strokes for editorial contrast.
 *
 * All per-frame transforms write directly to row DOM elements inside the shared
 * GSAP ticker without Vue reactivity overhead. Reduced-motion users see
 * calm static rows, and ResizeObserver keeps seamless loop wrapping accurate across
 * viewport resizes.
 *
 * Viewport intersection and document visibility keep idle bands off the shared ticker,
 * while reduced-motion preferences suppress transforms until motion returns. Pointer
 * flings share row travel but remain separate from scroll smoothing, so one row can
 * respond to a drag without changing its siblings' speed. These rules bound active
 * frame work to visible bands while keeping scrolling and pointer input responsive.
 */

const FADE_STEPS = Array.from({ length: 9 }, (_, i) => i / 8)
const smootherstep = (t: number) => t * t * t * (t * (t * 6 - 15) + 10)
const FADE_MASK = `linear-gradient(to right, ${[
  ...FADE_STEPS.map((t) => `rgba(0, 0, 0, ${smootherstep(t).toFixed(3)}) ${(t * 12).toFixed(1)}%`),
  ...FADE_STEPS.map(
    (t) => `rgba(0, 0, 0, ${smootherstep(1 - t).toFixed(3)}) ${(88 + t * 12).toFixed(1)}%`,
  ),
].join(', ')})`

export interface VelocityMapping {
  input: [number, number] // scroll velocity input bounds in px/s
  output: [number, number] // corresponding speed multiplier bounds
}

interface RowRuntime {
  baseX: number // accumulated horizontal offset before wrapping
  skewX: number // current horizontal lean in degrees
  scaleY: number // current vertical scale factor
  copyWidth: number // measured pixel width of one repeated copy
  direction: number // +1 or -1 travel sign
  pace: number // 0..1 smooth pause factor
  fling: number // post-drag inertia velocity in px/s
  dragActive: boolean // whether pointer drag is active
  pointerId: number // captured pointer identifier
  lastX: number // previous pointer clientX
  lastTime: number // previous pointer event timestamp
  dragVelocity: number // exponentially smoothed drag velocity
  travel: number // total drag distance to suppress accidental clicks
}

const props = withDefaults(
  defineProps<{
    texts?: string[] // phrases rendered as stacked kinetic rows
    velocity?: number // base horizontal speed in px/s
    color?: string // optional text color override
    fontSize?: number | string // row typography size
    fontWeight?: number | string // row typography weight
    skewWithVelocity?: number // peak lean angle in degrees at high speed
    scaleWithVelocity?: number // peak vertical stretch fraction at high speed
    draggable?: boolean // enables pointer grab and fling inertia
    outlineAlternate?: boolean // renders odd rows as stroked outlines
    gap?: number // extra pixel gap between repeated copies
    className?: string // extra class on each repeated copy span
    damping?: number // spring damping for scroll velocity smoothing
    stiffness?: number // spring stiffness for scroll velocity smoothing
    numCopies?: number // number of repeated copies per row
    separator?: string // optional separator between repeated copies
    fadeEdges?: boolean // applies smooth left/right edge fade mask
    pauseOnHover?: boolean // eases rows to a stop while hovered
    velocityMapping?: VelocityMapping // scroll velocity to multiplier mapping
    parallaxClassName?: string // extra class on each row viewport wrapper
    scrollerClassName?: string // extra class on each moving scroller strip
  }>(),
  {
    texts: () => [],
    velocity: 80,
    color: undefined,
    fontSize: undefined,
    fontWeight: undefined,
    skewWithVelocity: 0,
    scaleWithVelocity: 0,
    draggable: false,
    outlineAlternate: false,
    gap: 0,
    className: '',
    damping: 50,
    stiffness: 400,
    numCopies: 6,
    separator: '',
    fadeEdges: false,
    pauseOnHover: false,
    velocityMapping: () => ({ input: [0, 1000], output: [0, 5] }),
    parallaxClassName: '',
    scrollerClassName: '',
  },
)

const sectionRef = ref<HTMLElement | null>(null)
const copyCount = computed(() => Math.max(2, Math.round(props.numCopies)))
const hovered = ref(false)
const scrollerEls: Array<HTMLElement | null> = []
const copyEls: Array<HTMLElement | null> = []
const runtimes: RowRuntime[] = []
let resizeObservers: ResizeObserver[] = []
let visible = true
let ticking = false
let lastFrame = 0
let lastScrollY = 0
let lastScrollTime = 0
let rawScrollVelocity = 0
let smoothVelocity = 0
let smoothVelDeriv = 0
let reducedMotion = false
let stopActivity: (() => void) | undefined
let stopMotion: (() => void) | undefined

function wrap(min: number, max: number, value: number): number {
  const range = max - min
  if (range <= 0) return 0
  return ((((value - min) % range) + range) % range) + min
}

// mapVelocity bounds speed from absolute scroll velocity and preserves its direction sign.
function mapVelocity(value: number): number {
  const [inMin, inMax] = props.velocityMapping.input
  const [outMin, outMax] = props.velocityMapping.output
  if (inMax === inMin) return outMin
  const fraction = Math.min(1, Math.max(0, (Math.abs(value) - inMin) / (inMax - inMin)))
  return Math.sign(value) * (outMin + fraction * (outMax - outMin))
}

function createRuntime(): RowRuntime {
  return {
    baseX: 0,
    skewX: 0,
    scaleY: 1,
    copyWidth: 0,
    direction: 1,
    pace: 1,
    fling: 0,
    dragActive: false,
    pointerId: -1,
    lastX: 0,
    lastTime: 0,
    dragVelocity: 0,
    travel: 0,
  }
}

function syncRuntimes() {
  const count = props.texts.length
  while (runtimes.length < count) runtimes.push(createRuntime())
  if (runtimes.length > count) runtimes.length = count
}

function setScrollerRef(index: number, el: Element | ComponentPublicInstance | null) {
  scrollerEls[index] = el instanceof HTMLElement ? el : null
}

function setCopyRef(index: number, el: Element | ComponentPublicInstance | null) {
  copyEls[index] = el instanceof HTMLElement ? el : null
}

function observeCopyWidths() {
  for (const observer of resizeObservers) observer.disconnect()
  resizeObservers = []
  for (let i = 0; i < props.texts.length; i += 1) {
    const el = copyEls[i]
    const rt = runtimes[i]
    if (!el || !rt) continue
    rt.copyWidth = el.offsetWidth
    if (typeof ResizeObserver !== 'undefined') {
      const observer = new ResizeObserver(([entry]) => {
        rt.copyWidth = entry.borderBoxSize?.[0]?.inlineSize ?? entry.contentRect.width
      })
      observer.observe(el)
      resizeObservers.push(observer)
    }
  }
}

function onScroll() {
  const now = performance.now()
  const y = window.scrollY
  const dt = Math.max(now - lastScrollTime, 8)
  rawScrollVelocity = ((y - lastScrollY) / dt) * 1000
  lastScrollY = y
  lastScrollTime = now
}

function handlePointerDown(rowIndex: number, event: PointerEvent) {
  if (!props.draggable || (event.pointerType === 'mouse' && event.button !== 0)) return
  const rt = runtimes[rowIndex]
  if (!rt) return
  rt.dragActive = true
  rt.pointerId = event.pointerId
  rt.lastX = event.clientX
  rt.lastTime = event.timeStamp
  rt.dragVelocity = 0
  rt.travel = 0
  rt.fling = 0
  const target = event.currentTarget as HTMLElement | null
  target?.setPointerCapture?.(event.pointerId)
  if (target) target.style.cursor = 'grabbing'
}

function handlePointerMove(rowIndex: number, event: PointerEvent) {
  const rt = runtimes[rowIndex]
  if (!rt || !rt.dragActive || event.pointerId !== rt.pointerId) return
  const dx = event.clientX - rt.lastX
  const dt = Math.max(event.timeStamp - rt.lastTime, 1)
  rt.lastX = event.clientX
  rt.lastTime = event.timeStamp
  rt.travel += Math.abs(dx)
  rt.baseX += dx
  rt.dragVelocity += ((dx / dt) * 1000 - rt.dragVelocity) * (1 - Math.exp(-dt / 50))
}

function handlePointerUp(rowIndex: number, event: PointerEvent) {
  const rt = runtimes[rowIndex]
  if (!rt || !rt.dragActive || event.pointerId !== rt.pointerId) return
  rt.dragActive = false
  const resting = event.timeStamp - rt.lastTime > 90
  rt.fling = resting ? 0 : Math.max(-5000, Math.min(5000, rt.dragVelocity))
  rt.dragVelocity = 0
  const target = event.currentTarget as HTMLElement | null
  if (target?.hasPointerCapture?.(event.pointerId)) {
    target.releasePointerCapture(event.pointerId)
  }
  if (target) target.style.cursor = 'grab'
}

function handleClickCapture(rowIndex: number, event: MouseEvent) {
  if ((runtimes[rowIndex]?.travel ?? 0) > 6) {
    event.preventDefault()
    event.stopPropagation()
  }
}

// startLoop registers one shared ticker callback after visibility and motion checks.
// Resuming clears scroll inertia so rows restart smoothly from the current page position.
function startLoop() {
  if (ticking || !visible || reducedMotion) return
  lastFrame = 0
  lastScrollY = window.scrollY
  lastScrollTime = performance.now()
  rawScrollVelocity = 0
  smoothVelocity = 0
  smoothVelDeriv = 0
  ticking = true
  gsap.ticker.add(tick)
}

// stopLoop detaches this component's animation callback from the shared GSAP ticker.
function stopLoop() {
  gsap.ticker.remove(tick)
  ticking = false
}

// tick passes GSAP's frame timestamp to the direct row-transform animation step.
function tick(): void {
  frame(performance.now())
}

// frame combines scroll and pointer motion into one per-row transform update.
// Scroll direction sets travel while bounded velocity drives all rows and an active drag
// pauses only the captured row. A released drag contributes decaying fling inertia to
// that row, while the stronger scroll or fling input determines its lean and stretch.
// Each frame writes DOM transforms directly so animation does not schedule Vue renders.
function frame(now: number) {
  if (!visible || reducedMotion || (typeof document !== 'undefined' && document.hidden)) return
  const delta = lastFrame ? Math.min(32, Math.max(1, now - lastFrame)) : 16
  lastFrame = now
  const seconds = delta / 1000

  // Decay raw scroll velocity between scroll events and filter through a damped spring.
  if (now - lastScrollTime > 48) {
    rawScrollVelocity *= Math.exp(-delta / 90)
    if (Math.abs(rawScrollVelocity) < 1) rawScrollVelocity = 0
  }
  const accel =
    (rawScrollVelocity - smoothVelocity) * props.stiffness - smoothVelDeriv * props.damping
  smoothVelDeriv += accel * seconds
  smoothVelocity += smoothVelDeriv * seconds
  const velocityFactor = mapVelocity(smoothVelocity)

  if (!reducedMotion) {
    for (let i = 0; i < runtimes.length; i += 1) {
      const rt = runtimes[i]
      const el = scrollerEls[i]
      if (!rt || !el) continue

      const baseVelocity = i % 2 !== 0 ? -props.velocity : props.velocity
      const targetPace = rt.dragActive || (props.pauseOnHover && hovered.value) ? 0 : 1
      rt.pace += (targetPace - rt.pace) * (1 - Math.exp(-delta / 150))

      if (velocityFactor < 0) rt.direction = -1
      else if (velocityFactor > 0) rt.direction = 1

      let moveBy = rt.direction * baseVelocity * seconds
      moveBy += rt.direction * moveBy * velocityFactor
      let travel = moveBy * rt.pace

      if (!rt.dragActive && rt.fling !== 0) {
        travel += rt.fling * seconds
        rt.fling *= Math.exp(-delta / 420)
        if (Math.abs(rt.fling) < 4) rt.fling = 0
      }

      rt.baseX += travel
      const x = rt.copyWidth > 0 ? wrap(-rt.copyWidth, 0, rt.baseX) : 0

      if (props.skewWithVelocity || props.scaleWithVelocity || rt.skewX !== 0 || rt.scaleY !== 1) {
        const thrown = rt.dragActive ? rt.dragVelocity : rt.fling
        const scrollSurge = Math.tanh(Math.abs(smoothVelocity) / 1600) * rt.pace
        const throwSurge = Math.tanh(Math.abs(thrown) / 2000)
        const surge = Math.max(scrollSurge, throwSurge)
        const heading =
          throwSurge > scrollSurge
            ? Math.sign(thrown)
            : Math.sign(travel) || rt.direction * Math.sign(baseVelocity)
        const ease = 1 - Math.exp(-delta / 110)
        const nextSkew = rt.skewX + (-heading * props.skewWithVelocity * surge - rt.skewX) * ease
        const nextScale = rt.scaleY + (1 + props.scaleWithVelocity * surge - rt.scaleY) * ease
        rt.skewX = Math.abs(nextSkew) < 0.01 && !props.skewWithVelocity ? 0 : nextSkew
        rt.scaleY = Math.abs(nextScale - 1) < 0.0005 && !props.scaleWithVelocity ? 1 : nextScale
      }

      el.style.transform = `translate3d(${x.toFixed(2)}px, 0, 0) skewX(${rt.skewX.toFixed(2)}deg) scaleY(${rt.scaleY.toFixed(4)})`
    }
  }
}

const sectionStyle = computed(() =>
  props.fadeEdges ? { WebkitMaskImage: FADE_MASK, maskImage: FADE_MASK } : undefined,
)

const parallaxRowStyle = computed(() =>
  props.draggable
    ? {
        cursor: 'grab',
        userSelect: 'none' as const,
        WebkitUserSelect: 'none' as const,
        touchAction: 'pan-y',
      }
    : undefined,
)

function rowTypeStyle(rowIndex: number) {
  const outlined = props.outlineAlternate && rowIndex % 2 !== 0
  return {
    ...(props.fontSize !== undefined
      ? {
          fontSize: typeof props.fontSize === 'number' ? `${props.fontSize}px` : props.fontSize,
          lineHeight: 1.05,
        }
      : {}),
    ...(props.fontWeight !== undefined ? { fontWeight: props.fontWeight } : {}),
    ...(props.color ? { color: props.color } : {}),
    ...(outlined
      ? {
          WebkitTextFillColor: 'transparent',
          WebkitTextStroke: 'max(1px, 0.028em) currentColor',
        }
      : {}),
  }
}

syncRuntimes()

watch(
  () => props.texts.length,
  () => {
    syncRuntimes()
    observeCopyWidths()
  },
)

// onMounted connects scroll, intersection, and motion sources before animation starts.
// The shared activity observer controls ticker membership while scroll input remains passive
// until unmount removes its listener.
onMounted(() => {
  if (typeof window !== 'undefined') {
    lastScrollY = window.scrollY
    lastScrollTime = performance.now()
    window.addEventListener('scroll', onScroll, { passive: true })
  }
  syncRuntimes()
  observeCopyWidths()
  if (sectionRef.value) {
    stopActivity = observeVisualActivity(sectionRef.value, (active) => {
      visible = active
      if (visible) startLoop()
      else stopLoop()
    })
  }
  stopMotion = observeReducedMotion((reduced) => {
    reducedMotion = reduced
    if (reduced) stopLoop()
    else startLoop()
  })
  startLoop()
})

// onBeforeUnmount removes ticker and browser subscriptions before disconnecting
// resize observers. This cleanup keeps late notifications from animating or
// adjusting detached rows after Vue teardown.
onBeforeUnmount(() => {
  stopLoop()
  stopActivity?.()
  stopMotion?.()
  if (typeof window !== 'undefined') {
    window.removeEventListener('scroll', onScroll)
  }
  for (const observer of resizeObservers) observer.disconnect()
  resizeObservers = []
})
</script>

<style scoped>
.scroll-velocity {
  width: 100%;
}

.scroll-velocity__parallax {
  position: relative;
  overflow: hidden;
}

.scroll-velocity__scroller {
  display: flex;
  white-space: nowrap;
  text-align: center;
  font-size: 2.25rem;
  font-weight: 700;
  letter-spacing: -0.025em;
  will-change: transform;
}

.scroll-velocity__copy {
  flex-shrink: 0;
}

@media (min-width: 768px) {
  .scroll-velocity__scroller {
    font-size: 4.25rem;
    line-height: 1.08;
  }
}
</style>
