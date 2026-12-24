import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { SubscriptionPlan } from '@/api/payment.types'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock('@/composables/useBalanceDisplay', () => ({
  useBalanceDisplay: () => ({
    formatBalanceAmount: (value: number | null | undefined) => String(value ?? ''),
  }),
}))

import SubscriptionPlanCard from '../SubscriptionPlanCard.vue'

/**
 * SubscriptionPlanCard.spec.ts checks subscription price, duration, model scope, and title
 * layout through mounted cards. Plan fixtures vary currency and stored unit representations
 * while preserving user-visible names and keeping purchase actions isolated.
 */

// mountPlanCard mounts a default plan with configurable currency and original price.
// Currency defaults to an empty string, original price is omitted by default, and overrides
// replace any default plan fields last. The group-name argument is ignored by this fixture.
const mountPlanCard = (
  _groupName: string,
  currency = '',
  originalPrice?: number,
  overrides: Partial<SubscriptionPlan> = {},
) =>
  mount(SubscriptionPlanCard, {
    props: {
      plan: {
        id: 1,
        group_id: 10,
        name: 'Pro',
        description: '',
        price: 10,
        original_price: originalPrice,
        currency,
        validity_days: 30,
        validity_unit: 'day',
        features: [],
        for_sale: true,
        sort_order: 1,
        supported_model_scopes: ['claude', 'gemini_text', 'gemini_image'],
        ...overrides,
      },
    },
  })

describe('SubscriptionPlanCard', () => {
  // A plan has no configured model-family policy. Its card must omit scope labels so the absence
  // of a restriction is not shown as a specific family selection.
  it('does not display scopes when no model family policy is configured', () => {
    const text = mountPlanCard('mixed', '', undefined, { supported_model_scopes: [] }).text()
    expect(text).not.toContain('Claude')
    expect(text).not.toContain('Gemini')
    expect(text).not.toContain('Imagen')
  })

  // A plan combines model-family restrictions from its groups. The card must display the
  // configured scope labels so the purchase presentation describes the plan's allowed families.
  it('shows configured model scopes for mixed groups', () => {
    const text = mountPlanCard('antigravity').text()

    expect(text).toContain('Claude')
    expect(text).toContain('Gemini')
    expect(text).toContain('Imagen')
  })

  // A plan with model-family deduction rates shows each family and rate on
  // the sale card, in family order.
  it('shows model-family deduction rates', () => {
    const text = mountPlanCard('openai', '', undefined, {
      group_model_family_rate_multipliers: [
        { group_id: 166, model_family: 'other', rate_multiplier: 7 },
        { group_id: 166, model_family: 'gpt', rate_multiplier: 3.5 },
        { group_id: 166, model_family: 'claude', rate_multiplier: 5 },
        { group_id: 166, model_family: 'domestic', rate_multiplier: 2 },
        { group_id: 166, model_family: 'grok', rate_multiplier: 1.5 },
      ],
    }).text()
    expect(text).toContain('payment.planCard.familyRates')
    expect(text).toContain('payment.planCard.familyGpt ×3.5')
    expect(text).toContain('payment.planCard.familyClaude ×5')
    expect(text).toContain('payment.planCard.familyDomestic ×2')
    expect(text).toContain('payment.planCard.familyGrok ×1.5')
    expect(text).toContain('payment.planCard.familyOther ×7')
    expect(text.indexOf('familyGpt')).toBeLessThan(text.indexOf('familyOther'))
  })

  // Stored plans use both singular and plural duration units. Their cards must display
  // equivalent week or month suffixes and retain the configured duration counts.
  it('renders plural validity units instead of mislabeled days', () => {
    expect(
      mountPlanCard('openai', '', undefined, { validity_days: 1, validity_unit: 'months' }).text(),
    ).toContain('/ payment.perMonth')
    expect(
      mountPlanCard('openai', '', undefined, { validity_days: 3, validity_unit: 'months' }).text(),
    ).toContain('/ 3payment.months')
    expect(
      mountPlanCard('openai', '', undefined, { validity_days: 2, validity_unit: 'weeks' }).text(),
    ).toContain('/ 2payment.weeks')
    expect(
      mountPlanCard('openai', '', undefined, { validity_days: 30, validity_unit: 'day' }).text(),
    ).toContain('/ 30payment.days')
  })

  // A plan specifies a currency for both current and original prices. The card must use that
  // currency's symbol consistently across its price and discount presentation.
  it('uses the configured currency symbol on current and original prices', () => {
    const text = mountPlanCard('openai', 'NZD', 20).text()

    expect(text).toContain('NZ$10NZD')
    expect(text).toContain('NZ$20NZD')
    expect(mountPlanCard('openai', 'CNY', 20).text()).toContain('¥10CNY')
    expect(mountPlanCard('openai').text()).toContain('$10')
  })

  // Plan titles include long Chinese, English, and unbroken text. Each title keeps its complete
  // name and tooltip while the shared pricing stylesheet supplies wrapping and row alignment.
  it.each([
    ['长中文', '企业全球加速专业订阅套餐（含高级模型与优先支持）'],
    ['长英文', 'Enterprise Global Acceleration Subscription with Priority Support'],
    ['无空格长词', 'EnterpriseGlobalAccelerationSubscriptionWithPrioritySupport1234567890'],
  ])('保留完整的%s套餐标题和提示', (_label, name) => {
    const wrapper = mountPlanCard('openai', '', undefined, { name })
    const title = wrapper.get('h3')

    expect(title.text()).toBe(name)
    expect(title.attributes('title')).toBe(name)
    expect(title.classes()).not.toContain('truncate')
    expect(title.classes()).not.toContain('line-clamp-2')
  })

  // A plan card presents its price and purchase action before its benefits. The DOM follows
  // that order so keyboard navigation and the visual comparison lead to the same selection.
  it('将标题、价格、描述和购买操作保持在独立的稳定区域', () => {
    const wrapper = mountPlanCard('openai', 'USD', undefined, {
      name: 'Enterprise Global Acceleration Subscription with Priority Support',
      price: 123.45,
      description: 'Includes advanced models and priority support.',
    })
    const title = wrapper.get('h3')
    const price = wrapper.get('.subscription-plan-amount')
    const action = wrapper.get('button')
    const description = wrapper.get('p')

    expect(title.element.parentElement?.contains(price.element)).toBe(false)
    expect(price.text()).toBe('$123.45')
    expect(
      price.element.compareDocumentPosition(action.element) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(
      action.element.compareDocumentPosition(description.element) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(description.text()).toBe('Includes advanced models and priority support.')
    expect(action.text()).toBe('payment.subscribeNow')
  })

  // A short plan name leaves the purchase action available. Selecting that action emits the
  // original plan so the parent retains its configured price, validity, and checkout behavior.
  it('选择套餐时将原始套餐交给购买流程', async () => {
    const wrapper = mountPlanCard('openai', '', undefined, { name: 'Pro', description: '' })

    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('select')).toEqual([[wrapper.props('plan')]])
  })
})
