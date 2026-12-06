<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import { personalKeyModels, type PersonalKeyModel } from '@/api/modelQuality'

// KeyModelPicker.vue selects exact gateway request IDs for one personal Key or
// accepts a manual external model ID. Display names help scanning while the
// complete request ID remains visible, including composite routing prefixes.
// Catalogues contain configured permissions rather than upstream availability.
//
// Account, source and Key changes revoke the preceding request generation before
// clearing selection. Aborting transport alone cannot reject an already queued
// completion, so publication also checks its generation. Manual fallback remains
// explicit after empty or failed discovery. It performs no external discovery
// and stores neither a credential nor a model choice outside this component.

// Props scopes discovery to the current account and controls its exact model field.
const props = defineProps<{
  modelValue: string // Selected full request ID.
  personal: boolean // Enables owned-Key catalogue discovery.
  keyId: number | null // Current personal Key ID.
  ownerId?: number // Authenticated account identity.
  disabled: boolean // Locks configuration during work.
  id: string // Visible control label target.
  name?: string // Manual input form name.
  label: string // Persistent visible field label.
}>()
const emit = defineEmits<{
  'update:modelValue': [value: string] // Complete request ID only.
}>()

// Selector state belongs to this mounted account and latest catalogue request generation.
const { t } = useI18n()
const entries = ref<PersonalKeyModel[]>([])
const loading = ref(false)
const failed = ref(false)
const manual = ref(false)
let generation = 0
let controller: AbortController | undefined
const options = computed(() =>
  entries.value.map((entry) => ({
    value: entry.id,
    label: `${entry.display_name} · ${entry.id}`,
    displayName: entry.display_name,
  })),
)
const selected = computed(() => entries.value.find((entry) => entry.id === props.modelValue))

// reload replaces the current catalogue after revoking the previous request.
// Refresh keeps a selected ID only while it remains in the new catalogue or
// manual mode is active. Account and Key watchers clear selection separately.
async function reload() {
  const current = ++generation
  controller?.abort()
  controller = new AbortController()
  const signal = controller.signal
  entries.value = []
  failed.value = false
  loading.value = false
  if (!props.personal || !props.ownerId || !props.keyId) return
  const keyID = props.keyId
  loading.value = true
  try {
    const models = await personalKeyModels(keyID, signal)
    if (current !== generation) return
    entries.value = models
    if (!manual.value && !models.some((entry) => entry.id === props.modelValue))
      emit('update:modelValue', '')
  } catch {
    if (current === generation && !signal.aborted) failed.value = true
  } finally {
    if (current === generation) loading.value = false
  }
}

// choose publishes a literal catalogue value and keeps nullable clearing explicit.
function choose(value: string | number | boolean | null | undefined) {
  emit('update:modelValue', typeof value === 'string' ? value : '')
}

// enterModel publishes manual text without adding any display or search prefix.
function enterModel(event: Event) {
  emit('update:modelValue', (event.target as HTMLInputElement).value)
}

// toggleManual clears the previous field before switching its selection contract.
function toggleManual() {
  manual.value = !manual.value
  emit('update:modelValue', '')
}

// Identity changes clear model selection before starting discovery. Late replies
// from the former Key are rejected even when transport cancellation arrives later.
watch(
  () => [props.personal, props.keyId, props.ownerId],
  () => {
    manual.value = false
    emit('update:modelValue', '')
    void reload()
  },
  { immediate: true, flush: 'sync' },
)
onBeforeUnmount(() => {
  generation++
  controller?.abort()
})
</script>

<template>
  <div class="min-w-0 space-y-2">
    <label :for="id" class="block text-sm font-medium">{{ label }}</label>
    <input
      v-if="!personal || manual"
      :id="id"
      :name="name"
      :value="modelValue"
      class="input w-full text-base sm:text-sm"
      :placeholder="t('quality.workflow.modelPlaceholder')"
      :aria-describedby="`${id}-help`"
      autocapitalize="off"
      spellcheck="false"
      maxlength="200"
      :disabled="disabled"
      required
      @input="enterModel"
    />
    <Select
      v-else
      :id="id"
      :model-value="modelValue"
      :options="options"
      :aria-label="label"
      :aria-describedby="`${id}-help`"
      :placeholder="t('quality.catalog.choose')"
      :search-placeholder="t('quality.catalog.search')"
      :disabled="disabled || loading || !keyId || failed || !entries.length"
      searchable
      @update:model-value="choose"
    >
      <template #option="{ option }">
        <div class="min-w-0 space-y-1 text-left">
          <p class="break-words font-medium">{{ option.displayName }}</p>
          <p class="break-all font-mono text-xs text-gray-500 dark:text-dark-300">{{
            option.value
          }}</p>
        </div>
      </template>
      <template #selected>{{ selected?.display_name || t('quality.catalog.choose') }}</template>
    </Select>
    <p
      v-if="personal && modelValue && !manual"
      class="select-all break-all font-mono text-xs text-gray-500 dark:text-dark-300"
      >{{ modelValue }}</p
    >
    <p
      :id="`${id}-help`"
      :role="failed ? 'alert' : 'status'"
      class="text-sm leading-6 text-gray-500 dark:text-dark-300"
    >
      {{
        !personal
          ? t('quality.workflow.modelHelp')
          : loading
            ? t('quality.catalog.loading')
            : failed
              ? t('quality.catalog.failed')
              : !keyId
                ? t('quality.workflow.chooseKey')
                : !entries.length
                  ? t('quality.catalog.empty')
                  : t('quality.catalog.available', { count: entries.length })
      }}
    </p>
    <div v-if="personal && keyId" class="flex flex-wrap gap-2">
      <button
        type="button"
        class="text-link min-h-11 text-sm"
        :disabled="disabled || loading"
        @click="reload"
        >{{ t('quality.catalog.refresh') }}</button
      >
      <button
        type="button"
        class="text-link min-h-11 text-sm"
        :disabled="disabled"
        @click="toggleManual"
        >{{ t(manual ? 'quality.catalog.useList' : 'quality.catalog.useManual') }}</button
      >
    </div>
  </div>
</template>
