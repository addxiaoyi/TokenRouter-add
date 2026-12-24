<template>
  <BaseDialog
    show
    trap-focus
    width="extra-wide"
    :title="t('preview')"
    :subtitle="number"
    @close="emit('close')"
  >
    <div
      v-if="failed"
      class="flex min-h-48 flex-col items-center justify-center gap-4 text-sm"
      role="alert"
    >
      <p>{{ t('previewError') }}</p>
      <button class="btn btn-secondary" type="button" @click="loadDocument">{{
        t('retryPreview')
      }}</button>
    </div>
    <div
      v-else-if="loading"
      class="flex min-h-48 items-center justify-center text-sm"
      role="status"
    >
      {{ t('previewLoading') }}
    </div>
    <div
      v-show="ready"
      ref="scroller"
      class="max-h-[60dvh] overflow-auto overscroll-contain rounded-control bg-gray-100 p-2 dark:bg-dark-900 sm:p-4"
    >
      <canvas
        ref="pageCanvas"
        role="img"
        :aria-label="t('preview') + ' ' + number"
        class="mx-auto block h-auto max-w-none bg-white shadow-sm"
        :class="['sheet', 'zoom-' + zoom]"
      />
    </div>
    <p v-if="saveFailed" role="alert" class="mt-2 text-sm text-red-600 dark:text-red-400">{{
      t('screenshotError')
    }}</p>
    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-1">
          <button
            type="button"
            class="btn btn-secondary size-11 p-0"
            :aria-label="t('zoomOut')"
            :disabled="!ready || zoom === 1"
            @click="zoom--"
            ><Icon name="minus" size="sm"
          /></button>
          <button
            type="button"
            class="min-h-11 min-w-14 text-sm tabular-nums"
            :title="t('fit')"
            :aria-label="t('fit')"
            :disabled="!ready"
            @click="zoom = 1"
            >{{ zoom * 100 }}%</button
          >
          <button
            type="button"
            class="btn btn-secondary size-11 p-0"
            :aria-label="t('zoomIn')"
            :disabled="!ready || zoom === 3"
            @click="zoom++"
            ><Icon name="plus" size="sm"
          /></button>
        </div>
        <div v-if="pages > 1" class="flex items-center gap-2 text-sm tabular-nums">
          <button
            type="button"
            class="btn btn-secondary size-11 p-0"
            :aria-label="t('previousPage')"
            :disabled="!ready || page === 1"
            @click="renderPage(page - 1)"
            ><Icon name="chevronLeft" size="sm"
          /></button>
          {{ page }} / {{ pages }}
          <button
            type="button"
            class="btn btn-secondary size-11 p-0"
            :aria-label="t('nextPage')"
            :disabled="!ready || page === pages"
            @click="renderPage(page + 1)"
            ><Icon name="chevronRight" size="sm"
          /></button>
        </div>
        <button
          type="button"
          class="btn btn-primary min-h-11 gap-2"
          :disabled="!ready || saving"
          @click="saveImage"
        >
          <Icon name="modalityImage" size="sm" />{{ t('screenshot') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PDFDocumentLoadingTask } from 'pdfjs-dist'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { taxInvoicesAPI } from '@/api/taxInvoices'
import { downloadBlob } from '@/utils/download'
import en from '@/i18n/locales/en/taxInvoice'
import zh from '@/i18n/locales/zh/taxInvoice'

// TaxInvoicePreview.vue displays the issued PDF for one selected order. The
// browser renders a complete page at export resolution, so the saved PNG includes
// the whole invoice even when the customer has zoomed in on a phone.
const props = defineProps<{
  orderId: number // Selected payment order.
  number: string // Confirmed invoice number.
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n({ useScope: 'local', messages: { en, 'zh-Hans': zh } })

// The dialog owns the document worker and the request for its entire lifetime.
const controller = new AbortController()
let task: PDFDocumentLoadingTask | undefined
const pageCanvas = ref<HTMLCanvasElement | null>(null)
const scroller = ref<HTMLElement | null>(null)
const page = ref(1)
const pages = ref(0)
const zoom = ref(1)
const loading = ref(true)
const failed = ref(false)
const ready = computed(() => !loading.value && !failed.value)
const saving = ref(false)
const saveFailed = ref(false)

// loadDocument fetches the authorized bytes in parallel with the renderer.
// Both JavaScript bundles come from this deployment and load only on preview.
async function loadDocument() {
  loading.value = true
  failed.value = false
  try {
    await task?.destroy()
    const [pdf, worker, bytes] = await Promise.all([
      import('pdfjs-dist/legacy/build/pdf.mjs'),
      import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'),
      taxInvoicesAPI.preview(props.orderId, controller.signal),
    ])
    if (controller.signal.aborted) return
    pdf.GlobalWorkerOptions.workerSrc = worker.default
    task = pdf.getDocument({ data: bytes, disableWorkerRendering: true })
    const document = await task.promise
    pages.value = document.numPages
    await renderPage(1)
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    loading.value = false
  }
}

// renderPage uses one canvas and serializes page changes through the loading state.
async function renderPage(index: number) {
  const canvas = pageCanvas.value
  if (!canvas || !task) return
  loading.value = true
  saveFailed.value = false
  try {
    const document = await task.promise
    const sheet = await document.getPage(index)
    if (controller.signal.aborted) return
    const bounds = sheet.getViewport({ scale: 1 })
    // Keep the long edge sharp enough for printed details on a phone.
    const viewport = sheet.getViewport({ scale: 2048 / Math.max(bounds.width, bounds.height) })
    canvas.width = Math.ceil(viewport.width)
    canvas.height = Math.ceil(viewport.height)
    await sheet.render({ canvas, viewport }).promise
    page.value = index
    zoom.value = 1
    scroller.value?.scrollTo(0, 0)
    sheet.cleanup()
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    loading.value = false
  }
}

// saveImage exports the current page without capturing account or browser controls.
function saveImage() {
  const canvas = pageCanvas.value
  if (!canvas || !ready.value || saving.value) return
  const suffix = pages.value > 1 ? '-' + page.value : ''
  saving.value = true
  saveFailed.value = false
  canvas.toBlob((image) => {
    if (controller.signal.aborted) return
    saving.value = false
    if (!image) {
      saveFailed.value = true
      return
    }
    downloadBlob(image, 'invoice-' + props.number + suffix + '.png')
  }, 'image/png')
}

onMounted(loadDocument)
onBeforeUnmount(() => {
  controller.abort()
  void task?.destroy()
})
</script>

<style scoped>
.sheet {
  width: min(100%, 84dvh);
}
.zoom-2 {
  width: min(200%, 168dvh);
}
.zoom-3 {
  width: min(300%, 252dvh);
}
</style>
