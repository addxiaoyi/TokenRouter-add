import { beforeEach, describe, expect, it, vi } from 'vitest'

/**
 * { get, put, remove, prepareCookie } provide the controlled request fixtures used by
 * OAuth connection tests to inspect endpoints, payloads and navigation preparation.
 */
const { get, put, remove, prepareCookie } = vi.hoisted(() => ({
  get: vi.fn(),
  put: vi.fn(),
  remove: vi.fn(),
  prepareCookie: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, put, delete: remove },
  buildApiUrl: (path: string) => `/api/v1${path}`,
}))

vi.mock('@/api/auth', () => ({
  prepareOAuthBindAccessTokenCookie: prepareCookie,
}))

import {
  buildOAuthConnectionStartURL,
  extractLinuxDoTrustLevel,
  getGoogleCalendarEvents,
  getOAuthConnections,
  revokeOAuthConnection,
  updateOAuthNotificationPreference,
} from '@/api/oauthConnections'

/**
 * oauthConnections.spec.ts checks connection center requests against the assumed
 * backend contract. Listing normalization, capability bind-start URLs, revocation,
 * notification updates and LinuxDO trust-level extraction are covered without a
 * live server.
 */

// Each case starts from clean request mocks so endpoint assertions stay independent.
describe('oauth connections api', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  // The listing returns connections and a catalog without notification preferences.
  // The test protects empty-section defaults and the null placeholder signal.
  it('normalizes a listing without notifications', async () => {
    get.mockResolvedValue({
      data: {
        connections: [{ provider: 'linuxdo', status: 'connected', scopes: ['read'] }],
        catalog: [{ provider: 'linuxdo', key: 'profile', description: 'Profile', enabled: true }],
      },
    })

    const state = await getOAuthConnections()

    expect(get).toHaveBeenCalledWith('/user/oauth-connections')
    expect(state.connections).toHaveLength(1)
    expect(state.catalog[0].key).toBe('profile')
    expect(state.notifications).toBeNull()
  })

  // Notification preferences may arrive as a key-to-boolean map. The test protects
  // conversion into toggle entries with strict boolean values.
  it('converts a notification map into toggles', async () => {
    get.mockResolvedValue({
      data: { notifications: { announcements: true, balance: false } },
    })

    const state = await getOAuthConnections()

    expect(state.connections).toEqual([])
    expect(state.catalog).toEqual([])
    expect(state.notifications).toEqual([
      { key: 'announcements', enabled: true },
      { key: 'balance', enabled: false },
    ])
  })

  // The calendar read hits the in-site endpoint and returns the event list, with an
  // empty list when the payload carries none.
  it('reads google calendar events for the connection center', async () => {
    get.mockResolvedValue({
      data: { provider: 'google', events: [{ id: 'evt-1', summary: 'Dentist' }] },
    })
    await expect(getGoogleCalendarEvents()).resolves.toEqual([{ id: 'evt-1', summary: 'Dentist' }])
    expect(get).toHaveBeenCalledWith('/user/oauth-connections/google/calendar')

    get.mockResolvedValue({ data: {} })
    await expect(getGoogleCalendarEvents()).resolves.toEqual([])
  })

  // Connecting a capability navigates to the provider bind-start endpoint. The test
  // protects the capability parameter and the profile return path.
  it('builds capability bind-start urls', () => {
    expect(buildOAuthConnectionStartURL('linuxdo', 'notify')).toBe(
      '/api/v1/auth/oauth/linuxdo/bind/start?capability=notify&redirect=%2Fprofile',
    )
  })

  // Revoking and toggling notifications hit the connection center endpoints. The
  // test protects provider encoding and the toggle payload shape.
  it('revokes connections and updates notification toggles', async () => {
    remove.mockResolvedValue({ data: {} })
    put.mockResolvedValue({ data: {} })

    await revokeOAuthConnection('linuxdo')
    await updateOAuthNotificationPreference('announcements', true)

    expect(remove).toHaveBeenCalledWith('/user/oauth-connections/linuxdo')
    expect(put).toHaveBeenCalledWith('/user/oauth-connections/notifications', {
      key: 'announcements',
      enabled: true,
    })
  })

  // The LinuxDO trust level may live on the connection or the profile binding. The
  // test protects connection priority, binding fallback and the empty result.
  it('extracts the linuxdo trust level from metadata', () => {
    const user = {
      auth_bindings: { linuxdo: { bound: true, metadata: { trust_level: 2 } } },
    }
    expect(
      extractLinuxDoTrustLevel(user, {
        connections: [{ provider: 'linuxdo', metadata: { trust_level: 3 } }],
      }),
    ).toBe(3)
    expect(extractLinuxDoTrustLevel(user, { connections: [] })).toBe(2)
    expect(extractLinuxDoTrustLevel(null, { connections: [] })).toBeNull()
    expect(
      extractLinuxDoTrustLevel({ auth_bindings: { linuxdo: true } }, { connections: [] }),
    ).toBeNull()
  })
})
