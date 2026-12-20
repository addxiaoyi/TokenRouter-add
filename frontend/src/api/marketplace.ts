import { apiClient } from './client'
import { getLocale } from '@/i18n'
import type { MarketplaceGroup, MarketplaceModel, MarketplaceStats } from '@/api/marketplace.types'

/**
 * marketplace.ts retrieves public and authenticated model groups with summary
 * statistics. Broad catalogue reads skip capacity aggregation and per-protocol
 * attribute ranges; callers can request those ranges for detailed inspection.
 * Personal queries use a separate endpoint so public callers cannot include
 * exclusive groups accidentally.
 *
 * A broad catalog response is large, and the marketplace page, the global
 * search palette, and account or locale refreshes can ask for it at the same
 * time. Identical in-flight reads therefore share one request, keyed by
 * endpoint, session token, and locale so a different account or language
 * never receives another caller's catalog. The entry is dropped as soon as
 * the request settles, so later refreshes still read fresh data.
 */

// inFlightCatalogs holds one pending broad catalog request per sharing key.
const inFlightCatalogs = new Map<string, Promise<MarketplaceGroup[]>>()

// sharedCatalog returns the pending request for key, or starts and records
// load when none is running. Settlement removes only its own entry, so a
// newer request recorded under the same key is never evicted by an older one.
function sharedCatalog(
  key: string,
  load: () => Promise<MarketplaceGroup[]>,
): Promise<MarketplaceGroup[]> {
  const pending = inFlightCatalogs.get(key)
  if (pending) return pending
  const request = load().finally(() => {
    if (inFlightCatalogs.get(key) === request) inFlightCatalogs.delete(key)
  })
  inFlightCatalogs.set(key, request)
  return request
}

// catalogKey separates sharing by endpoint, session, and locale. The token
// itself stays in memory as a map key and is never logged or sent anywhere
// beyond the Authorization header the shared client already attaches.
function catalogKey(endpoint: string): string {
  return `${endpoint}|${localStorage.getItem('auth_token') ?? ''}|${getLocale()}`
}

/**
 * getMarketplaceModels retrieves the public catalog for browsing and search.
 * Cards use overall capabilities and protocol labels; the detail dialog fetches
 * individual protocol ranges only for the selected offer. The homepage can
 * request counts without model rows when it displays provider categories. A
 * caller replacing its selection can cancel the read with its own signal;
 * cancellable and summary reads bypass sharing because their lifecycle and
 * payload differ from the broad catalog.
 */
export async function getMarketplaceModels(
  options: { summaryOnly?: boolean; signal?: AbortSignal } = {},
): Promise<MarketplaceGroup[]> {
  const load = async (): Promise<MarketplaceGroup[]> => {
    const { data } = await apiClient.get<MarketplaceGroup[]>('/marketplace/models', {
      signal: options.signal,
      params: {
        include_capacity: false,
        omit_protocol_attributes: true,
        summary_only: options.summaryOnly || undefined,
      },
    })
    return data
  }
  if (options.summaryOnly || options.signal) return load()
  return sharedCatalog(catalogKey('/marketplace/models'), load)
}

/**
 * getAvailableMarketplaceModels retrieves public and authorized exclusive groups.
 * The shared request retains model rows and omits expensive capacities and
 * protocol ranges. Permission or session failures reject instead of exposing
 * an incomplete public catalog.
 */
export async function getAvailableMarketplaceModels(): Promise<MarketplaceGroup[]> {
  return sharedCatalog(catalogKey('/marketplace/models/available'), async () => {
    const { data } = await apiClient.get<MarketplaceGroup[]>('/marketplace/models/available', {
      params: {
        include_capacity: false,
        omit_protocol_attributes: true,
        summary_only: false,
      },
    })
    return data
  })
}

/**
 * getMarketplaceOffer requests one model with its protocol ranges. An empty
 * response means the offer is no longer visible. Match both identifiers even
 * when a server returns multiple groups during a rolling upgrade.
 */
export async function getMarketplaceOffer(
  groupID: number,
  modelID: string,
  authenticated: boolean,
  signal: AbortSignal,
): Promise<MarketplaceModel | undefined> {
  const path = authenticated ? '/marketplace/models/available' : '/marketplace/models'
  const { data: groups } = await apiClient.get<MarketplaceGroup[]>(path, {
    params: { include_capacity: false, group_id: groupID, model: modelID },
    signal,
  })
  return groups.find((group) => group.id === groupID)?.models.find((model) => model.id === modelID)
}

/**
 * getMarketplaceStats retrieves public usage counters for the built-in homepage.
 * Its optional signal lets the page stop a pending read when custom content
 * replaces the statistics panel or the visitor leaves.
 */
export async function getMarketplaceStats(signal?: AbortSignal): Promise<MarketplaceStats> {
  const { data } = await apiClient.get<MarketplaceStats>('/marketplace/stats', { signal })
  return data
}

/**
 * marketplaceAPI exposes public and personal model catalogs with statistics for
 * callers using the module's named or default API object.
 */
export const marketplaceAPI = {
  getMarketplaceModels,
  getAvailableMarketplaceModels,
  getMarketplaceOffer,
  getMarketplaceStats,
}

export default marketplaceAPI
