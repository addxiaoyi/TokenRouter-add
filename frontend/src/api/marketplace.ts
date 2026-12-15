import { apiClient } from './client'
import type { MarketplaceGroup, MarketplaceModel, MarketplaceStats } from '@/api/marketplace.types'

/**
 * marketplace.ts retrieves public and authenticated model groups with summary
 * statistics. Broad catalogue reads skip capacity aggregation and per-protocol
 * attribute ranges; callers can request those ranges for detailed inspection.
 * Personal queries use a separate endpoint so public callers cannot include
 * exclusive groups accidentally.
 */

/**
 * getMarketplaceModels retrieves the public catalog for browsing and search.
 * Cards use overall capabilities and protocol labels; the detail dialog fetches
 * individual protocol ranges only for the selected offer. The homepage can
 * request counts without model rows when it displays provider categories. A
 * caller replacing its selection can cancel the read with its own signal.
 */
export async function getMarketplaceModels(
  options: { summaryOnly?: boolean; signal?: AbortSignal } = {},
): Promise<MarketplaceGroup[]> {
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

/**
 * getAvailableMarketplaceModels retrieves public and authorized exclusive groups.
 * The shared client supplies authentication; permission or session failures reject
 * the request rather than silently returning an incomplete public catalog.
 */
export async function getAvailableMarketplaceModels(): Promise<MarketplaceGroup[]> {
  const { data } = await apiClient.get<MarketplaceGroup[]>('/marketplace/models/available', {
    params: { include_capacity: false, omit_protocol_attributes: true },
  })
  return data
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
