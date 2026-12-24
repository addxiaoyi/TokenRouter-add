<template>
  <!-- Keep each payment method and its fee together on touch screens. -->
  <div
    v-if="compact"
    role="group"
    :aria-label="t('payment.paymentMethod')"
    class="grid gap-2 sm:grid-cols-2"
  >
    <button
      v-for="method in sortedMethods"
      :key="method.type"
      type="button"
      :disabled="!method.available"
      :aria-pressed="selected === method.type"
      class="flex min-h-14 min-w-0 items-center gap-3 rounded-dialog border px-3 py-2.5 text-left focus-visible:ring-2 focus-visible:ring-primary-500/40 disabled:opacity-60"
      :class="
        selected === method.type && method.available
          ? 'border-primary-500 bg-primary-500/8'
          : 'border-black/10 bg-white/50 dark:border-white/10 dark:bg-white/[0.04]'
      "
      @click="selectMethod(method)"
    >
      <Icon
        v-if="method.type === 'epusdt' || method.type === 'nowpayments'"
        name="recharge"
        size="lg"
        class="shrink-0 text-primary-600 dark:text-primary-400"
      />
      <img
        v-else
        :src="paymentMethodIconUrl(method.type)"
        class="size-6 shrink-0 object-contain"
        alt=""
      />
      <span class="flex min-w-0 flex-1 flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
        <span class="break-words text-sm font-medium text-[color:var(--tr-color-text)]">{{
          methodLabel(method)
        }}</span>
        <span class="text-xs tabular-nums text-gray-500 dark:text-dark-300">{{
          method.available
            ? methodFeeLabel(method) || t('payment.dialFree')
            : t('payment.methodUnavailable')
        }}</span>
      </span>
      <Icon
        v-if="selected === method.type && method.available"
        name="checkCircle"
        size="md"
        class="shrink-0 text-primary-600 dark:text-primary-400"
      />
      <span
        v-else
        class="size-4 shrink-0 rounded-full border border-black/20 dark:border-white/20"
        aria-hidden="true"
      />
    </button>
  </div>
  <div v-else class="dial-stage">
    <div class="dial-stage-layout">
      <div
        ref="dialElementRef"
        data-testid="payment-dial"
        tabindex="0"
        role="group"
        :aria-label="t('payment.dialLabel')"
        :class="[
          'payment-dial relative shrink-0 select-none rounded-full focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/45',
          isDragging
            ? 'cursor-grabbing'
            : orbitalMethods.length > 1
              ? 'cursor-grab'
              : 'cursor-pointer',
        ]"
        @wheel="onDialWheel"
        @pointerdown="onDialPointerDown"
        @pointermove="onDialHoverMove"
        @pointerleave="resetHubTilt"
        @keydown="onDialKeydown"
      >
        <!-- Exterior parchment vernier ring anchors the dark obsidian chronograph disc onto the canvas. -->
        <svg
          viewBox="0 0 240 240"
          class="pointer-events-none absolute inset-0 h-full w-full text-gray-900 dark:text-dark-100"
          aria-hidden="true"
        >
          <circle
            cx="120"
            cy="120"
            r="118"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.14"
            stroke-width="0.85"
          />
          <path
            d="M 120 0 L 120 5 M 120 235 L 120 240 M 0 120 L 5 120"
            stroke="currentColor"
            stroke-opacity="0.28"
            stroke-width="1"
          />
        </svg>

        <!-- Deep matte obsidian urushi chronograph chassis with pointer-reactive lacquer sheen. -->
        <div
          class="payment-dial-chassis pointer-events-none absolute inset-[8px] overflow-hidden rounded-full"
          :style="hubTiltStyle"
          aria-hidden="true"
        >
          <div class="payment-dial-sheen absolute inset-0 rounded-full" />
        </div>

        <!-- Engraved ivory compass graduations and glowing East 3 o'clock vermilion escapement arc. -->
        <svg
          viewBox="0 0 240 240"
          class="dial-engraving pointer-events-none absolute inset-0 h-full w-full"
          aria-hidden="true"
        >
          <circle
            cx="120"
            cy="120"
            r="109"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.18"
            stroke-width="0.75"
          />
          <circle
            cx="120"
            cy="120"
            r="82"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.16"
            stroke-dasharray="1.5 5.5"
            stroke-width="0.85"
          />
          <line
            v-for="tick in DIAL_TICKS"
            :key="tick.index"
            :x1="tick.x1"
            :y1="tick.y1"
            :x2="tick.x2"
            :y2="tick.y2"
            stroke="currentColor"
            :stroke-opacity="tick.major ? 0.48 : 0.16"
            :stroke-width="tick.major ? 1.2 : 0.75"
            stroke-linecap="round"
          />
          <path
            d="M 225.3 91.8 A 109 109 0 0 1 225.3 148.2"
            fill="none"
            :class="hasActiveSelection ? 'text-primary-400' : 'opacity-35'"
            stroke="currentColor"
            stroke-width="2.25"
            stroke-linecap="round"
          />
          <path
            d="M 236 120 L 231.5 116.2 L 227 120 L 231.5 123.8 Z"
            :class="hasActiveSelection ? 'text-primary-400' : 'opacity-40'"
            fill="currentColor"
          />
        </svg>

        <!-- Counter-rotating celestial astrolabe filigree creates dual-layer mechanical parallax. -->
        <svg
          viewBox="0 0 240 240"
          :class="[
            'dial-counter-ring dial-engraving pointer-events-none absolute inset-0 h-full w-full',
            isDragging && 'dial-rotor-dragging',
          ]"
          :style="{ transform: `rotate(${counterFiligreeAngleDeg}deg)` }"
          aria-hidden="true"
        >
          <circle
            cx="120"
            cy="120"
            r="61"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.22"
            stroke-dasharray="2 6"
            stroke-width="0.85"
          />
          <path
            d="M 76.8 76.8 A 61 61 0 0 1 110 59.8 M 163.2 163.2 A 61 61 0 0 1 130 180.2"
            fill="none"
            stroke="currentColor"
            stroke-opacity="0.34"
            stroke-width="1"
            stroke-linecap="round"
          />
          <path
            d="M 120 55 L 120 63 M 120 177 L 120 185 M 55 120 L 63 120 M 177 120 L 185 120"
            stroke="currentColor"
            stroke-opacity="0.3"
            stroke-width="0.9"
            stroke-linecap="round"
          />
        </svg>

        <!-- Caliper ray bridges the 3 o'clock dock out to the adjacent folio or monolith. -->
        <span
          aria-hidden="true"
          :class="[
            'dial-caliper-ray pointer-events-none absolute right-[-1.25rem] top-1/2 hidden h-px w-5 -translate-y-1/2 transition-colors duration-fast',
            hasActiveSelection
              ? 'bg-primary-600/65 dark:bg-primary-400/65'
              : 'bg-black/[0.14] dark:bg-white/[0.16]',
          ]"
        />

        <!-- Spoked tourbillon rotor carries radial armatures and counter-rotated gateway jewels. -->
        <div
          data-testid="payment-dial-rotor"
          :class="[
            'dial-rotor pointer-events-none absolute inset-0',
            isDragging && 'dial-rotor-dragging',
          ]"
          :style="{ transform: `rotate(${renderedDialAngleDeg}deg)` }"
        >
          <!-- Radial tourbillon spokes physically link the center escapement axis to each station. -->
          <svg
            viewBox="0 0 240 240"
            class="dial-engraving pointer-events-none absolute inset-0 h-full w-full"
            aria-hidden="true"
          >
            <line
              v-for="spoke in rotorSpokes"
              :key="spoke.key"
              :x1="spoke.x1"
              :y1="spoke.y1"
              :x2="spoke.x2"
              :y2="spoke.y2"
              :class="spoke.active ? 'text-primary-400' : ''"
              stroke="currentColor"
              :stroke-opacity="spoke.active ? 0.78 : 0.16"
              :stroke-width="spoke.active ? 1.35 : 0.85"
              stroke-linecap="round"
            />
          </svg>

          <button
            v-for="node in orbitalMethods"
            :key="node.method.type"
            type="button"
            data-testid="payment-dial-node"
            :title="methodLabel(node.method)"
            :aria-label="methodLabel(node.method)"
            :aria-pressed="selected === node.method.type"
            :disabled="!node.method.available"
            :class="[
              'dial-node group pointer-events-auto absolute left-1/2 top-1/2 flex items-center justify-center rounded-full focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400/65',
              orbitalMethods.length > 8 ? 'dial-node-compact' : 'dial-node-regular',
              !node.method.available ? 'cursor-not-allowed opacity-30 grayscale' : 'cursor-pointer',
            ]"
            :style="nodeTransformStyle(node.orbitalAngleDeg)"
            @click="onDialNodeClick(node.method)"
          >
            <span
              :class="[
                'dial-node-disc flex h-full w-full items-center justify-center rounded-full border transition-[transform,border-color,background-color,box-shadow,filter,opacity] duration-fast',
                !node.method.available
                  ? 'border-white/[0.08] bg-white/[0.03]'
                  : selected === node.method.type
                    ? 'scale-115 border-primary-400 bg-[#faf9f5] text-[#141413] shadow-lg ring-4 ring-primary-400/25 dark:bg-[#faf9f5]'
                    : node.index === anchoredIndex
                      ? 'scale-105 border-white/[0.34] bg-white/[0.16]'
                      : 'border-white/[0.15] bg-white/[0.07] opacity-70 grayscale group-hover:scale-105 group-hover:border-white/[0.35] group-hover:bg-white/[0.92] group-hover:opacity-100 group-hover:grayscale-0',
              ]"
            >
              <Icon
                v-if="node.method.type === 'epusdt' || node.method.type === 'nowpayments'"
                name="recharge"
                size="md"
                :class="[
                  'h-[18px] w-[18px] shrink-0 transition-colors duration-fast',
                  selected === node.method.type
                    ? 'text-primary-600'
                    : 'text-[#faf9f5] group-hover:text-primary-600',
                ]"
                :animate-on-hover="false"
              />
              <img
                v-else
                :src="paymentMethodIconUrl(node.method.type)"
                :alt="methodLabel(node.method)"
                :class="[
                  'h-[18px] w-[18px] shrink-0 object-contain transition-[filter,opacity] duration-fast',
                  selected === node.method.type
                    ? 'opacity-100 grayscale-0'
                    : 'brightness-125 grayscale group-hover:brightness-100 group-hover:grayscale-0',
                ]"
                draggable="false"
              />
            </span>
          </button>
        </div>

        <!-- Elevated center crown shows only the station numeral and position; the plate beside the dial names the method. -->
        <div
          class="dial-center-hub pointer-events-none absolute left-1/2 top-1/2 flex flex-col items-center justify-center rounded-full text-center"
          :style="hubTiltStyle"
        >
          <div
            aria-hidden="true"
            class="pointer-events-none absolute inset-[4px] rounded-full border border-white/[0.14]"
          />
          <span
            aria-hidden="true"
            :class="[
              'pointer-events-none absolute right-[-13px] top-1/2 flex -translate-y-1/2 items-center transition-colors duration-fast',
              hasActiveSelection ? 'text-primary-400' : 'text-white/35',
            ]"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-current" />
            <span class="h-px w-3 bg-current" />
          </span>
          <span class="font-serif text-xs italic tracking-[0.12em] text-primary-300">
            {{ sortedMethods.length > 0 ? toRomanNumeral(anchoredIndex + 1) : 'I' }}
          </span>
          <span aria-hidden="true" class="my-1 h-px w-5 bg-current opacity-20" />
          <span class="font-mono text-xs tabular-nums opacity-65">
            {{ sortedMethods.length > 0 ? `${anchoredIndex + 1}/${sortedMethods.length}` : '0/0' }}
          </span>
        </div>
      </div>

      <!--
        The detail plate names the method docked at the dial pointer and shows its fee.
        Dial medallions are the picker, so the full roster only appears when more
        methods exist than the dial can seat.
      -->
      <div class="w-full min-w-0 flex-1">
        <div
          data-testid="payment-method-plate"
          class="border-y border-black/[0.10] py-4 dark:border-white/[0.10]"
        >
          <div class="flex min-w-0 items-center gap-3">
            <Icon
              v-if="
                spotlightMethod &&
                (spotlightMethod.type === 'epusdt' || spotlightMethod.type === 'nowpayments')
              "
              name="recharge"
              size="md"
              class="h-6 w-6 shrink-0 text-primary-600 dark:text-primary-400"
              :animate-on-hover="false"
            />
            <img
              v-else-if="spotlightMethod"
              :src="paymentMethodIconUrl(spotlightMethod.type)"
              alt=""
              :class="[
                'h-6 w-6 shrink-0 object-contain transition-[filter,opacity] duration-fast',
                hasActiveSelection ? 'opacity-100' : 'opacity-50 grayscale',
              ]"
            />
            <span
              data-testid="payment-method-active-label"
              :class="[
                'min-w-0 flex-1 truncate text-lg font-medium leading-snug transition-colors duration-fast',
                hasActiveSelection
                  ? 'text-[color:var(--tr-color-text)]'
                  : 'text-gray-500 dark:text-dark-400',
              ]"
            >
              {{ spotlightMethod ? methodLabel(spotlightMethod) : t('payment.dialPlaceholder') }}
            </span>
            <div v-if="sortedMethods.length > 1" class="flex shrink-0 items-center gap-1.5">
              <button
                type="button"
                data-testid="dial-prev"
                :aria-label="t('payment.dialPrevious')"
                :title="t('payment.dialPrevious')"
                :disabled="availableCount === 0"
                class="flex h-7 w-7 items-center justify-center rounded-full border border-black/[0.12] bg-white/55 text-gray-700 transition-[border-color,background-color,transform] duration-fast hover:border-black/[0.28] hover:bg-white active:scale-95 disabled:cursor-not-allowed disabled:opacity-40 dark:border-white/[0.14] dark:bg-white/[0.04] dark:text-dark-200 dark:hover:border-white/[0.28] dark:hover:bg-white/[0.08]"
                @click="stepMethod(-1)"
              >
                <Icon name="chevronLeft" size="sm" :animate-on-hover="false" />
              </button>
              <button
                type="button"
                data-testid="dial-next"
                :aria-label="t('payment.dialNext')"
                :title="t('payment.dialNext')"
                :disabled="availableCount === 0"
                class="flex h-7 w-7 items-center justify-center rounded-full border border-black/[0.12] bg-white/55 text-gray-700 transition-[border-color,background-color,transform] duration-fast hover:border-black/[0.28] hover:bg-white active:scale-95 disabled:cursor-not-allowed disabled:opacity-40 dark:border-white/[0.14] dark:bg-white/[0.04] dark:text-dark-200 dark:hover:border-white/[0.28] dark:hover:bg-white/[0.08]"
                @click="stepMethod(1)"
              >
                <Icon name="chevronRight" size="sm" :animate-on-hover="false" />
              </button>
            </div>
          </div>
          <p
            class="mt-1.5 flex min-w-0 items-center gap-1.5 text-sm text-gray-500 dark:text-dark-400"
          >
            <Icon
              v-if="hasActiveSelection"
              name="check"
              size="sm"
              class="shrink-0 text-emerald-700 dark:text-emerald-400"
              :stroke-width="2.5"
              :animate-on-hover="false"
            />
            <span class="min-w-0 truncate">
              {{
                hasActiveSelection && activeMethod
                  ? methodFeeLabel(activeMethod) || t('payment.dialFree')
                  : t('payment.dialPlaceholder')
              }}
            </span>
          </p>
        </div>

        <div
          v-if="sortedMethods.length > MAX_ORBITAL_NODES"
          data-testid="payment-method-grid"
          class="mt-2 grid max-h-60 grid-cols-1 overflow-y-auto pr-1"
        >
          <button
            v-for="(method, index) in sortedMethods"
            :key="method.type"
            type="button"
            :title="methodLabel(method)"
            :disabled="!method.available"
            :aria-pressed="selected === method.type"
            :class="[
              'group relative flex min-h-[2.875rem] min-w-0 items-center gap-3 overflow-hidden border-b border-black/[0.07] px-3 py-2 text-left transition-[background-color,color,opacity] duration-fast last:border-b-0 dark:border-white/[0.08]',
              !method.available
                ? 'cursor-not-allowed opacity-40'
                : selected === method.type
                  ? 'bg-gradient-to-r from-primary-500/[0.09] via-white/80 to-transparent text-[color:var(--tr-color-text)] dark:from-primary-400/[0.14] dark:via-white/[0.05] dark:to-transparent'
                  : 'text-[color:var(--tr-color-text)] hover:bg-white/45 dark:hover:bg-white/[0.03]',
            ]"
            @click="selectMethod(method)"
          >
            <span
              v-if="selected === method.type && method.available"
              class="pointer-events-none absolute inset-y-2 left-0 w-[2.5px] rounded-full bg-primary-600 dark:bg-primary-400"
              aria-hidden="true"
            />
            <span
              :class="[
                'w-5 shrink-0 font-serif text-xs italic tabular-nums transition-colors duration-fast',
                selected === method.type && method.available
                  ? 'font-semibold text-primary-600 dark:text-primary-400'
                  : 'text-gray-400 dark:text-dark-500',
              ]"
            >
              {{ toRomanNumeral(index + 1) }}
            </span>
            <Icon
              v-if="method.type === 'epusdt' || method.type === 'nowpayments'"
              name="recharge"
              size="sm"
              :class="[
                'h-4 w-4 shrink-0 transition-[opacity,transform] duration-fast',
                selected === method.type && method.available
                  ? 'text-primary-600 opacity-100 dark:text-primary-400'
                  : 'text-gray-500 opacity-45 group-hover:translate-x-0.5 group-hover:opacity-85 dark:text-dark-300',
              ]"
              :animate-on-hover="false"
            />
            <img
              v-else
              :src="paymentMethodIconUrl(method.type)"
              :alt="methodLabel(method)"
              :class="[
                'h-4 w-4 shrink-0 object-contain transition-[opacity,filter,transform] duration-fast',
                selected === method.type && method.available
                  ? 'opacity-95 grayscale-0'
                  : 'opacity-40 grayscale group-hover:translate-x-0.5 group-hover:opacity-85 group-hover:grayscale-0',
              ]"
            />
            <span class="flex min-w-0 flex-1 flex-col gap-0.5">
              <span
                data-testid="payment-method-label"
                :class="[
                  'block w-full truncate transition-[color,transform] duration-fast',
                  selected === method.type && method.available
                    ? 'text-sm font-semibold text-[color:var(--tr-color-text)]'
                    : 'text-sm font-normal text-gray-700 group-hover:translate-x-0.5 dark:text-dark-200',
                ]"
              >
                {{ methodLabel(method) }}
              </span>
              <span v-if="methodFeeLabel(method)" class="text-xs text-gray-500 dark:text-dark-400">
                {{ methodFeeLabel(method) }}
              </span>
            </span>
            <!-- Keep the emerald check inside the flex row so wrapped fees never overlap it. -->
            <Icon
              v-if="selected === method.type && method.available"
              name="check"
              size="sm"
              class="shrink-0 text-emerald-700 dark:text-emerald-400"
              :stroke-width="2.5"
              :animate-on-hover="false"
            />
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { MEDIA_MAX_MD } from '@/constants/layout'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { METHOD_ORDER, paymentMethodIconUrl } from '@/utils/payment/paymentMethods'

/**
 * PaymentMethodSelector.vue presents a touch list on phones and a dial on wider screens.
 * Both layouts use the same ordered methods, availability rules and selection handler.
 *
 * On desktop, the dial medallions are the picker. Icons ride the dial, the plate
 * carries the method name and fee, and the crown keeps only the station numeral and position.
 * A full roster list renders only when more methods exist than the twelve dial stations, so
 * every method stays reachable with a single click without repeating the dial beside itself.
 *
 * Orbital motion tracks a signed shortest-path cumulative angle so wrap-around transitions
 * never spin backward, counter-rotates each orbital medallion so logos stay upright, links the
 * center crown to every orbital stop with radial tourbillon spokes, caps the wheel at twelve
 * stations for large custom collections, and skips unavailable gateways during wheel, keyboard,
 * and button stepping while holding the resting anchor steady on deselection.
 */

/**
 * PaymentMethodOption carries one method's display name, fee preview, and availability.
 */
export interface PaymentMethodOption {
  type: string // visible payment method code
  fee_fixed: number // fixed fee display amount
  display_name?: string // configured optional display label
  fee_rate: number // percentage fee display rate
  available: boolean // current checkout eligibility
}

/**
 * OrbitalDialNode pairs one sorted payment method with its index and angular orbital slot.
 */
interface OrbitalDialNode {
  method: PaymentMethodOption // channel definition rendered at this orbital stop
  index: number // position within sortedMethods
  orbitalAngleDeg: number // unrotated angular position relative to 3 o'clock East
}

/**
 * DialTickMark stores precomputed SVG line endpoints for the 72-step perimeter compass ring.
 */
interface DialTickMark {
  index: number // zero-based tick position around 360 degrees
  major: boolean // true on 30-degree compass intervals
  x1: string // inner endpoint X coordinate in the 240x240 SVG grid
  y1: string // inner endpoint Y coordinate in the 240x240 SVG grid
  x2: string // outer endpoint X coordinate in the 240x240 SVG grid
  y2: string // outer endpoint Y coordinate in the 240x240 SVG grid
}

/**
 * RotorSpokeLine stores radial armature coordinates connecting the tourbillon crown to a node.
 */
interface RotorSpokeLine {
  key: string // unique method code owning this spoke
  active: boolean // true when this orbital node matches the selected gateway
  x1: string // inner hub rim X coordinate in the 240x240 SVG grid
  y1: string // inner hub rim Y coordinate in the 240x240 SVG grid
  x2: string // outer medallion rim X coordinate in the 240x240 SVG grid
  y2: string // outer medallion rim Y coordinate in the 240x240 SVG grid
}

// Shared constants bound dial density and the overflow roster threshold, SVG perimeter tick
// geometry, drag activation thresholds, Roman numeral table entries, and scroll-wheel detent
// cooldown intervals.
const MAX_ORBITAL_NODES = 12
const WHEEL_STEP_COOLDOWN_MS = 140
const WHEEL_DELTA_MIN = 4
const DRAG_ACTIVATION_DEG = 6
const DRAG_STEP_FRACTION = 0.55
const DIAL_TICK_COUNT = 72
const ROMAN_NUMERALS = [
  'I',
  'II',
  'III',
  'IV',
  'V',
  'VI',
  'VII',
  'VIII',
  'IX',
  'X',
  'XI',
  'XII',
] as const
const DIAL_TICKS: readonly DialTickMark[] = Array.from({ length: DIAL_TICK_COUNT }, (_, index) => {
  const rad = ((index * 360) / DIAL_TICK_COUNT) * (Math.PI / 180)
  const major = index % 6 === 0
  const innerR = major ? 99.5 : 104
  const outerR = 109
  return {
    index,
    major,
    x1: (120 + Math.cos(rad) * innerR).toFixed(2),
    y1: (120 + Math.sin(rad) * innerR).toFixed(2),
    x2: (120 + Math.cos(rad) * outerR).toFixed(2),
    y2: (120 + Math.sin(rad) * outerR).toFixed(2),
  }
})

const props = defineProps<{
  methods: PaymentMethodOption[] // offered checkout payment methods
  // selected holds the active method code, or an empty string when no method is selected.
  selected: string
}>()

const emit = defineEmits<{
  // select requests the chosen method code or an empty string to clear the active choice.
  select: [type: string]
}>()

const { t } = useI18n()
// Switch only the presentation so rotating the device preserves the selected gateway.
const compact = useMediaQuery(MEDIA_MAX_MD)

// Sorting copies the input array so the selector orders built-in methods consistently before
// custom administrator entries without mutating checkout state owned by the parent view.
const sortedMethods = computed(() => {
  const order: readonly string[] = METHOD_ORDER
  return [...props.methods].sort((a, b) => {
    const ai = order.indexOf(a.type)
    const bi = order.indexOf(b.type)
    return (ai === -1 ? 999 : ai) - (bi === -1 ? 999 : bi)
  })
})

const availableCount = computed(() => sortedMethods.value.filter((item) => item.available).length)

const selectedIndex = computed(() =>
  sortedMethods.value.findIndex((method) => method.type === props.selected),
)

// Dial rotation, drag tracking, and transient click suppression stay local to the wheel so the
// parent view only sees normalized selected-method changes.
const dialElementRef = ref<HTMLElement | null>(null)
const lastAnchorIndex = ref(0)
const continuousAngleDeg = ref(0)
const dragOffsetDeg = ref(0)
const isDragging = ref(false)
const suppressClickAfterDrag = ref(false)
let lastWheelStepAt = 0
let dragCenter = { x: 0, y: 0 }
let dragLastAngleDeg = 0
let dragMaxTravelDeg = 0
let suppressResetTimer: ReturnType<typeof setTimeout> | null = null

const anchoredIndex = computed(() => {
  if (selectedIndex.value >= 0) return selectedIndex.value
  if (sortedMethods.value.length === 0) return 0
  return Math.min(lastAnchorIndex.value, sortedMethods.value.length - 1)
})

const activeMethod = computed(() =>
  selectedIndex.value >= 0 ? sortedMethods.value[selectedIndex.value] : null,
)

const hasActiveSelection = computed(() =>
  Boolean(activeMethod.value && activeMethod.value.available),
)

const spotlightMethod = computed(
  () => activeMethod.value ?? sortedMethods.value[anchoredIndex.value] ?? null,
)

// Keep the circular ring uncrowded when an installation configures more than twelve custom
// gateways by sliding a 12-station window centered on the current anchor index.
const orbitalMethods = computed<OrbitalDialNode[]>(() => {
  const all = sortedMethods.value
  const total = all.length
  if (total === 0) return []
  const count = Math.min(total, MAX_ORBITAL_NODES)
  const start = total <= MAX_ORBITAL_NODES ? 0 : anchoredIndex.value - Math.floor(count / 2)
  const stepDeg = 360 / count
  return Array.from({ length: count }, (_, slot) => {
    const wrappedIndex = (((start + slot) % total) + total) % total
    return {
      method: all[wrappedIndex],
      index: wrappedIndex,
      orbitalAngleDeg: slot * stepDeg,
    }
  })
})

// rotorSpokes computes radial tourbillon spoke segments linking the center crown to each medallion.
const rotorSpokes = computed<RotorSpokeLine[]>(() =>
  orbitalMethods.value.map((node) => {
    const rad = (node.orbitalAngleDeg * Math.PI) / 180
    return {
      key: node.method.type,
      active: props.selected === node.method.type && node.method.available,
      x1: (120 + Math.cos(rad) * 48).toFixed(2),
      y1: (120 + Math.sin(rad) * 48).toFixed(2),
      x2: (120 + Math.cos(rad) * 65).toFixed(2),
      y2: (120 + Math.sin(rad) * 65).toFixed(2),
    }
  }),
)

const anchoredOrbitalSlot = computed(() => {
  const slot = orbitalMethods.value.findIndex((node) => node.index === anchoredIndex.value)
  return slot >= 0 ? slot : 0
})

const renderedDialAngleDeg = computed(() => continuousAngleDeg.value + dragOffsetDeg.value)
// Counter-rotating inner filigree moves at half speed in reverse for horological parallax.
const counterFiligreeAngleDeg = computed(() => -(renderedDialAngleDeg.value * 0.5))

// Pointer-driven 3D ceramic tilt and lacquer sheen stay local to the obsidian chronograph face.
const HUB_MAX_TILT_DEG = 7
const hubTilt = ref({ rx: 0, ry: 0, sheenX: 32, sheenY: 26 })
let pendingTiltFrame = 0
let pendingTiltPoint = { x: 0, y: 0 }

const hubTiltStyle = computed(() => ({
  '--hub-rx': `${hubTilt.value.rx.toFixed(2)}deg`,
  '--hub-ry': `${hubTilt.value.ry.toFixed(2)}deg`,
  '--hub-sheen-x': `${hubTilt.value.sheenX.toFixed(1)}%`,
  '--hub-sheen-y': `${hubTilt.value.sheenY.toFixed(1)}%`,
}))

/**
 * toRomanNumeral formats 1-based station positions I..XII with numeric fallback above twelve
 * so custom collections never display leading-zero list prefixes.
 */
function toRomanNumeral(position: number): string {
  return ROMAN_NUMERALS[position - 1] ?? String(position)
}

/**
 * normalizeSignedAngle wraps an angular difference into [-180, 180) degrees so circular
 * transitions choose the shortest rotational arc.
 */
function normalizeSignedAngle(angleDeg: number): number {
  return (((angleDeg % 360) + 540) % 360) - 180
}

/**
 * syncContinuousDialAngle updates the cumulative wheel rotation from target slots without
 * rewinding across 360-degree boundaries. On initial setup it snaps directly to the docked
 * angle; afterward it adds the shortest signed angular delta so forward stepping continues smoothly.
 */
function syncContinuousDialAngle(snapImmediately: boolean): void {
  const count = orbitalMethods.value.length
  if (count <= 1) {
    continuousAngleDeg.value = 0
    return
  }
  const slot = orbitalMethods.value[anchoredOrbitalSlot.value]
  const targetMod = -(slot?.orbitalAngleDeg ?? 0)
  if (snapImmediately) {
    continuousAngleDeg.value = normalizeSignedAngle(targetMod)
    return
  }
  const delta = normalizeSignedAngle(targetMod - continuousAngleDeg.value)
  continuousAngleDeg.value += delta
}

watch(
  () => props.selected,
  () => {
    if (selectedIndex.value >= 0) lastAnchorIndex.value = selectedIndex.value
  },
  { immediate: true },
)

// Initialize immediately on first mount so the initial active method docks cleanly without spin,
// and animate shortest-path deltas on subsequent method list or anchor updates.
watch(
  [anchoredOrbitalSlot, () => orbitalMethods.value.length],
  (_, oldValues) => {
    syncContinuousDialAngle(!oldValues)
  },
  { immediate: true },
)

/**
 * nodeTransformStyle returns the inline CSS transform positioning one medallion along the dial
 * perimeter while counter-rotating its icon back to upright orientation.
 */
function nodeTransformStyle(orbitalAngleDeg: number): Record<string, string> {
  const counterAngleDeg = -(orbitalAngleDeg + renderedDialAngleDeg.value)
  return {
    transform: `rotate(${orbitalAngleDeg}deg) translateX(var(--dial-orbit-r)) rotate(${counterAngleDeg}deg)`,
  }
}

/**
 * selectMethod requests activation or deselection for one clicked payment channel while
 * remembering its index as the wheel's resting anchor. Deselecting leaves the wheel parked at
 * that same station instead of jumping back to slot 0.
 */
function selectMethod(method: PaymentMethodOption): void {
  if (!method.available) return
  const index = sortedMethods.value.findIndex((item) => item.type === method.type)
  if (index >= 0) lastAnchorIndex.value = index
  emit('select', props.selected === method.type ? '' : method.type)
}

/**
 * onDialNodeClick handles taps on orbital wheel medallions, discarding synthetic click events
 * fired right after a pointer drag finishes.
 */
function onDialNodeClick(method: PaymentMethodOption): void {
  if (suppressClickAfterDrag.value) return
  selectMethod(method)
}

/**
 * stepMethod advances or rewinds the wheel to the nearest available payment channel in the
 * requested circular direction. When no channel is currently active, stepping selects the
 * anchor slot itself if forward and available, otherwise searches cyclically across the list.
 */
function stepMethod(direction: 1 | -1): void {
  const list = sortedMethods.value
  const total = list.length
  if (total === 0 || availableCount.value === 0) return

  const startFrom =
    selectedIndex.value >= 0
      ? selectedIndex.value + direction
      : direction > 0
        ? anchoredIndex.value
        : anchoredIndex.value - 1

  for (let offset = 0; offset < total; offset++) {
    const candidateIndex = (((startFrom + offset * direction) % total) + total) % total
    const candidate = list[candidateIndex]
    if (candidate?.available) {
      lastAnchorIndex.value = candidateIndex
      emit('select', candidate.type)
      return
    }
  }
}

/**
 * jumpEdge selects the first or last available payment method when Home or End is pressed on
 * the focused rotary dial.
 */
function jumpEdge(fromStart: boolean): void {
  const list = sortedMethods.value
  for (let i = 0; i < list.length; i++) {
    const index = fromStart ? i : list.length - 1 - i
    const candidate = list[index]
    if (candidate?.available) {
      lastAnchorIndex.value = index
      emit('select', candidate.type)
      return
    }
  }
}

/**
 * onDialWheel converts vertical or horizontal mouse-wheel scrolling over the dial into throttled
 * single-step detents across available payment channels, preventing page scroll interference.
 */
function onDialWheel(event: WheelEvent): void {
  if (availableCount.value <= 1) return
  const delta = Math.abs(event.deltaY) >= Math.abs(event.deltaX) ? event.deltaY : event.deltaX
  if (Math.abs(delta) < WHEEL_DELTA_MIN) return
  event.preventDefault()

  const now = Date.now()
  if (now - lastWheelStepAt < WHEEL_STEP_COOLDOWN_MS) return
  lastWheelStepAt = now
  stepMethod(delta > 0 ? 1 : -1)
}

/**
 * onDialKeydown supports Arrow, Home, and End navigation directly on the rotary dial hub.
 */
function onDialKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
    event.preventDefault()
    stepMethod(1)
  } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
    event.preventDefault()
    stepMethod(-1)
  } else if (event.key === 'Home') {
    event.preventDefault()
    jumpEdge(true)
  } else if (event.key === 'End') {
    event.preventDefault()
    jumpEdge(false)
  }
}

/**
 * pointerAngleFromDialCenter returns the pointer's polar angle in degrees relative to the dial
 * center using standard screen coordinates where 3 o'clock East equals zero degrees.
 */
function pointerAngleFromDialCenter(clientX: number, clientY: number): number {
  return Math.atan2(clientY - dragCenter.y, clientX - dragCenter.x) * (180 / Math.PI)
}

/**
 * onDialPointerMove tracks continuous pointer drag around the dial perimeter and commits discrete
 * channel steps whenever angular travel crosses the step detent threshold.
 */
function onDialPointerMove(event: PointerEvent): void {
  const currentAngle = pointerAngleFromDialCenter(event.clientX, event.clientY)
  const delta = normalizeSignedAngle(currentAngle - dragLastAngleDeg)
  dragMaxTravelDeg = Math.max(dragMaxTravelDeg, Math.abs(dragOffsetDeg.value + delta))

  if (!isDragging.value && dragMaxTravelDeg < DRAG_ACTIVATION_DEG) return
  isDragging.value = true
  dragOffsetDeg.value += delta
  dragLastAngleDeg = currentAngle

  const stepDeg = 360 / Math.max(orbitalMethods.value.length, 1)
  const threshold = stepDeg * DRAG_STEP_FRACTION
  if (Math.abs(dragOffsetDeg.value) >= threshold) {
    // Rotating clockwise (+deg) swings the upper-left slot downward into 3 o'clock (-1 step),
    // while counter-clockwise rotation (-deg) draws the next lower slot upward (+1 step).
    const stepDirection: 1 | -1 = dragOffsetDeg.value > 0 ? -1 : 1
    dragOffsetDeg.value = 0
    stepMethod(stepDirection)
  }
}

/**
 * finishDialDrag clears active drag state and window listeners while briefly suppressing
 * post-drag click synthesis so releasing after a spin does not immediately toggle the channel.
 */
function finishDialDrag(): void {
  window.removeEventListener('pointermove', onDialPointerMove)
  window.removeEventListener('pointerup', finishDialDrag)
  window.removeEventListener('pointercancel', finishDialDrag)

  if (isDragging.value) {
    suppressClickAfterDrag.value = true
    if (suppressResetTimer) clearTimeout(suppressResetTimer)
    // Retain suppression across the current browser pointerup-to-click event microtask cycle.
    suppressResetTimer = setTimeout(() => {
      suppressClickAfterDrag.value = false
      suppressResetTimer = null
    }, 60)
  }
  isDragging.value = false
  dragOffsetDeg.value = 0
}

/**
 * onDialPointerDown begins circular drag tracking around the dial's bounding-box center on
 * primary pointer press when multiple orbital positions exist.
 */
function onDialPointerDown(event: PointerEvent): void {
  if (event.button !== 0 || orbitalMethods.value.length <= 1) return
  const dialEl = dialElementRef.value
  if (!dialEl) return
  const rect = dialEl.getBoundingClientRect()
  dragCenter = {
    x: rect.left + rect.width / 2,
    y: rect.top + rect.height / 2,
  }
  dragLastAngleDeg = pointerAngleFromDialCenter(event.clientX, event.clientY)
  dragMaxTravelDeg = 0
  dragOffsetDeg.value = 0

  window.addEventListener('pointermove', onDialPointerMove)
  window.addEventListener('pointerup', finishDialDrag)
  window.addEventListener('pointercancel', finishDialDrag)
}

/**
 * prefersReducedMotion reports whether the user disabled non-essential motion in OS settings.
 */
function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

/**
 * onDialHoverMove schedules a requestAnimationFrame update that subtly tilts the obsidian
 * center crown and shifts its warm specular lacquer highlight toward the pointer.
 */
function onDialHoverMove(event: PointerEvent): void {
  if (prefersReducedMotion()) return
  pendingTiltPoint = { x: event.clientX, y: event.clientY }
  if (pendingTiltFrame !== 0) return
  pendingTiltFrame = window.requestAnimationFrame(() => {
    pendingTiltFrame = 0
    const dialEl = dialElementRef.value
    if (!dialEl) return
    const rect = dialEl.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return
    const nx = Math.max(-1, Math.min(1, ((pendingTiltPoint.x - rect.left) / rect.width) * 2 - 1))
    const ny = Math.max(-1, Math.min(1, ((pendingTiltPoint.y - rect.top) / rect.height) * 2 - 1))
    hubTilt.value = {
      rx: -ny * HUB_MAX_TILT_DEG,
      ry: nx * HUB_MAX_TILT_DEG,
      sheenX: 50 + nx * 36,
      sheenY: 50 + ny * 36,
    }
  })
}

/**
 * resetHubTilt returns the obsidian center crown and lacquer sheen to neutral level poise.
 */
function resetHubTilt(): void {
  if (pendingTiltFrame !== 0) {
    window.cancelAnimationFrame(pendingTiltFrame)
    pendingTiltFrame = 0
  }
  hubTilt.value = { rx: 0, ry: 0, sheenX: 32, sheenY: 26 }
}

// Remove any global drag listeners, pending tilt frames, and click-suppression timers on unmount.
onBeforeUnmount(() => {
  window.removeEventListener('pointermove', onDialPointerMove)
  window.removeEventListener('pointerup', finishDialDrag)
  window.removeEventListener('pointercancel', finishDialDrag)
  if (pendingTiltFrame !== 0) {
    window.cancelAnimationFrame(pendingTiltFrame)
    pendingTiltFrame = 0
  }
  if (suppressResetTimer) {
    clearTimeout(suppressResetTimer)
    suppressResetTimer = null
  }
})

/**
 * methodLabel prefers the configured display name and otherwise resolves its localized method
 * label so custom gateways remain legible without exposing raw internal codes.
 */
function methodLabel(method: PaymentMethodOption): string {
  return method.display_name || t(`payment.methods.${method.type}`, method.type)
}

/**
 * methodFeeLabel joins positive fixed and percentage fees for display and returns an empty
 * string when no surcharge applies.
 */
function methodFeeLabel(method: PaymentMethodOption): string {
  const parts: string[] = []
  if ((method.fee_fixed || 0) > 0) parts.push(`¥${method.fee_fixed.toFixed(2)}`)
  if ((method.fee_rate || 0) > 0) parts.push(`${method.fee_rate}%`)
  if (parts.length === 0) return ''
  return `${t('payment.fee')} ${parts.join(' + ')}`
}
</script>

<style scoped>
.dial-stage {
  container-type: inline-size;
}

.dial-stage-layout {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1.25rem;
}

@container (min-width: 28rem) {
  .dial-stage-layout {
    flex-direction: row;
    align-items: center;
    gap: 1.75rem;
  }

  .dial-caliper-ray {
    display: block;
  }
}

.payment-dial {
  --dial-size: 14.5rem;
  --dial-orbit-r: calc(var(--dial-size) * 0.312);
  --dial-node-size: 2.35rem;
  width: var(--dial-size);
  height: var(--dial-size);
  perspective: 720px;
  touch-action: none;
}

@media (min-width: 640px) {
  .payment-dial {
    --dial-size: 15.5rem;
    --dial-node-size: 2.5rem;
  }
}

.payment-dial-chassis {
  --hub-sheen-x: 32%;
  --hub-sheen-y: 26%;
  background: radial-gradient(
    circle at 38% 30%,
    color-mix(in srgb, var(--tr-color-brand) 90%, white 10%) 0%,
    var(--tr-color-brand) 74%
  );
  box-shadow:
    inset 0 1px 0 rgb(var(--color-primary-300) / 0.35),
    inset 0 0 0 1px rgb(255 255 255 / 0.08),
    0 22px 44px -20px rgb(20 20 19 / 0.48);
}

.dark .payment-dial-chassis {
  background: radial-gradient(
    circle at 38% 30%,
    color-mix(in srgb, var(--tr-color-surface) 92%, white 8%) 0%,
    color-mix(in srgb, var(--page-bg) 96%, black 4%) 78%
  );
  box-shadow:
    inset 0 1px 0 rgb(var(--color-primary-400) / 0.42),
    inset 0 0 0 1px rgb(255 255 255 / 0.14),
    0 24px 48px -20px rgb(0 0 0 / 0.68);
}

.payment-dial-sheen {
  background: radial-gradient(
    circle at var(--hub-sheen-x) var(--hub-sheen-y),
    rgb(var(--color-primary-400) / 0.22) 0%,
    rgb(255 255 255 / 0.06) 38%,
    transparent 70%
  );
}

.dial-engraving {
  color: var(--tr-color-brand-contrast);
}

.dark .dial-engraving {
  color: var(--tr-color-text);
}

.dial-rotor,
.dial-counter-ring {
  transition: transform 480ms cubic-bezier(0.22, 1, 0.36, 1);
  will-change: transform;
}

.dial-rotor-dragging {
  transition: none;
}

.dial-node-regular {
  width: var(--dial-node-size);
  height: var(--dial-node-size);
  margin-left: calc(var(--dial-node-size) * -0.5);
  margin-top: calc(var(--dial-node-size) * -0.5);
}

.dial-node-compact {
  --dial-node-size: 2.0625rem;
  width: var(--dial-node-size);
  height: var(--dial-node-size);
  margin-left: calc(var(--dial-node-size) * -0.5);
  margin-top: calc(var(--dial-node-size) * -0.5);
}

.dial-center-hub {
  --hub-rx: 0deg;
  --hub-ry: 0deg;
  width: calc(var(--dial-size) * 0.38);
  height: calc(var(--dial-size) * 0.38);
  transform: translate(-50%, -50%) rotateX(var(--hub-rx)) rotateY(var(--hub-ry));
  transition: transform 240ms cubic-bezier(0.22, 1, 0.36, 1);
  background: radial-gradient(
    circle at 36% 28%,
    color-mix(in srgb, var(--tr-color-brand) 86%, white 14%) 0%,
    var(--tr-color-brand) 100%
  );
  color: var(--tr-color-brand-contrast);
  box-shadow:
    inset 0 0 0 1px rgb(var(--color-primary-400) / 0.42),
    0 10px 24px -6px rgb(0 0 0 / 0.55);
}

.dark .dial-center-hub {
  background: radial-gradient(
    circle at 36% 28%,
    color-mix(in srgb, var(--tr-color-surface) 88%, white 12%) 0%,
    color-mix(in srgb, var(--tr-color-surface) 96%, black 4%) 100%
  );
  color: var(--tr-color-text);
  box-shadow:
    inset 0 0 0 1px rgb(var(--color-primary-400) / 0.38),
    0 12px 26px -6px rgb(0 0 0 / 0.65);
}

@media (prefers-reduced-motion: reduce) {
  .dial-rotor,
  .dial-counter-ring,
  .dial-center-hub {
    transition-duration: 1ms;
  }

  .dial-center-hub {
    transform: translate(-50%, -50%);
  }
}
</style>
