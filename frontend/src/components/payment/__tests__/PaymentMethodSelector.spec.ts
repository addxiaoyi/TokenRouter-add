import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PaymentMethodSelector from '@/components/payment/PaymentMethodSelector.vue'
import alipayIcon from '@/assets/icons/alipay.svg'
import wxpayIcon from '@/assets/icons/wxpay.svg'
import stripeIcon from '@/assets/icons/stripe.svg'
import airwallexIcon from '@/assets/icons/airwallex.svg'
import paymentIcon from '@/assets/icons/payment.svg'

/**
 * PaymentMethodSelector.spec.ts verifies custom method labels, fee formatting, bounded rotary
 * dial presentation, wallet icon resolution, emerald active markers, and wheel navigation.
 * Supplied options exercise built-in aliases, unavailable gateways, and large custom lists
 * without requiring backend checkout state.
 */

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, fallback?: string) => fallback ?? key,
  }),
}))

describe('PaymentMethodSelector', () => {
  // A large collection of custom methods supplies long display labels. The orbital wheel caps
  // its medallions at twelve, so the overflow roster appears with every method reachable and
  // each label bounded with truncation so additional methods never widen the checkout workbench.
  it('bounds large custom method collections across the station roster and orbital dial', () => {
    const methods = Array.from({ length: 14 }, (_, index) => ({
      type: `custom_${index}`,
      display_name: `CUSTOM_PAYMENT_METHOD_${index}`,
      fee_fixed: 0,
      fee_rate: 0,
      available: true,
    }))

    const wrapper = mount(PaymentMethodSelector, {
      props: {
        selected: 'custom_0',
        methods,
      },
    })

    const grid = wrapper.get('[data-testid="payment-method-grid"]')
    expect(grid.classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-1', 'max-h-60']))
    expect(wrapper.findAll('[data-testid="payment-dial-node"]')).toHaveLength(12)

    const buttons = grid.findAll('button')
    expect(buttons).toHaveLength(methods.length)
    expect(buttons.every((button) => button.classes().includes('min-w-0'))).toBe(true)
    expect(
      buttons.every((button, index) => button.attributes('title') === methods[index].display_name),
    ).toBe(true)
    expect(
      wrapper
        .findAll('[data-testid="payment-method-label"]')
        .every((label) => label.classes().includes('truncate')),
    ).toBe(true)
  })

  // Method plates include fixed and percentage fees for the docked method. Their fee label
  // must stay visible beside the rotary dial control.
  it('keeps fixed and percentage fee labels visible on the detail plate', () => {
    const wrapper = mount(PaymentMethodSelector, {
      props: {
        selected: 'custom_fee',
        methods: [
          {
            type: 'custom_fee',
            display_name: 'Custom Pay',
            fee_fixed: 1.5,
            fee_rate: 2,
            available: true,
          },
        ],
      },
    })

    expect(wrapper.text()).toContain('payment.fee ¥1.50 + 2%')
  })

  // An administrator-defined EasyPay method supplies a custom display name. The detail plate
  // must show that configured name rather than exposing the internal code.
  it('shows the configured display name for custom EasyPay methods', () => {
    const wrapper = mount(PaymentMethodSelector, {
      props: {
        selected: 'ldc',
        methods: [
          { type: 'ldc', display_name: 'LDC Pay', fee_fixed: 0, fee_rate: 0, available: true },
        ],
      },
    })

    expect(wrapper.text()).toContain('LDC Pay')
    expect(wrapper.text()).not.toContain('ldc')
    expect(wrapper.text()).not.toContain('payment.methods.ldc')
  })

  // Built-in aliases share bundled wallet artwork, while unknown codes containing wallet names
  // fall back to the generic icon. The selected medallion reports its pressed state and the
  // detail plate shows the emerald check marker.
  it.each([
    ['alipay', alipayIcon],
    ['alipay_direct', alipayIcon],
    ['wxpay', wxpayIcon],
    ['wxpay_direct', wxpayIcon],
    ['stripe', stripeIcon],
    ['airwallex', airwallexIcon],
    ['card_alipay', paymentIcon],
  ])('shows the correct icon and green check for %s', (type, icon) => {
    const wrapper = mount(PaymentMethodSelector, {
      props: {
        selected: type,
        methods: [{ type, fee_fixed: 0, fee_rate: 0, available: true }],
      },
    })

    const node = wrapper.get('[data-testid="payment-dial-node"]')
    expect(node.attributes('aria-pressed')).toBe('true')
    expect(node.get('img').attributes('src')).toBe(icon)
    const plate = wrapper.get('[data-testid="payment-method-plate"]')
    expect(plate.get('img').attributes('src')).toBe(icon)
    expect(plate.get('[data-animated-icon="check"]').classes()).toEqual(
      expect.arrayContaining(['text-emerald-700', 'dark:text-emerald-400']),
    )
    expect(wrapper.find('[data-testid="dial-prev"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="dial-next"]').exists()).toBe(false)
  })

  // A typical checkout offers four methods, all seated on the dial. The selector must not
  // repeat them in a second list, and the plate names only the selected method once.
  it('names the selected method once without a duplicate roster when the dial seats every method', () => {
    const wrapper = mount(PaymentMethodSelector, {
      props: {
        selected: 'wxpay',
        methods: [
          { type: 'alipay', fee_fixed: 0, fee_rate: 0, available: true },
          { type: 'wxpay', display_name: 'WeChat Pay', fee_fixed: 0, fee_rate: 0, available: true },
          { type: 'stripe', fee_fixed: 0.3, fee_rate: 2.9, available: true },
          { type: 'epusdt', fee_fixed: 0, fee_rate: 0, available: true },
        ],
      },
    })

    expect(wrapper.find('[data-testid="payment-method-grid"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="payment-dial-node"]')).toHaveLength(4)
    expect(wrapper.get('[data-testid="payment-method-active-label"]').text()).toBe('WeChat Pay')
    expect(wrapper.text().split('WeChat Pay')).toHaveLength(2)
  })

  // Stepping the rotary dial via stepper controls, keyboard arrows, or orbital medallions skips
  // disabled gateways cleanly and emits the expected selected or cleared payment method code.
  it('steps across available channels via dial steppers, keyboard arrows, and medallions', async () => {
    const wrapper = mount(PaymentMethodSelector, {
      props: {
        selected: 'alipay',
        methods: [
          { type: 'alipay', fee_fixed: 0, fee_rate: 0, available: true },
          { type: 'wxpay', fee_fixed: 0, fee_rate: 0, available: false },
          { type: 'stripe', fee_fixed: 0.3, fee_rate: 2.9, available: true },
        ],
      },
    })

    await wrapper.get('[data-testid="dial-next"]').trigger('click')
    expect(wrapper.emitted('select')?.[0]).toEqual(['stripe'])

    await wrapper.setProps({ selected: 'stripe' })
    await wrapper.get('[data-testid="payment-dial"]').trigger('keydown', { key: 'ArrowLeft' })
    expect(wrapper.emitted('select')?.[1]).toEqual(['alipay'])

    await wrapper.setProps({ selected: 'alipay' })
    const medallions = wrapper.findAll('[data-testid="payment-dial-node"]')
    await medallions[0].trigger('click')
    expect(wrapper.emitted('select')?.[2]).toEqual([''])
  })
})
