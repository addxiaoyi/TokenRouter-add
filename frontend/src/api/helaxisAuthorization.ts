import { apiClient } from './client'
import { getAvailable } from './groups'
import type {
  HelAxisAuthorizationConsent,
  HelAxisAuthorizationRequest,
  HelAxisAuthorizationResult,
} from './helaxisAuthorization.types'

/**
 * helaxisAuthorization.ts loads and approves short-lived desktop authorization
 * requests through the signed-in website session. The browser receives request
 * identity, available models, and billing metadata while the desktop exchange
 * receives the generated gateway credential. Both browser operations use the
 * existing dashboard client and its session authentication.
 *
 * Consent choices retain the authorization response's model catalog and account
 * rate override. The current personal group list narrows those choices by group
 * identifier, so team selections and display-name transformations cannot alter
 * which group the user authorizes. Approval sends the displayed request code
 * and the user's explicit group choice to the server for permission checking.
 */

/**
 * getHelAxisAuthorizationRequest loads the pending request and current personal
 * group permissions for consent. Only identifiers present in both responses
 * remain selectable, while model and price metadata come from the authorization
 * response. Display labels from the general group selector never replace the
 * canonical names or account rate overrides returned for the device request.
 * Either request failing rejects the combined read so the page can offer retry.
 */
export async function getHelAxisAuthorizationRequest(
  userCode: string,
): Promise<HelAxisAuthorizationRequest> {
  const [response, personalGroups] = await Promise.all([
    apiClient.get<HelAxisAuthorizationRequest>('/helaxis/device/authorization', {
      params: { user_code: userCode },
    }),
    getAvailable('personal', undefined, false),
  ])
  const availableIDs = new Set(personalGroups.map((group) => group.id))
  return {
    ...response.data,
    groups: response.data.groups.filter((group) => availableIDs.has(group.id)),
  }
}

/**
 * approveHelAxisAuthorization approves one pending request for the user's
 * selected group. The browser receives approval and group metadata, while the
 * desktop retrieves its generated credential through the separate polling
 * exchange. Expired and already-processed requests reject through apiClient.
 */
export async function approveHelAxisAuthorization(
  consent: HelAxisAuthorizationConsent,
): Promise<HelAxisAuthorizationResult> {
  const response = await apiClient.post<HelAxisAuthorizationResult>(
    '/helaxis/device/authorization',
    consent,
  )
  return response.data
}
