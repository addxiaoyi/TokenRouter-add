import type { MarketplaceGroup, MarketplaceModel } from '@/api/marketplace.types'
import {
  compareMarketplaceGroups,
  modelPriceSummary,
  type ModelSearchEntry,
  type ModelPriceSummary,
} from './marketplaceCatalog'

// catalogQuote.ts resolves model summaries to original priced offers and their group IDs.
// Merged models can carry one starting price while appearing in other priced or routing-only
// groups. Cache pricing and monitoring therefore need the exact offer whose full price pair
// supplied the summary. Filtering occurs before group IDs are matched, preserving catalog
// authorization for card metadata and measurements.
//
// The batch resolver matches only the current page's model IDs and stops after finding
// each quote. Groups follow the same display ordering as the merged summaries, with the
// first duplicate model in each group kept. Stale summaries remain unresolved, and
// routing-only groups have no standalone quote to supply.

// CatalogQuote identifies one original model offer and its routing group.
export interface CatalogQuote {
  group: MarketplaceGroup // Authorized original routing group.
  model: MarketplaceModel // Original group-specific model quote.
}

// samePrice compares the displayed unit, primary amounts, and cache-read quote.
// Variation flags describe the whole catalog and are intentionally excluded, since
// a single original offer cannot vary across the other groups in that catalog.
function samePrice(left: ModelPriceSummary, right: ModelPriceSummary): boolean {
  if (left.kind !== right.kind) return false
  if (left.kind === 'unpriced' || left.kind === 'routing_only') return true
  if (left.kind === 'token' && right.kind === 'token')
    return (
      left.input === right.input &&
      left.output === right.output &&
      left.cacheRead === right.cacheRead
    )
  return 'amount' in left && 'amount' in right && left.amount === right.amount
}

// catalogQuote finds the original group that supplies an indexed price pair.
// Callers pass the already filtered, authorized group set. Each candidate is
// summarized independently using the same quote rules as the model index, keeping
// context defaults, explicit zeros, and billing units consistent during selection.
// A match preserves both price sides from one offer; cache prices and group
// observations can then be attached without borrowing data from another route.
// Unpriced summaries match unpriced originals; an inconsistent priced summary
// remains unavailable instead of borrowing another group's auxiliary metadata.
// Routing-only groups are skipped because their catalog rates are not billed to users.
export function catalogQuote(
  entry: ModelSearchEntry,
  groups: readonly MarketplaceGroup[],
): CatalogQuote | undefined {
  for (const group of [...groups].sort(compareMarketplaceGroups)) {
    if (group.routing_only) continue
    const model = group.models.find((candidate) => candidate.id === entry.id)
    if (!model) continue
    const price = modelPriceSummary(model.pricing)
    if (samePrice(entry.price, price)) return { group, model }
  }
  return undefined
}

// quoteKey identifies all displayed rate dimensions, including an absent cache price.
function quoteKey(price: ModelPriceSummary): string {
  if (price.kind === 'token') {
    return JSON.stringify([price.kind, price.input, price.output, price.cacheRead])
  }
  if (price.kind === 'image' || price.kind === 'video' || price.kind === 'per_request') {
    return JSON.stringify([price.kind, price.amount])
  }
  return price.kind
}

// catalogQuotes resolves visible model summaries to their matching original offers.
// Groups must already be filtered and sorted like the model index. Duplicate model IDs
// use their first response entry; missing matches remain unresolved, and scanning stops
// once the page's summaries have all found their original offers.
export function catalogQuotes(
  entries: readonly ModelSearchEntry[],
  groups: readonly MarketplaceGroup[],
): Map<string, CatalogQuote> {
  const pending = new Map(entries.map((entry) => [entry.id, quoteKey(entry.price)] as const))
  const quotes = new Map<string, CatalogQuote>()
  for (const group of groups) {
    if (group.routing_only) continue
    const seenInGroup = new Set<string>()
    for (const model of group.models) {
      const candidate = pending.get(model.id)
      if (candidate === undefined || seenInGroup.has(model.id)) continue
      seenInGroup.add(model.id)
      if (candidate !== quoteKey(modelPriceSummary(model.pricing))) continue
      quotes.set(model.id, { group, model })
      pending.delete(model.id)
    }
    if (!pending.size) break
  }
  return quotes
}
