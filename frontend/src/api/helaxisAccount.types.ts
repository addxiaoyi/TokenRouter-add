// helaxisAccount.types.ts defines account authorization and funding payloads
// returned to the signed-in website. Grant metadata excludes credentials, while
// quota records describe the wallet and each currently effective subscription
// independently for account management.

/** HelAxisAccountGrant describes one independently revocable desktop installation. */
export interface HelAxisAccountGrant {
  id: number // Persisted grant identifier.
  name: string // Server-assigned device label.
  status: string // Current credential state.
  created_at: string // ISO creation timestamp.
  last_used_at?: string | null // Latest ISO usage timestamp.
  expires_at?: string | null // Null identifies permanent authorization.
}

/** HelAxisSubscriptionQuota describes current subscription funding in account currency. */
export interface HelAxisSubscriptionQuota {
  id: number // Persisted subscription identifier.
  name: string // Localized subscription label.
  remaining: number // Negative denotes unlimited allowance.
  expires_at: string // ISO entitlement deadline.
}

/** HelAxisAccountQuota keeps current wallet funding and subscription allowances separate. */
export interface HelAxisAccountQuota {
  balance: number // Current wallet balance.
  unit: string // Server-reported currency unit.
  subscriptions: HelAxisSubscriptionQuota[] // Current effective subscription allowances.
}
