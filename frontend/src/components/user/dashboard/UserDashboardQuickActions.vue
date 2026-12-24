<template>
  <section class="card min-w-0 p-4 sm:p-5">
    <h2 class="mb-3 text-sm font-semibold text-gray-950 dark:text-dark-50">{{
      t('dashboard.quickActions')
    }}</h2>
    <div class="grid min-w-0 grid-cols-2 gap-2">
      <button
        v-for="shortcut in shortcuts"
        :key="shortcut.path"
        type="button"
        @click="router.push(shortcut.path)"
        :data-testid="shortcut.path === '/purchase' ? 'purchase-quick-action' : undefined"
        class="group flex min-h-16 flex-col items-start justify-center gap-2 rounded-control border border-black/[0.07] px-3 py-3 text-[13px] font-medium text-gray-800 hover:border-primary-500/30 hover:bg-primary-500/5 focus-visible:ring-2 focus-visible:ring-primary-500 dark:border-white/[0.09] dark:text-dark-100 dark:hover:border-primary-400/30"
      >
        <Icon :name="shortcut.icon" size="md" class="text-primary-600 dark:text-primary-400" />
        <span class="break-words">{{ shortcut.label }}</span>
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const shortcuts = computed(() => {
  const payments = [
    { path: '/purchase', icon: 'recharge', label: t('nav.buySubscription') },
    { path: '/orders', icon: 'orderList', label: t('nav.myOrders') },
    { path: '/invoice-center', icon: 'document', label: t('nav.invoiceCenter') },
  ] as const
  return [
    { path: '/keys', icon: 'key', label: t('dashboard.createApiKey') },
    { path: '/usage', icon: 'chart', label: t('dashboard.viewUsage') },
    ...(appStore.cachedPublicSettings?.payment_enabled ? payments : []),
    { path: '/redeem', icon: 'gift', label: t('dashboard.redeemCode') },
  ] as const
})
</script>
