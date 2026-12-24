<template>
  <section class="space-y-5" :aria-busy="loading">
    <header class="border-b border-black/[0.08] pb-4 dark:border-white/[0.08]">
      <h1 class="page-title">{{ t('payment.orders.invoiceCenter') }}</h1>
      <p class="mt-2 text-sm text-gray-600 dark:text-dark-300">
        {{ t('payment.orders.invoiceCenterHint') }}
      </p>
    </header>
    <div class="flex items-center justify-between gap-2">
      <div v-segmented class="segmented min-w-0 max-sm:flex-1">
        <button
          v-for="filter in orderFilters"
          :key="filter.label"
          type="button"
          class="segmented-item flex-1 px-2 py-2 text-sm max-sm:min-h-11 sm:flex-none sm:px-3"
          :disabled="loading"
          :class="{ 'segmented-item-active': orderStatus === filter.status }"
          :aria-pressed="orderStatus === filter.status"
          @click="selectFilter(filter.status)"
        >
          {{ t('payment.orders.' + filter.label) }}
        </button>
      </div>
      <button
        type="button"
        class="btn btn-secondary btn-sm shrink-0 gap-1.5 max-sm:size-11 max-sm:p-0"
        :aria-label="t('common.refresh')"
        :disabled="loading"
        @click="loadOrders"
      >
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        <span class="hidden sm:inline">{{ t('common.refresh') }}</span>
      </button>
    </div>

    <div
      v-if="error"
      role="alert"
      class="card flex flex-wrap items-center justify-between gap-3 p-4 text-sm text-red-600 dark:text-red-400"
    >
      <p>{{ error }}</p>
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="loading"
        @click="loadOrders"
      >
        {{ t('common.retry') }}
      </button>
    </div>
    <div
      v-if="loading && !orders.length"
      role="status"
      class="card p-5 text-sm text-gray-500 dark:text-dark-300"
    >
      {{ t('payment.orders.loadingInvoiceOrders') }}
    </div>
    <div v-else-if="!error && !orders.length" class="card p-6">
      <h2 class="text-base font-semibold">{{ t('payment.orders.empty') }}</h2>
      <p class="mt-2 text-sm text-gray-600 dark:text-dark-300">
        {{ t('payment.orders.noInvoiceOrdersHint') }}
      </p>
    </div>
    <template v-else-if="orders.length">
      <p
        v-if="!loading && !candidateOrders.length"
        role="status"
        class="text-sm text-gray-600 dark:text-dark-300"
      >
        {{ t('payment.orders.noInvoiceEligibleOrders') }}
      </p>
      <OrderTable :orders="orders" :loading="loading">
        <template #actions="{ row }">
          <button
            type="button"
            class="btn btn-sm max-lg:min-h-11 max-lg:w-full max-lg:text-sm"
            :class="isInvoiceCandidate(row) ? 'btn-primary' : 'btn-secondary'"
            @click="selectOrder(row)"
          >
            {{
              isInvoiceCandidate(row)
                ? t('payment.orders.checkInvoiceEligibility')
                : t('payment.orders.viewInvoiceRecord')
            }}
          </button>
        </template>
      </OrderTable>
    </template>

    <fieldset v-if="pagination.total > 0" :disabled="loading">
      <Pagination
        :page="pagination.page"
        :total="pagination.total"
        :page-size="pagination.pageSize"
        @update:page="changePage"
        @update:pageSize="changePageSize"
      />
    </fieldset>

    <BaseDialog
      :show="!!selectedOrder"
      :title="selectedOrder ? `${t('payment.orders.orderId')} #${selectedOrder.id}` : ''"
      @close="closeOrder"
    >
      <div v-if="selectedOrder" class="space-y-4">
        <dl class="space-y-2 border-b border-black/10 pb-3 text-sm dark:border-white/10">
          <div class="flex flex-wrap justify-between gap-2">
            <dt class="text-gray-500 dark:text-dark-400">{{ t('payment.orders.orderNo') }}</dt>
            <dd class="break-all font-mono text-xs leading-5">{{ selectedOrder.out_trade_no }}</dd>
          </div>
          <div class="flex flex-wrap justify-between gap-2">
            <dt class="text-gray-500 dark:text-dark-400">{{ t('payment.orders.payAmount') }}</dt>
            <dd class="text-lg font-semibold tabular-nums">{{
              formatPaymentAmount(selectedOrder.pay_amount, selectedOrder.currency)
            }}</dd>
          </div>
        </dl>
        <TaxInvoicePanel :key="selectedOrder.id" :order-id="selectedOrder.id" />
      </div>
      <template #footer>
        <button
          type="button"
          class="btn btn-secondary max-sm:min-h-11 max-sm:w-full"
          @click="closeOrder"
        >
          {{ t('common.close') }}
        </button>
      </template>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { paymentAPI } from '@/api/payment'
import type { PaymentOrder } from '@/api/payment.types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import OrderTable from '@/components/payment/OrderTable.vue'
import TaxInvoicePanel from '@/components/payment/TaxInvoicePanel.vue'
import Icon from '@/components/icons/Icon.vue'
import { vSegmented } from '@/directives/segmented'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatPaymentAmount } from '@/utils/payment/currency'

// InvoicePluginPage.vue lists the signed-in customer's orders and opens the
// invoice panel for the selected payment. Both the account route and the
// plugin use this page. The order table includes older and refunded orders
// so the customer can still look up a previous application.
//
// Payment status, currency and the amount paid determine the action label.
// Opening either action retrieves the server's decision for that order.
// Keying the panel by order ID keeps buyer details and pending application
// updates tied to the payment the customer selected.

// The minimum applies to actual yuan paid, independently of the balance credited.
const MIN_INVOICE_PAYMENT_CNY = 10
const { t } = useI18n()
const orders = ref<PaymentOrder[]>([])
// Ask the server for completed payments first, across all pages. The full
// history also exposes older invoice records for refunded or reversed orders.
const orderFilters = [
  { label: 'completedPayments', status: 'COMPLETED' },
  { label: 'allPayments', status: '' },
] as const
const orderStatus = ref<string>('COMPLETED')
const loading = ref(false)
const error = ref('')
const selectedOrder = ref<PaymentOrder | null>(null)
const pagination = reactive({ page: 1, pageSize: 20, total: 0 })
const candidateOrders = computed(() => orders.value.filter(isInvoiceCandidate))
let disposed = false

// Every owned order retains access to its saved application, including refunded orders.
// The server decides merchant, provider and new-application eligibility when opened.
function isInvoiceCandidate(order: PaymentOrder): boolean {
  return (
    order.status === 'COMPLETED' &&
    (order.currency || '').trim().toUpperCase() === 'CNY' &&
    order.pay_amount > MIN_INVOICE_PAYMENT_CNY
  )
}

async function loadOrders(): Promise<void> {
  if (loading.value || disposed) return
  loading.value = true
  error.value = ''
  try {
    const reply = await paymentAPI.getMyOrders({
      page: pagination.page,
      page_size: pagination.pageSize,
      status: orderStatus.value || undefined,
    })
    if (disposed) return
    orders.value = reply.data.items || []
    pagination.total = reply.data.total || 0
  } catch (failure) {
    if (!disposed) {
      error.value = extractI18nErrorMessage(
        failure,
        t,
        'payment.errors',
        t('payment.orders.loadInvoiceOrdersFailed'),
      )
    }
  } finally {
    if (!disposed) loading.value = false
  }
}

// Start each payment filter on its own first page.
function selectFilter(status: string) {
  if (loading.value || status === orderStatus.value) return
  orderStatus.value = status
  changePage(1)
}

function changePage(page: number): void {
  if (loading.value) return
  pagination.page = page
  orders.value = []
  void loadOrders()
}

function changePageSize(pageSize: number): void {
  if (loading.value) return
  pagination.pageSize = pageSize
  pagination.page = 1
  orders.value = []
  void loadOrders()
}

function selectOrder(order: PaymentOrder): void {
  selectedOrder.value = order
}

function closeOrder(): void {
  selectedOrder.value = null
}

onMounted(loadOrders)
onBeforeUnmount(() => {
  disposed = true
})
</script>
