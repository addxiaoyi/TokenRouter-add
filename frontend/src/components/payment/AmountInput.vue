<template>
  <div class="amount-stage">
    <!-- Editorial instrument header pairs a vermilion datum bar with active checkout bounds. -->
    <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
      <label
        for="payment-custom-amount"
        class="inline-flex items-center gap-2.5 text-label font-medium tracking-[0.03em] text-gray-700 dark:text-dark-200"
      >
        <span aria-hidden="true" class="h-[1.5px] w-3.5 bg-primary-600 dark:bg-primary-400" />
        <span>{{ label || t('payment.customAmount') }}</span>
      </label>
      <span
        v-if="min > 0 || max > 0"
        class="font-mono text-xs tabular-nums tracking-[0.04em] text-gray-500 dark:text-dark-400"
      >
        {{ placeholderText }}
      </span>
    </div>

    <!-- Monumental superscript-currency serif numeral paired with an architectural credit plinth. -->
    <div class="mt-3 flex flex-wrap items-end justify-between gap-x-5 gap-y-2 md:mt-4">
      <div
        class="flex min-w-0 basis-full items-start gap-2 rounded-dialog border border-black/10 bg-white/50 px-3 py-2 focus-within:ring-2 focus-within:ring-primary-500/40 dark:border-white/10 dark:bg-white/[0.04] md:flex-1 md:basis-auto md:border-0 md:bg-transparent md:p-0 md:focus-within:ring-0 md:dark:bg-transparent"
      >
        <span
          class="mt-1.5 select-none font-serif text-3xl font-light leading-none text-primary-600 sm:mt-2 sm:text-4xl dark:text-primary-400"
        >
          {{ symbol }}
        </span>
        <input
          id="payment-custom-amount"
          type="text"
          inputmode="decimal"
          :value="customText"
          :placeholder="placeholderText"
          enterkeyhint="done"
          class="w-full min-w-0 bg-transparent font-serif text-4xl font-light leading-tight tracking-[-0.035em] tabular-nums text-[color:var(--tr-color-text)] placeholder:text-xl placeholder:text-gray-400 focus:outline-none dark:placeholder:text-dark-400 md:min-w-[5.5rem] md:text-[clamp(4.25rem,7.8vw,6.75rem)] md:leading-[0.88] md:tracking-[-0.045em] md:placeholder:text-3xl"
          @input="handleInput"
        />
      </div>
      <slot name="echo" />
    </div>

    <!-- Dual-rail framed logarithmic vernier slide-rule supports direct scrubbing and keyboard detents. -->
    <div class="mt-3 md:mt-6">
      <div
        ref="rulerTrackRef"
        data-testid="amount-vernier-ruler"
        role="slider"
        tabindex="0"
        :aria-label="label || t('payment.amountLabel')"
        :aria-valuemin="scaleMinBound"
        :aria-valuemax="scaleMaxBound"
        :aria-valuenow="modelValue ?? 0"
        :class="[
          'vernier-slide-rule group relative touch-pan-y select-none border-y border-black/[0.12] bg-white/35 px-2.5 py-2.5 transition-colors duration-fast hover:border-black/[0.22] focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/45 dark:border-white/[0.14] dark:bg-white/[0.025] dark:hover:border-white/[0.24]',
          isScrubbing ? 'cursor-grabbing' : 'cursor-ew-resize',
        ]"
        @pointerdown="onRulerPointerDown"
        @keydown="onRulerKeydown"
      >
        <div class="relative py-0.5" aria-hidden="true">
          <!-- 41 calibrated vertical vernier graduations illuminate progressively behind the reticle. -->
          <div class="flex items-center justify-between">
            <span
              v-for="tick in vernierTicks"
              :key="tick.index"
              :class="[
                'w-px transition-colors duration-fast',
                tick.major ? 'h-5' : tick.medium ? 'h-3.5' : 'h-2',
                tick.active
                  ? 'bg-primary-600/80 dark:bg-primary-400/85'
                  : tick.major
                    ? 'bg-black/[0.22] dark:bg-white/[0.24]'
                    : 'bg-black/[0.11] dark:bg-white/[0.12]',
              ]"
            />
          </div>

          <!-- Center datum hairline and active vermilion ink filament. -->
          <div
            class="pointer-events-none absolute inset-x-0 top-1/2 h-px -translate-y-1/2 bg-black/[0.10] dark:bg-white/[0.10]"
          />
          <div
            :class="[
              'ruler-fill pointer-events-none absolute left-0 top-1/2 h-[2px] -translate-y-1/2 rounded-full bg-gradient-to-r from-primary-500/45 via-primary-500/90 to-primary-600 dark:from-primary-400/35 dark:via-primary-400/90 dark:to-primary-400',
              isScrubbing && 'ruler-no-transition',
            ]"
            :style="{ width: `${rulerProgressPercent}%` }"
          />

          <!-- Optical vernier reticle window bisected by a precision center sightline. -->
          <span
            v-if="rulerProgressPercent > 0 || isScrubbing"
            :class="[
              'ruler-needle pointer-events-none absolute top-1/2 flex h-7 w-3.5 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-compact border border-primary-600 bg-[color:var(--tr-color-surface)] shadow-sm ring-2 ring-primary-500/15 transition-transform duration-fast dark:border-primary-400',
              isScrubbing ? 'scale-110 ruler-no-transition' : 'group-hover:scale-105',
            ]"
            :style="{ left: `${rulerProgressPercent}%` }"
          >
            <span class="h-4 w-[1.5px] rounded-full bg-primary-600 dark:bg-primary-400" />
          </span>
        </div>
      </div>

      <!-- Open hairline calibration matrix switches cleanly between 3x3 specimen cells and 1x9 bar. -->
      <div v-if="filteredAmounts.length > 0" class="amount-preset-matrix mt-3">
        <button
          v-for="amt in filteredAmounts"
          :key="amt"
          type="button"
          :aria-pressed="modelValue === amt"
          :class="[
            'amount-preset-cell group relative flex min-h-9 min-w-0 items-baseline justify-center gap-0.5 px-2 py-2 tabular-nums transition-[background-color,color,box-shadow] duration-fast focus:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500/45',
            modelValue === amt
              ? 'amount-preset-cell-active font-semibold'
              : 'text-gray-600 hover:bg-white/60 hover:text-[color:var(--tr-color-text)] dark:text-dark-300 dark:hover:bg-white/[0.04] dark:hover:text-white',
          ]"
          @click="selectAmount(amt)"
        >
          <span
            v-if="modelValue === amt"
            aria-hidden="true"
            class="pointer-events-none absolute inset-x-0 top-0 h-[2px] bg-primary-500 dark:bg-primary-400"
          />
          <span
            :class="[
              'text-xs transition-opacity duration-fast',
              modelValue === amt ? 'opacity-75' : 'opacity-55 group-hover:opacity-80',
            ]"
          >
            {{ symbol }}
          </span>
          <span class="font-serif text-[15px] tracking-[-0.015em]">
            {{ formatNumberLocaleString(amt) }}
          </span>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatNumberLocaleString } from '@/utils/format'
import { currencySymbol } from '@/utils/payment/currency'

/**
 * AmountInput.vue edits a recharge amount through a monumental decimal field, a directly
 * scrubbable dual-rail logarithmic vernier slide-rule, and a container-adaptive calibration
 * matrix. Nonpositive limits leave the corresponding range unbounded while preset stops filter
 * to the active checkout range.
 *
 * Custom entry retains decimal text separately from its nullable numeric model so a partially
 * entered amount remains editable. Dragging or pressing keyboard arrows on the vernier slide-rule
 * maps pointer position logarithmically across the active bounds, snapping magnetically when
 * close to a configured preset stop and rounding intermediate drags to clean architectural
 * increments. Input precision is limited to two decimal places by this control.
 */

const props = withDefaults(
  defineProps<{
    amounts?: number[] // suggested recharge amounts
    /**
     * modelValue replaces customText when nonnull and different from its numeric text;
     * null retains the current partial input for continued editing.
     */
    modelValue: number | null
    min?: number // inclusive minimum, zero unbounded
    max?: number // inclusive maximum, zero unbounded
    /** currency selects the input symbol; an empty value uses the shared default payment currency. */
    currency?: string
    /** label overrides the accessible field heading above the numeral editor when supplied. */
    label?: string
  }>(),
  {
    amounts: () => [10, 20, 50, 100, 200, 500, 1000, 2000, 5000],
    min: 0,
    max: 0,
    currency: '',
    label: '',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: number | null] // validated recharge amount update
}>()

const { t } = useI18n()

// Forty-one divisions give five major octave pillars of eight fine subdivisions across the beam.
const VERNIER_TICK_COUNT = 41
// A 1.8% logarithmic capture radius lets pointer scrubs lock cleanly onto preset benchmarks.
const PRESET_MAGNET_TOLERANCE_PERCENT = 1.8
// Custom entry accepts at most two decimals; currency-specific display precision is applied
// separately by checkout amount formatting.
const AMOUNT_PATTERN = /^\d*(\.\d{0,2})?$/

// The editable text retains partial decimal input while the emitted model carries a positive
// number or null.
const customText = ref('')
const rulerTrackRef = ref<HTMLElement | null>(null)
const isScrubbing = ref(false)
let touchOrigin: PointerEvent | null = null
let pendingScrubFrame = 0
let pendingScrubClientX = 0

// The payment symbol can contain several characters, so the input retains enough prefix space
// for labels such as NZ$ or KWD.
const symbol = computed(() => currencySymbol(props.currency))

// 0 = no limit
const filteredAmounts = computed(() =>
  props.amounts.filter(
    (a) => (props.min <= 0 || a >= props.min) && (props.max <= 0 || a <= props.max),
  ),
)

// Resolve positive logarithmic endpoints from explicit limits first, falling back to preset bounds.
const scaleMinBound = computed(() => (props.min > 0 ? props.min : (filteredAmounts.value[0] ?? 10)))
const scaleMaxBound = computed(() =>
  props.max > 0 ? props.max : (filteredAmounts.value[filteredAmounts.value.length - 1] ?? 5000),
)

/**
 * amountToLogPercent converts a positive amount into its 0..100 logarithmic coordinate along
 * the drafting ruler so lower denominations remain spacious beside high tiers.
 */
function amountToLogPercent(value: number): number {
  const minBound = scaleMinBound.value
  const maxBound = scaleMaxBound.value
  if (value <= 0 || minBound <= 0 || maxBound <= minBound) return 0
  const clamped = Math.min(maxBound, Math.max(minBound, value))
  return Math.round((Math.log(clamped / minBound) / Math.log(maxBound / minBound)) * 1000) / 10
}

/**
 * snapArchitecturalAmount quantizes continuous logarithmic scrubbing to clean whole increments
 * scaled to the current order of magnitude while remaining inside checkout bounds.
 */
function snapArchitecturalAmount(raw: number): number {
  const minBound = scaleMinBound.value
  const maxBound = scaleMaxBound.value
  let step = 1
  if (raw >= 2500) {
    step = 100
  } else if (raw >= 1000) {
    step = 50
  } else if (raw >= 200) {
    step = 10
  } else if (raw >= 50) {
    step = 5
  }
  const snapped = Math.round(raw / step) * step
  return Math.min(maxBound, Math.max(minBound, snapped))
}

/**
 * logPercentToAmount maps a 0..100 ruler fraction back to an amount, locking onto a nearby
 * preset benchmark when within the magnetic tolerance window.
 */
function logPercentToAmount(percent: number): number {
  const clampedPercent = Math.min(100, Math.max(0, percent))
  for (const preset of filteredAmounts.value) {
    if (Math.abs(amountToLogPercent(preset) - clampedPercent) <= PRESET_MAGNET_TOLERANCE_PERCENT) {
      return preset
    }
  }
  const minBound = scaleMinBound.value
  const maxBound = scaleMaxBound.value
  if (minBound <= 0 || maxBound <= minBound) return minBound
  const raw = minBound * Math.pow(maxBound / minBound, clampedPercent / 100)
  return snapArchitecturalAmount(raw)
}

// rulerProgressPercent tracks the active amount logarithmically across the drafting scale.
const rulerProgressPercent = computed(() => amountToLogPercent(props.modelValue ?? 0))

// vernierTicks builds the 41 drafting graduations and illuminates every tick reached by the reticle.
const vernierTicks = computed(() =>
  Array.from({ length: VERNIER_TICK_COUNT }, (_, index) => {
    const percent = (index / (VERNIER_TICK_COUNT - 1)) * 100
    return {
      index,
      major: index % 8 === 0,
      medium: index % 4 === 0 && index % 8 !== 0,
      active: rulerProgressPercent.value > 0 && percent <= rulerProgressPercent.value + 0.25,
    }
  }),
)

const placeholderText = computed(() => {
  if (props.min > 0 && props.max > 0) return `${props.min} - ${props.max}`
  if (props.min > 0) return `≥ ${props.min}`
  if (props.max > 0) return `≤ ${props.max}`
  return t('payment.enterAmount')
})

/**
 * selectAmount copies a preset into the input and emits its numeric value.
 */
function selectAmount(amt: number): void {
  customText.value = String(amt)
  emit('update:modelValue', amt)
}

/**
 * commitRulerClientX converts a horizontal viewport pointer coordinate into a calibrated
 * logarithmic amount update along the drafting track.
 */
function commitRulerClientX(clientX: number): void {
  const track = rulerTrackRef.value
  if (!track) return
  const rect = track.getBoundingClientRect()
  if (rect.width <= 0) return
  const percent = ((clientX - rect.left) / rect.width) * 100
  const nextAmount = logPercentToAmount(percent)
  if (nextAmount !== props.modelValue) {
    selectAmount(nextAmount)
  }
}

/**
 * onRulerPointerMove batches continuous horizontal ruler dragging into requestAnimationFrame
 * updates so scrubbing stays fluid without forced layout loops.
 */
function onRulerPointerMove(event: PointerEvent): void {
  if (touchOrigin) {
    if (event.pointerId !== touchOrigin.pointerId) return
    const dx = Math.abs(event.clientX - touchOrigin.clientX)
    const dy = Math.abs(event.clientY - touchOrigin.clientY)
    if (dx <= dy) return
    isScrubbing.value = true
  }
  pendingScrubClientX = event.clientX
  if (pendingScrubFrame !== 0) return
  pendingScrubFrame = window.requestAnimationFrame(() => {
    pendingScrubFrame = 0
    commitRulerClientX(pendingScrubClientX)
  })
}

/**
 * finishRulerScrub releases global pointer listeners and cancels any queued scrub frame.
 */
function finishRulerScrub(event?: PointerEvent): void {
  if (event && touchOrigin) {
    if (event.pointerId !== touchOrigin.pointerId) return
    if (event.type === 'pointerup') commitRulerClientX(event.clientX)
  }
  touchOrigin = null
  isScrubbing.value = false
  window.removeEventListener('pointermove', onRulerPointerMove)
  window.removeEventListener('pointerup', finishRulerScrub)
  window.removeEventListener('pointercancel', finishRulerScrub)
  if (pendingScrubFrame !== 0) {
    window.cancelAnimationFrame(pendingScrubFrame)
    pendingScrubFrame = 0
  }
}

/**
 * Touch taps commit on release so starting a vertical page scroll on the ruler
 * never changes the amount. Mouse presses and horizontal drags preview directly.
 */
function onRulerPointerDown(event: PointerEvent): void {
  if (event.button !== 0 || scaleMaxBound.value <= scaleMinBound.value) return
  if (event.pointerType === 'touch') {
    if (!event.isPrimary) return
    touchOrigin = event
  } else {
    isScrubbing.value = true
    commitRulerClientX(event.clientX)
  }
  window.addEventListener('pointermove', onRulerPointerMove)
  window.addEventListener('pointerup', finishRulerScrub)
  window.addEventListener('pointercancel', finishRulerScrub)
}

/**
 * onRulerKeydown steps across preset benchmarks or checkout bounds when the vernier slider
 * has keyboard focus.
 */
function onRulerKeydown(event: KeyboardEvent): void {
  const presets = filteredAmounts.value
  const current = props.modelValue ?? 0
  if (event.key === 'Home') {
    event.preventDefault()
    selectAmount(scaleMinBound.value)
    return
  }
  if (event.key === 'End') {
    event.preventDefault()
    selectAmount(scaleMaxBound.value)
    return
  }
  if (event.key === 'ArrowRight' || event.key === 'ArrowUp' || event.key === 'PageUp') {
    event.preventDefault()
    const nextPreset = presets.find((amt) => amt > current)
    selectAmount(nextPreset ?? scaleMaxBound.value)
    return
  }
  if (event.key === 'ArrowLeft' || event.key === 'ArrowDown' || event.key === 'PageDown') {
    event.preventDefault()
    const prevPreset = [...presets].reverse().find((amt) => amt < current)
    selectAmount(prevPreset ?? scaleMinBound.value)
  }
}

// Clear active ruler scrubbing listeners and scheduled animation frames if unmounted mid-drag.
onBeforeUnmount(() => {
  finishRulerScrub()
})

/**
 * handleInput accepts decimal text with at most two fractional digits and updates the
 * checkout model. Accepted text stays in customText even when it currently represents no
 * positive amount, allowing an empty field or partial decimal to remain editable. Empty,
 * zero, and unparseable accepted values emit null; positive parsed values emit their
 * number. A pattern mismatch returns before changing either component state or emitted
 * model, leaving the current value for the next valid input event.
 */
function handleInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const val = input.value
  if (!AMOUNT_PATTERN.test(val)) {
    input.value = customText.value
    return
  }
  customText.value = val
  if (val === '') {
    emit('update:modelValue', null)
    return
  }
  const num = parseFloat(val)
  if (!isNaN(num) && num > 0) {
    emit('update:modelValue', num)
  } else {
    emit('update:modelValue', null)
  }
}

// A nonnull parent update refreshes the editing text, while null keeps the current partial decimal available for the next keystroke.
watch(
  () => props.modelValue,
  (v) => {
    if (v !== null && String(v) !== customText.value) {
      customText.value = String(v)
    }
  },
  { immediate: true },
)
</script>

<style scoped>
.amount-stage {
  container-type: inline-size;
}

/* Open hairline specimen matrix eliminates orphan wrapping at both narrow and wide widths. */
.amount-preset-matrix {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border-bottom: 1px solid rgb(20 20 19 / 0.09);
}

.dark .amount-preset-matrix {
  border-bottom-color: rgb(255 255 255 / 0.1);
}

.amount-preset-cell {
  border-top: 1px solid rgb(20 20 19 / 0.08);
  border-right: 1px solid rgb(20 20 19 / 0.08);
}

.dark .amount-preset-cell {
  border-top-color: rgb(255 255 255 / 0.09);
  border-right-color: rgb(255 255 255 / 0.09);
}

.amount-preset-cell:nth-child(3n),
.amount-preset-cell:last-child {
  border-right: 0;
}

@container (min-width: 35rem) {
  .amount-preset-matrix {
    grid-template-columns: repeat(9, minmax(0, 1fr));
  }

  .amount-preset-cell:nth-child(3n) {
    border-right: 1px solid rgb(20 20 19 / 0.08);
  }

  .dark .amount-preset-cell:nth-child(3n) {
    border-right-color: rgb(255 255 255 / 0.09);
  }

  .amount-preset-cell:nth-child(9n),
  .amount-preset-cell:last-child {
    border-right: 0;
  }
}

.amount-preset-cell-active {
  background: var(--tr-color-brand);
  color: var(--tr-color-brand-contrast);
}

.dark .amount-preset-cell-active {
  background: color-mix(in srgb, var(--tr-color-surface) 92%, white 8%);
  color: var(--tr-color-text);
  box-shadow: inset 0 0 0 1px rgb(255 255 255 / 0.16);
}

/* Spring interpolation lets the drafting reticle glide cleanly across logarithmic preset stops. */
.ruler-fill {
  transition: width var(--motion-normal) var(--motion-spring);
}

.ruler-needle {
  transition: left var(--motion-normal) var(--motion-spring);
}

.ruler-no-transition {
  transition: none !important;
}

@media (max-width: 767px) {
  .amount-preset-matrix {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.5rem;
    border: 0;
  }

  .amount-stage .amount-preset-cell {
    min-height: 2.75rem;
    align-items: center;
    border: 1px solid var(--tr-color-border);
    border-radius: var(--radius-dialog);
  }

  .amount-stage .amount-preset-cell-active {
    border-color: var(--tr-color-accent);
  }
}

@media (prefers-reduced-motion: reduce) {
  .ruler-fill,
  .ruler-needle {
    transition: none;
  }
}
</style>
