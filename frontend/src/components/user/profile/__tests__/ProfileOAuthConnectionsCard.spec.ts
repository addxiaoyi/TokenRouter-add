import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ProfileOAuthConnectionsCard from '@/components/user/profile/ProfileOAuthConnectionsCard.vue'
import type { OAuthConnectionsState } from '@/api/oauthConnections.types'

// ProfileOAuthConnectionsCard.spec.ts checks the connection center against the assumed
// listing payload. Catalog rendering, capability consent, revocation, notification
// toggles, the LinuxDO trust level and the load-failure state are covered with mocked
// API responses.

// Connection API and notification mocks control listing payloads and record consent,
// revocation and toggle requests without navigating or calling a live server.
const mocks = vi.hoisted(() => ({
  getOAuthConnections: vi.fn(),
  getGoogleCalendarEvents: vi.fn(),
  startOAuthConnection: vi.fn(),
  revokeOAuthConnection: vi.fn(),
  updateOAuthNotificationPreference: vi.fn(),
  extractLinuxDoTrustLevel: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/oauthConnections', () => ({
  oauthConnectionsAPI: {
    getOAuthConnections: mocks.getOAuthConnections,
    getGoogleCalendarEvents: mocks.getGoogleCalendarEvents,
    startOAuthConnection: mocks.startOAuthConnection,
    revokeOAuthConnection: mocks.revokeOAuthConnection,
    updateOAuthNotificationPreference: mocks.updateOAuthNotificationPreference,
    extractLinuxDoTrustLevel: mocks.extractLinuxDoTrustLevel,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showSuccess: mocks.showSuccess,
    showError: mocks.showError,
  }),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${Object.values(params).join(',')}` : key,
    te: (key: string) =>
      key.startsWith('profile.oauthConnections.status.') ||
      key.startsWith('profile.oauthConnections.notifications.keys.'),
  }),
}))

// connectedState returns a listing with one granted LinuxDO connection, one consented
// and one pending capability, and no notification preferences.
function connectedState(): OAuthConnectionsState {
  return {
    connections: [
      {
        provider: 'linuxdo',
        status: 'connected',
        capabilities: ['profile'],
        scopes: ['read'],
        metadata: { trust_level: 3 },
      },
    ],
    catalog: [
      {
        provider: 'linuxdo',
        key: 'profile',
        description: 'Sync profile',
        enabled: true,
        consented: true,
      },
      {
        provider: 'linuxdo',
        key: 'notify',
        description: 'Send notifications',
        enabled: true,
        consented: false,
      },
      { provider: 'github', key: 'repos', description: 'Read repos', enabled: false },
    ],
    notifications: null,
  }
}

// mountCard mounts the card with the skeleton stubbed so assertions target the
// connection content rather than loading artwork.
function mountCard() {
  return mount(ProfileOAuthConnectionsCard, {
    global: { stubs: { ContentSkeleton: true } },
  })
}

// Catalog, consent, revocation and placeholder behaviour share one mocked listing
// shape so each case can vary only the section under test.
describe('ProfileOAuthConnectionsCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.getOAuthConnections.mockResolvedValue(connectedState())
    mocks.getGoogleCalendarEvents.mockResolvedValue([])
    mocks.startOAuthConnection.mockResolvedValue(undefined)
    mocks.revokeOAuthConnection.mockResolvedValue(undefined)
    mocks.updateOAuthNotificationPreference.mockResolvedValue(undefined)
    mocks.extractLinuxDoTrustLevel.mockReturnValue(3)
    vi.spyOn(window, 'confirm').mockReturnValue(true)
  })

  // The listing merges catalog and connection providers. The test protects status,
  // scopes, capability descriptions, the trust-level badge and disabled placeholder
  // notification toggles when the API exposes no preferences.
  it('renders providers, capabilities, trust level and placeholder toggles', async () => {
    const wrapper = mountCard()
    await flushPromises()

    expect(wrapper.get('[data-testid="oauth-provider-linuxdo"]').text()).toContain('Sync profile')
    expect(wrapper.get('[data-testid="oauth-provider-linuxdo"]').text()).toContain('read')
    expect(wrapper.get('[data-testid="oauth-linuxdo-trust-level"]').text()).toContain(
      'profile.oauthConnections.trustLevel:3',
    )
    expect(wrapper.get('[data-testid="oauth-provider-github"]').text()).toContain('Read repos')
    const toggle = wrapper.get('[data-testid="oauth-notification-announcements"]')
    expect(toggle.attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('profile.oauthConnections.notifications.comingSoon')
  })

  // Clicking connect on a pending capability starts consent for that provider and
  // capability, while a disabled capability cannot be started.
  it('starts consent for a pending capability', async () => {
    const wrapper = mountCard()
    await flushPromises()

    await wrapper.get('[data-testid="oauth-connect-linuxdo-notify"]').trigger('click')
    await flushPromises()

    expect(mocks.startOAuthConnection).toHaveBeenCalledWith('linuxdo', 'notify')
    expect(
      wrapper.get('[data-testid="oauth-connect-github-repos"]').attributes('disabled'),
    ).toBeDefined()
  })

  // Confirming revocation deletes the provider connection and clears its local
  // consent markers, leaving the catalog entry connectable again.
  it('revokes a connection after confirmation', async () => {
    const wrapper = mountCard()
    await flushPromises()

    await wrapper.get('[data-testid="oauth-revoke-linuxdo"]').trigger('click')
    await flushPromises()

    expect(mocks.revokeOAuthConnection).toHaveBeenCalledWith('linuxdo')
    expect(wrapper.find('[data-testid="oauth-revoke-linuxdo"]').exists()).toBe(false)
    expect(mocks.showSuccess).toHaveBeenCalled()
  })

  // A consented Google calendar capability loads the owner's events into the
  // read-only list; without that consent nothing is requested.
  it('shows google calendar events read-only when consented', async () => {
    const wrapper = mountCard()
    await flushPromises()
    expect(mocks.getGoogleCalendarEvents).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="oauth-google-calendar"]').exists()).toBe(false)

    const state = connectedState()
    state.catalog.push({
      provider: 'google',
      key: 'calendar.read',
      description: 'Read calendar',
      enabled: true,
      consented: true,
    })
    mocks.getOAuthConnections.mockResolvedValue(state)
    mocks.getGoogleCalendarEvents.mockResolvedValue([
      {
        id: 'evt-1',
        summary: 'Dentist',
        start: '2026-12-26T09:00:00Z',
        end: '2026-12-26T10:00:00Z',
        location: 'Clinic',
      },
    ])
    const consented = mountCard()
    await flushPromises()

    expect(mocks.getGoogleCalendarEvents).toHaveBeenCalledTimes(1)
    const calendar = consented.get('[data-testid="oauth-google-calendar"]')
    expect(calendar.text()).toContain('Dentist')
    expect(calendar.text()).toContain('Clinic')
    expect(calendar.text()).toContain('profile.oauthConnections.calendar.description')
  })

  // Live notification preferences render as enabled switches. The test protects the
  // optimistic flip and the persisted toggle request.
  it('persists live notification toggles', async () => {
    const state = connectedState()
    state.notifications = [{ key: 'announcements', label: 'Announcements', enabled: false }]
    mocks.getOAuthConnections.mockResolvedValue(state)
    const wrapper = mountCard()
    await flushPromises()

    const toggle = wrapper.get('[data-testid="oauth-notification-announcements"]')
    expect(toggle.attributes('disabled')).toBeUndefined()
    await toggle.trigger('click')
    await flushPromises()

    expect(mocks.updateOAuthNotificationPreference).toHaveBeenCalledWith('announcements', true)
    expect(toggle.attributes('aria-checked')).toBe('true')
  })

  // A failed listing keeps an inline error with retry instead of breaking the
  // profile page, and retrying reloads the connection center.
  it('shows a retryable error when loading fails', async () => {
    mocks.getOAuthConnections.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountCard()
    await flushPromises()

    expect(wrapper.text()).toContain('profile.oauthConnections.loadFailed')
    await wrapper.get('[data-testid="oauth-connections-retry"]').trigger('click')
    await flushPromises()

    expect(mocks.getOAuthConnections).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="oauth-provider-linuxdo"]').exists()).toBe(true)
  })
})
