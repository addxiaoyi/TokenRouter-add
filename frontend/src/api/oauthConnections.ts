import { apiClient, buildApiUrl } from './client'
import { prepareOAuthBindAccessTokenCookie } from './auth'
import type { User } from '@/api/identity.types'
import type {
  GoogleCalendarEvent,
  GoogleCalendarResponse,
  OAuthConnectionsResponse,
  OAuthConnectionsState,
  OAuthNotificationPreference,
} from '@/api/oauthConnections.types'

/**
 * oauthConnections.ts sends OAuth connection center requests for the signed-in user.
 * Listing normalizes the catalog, granted connections and optional notification
 * preferences into one state object, and the Google Calendar read returns the user's
 * own events for the read-only list. Connecting a capability prepares the binding
 * cookie and navigates to the provider bind-start endpoint, while revoking removes
 * the whole provider connection.
 */

/**
 * normalizeNotifications converts the optional notification payload into a toggle list.
 * A missing payload stays null so callers can show a placeholder instead of live
 * switches, and a key-to-boolean map becomes labelled-by-key entries.
 */
function normalizeNotifications(
  raw: OAuthConnectionsResponse['notifications'],
): OAuthNotificationPreference[] | null {
  if (!raw) {
    return null
  }
  if (Array.isArray(raw)) {
    return raw
      .filter((entry) => entry && typeof entry.key === 'string' && entry.key !== '')
      .map((entry) => ({ ...entry, enabled: entry.enabled === true }))
  }
  return Object.entries(raw).map(([key, enabled]) => ({ key, enabled: enabled === true }))
}

/**
 * getOAuthConnections retrieves the connection center state and returns it with empty
 * lists in place of any section the backend omitted.
 */
export async function getOAuthConnections(): Promise<OAuthConnectionsState> {
  const { data } = await apiClient.get<OAuthConnectionsResponse>('/user/oauth-connections')
  return {
    connections: Array.isArray(data?.connections) ? data.connections : [],
    catalog: Array.isArray(data?.catalog) ? data.catalog : [],
    notifications: normalizeNotifications(data?.notifications),
  }
}

/**
 * getGoogleCalendarEvents retrieves the signed-in user's own upcoming Google Calendar
 * events for the connection center's read-only list. The backend audits each read and
 * only answers when the calendar capability is connected.
 */
export async function getGoogleCalendarEvents(): Promise<GoogleCalendarEvent[]> {
  const { data } = await apiClient.get<GoogleCalendarResponse>(
    '/user/oauth-connections/google/calendar',
  )
  return Array.isArray(data?.events) ? data.events : []
}

/**
 * buildOAuthConnectionStartURL creates the bind-start URL for one provider capability,
 * returning the browser to the profile page after consent.
 */
export function buildOAuthConnectionStartURL(provider: string, capability: string): string {
  const params = new URLSearchParams({ capability, redirect: '/profile' })
  const path = `/auth/oauth/${encodeURIComponent(provider)}/bind/start`
  return `${buildApiUrl(path)}?${params.toString()}`
}

/**
 * startOAuthConnection prepares authentication for capability binding and navigates to
 * its start URL. It returns outside a browser and awaits cookie preparation before
 * changing location, matching the identity-binding flow.
 */
export async function startOAuthConnection(provider: string, capability: string): Promise<void> {
  if (typeof window === 'undefined') {
    return
  }
  await prepareOAuthBindAccessTokenCookie()
  window.location.href = buildOAuthConnectionStartURL(provider, capability)
}

/**
 * revokeOAuthConnection removes the provider connection and every capability granted
 * through it, resolving once the backend confirms the deletion.
 */
export async function revokeOAuthConnection(provider: string): Promise<void> {
  await apiClient.delete(`/user/oauth-connections/${encodeURIComponent(provider)}`)
}

/**
 * updateOAuthNotificationPreference persists one notification toggle through the
 * connection center endpoint, keyed by the preference key from the listing payload.
 */
export async function updateOAuthNotificationPreference(
  key: string,
  enabled: boolean,
): Promise<void> {
  await apiClient.put('/user/oauth-connections/notifications', { key, enabled })
}

/**
 * trustLevelFromMetadata reads a numeric or string trust level from provider metadata,
 * accepting both snake_case and camelCase keys and ignoring empty values.
 */
function trustLevelFromMetadata(
  metadata: Record<string, unknown> | undefined,
): string | number | null {
  if (!metadata) {
    return null
  }
  const value = metadata.trust_level ?? metadata.trustLevel
  if (typeof value === 'number' && Number.isFinite(value)) {
    return value
  }
  if (typeof value === 'string' && value.trim() !== '') {
    return value.trim()
  }
  return null
}

/**
 * extractLinuxDoTrustLevel finds the LinuxDO trust level for display, preferring the
 * connection metadata from the listing and falling back to the profile auth bindings.
 * It returns null when neither source carries a usable value.
 */
export function extractLinuxDoTrustLevel(
  user: Pick<User, 'auth_bindings'> | null | undefined,
  state: Pick<OAuthConnectionsState, 'connections'> | null | undefined,
): string | number | null {
  const connection = state?.connections.find((entry) => entry.provider === 'linuxdo')
  const fromConnection = trustLevelFromMetadata(connection?.metadata)
  if (fromConnection !== null) {
    return fromConnection
  }
  const binding = user?.auth_bindings?.linuxdo
  if (binding && typeof binding === 'object') {
    return trustLevelFromMetadata(binding.metadata)
  }
  return null
}

/**
 * oauthConnectionsAPI groups connection listing, capability consent navigation,
 * revocation and notification toggles for callers using the module's API object.
 */
export const oauthConnectionsAPI = {
  getOAuthConnections,
  getGoogleCalendarEvents,
  buildOAuthConnectionStartURL,
  startOAuthConnection,
  revokeOAuthConnection,
  updateOAuthNotificationPreference,
  extractLinuxDoTrustLevel,
}

export default oauthConnectionsAPI
