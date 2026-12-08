<template>
  <div
    :class="['thought-line', className]"
    :data-working="isWorking ? '' : undefined"
    :data-open="open && hasTrace ? '' : undefined"
    :style="rootStyle"
  >
    <button
      v-if="collapsible"
      type="button"
      class="thought-line__head"
      :data-toggle="canToggle ? '' : undefined"
      :aria-expanded="canToggle ? open : undefined"
      :tabindex="canToggle ? 0 : -1"
      @click="toggleTrace"
    >
      <span v-if="glyph !== 'none'" class="thought-line__glyph" aria-hidden="true">
        <Icon v-if="glyph === 'sparkle'" name="sparkles" size="sm" :animate-on-hover="false" />
        <span v-else class="thought-line__dot" />
      </span>
      <span class="thought-line__label" aria-hidden="true">
        <span class="thought-line__text" :data-active="isWorking ? '' : undefined">
          <span class="thought-line__breath" :data-shimmer="shimmer ? '' : undefined">
            {{ label }}
          </span>
        </span>
        <span
          class="thought-line__text thought-line__text--done"
          :data-active="isWorking ? undefined : ''"
        >
          {{ resolvedDoneLabel }}
        </span>
      </span>
      <span
        v-if="showTimer"
        class="thought-line__timer"
        :data-done="isWorking ? undefined : ''"
        aria-hidden="true"
      >
        {{ formattedElapsed }}
      </span>
      <span class="thought-line__chevron" :data-on="hasTrace ? '' : undefined" aria-hidden="true">
        <Icon name="chevronDown" size="xs" :animate-on-hover="false" />
      </span>
      <span class="thought-line__sr" role="status">{{ announcement }}</span>
    </button>

    <div v-else class="thought-line__head">
      <span v-if="glyph !== 'none'" class="thought-line__glyph" aria-hidden="true">
        <Icon v-if="glyph === 'sparkle'" name="sparkles" size="sm" :animate-on-hover="false" />
        <span v-else class="thought-line__dot" />
      </span>
      <span class="thought-line__label" aria-hidden="true">
        <span class="thought-line__text" :data-active="isWorking ? '' : undefined">
          <span class="thought-line__breath" :data-shimmer="shimmer ? '' : undefined">{{
            label
          }}</span>
        </span>
        <span
          class="thought-line__text thought-line__text--done"
          :data-active="isWorking ? undefined : ''"
        >
          {{ resolvedDoneLabel }}
        </span>
      </span>
      <span
        v-if="showTimer"
        class="thought-line__timer"
        :data-done="isWorking ? undefined : ''"
        aria-hidden="true"
      >
        {{ formattedElapsed }}
      </span>
      <span class="thought-line__sr" role="status">{{ announcement }}</span>
    </div>

    <div
      v-if="hasTrace"
      class="thought-line__trace"
      :data-open="open ? '' : undefined"
      :aria-hidden="!open"
    >
      <div class="thought-line__fold">
        <div class="thought-line__steps">
          <div
            v-for="(text, index) in steps"
            :key="`${index}-${text}`"
            class="thought-line__step"
            :data-done="!isWorking || index < steps.length - 1 ? '' : undefined"
          >
            <span class="thought-line__mark" aria-hidden="true">
              <Icon
                v-if="!isWorking || index < steps.length - 1"
                name="check"
                size="xs"
                :stroke-width="2.5"
                :animate-on-hover="false"
              />
              <i v-else class="thought-line__pulse" />
            </span>
            <span class="thought-line__step-text">{{ text }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'

/**
 * ThoughtLine.vue renders a shimmering, breathing reasoning status line with a live elapsed
 * timer and a collapsible trace of progress steps. While `working` is true, an ink shimmer
 * sweeps the label and the live clock ticks in tenths of a second; when `working` settles,
 * the clock freezes into the settled sentence and the trace folds cleanly when `collapseOnSettle`
 * is enabled.
 *
 * Callers may pass a controlled `elapsed` seconds value to suppress the internal clock. All
 * blur crossfades and shimmer sweeps degrade to plain opacity transitions under reduced motion.
 */

function formatDeciseconds(ds: number): string {
  return ds < 600
    ? `${(ds / 10).toFixed(1)}s`
    : `${Math.floor(ds / 600)}m ${((ds % 600) / 10).toFixed(1)}s`
}

const props = withDefaults(
  defineProps<{
    label?: string // working status label
    doneLabel?: string // settled status label
    glyph?: 'sparkle' | 'dot' | 'none' // leading breathing mark
    steps?: string[] // ordered reasoning steps shown inside the trace
    collapsible?: boolean // allows expanding and collapsing the step trace
    collapseOnSettle?: boolean // folds the trace automatically when settled
    color?: string // ink color for text and steps
    glyphColor?: string // optional override color for the leading mark
    fontSize?: number // base type size in pixels
    shimmer?: boolean // enables sweeping ink shimmer while working
    shimmerDuration?: number // shimmer sweep duration in seconds
    settleDuration?: number // settle transition duration in milliseconds
    settleBlur?: number // crossfade blur radius in pixels
    working?: boolean // active streaming/thinking state
    elapsed?: number // controlled elapsed seconds bypassing internal timer
    showTimer?: boolean // renders elapsed duration beside label
    className?: string // extra CSS classes
  }>(),
  {
    label: 'Thinking...',
    doneLabel: '',
    glyph: 'sparkle',
    steps: () => [],
    collapsible: true,
    collapseOnSettle: true,
    color: 'currentColor',
    glyphColor: 'rgb(var(--color-primary-500))',
    fontSize: 14,
    shimmer: true,
    shimmerDuration: 1.8,
    settleDuration: 320,
    settleBlur: 2,
    working: true,
    elapsed: undefined,
    showTimer: true,
    className: '',
  },
)

const emit = defineEmits<{
  settle: [seconds: number] // emitted once each time working transitions to settled
}>()

const open = ref(props.working)
const deciseconds = ref(props.elapsed != null ? Math.round(props.elapsed * 10) : 0)
let clockInterval: ReturnType<typeof setInterval> | null = null

const isWorking = computed(() => props.working)
const hasTrace = computed(() => props.steps.length > 0)
const canToggle = computed(() => hasTrace.value && props.collapsible)
const resolvedDoneLabel = computed(
  () => props.doneLabel || (props.showTimer ? 'Thought for' : 'Done thinking'),
)
const formattedElapsed = computed(() => formatDeciseconds(deciseconds.value))
const announcement = computed(() =>
  isWorking.value
    ? props.label
    : props.showTimer
      ? `${resolvedDoneLabel.value} ${formattedElapsed.value}`
      : resolvedDoneLabel.value,
)

const rootStyle = computed<Record<string, string>>(() => ({
  '--tl-font': `${props.fontSize}px`,
  '--tl-color': props.color,
  '--tl-glyph': props.glyphColor || props.color,
  '--tl-settle': `${props.settleDuration}ms`,
  '--tl-blur': `${props.settleBlur}px`,
  '--tl-shimmer': `${props.shimmerDuration}s`,
}))

function stopClock(): void {
  if (clockInterval !== null) {
    clearInterval(clockInterval)
    clockInterval = null
  }
}

function startClock(): void {
  stopClock()
  if (props.elapsed != null) {
    deciseconds.value = Math.round(props.elapsed * 10)
    return
  }
  const startedAt = performance.now()
  deciseconds.value = 0
  clockInterval = setInterval(() => {
    deciseconds.value = Math.floor((performance.now() - startedAt) / 100)
  }, 100)
}

function toggleTrace(): void {
  if (canToggle.value) open.value = !open.value
}

watch(
  () => props.elapsed,
  (next) => {
    if (next != null) deciseconds.value = Math.round(next * 10)
  },
)

watch(
  isWorking,
  (working, prev) => {
    if (working) {
      open.value = true
      startClock()
    } else {
      stopClock()
      if (props.collapseOnSettle) open.value = false
      if (prev) emit('settle', deciseconds.value / 10)
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  stopClock()
})
</script>

<style scoped>
.thought-line {
  --tl-ease-out: cubic-bezier(0.23, 1, 0.32, 1);
  --tl-done: 0.78;
  --tl-timer: 0.58;

  display: inline-flex;
  flex-direction: column;
  align-items: flex-start;
  color: var(--tl-color);
  font-family: inherit;
  font-size: var(--tl-font);
  font-weight: 500;
  line-height: 1.25;
}

.thought-line__head {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 0.35em;
  margin: 0;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  white-space: nowrap;
  outline: none;
  cursor: default;
}

.thought-line__head[data-toggle] {
  cursor: pointer;
}

.thought-line__glyph {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  color: var(--tl-glyph);
}

.thought-line[data-working] .thought-line__glyph {
  animation: thought-line-pulse 1.6s ease-in-out infinite;
}

.thought-line__dot {
  width: 0.48em;
  height: 0.48em;
  border-radius: 9999px;
  background: currentColor;
}

.thought-line__label {
  display: inline-grid;
}

.thought-line__text {
  grid-area: 1 / 1;
  width: max-content;
  opacity: 0;
  filter: blur(var(--tl-blur));
  transition:
    opacity var(--tl-settle) var(--tl-ease-out),
    filter var(--tl-settle) var(--tl-ease-out);
}

.thought-line__text[data-active] {
  opacity: 1;
  filter: blur(0);
}

.thought-line__text--done[data-active] {
  opacity: var(--tl-done);
}

.thought-line__breath {
  display: inline-block;
}

.thought-line[data-working] .thought-line__breath[data-shimmer] {
  background: linear-gradient(
    100deg,
    color-mix(in srgb, var(--tl-color) 48%, transparent) 30%,
    var(--tl-color) 50%,
    color-mix(in srgb, var(--tl-color) 48%, transparent) 70%
  );
  background-size: 250% 100%;
  background-position: 125% 0;
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
  -webkit-text-fill-color: transparent;
  animation: thought-line-shimmer var(--tl-shimmer) linear infinite;
}

@keyframes thought-line-shimmer {
  to {
    background-position: -125% 0;
  }
}

.thought-line__timer {
  font-variant-numeric: tabular-nums;
  opacity: var(--tl-timer);
  transition: opacity var(--tl-settle) ease;
}

.thought-line__timer[data-done] {
  opacity: var(--tl-done);
}

.thought-line__chevron {
  display: inline-flex;
  opacity: 0;
  transition:
    opacity 200ms ease,
    transform 200ms var(--tl-ease-out);
}

.thought-line__chevron[data-on] {
  opacity: 0.6;
}

.thought-line[data-open] .thought-line__chevron {
  transform: rotate(180deg);
}

.thought-line__sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

.thought-line__trace {
  display: grid;
  grid-template-rows: 0fr;
  min-width: 100%;
  transition: grid-template-rows var(--tl-settle) var(--tl-ease-out);
}

.thought-line__trace[data-open] {
  grid-template-rows: 1fr;
}

.thought-line__fold {
  min-height: 0;
  overflow: hidden;
}

.thought-line__steps {
  display: flex;
  flex-direction: column;
  gap: 0.45em;
  padding: 0.55em 0 0.2em 1.5em;
  font-size: 0.875em;
  font-weight: 400;
}

.thought-line__step {
  display: flex;
  align-items: center;
  gap: 0.5em;
}

.thought-line__mark {
  display: inline-grid;
  flex: none;
  place-items: center;
  width: 1em;
  height: 1em;
  opacity: 0.65;
}

.thought-line__pulse {
  display: block;
  width: 0.4em;
  height: 0.4em;
  border-radius: 9999px;
  background: currentColor;
  animation: thought-line-pulse 1.6s ease-in-out infinite;
}

@keyframes thought-line-pulse {
  0%,
  100% {
    opacity: 0.45;
  }
  50% {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .thought-line__text {
    filter: none !important;
  }

  .thought-line[data-working] .thought-line__breath[data-shimmer] {
    animation: none;
    background: none;
    color: inherit;
    -webkit-text-fill-color: inherit;
  }

  .thought-line[data-working] .thought-line__glyph,
  .thought-line__pulse {
    animation: none;
  }
}
</style>
