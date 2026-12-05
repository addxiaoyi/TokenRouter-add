<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { HostRequestError } from '@tokenflux/tokenrouter-plugin-sdk'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import ContentSkeleton from '@/components/common/ContentSkeleton.vue'
import { useHost } from '@/pluginHost/context'

// PartnerSubscribePage.vue presents the installed partner plugin's retail offers
// and confirms wallet purchases before creating their purchase tokens. Discovery
// and PluginMount still authorize the page; the plugin retains ownership of
// prices, wallet debits, subscription grants, and purchase history.
//
// One mount owns its cancellation signal and unfinished purchase tokens. Declining
// confirmation leaves that map untouched and sends no purchase request. An unknown
// purchase outcome retains its token for an explicit retry, while a completed
// purchase releases the token before refreshing presentation. A refresh failure
// therefore reports stale presentation separately from a failed purchase and does
// not invite the user to repeat a purchase that the server already completed.

/** Offer describes the partner plugin's wallet price and retail entitlements. */
interface Offer {
  plan_id: number // General subscription plan identifier.
  exclusive_plan_id?: number // Paired exclusive plan identifier.
  name: string // Plugin-configured display name.
  price: string // Decimal wallet debit amount.
  validity_days: number // Subscription validity in days.
  current: boolean // Current tier presentation flag.
  perks?: string[] // Plugin-configured entitlement descriptions.
  general_quota?: string // Decimal general monthly quota.
  exclusive_quota?: string // Decimal exclusive quota allowance.
  exclusive_monthly_cap?: string // Decimal usable monthly allowance.
}

/** Subscription describes an existing plugin subscription and its activation dates. */
interface Subscription {
  plan_id: number // Granted subscription plan identifier.
  plan_name: string // Granted subscription display name.
  starts_unix: number // Unix activation seconds.
  expires_unix: number // Unix expiration seconds.
  status: string // Plugin subscription lifecycle state.
}

/** Storefront carries the plugin's account balance, offers, and current subscriptions. */
interface Storefront {
  balance: string // Decimal account wallet balance.
  offers: Offer[] // Plugin-configured purchase options.
  subscriptions: Subscription[] // Existing account subscription records.
}

/** PurchaseRow describes one server-recorded purchase without exposing its token. */
interface PurchaseRow {
  at: number // Unix purchase creation seconds.
  plan_name: string // Recorded purchase plan name.
  price: string // Decimal recorded wallet debit.
  status: string // Completed, pending, or void purchase.
}

// The installed storefront classifies subscription validity beyond this threshold as annual billing.
const ANNUAL_THRESHOLD_DAYS = 60

// The mounted capability scopes all requests to the partner plugin and account.
// Presentation refreshes share a signal; tokens survive uncertain outcomes only
// within this mount, matching the installed storefront's existing recovery scope.
const host = useHost()
const { t, te, locale } = useI18n()
const storefront = shallowRef<Storefront | null>(null)
const history = shallowRef<PurchaseRow[]>([])
const selected = shallowRef<Offer | null>(null)
const annual = ref(false)
const loading = ref(true)
const purchasing = ref(false)
const failure = ref('')
const refreshFailed = ref(false)
const accountRefreshPending = ref(false)
const historyFailed = ref(false)
const lifetime = new AbortController()
const tokens = reactive(new Map<number, string>())
const retail = computed(() => storefront.value?.offers.filter(isRetail) ?? [])
const offers = computed(() =>
  retail.value.filter((offer) => {
    const isAnnual = offer.validity_days > ANNUAL_THRESHOLD_DAYS
    return isAnnual === annual.value
  }),
)
const subscriptions = computed(() => {
  const ids = new Set(retail.value.flatMap((offer) => [offer.plan_id, offer.exclusive_plan_id]))
  return storefront.value?.subscriptions.filter((row) => ids.has(row.plan_id)) ?? []
})
const confirmation = computed(() =>
  selected.value
    ? t('partnerPurchase.confirmMessage', {
        name: selected.value.name,
        amount: wallet(selected.value.price),
        days: selected.value.validity_days,
      })
    : '',
)

/** isRetail identifies offers paired with the plugin's exclusive subscription plan. */
function isRetail(offer: Offer): boolean {
  return typeof offer.exclusive_plan_id === 'number' && offer.exclusive_plan_id > 0
}

/** wallet formats the amount using the host's configured wallet unit symbol.
 * Display uses two decimal places. Purchase requests retain the selected plan ID
 * so the plugin calculates the actual debit from its original decimal price.
 */
function wallet(amount: string): string {
  return `${host.site.balanceUnitSymbol}${Number(amount).toLocaleString(locale.value, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`
}

/** features preserves the installed storefront's structured quota and retail benefits.
 * Quota amounts remain dollar-denominated entitlements supplied by the plugin;
 * wallet formats the separate purchase debit. Perks supply the configured concurrency.
 */
function features(offer: Offer): string[] {
  const entries: string[] = []
  if (offer.general_quota) {
    entries.push(t('partnerPurchase.generalQuota', { amount: offer.general_quota }))
  }
  if (offer.exclusive_quota) {
    entries.push(
      t('partnerPurchase.exclusiveQuota', {
        amount: offer.exclusive_quota,
        monthly: offer.exclusive_monthly_cap ?? offer.exclusive_quota,
      }),
    )
  }
  const concurrency = offer.perks
    ?.map((perk) => perk.match(/^(?:并发上限|Concurrency limit)\s*:?\s*(.+)$/i)?.[1]?.trim())
    .find((value): value is string => Boolean(value))
  if (concurrency) {
    entries.push(t('partnerPurchase.concurrencyLimit', { count: concurrency }))
  }
  entries.push(t('partnerPurchase.failover'), t('partnerPurchase.freeGroup'))
  return entries
}

/** statusLabel translates known plugin lifecycle states and preserves unknown values. */
function statusLabel(status: string): string {
  const key = `partnerPurchase.status.${status}`
  return te(key) ? t(key) : status
}

/** date formats plugin Unix seconds in the host's configured timezone. */
function date(seconds: number): string {
  // Plugin timestamps use seconds; browser dates require milliseconds.
  return new Date(seconds * 1000).toLocaleString(locale.value, { timeZone: host.site.timezone })
}

/** readStorefront refreshes account offers and retains the last successful response.
 * A completed read publishes only while this mount remains active. Request failures
 * propagate to refresh for presentation alongside the independently loaded history.
 */
async function readStorefront(): Promise<void> {
  const next = await host.request<Storefront>('GET', '/status', { signal: lifetime.signal })
  if (!lifetime.signal.aborted) storefront.value = next
}

/** readHistory refreshes purchase records through the mount's cancellation signal.
 * A completed response replaces history only while the page remains mounted;
 * refresh presents read failures separately from purchase results.
 */
async function readHistory(): Promise<void> {
  const next = await host.request<{ rows: PurchaseRow[] }>('GET', '/history', {
    signal: lifetime.signal,
  })
  if (!lifetime.signal.aborted) history.value = next.rows
}

/** refresh reloads offers, history, and any pending host account balance refresh.
 * Calls are serialized by the page's loading and purchase controls. Cancellation
 * during unmount leaves the departing page's presentation unchanged.
 */
async function refresh(includeAccount = accountRefreshPending.value): Promise<void> {
  loading.value = true
  const [statusRead, historyRead, accountRead] = await Promise.allSettled([
    readStorefront(),
    readHistory(),
    includeAccount ? host.refreshAccount() : Promise.resolve(),
  ])
  if (lifetime.signal.aborted) return
  accountRefreshPending.value = includeAccount && accountRead.status === 'rejected'
  refreshFailed.value = statusRead.status === 'rejected' || accountRefreshPending.value
  historyFailed.value = historyRead.status === 'rejected'
  loading.value = false
}

/** choose opens confirmation for one offer without issuing a wallet request.
 * Purchase controls and the pending guard keep that selection fixed until the
 * current debit finishes.
 */
function choose(offer: Offer): void {
  if (purchasing.value) return
  failure.value = ''
  selected.value = offer
}

/** cancel closes confirmation while its wallet request has yet to start.
 * An active purchase keeps the dialog visible until its response or unmount
 * resolves the page's purchase state.
 */
function cancel(): void {
  if (!purchasing.value) selected.value = null
}

/** buy submits the confirmed offer with one token per unfinished purchase.
 * The server owns idempotent wallet debits and entitlement grants. An uncertain
 * response retains the token for an explicit resume; insufficient balance releases
 * it because the plugin reports that the purchase could not be funded.
 *
 * A successful response clears confirmation and token ownership before refreshing
 * offers, history, and the account. Those reads cannot turn a completed purchase
 * into a purchase failure. Unmount aborts this mount's work and the scoped host
 * prevents later callbacks from issuing requests under another account.
 */
async function buy(): Promise<void> {
  const offer = selected.value
  if (!offer || purchasing.value) return
  purchasing.value = true
  const token = tokens.get(offer.plan_id) ?? crypto.randomUUID()
  tokens.set(offer.plan_id, token)
  try {
    await host.request('POST', '/buy', {
      body: { plan_id: offer.plan_id, token },
      signal: lifetime.signal,
    })
    if (lifetime.signal.aborted) return
    // Release the completed purchase before refreshing balances, so a read failure
    // cannot retain a resumable token or present the completed debit as unsuccessful.
    tokens.delete(offer.plan_id)
    selected.value = null
    host.toast.success(t('partnerPurchase.success'))
    await refresh(true)
  } catch (error) {
    if (lifetime.signal.aborted) return
    if (error instanceof HostRequestError && error.code === 'INSUFFICIENT_BALANCE') {
      tokens.delete(offer.plan_id)
      failure.value = t('partnerPurchase.insufficient')
    } else {
      // Keep the original token when server completion is uncertain; the next
      // explicitly confirmed attempt resumes the purchase rather than creating another.
      failure.value = t('partnerPurchase.failed')
    }
    selected.value = null
  } finally {
    purchasing.value = false
  }
}

onMounted(() => {
  void refresh()
})
onBeforeUnmount(() => {
  // Abort page-owned work before releasing the selected offer so an outstanding
  // purchase response cannot refresh or report success through this departing mount.
  lifetime.abort()
  selected.value = null
})
</script>

<template>
  <section class="partner-page" :aria-busy="loading || purchasing">
    <header class="partner-heading">
      <h1>{{ t('partnerPurchase.title') }}</h1>
      <p>{{ t('partnerPurchase.description') }}</p>
    </header>
    <ContentSkeleton v-if="loading && !storefront" :rows="4" />
    <div v-else class="partner-main">
      <p v-if="refreshFailed" class="partner-error" role="alert">
        {{ t('partnerPurchase.refreshFailed') }}
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="loading || purchasing"
          @click="refresh()"
        >
          {{ t('common.retry') }}
        </button>
      </p>
      <template v-if="storefront">
        <div class="sub-toggle" role="group" :aria-label="t('partnerPurchase.period')">
          <button
            type="button"
            class="sub-toggle-btn"
            :class="{ 'sub-toggle-active': !annual }"
            :aria-pressed="!annual"
            @click="annual = false"
          >
            {{ t('partnerPurchase.monthly') }}
          </button>
          <button
            type="button"
            class="sub-toggle-btn"
            :class="{ 'sub-toggle-active': annual }"
            :aria-pressed="annual"
            @click="annual = true"
          >
            {{ t('partnerPurchase.annual') }}
          </button>
        </div>
        <div v-if="offers.length" class="sub-grid">
          <article v-for="offer in offers" :key="offer.plan_id" class="sub-card">
            <h2 class="sub-tier">{{ offer.name }}</h2>
            <span v-if="offer.current" class="partner-badge">{{
              t('partnerPurchase.current')
            }}</span>
            <p class="sub-price">
              <span class="sub-price-amount">{{ wallet(offer.price) }}</span>
              <span>{{ t('partnerPurchase.days', { days: offer.validity_days }) }}</span>
            </p>
            <button
              type="button"
              class="btn btn-primary"
              :disabled="purchasing || loading"
              @click="choose(offer)"
            >
              {{
                t(
                  tokens.has(offer.plan_id)
                    ? 'partnerPurchase.resume'
                    : offer.current
                      ? 'partnerPurchase.renew'
                      : 'partnerPurchase.buy',
                )
              }}
            </button>
            <ul class="sub-features">
              <li v-for="(perk, index) in features(offer)" :key="index">{{ perk }}</li>
            </ul>
          </article>
        </div>
        <p v-else class="partner-muted">{{ t('partnerPurchase.empty') }}</p>
        <div class="partner-stats">
          <div>
            <p class="partner-label">{{ t('partnerPurchase.balance') }}</p>
            <p class="partner-value">{{ wallet(storefront.balance) }}</p>
          </div>
        </div>
        <h2 class="partner-subtitle">{{ t('partnerPurchase.subscriptions') }}</h2>
        <ul v-if="subscriptions.length" class="partner-subs">
          <li
            v-for="subscription in subscriptions"
            :key="`${subscription.plan_id}:${subscription.starts_unix}`"
          >
            <strong>{{ subscription.plan_name }}</strong>
            <span>{{ statusLabel(subscription.status) }}</span>
            <span>{{ t('partnerPurchase.until', { date: date(subscription.expires_unix) }) }}</span>
          </li>
        </ul>
        <p v-else class="partner-muted">{{ t('partnerPurchase.noSubscriptions') }}</p>
        <p v-if="failure" class="partner-error" role="alert">{{ failure }}</p>
        <h2 class="partner-subtitle">{{ t('partnerPurchase.history') }}</h2>
        <p v-if="historyFailed" class="partner-error" role="alert">{{
          t('partnerPurchase.historyFailed')
        }}</p>
        <ul v-else-if="history.length" class="partner-history">
          <li v-for="(row, index) in history" :key="index">
            <span>{{ date(row.at) }}</span>
            <span>{{ row.plan_name }}</span>
            <span>{{ wallet(row.price) }}</span>
            <span>{{ statusLabel(row.status) }}</span>
          </li>
        </ul>
        <p v-else class="partner-muted">{{ t('partnerPurchase.noHistory') }}</p>
      </template>
    </div>
    <ConfirmDialog
      :show="selected !== null"
      :title="t('partnerPurchase.confirmTitle')"
      :message="confirmation"
      :confirm-text="t('partnerPurchase.confirm')"
      :loading="purchasing"
      trap-focus
      @confirm="buy"
      @cancel="cancel"
    />
  </section>
</template>
