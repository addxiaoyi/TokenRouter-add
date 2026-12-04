<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import Disclosure from '@/components/common/Disclosure.vue'
import { useClipboard } from '@/composables/useClipboard'
import {
  runFingerprint,
  type FingerprintChallenge,
  type FingerprintPreparation,
  type FingerprintResult,
} from './fingerprint'
import {
  fingerprintEndpoint,
  requestFingerprintSample,
  type FingerprintProtocol,
} from './directFingerprint'

// ModelFingerprintPanel.vue coordinates three independent samples and local
// statistical attribution. Manual input and browser API calls share the same
// vendored challenges, completeness checks, and open-set rejection behavior.
// Reference labels come from ModelTrace's bank, whose provenance is visible
// beside the result; a difference is a reason to investigate rather than proof
// that an API operator substituted a model.
//
// One controller owns preparation, sampling, or analysis at a time. Inputs stay
// fixed during work and cancellation invalidates ownership before aborting.
// Late results cannot populate a replacement run. Unmount clears credentials
// and aborts work; the parent also remounts this panel when account scope changes.

// Panel drafts stay in component memory; no model answer or credential is persisted between visits.
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const noticeURL = `${import.meta.env.BASE_URL}model-fingerprint/NOTICE.md`
const mode = ref('manual')
const protocol = ref<FingerprintProtocol>('chat')
const baseURL = ref('')
const apiKey = ref('')
const model = ref('')
const consent = ref(false)
const reference = ref('')
const challenges = ref<FingerprintChallenge[]>([])
const answers = ref<string[]>(['', '', ''])
const models = ref<FingerprintPreparation['models']>([])
const builtAt = ref('')
const busy = ref(false)
const completed = ref(0)
const failure = ref('')
const attribution = ref<FingerprintResult | null>(null)
let controller: AbortController | null = null

// Display choices distinguish a claimed reference label from the literal model sent to an endpoint.
const modeOptions = computed(() =>
  ['manual', 'api'].map((value) => ({ value, label: t(`quality.fingerprint.${value}`) })),
)
const protocolOptions = [
  { value: 'chat', label: 'OpenAI Chat Completions' },
  { value: 'responses', label: 'OpenAI Responses' },
  { value: 'messages', label: 'Anthropic Messages' },
]
const referenceOptions = computed(() => [
  { value: '', label: t('quality.fingerprint.noReference') },
  ...models.value.map((entry) => ({ value: entry.id, label: entry.display_name })),
])
const destination = computed(() => {
  try {
    return fingerprintEndpoint(baseURL.value, protocol.value)
  } catch {
    return ''
  }
})
const canAnalyze = computed(
  () => challenges.value.length === 3 && answers.value.every((answer) => answer.trim().length > 0),
)
const canRequest = computed(() =>
  Boolean(
    destination.value &&
    model.value.trim() &&
    apiKey.value.trim() &&
    consent.value &&
    challenges.value.length === 3,
  ),
)
const verdict = computed(() => {
  if (!attribution.value?.accepted_model) return 'uncertain'
  if (!reference.value) return 'attributed'
  return attribution.value.accepted_model === reference.value ? 'consistent' : 'different'
})

// probability formats an algorithm weight without presenting it as an accuracy guarantee.
function probability(value: number): string {
  return new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }).format(
    value,
  )
}

// showFailure translates allowlisted error codes and keeps arbitrary provider payloads out of the page.
function showFailure(error: unknown) {
  const code = error instanceof Error ? error.message : ''
  if (/^http:\d{3}$/.test(code)) {
    failure.value = t('quality.fingerprint.errors.http', { status: code.slice(5) })
    return
  }
  const known = [
    'engineTimeout',
    'engineFailed',
    'incompleteSamples',
    'duplicateSamples',
    'invalidEndpoint',
    'missingConfig',
    'invalidReply',
    'incompleteReply',
    'requestTimeout',
    'networkFailed',
  ]
  failure.value = t(`quality.fingerprint.errors.${known.includes(code) ? code : 'engineFailed'}`)
}

// regenerate replaces all prompts and answers with one coherent local challenge set.
// Previous attribution is cleared before preparation. Only the current controller
// may publish metadata, so cancelled preparation cannot replace a newer panel state.
async function regenerate() {
  if (busy.value) return
  const current = new AbortController()
  controller = current
  busy.value = true
  failure.value = ''
  attribution.value = null
  challenges.value = []
  answers.value = ['', '', '']
  completed.value = 0
  try {
    const prepared = await runFingerprint<FingerprintPreparation>(
      { action: 'prepare' },
      current.signal,
    )
    if (controller !== current) return
    challenges.value = prepared.challenges
    models.value = prepared.models
    builtAt.value = prepared.builtAt
  } catch (error) {
    if (controller === current) showFailure(error)
  } finally {
    if (controller === current) {
      busy.value = false
      controller = null
    }
  }
}

// analyze submits the unchanged three-answer set to the local worker for attribution.
// It performs no API request. Cancellation releases the worker and only its
// current owning controller can publish a completed result into this panel.
async function analyze() {
  if (busy.value || !canAnalyze.value) return
  const current = new AbortController()
  controller = current
  busy.value = true
  failure.value = ''
  attribution.value = null
  try {
    const report = await runFingerprint<FingerprintResult>(
      {
        action: 'analyze',
        outputs: challenges.value.map((challenge, index) => ({
          text: answers.value[index],
          expected_count: challenge.expected_count,
        })),
      },
      current.signal,
    )
    if (controller === current) attribution.value = report
  } catch (error) {
    if (controller === current) showFailure(error)
  } finally {
    if (controller === current) {
      busy.value = false
      controller = null
    }
  }
}

// requestSamples collects one complete reply per independent challenge and analyzes
// the resulting set locally. Earlier successful answers remain visible if a later
// request fails, and a new run starts all three again after explicit consent.
//
// The selected destination, protocol and literal model are captured together before
// the first call. Form controls remain disabled until the run ends, preventing
// answers from different configurations being combined under one result. Ownership
// checks after each await reject cancelled responses before they update the form.
// Credentials are cleared when the run exits, including failures and cancellation.
async function requestSamples() {
  if (busy.value || !canRequest.value) return
  const current = new AbortController()
  const config = {
    baseURL: baseURL.value,
    apiKey: apiKey.value,
    model: model.value,
    protocol: protocol.value,
  }
  controller = current
  busy.value = true
  failure.value = ''
  attribution.value = null
  answers.value = ['', '', '']
  completed.value = 0
  try {
    for (const [index, challenge] of challenges.value.entries()) {
      const text = await requestFingerprintSample(config, challenge.prompt, current.signal)
      if (controller !== current) return
      answers.value[index] = text
      completed.value = index + 1
    }
    const report = await runFingerprint<FingerprintResult>(
      {
        action: 'analyze',
        outputs: challenges.value.map((challenge, index) => ({
          text: answers.value[index],
          expected_count: challenge.expected_count,
        })),
      },
      current.signal,
    )
    if (controller === current) attribution.value = report
  } catch (error) {
    if (controller === current) showFailure(error)
  } finally {
    if (controller === current) {
      apiKey.value = ''
      busy.value = false
      controller = null
    }
  }
}

// cancel revokes the current run before aborting its resources and clearing credentials.
// Completed samples remain available for inspection. Further upstream billing for
// a request already accepted by the destination follows that operator's policy.
function cancel() {
  const current = controller
  controller = null
  current?.abort()
  apiKey.value = ''
  busy.value = false
  failure.value = t('quality.fingerprint.cancelled')
}

// Editing evidence invalidates the result synchronously; changed destinations also require renewed user consent before another paid request.
watch(
  answers,
  () => {
    attribution.value = null
  },
  { deep: true, flush: 'sync' },
)
watch([baseURL, protocol, model, mode], () => {
  consent.value = false
  attribution.value = null
})
onMounted(regenerate)
onBeforeUnmount(() => {
  controller?.abort()
  controller = null
  apiKey.value = ''
})
</script>

<template>
  <section class="space-y-4" aria-labelledby="fingerprint-heading">
    <div class="card space-y-4 p-5">
      <div class="flex flex-wrap items-start justify-between gap-3"
        ><div class="min-w-0 space-y-2"
          ><h2 id="fingerprint-heading" class="font-semibold">{{
            t('quality.fingerprint.title')
          }}</h2
          ><p class="text-sm leading-6 text-gray-500">{{
            t('quality.fingerprint.explanation')
          }}</p></div
        ><button type="button" class="btn btn-secondary" :disabled="busy" @click="regenerate">{{
          t('quality.fingerprint.regenerate')
        }}</button></div
      >
      <p class="text-sm leading-6 text-gray-500"
        >{{ t('quality.fingerprint.provenance') }}
        <a
          href="https://github.com/xqy2006/ModelTrace"
          target="_blank"
          rel="noopener noreferrer"
          class="text-link"
          >ModelTrace</a
        >
        ·
        <a :href="noticeURL" target="_blank" rel="noopener noreferrer" class="text-link">{{
          t('quality.fingerprint.license')
        }}</a></p
      >
      <div class="grid gap-4 sm:grid-cols-2"
        ><label class="space-y-2"
          ><span class="text-sm">{{ t('quality.fingerprint.mode') }}</span
          ><Select v-model="mode" :options="modeOptions" :disabled="busy" /></label
        ><label class="space-y-2"
          ><span class="text-sm">{{ t('quality.fingerprint.reference') }}</span
          ><Select
            v-model="reference"
            :options="referenceOptions"
            :disabled="busy"
            searchable /></label
      ></div>
      <p class="text-xs leading-5 text-gray-500">{{
        t('quality.fingerprint.referenceNotice', { count: models.length })
      }}</p>
      <p v-if="builtAt" class="text-xs text-gray-500">{{
        t('quality.fingerprint.bankBuilt', { time: new Date(builtAt).toLocaleDateString() })
      }}</p>
    </div>

    <form
      v-if="mode === 'api'"
      class="card space-y-4 p-5"
      autocomplete="off"
      @submit.prevent="requestSamples"
    >
      <h3 class="font-semibold">{{ t('quality.fingerprint.api') }}</h3>
      <div class="grid gap-4 sm:grid-cols-2"
        ><label class="space-y-2 sm:col-span-2"
          ><span class="text-sm">Base URL</span
          ><input
            v-model="baseURL"
            type="url"
            class="input w-full"
            placeholder="https://api.example.com/v1"
            maxlength="2048"
            :disabled="busy"
            required /></label
        ><label class="space-y-2"
          ><span class="text-sm">{{ t('quality.fingerprint.protocol') }}</span
          ><Select v-model="protocol" :options="protocolOptions" :disabled="busy" /></label
        ><label class="space-y-2"
          ><span class="text-sm">{{ t('quality.fingerprint.requestModel') }}</span
          ><input
            v-model="model"
            class="input w-full"
            maxlength="256"
            :disabled="busy"
            required /></label
        ><label class="space-y-2 sm:col-span-2"
          ><span class="text-sm">API Key</span
          ><input
            v-model="apiKey"
            type="password"
            class="input w-full"
            autocomplete="off"
            spellcheck="false"
            maxlength="4096"
            :disabled="busy"
            required /></label
      ></div>
      <p class="text-sm leading-6 text-gray-500">{{ t('quality.fingerprint.privacy') }}</p>
      <p class="text-sm leading-6 text-gray-500">{{ t('quality.fingerprint.cost') }}</p>
      <p v-if="destination" class="break-all text-xs text-gray-500"
        >{{ t('quality.fingerprint.destination') }} {{ destination }}</p
      >
      <label class="flex items-start gap-2 text-sm leading-6"
        ><input v-model="consent" type="checkbox" class="mt-1" :disabled="busy" /><span>{{
          t('quality.fingerprint.consent')
        }}</span></label
      >
      <div class="flex flex-wrap items-center gap-3"
        ><button class="btn btn-primary" :disabled="busy || !canRequest">{{
          t('quality.fingerprint.request')
        }}</button
        ><span v-if="busy" role="status" class="text-sm text-gray-500">{{
          t('quality.fingerprint.progress', { done: completed })
        }}</span></div
      >
    </form>
    <p v-else class="text-sm leading-6 text-gray-500">{{
      t('quality.fingerprint.instructions')
    }}</p>

    <div v-if="busy" class="flex flex-wrap items-center gap-3" role="status"
      ><span class="text-sm text-gray-500">{{ t('quality.fingerprint.working') }}</span
      ><button type="button" class="btn btn-secondary" @click="cancel">{{
        t('quality.fingerprint.cancel')
      }}</button></div
    >
    <p v-if="failure" role="alert" class="card p-4 text-sm text-amber-700 dark:text-amber-400">{{
      failure
    }}</p>
    <div v-if="challenges.length" class="grid gap-4 xl:grid-cols-3">
      <article
        v-for="(challenge, index) in challenges"
        :key="challenge.id"
        class="card min-w-0 space-y-3 p-5"
      >
        <div class="flex flex-wrap items-center justify-between gap-2"
          ><h3 class="text-sm font-semibold">{{
            t('quality.fingerprint.challenge', {
              number: index + 1,
              count: challenge.expected_count,
            })
          }}</h3
          ><button
            type="button"
            class="btn btn-secondary btn-sm"
            @click="copyToClipboard(challenge.prompt)"
            >{{ t('quality.fingerprint.copy') }}</button
          ></div
        >
        <Disclosure summary-class="text-left text-sm text-gray-500">
          <template #summary>{{ t('quality.fingerprint.viewPrompt') }}</template>
          <p class="mt-3 whitespace-pre-wrap break-words text-xs leading-6 text-gray-500">{{
            challenge.prompt
          }}</p>
        </Disclosure>
        <label class="block space-y-2"
          ><span class="text-sm">{{ t('quality.fingerprint.answer', { number: index + 1 }) }}</span
          ><textarea
            v-model="answers[index]"
            class="input min-h-48 w-full resize-y font-mono text-xs leading-6"
            rows="8"
            maxlength="24000"
            :disabled="busy"
            :placeholder="t('quality.fingerprint.paste')"
            spellcheck="false"
          />
        </label>
      </article>
    </div>
    <button
      v-if="challenges.length"
      type="button"
      class="btn btn-primary"
      :disabled="busy || !canAnalyze"
      @click="analyze"
      >{{ t('quality.fingerprint.analyze') }}</button
    >

    <section v-if="attribution" class="card space-y-4 p-5" aria-live="polite">
      <h3 class="font-semibold">{{ t(`quality.fingerprint.verdicts.${verdict}`) }}</h3>
      <p v-if="attribution.accepted_model" class="break-words text-lg font-semibold">{{
        attribution.accepted_model_name
      }}</p>
      <p class="text-sm leading-6 text-gray-500">{{ t('quality.fingerprint.resultNotice') }}</p>
      <p class="text-sm text-gray-500">{{
        t('quality.fingerprint.unknown', { value: probability(attribution.unknown_probability) })
      }}</p>
      <h4 class="text-sm font-medium">{{ t('quality.fingerprint.candidates') }}</h4>
      <ol class="space-y-2"
        ><li
          v-for="candidate in attribution.results.slice(0, 5)"
          :key="candidate.model"
          class="flex justify-between gap-4 text-sm"
          ><span class="min-w-0 break-words">{{ candidate.display_name }}</span
          ><span class="shrink-0 font-mono tabular-nums">{{
            probability(candidate.probability)
          }}</span></li
        ></ol
      >
    </section>
  </section>
</template>
