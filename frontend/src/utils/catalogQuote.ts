import type { MarketplaceGroup, MarketplaceModel } from '@/api/marketplace.types'
import {
  compareMarketplaceGroups,
  modelPriceSummary,
  type ModelSearchEntry,
  type ModelPriceSummary,
} from './marketplaceCatalog'

// catalogQuote.ts connects an indexed model summary to its original routing quote.
// A model can appear in several groups with different prices. The compact card
// must obtain cache pricing and monitoring identity from the same group whose
// input/output pair supplied its summary, preserving a coherent quoted offer.
// Comparing only the input side could attach a cache price to a different offer
// when two routes share their input amount but charge different output amounts.
// Routing-only groups never supply indexed prices, even when their catalog base
// references match, so monitoring stays attached to a group that actually prices.
// Routing-only groups never supply indexed prices, even when their catalog base
// references match, so monitoring stays attached to a group that actually prices.
//
// Candidate groups follow the same stable order used by the catalog index, which
// determines the winning identity when primary quotes tie. Missing matches remain
// unavailable so a stale or inconsistent index cannot display cache pricing or
// monitoring from an unrelated offer. Unpriced entries can still retain their
// original capability metadata through an equally unpriced candidate.
// Batch resolution visits each group's offers once for the requested page;
// individual lookup uses the same price summary without rebuilding a model index.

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
// Routing-only groups are skipped because their catalog base rates are not prices
// charged for requests entering through that group.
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

// catalogQuotes resolves a page of indexed models to their original quoted offers.
// Callers supply entries and authorized groups from the same filtered catalog.
// One ordered traversal preserves the first matching group's identity, including
// cache-read amounts and unpriced offers, while ignoring unrelated model IDs.
// Missing matches remain absent so callers cannot attach observations from an
// unrelated route. Within each group the first occurrence of an ID wins, matching
// the individual lookup even when a response repeats that model. Routing-only
// groups are skipped because their base reference rates are never their own quote.
export function catalogQuotes(
  entries: readonly ModelSearchEntry[],
  groups: readonly MarketplaceGroup[],
): Map<string, CatalogQuote> {
  const pending = new Map(entries.map((entry) => [entry.id, entry]))
  const quotes = new Map<string, CatalogQuote>()
  for (const group of [...groups].sort(compareMarketplaceGroups)) {
    if (!pending.size) break
    if (group.routing_only) continue
    const visited = new Set<string>()
    for (const model of group.models) {
      const entry = pending.get(model.id)
      if (!entry || visited.has(model.id)) continue
      visited.add(model.id)
      if (!samePrice(entry.price, modelPriceSummary(model.pricing))) continue
      quotes.set(entry.id, { group, model })
      pending.delete(entry.id)
    }
  }
  return quotes
}
