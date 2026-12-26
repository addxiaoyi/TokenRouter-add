import type { ProtocolID } from './protocols.types'

/**
 * helaxisAuthorization.types.ts describes the browser's device-consent request
 * and approval response. These records expose group choices and billing scope
 * for the signed-in account; the separate desktop exchange owns the generated
 * gateway credential.
 */

/** HelAxisAuthorizationGroup describes an available group and its current billing metadata. */
export interface HelAxisAuthorizationGroup {
  /** Persisted routing group identifier. */
  id: number
  /** Canonical routing group name. */
  name: string
  /** Localized group display label. */
  display_name?: string
  /** Configured group billing multiplier. */
  rate_multiplier: number
  /** Account pricing uses this override when present, including zero, before the configured group multiplier. */
  user_rate_multiplier?: number
  /** Routing-only groups settle against the landed billing group; the displayed multiplier describes the selected routing group. */
  routing_only: boolean
  /** True when the group has a native-compatible chat model. */
  available: boolean
  /** Stable reason shown when the group cannot be selected. */
  unavailable_reason?: string
  /** Currently requestable model identifiers. */
  models: string[]
  /** Model protocol metadata is null when the authorization response supplies model identifiers without protocol information. */
  model_protocols: Record<string, ProtocolID[]> | null
}

/** HelAxisAuthorizationRequest supplies pending device identity and current personal group choices. */
export interface HelAxisAuthorizationRequest {
  /** Requesting desktop application name. */
  client_name: string
  /** Human-readable device request code. */
  user_code: string
  /** ISO device expiry timestamp. */
  expires_at: string
  /** Issued API key validity in days; zero identifies HelAxis permanent account scope. */
  key_lifetime_days: number
  /** True requests permanent access to the account's current personal permissions. */
  account_scoped?: boolean
  /** Currently available personal groups. */
  groups: HelAxisAuthorizationGroup[]
}

/** HelAxisAuthorizationConsent identifies the pending request and explicitly selected group. */
export interface HelAxisAuthorizationConsent {
  /** Human-readable device request code. */
  user_code: string
  /** Explicitly selected routing group. */
  group_id?: number
  /** True confirms the pending account-wide scope instead of a group choice. */
  account_scoped?: boolean
}

/** HelAxisAuthorizationResult confirms approval and exposes the authorized group to the browser. */
export interface HelAxisAuthorizationResult {
  /** Completed device approval decision. */
  status: 'approved'
  /** Authorized group billing scope. */
  group?: HelAxisAuthorizationGroup
  /** True confirms that approval covered current account permissions. */
  account_scoped?: boolean
}
