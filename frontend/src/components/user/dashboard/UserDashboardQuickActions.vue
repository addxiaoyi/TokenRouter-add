<template>
  <div class="border-t border-black/[0.1] pt-5 dark:border-white/[0.12]">
    <div class="mb-4 flex items-center">
      <h2
        class="truncate font-sans text-sm font-medium tracking-[0.04em] text-gray-950 dark:text-dark-50"
      >
        {{ t('dashboard.quickActions') }}
      </h2>
    </div>
    <div class="divide-y divide-black/[0.06] dark:divide-white/[0.07]">
      <button
        @click="router.push('/keys')"
        class="group -mx-2 flex w-[calc(100%+1rem)] items-center gap-3.5 rounded-control bg-transparent px-2 py-3 text-left transition-colors duration-fast hover:bg-black/[0.03] dark:hover:bg-white/[0.04]"
      >
        <Icon
          name="key"
          size="md"
          class="shrink-0 text-gray-600 transition-colors duration-fast group-hover:text-primary-600 dark:text-dark-300 dark:group-hover:text-primary-400"
        />
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-gray-950 dark:text-dark-50">
            {{ t('dashboard.createApiKey') }}
          </p>
          <p class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('dashboard.generateNewKey') }}
          </p>
        </div>
        <Icon
          name="chevronRight"
          size="sm"
          class="text-gray-400 transition duration-fast group-hover:translate-x-0.5 group-hover:text-gray-700 dark:text-dark-500 dark:group-hover:text-dark-200"
          :animate-on-hover="false"
        />
      </button>

      <button
        @click="router.push('/usage')"
        class="group -mx-2 flex w-[calc(100%+1rem)] items-center gap-3.5 rounded-control bg-transparent px-2 py-3 text-left transition-colors duration-fast hover:bg-black/[0.03] dark:hover:bg-white/[0.04]"
      >
        <Icon
          name="chart"
          size="md"
          class="shrink-0 text-gray-600 transition-colors duration-fast group-hover:text-primary-600 dark:text-dark-300 dark:group-hover:text-primary-400"
        />
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-gray-950 dark:text-dark-50">
            {{ t('dashboard.viewUsage') }}
          </p>
          <p class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('dashboard.checkDetailedLogs') }}
          </p>
        </div>
        <Icon
          name="chevronRight"
          size="sm"
          class="text-gray-400 transition duration-fast group-hover:translate-x-0.5 group-hover:text-gray-700 dark:text-dark-500 dark:group-hover:text-dark-200"
          :animate-on-hover="false"
        />
      </button>

      <button
        v-if="paymentEnabled"
        data-testid="purchase-quick-action"
        @click="router.push('/purchase')"
        class="group -mx-2 flex w-[calc(100%+1rem)] items-center gap-3.5 rounded-control bg-transparent px-2 py-3 text-left transition-colors duration-fast hover:bg-black/[0.03] dark:hover:bg-white/[0.04]"
      >
        <Icon
          name="creditCard"
          size="md"
          class="shrink-0 text-gray-600 transition-colors duration-fast group-hover:text-primary-600 dark:text-dark-300 dark:group-hover:text-primary-400"
        />
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-gray-950 dark:text-dark-50">
            {{ t('nav.buySubscription') }}
          </p>
          <p class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('dashboard.purchasePlanOrRecharge') }}
          </p>
        </div>
        <Icon
          name="chevronRight"
          size="sm"
          class="text-gray-400 transition duration-fast group-hover:translate-x-0.5 group-hover:text-gray-700 dark:text-dark-500 dark:group-hover:text-dark-200"
          :animate-on-hover="false"
        />
      </button>

      <button
        @click="router.push('/redeem')"
        class="group -mx-2 flex w-[calc(100%+1rem)] items-center gap-3.5 rounded-control bg-transparent px-2 py-3 text-left transition-colors duration-fast hover:bg-black/[0.03] dark:hover:bg-white/[0.04]"
      >
        <Icon
          name="gift"
          size="md"
          class="shrink-0 text-gray-600 transition-colors duration-fast group-hover:text-primary-600 dark:text-dark-300 dark:group-hover:text-primary-400"
        />
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-gray-950 dark:text-dark-50">
            {{ t('dashboard.redeemCode') }}
          </p>
          <p class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('dashboard.addBalanceWithCode') }}
          </p>
        </div>
        <Icon
          name="chevronRight"
          size="sm"
          class="text-gray-400 transition duration-fast group-hover:translate-x-0.5 group-hover:text-gray-700 dark:text-dark-500 dark:group-hover:text-dark-200"
          :animate-on-hover="false"
        />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'

// UserDashboardQuickActions.vue provides compact links to account tasks from the
// dashboard. Public payment settings determine purchase visibility, while the remaining
// entries lead to the key, usage, and redemption pages. Every shortcut navigates through
// the application router using the current account session.

// Router, translations, and availability stores supply destinations and feature visibility
// for the dashboard shortcut buttons.
const router = useRouter()
const { t } = useI18n()
const appStore = useAppStore()
// paymentEnabled shows the purchase shortcut only after public settings report payment
// enabled; unavailable settings keep it hidden.
const paymentEnabled = computed(() => appStore.cachedPublicSettings?.payment_enabled === true)
</script>
