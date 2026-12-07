<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import { keysAPI } from '@/api/keys'
import Select from '@/components/common/Select.vue'
import SettingsSegmented from '@/components/common/settings/SettingsSegmented.vue'
import KeyModelPicker from './KeyModelPicker.vue'
import { isPersonalKeyAvailable, usePersonalKeys } from './usePersonalKeys'
import { fingerprintEndpoint } from './directFingerprint'
import {
  collectTosea,
  loadTosea,
  TOSEA_PRESETS,
  type ToseaConfig,
  type ToseaMatch,
  type ToseaProgress,
} from './tosea'

// ToseaPanel.vue owns independent single-word collection, consent, and comparison.
// It reuses account-scoped Key metadata and model discovery while keeping its
// request budget separate from ModelTrace and CCTest. Reference labels describe
// published sample distributions, including DeepSeek-chat, without substituting
// that label for the user's selected DeepSeek-V4.1-Flash model.
//
// One controller owns asset loading, credential retrieval, and paid collection.
// Cancellation revokes ownership before aborting so late results cannot replace
// a newer run. The parent confirms departures and remounts on account changes.
// All temporary credentials are cleared on completion and unmount; no sample or
// credential enters browser storage or an external detection service.

// Draft state remains local to this panel; every configuration edit revokes paid consent.
const { t } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const { keys, selectedID, selected, loading, failed, reload } = usePersonalKeys(() =>
  auth.isAuthenticated ? auth.user?.id : undefined,
)
const source = ref(auth.isAuthenticated ? 'personal' : 'manual')
const baseURL = ref('')
const apiKey = ref('')
const model = ref('')
const preset = ref<'standard' | 'strict'>('standard')
const thinking = ref(false)
const consent = ref(false)
const busy = ref(false)
const stage = ref('idle')
const failure = ref('')
const progress = ref<ToseaProgress>({ done: 0, total: 200, cell: '', text: '', valid: 0 })
const matches = ref<ToseaMatch[]>([])
const noticeURL = `${import.meta.env.BASE_URL}model-fingerprint/tosea-v0.1.0/NOTICE.md`
let controller: AbortController | undefined
const needsLeaveConfirmation = computed(() => busy.value)
const effectiveURL = computed(() =>
  source.value === 'personal'
    ? app.apiBaseUrl.trim() || app.cachedPublicSettings?.frontend_url?.trim() || ''
    : baseURL.value.trim(),
)
const destination = computed(() => {
  try {
    return fingerprintEndpoint(effectiveURL.value, 'chat')
  } catch {
    return ''
  }
})
const sourceOptions = computed(() => [
  { value: 'personal', label: t('quality.cctest.personalSource'), disabled: !auth.isAuthenticated },
  { value: 'manual', label: t('quality.cctest.manualSource') },
])
const keyOptions = computed(() =>
  keys.value.map((key) => ({
    value: key.id,
    label: `${key.name} · ${key.groupName}`,
    disabled: !isPersonalKeyAvailable(key),
  })),
)
const presetOptions = computed(() =>
  Object.entries(TOSEA_PRESETS).map(([value, count]) => ({
    value,
    label: t(`quality.tosea.presets.${value}`, { count }),
  })),
)
const canStart = computed(
  () =>
    !busy.value &&
    consent.value &&
    destination.value &&
    model.value.trim() &&
    (source.value === 'personal'
      ? selected.value && isPersonalKeyAvailable(selected.value) && !loading.value && !failed.value
      : apiKey.value.trim()),
)

// cancel revokes publication before aborting and clears temporary credentials.
// The last observed response stays visible for inspection. Requests already
// accepted by the selected endpoint remain subject to that operator's billing.
function cancel() {
  const current = controller
  controller = undefined
  current?.abort()
  apiKey.value = ''
  consent.value = false
  busy.value = false
  failure.value = ''
  stage.value = 'cancelled'
}

// start consumes only this detector's explicit consent and fixed request budget.
// Assets load before the personal credential is read, and ownership is checked
// after each asynchronous boundary. Configuration controls stay locked until
// the owning run exits. All endpoint failures terminate sampling without retry;
// partial counts and the last returned word stay visible, while a completed
// comparison is published only for the still-current account and controller.
// A cancelled predecessor cannot clear a replacement run's credentials or state.
async function start() {
  if (!canStart.value) return
  const current = new AbortController()
  controller = current
  busy.value = true
  consent.value = false
  failure.value = ''
  matches.value = []
  progress.value = { done: 0, total: TOSEA_PRESETS[preset.value], cell: '', text: '', valid: 0 }
  const config: ToseaConfig = {
    baseURL: effectiveURL.value,
    model: model.value,
    apiKey: source.value === 'manual' ? apiKey.value : '',
    preset: preset.value,
    thinking: thinking.value,
  }
  const ownerID = auth.user?.id
  const keyID = selectedID.value
  try {
    stage.value = 'preparing'
    const engine = await loadTosea(current.signal)
    if (controller !== current) return
    if (source.value === 'personal') {
      stage.value = 'authorizing'
      if (!keyID) throw new Error('personalKeyUnavailable')
      const key = await keysAPI.get(keyID, { signal: current.signal })
      if (controller !== current) return
      if (key.user_id !== ownerID || key.team_id != null || !isPersonalKeyAvailable(key))
        throw new Error('personalKeyUnavailable')
      config.apiKey = key.key
    }
    stage.value = 'collecting'
    const report = await collectTosea(engine, config, current.signal, (observed) => {
      if (controller === current) progress.value = observed
    })
    if (controller === current) {
      matches.value = report
      stage.value = 'complete'
    }
  } catch (error) {
    if (current.signal.aborted) return
    if (controller === current) {
      const code = error instanceof Error ? error.message : ''
      const known = [
        'personalKeyUnavailable',
        'invalidEndpoint',
        'invalidReply',
        'requestTimeout',
        'networkFailed',
      ]
      failure.value =
        code === 'toseaAssets'
          ? t('quality.tosea.assetsFailed')
          : /^http:\d{3}$/.test(code)
            ? t('quality.fingerprint.errors.http', { status: code.slice(5) })
            : t(
                `quality.fingerprint.errors.${known.includes(code) ? code : stage.value === 'authorizing' ? 'personalKeyReadFailed' : 'requestFailed'}`,
              )
      stage.value = 'failed'
    }
  } finally {
    config.apiKey = ''
    if (controller === current) {
      apiKey.value = ''
      busy.value = false
      controller = undefined
    }
  }
}

// Configuration changes invalidate comparison and permission synchronously, before another request can be admitted under stale consent.
watch(
  [source, selectedID, effectiveURL, model, preset, thinking, apiKey],
  () => {
    consent.value = false
    if (!busy.value) {
      matches.value = []
      stage.value = 'idle'
      failure.value = ''
      progress.value = { done: 0, total: TOSEA_PRESETS[preset.value], cell: '', text: '', valid: 0 }
    }
  },
  { flush: 'sync' },
)
watch(source, () => {
  apiKey.value = ''
})
onMounted(() => {
  void app.fetchPublicSettings()
})
onBeforeUnmount(cancel)
defineExpose({ needsLeaveConfirmation, leave: cancel })
</script>

<template>
  <section class="mx-auto max-w-7xl space-y-4" aria-labelledby="tosea-heading">
    <header class="space-y-2">
      <h2 id="tosea-heading" class="text-lg font-semibold">{{ t('quality.tosea.title') }}</h2>
      <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
        t('quality.tosea.description')
      }}</p>
    </header>
    <form class="grid min-w-0 gap-4 xl:grid-cols-2" autocomplete="off" @submit.prevent="start">
      <div class="card min-w-0 space-y-4 p-4 sm:p-6">
        <h3 class="font-semibold">{{ t('quality.workflow.target') }}</h3>
        <SettingsSegmented
          v-model="source"
          :options="sourceOptions"
          :ariaLabel="t('quality.cctest.keySource')"
          :disabled="busy"
        />
        <div v-if="source === 'personal'" class="space-y-2">
          <label for="tosea-key" class="block text-sm font-medium">{{
            t('quality.cctest.personalKey')
          }}</label>
          <Select
            id="tosea-key"
            v-model="selectedID"
            :options="keyOptions"
            :aria-label="t('quality.cctest.personalKey')"
            :placeholder="t('quality.cctest.chooseKey')"
            :disabled="busy || loading || failed"
            searchable
          />
          <p v-if="loading || failed || !keys.length" role="status" class="text-sm">{{
            t(
              loading
                ? 'quality.cctest.loadingKeys'
                : failed
                  ? 'quality.cctest.keysFailed'
                  : 'quality.workflow.chooseKey',
            )
          }}</p>
          <button
            v-if="failed"
            type="button"
            class="btn btn-secondary min-h-11"
            :disabled="busy"
            @click="reload"
            >{{ t('quality.catalog.refresh') }}</button
          >
        </div>
        <template v-else>
          <label class="block space-y-2"
            ><span class="text-sm font-medium">Base URL</span
            ><input
              v-model="baseURL"
              type="url"
              class="input w-full"
              :disabled="busy"
              placeholder="https://api.example.com/v1"
              required
          /></label>
          <label class="block space-y-2"
            ><span class="text-sm font-medium">API Key</span
            ><input
              v-model="apiKey"
              :type="['pass', 'word'].join('')"
              class="input w-full"
              :disabled="busy"
              autocomplete="off"
              required
          /></label>
        </template>
        <KeyModelPicker
          id="tosea-model"
          v-model="model"
          :personal="source === 'personal'"
          :key-id="selectedID"
          :owner-id="auth.user?.id"
          :disabled="busy"
          :label="t('quality.fingerprint.model')"
        />
        <label class="block space-y-2"
          ><span class="text-sm font-medium">{{ t('quality.tosea.budget') }}</span
          ><Select
            v-model="preset"
            :options="presetOptions"
            :aria-label="t('quality.tosea.budget')"
            :disabled="busy"
        /></label>
        <label class="flex items-start gap-3 text-sm leading-6"
          ><input v-model="thinking" type="checkbox" class="mt-1" :disabled="busy" /><span>{{
            t('quality.tosea.thinking')
          }}</span></label
        >
      </div>
      <aside class="card min-w-0 space-y-4 p-4 sm:p-6">
        <h3 class="font-semibold">{{ t('quality.workflow.summary') }}</h3>
        <p class="break-all text-sm"
          >{{ t('quality.fingerprint.destination') }}
          {{ destination || t('quality.workflow.notSelected') }}</p
        >
        <p class="text-sm font-medium">{{
          t('quality.tosea.cost', {
            count: TOSEA_PRESETS[preset],
            tokens: TOSEA_PRESETS[preset] * 16,
          })
        }}</p>
        <p class="text-sm leading-6">{{ t('quality.tosea.billing') }}</p>
        <p class="text-sm leading-6 text-amber-700 dark:text-amber-400">{{
          t('quality.tosea.coverage')
        }}</p>
        <label class="flex items-start gap-3 text-sm leading-6"
          ><input v-model="consent" type="checkbox" class="mt-1" :disabled="busy" /><span>{{
            t('quality.tosea.consent', { count: TOSEA_PRESETS[preset] })
          }}</span></label
        >
        <button type="submit" class="btn btn-primary min-h-11 w-full" :disabled="!canStart">{{
          t('quality.tosea.start')
        }}</button>
        <p v-if="!consent && !busy" class="text-sm text-gray-500 dark:text-dark-300">{{
          t('quality.workflow.consent')
        }}</p>
      </aside>
    </form>
    <section class="card space-y-3 p-4 sm:p-6" aria-labelledby="tosea-status">
      <h3 id="tosea-status" class="font-semibold">{{ t('quality.live.title') }}</h3>
      <p role="status"
        >{{
          ['preparing', 'cancelled'].includes(stage)
            ? t(`quality.tosea.${stage}`)
            : t(`quality.workflow.stages.${stage}`)
        }}
        · {{ progress.done }} / {{ progress.total }}</p
      >
      <p class="text-sm"
        >{{ t('quality.tosea.valid', { count: progress.valid }) }}
        <span class="font-mono">{{ progress.cell }}</span></p
      >
      <pre
        class="max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-surface bg-gray-50 p-3 text-sm dark:bg-dark-700"
        >{{ progress.text || t('quality.tosea.noOutput') }}</pre>
      <button v-if="busy" type="button" class="btn btn-secondary min-h-11" @click="cancel">{{
        t('quality.fingerprint.cancel')
      }}</button>
      <p v-if="failure" role="alert" class="text-sm text-red-600 dark:text-red-400">{{
        failure
      }}</p>
    </section>
    <section
      v-if="matches.length"
      class="card space-y-4 p-4 sm:p-6"
      aria-labelledby="tosea-results"
    >
      <h3 id="tosea-results" class="font-semibold">{{ t('quality.tosea.results') }}</h3>
      <p class="text-sm leading-6 text-amber-700 dark:text-amber-400">{{
        t('quality.tosea.protocol')
      }}</p>
      <ul class="divide-y divide-gray-100 dark:divide-dark-600">
        <li
          v-for="entry in matches"
          :key="entry.model"
          class="flex flex-wrap justify-between gap-2 py-3 text-sm"
          ><span class="break-all font-mono">{{ entry.model }}</span
          ><span>{{
            t('quality.tosea.distance', {
              distance: entry.comparison.meanJsd?.toFixed(3) ?? '—',
              cells: entry.comparison.comparableCellCount,
            })
          }}</span></li
        >
      </ul>
    </section>
    <p class="text-sm text-gray-500 dark:text-dark-300"
      ><a :href="noticeURL" target="_blank" rel="noopener noreferrer" class="underline">{{
        t('quality.tosea.source')
      }}</a></p
    >
  </section>
</template>
