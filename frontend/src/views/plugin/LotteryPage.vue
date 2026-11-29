<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ContentSkeleton from '@/components/common/ContentSkeleton.vue'
import { useHost } from '@/pluginHost/context'
import LotteryWheel from './lottery/LotteryWheel.vue'
import {
  isLotterySettled,
  useLottery,
  type LotteryPrize,
  type LotteryReceipt,
} from './lottery/useLottery'
import './lottery/lottery.css'

// LotteryPage.vue presents the installed lottery as an interactive prize wheel
// with wallet information, explicit odds, and draw history. The plugin controls
// every purchase and award. This page holds a server receipt until the wheel has
// landed, then announces that result without changing its amount or probability.
//
// Prize definitions are captured before submission because a following status
// refresh can contain changed configuration. The accepted receipt is matched by
// both name and normalized amount within that captured set. An unmatched receipt
// is still displayed honestly without choosing a substitute sector. Page disposal
// prevents a late receipt from restarting animation after its wheel has left.

const host = useHost()
const { t, locale } = useI18n()
const {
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
} = useLottery()
const spinning = ref(false)
const target = ref<number | null>(null)
const receipt = shallowRef<LotteryReceipt | null>(null)
const revealed = ref(false)
const wheelPrizes = shallowRef<LotteryPrize[]>([])
let active = true
const prizes = computed(() =>
  spinning.value || revealed.value ? wheelPrizes.value : (status.value?.prizes ?? []),
)
const locked = computed(
  () => spinning.value || submitting.value || loading.value || !!blockReason.value,
)
const buttonLabel = computed(() => {
  if (spinning.value) return t(pendingToken.value ? 'lottery.resuming' : 'lottery.spinning')
  if (pendingToken.value) return t('lottery.resume')
  return t(revealed.value ? 'lottery.spinAgain' : 'lottery.spin')
})
const spinHint = computed(() => {
  if (blockReason.value) return blockReason.value
  if (pendingToken.value) return t('lottery.pendingHint')
  if (status.value && status.value.free_draws > 0) return t('lottery.freeHint')
  return t('lottery.paidHint', { price: money(status.value?.price ?? '0') })
})

/** money formats a plugin decimal amount with the lottery's USD denomination. */
function money(amount: string | number): string {
  return new Intl.NumberFormat(locale.value, {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: 2,
  }).format(Number(amount))
}

/** probability formats the plugin's fractional selection odds as a percentage. */
function probability(chance: number): string {
  return new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 2 }).format(
    chance,
  )
}

/** drawDate formats Unix-second receipts in the application's configured timezone. */
function drawDate(seconds: number): string {
  return new Intl.DateTimeFormat(locale.value, {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: host.site.timezone,
  }).format(new Date(seconds * 1000))
}

/** reveal announces the accepted receipt after the wheel finishes its landing. */
function reveal(): void {
  if (!active) return
  spinning.value = false
  revealed.value = true
}

/** spin captures the wheel definition and submits one server-owned draw.
 * The busy flag covers both the request and its landing animation. Failed requests
 * stop animation while preserving the controller's unresolved transaction identity.
 * The receipt remains hidden until the matching sector finishes decelerating.
 *
 * Matching uses both award name and numeric decimal amount so equivalent monetary
 * spellings identify the same configured award. A configuration change cannot move
 * the accepted result to a new sector because the draw uses its captured prizes.
 * An unmatched receipt is revealed directly and never replaced by a client choice.
 */
async function spin(): Promise<void> {
  if (locked.value) return
  wheelPrizes.value = [...(status.value?.prizes ?? [])]
  receipt.value = null
  revealed.value = false
  target.value = null
  spinning.value = true
  const accepted = await draw()
  if (!active) return
  if (!accepted) {
    spinning.value = false
    return
  }
  receipt.value = accepted
  const prizeIndex = wheelPrizes.value.findIndex(
    (prize) =>
      prize.name === accepted.prize_name && Number(prize.amount) === Number(accepted.prize_amount),
  )
  if (prizeIndex < 0) {
    reveal()
    return
  }
  target.value = prizeIndex
}

onMounted(refresh)
onBeforeUnmount(() => {
  active = false
})
</script>

<template>
  <section class="lottery-page" :aria-busy="loading || spinning">
    <header class="lottery-heading">
      <div>
        <h1 class="page-title">{{ t('lottery.title') }}</h1>
        <p>{{ t('lottery.description') }}</p>
      </div>
      <button
        class="btn btn-secondary"
        type="button"
        :disabled="loading || spinning"
        @click="refresh"
      >
        <Icon name="refresh" size="sm" />{{ t('common.refresh') }}
      </button>
    </header>

    <p v-if="error" class="lottery-alert" role="alert">{{ error }}</p>
    <p v-if="accountError" class="lottery-alert" role="status">{{ t('lottery.accountFailed') }}</p>
    <ContentSkeleton v-if="!status && loading" variant="detail" :rows="8" />

    <template v-if="status">
      <dl class="lottery-stats">
        <div class="lottery-stat-balance"
          ><dt>{{ t('lottery.balance') }}</dt
          ><dd>{{ money(status.balance) }}</dd></div
        >
        <div
          ><dt>{{ t('lottery.price') }}</dt
          ><dd>{{ money(status.price) }}</dd></div
        >
        <div
          ><dt>{{ t('lottery.pool') }}</dt
          ><dd>{{ money(status.pool_remaining) }}</dd></div
        >
        <div
          ><dt>{{ t('lottery.today') }}</dt
          ><dd
            >{{ status.my_draws_today
            }}<small
              >/ {{ status.my_limit > 0 ? status.my_limit : t('lottery.unlimited') }}</small
            ></dd
          ></div
        >
        <div
          ><dt>{{ t('lottery.freeDraws') }}</dt
          ><dd>{{ status.free_draws }}</dd></div
        >
      </dl>

      <div class="lottery-playground">
        <section class="lottery-stage" :aria-label="t('lottery.wheelTitle')">
          <div class="lottery-stage-heading">
            <span class="lottery-stage-mark" aria-hidden="true"
              ><Icon name="sparkles" size="sm"
            /></span>
            <span>{{ t('lottery.wheelDescription') }}</span>
          </div>
          <LotteryWheel
            v-if="prizes.length"
            :prizes="prizes"
            :spinning="spinning"
            :target="target"
            :disabled="locked"
            :button-label="buttonLabel"
            @spin="spin"
            @settled="reveal"
          />
          <p v-else class="lottery-empty">{{ t('lottery.noPrizes') }}</p>
          <div class="lottery-draw-controls">
            <button
              class="btn btn-primary lottery-spin"
              type="button"
              :disabled="locked"
              @click="spin"
            >
              <Icon name="sparkles" size="sm" />{{ buttonLabel }}
            </button>
            <p class="lottery-spin-hint">{{ spinHint }}</p>
          </div>
          <div
            v-show="revealed && receipt"
            class="lottery-result"
            :class="{ 'has-result': revealed && receipt }"
            role="status"
            aria-live="polite"
            aria-atomic="true"
          >
            <template v-if="revealed && receipt">
              <Icon :name="receipt.won ? 'gift' : 'sparkles'" size="lg" />
              <div>
                <span>{{ t('lottery.result') }}</span>
                <strong>{{
                  receipt.won ? t('lottery.won', { prize: receipt.prize_name }) : receipt.prize_name
                }}</strong>
                <p>{{
                  receipt.won
                    ? t('lottery.credited', { amount: money(receipt.prize_amount) })
                    : t('lottery.noWinHint')
                }}</p>
              </div>
            </template>
          </div>
        </section>

        <aside class="lottery-prize-panel" :aria-label="t('lottery.prizes')">
          <div class="lottery-prize-heading"
            ><Icon name="gift" size="lg" /><h2>{{ t('lottery.prizes') }}</h2></div
          >
          <ol class="lottery-prize-list">
            <li
              v-for="(prize, index) in prizes"
              :key="`${index}:${prize.name}`"
              :class="{
                'is-awarded':
                  revealed &&
                  receipt &&
                  prize.name === receipt.prize_name &&
                  Number(prize.amount) === Number(receipt.prize_amount),
              }"
            >
              <span class="lottery-prize-number">{{ String(index + 1).padStart(2, '0') }}</span>
              <div
                ><span class="lottery-prize-name">{{ prize.name }}</span
                ><span class="lottery-prize-odds"
                  >{{ t('lottery.probability') }} {{ probability(prize.probability) }}</span
                ></div
              >
              <strong>{{ money(prize.amount) }}</strong>
            </li>
          </ol>
          <p class="lottery-probability-note"
            ><Icon name="infoCircle" size="sm" />{{ t('lottery.probabilityHint') }}</p
          >
          <div class="lottery-pool-summary"
            ><span>{{ t('lottery.pool') }}</span
            ><strong>{{ money(status.pool_remaining) }}</strong
            ><progress
              :value="Number(status.pool_remaining)"
              :max="Number(status.pool_cap) || 1"
              :aria-label="t('lottery.pool')"
          /></div>
        </aside>
      </div>

      <section class="lottery-history" :aria-label="t('lottery.history')">
        <div class="lottery-history-heading"
          ><h2>{{ t('lottery.history') }}</h2
          ><span>{{ history.length }}</span></div
        >
        <p v-if="historyError" class="lottery-alert" role="alert">{{
          t('lottery.historyFailed')
        }}</p>
        <p v-else-if="!history.length" class="lottery-empty">{{ t('lottery.historyEmpty') }}</p>
        <ol v-if="history.length" class="lottery-history-list">
          <li v-for="row in history" :key="row.id">
            <span
              class="lottery-history-icon"
              :class="{ 'is-win': isLotterySettled(row) && Number(row.prize_amount) > 0 }"
              ><Icon :name="Number(row.prize_amount) > 0 ? 'gift' : 'sparkles'" size="md"
            /></span>
            <div class="lottery-history-detail"
              ><strong>{{ row.prize_name }}</strong
              ><time :datetime="new Date(row.at * 1000).toISOString()">{{
                drawDate(row.at)
              }}</time></div
            >
            <span class="lottery-history-mode">{{
              row.free ? t('lottery.free') : t('lottery.paid')
            }}</span>
            <div class="lottery-history-award"
              ><strong>{{ money(row.prize_amount) }}</strong
              ><span>{{
                isLotterySettled(row) ? t('lottery.settled') : t('lottery.pending')
              }}</span></div
            >
          </li>
        </ol>
      </section>
    </template>
  </section>
</template>
