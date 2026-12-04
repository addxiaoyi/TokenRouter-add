import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PaymentQRCodeView from '../PaymentQRCodeView.vue'

// PaymentQRCodeView.spec.ts verifies route-query safety and countdown fallbacks on
// the standalone payment checkout view. Mocked route parameters exercise untrusted
// payment URLs and malformed expiry strings without contacting real payment gateways
// or drawing onto a browser canvas.

// Shared route and store mocks let each case supply isolated query parameters while
// observing navigation and polling behavior without real network requests.
const mocks = vi.hoisted(() => ({
  query: {} as Record<string, string>,
  push: vi.fn(),
  pollOrderStatus: vi.fn(),
  cancelOrder: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { template: '<div><slot /></div>' },
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: mocks.query }),
  useRouter: () => ({ push: mocks.push }),
}))

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({ pollOrderStatus: mocks.pollOrderStatus }),
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: { cancelOrder: mocks.cancelOrder },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({ showError: mocks.showError }),
}))

vi.mock('qrcode', () => ({
  default: { toCanvas: vi.fn().mockResolvedValue(undefined) },
}))

// mountView mounts PaymentQRCodeView with a lightweight AppLayout slot stub so tests
// inspect checkout controls without bootstrapping the full navigation shell.
function mountView() {
  return mount(PaymentQRCodeView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
      },
    },
  })
}

describe('PaymentQRCodeView', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.clearAllMocks()
    mocks.query = {}
    mocks.pollOrderStatus.mockResolvedValue(null)
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  // An untrusted route link supplies a javascript: pay_url query parameter instead of
  // an HTTP checkout destination. The component rejects the unsafe scheme and does not
  // render a clickable external payment anchor.
  it('rejects non-HTTP pay_url query values to prevent executable href injection', async () => {
    mocks.query = {
      order_id: '42',
      pay_url: 'javascript:alert(1)',
    }
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('a').exists()).toBe(false)
    wrapper.unmount()
  })

  // A route link supplies an HTTPS pay_url alongside a malformed expires_at timestamp.
  // The component renders the sanitized checkout link with noopener noreferrer and falls
  // back to the thirty-minute countdown instead of displaying NaN:NaN.
  it('renders safe HTTPS pay_url and falls back to 30:00 on invalid expires_at', async () => {
    mocks.query = {
      order_id: '42',
      pay_url: 'https://pay.example.com/checkout/42',
      expires_at: 'not-a-valid-date',
    }
    const wrapper = mountView()
    await flushPromises()

    const link = wrapper.find('a')
    expect(link.exists()).toBe(true)
    expect(link.attributes('href')).toBe('https://pay.example.com/checkout/42')
    expect(link.attributes('rel')).toBe('noopener noreferrer')
    expect(wrapper.text()).toContain('30:00')
    expect(wrapper.text()).not.toContain('NaN')
    wrapper.unmount()
  })
})
