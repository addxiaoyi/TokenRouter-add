<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores'
import BaseDialog from '@/components/common/BaseDialog.vue'
import CCTestReport from './CCTestReport.vue'
import { useCCTest } from './useCCTest'

// CCTestPanel.vue collects independent vendor authorization and paid-test consent.
// The confirmation dialog names the destination, model, quota charge, and optional
// audit work before admission. Temporary keys belong to this panel only; the
// parent remounts it across account and route changes, and its composable clears
// credentials when disconnected or unmounted.

// Form state and confirmation belong to the same mounted account scope.
const { t } = useI18n()
const auth = useAuthStore()
const {
  serviceKey,
  targetKey,
  targetURL,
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
} = useCCTest(() => auth.token)
const confirmOpen = ref(false)
const consent = ref(false)
const recoveryID = ref('')
const valid = computed(() => {
  try {
    const target = new URL(targetURL.value.trim())
    return (
      auth.isAuthenticated &&
      !!serviceKey.value.trim() &&
      !!targetKey.value.trim() &&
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

// clearAuthorization removes this panel's credentials and dismisses pending confirmation.
function clearAuthorization() {
  closeConfirmation()
  recoveryID.value = ''
  disconnect()
}

// Vendor history must be checked before another paid submission follows an uncertain
// attempt. This acknowledgement clears uncertainty but never submits a request itself.
function acknowledgeHistory() {
  uncertain.value = false
  error.value = ''
}

// Editing any charge-relevant field closes confirmation before the new values
// can be submitted under consent given for a different destination or option.
watch([serviceKey, targetKey, targetURL, model, tokenAudit], closeConfirmation, { flush: 'sync' })
</script>

<template>
  <section class="space-y-4" aria-labelledby="cctest-title">
    <div class="card space-y-3 p-5">
      <h2 id="cctest-title" class="font-semibold">{{ t('quality.cctest.title') }}</h2>
      <p class="text-sm leading-6 text-gray-500">{{ t('quality.cctest.description') }}</p>
      <p class="text-sm leading-6 text-gray-500">{{ t('quality.cctest.privacy') }}</p>
      <p class="text-sm leading-6 text-gray-500">{{ t('quality.cctest.costNotice') }}</p>
      <a
        href="https://cctest.ai/en/docs"
        target="_blank"
        rel="noopener noreferrer"
        class="text-link text-sm"
        >{{ t('quality.cctest.docs') }}</a
      >
    </div>
    <div v-if="!auth.isAuthenticated" class="card space-y-3 p-5">
      <p class="text-sm">{{ t('quality.cctest.loginRequired') }}</p>
      <RouterLink class="btn btn-primary" to="/login">{{ t('quality.cctest.login') }}</RouterLink>
    </div>
    <template v-else>
      <form class="card space-y-4 p-5" autocomplete="off" @submit.prevent="openConfirmation">
        <label class="block space-y-2"
          ><span class="text-sm">{{ t('quality.cctest.serviceKey') }}</span>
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
        <p class="text-xs leading-5 text-gray-500">{{ t('quality.cctest.separateAuth') }}</p>
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <label class="min-w-0 space-y-2"
            ><span class="text-sm">{{ t('quality.cctest.targetURL') }}</span>
            <input
              v-model="targetURL"
              name="cctest-target-url"
              type="url"
              class="input w-full"
              placeholder="https://your-relay.example"
              maxlength="2048"
              :disabled="locked"
              required
            />
          </label>
          <label class="min-w-0 space-y-2"
            ><span class="text-sm">{{ t('quality.cctest.model') }}</span>
            <input
              v-model="model"
              name="cctest-model"
              class="input w-full"
              maxlength="200"
              :disabled="locked"
              required
            />
          </label>
        </div>
        <label class="block space-y-2"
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
        <label class="flex items-start gap-3 text-sm leading-6"
          ><input v-model="tokenAudit" type="checkbox" class="mt-1" :disabled="locked" /><span>{{
            t('quality.cctest.auditOption')
          }}</span></label
        >
        <div class="flex flex-wrap gap-2">
          <button type="submit" class="btn btn-primary" :disabled="!valid || locked || uncertain">{{
            submitting ? t('quality.cctest.submitting') : t('quality.cctest.review')
          }}</button>
          <button type="button" class="btn btn-secondary" @click="clearAuthorization">{{
            t('quality.cctest.disconnect')
          }}</button>
        </div>
        <p class="text-xs leading-5 text-gray-500">{{ t('quality.cctest.remoteContinues') }}</p>
      </form>
      <div
        v-if="error"
        role="alert"
        class="card space-y-3 p-5 text-sm text-red-600 dark:text-red-400"
      >
        <p>{{ t(errorKey) }}</p>
        <button
          v-if="uncertain"
          type="button"
          class="btn btn-secondary"
          @click="acknowledgeHistory"
          >{{ t('quality.cctest.historyChecked') }}</button
        >
      </div>
      <section v-if="taskID" class="card space-y-3 p-5" aria-live="polite">
        <h3 class="text-sm font-semibold">{{ t('quality.cctest.taskID') }}</h3>
        <p class="select-all break-all font-mono text-sm">{{ taskID }}</p>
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
          <p v-if="report?.stepName" class="text-xs text-gray-500"
            >{{ report.step }} · {{ report.stepName }}</p
          >
          <button v-if="polling" type="button" class="btn btn-secondary" @click="stopLocal">{{
            t('quality.cctest.pause')
          }}</button>
          <button
            v-else
            type="button"
            class="btn btn-secondary"
            :disabled="reading"
            @click="resumeTask"
            >{{ t('quality.cctest.resume') }}</button
          >
        </template>
      </section>
      <CCTestReport v-if="report" :report="report" />
      <form class="card space-y-3 p-5" @submit.prevent="recoverTask">
        <h3 class="text-sm font-semibold">{{ t('quality.cctest.recoverTitle') }}</h3>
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
          class="btn btn-secondary"
          :disabled="!serviceKey.trim() || !recoveryID.trim() || submitting || active"
          >{{ t('quality.cctest.recover') }}</button
        >
      </form>
    </template>
    <BaseDialog
      :show="confirmOpen"
      :title="t('quality.cctest.confirmTitle')"
      trap-focus
      @close="closeConfirmation"
    >
      <div class="space-y-4 text-sm leading-6">
        <p class="break-all">{{ t('quality.cctest.targetURL') }}：{{ targetURL.trim() }}</p>
        <p class="break-words">{{ t('quality.cctest.model') }}：{{ model.trim() }}</p>
        <p>{{ t('quality.cctest.confirmCost') }}</p>
        <p v-if="tokenAudit">{{ t('quality.cctest.auditOption') }}</p>
        <p>{{ t('quality.cctest.balanceNotice') }}</p>
        <label class="flex items-start gap-3"
          ><input v-model="consent" type="checkbox" class="mt-1" /><span>{{
            t('quality.cctest.consent')
          }}</span></label
        >
      </div>
      <template #footer>
        <button type="button" class="btn btn-secondary" @click="closeConfirmation">{{
          t('quality.cctest.back')
        }}</button>
        <button
          type="button"
          class="btn btn-primary"
          :disabled="!consent || submitting"
          @click="confirmSubmission"
          >{{ t('quality.cctest.confirmSubmit') }}</button
        >
      </template>
    </BaseDialog>
  </section>
</template>
