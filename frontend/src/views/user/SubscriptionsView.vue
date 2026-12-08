<template>
  <AppLayout>
    <div class="space-y-6">
      <div
        v-if="loading"
        class="space-y-6"
        role="status"
        :aria-label="t('common.loading')"
        aria-busy="true"
        data-loading-skeleton
      >
        <article
          v-for="card in 2"
          :key="card"
          class="card grid grid-cols-1 overflow-hidden lg:grid-cols-[minmax(16rem,0.9fr)_minmax(0,1.5fr)_auto]"
          aria-hidden="true"
        >
          <div
            class="flex flex-col justify-between gap-4 border-b border-black/[0.07] p-5 dark:border-white/[0.08] lg:border-b-0 lg:border-r lg:p-6"
          >
            <div class="space-y-2">
              <div class="flex items-center gap-2">
                <Skeleton :width="120" :height="22" class="max-w-full" />
                <Skeleton :width="52" :height="18" class="shrink-0 rounded-full" />
              </div>
              <Skeleton :width="180" :height="14" class="max-w-full" />
            </div>
            <div
              class="grid grid-cols-2 gap-3 border-t border-black/[0.07] pt-3.5 dark:border-white/[0.08]"
            >
              <div v-for="field in 2" :key="field" class="space-y-1.5">
                <Skeleton :width="64" :height="12" />
                <Skeleton :width="92" :height="14" />
              </div>
            </div>
          </div>
          <div class="grid gap-5 p-5 sm:grid-cols-3 lg:items-center lg:px-7 lg:py-6">
            <div v-for="period in 3" :key="period" class="space-y-2">
              <Skeleton :width="68" :height="12" />
              <Skeleton :width="104" :height="24" />
              <Skeleton :height="4" class="rounded-full" />
              <Skeleton :width="96" :height="12" />
            </div>
          </div>
          <div
            class="flex items-center gap-2 border-t border-black/[0.07] px-5 py-4 dark:border-white/[0.08] lg:flex-col lg:justify-center lg:border-l lg:border-t-0 lg:px-6"
          >
            <Skeleton :width="88" :height="32" class="shrink-0" />
          </div>
        </article>
      </div>

      <div v-else-if="planChains.length === 0" class="card">
        <EmptyState :title="t('userSubscriptions.noActiveSubscriptions')">
          <template #icon>
            <Icon name="creditCard" class="empty-state-icon h-10 w-10" />
          </template>
        </EmptyState>
      </div>

      <div v-else class="space-y-6">
        <!-- Full-width editorial dossier strip separating identity folio, quota ruler bank, and action rail. -->
        <article
          v-for="chain in planChains"
          :key="chain.plan_id"
          class="card grid grid-cols-1 overflow-hidden lg:grid-cols-[minmax(16rem,0.9fr)_minmax(0,1.5fr)_auto]"
        >
          <!-- Zone 1: Identity & period metadata folio. -->
          <div
            class="flex flex-col justify-between gap-4 border-b border-black/[0.07] p-5 dark:border-white/[0.08] lg:border-b-0 lg:border-r lg:p-6"
          >
            <header class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <h3
                  class="truncate text-xl font-medium tracking-[-0.02em] text-[color:var(--tr-color-text)]"
                >
                  {{ chain.plan?.name || `Plan #${chain.plan_id}` }}
                </h3>
                <span
                  :class="['badge', chain.status === 'active' ? 'badge-success' : 'badge-warning']"
                >
                  <span
                    :class="[
                      'h-1.5 w-1.5 rounded-full',
                      chain.status === 'active' ? 'bg-emerald-500' : 'bg-amber-500',
                    ]"
                  />
                  {{ t(`userSubscriptions.status.${chain.status}`) }}
                </span>
                <span v-if="chain.pending_count > 0" class="badge badge-gray">
                  <Icon name="clock" size="xs" :animate-on-hover="false" />
                  {{ t('userSubscriptions.queuedPacks', { count: chain.pending_count }) }}
                </span>
              </div>
              <p
                v-if="chain.plan?.description"
                class="mt-1.5 text-sm leading-relaxed text-gray-500 dark:text-dark-400"
              >
                {{ chain.plan.description }}
              </p>
            </header>

            <dl
              class="grid grid-cols-2 gap-x-4 gap-y-3 border-t border-black/[0.07] pt-3.5 dark:border-white/[0.08]"
            >
              <div>
                <dt class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('userSubscriptions.startsAt') }}
                </dt>
                <dd
                  class="mt-0.5 text-sm font-medium tabular-nums text-gray-900 dark:text-dark-100"
                >
                  {{ formatDateOnly(new Date(chain.starts_at)) }}
                </dd>
              </div>
              <div>
                <dt class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('userSubscriptions.expires') }}
                </dt>
                <dd
                  class="mt-0.5 text-sm font-medium"
                  :class="getExpirationClass(chain.expires_at)"
                >
                  {{ chain.expiration.primary }}
                </dd>
                <dd
                  v-if="chain.expiration.secondary"
                  class="mt-0.5 text-xs tabular-nums text-gray-500 dark:text-dark-400"
                >
                  {{ chain.expiration.secondary }}
                </dd>
                <dd
                  v-if="chain.pending_count > 0 && chain.active"
                  class="mt-0.5 text-xs text-gray-500 dark:text-dark-400"
                >
                  {{
                    t('userSubscriptions.currentPackEnds', {
                      date: formatDateOnly(new Date(chain.active.expires_at)),
                    })
                  }}
                </dd>
              </div>
              <div class="col-span-2">
                <dt class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('userSubscriptions.groupAccess') }}
                </dt>
                <dd
                  v-if="chain.plan?.groups_restricted && chain.plan.applicable_groups?.length"
                  class="mt-1 flex flex-wrap gap-1.5"
                >
                  <span
                    v-for="group in chain.plan.applicable_groups"
                    :key="group.id"
                    class="rounded-compact bg-black/[0.05] px-2 py-0.5 text-xs text-gray-700 dark:bg-white/[0.07] dark:text-dark-200"
                  >
                    {{ group.name || `#${group.id}` }}
                  </span>
                </dd>
                <dd
                  v-else
                  class="mt-0.5 text-sm font-medium"
                  :class="
                    chain.plan?.groups_restricted
                      ? 'text-amber-700 dark:text-amber-300'
                      : 'text-gray-900 dark:text-dark-100'
                  "
                >
                  {{
                    chain.plan?.groups_restricted
                      ? t('userSubscriptions.restrictedGroups')
                      : t('userSubscriptions.allGroups')
                  }}
                </dd>
              </div>
            </dl>
          </div>

          <!-- Zone 2: Parallel quota ruler bank or sculptural unlimited emblem. -->
          <div class="flex flex-col justify-center p-5 lg:px-7 lg:py-6">
            <template v-if="chain.active">
              <div
                v-if="usageWindows(chain.active).length > 0"
                :class="[
                  'grid gap-6',
                  usageWindows(chain.active).length >= 3
                    ? 'sm:grid-cols-2 xl:grid-cols-3'
                    : usageWindows(chain.active).length === 2
                      ? 'sm:grid-cols-2'
                      : 'grid-cols-1',
                ]"
              >
                <div
                  v-for="window in usageWindows(chain.active)"
                  :key="window.key"
                  class="flex min-w-0 items-center justify-between gap-4"
                >
                  <div class="flex min-w-0 flex-1 flex-col justify-between">
                    <div>
                      <span class="block text-label text-gray-600 dark:text-dark-300">
                        {{ window.label }}
                      </span>
                      <div class="mt-1.5 flex items-baseline gap-1.5 tabular-nums">
                        <span
                          class="font-serif text-2xl font-light tracking-[-0.02em] text-[color:var(--tr-color-text)]"
                        >
                          {{ formatBalanceAmount(window.used) }}
                        </span>
                        <span class="text-xs text-gray-500 dark:text-dark-400">
                          / {{ formatBalanceAmount(window.limit) }}
                        </span>
                      </div>
                    </div>
                    <div class="mt-3">
                      <div
                        class="relative h-[3px] overflow-hidden rounded-full bg-black/[0.07] dark:bg-white/[0.09]"
                      >
                        <div
                          class="absolute inset-y-0 left-0 rounded-full transition-[width,background-color] duration-layout"
                          :class="getProgressBarClass(window.used, window.limit)"
                          :style="{ width: getProgressWidth(window.used, window.limit) }"
                        />
                      </div>
                      <div
                        class="mt-1.5 flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-dark-400"
                      >
                        <span class="truncate">{{
                          window.window_start ? formatUsageWindow(chain.active, window) : ''
                        }}</span>
                        <span class="shrink-0 tabular-nums">{{
                          getUsagePercentLabel(window.used, window.limit)
                        }}</span>
                      </div>
                    </div>
                  </div>
                  <SloshGauge
                    :model-value="getQuotaPercent(window.used, window.limit)"
                    :width="44"
                    :height="72"
                    :radius="4"
                    :ticks="3"
                    :liquid-color="getQuotaLiquidColor(window.used, window.limit)"
                    :aria-label="window.label"
                    class-name="shrink-0"
                  />
                </div>
              </div>

              <div v-else class="flex items-center gap-6 py-2">
                <!-- Unlimited plans display a monumental serif infinity mark with generous negative space. -->
                <span
                  class="font-serif text-6xl font-light leading-none text-[color:var(--tr-color-text)]"
                  aria-hidden="true"
                >
                  ∞
                </span>
                <div>
                  <p class="text-base font-medium text-[color:var(--tr-color-text)]">
                    {{ t('userSubscriptions.unlimited') }}
                  </p>
                  <p class="mt-0.5 text-sm text-gray-500 dark:text-dark-400">
                    {{ t('userSubscriptions.unlimitedDesc') }}
                  </p>
                </div>
              </div>
            </template>

            <p
              v-else
              class="rounded-control bg-amber-50 px-3.5 py-2.5 text-sm text-amber-700 dark:bg-amber-500/10 dark:text-amber-300"
            >
              {{ t('userSubscriptions.pendingOnly') }}
            </p>
          </div>

          <!-- Zone 3: Dedicated vertical/horizontal action rail. -->
          <div
            class="flex items-center gap-2 border-t border-black/[0.07] px-5 py-4 dark:border-white/[0.08] lg:flex-col lg:justify-center lg:border-l lg:border-t-0 lg:px-6"
          >
            <button
              type="button"
              class="btn btn-primary btn-sm flex-1 lg:w-full lg:flex-none"
              @click="
                router.push({
                  path: '/purchase',
                  query: { tab: 'subscription', plan: String(chain.plan_id) },
                })
              "
            >
              <Icon name="refresh" size="sm" />
              {{ t('payment.renewNow') }}
            </button>
            <button
              v-if="canRevokeChain(chain)"
              type="button"
              data-testid="revoke-subscription"
              class="btn btn-danger btn-sm flex-1 lg:w-full lg:flex-none"
              :disabled="revoking"
              @click="openRevokeDialog(chain)"
            >
              <Icon name="ban" size="sm" />
              {{ t('userSubscriptions.revoke') }}
            </button>
          </div>
        </article>
      </div>
    </div>
    <ConfirmDialog
      :show="revokeTarget !== null"
      :title="t('userSubscriptions.revokeTitle')"
      :message="revokeDialogMessage"
      :confirm-text="t('userSubscriptions.revoke')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      :loading="revoking"
      @confirm="confirmRevoke"
      @cancel="closeRevokeDialog"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { getLocale } from '@/i18n'
import { useLocaleRefresh } from '@/composables/useLocaleRefresh'
import Skeleton from '@/components/common/Skeleton.vue'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { useSubscriptionStore } from '@/stores/subscriptions'
import subscriptionsAPI, { type RevokeSubscriptionResponse } from '@/api/subscriptions'
import type { SubscriptionPlan } from '@/api/payment.types'
import type { UserSubscription } from '@/api/subscriptions.types'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import SloshGauge from '@/components/common/SloshGauge.vue'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import { formatDateOnly, formatDateTimeToMinute } from '@/utils/format'
import {
  getExpirationDateRelation,
  getRemainingDurationParts,
  isOneTimeDailyQuota,
  highestQuotaExhausted,
  type RemainingDurationParts,
} from '@/utils/subscriptionQuota'

// SubscriptionsView.vue shows active and queued account subscriptions grouped into plan
// chains. Each chain presents active usage together with the final queued expiry, allowing
// renewal records to extend the displayed lifetime while the active record continues to own
// quota consumption.
//
// Quota labels choose between the next window reset and subscription expiration using the
// window duration and remaining lifetime. Exhausted active subscriptions can be revoked
// after confirmation, with the server response determining replacement and rebound-key
// feedback. Mutation failures and later refresh failures have separate handling because
// reloading state cannot undo an already completed revocation.

// PlanChain groups active and queued subscriptions for one purchased plan in the account
// list.
type PlanChain = {
  plan_id: number // Plan identity for grouping.
  plan?: SubscriptionPlan // Available plan display metadata.
  status: 'active' | 'pending' // Presence of an active record.
  starts_at: string // Earliest queued start timestamp.
  expires_at: string // Last queued expiry timestamp.
  active?: UserSubscription // Active quota-bearing subscription record.
  pending_count: number // Queued subscription record count.
  expiration: {
    primary: string // Relative expiration summary text.
    secondary: string // Precise expiration timestamp text.
  } // Relative and precise expiry labels.
}

// Page navigation, subscription state, translations, and configured balance formatting
// supply plan-chain actions and their usage presentation.
const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const subscriptionStore = useSubscriptionStore()
const { formatBalanceAmount } = useBalanceDisplay()

// subscriptions retains fetched plan records; loading tracks list retrieval while
// revokeTarget and revoking own the exhausted-subscription confirmation flow.
const subscriptions = ref<UserSubscription[]>([])
const loading = ref(true)
const revokeTarget = ref<PlanChain | null>(null)
const revoking = ref(false)

// planChains groups active and pending records by plan, orders their starts, and displays
// the last queued expiry alongside the active subscription's usage.
const planChains = computed<PlanChain[]>(() => {
  const map = new Map<number, UserSubscription[]>()
  for (const subscription of subscriptions.value) {
    if (subscription.status !== 'active' && subscription.status !== 'pending') continue
    const items = map.get(subscription.plan_id)
    if (items) {
      items.push(subscription)
    } else {
      map.set(subscription.plan_id, [subscription])
    }
  }

  return [...map.entries()]
    .map(([planId, items]) => {
      const sorted = [...items].sort(
        (a, b) => new Date(a.starts_at).getTime() - new Date(b.starts_at).getTime(),
      )
      const active = sorted.find((item) => item.status === 'active')
      const pending = sorted.filter((item) => item.status === 'pending')
      const last = sorted[sorted.length - 1]
      return {
        plan_id: planId,
        plan: active?.plan || sorted[0]?.plan,
        status: active ? ('active' as const) : ('pending' as const),
        starts_at: sorted[0].starts_at,
        expires_at: last.expires_at,
        active,
        pending_count: pending.length,
        expiration: getExpirationParts(last.expires_at),
      }
    })
    .sort((a, b) => new Date(a.expires_at).getTime() - new Date(b.expires_at).getTime())
})

// loadSubscriptions replaces the list with the current account subscriptions. Failure
// reports a localized error and retains the previously fetched records, with the loading
// flag reset after every request.
async function loadSubscriptions() {
  try {
    loading.value = true
    subscriptions.value = await subscriptionsAPI.getMySubscriptions()
  } catch (error) {
    console.error('Failed to load subscriptions:', error)
    appStore.showError(t('userSubscriptions.failedToLoad'))
  } finally {
    loading.value = false
  }
}

// getQuotaPercent computes the clamped 0..100 usage percentage for a nullable quota limit.
function getQuotaPercent(used: number, limit: number | null): number {
  if (!limit || limit <= 0) return 0
  return Math.min(100, Math.round((used / limit) * 100))
}

// getQuotaLiquidColor selects semantic liquid tint thresholds matching the progress ruler.
function getQuotaLiquidColor(used: number, limit: number | null): string {
  if (!limit || limit <= 0) return '#c96442'
  const ratio = used / limit
  if (ratio >= 0.9) return '#b53333'
  if (ratio >= 0.7) return '#b45309'
  return '#c96442'
}

// usageWindows returns positive configured daily, weekly, and monthly quota windows with
// their recorded usage and start times. Missing usage becomes zero, while absent or
// nonpositive limits omit that window.
function usageWindows(subscription: UserSubscription) {
  return [
    {
      key: 'daily',
      label: t('userSubscriptions.daily'),
      used: subscription.daily_usage_usd || 0,
      limit: subscription.daily_limit_usd,
      window_start: subscription.daily_window_start,
      hours: 24,
    },
    {
      key: 'weekly',
      label: t('userSubscriptions.weekly'),
      used: subscription.weekly_usage_usd || 0,
      limit: subscription.weekly_limit_usd,
      window_start: subscription.weekly_window_start,
      hours: 168,
    },
    {
      key: 'monthly',
      label: t('userSubscriptions.monthly'),
      used: subscription.monthly_usage_usd || 0,
      limit: subscription.monthly_limit_usd,
      window_start: subscription.monthly_window_start,
      hours: 720,
    },
  ].filter((window) => window.limit != null && window.limit > 0)
}

// canRevokeChain checks whether an active subscription has exhausted its highest configured
// quota.
function canRevokeChain(chain: PlanChain): boolean {
  return chain.active != null && highestQuotaExhausted(chain.active)
}

// revokeDialogMessage distinguishes chains with queued replacements so confirmation
// describes whether another subscription can take over after revocation.
const revokeDialogMessage = computed(() => {
  const target = revokeTarget.value
  if (!target) return ''
  if (target.pending_count > 0) {
    return t('userSubscriptions.revokeConfirmWithReplacement')
  }
  return t('userSubscriptions.revokeConfirmWithoutReplacement')
})

// openRevokeDialog selects a chain only when its active subscription is eligible for
// revocation. Busy revocations ignore new selections, keeping the confirmation target stable
// during the server operation.
function openRevokeDialog(chain: PlanChain) {
  if (revoking.value || !canRevokeChain(chain)) return
  revokeTarget.value = chain
}

// closeRevokeDialog clears the confirmation target unless a revocation is in progress.
// Keeping the target while busy lets the current request finish before the dialog can be
// dismissed.
function closeRevokeDialog() {
  if (revoking.value) return
  revokeTarget.value = null
}

// confirmRevoke revokes the selected exhausted active subscription and coordinates
// subsequent list and store refreshes. A mutation failure closes the target, reports
// failure, and reloads the list to reflect current server eligibility. Success reports the
// returned replacement information before reloading records and refreshing active
// subscription state. A later active-store refresh failure is logged separately because
// revocation already succeeded, and the busy guard resets at the end.
async function confirmRevoke() {
  const target = revokeTarget.value
  const subscriptionID = target?.active?.id
  if (!subscriptionID || revoking.value) return

  revoking.value = true
  try {
    let result: RevokeSubscriptionResponse
    try {
      result = await subscriptionsAPI.revokeExhaustedSubscription(subscriptionID)
    } catch (error) {
      console.error('Failed to revoke subscription:', error)
      revokeTarget.value = null
      appStore.showError(t('userSubscriptions.revokeFailed'))
      await loadSubscriptions()
      return
    }

    revokeTarget.value = null
    showRevokeSuccess(result)
    await loadSubscriptions()
    // Revocation has succeeded before refreshing the shared active list. Log refresh failure
    // separately so the completed subscription change retains its success feedback.
    await subscriptionStore.fetchActiveSubscriptions(true).catch((error) => {
      console.error('Failed to refresh active subscriptions after revoke:', error)
    })
  } finally {
    revoking.value = false
  }
}

// showRevokeSuccess reports whether the server activated a replacement subscription after
// revocation. Replacement feedback includes the returned rebound API-key count; a missing
// replacement ID uses the ordinary success message.
function showRevokeSuccess(result: RevokeSubscriptionResponse) {
  if (result.replacement_subscription_id != null) {
    appStore.showSuccess(
      t('userSubscriptions.revokeSuccessWithReplacement', {
        count: result.rebound_api_key_count,
      }),
    )
    return
  }
  appStore.showSuccess(t('userSubscriptions.revokeSuccess'))
}

// getProgressWidth returns a quota-bar percentage capped at one hundred. Missing or zero
// limits produce zero width, while callers pass the usage and positive limit from a visible
// window.
function getProgressWidth(used: number, limit: number | null): string {
  if (!limit || limit === 0) return '0%'
  // Clamp over-limit usage so the bar stays inside its track.
  return `${Math.min((used / limit) * 100, 100)}%`
}

// getUsagePercentLabel returns the floored quota percentage capped at one hundred. Missing
// or zero limits omit the text label, matching the card's treatment of unconfigured usage
// windows.
function getUsagePercentLabel(used: number, limit: number | null): string {
  if (!limit || limit === 0) return ''
  // Floor the capped percentage to avoid rounding nearly full usage upward.
  return `${Math.floor(Math.min((used / limit) * 100, 100))}%`
}

// getProgressBarClass colors quota usage by seventy and ninety percent thresholds. Missing
// or zero limits use neutral gray, and increasing utilization selects warning then
// exhausted-near-limit colors.
function getProgressBarClass(used: number, limit: number | null): string {
  if (!limit || limit === 0) return 'bg-gray-400'
  // Compare percentage thresholds to distinguish near-exhausted windows from earlier warnings.
  const percentage = (used / limit) * 100
  if (percentage >= 90) return 'bg-red-500'
  if (percentage >= 70) return 'bg-orange-500'
  return 'bg-green-500'
}

// getExpirationParts separates relative subscription expiry text from its precise local date
// and minute. Invalid dates use the shared formatter result alone; valid dates distinguish
// expired, today, tomorrow, and later calendar-day counts.
function getExpirationParts(expiresAt: string): {
  primary: string // Relative expiration summary text.
  secondary: string // Precise expiration timestamp text.
} {
  const now = new Date()
  const expires = new Date(expiresAt)
  const relation = getExpirationDateRelation(expires, now)
  // An invalid date has no calendar relation; retain the formatter's result as
  // the primary label so the secondary label does not repeat it.
  if (relation === null) return { primary: formatDateTimeToMinute(expires), secondary: '' }
  const date = formatDateTimeToMinute(expires)
  if (relation === 'expired')
    return { primary: t('userSubscriptions.status.expired'), secondary: date }
  if (relation === 'today') return { primary: t('common.today'), secondary: date }
  if (relation === 'tomorrow') return { primary: t('common.tomorrow'), secondary: date }
  const days = diffLocalCalendarDays(expires, now)
  return { primary: t('userSubscriptions.daysRemaining', { days }), secondary: date }
}

// getExpirationClass selects expiry emphasis using the current local calendar date. Invalid
// or elapsed timestamps use the expired color, with three-day and seven-day thresholds
// marking increasingly near expiration.
function getExpirationClass(expiresAt: string): string {
  const now = new Date()
  const expires = new Date(expiresAt)
  if (!Number.isFinite(expires.getTime()) || expires.getTime() <= now.getTime()) {
    return 'font-medium text-red-600 dark:text-red-400'
  }
  const days = diffLocalCalendarDays(expires, now)
  if (days <= 0) return 'font-medium text-red-600 dark:text-red-400'
  // Escalate expiry emphasis as the remaining local calendar days decrease.
  if (days <= 3) return 'text-red-600 dark:text-red-400'
  if (days <= 7) return 'text-orange-600 dark:text-orange-400'
  return 'text-gray-900 dark:text-dark-100'
}

// diffLocalCalendarDays counts calendar-day boundaries between valid local dates.
// Callers provide parsed valid Dates, and time-of-day differences within the same
// calendar date do not contribute to the returned whole-day count.
function diffLocalCalendarDays(target: Date, base: Date): number {
  // Compare calendar dates as UTC days so daylight-saving offsets cannot change
  // the displayed day count between local midnights.
  const targetDay = Date.UTC(target.getFullYear(), target.getMonth(), target.getDate())
  const baseDay = Date.UTC(base.getFullYear(), base.getMonth(), base.getDate())
  return Math.round((targetDay - baseDay) / (1000 * 60 * 60 * 24))
}

// formatDurationParts formats the two largest relevant duration units using the application
// locale. Day values include hours, hour values include minutes, and shorter durations show
// their remaining minutes.
function formatDurationParts(parts: RemainingDurationParts): string {
  const values: Array<[number, string]> =
    parts.days > 0
      ? [
          [parts.days, 'day'],
          [parts.hours, 'hour'],
        ]
      : parts.hours > 0
        ? [
            [parts.hours, 'hour'],
            [parts.minutes, 'minute'],
          ]
        : [[parts.minutes, 'minute']]
  return values
    .map(([value, unit]) =>
      new Intl.NumberFormat(getLocale(), { style: 'unit', unit, unitDisplay: 'narrow' }).format(
        value,
      ),
    )
    .join(' ')
}

// formatUsageWindow selects expiry or reset wording for a displayed quota window. One-time
// daily quotas use subscription expiry, and ordinary windows also use expiry when another
// full window would exceed the subscription lifetime. Otherwise the current window start and
// its fixed hour duration determine reset time. Invalid or elapsed duration calculations
// display the inactive-window label so the card avoids a negative countdown.
function formatUsageWindow(
  subscription: UserSubscription,
  window: ReturnType<typeof usageWindows>[number],
): string {
  if (window.key === 'daily' && isOneTimeDailyQuota(subscription)) {
    const parts = getRemainingDurationParts(subscription.expires_at)
    return parts
      ? t('userSubscriptions.quotaEndsIn', { time: formatDurationParts(parts) })
      : t('userSubscriptions.windowNotActive')
  }
  if (isQuotaWindowEndingAtSubscriptionExpiry(subscription, window)) {
    const parts = getRemainingDurationParts(subscription.expires_at)
    return parts
      ? t('userSubscriptions.quotaEndsIn', { time: formatDurationParts(parts) })
      : t('userSubscriptions.windowNotActive')
  }
  return t('userSubscriptions.resetIn', {
    time: formatResetTime(window.window_start, window.hours),
  })
}

// isQuotaWindowEndingAtSubscriptionExpiry reports whether another full quota window would
// overrun subscription expiry. It starts from the current window timestamp, advances one
// fixed window to the next start, then compares the end of that following window with the
// subscription expiry. The display uses this decision to describe quota ending with the
// subscription rather than promising another full reset window. Missing or invalid
// timestamps return false for ordinary reset formatting.
function isQuotaWindowEndingAtSubscriptionExpiry(
  subscription: UserSubscription,
  window: ReturnType<typeof usageWindows>[number],
): boolean {
  if (!window.window_start) return false
  const windowStart = new Date(window.window_start).getTime()
  const expiresAt = new Date(subscription.expires_at).getTime()
  if (!Number.isFinite(windowStart) || !Number.isFinite(expiresAt)) return false

  // Express quota hours as elapsed milliseconds for timestamp comparisons.
  const windowMs = window.hours * 60 * 60 * 1000
  const nextWindowStart = windowStart + windowMs
  return nextWindowStart + windowMs > expiresAt
}

// formatResetTime formats the remaining duration until a quota window resets. Missing starts
// or elapsed or invalid reset instants use the inactive-window label, and windowHours
// supplies the fixed elapsed-hour span.
function formatResetTime(windowStart: string | null, windowHours: number): string {
  if (!windowStart) return t('userSubscriptions.windowNotActive')
  const start = new Date(windowStart)
  // Reset windows advance by elapsed hours across local clock changes.
  const end = new Date(start.getTime() + windowHours * 60 * 60 * 1000)
  const parts = getRemainingDurationParts(end)
  return parts ? formatDurationParts(parts) : t('userSubscriptions.windowNotActive')
}

onMounted(() => {
  loadSubscriptions()
})
useLocaleRefresh(loadSubscriptions)
</script>
