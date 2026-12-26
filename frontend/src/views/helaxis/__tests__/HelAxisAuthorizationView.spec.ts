import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, reactive } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import HelAxisAuthorizationView from '../HelAxisAuthorizationView.vue'
import type { HelAxisAuthorizationRequest } from '@/api/helaxisAuthorization.types'

// HelAxisAuthorizationView.spec.ts exercises signed-in device consent through the routed page.
// The rendered model preview and explicit group selection must determine the approved group,
// and consent copy must name the requesting client with its key lifetime.

const mocks = vi.hoisted(() => ({
  approve: vi.fn(),
  availableGroups: vi.fn(),
  review: vi.fn(),
}))
const route = reactive({ query: { user_code: 'abcd-efgh' } })

vi.mock('vue-router', async (original) => ({
  ...(await original<typeof import('vue-router')>()),
  useRoute: () => route,
}))
vi.mock('vue-i18n', async (original) => ({
  ...(await original<typeof import('vue-i18n')>()),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key,
    locale: { value: 'en' },
  }),
}))
vi.mock('@/api/helaxisAuthorization', () => ({
  approveHelAxisAuthorization: mocks.approve,
  getHelAxisAuthorizationRequest: mocks.review,
}))
vi.mock('@/api/groups', () => ({ getAvailable: mocks.availableGroups }))

const review: HelAxisAuthorizationRequest = {
  client_name: 'helAxis',
  user_code: 'ABCD-EFGH',
  expires_at: '2026-12-21T09:00:00Z',
  key_lifetime_days: 30,
  groups: [
    {
      id: 23,
      name: 'standard',
      display_name: 'Personal models',
      rate_multiplier: 1.25,
      routing_only: false,
      available: true,
      models: ['gpt-scenario'],
      model_protocols: { 'gpt-scenario': ['openai_responses'] },
    },
    {
      id: 24,
      name: 'images',
      display_name: 'Images only',
      rate_multiplier: 1,
      routing_only: false,
      available: false,
      unavailable_reason: 'no-chat-models',
      models: [],
      model_protocols: {},
    },
  ],
}

const GroupSelect = defineComponent({
  props: {
    modelValue: { type: Number, default: null },
    options: { type: Array, default: () => [] },
    disabled: { type: Boolean, default: false },
  },
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    return () =>
      h(
        'div',
        (props.options as Array<{ value: number; label: string; disabled?: boolean }>).map(
          (option) =>
            h(
              'button',
              {
                type: 'button',
                'data-group-id': option.value,
                disabled: props.disabled || option.disabled,
                onClick: () => emit('update:modelValue', option.value),
              },
              option.label,
            ),
        ),
      )
  },
})

// mountAuthorization keeps the route and consent form live while replacing only the application shell and picker chrome.
function mountAuthorization() {
  return mount(HelAxisAuthorizationView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        Icon: true,
        Select: GroupSelect,
      },
    },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  route.query.user_code = 'abcd-efgh'
  mocks.review.mockResolvedValue(review)
  mocks.availableGroups.mockResolvedValue([{ id: 23, name: 'standard' }])
  mocks.approve.mockResolvedValue({ status: 'approved', group: review.groups[0] })
})

describe('HelAxis desktop authorization', () => {
  // A signed-in user reads the current models, chooses an eligible personal group, and confirms the device request.
  it('previews models and approves the selected personal group', async () => {
    const view = mountAuthorization()
    await flushPromises()

    expect(view.find('button[data-group-id="24"]').attributes('disabled')).toBeDefined()
    await view.get('button[data-group-id="23"]').trigger('click')
    await flushPromises()

    expect(view.text()).toContain('gpt-scenario')
    await view.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.approve).toHaveBeenCalledWith({ user_code: 'ABCD-EFGH', group_id: 23 })
    expect(view.text()).toContain('helaxisAuthorization.approved')
    view.unmount()
  })

  // A Magpie request names Magpie (not helAxis) and discloses its 365-day key lifetime.
  it('renders Magpie consent copy with the 365-day lifetime', async () => {
    mocks.review.mockResolvedValue({ ...review, client_name: 'Magpie', key_lifetime_days: 365 })
    const view = mountAuthorization()
    await flushPromises()

    expect(view.text()).toContain('helaxisAuthorization.title:{"client":"Magpie"}')
    expect(view.text()).toContain('helaxisAuthorization.approve:{"client":"Magpie"}')
    expect(view.text()).toContain('"days":365')
    expect(view.text()).not.toContain('"client":"helAxis"')
    view.unmount()
  })

  // When no current personal group has a supported chat model, consent remains unavailable.
  it('keeps approval disabled when every personal group lacks chat models', async () => {
    mocks.review.mockResolvedValue({ ...review, groups: [review.groups[1]] })
    mocks.availableGroups.mockResolvedValue([{ id: 24, name: 'images' }])
    const view = mountAuthorization()
    await flushPromises()

    expect(view.text()).toContain('helaxisAuthorization.noChatGroups')
    expect(view.get('form button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(mocks.approve).not.toHaveBeenCalled()
    view.unmount()
  })

  // HelAxis account approval covers the user's current group catalogue without selecting one group.
  it('approves permanent account scope and keeps the browser response credential-free', async () => {
    mocks.review.mockResolvedValue({
      ...review,
      key_lifetime_days: 0,
      account_scoped: true,
    })
    mocks.approve.mockResolvedValue({ status: 'approved', account_scoped: true })
    const view = mountAuthorization()
    await flushPromises()

    expect(view.text()).toContain('helaxisAuthorization.accountScopeDescription')
    expect(view.text()).toContain('helaxisAuthorization.permanentGrant')
    expect(view.get('form button[type="submit"]').attributes('disabled')).toBeUndefined()
    await view.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.approve).toHaveBeenCalledWith({
      user_code: 'ABCD-EFGH',
      account_scoped: true,
    })
    expect(view.text()).toContain('helaxisAuthorization.accountApproved')
    expect(view.text()).not.toContain('helaxisAuthorization.approved:{')
    view.unmount()
  })

  // An account grant remains available when every group is temporarily disabled.
  // The empty catalogue can be refreshed after account permissions return.
  it('approves account scope while the current group catalogue is empty', async () => {
    mocks.review.mockResolvedValue({
      ...review,
      key_lifetime_days: 0,
      account_scoped: true,
      groups: [],
    })
    mocks.approve.mockResolvedValue({ status: 'approved', account_scoped: true })
    const view = mountAuthorization()
    await flushPromises()

    expect(view.text()).toContain('helaxisAuthorization.accountNoGroups')
    expect(view.get('form button[type="submit"]').attributes('disabled')).toBeUndefined()
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.approve).toHaveBeenCalledWith({
      user_code: 'ABCD-EFGH',
      account_scoped: true,
    })
    expect(view.text()).toContain('helaxisAuthorization.accountApproved')
    view.unmount()
  })
})
