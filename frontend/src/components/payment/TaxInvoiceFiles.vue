<template>
  <div class="flex min-w-0 flex-wrap items-center gap-2" :class="{ 'w-full': !compact }">
    <button
      type="button"
      class="btn btn-secondary gap-1.5 whitespace-nowrap max-lg:min-h-11"
      :class="compact ? 'btn-sm' : 'flex-1'"
      :aria-label="t('preview')"
      :disabled="busy || disabled"
      @click="previewOpen = true"
    >
      <Icon name="eye" size="sm" />
      {{ compact ? t('quickPreview') : t('preview') }}
    </button>
    <button
      type="button"
      data-testid="invoice-file"
      class="btn btn-primary gap-1.5 whitespace-nowrap max-lg:min-h-11"
      :class="compact ? 'btn-sm' : 'flex-1'"
      :aria-label="busy ? t('requestFile') : t('download')"
      :aria-busy="busy"
      :disabled="busy || disabled"
      @click="requestFile"
    >
      <Icon :name="busy ? 'loader' : 'download'" size="sm" />
      {{ compact ? 'PDF' : busy ? t('requestFile') : t('download') }}
    </button>
    <p
      v-if="failed"
      role="alert"
      class="w-full whitespace-normal text-sm text-red-600 dark:text-red-400"
      >{{ t('fileError') }}</p
    >
    <p
      v-if="downloadURL"
      role="status"
      class="w-full whitespace-normal text-sm text-gray-500 dark:text-dark-300"
    >
      <span v-if="!compact">{{ t('downloadHint') }}</span>
      <a
        ref="documentLink"
        :href="downloadURL"
        referrerpolicy="no-referrer"
        rel="noopener noreferrer"
        class="text-link"
        >{{ t('openPdf') }}</a
      >
    </p>
    <TaxInvoicePreview
      v-if="previewOpen"
      :order-id="orderId"
      :number="number"
      @close="previewOpen = false"
    />
  </div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { taxInvoicesAPI } from '@/api/taxInvoices'
import Icon from '@/components/icons/Icon.vue'
import TaxInvoicePreview from './TaxInvoicePreview.vue'
import en from '@/i18n/locales/en/taxInvoice'
import zh from '@/i18n/locales/zh/taxInvoice'

// TaxInvoiceFiles.vue shares issued-document actions between a list row and
// the detail dialog. Each mounted instance belongs to one payment and clears
// its temporary download address when the row or dialog leaves the screen.
const props = defineProps<{
  orderId: number // Owner's payment identifier.
  number: string // Confirmed invoice number.
  compact?: boolean // Short table labels.
  disabled?: boolean // Parent operation pending.
}>()
const { t } = useI18n({ useScope: 'local', messages: { en, 'zh-Hans': zh } })
const previewOpen = ref(false)
const busy = ref(false)
const failed = ref(false)
const controller = new AbortController()

// Keep a manual fallback for browsers that block the automatic click. Clear the
// address well before the provider's two-minute document link expires.
const FALLBACK_LINK_MS = 45_000
const downloadURL = ref('')
const documentLink = ref<HTMLAnchorElement | null>(null)
let linkTimer: ReturnType<typeof setTimeout> | undefined

// requestFile obtains a fresh link for every explicit PDF download.
async function requestFile() {
  if (busy.value || props.disabled) return
  busy.value = true
  failed.value = false
  clearTimeout(linkTimer)
  downloadURL.value = ''
  try {
    const reply = await taxInvoicesAPI.file(props.orderId, controller.signal)
    if (controller.signal.aborted) return
    downloadURL.value = reply.data.url
    await nextTick()
    if (controller.signal.aborted) return
    documentLink.value?.click()
    linkTimer = setTimeout(() => {
      downloadURL.value = ''
    }, FALLBACK_LINK_MS)
  } catch {
    failed.value = !controller.signal.aborted
  } finally {
    busy.value = false
  }
}

onBeforeUnmount(() => {
  controller.abort()
  clearTimeout(linkTimer)
})
</script>
