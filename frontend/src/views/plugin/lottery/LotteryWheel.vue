<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { usePreferredReducedMotion } from '@vueuse/core'
import { gsap } from 'gsap'
import type { LotteryPrize } from './useLottery'

// LotteryWheel.vue renders probability-sized prize sectors and positions the selected
// award beneath a fixed pointer. The parent supplies server-configured prizes and
// the receipt's matching index; this component never selects an award or changes
// its probability. Cumulative odds determine both each sector's area and its landing
// angle. Narrow sectors use list numbers when they fit, while the adjacent prize list
// keeps every award's name, amount, and odds readable without enlarging its area.
//
// An unresolved request rotates at constant speed. Its accepted award replaces that
// loop with a forward-only deceleration to the sector center, then emits settled.
// Reduced motion uses immediate positioning. Preference changes and unmount stop
// owned GSAP work; the completion callback is released without retaining a detached
// SVG or leaving the parent waiting for an animation that can no longer complete.

const props = defineProps<{
  prizes: LotteryPrize[]
  spinning: boolean
  target: number | null
  disabled: boolean
  buttonLabel: string
}>()
const emit = defineEmits<{
  spin: []
  settled: []
}>()
const rotor = ref<SVGGElement | null>(null)
const reducedMotion = usePreferredReducedMotion()
const rotation = { angle: 0 }
let tween: gsap.core.Tween | null = null
const sectors = computed(() => {
  const totalProbability = props.prizes.reduce((total, prize) => total + prize.probability, 0)
  let startAngle = 0
  return props.prizes.map((prize, index) => {
    const arc = totalProbability > 0 ? (prize.probability / totalProbability) * 360 : 0
    const center = startAngle + arc / 2
    const start = point(startAngle, 184)
    const end = point(startAngle + arc, 184)
    // Full labels need room for the award name; smaller sectors share the list's numbering.
    const showName = arc >= 32
    const showNumber = arc >= 8
    const label = point(center, showName ? 126 : 156)
    const path =
      arc >= 360
        ? 'M 200 16 A 184 184 0 1 1 200 384 A 184 184 0 1 1 200 16'
        : arc > 0
          ? `M 200 200 L ${start.x} ${start.y} A 184 184 0 ${arc > 180 ? 1 : 0} 1 ${end.x} ${end.y} Z`
          : ''
    startAngle += arc
    return { prize, path, x: label.x, y: label.y, angle: center, index, showName, showNumber }
  })
})

/** point projects clockwise degrees from the top into SVG coordinates. */
function point(degrees: number, radius: number) {
  const radians = ((degrees - 90) * Math.PI) / 180
  return { x: 200 + Math.cos(radians) * radius, y: 200 + Math.sin(radians) * radius }
}

/** paint applies the current GSAP angle around the SVG's fixed center. */
function paint(): void {
  rotor.value?.setAttribute('transform', `rotate(${rotation.angle} 200 200)`)
}

/** animate follows request state while preserving a forward landing on the receipt.
 * The accepted sector replaces any waiting loop. Completion informs the parent only
 * after landing, including when reduced motion bypasses the animation entirely.
 *
 * SVG sectors start at twelve o'clock and accumulate each prize's probability
 * clockwise. Their shared center angle puts the chosen sector under the stationary
 * pointer. Whole turns preserve that identity while letting the final tween slow
 * naturally. Interruptions kill the previous tween before scheduling another owner.
 */
function animate(): void {
  tween?.kill()
  tween = null
  if (!props.spinning) return
  if (props.target !== null && props.target >= 0 && props.target < props.prizes.length) {
    const landing = (360 - sectors.value[props.target]!.angle) % 360
    const forward = (landing - (rotation.angle % 360) + 360) % 360
    if (reducedMotion.value === 'reduce') {
      rotation.angle = landing
      paint()
      emit('settled')
      return
    }
    tween = gsap.to(rotation, {
      angle: rotation.angle + 360 * 5 + forward,
      duration: 5.2,
      ease: 'power3.out',
      onUpdate: paint,
      onComplete: () => {
        rotation.angle = landing
        paint()
        emit('settled')
      },
    })
    return
  }
  if (reducedMotion.value === 'reduce') return
  rotation.angle %= 360
  tween = gsap.to(rotation, {
    angle: rotation.angle + 360,
    duration: 1,
    ease: 'none',
    repeat: -1,
    onUpdate: paint,
  })
}

watch(() => [props.spinning, props.target, reducedMotion.value], animate, { flush: 'post' })
onBeforeUnmount(() => tween?.kill())
</script>

<template>
  <div class="lottery-wheel" :class="{ 'is-spinning': spinning }">
    <svg class="lottery-wheel-svg" viewBox="0 0 400 400" aria-hidden="true">
      <circle class="lottery-wheel-rim" cx="200" cy="200" r="198" />
      <g ref="rotor">
        <g v-for="sector in sectors" :key="sector.index">
          <title>{{ String(sector.index + 1).padStart(2, '0') }} {{ sector.prize.name }}</title>
          <path
            :d="sector.path"
            class="lottery-sector"
            :class="`lottery-sector-${sector.index % 3}`"
          />
          <g
            v-if="sector.showNumber"
            :transform="`translate(${sector.x} ${sector.y}) rotate(${sector.angle})`"
          >
            <template v-if="sector.showName">
              <text class="lottery-sector-name" y="-10" text-anchor="middle">
                {{ sector.prize.name }}
              </text>
              <text class="lottery-sector-amount" y="14" text-anchor="middle">
                ${{ Number(sector.prize.amount).toFixed(2) }}
              </text>
            </template>
            <text v-else class="lottery-sector-number" text-anchor="middle">
              {{ String(sector.index + 1).padStart(2, '0') }}
            </text>
          </g>
        </g>
      </g>
      <circle class="lottery-wheel-inner-ring" cx="200" cy="200" r="188" />
      <path class="lottery-wheel-pointer" d="M 185 4 Q 200 -2 215 4 L 200 40 Z" />
    </svg>
    <button class="lottery-wheel-button" type="button" :disabled="disabled" @click="emit('spin')">
      <span>{{ buttonLabel }}</span>
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M 5 12 H 19 M 13 6 L 19 12 L 13 18" />
      </svg>
    </button>
  </div>
</template>
