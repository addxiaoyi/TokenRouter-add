import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import HelAxisAccountView from '../HelAxisAccountView.vue'

// HelAxisAccountView.spec.ts exercises account management through the rendered
// page with authenticated HTTP calls replaced at their API boundary. Connected
// devices and funding load together, and revocation requires an explicit
// confirmation before the page refreshes its server-owned state.

// mocks provide deterministic API responses and capture the shared success
// notification without mounting unrelated application navigation or stores.
const mocks = vi.hoisted(() => ({
  grants: vi.fn(),
  quota: vi.fn(),
  revoke: vi.fn(),
  success: vi.fn(),
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    locale: { value: 'en' },
    t: (key: string, params?: Record<string, unknown>) =>
      params ? key + ':' + JSON.stringify(params) : key,
  }),
}))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showSuccess: mocks.success }) }))
vi.mock('@/api/helaxisAccount', () => ({
  listHelAxisAccountGrants: mocks.grants,
  getHelAxisAccountQuota: mocks.quota,
  revokeHelAxisAccountGrant: mocks.revoke,
}))

// grant and quota represent one permanent installation and its current funding
// snapshot, including an effective subscription with an independent expiry.
const grant = {
  id: 17,
  name: 'helAxis account',
  status: 'active',
  created_at: '2026-12-25T12:00:00Z',
  last_used_at: null,
  expires_at: null,
}
const quota = {
  balance: 12.5,
  unit: 'USD',
  subscriptions: [{ id: 3, name: 'Monthly', remaining: 40, expires_at: '2027-01-25T12:00:00Z' }],
}

/** mountAccount retains the real confirmation component while replacing shell
 * presentation and its hold-button gesture with deterministic test buttons.
 * Confirmation and cancellation still reach the page through component events.
 */
function mountAccount() {
  return mount(HelAxisAccountView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        BaseDialog: {
          props: ['show'],
          template: '<section v-if="show" role="dialog"><slot /><slot name="footer" /></section>',
        },
        HoldButton: {
          props: ['label', 'disabled'],
          emits: ['hold'],
          template:
            '<button data-confirm :disabled="disabled" @click="$emit(\'hold\')">{{ label }}</button>',
        },
      },
    },
  })
}

beforeEach(() => {
  vi.resetAllMocks()
  mocks.grants.mockResolvedValue([grant])
  mocks.quota.mockResolvedValue(quota)
  mocks.revoke.mockResolvedValue(undefined)
})

describe('HelAxis account management', () => {
  // A signed-in owner inspects funding, cancels a device removal, then confirms
  // the same removal. The page refreshes grants only after server acceptance.
  it('loads permanent grants and revokes only after confirmation', async () => {
    const view = mountAccount()
    expect(view.get('[role="status"]').attributes('aria-busy')).toBe('true')
    await flushPromises()

    expect(view.text()).toContain('12.5 USD')
    expect(view.text()).toContain('Monthly')
    expect(view.text()).toContain('helaxisAccount.permanent')
    await view.get('button.btn-danger').trigger('click')
    expect(view.find('[role="dialog"]').exists()).toBe(true)
    expect(mocks.revoke).not.toHaveBeenCalled()
    await view.get('[role="dialog"] button.btn-secondary').trigger('click')
    expect(view.find('[role="dialog"]').exists()).toBe(false)
    expect(mocks.revoke).not.toHaveBeenCalled()

    mocks.grants.mockResolvedValue([])
    await view.get('button.btn-danger').trigger('click')
    await view.get('[data-confirm]').trigger('click')
    await flushPromises()

    expect(mocks.revoke).toHaveBeenCalledWith(17)
    expect(view.text()).toContain('helaxisAccount.empty')
    expect(view.find('[role="dialog"]').exists()).toBe(false)
    expect(mocks.success).toHaveBeenCalledWith(
      'helaxisAccount.revoked:{"device":"helAxis account"}',
    )
    view.unmount()
  })

  // An unavailable account read displays retry feedback. A subsequent successful
  // request restores the device list and balance through the same page entry.
  it('recovers from a failed account read through retry', async () => {
    mocks.grants.mockRejectedValueOnce(new Error('offline'))
    const view = mountAccount()
    await flushPromises()
    expect(view.get('[role="alert"]').text()).toContain('helaxisAccount.loadFailed')
    await view.get('button.btn-secondary').trigger('click')
    await flushPromises()
    expect(view.find('[role="alert"]').exists()).toBe(false)
    expect(view.text()).toContain('helAxis account')
    expect(view.text()).toContain('12.5 USD')
    view.unmount()
  })

  // A failed revoke preserves the selected device for another confirmation.
  // Successful retry removes it and clears the previously visible action error.
  it('retains confirmation after a failed revoke and supports retry', async () => {
    mocks.revoke.mockRejectedValueOnce(new Error('temporarily unavailable'))
    const view = mountAccount()
    await flushPromises()
    await view.get('button.btn-danger').trigger('click')
    await view.get('[data-confirm]').trigger('click')
    await flushPromises()
    expect(view.get('[role="alert"]').text()).toContain('helaxisAccount.revokeFailed')
    expect(view.find('[role="dialog"]').exists()).toBe(true)
    mocks.grants.mockResolvedValue([])
    await view.get('[data-confirm]').trigger('click')
    await flushPromises()
    expect(view.find('[role="alert"]').exists()).toBe(false)
    expect(view.text()).toContain('helaxisAccount.empty')
    view.unmount()
  })
})
