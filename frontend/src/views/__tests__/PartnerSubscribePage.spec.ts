import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import PartnerSubscribePage from '../plugin/PartnerSubscribePage.vue'
import partnerPurchase from '@/i18n/locales/en/partnerPurchase'

// PartnerSubscribePage.spec.ts exercises wallet purchase admission through the
// native confirmation boundary. A scoped host fixture supplies offers and records
// requests, so cancellation, uncertain purchase recovery, and post-purchase read
// failures can be checked without sending wallet mutations to a live installation.

// The fixture separates purchase writes from presentation refreshes so each case
// can fail one operation without changing the plugin's other response contracts.
const fixture = vi.hoisted(() => ({
  request: vi.fn(),
  purchase: vi.fn(),
  refreshAccount: vi.fn(),
  success: vi.fn(),
}))
vi.mock('@/pluginHost/context', () => ({
  useHost: () => ({
    request: fixture.request,
    refreshAccount: fixture.refreshAccount,
    site: { balanceUnitSymbol: '$', timezone: 'UTC' },
    toast: { success: fixture.success },
  }),
}))

/** mountPage mounts the subscription page with a controllable confirmation surface.
 * The stub retains the dialog's accept and cancel events while omitting animation
 * and focus handling, which belong to the shared dialog's own tests.
 */
async function mountPage() {
  const wrapper = mount(PartnerSubscribePage, {
    global: {
      plugins: [
        createI18n({
          legacy: false,
          locale: 'en',
          messages: { en: { partnerPurchase, common: { retry: 'Retry' } } },
        }),
      ],
      stubs: {
        ContentSkeleton: true,
        ConfirmDialog: {
          name: 'ConfirmDialog',
          props: ['show', 'message', 'loading'],
          emits: ['confirm', 'cancel'],
          template: `<div v-if="show" role="dialog">
            <p>{{ message }}</p>
            <button :disabled="loading" @click="$emit('confirm')">Accept</button>
            <button :disabled="loading" @click="$emit('cancel')">Cancel</button>
          </div>`,
        },
      },
    },
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.resetAllMocks()
  fixture.purchase.mockResolvedValue({ plan_name: 'X20' })
  fixture.refreshAccount.mockResolvedValue(undefined)
  fixture.request.mockImplementation((method, path, options) => {
    if (method === 'POST' && path === '/buy') return fixture.purchase(options)
    if (path === '/history') return Promise.resolve({ rows: [] })
    return Promise.resolve({
      balance: '100.00',
      subscriptions: [],
      offers: [
        {
          plan_id: 7,
          exclusive_plan_id: 8,
          name: 'X20',
          price: '39.90',
          validity_days: 30,
          current: false,
          general_quota: '30.00',
          exclusive_quota: '370.00',
          exclusive_monthly_cap: '200.00',
          perks: ['并发上限 10'],
        },
        {
          plan_id: 15,
          exclusive_plan_id: 16,
          name: 'X20 Annual',
          price: '399.00',
          validity_days: 365,
          current: false,
          perks: [],
        },
      ],
    })
  })
})

describe('partner subscription purchase confirmation', () => {
  // Retail quotas arrive as structured fields rather than display-ready perks.
  // The storefront retains those entitlements and visibly identifies the selected period.
  it('renders structured quotas and the selected billing period', async () => {
    const wrapper = await mountPage()
    expect(wrapper.get('.sub-features').text()).toContain('General quota $30.00/month')
    expect(wrapper.get('.sub-features').text()).toContain('Exclusive quota $370.00')
    expect(wrapper.get('.sub-features').text()).toContain('monthly usable $200.00')
    expect(wrapper.get('.sub-features').text()).toContain('Concurrency limit 10')
    expect(wrapper.get('.sub-toggle-active').text()).toBe('Monthly')
    await wrapper.get('.sub-toggle button:last-child').trigger('click')
    expect(wrapper.get('.sub-toggle-active').text()).toBe('Annual')
    wrapper.unmount()
  })

  // Selecting an offer opens a question showing its wallet amount and duration.
  // Declining closes the question without invoking the plugin's purchase endpoint.
  it('cancels before any purchase request', async () => {
    const wrapper = await mountPage()
    await wrapper.get('article button').trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain('$39.90')
    expect(wrapper.get('[role="dialog"]').text()).toContain('30 days')
    expect(fixture.purchase).not.toHaveBeenCalled()
    await wrapper.get('[role="dialog"] button:last-child').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(fixture.purchase).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  // A confirmed purchase encounters an uncertain transport failure before its
  // response arrives. A second explicit confirmation reuses the original token.
  it('resumes an uncertain purchase with the same token', async () => {
    fixture.purchase.mockRejectedValueOnce(new Error('Connection closed'))
    const wrapper = await mountPage()
    await wrapper.get('article button').trigger('click')
    await wrapper.get('[role="dialog"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('article button').text()).toBe('Resume purchase')
    await wrapper.get('article button').trigger('click')
    expect(fixture.purchase).toHaveBeenCalledTimes(1)
    await wrapper.get('[role="dialog"] button').trigger('click')
    await flushPromises()
    expect(fixture.purchase).toHaveBeenCalledTimes(2)
    expect(fixture.purchase.mock.calls[1][0].body).toEqual(fixture.purchase.mock.calls[0][0].body)
    expect(fixture.success).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  // The plugin confirms the purchase while account presentation cannot refresh.
  // The page reports the read failure separately and releases the completed token.
  it('preserves purchase success when the balance refresh fails', async () => {
    fixture.refreshAccount.mockRejectedValueOnce(new Error('Refresh failed'))
    const wrapper = await mountPage()
    await wrapper.get('article button').trigger('click')
    await wrapper.get('[role="dialog"] button').trigger('click')
    await flushPromises()
    expect(fixture.success).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Completed purchases remain saved.')
    expect(wrapper.get('article button').text()).toBe('Buy now')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(fixture.purchase).toHaveBeenCalledTimes(1)
    expect(fixture.refreshAccount).toHaveBeenCalledTimes(1)
    await wrapper.get('.partner-error button').trigger('click')
    await flushPromises()
    expect(fixture.refreshAccount).toHaveBeenCalledTimes(2)
    expect(wrapper.find('.partner-error').exists()).toBe(false)
    wrapper.unmount()
  })

  // Switching periods selects the annual offer from the same server response.
  // Confirmation and the purchase request both retain that offer's exact identity.
  it('confirms the annual amount and submits its own plan', async () => {
    const wrapper = await mountPage()
    await wrapper.get('.sub-toggle button:last-child').trigger('click')
    await wrapper.get('article button').trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain('$399.00')
    expect(wrapper.get('[role="dialog"]').text()).toContain('365 days')
    await wrapper.get('[role="dialog"] button').trigger('click')
    await flushPromises()
    expect(fixture.purchase.mock.calls[0][0].body.plan_id).toBe(15)
    wrapper.unmount()
  })

  // A confirmed debit remains pending while another confirmation event arrives.
  // Unmount aborts the original request and suppresses its late success presentation.
  it('admits one pending purchase and aborts it when leaving', async () => {
    let finishPurchase!: () => void
    fixture.purchase.mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          finishPurchase = resolve
        }),
    )
    const wrapper = await mountPage()
    await wrapper.get('article button').trigger('click')
    const dialog = wrapper.findComponent({ name: 'ConfirmDialog' })
    dialog.vm.$emit('confirm')
    dialog.vm.$emit('confirm')
    await flushPromises()
    expect(fixture.purchase).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[role="dialog"] button').attributes('disabled')).toBeDefined()
    const signal = fixture.purchase.mock.calls[0][0].signal as AbortSignal
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    finishPurchase()
    await flushPromises()
    expect(fixture.success).not.toHaveBeenCalled()
    expect(fixture.refreshAccount).not.toHaveBeenCalled()
  })
})
