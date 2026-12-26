import { apiClient } from './client'
import type { HelAxisAccountGrant, HelAxisAccountQuota } from './helaxisAccount.types'

// helaxisAccount.ts requests account-level HelAxis grants and quota data.
// These calls keep the account view focused on server-owned authorization state and
// expose revoke and refresh operations through the shared authenticated client.

/** listHelAxisAccountGrants loads browser-safe grants for the signed-in account. */
export async function listHelAxisAccountGrants(): Promise<HelAxisAccountGrant[]> {
  const response = await apiClient.get<{ grants: HelAxisAccountGrant[] }>('/helaxis/account/grants')
  return response.data.grants
}

/** revokeHelAxisAccountGrant removes one owner-authorized desktop credential through the server. */
export async function revokeHelAxisAccountGrant(id: number): Promise<void> {
  await apiClient.delete(`/helaxis/account/grants/${id}`)
}

/** getHelAxisAccountQuota loads current account balance and effective subscription allowances. */
export async function getHelAxisAccountQuota(): Promise<HelAxisAccountQuota> {
  const response = await apiClient.get<HelAxisAccountQuota>('/helaxis/account/quota')
  return response.data
}
