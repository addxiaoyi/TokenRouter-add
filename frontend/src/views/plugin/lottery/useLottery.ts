import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { HostRequestError } from '@tokenflux/tokenrouter-plugin-sdk'
import { useHost } from '@/pluginHost/context'

// useLottery.ts owns the lottery page's status, history, and draw submission.
// The installed plugin remains responsible for price, eligibility, random selection,
// and wallet settlement. A successful submission publishes its receipt before
// refreshing account information, so a failed refresh cannot turn a completed draw
// into another payable attempt.
//
// Each unresolved submission retains its UUID for the next explicit retry. Only a
// receipt or a definitive plugin rejection retires that identity. The page prevents
// overlapping refreshes and draws, and its scope cancels pending requests when the
// mounted plugin leaves. Animation completion belongs to the page presentation.
// History restores pending identities after remounting; only won and lost states
// confirm completion because the plugin can set settled before paying an award.

/** LotteryPrize describes one server-configured award and its selection probability. */
export interface LotteryPrize {
  name: string
  amount: string
  probability: number
}

/** LotteryStatus describes the current wallet, pool, limits, and configured prizes. */
export interface LotteryStatus {
  balance: string
  free_draws: number
  my_draws_today: number
  my_limit: number
  pool_cap: string
  pool_remaining: string
  price: string
  prizes: LotteryPrize[]
}

/** LotteryReceipt identifies the award selected and settled by the installed plugin. */
export interface LotteryReceipt {
  won: boolean
  prize_name: string
  prize_amount: string
  free: boolean
}

/** LotteryHistoryRow describes a recorded attempt including settlement and purchase mode. */
export interface LotteryHistoryRow {
  id: string
  prize_name: string
  prize_amount: string
  free: boolean
  // The plugin can set this flag before credit succeeds; status owns completion.
  settled: boolean
  status: string
  at: number
}

/** LotteryHistory carries the plugin's current page of recorded draw receipts. */
interface LotteryHistory {
  rows: LotteryHistoryRow[]
  next_cursor: string
}

/** isLotterySettled reports completion from the plugin's final draw status.
 * The plugin also uses settled during intermediate bookkeeping. A pending record
 * therefore remains unconfirmed in the presentation even when that flag is true.
 */
export function isLotterySettled(row: LotteryHistoryRow): boolean {
  return row.status === 'won' || row.status === 'lost'
}

/** useLottery coordinates authenticated lottery reads and one unresolved draw identity.
 * Call during setup beneath PluginMount. The returned draw method resolves only a
 * server receipt; uncertain failures keep the token for an explicit retry, while
 * balance, pool, and daily-limit rejections permit a fresh future attempt.
 *
 * Status refresh cannot overlap submission. Wallet refresh failures remain separate
 * from the receipt because settlement already belongs to the plugin. Scope disposal
 * aborts reads and submissions and prevents late responses from updating this page.
 * The caller keeps presentation controls locked until its wheel animation finishes.
 */
export function useLottery() {
  const host = useHost()
  const { t } = useI18n()
  const status = shallowRef<LotteryStatus | null>(null)
  const history = shallowRef<LotteryHistoryRow[]>([])
  const loading = ref(false)
  const submitting = ref(false)
  const error = ref('')
  const historyError = ref(false)
  const accountError = ref(false)
  const pendingToken = ref('')
  const payoutBlocked = ref(false)
  const requests = new AbortController()
  const dailyLimitReached = computed(
    () =>
      !!status.value &&
      status.value.my_limit > 0 &&
      status.value.my_draws_today >= status.value.my_limit,
  )
  const blockReason = computed(() => {
    if (payoutBlocked.value) return t('lottery.payoutBlocked')
    if (pendingToken.value) return ''
    if (!status.value) return t('lottery.unavailable')
    if (historyError.value) return t('lottery.historyFailed')
    if (dailyLimitReached.value) return t('lottery.dailyLimit')
    if (Number(status.value.pool_remaining) <= 0) return t('lottery.poolEmpty')
    if (status.value.free_draws <= 0 && Number(status.value.balance) < Number(status.value.price)) {
      return t('lottery.insufficientBalance')
    }
    if (!status.value.prizes.length) return t('lottery.noPrizes')
    return ''
  })

  /** refresh reloads status and history and restores an unfinished draw after remounting.
   * Concurrent calls and active submissions reuse the current presentation. Individual
   * read failures retain their previous values and expose independent retry feedback.
   * A successful status read permits another explicit attempt after quota maintenance.
   *
   * History contains account-prefixed transaction identities. Matching a pending
   * record recovers its original token before another purchase can begin, while a
   * final history state retires a token settled outside this mount. Missing history
   * keeps an existing token because its absence does not prove the draw failed.
   */
  async function refresh(): Promise<void> {
    if (loading.value || submitting.value || requests.signal.aborted) return
    loading.value = true
    error.value = ''
    historyError.value = false
    const [current, records] = await Promise.allSettled([
      host.request<LotteryStatus>('GET', '/status', { signal: requests.signal }),
      host.request<LotteryHistory>('GET', '/history', { signal: requests.signal }),
    ])
    if (requests.signal.aborted) return
    if (current.status === 'fulfilled') {
      status.value = current.value
      payoutBlocked.value = false
    } else error.value = t('lottery.loadFailed')
    if (records.status === 'fulfilled') {
      history.value = records.value.rows
      const prefix = `${host.user.value?.id}:`
      const previous = history.value.find((row) => row.id === prefix + pendingToken.value)
      if (previous && isLotterySettled(previous)) pendingToken.value = ''
      if (!pendingToken.value) {
        // Resume the persisted pending transaction so refreshing cannot replace an
        // already charged draw with a fresh purchase and a different wallet key.
        const pending = history.value.find(
          (row) => row.status === 'pending' && row.id.startsWith(prefix),
        )
        if (pending) pendingToken.value = pending.id.slice(prefix.length)
      }
    } else historyError.value = true
    loading.value = false
  }

  /** draw submits or resumes one plugin draw and returns its settled receipt.
   * Calls while another submission or refresh is active return null. Unknown errors
   * preserve the UUID, so retrying asks for the same transaction instead of paying
   * for a new draw. Only explicit plugin refusals clear the pending identity.
   *
   * A received receipt clears the token before account and status refreshes begin.
   * Their failures report stale information separately and never reopen submission.
   * Cancellation stops this page's publication while the plugin owns settlement;
   * returning to the page reads the plugin's history rather than assuming failure.
   */
  async function draw(): Promise<LotteryReceipt | null> {
    if (submitting.value || loading.value || requests.signal.aborted || blockReason.value)
      return null
    submitting.value = true
    error.value = ''
    accountError.value = false
    pendingToken.value ||= crypto.randomUUID()
    let receipt: LotteryReceipt
    try {
      receipt = await host.request<LotteryReceipt>('POST', '/draw', {
        body: { token: pendingToken.value },
        signal: requests.signal,
      })
    } catch (failure) {
      if (requests.signal.aborted) return null
      const code = failure instanceof HostRequestError ? failure.code : ''
      const refusal = {
        INSUFFICIENT_BALANCE: 'insufficientBalance',
        DAILY_LIMIT_REACHED: 'dailyLimit',
        POOL_EXHAUSTED: 'poolEmpty',
      }[code]
      payoutBlocked.value = code === 'LIMIT_EXCEEDED'
      if (refusal) pendingToken.value = ''
      const retryMessage = payoutBlocked.value
        ? 'payoutBlocked'
        : failure instanceof HostRequestError && failure.status === 429
          ? 'rateLimited'
          : 'drawUncertain'
      error.value = t(`lottery.${refusal || retryMessage}`)
      submitting.value = false
      return null
    }
    if (requests.signal.aborted) return null
    pendingToken.value = ''
    submitting.value = false
    await Promise.all([
      refresh(),
      host.refreshAccount().catch(() => {
        if (!requests.signal.aborted) accountError.value = true
      }),
    ])
    return requests.signal.aborted ? null : receipt
  }

  onScopeDispose(() => requests.abort())
  return {
    status,
    history,
    loading,
    submitting,
    error,
    historyError,
    accountError,
    pendingToken,
    blockReason,
    refresh,
    draw,
  }
}
