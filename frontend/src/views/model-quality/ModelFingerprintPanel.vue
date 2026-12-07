<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import { keysAPI } from '@/api/keys'
import Select from '@/components/common/Select.vue'
import Disclosure from '@/components/common/Disclosure.vue'
import SettingsSegmented from '@/components/common/settings/SettingsSegmented.vue'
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
import { isPersonalKeyAvailable, usePersonalKeys } from './usePersonalKeys'
import KeyModelPicker from './KeyModelPicker.vue'
import FingerprintRunStatus from './FingerprintRunStatus.vue'

// ModelFingerprintPanel.vue coordinates three independent samples and local
// statistical attribution. Manual input and browser API calls share the same
// vendored challenges, completeness checks, and open-set rejection behavior.
// Reference labels come from ModelTrace's bank, whose provenance appears in the
// expandable method details. A difference is a reason to investigate rather than
// proof that an API operator substituted a model.
//
// One controller owns preparation, sampling, or analysis at a time. Inputs stay
// fixed during work and cancellation invalidates ownership before aborting.
// Late results cannot populate a replacement run. Unmount clears credentials
// and aborts work; the parent also remounts this panel when account scope changes.
// Optional settings and raw samples stay in retained disclosures, so automatic
// checks keep their target, cost confirmation, and result ahead of technical details.

// Panel drafts stay in component memory; no model answer or credential is persisted between visits.
const { t, locale } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const {
  keys,
  selectedID: personalKeyID,
  selected: personalKey,
  loading: keysLoading,
  failed: keysFailed,
  reload: reloadKeys,
} = usePersonalKeys(() => (auth.isAuthenticated ? auth.user?.id : undefined))
const { copyToClipboard } = useClipboard()
const noticeURL = `${import.meta.env.BASE_URL}model-fingerprint/NOTICE.md`
const mode = ref(auth.isAuthenticated ? 'api' : 'manual')
// Manual collection opens its answer editor; automatic checks retain samples in a closed inspector until requested.
const samplesOpen = ref(mode.value === 'manual')
const keySource = ref<'personal' | 'manual'>(auth.isAuthenticated ? 'personal' : 'manual')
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
const stage = ref<
  | 'idle'
  | 'preparing'
  | 'authorizing'
  | 'connecting'
  | 'waiting'
  | 'streaming'
  | 'buffered'
  | 'analyzing'
  | 'complete'
  | 'failed'
  | 'cancelled'
>('idle')
const sampleDrafts = ref<string[]>(['', '', ''])
const activeSample = ref(0)
const startedAt = ref(0)
const resultTitle = ref<HTMLElement | null>(null)
// Partial answers and collected API samples remain unfinished work until attribution succeeds or challenges are regenerated.
const needsLeaveConfirmation = computed(
  () =>
    busy.value ||
    (!attribution.value &&
      (completed.value > 0 ||
        answers.value.some((answer) => answer.trim()) ||
        sampleDrafts.value.some((answer) => answer.trim()))),
)
let controller: AbortController | null = null

// Display choices distinguish a claimed reference label from the literal model sent to an endpoint.
const modeOptions = computed(() =>
  ['api', 'manual'].map((value) => ({
    value,
    label: t(value === 'api' ? 'quality.workflow.auto' : 'quality.workflow.manual'),
  })),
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
// Personal requests follow the server's advertised API base or configured public
// site address; manual input cannot change the destination receiving a stored key.
const effectiveBaseURL = computed(() =>
  keySource.value === 'personal'
    ? app.apiBaseUrl.trim() || app.cachedPublicSettings?.frontend_url?.trim() || ''
    : baseURL.value.trim(),
)
const sourceOptions = computed(() => [
  {
    value: 'personal' as const,
    label: t('quality.cctest.personalSource'),
    disabled: !auth.isAuthenticated,
  },
  { value: 'manual' as const, label: t('quality.cctest.manualSource') },
])
const keyOptions = computed(() =>
  keys.value.map((key) => ({
    value: key.id,
    label: t('quality.cctest.keyChoice', {
      name: key.name,
      group: key.groupName || t('quality.cctest.defaultGroup'),
      status: t(
        isPersonalKeyAvailable(key) ? 'quality.cctest.keyActive' : 'quality.cctest.keyUnavailable',
      ),
    }),
    disabled: !isPersonalKeyAvailable(key),
  })),
)
const destination = computed(() => {
  try {
    return fingerprintEndpoint(effectiveBaseURL.value, protocol.value)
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
    (keySource.value === 'personal'
      ? personalKey.value &&
        isPersonalKeyAvailable(personalKey.value) &&
        !keysLoading.value &&
        !keysFailed.value
      : apiKey.value.trim()) &&
    consent.value &&
    challenges.value.length === 3,
  ),
)
// requestHint explains the first unfinished field without revealing or retrieving credentials.
// It follows the same availability checks as admission; consent remains separate
// from configuration readiness and is reset by the existing synchronous watchers.
const requestHint = computed(() => {
  if (busy.value) return t(`quality.workflow.stages.${stage.value}`)
  if (keySource.value === 'personal') {
    if (keysLoading.value) return t('quality.cctest.loadingKeys')
    if (keysFailed.value) return t('quality.cctest.keysFailed')
    if (!personalKey.value || !isPersonalKeyAvailable(personalKey.value))
      return t('quality.workflow.chooseKey')
  } else if (!apiKey.value.trim()) return t('quality.workflow.enterKey')
  if (!model.value.trim()) return t('quality.workflow.enterModel')
  if (!destination.value) return t('quality.workflow.enterURL')
  if (challenges.value.length !== 3) return t('quality.workflow.noSamples')
  if (!consent.value) return t('quality.workflow.consent')
  return t('quality.workflow.ready')
})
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

// showFailure translates allowlisted codes without displaying arbitrary provider payloads.
// Callers supply the failed operation for unrecognized errors, including API-client
// rejections that are plain objects instead of Error instances.
function showFailure(error: unknown, fallback = 'engineFailed') {
  const code = error instanceof Error ? error.message : ''
  if (/^http:\d{3}$/.test(code)) {
    failure.value = t('quality.fingerprint.errors.http', { status: code.slice(5) })
    return
  }
  const known = [
    'engineTimeout',
    'engineFailed',
    'workerUnavailable',
    'challengeFailed',
    'analysisFailed',
    'personalKeyReadFailed',
    'requestFailed',
    'incompleteSamples',
    'duplicateSamples',
    'invalidEndpoint',
    'missingConfig',
    'personalKeyUnavailable',
    'invalidReply',
    'incompleteReply',
    'requestTimeout',
    'networkFailed',
  ]
  failure.value = t(`quality.fingerprint.errors.${known.includes(code) ? code : fallback}`)
}

// regenerate replaces all prompts and answers with one coherent local challenge set.
// Previous attribution is cleared before preparation. Only the current controller
// may publish metadata, so cancelled preparation cannot replace a newer panel state.
async function regenerate() {
  if (busy.value) return
  const current = new AbortController()
  controller = current
  busy.value = true
  stage.value = 'preparing'
  failure.value = ''
  attribution.value = null
  challenges.value = []
  answers.value = ['', '', '']
  sampleDrafts.value = ['', '', '']
  startedAt.value = 0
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
      stage.value = 'idle'
      controller = null
    }
  }
}

// analyze submits the unchanged three-answer set to the local worker for attribution.
// It performs no API request. Cancellation releases the worker and only its
// current owning controller can publish a completed result into this panel.
// Existing answers survive an unsuccessful attempt, allowing local retries after
// collection without another paid request. Completion and failure update the
// same visible stage used by automatic collection; releasing the controller
// leaves that terminal state available until the user starts another operation.
async function analyze() {
  if (busy.value || !canAnalyze.value) return
  const current = new AbortController()
  controller = current
  busy.value = true
  stage.value = 'analyzing'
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
    if (controller === current) {
      attribution.value = report
      stage.value = 'complete'
    }
  } catch (error) {
    if (controller === current) {
      stage.value = 'failed'
      showFailure(error, 'analysisFailed')
    }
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
// Personal selections retrieve their current credential only after consent and
// recheck ownership before sampling; manual targets use the supplied transient key.
// Stream drafts remain separate from validated answers so interrupted text can be
// inspected without becoming input to the local attribution worker.
async function requestSamples() {
  if (busy.value || !canRequest.value) return
  consent.value = false
  const current = new AbortController()
  const selectedID = personalKeyID.value
  const source = keySource.value
  const ownerID = auth.user?.id
  const config = {
    baseURL: effectiveBaseURL.value,
    apiKey: source === 'manual' ? apiKey.value : '',
    model: model.value,
    protocol: protocol.value,
  }
  controller = current
  busy.value = true
  stage.value = source === 'personal' ? 'authorizing' : 'connecting'
  startedAt.value = Date.now()
  activeSample.value = 0
  sampleDrafts.value = ['', '', '']
  failure.value = ''
  attribution.value = null
  answers.value = ['', '', '']
  completed.value = 0
  try {
    if (source === 'personal') {
      if (!selectedID) throw new Error('personalKeyUnavailable')
      const key = await keysAPI.get(selectedID, { signal: current.signal })
      if (controller !== current) return
      if (key.user_id !== ownerID || key.team_id != null || !isPersonalKeyAvailable(key)) {
        throw new Error('personalKeyUnavailable')
      }
      config.apiKey = key.key
    }
    for (const [index, challenge] of challenges.value.entries()) {
      activeSample.value = index
      stage.value = 'connecting'
      const text = await requestFingerprintSample(
        config,
        challenge.prompt,
        current.signal,
        (progress) => {
          if (controller !== current || current.signal.aborted) return
          stage.value = progress.phase
          sampleDrafts.value[index] = progress.text
        },
      )
      if (controller !== current) return
      answers.value[index] = text
      completed.value = index + 1
    }
    stage.value = 'analyzing'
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
    if (controller === current) {
      attribution.value = report
      stage.value = 'complete'
    }
  } catch (error) {
    if (controller === current) {
      // Capture the operation before publishing failure so plain API-client
      // rejections retain their actual context instead of becoming engine errors.
      const fallback =
        stage.value === 'authorizing'
          ? 'personalKeyReadFailed'
          : stage.value === 'analyzing'
            ? 'analysisFailed'
            : 'requestFailed'
      stage.value = 'failed'
      showFailure(error, fallback)
    }
  } finally {
    config.apiKey = ''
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
  stage.value = 'cancelled'
  consent.value = false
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
watch(
  [effectiveBaseURL, protocol, model, mode, keySource, personalKeyID],
  () => {
    consent.value = false
    attribution.value = null
    if (!busy.value) startedAt.value = 0
  },
  { flush: 'sync' },
)
// Clearing the credential after a run revokes consent while retaining the completed
// attribution; edits made while idle invalidate that result before another run.
watch(
  apiKey,
  () => {
    consent.value = false
    if (!busy.value) attribution.value = null
  },
  { flush: 'sync' },
)
watch(keySource, () => {
  apiKey.value = ''
})
watch(mode, () => {
  samplesOpen.value = mode.value === 'manual'
})
// Results receive reading focus only after complete analysis, never during sample
// collection. Focus without scrolling respects the user's reduced-motion setting.
watch(attribution, async (report) => {
  if (!report) return
  await nextTick()
  resultTitle.value?.focus({ preventScroll: true })
})
onMounted(() => {
  void app.fetchPublicSettings()
  void regenerate()
})
onBeforeUnmount(() => {
  controller?.abort()
  controller = null
  apiKey.value = ''
})
defineExpose({ needsLeaveConfirmation, leave: cancel })
</script>

<template>
  <section class="mx-auto w-full max-w-7xl space-y-4" aria-labelledby="fingerprint-heading">
    <div class="space-y-4">
      <div class="space-y-2">
        <h2 id="fingerprint-heading" class="text-lg font-semibold">{{
          t('quality.fingerprint.title')
        }}</h2>
        <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
          t('quality.fingerprint.explanation')
        }}</p>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2">
        <SettingsSegmented
          v-model="mode"
          :options="modeOptions"
          :ariaLabel="t('quality.fingerprint.mode')"
          :disabled="busy"
        />
        <button
          type="button"
          class="btn btn-secondary min-h-11"
          :disabled="busy"
          @click="regenerate"
          >{{ t('quality.fingerprint.regenerate') }}</button
        >
      </div>
    </div>
    <FingerprintRunStatus
      v-if="mode === 'api' && startedAt"
      :phase="stage"
      :running="busy"
      :started-at="startedAt"
      :active-index="activeSample"
      :completed="completed"
      :samples="sampleDrafts"
      :error="failure"
      @cancel="cancel"
    />
    <form
      v-if="mode === 'api'"
      class="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,0.72fr)]"
      autocomplete="off"
      @submit.prevent="requestSamples"
    >
      <div class="card min-w-0 space-y-4 p-4 sm:p-6">
        <h3 class="flex items-center gap-2 font-semibold">
          <span
            class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-gray-100 text-sm dark:bg-dark-600"
            >1</span
          >
          {{ t('quality.workflow.target') }}
        </h3>
        <SettingsSegmented
          v-model="keySource"
          :options="sourceOptions"
          :ariaLabel="t('quality.cctest.keySource')"
          :disabled="busy"
        />
        <div class="grid gap-4 sm:grid-cols-2">
          <div v-if="keySource === 'personal'" class="min-w-0 space-y-2">
            <label for="fingerprint-personal-key" class="block text-sm font-medium">{{
              t('quality.cctest.personalKey')
            }}</label>
            <Select
              id="fingerprint-personal-key"
              v-model="personalKeyID"
              :options="keyOptions"
              :aria-label="t('quality.cctest.personalKey')"
              :placeholder="t('quality.cctest.chooseKey')"
              :disabled="busy || keysLoading || keysFailed"
              searchable
            />
          </div>
          <label v-else class="block min-w-0 space-y-2">
            <span class="text-sm font-medium">Base URL</span>
            <input
              v-model="baseURL"
              type="url"
              class="input w-full"
              placeholder="https://api.example.com/v1"
              maxlength="2048"
              :disabled="busy"
              required
            />
          </label>
          <KeyModelPicker
            id="fingerprint-model"
            v-model="model"
            :personal="keySource === 'personal'"
            :key-id="personalKeyID"
            :owner-id="auth.user?.id"
            :disabled="busy"
            :label="t('quality.fingerprint.requestModel')"
          />
        </div>
        <div v-if="keySource === 'personal'" class="space-y-2">
          <p v-if="keysLoading" role="status" class="text-sm text-gray-500">{{
            t('quality.cctest.loadingKeys')
          }}</p>
          <p v-else-if="keysFailed" role="alert" class="text-sm text-red-600 dark:text-red-400">{{
            t('quality.cctest.keysFailed')
          }}</p>
          <p v-else-if="!keyOptions.some((key) => !key.disabled)" class="text-sm text-gray-500">{{
            t('quality.cctest.noKeys')
          }}</p>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              class="btn btn-secondary min-h-11"
              :disabled="busy || keysLoading"
              @click="reloadKeys"
              >{{ t('quality.cctest.refreshKeys') }}</button
            >
            <RouterLink class="text-link inline-flex min-h-11 items-center text-sm" to="/keys">{{
              t('quality.cctest.manageKeys')
            }}</RouterLink>
          </div>
          <p v-if="!effectiveBaseURL" role="alert" class="text-sm text-red-600 dark:text-red-400">{{
            t('quality.cctest.errors.CCTEST_SITE_URL_UNAVAILABLE')
          }}</p>
        </div>
        <label v-if="keySource === 'manual'" class="block space-y-2">
          <span class="text-sm font-medium">API Key</span>
          <input
            v-model="apiKey"
            type="password"
            class="input w-full"
            autocomplete="new-password"
            spellcheck="false"
            maxlength="4096"
            :disabled="busy"
            required
          />
        </label>
        <Disclosure
          summary-class="inline-flex min-h-11 items-center gap-2 text-left text-sm font-medium"
        >
          <template #summary>{{ t('quality.workflow.options') }}</template>
          <div class="space-y-4 pt-4">
            <div class="grid gap-4 sm:grid-cols-2">
              <label class="block space-y-2">
                <span class="text-sm">{{ t('quality.fingerprint.protocol') }}</span>
                <Select
                  v-model="protocol"
                  :options="protocolOptions"
                  :aria-label="t('quality.fingerprint.protocol')"
                  :disabled="busy"
                />
              </label>
              <label class="block space-y-2">
                <span class="text-sm">{{ t('quality.fingerprint.reference') }}</span>
                <Select
                  v-model="reference"
                  :options="referenceOptions"
                  :aria-label="t('quality.fingerprint.reference')"
                  :disabled="busy"
                  searchable
                />
              </label>
            </div>
            <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
              t('quality.workflow.reference')
            }}</p>
            <label v-if="keySource === 'personal'" class="block space-y-2">
              <span class="text-sm">Base URL</span>
              <input :value="effectiveBaseURL" type="url" class="input w-full" readonly />
            </label>
          </div>
        </Disclosure>
      </div>
      <aside
        class="card min-w-0 space-y-4 self-start p-4 sm:p-6 xl:sticky xl:top-20"
        :aria-label="t('quality.workflow.summary')"
      >
        <h3 class="flex items-center gap-2 font-semibold">
          <span
            class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-gray-200 text-sm dark:bg-dark-600"
            >2</span
          >
          {{ t('quality.workflow.review') }}
        </h3>
        <dl class="space-y-3 border-b border-gray-200 pb-4 text-sm dark:border-dark-600">
          <div class="space-y-1"
            ><dt class="text-gray-500 dark:text-dark-300">{{ t('quality.workflow.target') }}</dt
            ><dd class="break-words">{{
              keySource === 'personal'
                ? personalKey?.name || t('quality.workflow.notSelected')
                : t('quality.cctest.manualSource')
            }}</dd></div
          >
          <div class="space-y-1"
            ><dt class="text-gray-500 dark:text-dark-300">{{
              t('quality.fingerprint.requestModel')
            }}</dt
            ><dd class="break-all font-mono">{{
              model || t('quality.workflow.notSelected')
            }}</dd></div
          >
          <div class="space-y-1"
            ><dt class="text-gray-500 dark:text-dark-300">{{
              t('quality.fingerprint.destination')
            }}</dt
            ><dd class="break-all">{{ destination || t('quality.workflow.notSelected') }}</dd></div
          >
        </dl>
        <p class="text-sm leading-6 text-amber-700 dark:text-amber-400">{{
          t('quality.fingerprint.coverageNotice')
        }}</p>
        <p class="text-sm font-medium">{{ t('quality.workflow.directCost') }}</p>
        <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
          t('quality.workflow.directPrivacy')
        }}</p>
        <p class="text-sm text-gray-500 dark:text-dark-300">{{
          t('quality.workflow.unknownTotal')
        }}</p>
        <p
          v-if="keySource === 'personal'"
          class="text-sm leading-6 text-gray-500 dark:text-dark-300"
          >{{ t('quality.workflow.siteBilling') }}</p
        >
        <label class="flex min-h-11 cursor-pointer items-start gap-3 text-sm leading-6">
          <input v-model="consent" type="checkbox" class="mt-1" :disabled="busy" />
          <span>{{ t('quality.fingerprint.consent') }}</span>
        </label>
        <button
          class="btn btn-primary min-h-11 w-full"
          :disabled="busy || !canRequest"
          aria-describedby="fingerprint-request-hint"
          >{{ busy ? t('quality.fingerprint.working') : t('quality.fingerprint.request') }}</button
        >
        <p
          id="fingerprint-request-hint"
          role="status"
          class="text-sm leading-6 text-gray-500 dark:text-dark-300"
          >{{ requestHint }}</p
        >
        <div v-if="busy" class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600">
          <button type="button" class="btn btn-secondary min-h-11 w-full" @click="cancel">{{
            t('quality.fingerprint.cancel')
          }}</button>
        </div>
        <p
          v-if="failure && !startedAt"
          role="alert"
          class="text-sm leading-6 text-amber-700 dark:text-amber-400"
          >{{ failure }}</p
        >
        <button
          v-if="failure && canAnalyze && !busy"
          type="button"
          class="btn btn-secondary min-h-11 w-full"
          @click="analyze"
          >{{ t('quality.fingerprint.retryAnalysis') }}</button
        >
        <button
          v-if="failure && !challenges.length && !busy"
          type="button"
          class="btn btn-secondary min-h-11 w-full"
          @click="regenerate"
          >{{ t('quality.fingerprint.regenerate') }}</button
        >
      </aside>
    </form>
    <div v-else class="card space-y-4 p-4 sm:p-6">
      <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
        t('quality.fingerprint.instructions')
      }}</p>
      <label class="block space-y-2">
        <span class="text-sm">{{ t('quality.fingerprint.reference') }}</span>
        <Select
          v-model="reference"
          :options="referenceOptions"
          :aria-label="t('quality.fingerprint.reference')"
          :disabled="busy"
          searchable
        />
      </label>
    </div>

    <div v-if="busy && mode === 'manual'" class="card space-y-3 p-4" role="status">
      <p class="text-sm">{{ t(`quality.workflow.stages.${stage}`) }}</p>
      <template v-if="stage === 'analyzing'">
        <progress
          class="w-full"
          :value="completed"
          :max="3"
          :aria-label="t('quality.workflow.sampleProgress', { done: completed })"
        />
        <p class="text-sm text-gray-500">{{
          t('quality.workflow.sampleProgress', { done: completed })
        }}</p>
      </template>
      <button type="button" class="btn btn-secondary min-h-11" @click="cancel">{{
        t('quality.fingerprint.cancel')
      }}</button>
    </div>
    <p
      v-if="failure && mode === 'manual'"
      role="alert"
      class="card p-4 text-sm text-amber-700 dark:text-amber-400"
      >{{ failure }}</p
    >
    <section v-if="attribution" class="card space-y-4 p-4 sm:p-6" aria-live="polite">
      <h3
        ref="resultTitle"
        tabindex="-1"
        class="font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500"
        >{{ t(`quality.fingerprint.verdicts.${verdict}`) }}</h3
      >
      <p v-if="attribution.accepted_model" class="break-words text-lg font-semibold">{{
        attribution.accepted_model_name
      }}</p>
      <p v-if="mode === 'api'" class="break-all text-sm text-gray-500 dark:text-dark-300"
        >{{ t('quality.workflow.testedModel') }} {{ model }}</p
      >
      <p v-else class="break-all text-sm text-gray-500 dark:text-dark-300"
        >{{ t('quality.fingerprint.referenceResult') }}
        {{ reference || t('quality.fingerprint.noReference') }}</p
      >
      <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
        t('quality.fingerprint.resultNotice')
      }}</p>
      <p class="text-sm text-gray-500">{{
        t('quality.fingerprint.unknown', { value: probability(attribution.unknown_probability) })
      }}</p>
      <h4 class="text-sm font-medium">{{ t('quality.fingerprint.candidates') }}</h4>
      <ol class="space-y-2">
        <li
          v-for="candidate in attribution.results.slice(0, 5)"
          :key="candidate.model"
          class="flex justify-between gap-4 text-sm"
        >
          <span class="min-w-0 break-words">{{ candidate.display_name }}</span>
          <span class="shrink-0 font-mono tabular-nums">{{
            probability(candidate.probability)
          }}</span>
        </li>
      </ol>
      <p class="border-t border-gray-200 pt-4 text-sm leading-6 dark:border-dark-600">{{
        t('quality.workflow.fingerprintNext')
      }}</p>
    </section>
    <Disclosure
      v-if="challenges.length"
      v-model:open="samplesOpen"
      class="card p-4 sm:p-6"
      summary-class="inline-flex min-h-11 items-center gap-2 text-left text-sm font-medium"
    >
      <template #summary>{{ t('quality.workflow.samples') }}</template>
      <div class="grid gap-4 pt-4 xl:grid-cols-3">
        <article
          v-for="(challenge, index) in challenges"
          :key="challenge.id"
          class="min-w-0 space-y-3 rounded-control border border-gray-200 p-4 dark:border-dark-600"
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
              class="btn btn-secondary min-h-11"
              @click="copyToClipboard(challenge.prompt)"
              >{{ t('quality.fingerprint.copy') }}</button
            ></div
          >
          <Disclosure
            summary-class="inline-flex min-h-11 items-center gap-2 text-left text-sm text-gray-500"
          >
            <template #summary>{{ t('quality.fingerprint.viewPrompt') }}</template>
            <p class="mt-3 whitespace-pre-wrap break-words text-xs leading-6 text-gray-500">{{
              challenge.prompt
            }}</p>
          </Disclosure>
          <label class="block space-y-2"
            ><span class="text-sm">{{
              t('quality.fingerprint.answer', { number: index + 1 })
            }}</span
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
        type="button"
        class="btn btn-primary mt-4 min-h-11 w-full sm:w-auto"
        :disabled="busy || !canAnalyze"
        @click="analyze"
        >{{ t('quality.fingerprint.analyze') }}</button
      >
    </Disclosure>
    <Disclosure
      class="card p-4 sm:p-6"
      summary-class="inline-flex min-h-11 items-center gap-2 text-left text-sm font-medium"
    >
      <template #summary>{{ t('quality.workflow.details') }}</template>
      <div class="space-y-3 pt-4 text-sm leading-6 text-gray-500 dark:text-dark-300">
        <p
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
        <p>{{ t('quality.fingerprint.referenceNotice', { count: models.length }) }}</p>
        <p v-if="builtAt">{{
          t('quality.fingerprint.bankBuilt', { time: new Date(builtAt).toLocaleDateString() })
        }}</p>
        <p>{{ t('quality.fingerprint.personalNotice') }}</p>
        <p>{{ t('quality.fingerprint.privacy') }}</p>
        <p>{{ t('quality.fingerprint.cost') }}</p>
      </div>
    </Disclosure>
  </section>
</template>
