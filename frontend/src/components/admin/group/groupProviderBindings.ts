import type { AdminGroup, ProviderBinding, ProviderBindingUpdate } from '@/api/groups.types'
import type { GroupSettingsOption } from '@/components/admin/group/groupSettingsTypes'

// groupProviderBindings.ts owns the pure landed-group billing decisions for
// the group editor: which groups may serve as a provider binding's billing
// group, which bindings still lack a designation, and whether a routing-only
// save may proceed. Keeping these rules outside the Vue components lets the
// modal sequence its requests and lets tests cover the blocking logic
// without mounting the editor.
//
// A billing group must bill at its own rate, so routing-only groups and the
// group being edited are never candidates. The server enforces the same
// rule; filtering here only keeps invalid choices out of the picker.

// GroupBindingTranslationFn translates an i18n key with interpolation values.
export type GroupBindingTranslationFn = (key: string, params?: Record<string, unknown>) => string

// RoutingOnlySaveBlocker names why a routing-only save cannot proceed yet:
// bindings have not loaded, or some bindings still lack a billing group.
export type RoutingOnlySaveBlocker = 'unloaded' | 'unset'

// buildBillingGroupOptions lists candidate billing groups for provider
// binding pickers, excluding routing-only groups and the edited group
// itself. Labels carry the rate multiplier because that rate is what
// landed requests will bill at.
export function buildBillingGroupOptions(
  allGroups: AdminGroup[],
  currentGroupId: number | null,
  t: GroupBindingTranslationFn,
): GroupSettingsOption[] {
  return allGroups
    .filter((group) => !group.routing_only && group.id !== currentGroupId)
    .map((group) => ({
      value: group.id,
      label: t('admin.groups.routingOnly.billingGroupOption', {
        name: group.name,
        rate: group.rate_multiplier,
      }),
    }))
}

// unsetProviderBindings returns bindings without a designated billing
// group, in list order, so the editor can highlight and name them.
export function unsetProviderBindings(bindings: ProviderBinding[]): ProviderBinding[] {
  return bindings.filter((binding) => binding.billing_group_id == null)
}

// routingOnlySaveBlocker reports whether saving a routing-only group must
// stop before any request is sent. Null bindings mean the list has not
// loaded (or failed to load), so completeness cannot be verified; any unset
// binding would make the server reject enabling routing-only billing.
export function routingOnlySaveBlocker(
  bindings: ProviderBinding[] | null,
): RoutingOnlySaveBlocker | null {
  if (bindings === null) return 'unloaded'
  return unsetProviderBindings(bindings).length > 0 ? 'unset' : null
}

// providerBindingUpdates serializes every binding selection for the update
// request. Sending the full list keeps the save idempotent when a previous
// attempt persisted bindings but the following group update failed.
export function providerBindingUpdates(bindings: ProviderBinding[]): ProviderBindingUpdate[] {
  return bindings.map((binding) => ({
    provider_id: binding.provider_id,
    billing_group_id: binding.billing_group_id,
  }))
}
