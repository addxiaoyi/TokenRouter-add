<template>
  <article
    class="card card-hover subscription-plan-card"
    :class="{
      'subscription-plan-current border-t-2 border-t-primary-500': isRenewal,
      'border-t-2 border-t-primary-500/70': !isRenewal && (featured || Boolean(discountText)),
    }"
  >
    <div class="subscription-plan-heading">
      <h3 :title="plan.name" class="subscription-plan-title">{{ plan.name }}</h3>
      <span v-if="isRenewal" class="subscription-plan-badge inline-flex items-center gap-1">
        <Icon name="badge" size="xs" :animate-on-hover="false" />
        {{ t('payment.planCard.current') }}
      </span>
      <span
        v-else-if="discountText"
        class="badge-success shrink-0 rounded-compact px-2 py-1 text-xs font-semibold"
      >
        <ShinyText
          :text="discountText"
          color="currentColor"
          shine-color="#ffffff"
          :speed="2.0"
          :delay="3.0"
          :shine-width="48"
          :softness="0.75"
          direction="right"
          pause-on-hover
        />
      </span>
    </div>

    <div class="subscription-plan-price">
      <span class="subscription-plan-amount">{{ planCurrencySymbol }}{{ plan.price }}</span>
      <span v-if="plan.currency" class="text-xs text-gray-500 dark:text-dark-400">{{
        plan.currency
      }}</span>
      <span class="text-sm text-gray-500 dark:text-dark-400">/ {{ validitySuffix }}</span>
      <span
        v-if="plan.original_price"
        class="text-sm text-gray-400 line-through dark:text-dark-500"
      >
        {{ planCurrencySymbol }}{{ plan.original_price
        }}<template v-if="plan.currency"> {{ plan.currency }}</template>
      </span>
    </div>

    <button
      type="button"
      :class="[
        'btn subscription-plan-action rounded-full',
        isRenewal ? 'btn-secondary' : 'btn-primary',
      ]"
      @click="emit('select', plan)"
    >
      {{ isRenewal ? t('payment.renewNow') : t('payment.subscribeNow') }}
    </button>

    <div class="subscription-plan-details">
      <p
        v-if="plan.description"
        class="break-words text-sm leading-relaxed text-gray-500 dark:text-dark-400"
      >
        {{ plan.description }}
      </p>

      <!-- Quota ledgers use hairline top rules and classical serif figures instead of boxed tiles. -->
      <dl v-if="quotaItems.length > 0" :class="['grid gap-4', quotaGridClass]">
        <div
          v-for="item in quotaItems"
          :key="item.key"
          class="min-w-0 border-t border-black/[0.07] pt-2.5 dark:border-white/[0.08]"
        >
          <dt class="truncate text-xs text-gray-500 dark:text-dark-400">{{ item.label }}</dt>
          <dd
            class="mt-1 truncate font-serif text-lg font-normal tabular-nums text-[color:var(--tr-color-text)]"
          >
            {{ item.value }}
          </dd>
        </div>
      </dl>
      <div
        v-else
        class="flex items-center gap-3.5 border-t border-black/[0.07] pt-3 dark:border-white/[0.08]"
      >
        <span
          class="font-serif text-3xl font-light leading-none text-[color:var(--tr-color-text)]"
          aria-hidden="true"
          >∞</span
        >
        <div class="min-w-0">
          <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('payment.planCard.quota') }}</p>
          <p class="text-sm font-medium text-[color:var(--tr-color-text)]">
            {{ t('payment.planCard.unlimited') }}
          </p>
        </div>
      </div>

      <!-- Allowed model families. -->
      <div v-if="modelScopeLabels.length > 0" class="flex flex-wrap items-center gap-2">
        <span class="mr-1 text-xs text-gray-500 dark:text-dark-400">{{
          t('payment.planCard.models')
        }}</span>
        <span
          v-for="scope in modelScopeLabels"
          :key="scope"
          class="rounded-compact border border-gray-200 px-1.5 py-0.5 text-xs font-medium text-gray-600 dark:border-dark-600 dark:text-dark-200"
        >
          {{ scope }}
        </span>
      </div>

      <!-- Model-family deduction rates for the exclusive bucket. -->
      <div v-if="familyRateItems.length > 0" class="flex flex-wrap items-center gap-2">
        <span class="mr-1 text-xs text-gray-500 dark:text-dark-400">{{
          t('payment.planCard.familyRates')
        }}</span>
        <span
          v-for="item in familyRateItems"
          :key="item.key"
          class="rounded-compact border border-gray-200 px-1.5 py-0.5 text-xs font-medium text-gray-600 dark:border-dark-600 dark:text-dark-200"
        >
          {{ item.label }} ×{{ item.rate }}
        </span>
      </div>

      <!-- Plan feature list. -->
      <ul v-if="plan.features.length > 0" class="space-y-3">
        <li v-for="feature in plan.features" :key="feature" class="flex items-start gap-2">
          <span
            class="mt-1 flex h-4 w-4 shrink-0 items-center justify-center text-gray-900 dark:text-dark-100"
          >
            <Icon name="check" size="xs" :stroke-width="3" :animate-on-hover="false" />
          </span>
          <span class="text-sm text-gray-600 dark:text-dark-200">{{ feature }}</span>
        </li>
      </ul>
    </div>
  </article>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'
import ShinyText from '@/components/common/ShinyText.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { SubscriptionPlan } from '@/api/payment.types'
import type { UserSubscription } from '@/api/subscriptions.types'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import { currencySymbol } from '@/utils/payment/currency'
import { planValiditySuffix } from '@/utils/payment/validity'

/**
 * SubscriptionPlanCard.vue presents a selectable subscription with price, duration, quota
 * periods, and supported model families. Existing active subscriptions mark the card as a
 * renewal, while plans without positive quota limits display the unlimited state in the
 * shared card layout.
 */

const props = defineProps<{
  plan: SubscriptionPlan // displayed subscription plan
  activeSubscriptions?: UserSubscription[] // current user subscription records
  featured?: boolean // elevates the card subtly inside PricingPlans scale layout
}>()
const emit = defineEmits<{
  select: [plan: SubscriptionPlan] // requested subscription plan selection
}>()
const { t } = useI18n()
const { formatBalanceAmount } = useBalanceDisplay()
const planCurrencySymbol = computed(() => currencySymbol(props.plan.currency || 'USD'))

// Card presentation derives renewal, discount, quota, and duration from props; the parent owns
// any selected plan and purchase side effects.
const isRenewal = computed(
  () =>
    props.activeSubscriptions?.some((s) => s.plan_id === props.plan.id && s.status === 'active') ??
    false,
)

const discountText = computed(() => {
  if (!props.plan.original_price || props.plan.original_price <= 0) return ''
  const pct = Math.round((1 - props.plan.price / props.plan.original_price) * 100)
  return pct > 0 ? `-${pct}%` : ''
})

/**
 * formatPlanQuota displays quota in the account balance unit with integer or two-decimal
 * precision.
 */
function formatPlanQuota(value: number | null | undefined): string {
  const amount = Number(value)
  return formatBalanceAmount(value, { fractionDigits: Number.isInteger(amount) ? 0 : 2 })
}

/**
 * hasPlanQuota reports whether a configured subscription quota is positive.
 */
function hasPlanQuota(value: number | null | undefined): boolean {
  return value != null && value > 0
}

// Only periods with positive quota limits enter this list; an empty list selects the unlimited
// presentation in the template.
const quotaItems = computed(() => {
  const windows = [
    { key: 'daily', label: t('payment.planCard.dailyLimit'), limit: props.plan.daily_limit_usd },
    { key: 'weekly', label: t('payment.planCard.weeklyLimit'), limit: props.plan.weekly_limit_usd },
    {
      key: 'monthly',
      label: t('payment.planCard.monthlyLimit'),
      limit: props.plan.monthly_limit_usd,
    },
  ]
  return windows
    .filter((item) => hasPlanQuota(item.limit))
    .map((item) => ({ key: item.key, label: item.label, value: formatPlanQuota(item.limit) }))
})

// Quota blocks divide the row according to the number of configured periods, keeping each
// available quota equally readable.
const quotaGridClass = computed(() => {
  if (quotaItems.value.length === 1) return 'grid-cols-1'
  if (quotaItems.value.length === 2) return 'grid-cols-2'
  return 'grid-cols-3'
})

// Model scope labels turn configured family identifiers into readable names while unknown
// identifiers remain visible on the plan card.
const MODEL_SCOPE_LABELS: Record<string, string> = {
  claude: 'Claude',
  gemini_text: 'Gemini',
  gemini_image: 'Imagen',
}

const modelScopeLabels = computed(() => {
  // Group policies supply these model-family restrictions, so the card keeps unknown scope
  // codes visible when no label is configured.
  const scopes = props.plan.supported_model_scopes
  if (!scopes || scopes.length === 0) return []
  return scopes.map((s) => MODEL_SCOPE_LABELS[s] || s)
})

// Family deduction rates render in family display order, deduplicated when
// several covered groups share the same family rate.
const FAMILY_ORDER = ['gpt', 'claude', 'domestic', 'grok', 'other'] as const
const FAMILY_LABEL_KEYS: Record<string, string> = {
  gpt: 'payment.planCard.familyGpt',
  claude: 'payment.planCard.familyClaude',
  domestic: 'payment.planCard.familyDomestic',
  grok: 'payment.planCard.familyGrok',
  other: 'payment.planCard.familyOther',
}

const familyRateItems = computed(() => {
  const seen = new Set<string>()
  const items: Array<{ key: string; label: string; rate: string; order: number }> = []
  for (const entry of props.plan.group_model_family_rate_multipliers || []) {
    const rate = Number(entry.rate_multiplier)
    if (!Number.isFinite(rate) || rate <= 0) continue
    const key = `${entry.model_family}:${rate}`
    if (seen.has(key)) continue
    seen.add(key)
    items.push({
      key,
      label: FAMILY_LABEL_KEYS[entry.model_family]
        ? t(FAMILY_LABEL_KEYS[entry.model_family])
        : entry.model_family,
      rate: String(rate),
      order: FAMILY_ORDER.indexOf(entry.model_family as (typeof FAMILY_ORDER)[number]),
    })
  }
  return items.sort((a, b) => a.order - b.order)
})

const validitySuffix = computed(() => {
  return planValiditySuffix(props.plan, t)
})
</script>
