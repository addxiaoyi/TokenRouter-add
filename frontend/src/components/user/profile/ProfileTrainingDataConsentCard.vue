<template>
  <div class="card">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-medium text-gray-900 dark:text-white">
        {{ t('profile.trainingDataConsent.title') }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('profile.trainingDataConsent.description') }}
      </p>
    </div>
    <div class="px-6 py-5">
      <!-- Consent toggle with the current collection state as its label. -->
      <div class="flex items-center justify-between gap-3">
        <span class="text-sm font-medium text-gray-700 dark:text-dark-200">{{
          consentEnabled
            ? t('profile.trainingDataConsent.enabled')
            : t('profile.trainingDataConsent.disabled')
        }}</span>
        <label class="relative inline-flex items-center cursor-pointer">
          <Toggle
            v-model="consentEnabled"
            :aria-label="t('profile.trainingDataConsent.title')"
            :disabled="saving"
            variant="flush"
            off-tone="soft"
            @update:model-value="handleToggle"
          />
        </label>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { userAPI } from '@/api'
import { extractApiErrorMessage } from '@/utils/apiError'
import Toggle from '@/components/common/Toggle.vue'

// ProfileTrainingDataConsentCard.vue edits the training-data collection consent
// switch on the profile page, showing whether de-identified model request and
// response data may be collected for model training. Consent defaults to on,
// so this card is deliberately not gated by any public setting: the opt-out
// must stay reachable whenever a signed-in user opens the profile page.
//
// The persisted flag is mirrored into a local draft so toggling updates the
// switch optimistically before the profile request settles. A successful save
// publishes the returned profile and adopts its flag as authoritative, while
// a failed save rolls the switch back to the previous value and reports the
// API error, keeping the displayed state aligned with what the server holds.

// The parent supplies the persisted consent flag; later profile updates flow
// back in through the watcher below.
const props = defineProps<{
  enabled: boolean // Persisted training-data consent flag.
}>()

// Auth state receives the refreshed profile while app notifications report
// request outcomes.
const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()

// consentEnabled mirrors the persisted flag for the optimistic switch;
// saving blocks further toggles while a save is in flight so a rollback
// cannot race a second change.
const consentEnabled = ref(props.enabled)
const saving = ref(false)

watch(
  () => props.enabled,
  (val) => {
    consentEnabled.value = val
  },
)

// handleToggle saves the consent value requested through the switch and
// publishes the returned profile to auth state. The switch has already moved
// optimistically when this runs, so the handler disables further toggles
// until the request settles and a rollback cannot race a second change. On
// success the server-reported flag replaces the local draft as the
// authoritative state, falling back to the requested value when the response
// omits it. On failure the API error is reported and the switch reverses to
// the previous value, so the page never claims consent changed when the
// server still holds the old setting.
const handleToggle = async (value: boolean) => {
  saving.value = true
  try {
    const updated = await userAPI.updateProfile({ training_data_consent: value })
    authStore.user = updated
    consentEnabled.value = updated.training_data_consent ?? value
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
    consentEnabled.value = !value
  } finally {
    saving.value = false
  }
}
</script>
