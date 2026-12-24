import { computed, ref, watch, type ComputedRef } from 'vue'
import { useEventListener, useIntervalFn } from '@vueuse/core'
import { paymentAPI } from '@/api/payment'
import type { PaymentOrder } from '@/api/payment.types'

// The server owns payment status. The browser only counts down the remaining
// time and removes stale actions between status reads.
export function usePendingRecharges(buyerId: ComputedRef<number | undefined>) {
  const orders = ref<PaymentOrder[]>([])
  const loading = ref(false)
  const failed = ref(false)
  const now = ref(Date.now())
  let request = 0

  const pending = computed(() =>
    orders.value.filter((order) => Date.parse(order.expires_at) > now.value),
  )

  // Use wall time so a suspended tab resumes at the current deadline.
  const clock = useIntervalFn(
    () => {
      now.value = Date.now()
    },
    1000,
    { immediate: false },
  )
  watch(
    () => pending.value.length,
    (count) => (count ? clock.resume() : clock.pause()),
  )

  // Keep an earlier response from replacing a newer buyer's list.
  async function reload() {
    const owner = buyerId.value
    if (!owner) return
    const sequence = ++request
    loading.value = true
    try {
      const response = await paymentAPI.getMyOrders({
        status: 'PENDING',
        order_type: 'balance',
        page: 1,
        page_size: 100,
      })
      if (sequence !== request) return
      now.value = Date.now()
      orders.value = response.data.items.filter(
        (order) =>
          order.user_id === owner && order.order_type === 'balance' && order.status === 'PENDING',
      )
      failed.value = false
    } catch {
      if (sequence === request) failed.value = true
    } finally {
      if (sequence === request) loading.value = false
    }
  }

  watch(
    buyerId,
    (owner) => {
      request++
      orders.value = []
      failed.value = false
      loading.value = false
      if (owner) void reload()
    },
    { immediate: true },
  )

  useEventListener(document, 'visibilitychange', () => {
    if (document.hidden) return
    now.value = Date.now()
    void reload()
  })

  // Keep the same minute and second notation as the inline payment panel.
  function remainingTime(order: PaymentOrder): string {
    const seconds = Math.max(0, Math.ceil((Date.parse(order.expires_at) - now.value) / 1000))
    return [Math.floor(seconds / 60), seconds % 60]
      .map((part) => String(part).padStart(2, '0'))
      .join(':')
  }

  return { pending, loading, failed, remainingTime, reload }
}
