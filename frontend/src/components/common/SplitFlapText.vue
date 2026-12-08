<template>
  <div :class="rootClass" :style="componentStyle">
    <span class="split-flap-text__sr">{{ label }}</span>
    <span
      v-for="(tile, index) in tiles"
      :key="`${index}-${tiles.length}`"
      :class="['split-flap-text__tile', { 'is-flipping': tile.flipping }]"
      aria-hidden="true"
    >
      <span
        :key="minimal ? `top-${tile.tick}` : 'top'"
        class="split-flap-text__half split-flap-text__half--top"
      >
        <span class="split-flap-text__char">{{
          toGlyph(tile.flipping ? tile.next : tile.current)
        }}</span>
      </span>
      <span
        :key="minimal ? `bottom-${tile.tick}` : 'bottom'"
        class="split-flap-text__half split-flap-text__half--bottom"
      >
        <span class="split-flap-text__char">{{ toGlyph(tile.current) }}</span>
      </span>

      <template v-if="tile.flipping">
        <template v-if="shaded">
          <span
            :key="`shade-top-${tile.tick}`"
            class="split-flap-text__shade split-flap-text__shade--top"
          />
          <span
            :key="`shade-bottom-${tile.tick}`"
            class="split-flap-text__shade split-flap-text__shade--bottom"
          />
        </template>
        <span
          :key="`front-${index}-${tile.tick}`"
          class="split-flap-text__flap split-flap-text__flap--front"
        >
          <span class="split-flap-text__char">{{ toGlyph(tile.current) }}</span>
        </span>
        <span
          :key="`back-${index}-${tile.tick}`"
          class="split-flap-text__flap split-flap-text__flap--back"
        >
          <span class="split-flap-text__char">{{ toGlyph(tile.next) }}</span>
        </span>
      </template>
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

/**
 * SplitFlapText.vue renders a mechanical split-flap departure board in native Vue 3.
 * It cycles through a list of phrases or reacts to single-text updates by cascading
 * intermediate glyphs across 3D hinged tiles with configurable depth, glare, and order.
 *
 * Reduced-motion users receive immediate text transitions without intermediate flips.
 * Background tabs pause phrase rotation until visible again, and unmount clears all
 * pending frame handles and timers.
 */

const DEFAULT_WORDS = ['LAUNCH READY', 'SYNC ONLINE', 'SIGNAL LIVE']
const CHARSETS: Record<string, string> = {
  alpha: 'ABCDEFGHIJKLMNOPQRSTUVWXYZ',
  alphanumeric: 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789',
  numeric: '0123456789',
}

export type SplitFlapAlign = 'left' | 'center' | 'right'
export type SplitFlapOrder = 'left' | 'right' | 'center' | 'random'
export type SplitFlapTileStyle = 'board' | 'minimal'

interface FlapTile {
  current: string // glyph shown on the resting tile face
  next: string // incoming glyph revealed as the flap falls
  flipping: boolean // active 3D turn flag
  tick: number // monotonic key forcing CSS keyframe replay per flip
}

interface TilePlan {
  index: number // tile slot index
  from: string // starting character before cascade
  target: string // destination character after cascade
  sequence: string[] // intermediate glyphs ending with target
  start: number // stagger delay in milliseconds
  step: number // last rendered sequence step
  done: boolean // whether the tile reached target
}

const props = withDefaults(
  defineProps<{
    words?: string[] // phrases cycled like a departure board
    text?: string // single phrase taking precedence over words
    flipDuration?: number // seconds per single flap turn
    stagger?: number // seconds between adjacent tile starts
    cycleDelay?: number // milliseconds held before cycling
    charset?: 'alpha' | 'alphanumeric' | 'numeric' | string // intermediate glyph alphabet
    flipsPerChar?: number // intermediate flips before settling on target
    tileColor?: string // base color of each mechanical tile
    textColor?: string // glyph color, accepts currentColor
    tileRadius?: number | string // corner radius for each tile
    gap?: number | string // spacing between adjacent tiles
    fontSize?: number | string // tile typography size
    loop?: boolean // repeat phrase list after final item
    padTo?: number // minimum tile count to stabilize width
    align?: SplitFlapAlign // alignment for shorter phrases
    intro?: boolean // flip from blank on initial mount
    glare?: number // 0..1 specular sweep strength
    depth?: number // 0..1 hinge and drop-shadow depth
    order?: SplitFlapOrder // cascade propagation order
    tileStyle?: SplitFlapTileStyle // mechanical board or minimal hinge
    className?: string // extra classes for the root element
  }>(),
  {
    words: () => ['LAUNCH READY', 'SYNC ONLINE', 'SIGNAL LIVE'],
    text: undefined,
    flipDuration: 0.12,
    stagger: 0.06,
    cycleDelay: 2400,
    charset: 'alphanumeric',
    flipsPerChar: 8,
    tileColor: '#141413',
    textColor: '#faf9f5',
    tileRadius: 8,
    gap: 6,
    fontSize: 52,
    loop: true,
    padTo: 12,
    align: 'left',
    intro: true,
    glare: 0,
    depth: 0.5,
    order: 'left',
    tileStyle: 'board',
    className: '',
  },
)

function toCssUnit(value: number | string): string {
  return typeof value === 'number' ? `${value}px` : value
}

function resolveCharset(charset: string): string {
  if (CHARSETS[charset]) return CHARSETS[charset]
  return typeof charset === 'string' && charset.length > 0 ? charset : CHARSETS.alphanumeric
}

function normalizePhrase(phrase: string, width: number, align: SplitFlapAlign = 'left'): string {
  const safe = String(phrase ?? '').slice(0, width)
  if (align === 'right') return safe.padStart(width, ' ')
  if (align === 'center') {
    return safe
      .padStart(safe.length + Math.floor((width - safe.length) / 2), ' ')
      .padEnd(width, ' ')
  }
  return safe.padEnd(width, ' ')
}

function createTiles(phrase: string): FlapTile[] {
  return phrase.split('').map((char) => ({
    current: char,
    next: char,
    flipping: false,
    tick: 0,
  }))
}

function sampleChar(charset: string): string {
  return charset.charAt(Math.floor(Math.random() * charset.length)) || ' '
}

function buildSequence(target: string, flips: number, charset: string): string[] {
  const steps: string[] = []
  for (let i = 0; i < flips; i += 1) {
    steps.push(sampleChar(charset))
  }
  steps.push(target)
  return steps
}

function toGlyph(char: string): string {
  return char === ' ' ? '\u00a0' : char
}

function shuffleIndices(count: number): number[] {
  const list = Array.from({ length: count }, (_, index) => index)
  for (let i = count - 1; i > 0; i -= 1) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[list[i], list[j]] = [list[j], list[i]]
  }
  return list
}

function cascadeStep(
  index: number,
  width: number,
  order: SplitFlapOrder,
  randomOrder: number[] | null,
): number {
  if (order === 'right') return width - 1 - index
  if (order === 'center') return Math.floor(Math.abs(index - (width - 1) / 2))
  if (order === 'random' && randomOrder) return randomOrder[index]
  return index
}

function clampUnit(value: number): number {
  return Math.min(1, Math.max(0, Number(value) || 0))
}

function round(value: number): number {
  return Number(value.toFixed(3))
}

const prefersReducedMotion = ref(
  typeof window !== 'undefined' &&
    Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches),
)

const phrases = computed(() => {
  if (typeof props.text === 'string') return [props.text]
  const source = Array.isArray(props.words) && props.words.length > 0 ? props.words : DEFAULT_WORDS
  return source.map((word) => String(word ?? ''))
})

const width = computed(() => {
  const longest = phrases.value.reduce((max, phrase) => Math.max(max, phrase.length), 1)
  return Math.max(1, Math.ceil(Number(props.padTo) || 0), longest)
})

const normalizedPhrases = computed(() =>
  phrases.value.map((phrase) => normalizePhrase(phrase, width.value, props.align)),
)

const timing = computed(() => ({
  flipMs: Math.max(40, (Number(props.flipDuration) || 0.12) * 1000),
  staggerMs: Math.max(0, (Number(props.stagger) || 0) * 1000),
  holdMs: Math.max(400, Number(props.cycleDelay) || 2400),
  flips: Math.max(0, Math.floor(Number(props.flipsPerChar) || 0)),
  glyphs: resolveCharset(props.charset),
  order: props.order,
}))

const tiles = ref<FlapTile[]>(
  createTiles(props.intro ? ' '.repeat(width.value) : normalizedPhrases.value[0]),
)
const activeIndex = ref(0)

// Non-reactive animation handles and phrase tracking avoid extra reactivity overhead per frame.
let rafId: number | null = null
let cycleTimer: ReturnType<typeof setTimeout> | null = null
let shownPhrase: string | null = null
let fromPhrase: string | null = null
let currentIndex = 0
let lastPhrasesKey = ''
let runToken = 0
let mediaQuery: MediaQueryList | null = null

function stopFrame() {
  if (rafId !== null) {
    cancelAnimationFrame(rafId)
    rafId = null
  }
}

function clearCycleTimer() {
  if (cycleTimer !== null) {
    clearTimeout(cycleTimer)
    cycleTimer = null
  }
}

/**
 * animateTo transitions the board from the currently displayed string to target, cascading
 * each changed slot through random intermediate glyphs unless reduced motion is enabled.
 */
function animateTo(target: string, token: number): number {
  const { flipMs, staggerMs, flips, glyphs, order } = timing.value
  const from = normalizePhrase(shownPhrase ?? target, target.length, props.align)
  const randomOrder = order === 'random' ? shuffleIndices(target.length) : null

  stopFrame()
  shownPhrase = target
  fromPhrase = null

  const plans: TilePlan[] = []
  if (!prefersReducedMotion.value) {
    for (let index = 0; index < target.length; index += 1) {
      if (from[index] === target[index]) continue
      plans.push({
        index,
        from: from[index],
        target: target[index],
        sequence: buildSequence(target[index], flips, glyphs),
        start: cascadeStep(index, target.length, order, randomOrder) * staggerMs,
        step: -1,
        done: false,
      })
    }
  }

  if (!plans.length) {
    tiles.value = createTiles(target)
    return 0
  }

  fromPhrase = from
  tiles.value = createTiles(from)

  const totalDuration = plans.reduce(
    (max, plan) => Math.max(max, plan.start + plan.sequence.length * flipMs),
    0,
  )
  const startedAt = performance.now()

  const tick = (now: number) => {
    if (token !== runToken) return

    const elapsed = now - startedAt
    const updates: Array<{ index: number; current: string; next: string; done: boolean }> = []
    let running = false

    for (const plan of plans) {
      const localElapsed = elapsed - plan.start
      if (localElapsed < 0) {
        running = true
        continue
      }
      const step = Math.floor(localElapsed / flipMs)
      if (step < plan.sequence.length) {
        running = true
        if (step !== plan.step) {
          plan.step = step
          updates.push({
            index: plan.index,
            current: step === 0 ? plan.from : plan.sequence[step - 1],
            next: plan.sequence[step],
            done: false,
          })
        }
      } else if (!plan.done) {
        plan.done = true
        updates.push({
          index: plan.index,
          current: plan.target,
          next: plan.target,
          done: true,
        })
      }
    }

    if (updates.length > 0) {
      const nextTiles = [...tiles.value]
      for (const update of updates) {
        const tile = nextTiles[update.index]
        if (!tile) continue
        nextTiles[update.index] = {
          current: update.current,
          next: update.next,
          flipping: !update.done,
          tick: tile.tick + 1,
        }
      }
      tiles.value = nextTiles
    }

    if (running) {
      rafId = requestAnimationFrame(tick)
    } else {
      rafId = null
      fromPhrase = null
    }
  }

  rafId = requestAnimationFrame(tick)
  return totalDuration
}

/**
 * restartBoard reconciles the displayed phrase with current props and schedules periodic
 * rotation when multiple phrases are provided.
 */
function restartBoard() {
  runToken += 1
  const token = runToken
  clearCycleTimer()
  stopFrame()

  const list = normalizedPhrases.value
  const key = list.join('\u001f')
  const samePhrases = key === lastPhrasesKey
  lastPhrasesKey = key

  if (shownPhrase === null) {
    shownPhrase = props.intro ? ' '.repeat(width.value) : list[0]
  }
  if (!samePhrases || currentIndex >= list.length) {
    currentIndex = 0
  } else if (fromPhrase !== null) {
    shownPhrase = fromPhrase
  }

  const show = (index: number): number => {
    currentIndex = index
    activeIndex.value = index
    return animateTo(list[index], token)
  }

  const scheduleNext = (delay: number) => {
    cycleTimer = setTimeout(() => {
      if (token !== runToken) return
      if (typeof document !== 'undefined' && document.hidden) {
        scheduleNext(timing.value.holdMs)
        return
      }
      const nextIndex = currentIndex + 1
      if (nextIndex >= list.length && !props.loop) return
      const duration = show(nextIndex % list.length)
      scheduleNext(timing.value.holdMs + duration)
    }, delay)
  }

  let startDuration = 0
  if (shownPhrase === list[currentIndex]) {
    fromPhrase = null
    activeIndex.value = currentIndex
    tiles.value = createTiles(shownPhrase)
  } else {
    startDuration = show(currentIndex)
  }

  if (list.length > 1) {
    scheduleNext(timing.value.holdMs + startDuration)
  }
}

const handleMotionChange = () => {
  prefersReducedMotion.value = Boolean(mediaQuery?.matches)
}

onMounted(() => {
  if (typeof window !== 'undefined' && window.matchMedia) {
    mediaQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    handleMotionChange()
    mediaQuery.addEventListener('change', handleMotionChange)
  }
  restartBoard()
})

watch([normalizedPhrases, width, () => props.loop, () => props.intro, prefersReducedMotion], () => {
  restartBoard()
})

onBeforeUnmount(() => {
  runToken += 1
  clearCycleTimer()
  stopFrame()
  mediaQuery?.removeEventListener('change', handleMotionChange)
})

const label = computed(() =>
  String(phrases.value[activeIndex.value] ?? phrases.value[0] ?? '').trim(),
)
const minimal = computed(() => props.tileStyle === 'minimal')
const level = computed(() => clampUnit(props.depth))
const flat = computed(() => Math.min(1, level.value * 2))
const deep = computed(() => Math.max(0, level.value - 0.5) * 2)
const sheen = computed(() => (minimal.value ? 0 : clampUnit(props.glare)))
const shaded = computed(() => !minimal.value && deep.value > 0)

const rootClass = computed(() => [
  'split-flap-text',
  minimal.value && 'split-flap-text--minimal',
  sheen.value > 0 && 'split-flap-text--glare',
  props.className,
])

const componentStyle = computed(() => ({
  '--split-flap-tile-color': props.tileColor,
  '--split-flap-text-color': props.textColor,
  '--split-flap-radius': toCssUnit(props.tileRadius),
  '--split-flap-gap': toCssUnit(props.gap),
  '--split-flap-font-size': toCssUnit(props.fontSize),
  '--split-flap-flip-duration': `${Math.max(0.04, Number(props.flipDuration) || 0.12)}s`,
  '--split-flap-front-from': round(1 + 0.08 * flat.value),
  '--split-flap-front-to': round(1 - 0.48 * flat.value - 0.3 * deep.value),
  '--split-flap-back-from': round(1 - 0.42 * flat.value - 0.3 * deep.value),
  '--split-flap-hinge': `calc(1px + ${round(deep.value * 0.05)}em)`,
  '--split-flap-hinge-shade': round(0.25 + 0.39 * flat.value + 0.21 * deep.value),
  '--split-flap-drop': round(0.28 * flat.value + 0.2 * deep.value),
  '--split-flap-lift': round(0.4 + 0.6 * flat.value + 0.7 * deep.value),
  '--split-flap-cast': round(deep.value * 0.62),
  '--split-flap-edge': `${round(deep.value * 0.035)}em`,
  '--split-flap-split': `${round(0.015 + level.value * 0.06)}em`,
  '--split-flap-glare': round(sheen.value * 0.55),
}))
</script>

<style scoped>
.split-flap-text {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: var(--split-flap-gap, 6px);
  color: var(--split-flap-text-color, #faf9f5);
  font-family:
    'SFMono-Regular', 'Roboto Mono', 'Cascadia Code', 'Liberation Mono', Menlo, monospace;
  font-size: var(--split-flap-font-size, 52px);
  font-weight: 760;
  line-height: 1;
  letter-spacing: 0.035em;
  white-space: pre;
  user-select: none;
  font-variant-numeric: tabular-nums;
}

.split-flap-text__sr {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.split-flap-text__tile {
  position: relative;
  flex: none;
  width: 0.78em;
  height: 1.08em;
  overflow: hidden;
  border-radius: var(--split-flap-radius, 8px);
  background:
    radial-gradient(circle at 50% 0%, rgba(255, 255, 255, 0.16), transparent 44%),
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--split-flap-tile-color, #141413) 82%, white),
      var(--split-flap-tile-color, #141413)
    );
  box-shadow:
    0 0.035em 0.08em rgba(255, 255, 255, 0.08) inset,
    0 -0.05em 0.1em rgba(0, 0, 0, 0.38) inset,
    0 calc(0.16em * var(--split-flap-lift, 1)) calc(0.38em * var(--split-flap-lift, 1))
      rgba(0, 0, 0, var(--split-flap-drop, 0.28));
  perspective: 10em;
  transform-style: preserve-3d;
  isolation: isolate;
}

.split-flap-text__tile::before {
  content: '';
  position: absolute;
  z-index: var(--split-flap-hinge-layer, 8);
  top: calc(50% - var(--split-flap-hinge, 1px) / 2);
  left: 0;
  width: 100%;
  height: var(--split-flap-hinge, 1px);
  background: linear-gradient(
    90deg,
    transparent,
    rgba(255, 255, 255, 0.18) 18%,
    rgba(0, 0, 0, var(--split-flap-hinge-shade, 0.64)) 50%,
    rgba(255, 255, 255, 0.14) 82%,
    transparent
  );
  box-shadow:
    0 -1px 0 rgba(255, 255, 255, 0.08),
    0 1px 0 rgba(0, 0, 0, 0.5);
  pointer-events: none;
}

.split-flap-text__tile::after {
  content: '';
  position: absolute;
  inset: 0;
  z-index: var(--split-flap-border-layer, 9);
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: inherit;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.2) inset;
  pointer-events: none;
}

.split-flap-text__half,
.split-flap-text__flap {
  position: absolute;
  left: 0;
  width: 100%;
  height: 50%;
  overflow: hidden;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.07), transparent 34%),
    var(--split-flap-tile-color, #141413);
  backface-visibility: hidden;
}

.split-flap-text__half--top,
.split-flap-text__flap--front {
  top: 0;
}

.split-flap-text__half--bottom,
.split-flap-text__flap--back {
  bottom: 0;
  background:
    linear-gradient(0deg, rgba(255, 255, 255, 0.06), transparent 38%),
    color-mix(in srgb, var(--split-flap-tile-color, #141413) 92%, black);
}

.split-flap-text__char {
  position: absolute;
  left: 0;
  width: 100%;
  height: 200%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--split-flap-text-color, #faf9f5);
  text-shadow:
    0 0.025em 0 rgba(255, 255, 255, 0.16),
    0 0.09em 0.16em rgba(0, 0, 0, 0.42);
}

.split-flap-text__half--top .split-flap-text__char,
.split-flap-text__flap--front .split-flap-text__char {
  top: 0;
}

.split-flap-text__half--bottom .split-flap-text__char,
.split-flap-text__flap--back .split-flap-text__char {
  bottom: 0;
}

.split-flap-text__flap {
  z-index: var(--split-flap-moving-layer, 6);
  will-change: transform, filter;
  transform-style: preserve-3d;
}

.split-flap-text__flap--front {
  transform-origin: center bottom;
  box-shadow: inset 0 var(--split-flap-edge, 0em) 0 rgba(255, 255, 255, 0.16);
  animation: split-flap-front var(--split-flap-flip-duration, 0.12s) linear both;
}

.split-flap-text__flap--back {
  transform-origin: center top;
  transform: rotateX(90deg);
  box-shadow: inset 0 calc(var(--split-flap-edge, 0em) * -1) 0 rgba(0, 0, 0, 0.4);
  animation: split-flap-back var(--split-flap-flip-duration, 0.12s) linear both;
}

.split-flap-text__shade {
  position: absolute;
  z-index: var(--split-flap-shade-layer, 4);
  left: 0;
  width: 100%;
  height: 50%;
  pointer-events: none;
  animation: split-flap-shade-top var(--split-flap-flip-duration, 0.12s) linear both;
}

.split-flap-text__shade--top {
  top: 0;
  background: linear-gradient(0deg, rgba(0, 0, 0, var(--split-flap-cast, 0)), transparent 85%);
}

.split-flap-text__shade--bottom {
  bottom: 0;
  background: linear-gradient(180deg, rgba(0, 0, 0, var(--split-flap-cast, 0)), transparent 90%);
  animation-name: split-flap-shade-bottom;
}

.split-flap-text--glare .split-flap-text__flap::after {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
  background: linear-gradient(
      180deg,
      transparent 32%,
      rgba(255, 255, 255, var(--split-flap-glare, 0)) 50%,
      transparent 68%
    )
    0 100% / 100% 300% no-repeat;
  animation: split-flap-glare-front var(--split-flap-flip-duration, 0.12s) linear both;
}

.split-flap-text--glare .split-flap-text__flap--back::after {
  animation-name: split-flap-glare-back;
}

.split-flap-text--minimal .split-flap-text__tile {
  background: none;
  box-shadow: none;
  -webkit-mask:
    linear-gradient(#000 0 0) top / 100% calc(50% - var(--split-flap-split, 0.045em) / 2) no-repeat,
    linear-gradient(#000 0 0) bottom / 100% calc(50% - var(--split-flap-split, 0.045em) / 2)
      no-repeat;
  mask:
    linear-gradient(#000 0 0) top / 100% calc(50% - var(--split-flap-split, 0.045em) / 2) no-repeat,
    linear-gradient(#000 0 0) bottom / 100% calc(50% - var(--split-flap-split, 0.045em) / 2)
      no-repeat;
}

.split-flap-text--minimal .split-flap-text__tile::before,
.split-flap-text--minimal .split-flap-text__tile::after,
.split-flap-text--minimal .split-flap-text__flap::after {
  display: none;
}

.split-flap-text--minimal .split-flap-text__half,
.split-flap-text--minimal .split-flap-text__flap {
  background: none;
  box-shadow: none;
}

.split-flap-text--minimal .split-flap-text__char {
  text-shadow: none;
}

.split-flap-text--minimal .split-flap-text__tile.is-flipping .split-flap-text__half--top {
  animation: split-flap-reveal var(--split-flap-flip-duration, 0.12s) linear both;
}

.split-flap-text--minimal .split-flap-text__tile.is-flipping .split-flap-text__half--bottom {
  animation: split-flap-cover var(--split-flap-flip-duration, 0.12s) linear both;
}

@keyframes split-flap-front {
  0% {
    transform: rotateX(0deg);
    filter: brightness(var(--split-flap-front-from, 1.08));
    animation-timing-function: cubic-bezier(0.55, 0.055, 0.675, 0.19);
  }

  50%,
  100% {
    transform: rotateX(-90deg);
    filter: brightness(var(--split-flap-front-to, 0.52));
  }
}

@keyframes split-flap-back {
  0%,
  50% {
    transform: rotateX(90deg);
    filter: brightness(var(--split-flap-back-from, 0.58));
    animation-timing-function: cubic-bezier(0.215, 0.61, 0.355, 1);
  }

  100% {
    transform: rotateX(0deg);
    filter: brightness(1);
  }
}

@keyframes split-flap-shade-top {
  0%,
  32% {
    opacity: 1;
  }

  50%,
  100% {
    opacity: 0;
  }
}

@keyframes split-flap-shade-bottom {
  0% {
    opacity: 0;
    animation-timing-function: cubic-bezier(0.55, 0.055, 0.675, 0.19);
  }

  50%,
  100% {
    opacity: 1;
  }
}

@keyframes split-flap-glare-front {
  0% {
    background-position: 0 100%;
    opacity: 0;
  }

  30% {
    opacity: 1;
  }

  50%,
  100% {
    background-position: 0 0%;
    opacity: 0.75;
  }
}

@keyframes split-flap-glare-back {
  0%,
  50% {
    background-position: 0 100%;
    opacity: 0.75;
  }

  100% {
    background-position: 0 0%;
    opacity: 0;
  }
}

@keyframes split-flap-reveal {
  0% {
    clip-path: inset(0 0 100% 0);
  }

  23.14% {
    clip-path: inset(0 0 99.21% 0);
  }

  29.67% {
    clip-path: inset(0 0 95.55% 0);
  }

  33.95% {
    clip-path: inset(0 0 89.09% 0);
  }

  37.41% {
    clip-path: inset(0 0 79.46% 0);
  }

  40.56% {
    clip-path: inset(0 0 66.05% 0);
  }

  43.73% {
    clip-path: inset(0 0 47.69% 0);
  }

  47.38% {
    clip-path: inset(0 0 21.22% 0);
  }

  50%,
  100% {
    clip-path: inset(0 0 0 0);
  }
}

@keyframes split-flap-cover {
  0%,
  50% {
    clip-path: inset(0 0 0 0);
  }

  54.42% {
    clip-path: inset(35.75% 0 0 0);
  }

  57.44% {
    clip-path: inset(55.86% 0 0 0);
  }

  60.39% {
    clip-path: inset(70.63% 0 0 0);
  }

  63.65% {
    clip-path: inset(81.86% 0 0 0);
  }

  67.65% {
    clip-path: inset(90.23% 0 0 0);
  }

  73.17% {
    clip-path: inset(96% 0 0 0);
  }

  82.62% {
    clip-path: inset(99.25% 0 0 0);
  }

  100% {
    clip-path: inset(100% 0 0 0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .split-flap-text__flap,
  .split-flap-text__flap::after,
  .split-flap-text__shade,
  .split-flap-text__half {
    animation: none !important;
  }
}
</style>
