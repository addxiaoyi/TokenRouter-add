// oauthConnections.types.ts describes the OAuth connection center payload returned for the
// signed-in user. The catalog lists consentable capabilities per provider, connections
// describe what the account has already granted, and notification preferences stay optional
// so the profile card can render a placeholder until the backend exposes them.

// OAuthConnection describes one provider connection already granted by the account.
export interface OAuthConnection {
  provider: string // Provider identifier, such as linuxdo or github.
  status?: string // Connection state reported by the backend, such as connected.
  capabilities?: string[] // Capability keys granted through this connection.
  scopes?: string[] // OAuth scopes granted through this connection.
  label?: string | null // Human-readable provider label when supplied.
  display_name?: string | null // Human-readable account name at the provider.
  metadata?: Record<string, unknown> // Provider-specific details, such as a trust level.
}

// OAuthCapabilityCatalogEntry describes one consentable capability offered by a provider.
export interface OAuthCapabilityCatalogEntry {
  provider: string // Provider identifier offering the capability.
  key: string // Capability key passed to the bind-start endpoint.
  description?: string | null // Human-readable explanation of the capability.
  label?: string | null // Human-readable capability label when supplied.
  enabled?: boolean // Whether the capability can currently be connected.
  consented?: boolean // Whether the account has already granted the capability.
}

// OAuthNotificationPreference describes one notification toggle for connected providers.
export interface OAuthNotificationPreference {
  key: string // Stable preference key sent back when the toggle changes.
  label?: string | null // Human-readable toggle label when supplied.
  description?: string | null // Human-readable explanation of the toggle.
  enabled: boolean // Whether the notification is currently switched on.
}

// OAuthConnectionsResponse is the raw payload of GET /user/oauth-connections. Notification
// preferences may arrive as a list or a key-to-boolean map, and may be absent entirely.
export interface OAuthConnectionsResponse {
  connections?: OAuthConnection[] // Provider connections already granted.
  catalog?: OAuthCapabilityCatalogEntry[] // Consentable capabilities per provider.
  notifications?: OAuthNotificationPreference[] | Record<string, boolean> // Optional toggles.
}

// OAuthConnectionsState is the normalized payload consumed by the profile card. A null
// notification list means the backend does not expose preferences yet.
export interface OAuthConnectionsState {
  connections: OAuthConnection[] // Provider connections already granted.
  catalog: OAuthCapabilityCatalogEntry[] // Consentable capabilities per provider.
  notifications: OAuthNotificationPreference[] | null // Toggles, or null when unsupported.
}

// GoogleCalendarEvent is one read-only event from the signed-in user's own Google
// Calendar, as shown in the connection center. Times keep the provider's RFC3339 or
// date form; the list never edits or forwards events anywhere.
export interface GoogleCalendarEvent {
  id: string // Provider event identifier.
  summary?: string // Event title.
  description?: string // Event description, when set.
  location?: string // Event location, when set.
  start?: string // Start time or date.
  end?: string // End time or date.
  time_zone?: string // IANA time zone name, when supplied.
  url?: string // Link back to the event in Google Calendar.
  organizer?: string // Organizer address, when supplied.
}

// GoogleCalendarResponse is the payload of GET /user/oauth-connections/google/calendar.
export interface GoogleCalendarResponse {
  provider?: string // Always google for this endpoint.
  events?: GoogleCalendarEvent[] // Upcoming events, soonest first.
}
