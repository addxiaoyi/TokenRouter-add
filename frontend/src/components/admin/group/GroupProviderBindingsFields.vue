<template>
  <div
    data-group-field="provider-bindings"
    class="space-y-3 rounded-surface border border-gray-200 bg-gray-50/50 p-4 dark:border-dark-600 dark:bg-dark-800/40"
  >
    <div>
      <h5 class="text-sm font-medium text-primary-900 dark:text-dark-50">
        {{ t('admin.groups.routingOnly.bindingsTitle') }}
      </h5>
      <p class="input-hint">{{ t('admin.groups.routingOnly.bindingsHint') }}</p>
      <p v-if="disabled" class="input-hint">{{ t('admin.groups.routingOnly.keptWhenOff') }}</p>
    </div>

    <p v-if="loading" class="text-sm text-gray-500 dark:text-dark-300">
      {{ t('admin.groups.routingOnly.bindingsLoading') }}
    </p>
    <div v-else-if="loadError" class="flex flex-wrap items-center gap-3">
      <p class="text-sm text-red-600 dark:text-red-400" role="alert">{{ loadError }}</p>
      <button type="button" class="btn btn-secondary" @click="emit('retry')">
        {{ t('common.retry') }}
      </button>
    </div>
    <p v-else-if="bindings !== null && bindings.length === 0" class="input-hint">
      {{ t('admin.groups.routingOnly.bindingsEmpty') }}
    </p>
    <template v-else-if="bindings !== null">
      <p
        v-if="showErrors && unset.length > 0"
        class="rounded-control bg-amber-50 px-3 py-2 text-sm text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
        role="alert"
      >
        {{
          t('admin.groups.routingOnly.unsetBlocker', {
            names: unset.map((binding) => binding.provider_name).join(', '),
          })
        }}
      </p>
      <div
        v-for="binding in bindings"
        :key="binding.provider_id"
        class="grid items-center gap-3 rounded-surface border p-3 md:grid-cols-2"
        :class="
          binding.billing_group_id == null
            ? 'border-amber-300 bg-amber-50/60 dark:border-amber-500/40 dark:bg-amber-950/20'
            : 'border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800'
        "
      >
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <span class="min-w-0 break-all text-sm font-medium text-primary-900 dark:text-dark-50">
              {{ binding.provider_name }}
            </span>
            <span
              v-if="binding.billing_group_id == null"
              class="inline-flex rounded-compact bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
            >
              {{ t('admin.groups.routingOnly.unset') }}
            </span>
          </div>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-300">
            {{ binding.platform }} · {{ statusLabel(binding.status) }}
          </p>
        </div>
        <div>
          <label :for="`${idPrefix}-binding-${binding.provider_id}`" class="input-label">
            {{ t('admin.groups.routingOnly.billingGroup') }}
          </label>
          <Select
            :id="`${idPrefix}-binding-${binding.provider_id}`"
            :aria-label="
              t('admin.groups.routingOnly.billingGroupFor', { name: binding.provider_name })
            "
            :model-value="binding.billing_group_id"
            :options="options"
            :placeholder="t('admin.groups.routingOnly.selectBillingGroup')"
            :disabled="disabled"
            :error="binding.billing_group_id == null"
            searchable
            @update:model-value="emit('updateBinding', binding.provider_id, toGroupId($event))"
          />
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProviderBinding } from '@/api/groups.types'
import Select from '@/components/common/Select.vue'
import { unsetProviderBindings } from './groupProviderBindings'
import type { GroupSettingsOption } from './groupSettingsTypes'

// GroupProviderBindingsFields.vue renders one billing-group picker per
// provider attached to the edited group. The parent modal owns loading and
// saving; this component only displays binding state and forwards picker
// changes, so unset rows stay highlighted until every provider designates
// the group whose rate its landed requests will bill at.

// props supplies the parent-owned binding rows, candidate billing groups,
// and load state. A null bindings list means loading has not finished or
// failed, which the parent treats as blocking a routing-only save.
const props = withDefaults(
  defineProps<{
    idPrefix: string // field identifier namespace
    bindings: ProviderBinding[] | null // binding rows, or null before load
    options: GroupSettingsOption[] // candidate billing-group choices
    loading?: boolean // binding list loading flag
    loadError?: string | null // binding list load failure message
    disabled?: boolean // picker interaction disabled flag
    showErrors?: boolean // blocked-save error banner visibility
  }>(),
  { loading: false, loadError: null, disabled: false, showErrors: false },
)

// emit forwards picker changes and load retries to the modal that owns the
// binding state and its save sequencing.
const emit = defineEmits<{
  updateBinding: [
    providerId: number, // provider whose designation changed
    billingGroupId: number | null, // newly designated billing group
  ] // binding designation change
  retry: [] // reload the binding list
}>()

// t and te resolve labels, with te guarding provider status translations.
const { t, te } = useI18n()

// unset lists bindings still missing a billing group for the error banner.
const unset = computed(() => unsetProviderBindings(props.bindings ?? []))

// statusLabel localizes known provider statuses and keeps unknown values
// readable instead of showing a raw translation key.
function statusLabel(status: string): string {
  const key = `admin.providers.status.${status}`
  return te(key) ? t(key) : status
}

// toGroupId converts a Select value into a billing group identifier,
// mapping cleared or non-numeric values back to the unset null state.
function toGroupId(value: string | number | boolean | null): number | null {
  const id = Number(value)
  return id > 0 ? id : null
}
</script>
