import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ProfileTrainingDataConsentCard from '@/components/user/profile/ProfileTrainingDataConsentCard.vue'
import type { User } from '@/api/identity.types'

// ProfileTrainingDataConsentCard.spec.ts checks the training-data consent
// switch with a controlled profile API and auth store. The suite covers the
// rendered consent copy and state label, saving a toggle in both directions,
// publication of the returned profile, and rollback with an error report when
// the save fails.

// Hoisted request, notification, and auth-state mocks keep the production
// component and test assertions attached to the same mutable account state.
const { updateProfileMock, showErrorMock, authStoreState } = vi.hoisted(() => ({
  updateProfileMock: vi.fn(),
  showErrorMock: vi.fn(),
  authStoreState: {
    user: null as User | null,
  },
}))

vi.mock('@/api', () => ({
  userAPI: {
    updateProfile: updateProfileMock,
  },
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStoreState,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: showErrorMock,
  }),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => {
        if (key === 'profile.trainingDataConsent.title') {
          return 'Allow data collection for model training'
        }
        if (key === 'profile.trainingDataConsent.description') {
          return 'De-identified request and response data, on by default, off stops collection.'
        }
        if (key === 'profile.trainingDataConsent.enabled') return 'On (collection allowed)'
        if (key === 'profile.trainingDataConsent.disabled') return 'Off (no collection)'
        if (key === 'common.error') return 'Error'
        return key
      },
    }),
  }
})

// createUser supplies a complete ordinary account fixture with optional
// scenario overrides. Callers replace the consent flag while retaining the
// profile fields the component publishes back into auth state.
function createUser(overrides: Partial<User> = {}): User {
  return {
    id: 5,
    username: 'alice',
    email: 'alice@example.com',
    role: 'user',
    balance: 10,
    concurrency: 2,
    api_key_limit: 0,
    status: 'active',
    allowed_groups: null,
    training_data_consent: true,
    balance_notify_enabled: true,
    balance_notify_threshold: null,
    balance_notify_extra_emails: [],
    created_at: '2026-04-20T00:00:00Z',
    updated_at: '2026-04-20T00:00:00Z',
    ...overrides,
  }
}

describe('ProfileTrainingDataConsentCard', () => {
  beforeEach(() => {
    updateProfileMock.mockReset()
    showErrorMock.mockReset()
    authStoreState.user = null
  })

  // Consent starts enabled, matching the default-on account flag. The test
  // protects the title, collection description, and on-state label shown
  // beside the switch before any interaction.
  it('renders the consent copy with the switch on by default', () => {
    const wrapper = mount(ProfileTrainingDataConsentCard, {
      props: { enabled: true },
    })

    expect(wrapper.text()).toContain('Allow data collection for model training')
    expect(wrapper.text()).toContain('De-identified request and response data')
    expect(wrapper.text()).toContain('On (collection allowed)')
    expect(wrapper.get('[role="switch"]').attributes('aria-checked')).toBe('true')
  })

  // The user turns consent off and the profile request succeeds. The test
  // protects the consent-only request payload, publication of the returned
  // profile, and the off-state label after saving.
  it('saves turning consent off and publishes the returned profile', async () => {
    const updatedUser = createUser({ training_data_consent: false })
    updateProfileMock.mockResolvedValue(updatedUser)

    const wrapper = mount(ProfileTrainingDataConsentCard, {
      props: { enabled: true },
    })

    await wrapper.get('[role="switch"]').trigger('click')
    await flushPromises()

    expect(updateProfileMock).toHaveBeenCalledWith({ training_data_consent: false })
    expect(authStoreState.user).toEqual(updatedUser)
    expect(wrapper.get('[role="switch"]').attributes('aria-checked')).toBe('false')
    expect(wrapper.text()).toContain('Off (no collection)')
    expect(showErrorMock).not.toHaveBeenCalled()
  })

  // The user turns consent back on from the disabled state. The test
  // protects the true payload so opting back in uses the same save path as
  // opting out.
  it('saves turning consent back on', async () => {
    const updatedUser = createUser({ training_data_consent: true })
    updateProfileMock.mockResolvedValue(updatedUser)

    const wrapper = mount(ProfileTrainingDataConsentCard, {
      props: { enabled: false },
    })

    expect(wrapper.get('[role="switch"]').attributes('aria-checked')).toBe('false')

    await wrapper.get('[role="switch"]').trigger('click')
    await flushPromises()

    expect(updateProfileMock).toHaveBeenCalledWith({ training_data_consent: true })
    expect(authStoreState.user).toEqual(updatedUser)
    expect(wrapper.get('[role="switch"]').attributes('aria-checked')).toBe('true')
    expect(showErrorMock).not.toHaveBeenCalled()
  })

  // The profile request rejects after the switch moved optimistically. The
  // test protects rollback to the previous consent value and the error
  // report, so the page never shows consent as changed when saving failed.
  it('rolls the switch back and reports the error when saving fails', async () => {
    updateProfileMock.mockRejectedValue(new Error('save failed'))

    const wrapper = mount(ProfileTrainingDataConsentCard, {
      props: { enabled: true },
    })

    await wrapper.get('[role="switch"]').trigger('click')
    await flushPromises()

    expect(updateProfileMock).toHaveBeenCalledWith({ training_data_consent: false })
    expect(wrapper.get('[role="switch"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.text()).toContain('On (collection allowed)')
    expect(showErrorMock).toHaveBeenCalledWith('save failed')
    expect(authStoreState.user).toBeNull()
  })
})
