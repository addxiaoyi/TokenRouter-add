<template>
  <AppLayout>
    <!-- Invitation Broadsheet: top dual-column invitation pass & editorial rebate rate, 3-column open funnel strip, and frameless invitees ledger. -->
    <div class="space-y-10">
      <div
        v-if="loading"
        class="space-y-10"
        role="status"
        :aria-label="t('common.loading')"
        aria-busy="true"
        data-loading-skeleton
      >
        <div
          class="grid gap-8 border-y border-black/[0.10] py-8 dark:border-white/[0.10] lg:grid-cols-[minmax(0,1.15fr)_minmax(0,0.85fr)] lg:gap-12"
          aria-hidden="true"
        >
          <div class="space-y-4">
            <Skeleton :width="110" :height="14" />
            <Skeleton :width="124" :height="52" />
            <Skeleton :width="220" :height="14" />
            <div class="space-y-2 border-t border-black/[0.07] pt-5 dark:border-white/[0.08]">
              <Skeleton :width="160" :height="18" />
              <Skeleton :width="280" :height="14" />
              <Skeleton
                v-for="line in 3"
                :key="line"
                :width="line === 3 ? '58%' : '82%'"
                :height="14"
              />
            </div>
          </div>
          <div class="washi-folio space-y-5 p-6">
            <div v-for="row in 2" :key="row" class="space-y-2">
              <Skeleton :width="96" :height="14" />
              <Skeleton :height="42" />
            </div>
          </div>
        </div>
        <div
          class="grid gap-6 border-b border-black/[0.08] pb-8 dark:border-white/[0.08] sm:grid-cols-3"
          aria-hidden="true"
        >
          <div v-for="col in 3" :key="col" class="space-y-2">
            <Skeleton :width="104" :height="14" />
            <Skeleton :width="88" :height="36" />
          </div>
        </div>
      </div>

      <template v-else-if="detail">
        <!-- Band 1: Invitation Broadsheet Hero (editorial rebate rate + rules on left, personal invite pass on right). -->
        <section
          class="grid gap-8 border-y border-black/[0.10] py-8 dark:border-white/[0.10] lg:grid-cols-[minmax(0,1.15fr)_minmax(0,0.85fr)] lg:items-start lg:gap-12"
        >
          <div class="min-w-0">
            <p
              class="inline-flex items-center gap-1.5 text-[13px] font-medium text-gray-600 dark:text-dark-300"
            >
              <Icon name="gift" size="sm" class="text-primary-500" />
              {{ t('affiliate.stats.rebateRate') }}
            </p>
            <p
              class="mt-2 font-serif text-6xl font-light leading-none tracking-[-0.045em] tabular-nums text-primary-600 dark:text-primary-400"
            >
              {{ formattedRebateRate }}<span class="ml-1 text-3xl">%</span>
            </p>
            <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">
              {{ t('affiliate.stats.rebateRateHint') }}
            </p>

            <div class="mt-6 border-t border-black/[0.07] pt-5 dark:border-white/[0.08]">
              <h2 class="text-lg font-medium tracking-[-0.02em] text-[color:var(--tr-color-text)]">
                {{ t('affiliate.title') }}
              </h2>
              <p class="mt-1 text-sm leading-relaxed text-gray-600 dark:text-dark-300">
                {{ t('affiliate.description') }}
              </p>

              <p
                class="mt-4 text-[13px] font-medium tracking-[0.01em] text-[color:var(--tr-color-text)]"
              >
                {{ t('affiliate.tips.title') }}
              </p>
              <ul
                class="mt-2 space-y-1.5 border-l-2 border-primary-500/40 pl-4 text-sm text-gray-600 dark:text-dark-300"
              >
                <li>1. {{ t('affiliate.tips.line1') }}</li>
                <li>2. {{ t('affiliate.tips.line2', { rate: `${formattedRebateRate}%` }) }}</li>
                <li>3. {{ t('affiliate.tips.line3') }}</li>
                <li v-if="detail.aff_frozen_quota > 0">4. {{ t('affiliate.tips.line4') }}</li>
              </ul>
            </div>
          </div>

          <!-- Personal Invite Pass folio on the right. -->
          <div class="washi-folio min-w-0 space-y-5 p-6">
            <div class="min-w-0 space-y-2">
              <p class="text-[13px] font-medium text-gray-700 dark:text-dark-200">
                {{ t('affiliate.yourCode') }}
              </p>
              <div
                data-testid="affiliate-code-row"
                class="flex min-w-0 flex-col items-stretch gap-2 rounded-control border border-black/[0.08] bg-white/55 px-3 py-2 dark:border-white/[0.09] dark:bg-white/[0.04] sm:flex-row sm:items-center"
              >
                <code
                  data-testid="affiliate-code"
                  class="min-w-0 break-all font-mono text-sm font-semibold text-gray-900 dark:text-white sm:flex-1 sm:truncate"
                  >{{ detail.aff_code }}</code
                >
                <button
                  data-testid="affiliate-copy-code"
                  class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0"
                  @click="copyCode"
                >
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyCode') }}</span>
                </button>
              </div>
            </div>

            <div class="min-w-0 space-y-2">
              <p class="text-[13px] font-medium text-gray-700 dark:text-dark-200">
                {{ t('affiliate.inviteLink') }}
              </p>
              <div
                data-testid="affiliate-link-row"
                class="flex min-w-0 flex-col items-stretch gap-2 rounded-control border border-black/[0.08] bg-white/55 px-3 py-2 dark:border-white/[0.09] dark:bg-white/[0.04] sm:flex-row sm:items-center"
              >
                <code
                  data-testid="affiliate-link"
                  class="min-w-0 break-all font-mono text-sm text-gray-700 dark:text-gray-300 sm:flex-1 sm:truncate"
                  >{{ inviteLink }}</code
                >
                <button
                  data-testid="affiliate-copy-link"
                  class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0"
                  @click="copyInviteLink"
                >
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyLink') }}</span>
                </button>
              </div>
            </div>
          </div>
        </section>

        <!-- Band 2: Open 3-column funnel strip paired with inline earnings transfer row. -->
        <section class="space-y-6 border-b border-black/[0.08] pb-8 dark:border-white/[0.08]">
          <dl
            class="grid grid-cols-1 divide-y divide-black/[0.08] dark:divide-white/[0.08] sm:grid-cols-3 sm:divide-x sm:divide-y-0"
          >
            <div class="py-3 sm:py-1 sm:pr-6">
              <dt class="text-[13px] text-gray-500 dark:text-dark-400">
                {{ t('affiliate.stats.invitedUsers') }}
              </dt>
              <dd
                class="mt-2 font-serif text-4xl font-light tracking-[-0.03em] tabular-nums text-[color:var(--tr-color-text)]"
              >
                {{ formatCount(detail.aff_count) }}
              </dd>
            </div>
            <div class="py-3 sm:px-6 sm:py-1">
              <dt class="text-[13px] text-gray-500 dark:text-dark-400">
                {{ t('affiliate.stats.availableQuota') }}
              </dt>
              <dd
                class="mt-2 font-serif text-4xl font-light tracking-[-0.03em] tabular-nums text-emerald-700 dark:text-emerald-400"
              >
                {{ formatAffiliateAmount(detail.aff_quota) }}
              </dd>
            </div>
            <div class="py-3 sm:py-1 sm:pl-6">
              <dt class="text-[13px] text-gray-500 dark:text-dark-400">
                {{ t('affiliate.stats.totalQuota') }}
              </dt>
              <dd
                class="mt-2 font-serif text-4xl font-light tracking-[-0.03em] tabular-nums text-[color:var(--tr-color-text)]"
              >
                {{ formatAffiliateAmount(detail.aff_history_quota) }}
              </dd>
              <p
                v-if="detail.aff_frozen_quota > 0"
                class="mt-1.5 text-xs text-amber-600 dark:text-amber-400"
              >
                {{ t('affiliate.stats.frozenQuota') }}:
                {{ formatAffiliateAmount(detail.aff_frozen_quota) }}
              </p>
            </div>
          </dl>

          <div
            class="flex flex-col gap-3 border-t border-black/[0.06] pt-5 dark:border-white/[0.07] sm:flex-row sm:items-center sm:justify-between"
          >
            <div>
              <h3 class="text-sm font-medium text-[color:var(--tr-color-text)]">
                {{ t('affiliate.transfer.title') }}
              </h3>
              <p class="mt-0.5 text-sm text-gray-500 dark:text-dark-400">
                {{ t('affiliate.transfer.description') }}
              </p>
              <p
                v-if="detail.aff_quota <= 0"
                class="mt-1.5 text-sm text-amber-600 dark:text-amber-400"
              >
                {{ t('affiliate.transfer.empty') }}
              </p>
            </div>
            <button
              class="btn btn-primary shrink-0"
              :disabled="transferring || detail.aff_quota <= 0"
              @click="transferQuota"
            >
              <Icon
                v-if="transferring"
                name="refresh"
                size="sm"
                class="animate-spin"
                :animate-on-hover="false"
              />
              <Icon v-else name="swap" size="sm" />
              <span>{{
                transferring ? t('affiliate.transfer.transferring') : t('affiliate.transfer.button')
              }}</span>
            </button>
          </div>
        </section>

        <!-- Band 3: Frameless invitees ledger sitting directly on the open canvas. -->
        <section class="space-y-4">
          <h3 class="text-[13px] font-medium tracking-[0.02em] text-gray-600 dark:text-dark-300">
            {{ t('affiliate.invitees.title') }}
          </h3>
          <div
            v-if="detail.invitees.length === 0"
            class="rounded-control border border-dashed border-black/[0.12] p-8 text-center text-sm text-gray-500 dark:border-white/[0.12] dark:text-dark-400"
          >
            {{ t('affiliate.invitees.empty') }}
          </div>
          <div v-else class="overflow-x-auto">
            <table class="table w-full min-w-[560px] text-left text-sm">
              <thead>
                <tr>
                  <th>{{ t('affiliate.invitees.columns.email') }}</th>
                  <th>
                    {{ t('affiliate.invitees.columns.username') }}
                  </th>
                  <th class="text-right">
                    {{ t('affiliate.invitees.columns.rebate', { unitName: balanceUnitName }) }}
                  </th>
                  <th>
                    {{ t('affiliate.invitees.columns.joinedAt') }}
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in detail.invitees" :key="item.user_id">
                  <td class="text-[color:var(--tr-color-text)]">{{ item.email || '-' }}</td>
                  <td class="text-gray-600 dark:text-dark-300">
                    {{ item.username || '-' }}
                  </td>
                  <td
                    class="text-right font-serif text-base font-normal tabular-nums text-emerald-700 dark:text-emerald-400"
                  >
                    {{ formatAffiliateAmount(item.total_rebate) }}
                  </td>
                  <td class="text-gray-500 dark:text-dark-400">
                    {{ formatDateTime(item.created_at) || '-' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { getLocale } from '@/i18n'
import Skeleton from '@/components/common/Skeleton.vue'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import userAPI from '@/api/user'
import type { UserAffiliateDetail } from '@/api/user.types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import { useClipboard } from '@/composables/useClipboard'
import { formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'

// AffiliateView.vue shows affiliate codes, referral activity, and quota available for
// transfer into account balance. Registration links encode the current code, while money
// amounts use the same configured balance unit displayed elsewhere in the account.
//
// Transfers report the amount returned by the mutation before refreshing both affiliate
// detail and the auth profile. Those refreshes can fail after funds have moved, so their
// outcome is separated from the transfer result. A local guard prevents a second submission
// during this sequence, and ordinary detail loading retains the last successful response
// when a request fails.

// Page stores, clipboard support, and configured balance formatting provide affiliate
// summaries, transfer feedback, and copy actions for the current account.
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()
const { balanceUnitName, formatBalanceAmount } = useBalanceDisplay()

// loading controls the initial summary placeholder, transferring prevents duplicate
// transfers, and detail retains the latest successfully fetched affiliate record.
const loading = ref(true)
const transferring = ref(false)
const detail = ref<UserAffiliateDetail | null>(null)

// inviteLink encodes the account affiliate code into registration navigation, using the
// browser origin when available and a relative link outside the browser.
const inviteLink = computed(() => {
  if (!detail.value) return ''
  if (typeof window === 'undefined')
    return `/register?aff=${encodeURIComponent(detail.value.aff_code)}`
  return `${window.location.origin}/register?aff=${encodeURIComponent(detail.value.aff_code)}`
})

// formattedRebateRate rounds the returned rebate percentage to two decimal places and
// removes trailing fractional zeros for its displayed label.
const formattedRebateRate = computed(() => {
  const v = detail.value?.effective_rebate_rate_percent ?? 0
  // Round the displayed percentage, leaving the server's rebate rate intact.
  const roundedValue = Math.round(v * 100) / 100
  return Number.isInteger(roundedValue) ? String(roundedValue) : roundedValue.toString()
})

// formatCount displays referral counts using the current application locale.
function formatCount(value: number): string {
  return value.toLocaleString(getLocale())
}

// formatAffiliateAmount delegates affiliate amounts to the configured account balance
// formatter, matching the units used when quota is transferred into the balance.
function formatAffiliateAmount(value: number | null | undefined): string {
  return formatBalanceAmount(value)
}

// loadAffiliateDetail loads the current affiliate record and reports failures through the
// app store. Silent refreshes retain the existing loading presentation, while ordinary loads
// show the initial summary placeholder.
async function loadAffiliateDetail(silent = false): Promise<void> {
  if (!silent) {
    loading.value = true
  }
  try {
    detail.value = await userAPI.getAffiliateDetail()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    if (!silent) {
      loading.value = false
    }
  }
}

// copyCode copies a present affiliate code with a localized success message. Missing detail
// or an empty code leaves the clipboard untouched, and the shared clipboard helper owns
// failure feedback.
async function copyCode(): Promise<void> {
  if (!detail.value?.aff_code) return
  await copyToClipboard(detail.value.aff_code, t('affiliate.codeCopied'))
}

// copyInviteLink copies the generated registration link with localized success feedback. An
// empty link prevents the operation, while the shared clipboard helper handles browser
// clipboard failures for the page.
async function copyInviteLink(): Promise<void> {
  if (!inviteLink.value) return
  await copyToClipboard(inviteLink.value, t('affiliate.linkCopied'))
}

// transferQuota moves available affiliate quota into account balance and prevents concurrent
// transfer submissions. After success it reports the transferred amount from the API
// response and refreshes affiliate and account summaries together. Affiliate refresh handles
// its own error, while account-refresh failure is suppressed because transfer persistence
// has already succeeded. The transfer guard resets after those refreshes settle, so another
// attempt uses the latest available detail.
async function transferQuota(): Promise<void> {
  if (!detail.value || detail.value.aff_quota <= 0 || transferring.value) return
  transferring.value = true
  try {
    const resp = await userAPI.transferAffiliateQuota()
    appStore.showSuccess(
      t('affiliate.transfer.success', { amount: formatAffiliateAmount(resp.transferred_quota) }),
    )
    // Transfer persistence has already completed, so refresh failures must not relabel that
    // result; affiliate refresh reports its own error and account refresh resolves quietly.
    await Promise.all([loadAffiliateDetail(true), authStore.refreshUser().catch(() => undefined)])
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.transferFailed')))
  } finally {
    transferring.value = false
  }
}

onMounted(() => {
  void loadAffiliateDetail()
})
</script>
