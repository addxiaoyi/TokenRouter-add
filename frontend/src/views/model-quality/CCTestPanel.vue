<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Disclosure from '@/components/common/Disclosure.vue'
import Select from '@/components/common/Select.vue'
import SettingsSegmented from '@/components/common/settings/SettingsSegmented.vue'
import CCTestReport from './CCTestReport.vue'
import { useCCTest } from './useCCTest'
import { isPersonalKeyAvailable, usePersonalKeys } from './usePersonalKeys'
import KeyModelPicker from './KeyModelPicker.vue'

// CCTestPanel.vue collects independent vendor authorization and paid-test consent.
// The confirmation dialog names the destination, model, quota charge, and optional
// audit work before admission. Temporary keys belong to this panel only; the
// parent remounts it across account and route changes, and its composable clears
// credentials when disconnected or unmounted.
//
// Personal selections use account-scoped metadata and submit only a Key ID. The
// server resolves both the stored credential and configured site destination,
// while manual targets keep separate URL and secret drafts. Source, selection,
// destination, credential, model, and audit edits revoke the current confirmation
// before another submission can consume vendor quota under changed terms.
// Target selection precedes independent vendor authorization. Recovery and technical
// details remain available in disclosures without obscuring the paid submission path.

// Form state and confirmation belong to the same mounted account scope.
const { t } = useI18n()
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
const {
  serviceKey,
  targetKey,
  targetURL,
  keySource,
  model,
  tokenAudit,
  taskID,
  report,
  submitting,
  reading,
  polling,
  uncertain,
  error,
  active,
  locked,
  submit,
  recover,
  stopLocal,
  disconnect,
} = useCCTest(() => auth.token, personalKeyID)
const confirmOpen = ref(false)
const consent = ref(false)
const recoveryID = ref('')
// Recovery stays optional until a submission outcome requires the user to inspect the vendor's existing task history.
const recoveryOpen = ref(false)
const reportPanel = ref<InstanceType<typeof CCTestReport> | null>(null)
const testedTarget = ref({ model: '', url: '' })
const needsLeaveConfirmation = computed(() => submitting.value || active.value || uncertain.value)
// siteURL follows server-configured public addresses only; a blank advertised API
// base uses the configured site URL, matching embedded gateway deployments.
const siteURL = computed(
  () => app.apiBaseUrl.trim() || app.cachedPublicSettings?.frontend_url?.trim() || '',
)
const effectiveURL = computed(() =>
  keySource.value === 'personal' ? siteURL.value : targetURL.value.trim(),
)
const sourceOptions = computed(() => [
  { value: 'personal' as const, label: t('quality.cctest.personalSource') },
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
const valid = computed(() => {
  try {
    const target = new URL(effectiveURL.value)
    const keyReady =
      keySource.value === 'personal'
        ? !!personalKey.value &&
          isPersonalKeyAvailable(personalKey.value) &&
          !keysLoading.value &&
          !keysFailed.value
        : !!targetKey.value.trim()
    return (
      auth.isAuthenticated &&
      !!serviceKey.value.trim() &&
      keyReady &&
      !!model.value.trim() &&
      target.protocol === 'https:' &&
      !!target.hostname &&
      !target.username &&
      !target.password &&
      !target.search &&
      !target.hash
    )
  } catch {
    return false
  }
})
const errorKey = computed(() => `quality.cctest.errors.${error.value}`)
// submissionHint identifies the next required input while admission retains its own checks.
// An uncertain submission takes precedence over new configuration, directing users
// toward the existing task instead of encouraging a duplicate paid request.
const submissionHint = computed(() => {
  if (uncertain.value) return t('quality.cctest.errors.CCTEST_SUBMISSION_UNKNOWN')
  if (locked.value)
    return t(submitting.value ? 'quality.cctest.submitting' : 'quality.cctest.remoteContinues')
  if (keySource.value === 'personal') {
    if (keysLoading.value) return t('quality.cctest.loadingKeys')
    if (keysFailed.value) return t('quality.cctest.keysFailed')
    if (!personalKey.value || !isPersonalKeyAvailable(personalKey.value))
      return t('quality.workflow.chooseKey')
  } else if (!targetKey.value.trim()) return t('quality.workflow.enterKey')
  if (!model.value.trim()) return t('quality.workflow.enterModel')
  if (!serviceKey.value.trim()) return t('quality.workflow.enterServiceKey')
  if (!valid.value) return t('quality.workflow.enterURL')
  return t('quality.workflow.ready')
})

// openConfirmation presents current destination and costs before any paid request.
function openConfirmation() {
  if (!valid.value || locked.value || uncertain.value) return
  consent.value = false
  confirmOpen.value = true
}

// closeConfirmation dismisses the dialog and requires fresh consent next time.
function closeConfirmation() {
  confirmOpen.value = false
  consent.value = false
}

// confirmSubmission consumes one confirmation before starting the single submission.
// Synchronous dialog dismissal and the composable's busy state block repeated
// clicks; changes to any credential, model, or audit option revoke consent.
async function confirmSubmission() {
  if (!confirmOpen.value || !consent.value || !valid.value || locked.value) return
  closeConfirmation()
  testedTarget.value = { model: model.value.trim(), url: effectiveURL.value }
  await submit()
}

// recoverTask uses a known task identifier without admitting another paid check.
function recoverTask() {
  recover(recoveryID.value)
}

// resumeTask restarts progress reads for the currently displayed task identifier.
function resumeTask() {
  recover(taskID.value)
}

// clearAuthorization removes this panel's credentials and closes confirmation and recovery.
// Disconnecting also clears the recovery draft, so reopening the form starts with
// an empty task identifier and requires new vendor authorization before lookup.
function clearAuthorization() {
  closeConfirmation()
  recoveryID.value = ''
  recoveryOpen.value = false
  disconnect()
  testedTarget.value = { model: '', url: '' }
}

// Vendor history must be checked before another paid submission follows an uncertain
// attempt. This acknowledgement clears uncertainty but never submits a request itself.
function acknowledgeHistory() {
  uncertain.value = false
  error.value = ''
}

// Editing any charge-relevant field closes confirmation before the new values
// can be submitted under consent given for a different destination or option.
watch(
  [serviceKey, targetKey, effectiveURL, keySource, personalKeyID, model, tokenAudit],
  closeConfirmation,
  { flush: 'sync' },
)
watch(keySource, () => {
  targetKey.value = ''
})
watch(uncertain, () => {
  if (uncertain.value) recoveryOpen.value = true
})
// Terminal reports receive focus after rendering. Progress polls leave focus on
// the user's current control and never move it for intermediate vendor updates.
watch(
  () => report.value?.status,
  async (status) => {
    if (status !== 'done' && status !== 'error') return
    await nextTick()
    reportPanel.value?.focusResult()
  },
)
onMounted(() => void app.fetchPublicSettings())
defineExpose({ needsLeaveConfirmation, taskID, leave: clearAuthorization })
</script>

<template>
  <section class="mx-auto w-full max-w-7xl space-y-4" aria-labelledby="cctest-title">
    <div class="space-y-2">
      <h2 id="cctest-title" class="text-lg font-semibold">{{ t('quality.cctest.title') }}</h2>
      <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
        t('quality.cctest.description')
      }}</p>
    </div>
    <div v-if="!auth.isAuthenticated" class="card space-y-3 p-5">
      <p class="text-sm">{{ t('quality.cctest.loginRequired') }}</p>
      <RouterLink class="btn btn-primary" to="/login">{{ t('quality.cctest.login') }}</RouterLink>
    </div>
    <template v-else>
      <form
        class="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,0.72fr)]"
        autocomplete="off"
        @submit.prevent="openConfirmation"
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
            :disabled="locked"
          />
          <div v-if="keySource === 'personal'" class="space-y-2">
            <label for="cctest-personal-key" class="block text-sm">{{
              t('quality.cctest.personalKey')
            }}</label>
            <Select
              id="cctest-personal-key"
              v-model="personalKeyID"
              :options="keyOptions"
              :aria-label="t('quality.cctest.personalKey')"
              :placeholder="t('quality.cctest.chooseKey')"
              :disabled="locked || keysLoading || keysFailed"
              searchable
            />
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
                :disabled="locked || keysLoading"
                @click="reloadKeys"
                >{{ t('quality.cctest.refreshKeys') }}</button
              >
              <RouterLink class="text-link inline-flex min-h-11 items-center text-sm" to="/keys">{{
                t('quality.cctest.manageKeys')
              }}</RouterLink>
            </div>
            <p v-if="!effectiveURL" role="alert" class="text-sm text-red-600 dark:text-red-400">{{
              t('quality.cctest.errors.CCTEST_SITE_URL_UNAVAILABLE')
            }}</p>
          </div>
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <label class="min-w-0 space-y-2"
              ><span class="text-sm">{{ t('quality.cctest.targetURL') }}</span>
              <input
                v-if="keySource === 'manual'"
                v-model="targetURL"
                name="cctest-target-url"
                type="url"
                class="input w-full"
                placeholder="https://your-relay.example"
                maxlength="2048"
                :disabled="locked"
                required
              />
              <input
                v-else
                :value="effectiveURL"
                name="cctest-site-url"
                type="url"
                class="input w-full"
                readonly
                required
              />
            </label>
            <KeyModelPicker
              id="cctest-model"
              v-model="model"
              name="cctest-model"
              :personal="keySource === 'personal'"
              :key-id="personalKeyID"
              :owner-id="auth.user?.id"
              :disabled="locked"
              :label="t('quality.cctest.model')"
            />
          </div>
          <label v-if="keySource === 'manual'" class="block space-y-2"
            ><span class="text-sm">{{ t('quality.cctest.targetKey') }}</span>
            <input
              v-model="targetKey"
              name="cctest-target-key"
              type="password"
              class="input w-full"
              autocomplete="new-password"
              maxlength="4096"
              spellcheck="false"
              :disabled="locked"
              required
            />
          </label>
          <div class="space-y-4 border-t border-gray-200 pt-4 dark:border-dark-600">
            <h3 class="flex items-center gap-2 font-semibold">
              <span
                class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-gray-100 text-sm dark:bg-dark-600"
                >2</span
              >
              {{ t('quality.workflow.authorization') }}
            </h3>
            <label class="block space-y-2">
              <span class="text-sm font-medium">{{ t('quality.cctest.serviceKey') }}</span>
              <input
                v-model="serviceKey"
                name="cctest-service-key"
                type="password"
                class="input w-full"
                autocomplete="new-password"
                maxlength="4096"
                spellcheck="false"
                :disabled="locked"
                required
              />
            </label>
            <p class="text-sm leading-6 text-gray-500 dark:text-dark-300"
              >{{ t('quality.cctest.separateAuth') }}
              <a
                href="https://cctest.ai/en/docs"
                target="_blank"
                rel="noopener noreferrer"
                class="text-link"
                >{{ t('quality.cctest.docs') }}</a
              ></p
            >
            <Disclosure
              summary-class="inline-flex min-h-11 items-center gap-2 text-left text-sm font-medium"
            >
              <template #summary>{{ t('quality.workflow.audit') }}</template>
              <label class="flex min-h-11 cursor-pointer items-start gap-3 pt-3 text-sm leading-6">
                <input v-model="tokenAudit" type="checkbox" class="mt-1" :disabled="locked" />
                <span>{{ t('quality.cctest.auditOption') }}</span>
              </label>
            </Disclosure>
          </div>
        </div>
        <aside
          class="card min-w-0 space-y-4 self-start p-4 sm:p-6 xl:sticky xl:top-20"
          :aria-label="t('quality.workflow.summary')"
        >
          <h3 class="flex items-center gap-2 font-semibold">
            <span
              class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-gray-200 text-sm dark:bg-dark-600"
              >3</span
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
              ><dt class="text-gray-500 dark:text-dark-300">{{ t('quality.cctest.model') }}</dt
              ><dd class="break-all font-mono">{{
                model || t('quality.workflow.notSelected')
              }}</dd></div
            >
            <div class="space-y-1"
              ><dt class="text-gray-500 dark:text-dark-300">{{ t('quality.cctest.targetURL') }}</dt
              ><dd class="break-all">{{
                effectiveURL || t('quality.workflow.notSelected')
              }}</dd></div
            >
          </dl>
          <p class="text-sm font-medium">{{ t('quality.workflow.vendorCost') }}</p>
          <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
            t('quality.workflow.unknownTotal')
          }}</p>
          <p
            v-if="keySource === 'personal'"
            class="text-sm leading-6 text-gray-500 dark:text-dark-300"
            >{{ t('quality.workflow.siteBilling') }}</p
          >
          <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
            t('quality.workflow.vendorPrivacy')
          }}</p>
          <p v-if="tokenAudit" class="text-sm leading-6 text-amber-700 dark:text-amber-400">{{
            t('quality.cctest.auditOption')
          }}</p>
          <div class="flex flex-col gap-2">
            <button
              type="submit"
              class="btn btn-primary min-h-11 w-full"
              :disabled="!valid || locked || uncertain"
              aria-describedby="cctest-submission-hint"
              >{{
                submitting ? t('quality.cctest.submitting') : t('quality.cctest.review')
              }}</button
            >
            <button
              type="button"
              class="btn btn-secondary min-h-11 w-full"
              :disabled="submitting || active || uncertain"
              @click="clearAuthorization"
              >{{ t('quality.cctest.disconnect') }}</button
            >
          </div>
          <p
            id="cctest-submission-hint"
            role="status"
            class="text-sm leading-6 text-gray-500 dark:text-dark-300"
            >{{ submissionHint }}</p
          >
          <p class="text-xs leading-5 text-gray-500">{{ t('quality.cctest.remoteContinues') }}</p>
          <div v-if="error" role="alert" class="space-y-3 text-sm text-red-600 dark:text-red-400">
            <p>{{ t(errorKey) }}</p>
            <button
              v-if="uncertain"
              type="button"
              class="btn btn-secondary"
              @click="acknowledgeHistory"
              >{{ t('quality.cctest.historyChecked') }}</button
            >
          </div>
          <section
            v-if="taskID"
            class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600"
            aria-live="polite"
          >
            <h3 class="text-sm font-semibold">{{ t('quality.cctest.taskID') }}</h3>
            <p class="select-all break-all font-mono text-sm">{{ taskID }}</p>
            <p role="status" class="text-sm font-medium">
              {{ t(`quality.cctest.statuses.${report?.status ?? 'pending'}`) }}
              <span v-if="report"> · {{ Math.round(report.progress * 100) }}%</span>
            </p>
            <p class="text-sm leading-6 text-gray-500 dark:text-dark-300">{{
              t('quality.cctest.outputNotice')
            }}</p>
            <p class="text-xs leading-5 text-gray-500">{{ t('quality.cctest.keepTask') }}</p>
            <template v-if="active">
              <progress
                class="w-full"
                :value="report?.progress ?? 0"
                :max="1"
                :aria-label="t('quality.cctest.progress')"
              />
              <p class="text-sm text-gray-500">{{
                polling ? t('quality.cctest.polling') : t('quality.cctest.paused')
              }}</p>
              <p
                v-if="report?.stepName"
                class="break-words text-sm text-gray-500 dark:text-dark-300"
                >{{ report.step }} · {{ report.stepName }}</p
              >
              <button
                v-if="polling"
                type="button"
                class="btn btn-secondary min-h-11"
                @click="stopLocal"
                >{{ t('quality.cctest.pause') }}</button
              >
              <button
                v-else
                type="button"
                class="btn btn-secondary min-h-11"
                :disabled="reading"
                @click="resumeTask"
                >{{ t('quality.cctest.resume') }}</button
              >
            </template>
          </section>
        </aside>
      </form>
      <CCTestReport
        v-if="report && !active"
        ref="reportPanel"
        :report="report"
        :target-model="testedTarget.model"
        :target-url="testedTarget.url"
      />
      <Disclosure
        v-model:open="recoveryOpen"
        class="card p-4 sm:p-6"
        summary-class="inline-flex min-h-11 items-center gap-2 text-left text-sm font-medium"
      >
        <template #summary>{{ t('quality.cctest.recoverTitle') }}</template>
        <form class="space-y-3 pt-4" @submit.prevent="recoverTask">
          <p class="text-xs leading-5 text-gray-500">{{ t('quality.cctest.recoverNotice') }}</p>
          <label class="block space-y-2"
            ><span class="text-sm">{{ t('quality.cctest.taskID') }}</span>
            <input
              v-model="recoveryID"
              name="cctest-recovery-id"
              class="input w-full"
              maxlength="128"
              pattern="[A-Za-z0-9_-]+"
              :disabled="submitting || active"
              required
            />
          </label>
          <button
            type="submit"
            class="btn btn-secondary min-h-11 w-full sm:w-auto"
            :disabled="!serviceKey.trim() || !recoveryID.trim() || submitting || active"
            >{{ t('quality.cctest.recover') }}</button
          >
        </form>
      </Disclosure>
    </template>
    <Disclosure
      class="card p-4 sm:p-6"
      summary-class="inline-flex min-h-11 items-center gap-2 text-left text-sm font-medium"
    >
      <template #summary>{{ t('quality.workflow.details') }}</template>
      <div class="space-y-3 pt-4 text-sm leading-6 text-gray-500 dark:text-dark-300">
        <p>{{ t('quality.cctest.privacy') }}</p>
        <p>{{ t('quality.cctest.personalNotice') }}</p>
        <p>{{ t('quality.cctest.costNotice') }}</p>
        <p>{{ t('quality.cctest.balanceNotice') }}</p>
      </div>
    </Disclosure>
    <BaseDialog
      :show="confirmOpen"
      :title="t('quality.cctest.confirmTitle')"
      trap-focus
      @close="closeConfirmation"
    >
      <div class="space-y-4 text-sm leading-6">
        <p class="break-all">{{ t('quality.cctest.targetURL') }}：{{ effectiveURL }}</p>
        <p v-if="keySource === 'personal'" class="break-words">{{
          t('quality.cctest.selectedKey', { name: personalKey?.name ?? '' })
        }}</p>
        <p class="break-words">{{ t('quality.cctest.model') }}：{{ model.trim() }}</p>
        <p>{{ t('quality.cctest.confirmCost') }}</p>
        <p v-if="keySource === 'personal'">{{ t('quality.cctest.personalBilling') }}</p>
        <p v-if="tokenAudit">{{ t('quality.cctest.auditOption') }}</p>
        <p>{{ t('quality.cctest.balanceNotice') }}</p>
        <label class="flex min-h-11 cursor-pointer items-start gap-3"
          ><input v-model="consent" type="checkbox" class="mt-1" /><span>{{
            t('quality.cctest.consent')
          }}</span></label
        >
      </div>
      <template #footer>
        <button type="button" class="btn btn-secondary min-h-11" @click="closeConfirmation">{{
          t('quality.cctest.back')
        }}</button>
        <button
          type="button"
          class="btn btn-primary min-h-11"
          :disabled="!consent || submitting"
          @click="confirmSubmission"
          >{{ t('quality.cctest.confirmSubmit') }}</button
        >
      </template>
    </BaseDialog>
  </section>
</template>
