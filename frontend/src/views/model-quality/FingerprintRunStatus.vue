<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

// FingerprintRunStatus.vue displays the detector's execution phase and received
// sample text independently of completed analysis. Each question has an explicit
// state; provisional output remains inspectable after failure or cancellation.
// Only the phase is announced automatically, keeping streamed integers out of
// the screen reader's live announcement queue while preserving keyboard access.
//
// The elapsed clock belongs to the active run and stops with it. Output follows
// incoming text only while the reader stays at the bottom; inspecting an earlier
// fragment or sample preserves that reading position. Neither the clock nor the
// display participates in sampling admission or estimates completion percentages.

// Props keeps execution metadata separate from provisional output and validated completion counts.
const props = defineProps<{
  phase: string // Detector execution phase.
  running: boolean // Owns the elapsed clock.
  startedAt: number // Run start epoch milliseconds.
  activeIndex: number // Currently requested question index.
  completed: number // Successfully validated sample count.
  samples: string[] // Provisional text per question.
  error: string // Translated operational failure details.
}>()
const emit = defineEmits<{ cancel: [] }>()

// Reading state belongs to this mounted output pane and resets for each new run.
const { t } = useI18n()
const elapsed = ref(0)
const selectedIndex = ref(props.activeIndex)
const output = ref<HTMLElement | null>(null)
const following = ref(true)
let clock: ReturnType<typeof setInterval> | undefined
const text = computed(() => props.samples[selectedIndex.value] ?? '')
const duration = computed(() => {
  const minutes = Math.floor(elapsed.value / 60)
  const seconds = elapsed.value % 60
  return `${minutes}:${String(seconds).padStart(2, '0')}`
})

// sampleState distinguishes validated answers from pending or interrupted provisional output.
function sampleState(index: number): string {
  if (index < props.completed) return 'complete'
  if (index !== props.activeIndex) return 'queued'
  if (['failed', 'cancelled'].includes(props.phase)) return props.phase
  return ['connecting', 'waiting', 'streaming', 'buffered'].includes(props.phase)
    ? props.phase
    : 'queued'
}

// measureElapsed reads wall time so background timer throttling cannot undercount a running request.
function measureElapsed() {
  elapsed.value = Math.max(0, Math.floor((Date.now() - props.startedAt) / 1000))
}

// readOutput preserves manual scrolling until the reader returns near the output's bottom.
function readOutput() {
  const pane = output.value
  if (!pane) return
  // A small bottom margin preserves following during subpixel layout changes
  // without forcing readers back down after they scroll through earlier text.
  following.value = pane.scrollHeight - pane.scrollTop - pane.clientHeight <= 24
}

// cancel requests interruption through the parent that owns the actual model request.
function cancel() {
  emit('cancel')
}

// Clock ownership follows the run, including replacement and terminal state changes.
watch(
  () => [props.startedAt, props.running],
  () => {
    clearInterval(clock)
    measureElapsed()
    if (props.running) clock = setInterval(measureElapsed, 1000)
  },
  { immediate: true, flush: 'sync' },
)
watch(
  () => [props.startedAt, props.activeIndex],
  () => {
    selectedIndex.value = props.activeIndex
    following.value = true
  },
)
watch(text, async () => {
  if (!following.value) return
  await nextTick()
  if (following.value && output.value) output.value.scrollTop = output.value.scrollHeight
})
onBeforeUnmount(() => clearInterval(clock))
</script>

<template>
  <section class="card min-w-0 space-y-4 p-4 sm:p-6" aria-labelledby="fingerprint-live-title">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div class="min-w-0 space-y-1">
        <h3 id="fingerprint-live-title" class="font-semibold">{{ t('quality.live.title') }}</h3>
        <p role="status" aria-atomic="true" class="text-sm font-medium">
          {{ t(`quality.workflow.stages.${phase}`) }}
          <span v-if="['connecting', 'waiting', 'streaming', 'buffered'].includes(phase)">
            · {{ t('quality.live.question', { number: activeIndex + 1 }) }}
          </span>
        </p>
      </div>
      <dl class="flex flex-wrap gap-4 text-sm">
        <div>
          <dt class="text-gray-500 dark:text-dark-300">{{ t('quality.live.elapsed') }}</dt>
          <dd class="font-mono tabular-nums">{{ duration }}</dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-dark-300">{{ t('quality.live.validated') }}</dt>
          <dd class="font-mono tabular-nums">{{ completed }} / 3</dd>
        </div>
      </dl>
    </div>
    <div class="grid gap-2 sm:grid-cols-3" :aria-label="t('quality.live.samples')">
      <button
        v-for="(sample, index) in samples"
        :key="index"
        type="button"
        class="btn min-h-11 min-w-0 flex-wrap justify-between gap-2 text-left"
        :class="selectedIndex === index ? 'btn-primary' : 'btn-secondary'"
        :aria-pressed="selectedIndex === index"
        :title="t('quality.live.characters', { count: sample.length })"
        aria-controls="fingerprint-live-output"
        @click="selectedIndex = index"
      >
        <span>{{ t('quality.live.question', { number: index + 1 }) }}</span>
        <span class="text-xs">{{ t(`quality.live.states.${sampleState(index)}`) }}</span>
      </button>
    </div>
    <div class="space-y-2">
      <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
        <h4 id="fingerprint-output-title" class="font-medium">
          {{ t('quality.live.output', { number: selectedIndex + 1 }) }}
        </h4>
        <span class="font-mono text-xs tabular-nums text-gray-500 dark:text-dark-300">{{
          t('quality.live.characters', { count: text.length })
        }}</span>
      </div>
      <pre
        id="fingerprint-live-output"
        ref="output"
        tabindex="0"
        role="region"
        aria-labelledby="fingerprint-output-title"
        class="max-h-64 min-h-32 overflow-y-auto whitespace-pre-wrap break-words rounded-control border border-gray-200 bg-gray-50 p-4 font-mono text-sm leading-6 dark:border-dark-600 dark:bg-dark-900"
        @scroll="readOutput"
        >{{ text || t('quality.live.empty') }}</pre>
      <p class="text-xs leading-6 text-gray-500 dark:text-dark-300">{{
        t('quality.live.notice')
      }}</p>
    </div>
    <p v-if="error" role="alert" class="text-sm leading-6 text-amber-700 dark:text-amber-400">{{
      error
    }}</p>
    <button
      v-if="running"
      type="button"
      class="btn btn-secondary min-h-11 w-full sm:w-auto"
      @click="cancel"
    >
      {{ t('quality.fingerprint.cancel') }}
    </button>
  </section>
</template>
