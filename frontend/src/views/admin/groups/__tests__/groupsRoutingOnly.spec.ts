import { describe, expect, it } from 'vitest'
import type { AdminGroup, ProviderBinding } from '@/api/groups.types'
import {
  buildBillingGroupOptions,
  providerBindingUpdates,
  routingOnlySaveBlocker,
  unsetProviderBindings,
} from '@/components/admin/group/groupProviderBindings'
import { createModelsListState } from '@/components/admin/group/groupsModelsList'
import { directive, parseVue, readSource } from '@/__tests__/helpers/sourceSyntax'
import {
  buildCreateGroupRequest,
  buildUpdateGroupRequest,
  createGroupFormDraft,
  hydrateGroupFormDraft,
} from '../groupFormDraft'

// groupsRoutingOnly.spec.ts covers landed-group billing in the group editor:
// the routing_only draft default, hydration, and request payloads, billing
// group candidate filtering, and the client-side save blocker that keeps an
// unset provider designation from reaching the API. Template assertions pin
// the toggle and bindings section to the shared settings form.

// buildGroup constructs a persisted AdminGroup fixture with optional overrides.
function buildGroup(overrides: Partial<AdminGroup> = {}): AdminGroup {
  return {
    id: 10,
    name: 'Routing Group',
    description: null,
    rate_multiplier: 1,
    is_exclusive: false,
    session_isolation_enabled: false,
    routing_only: false,
    status: 'active',
    scheduler_type: 'basic',
    claude_code_only: false,
    fallback_group_id: null,
    fallback_group_id_on_invalid_request: null,
    unavailable_fallback_group_id: null,
    allow_live: false,
    allow_image_generation: false,
    allow_batch_image_generation: false,
    allowed_protocols: [],
    require_oauth_only: false,
    require_privacy_set: false,
    model_routing: null,
    model_routing_enabled: false,
    routing_policy: {
      enabled: true,
      model_mapping: {},
      restrict_models: false,
      restriction_model_source: 'requested',
      allowed_models: [],
      features: '',
      features_config: {},
    },
    mcp_xml_inject: false,
    sort_order: 0,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  } as AdminGroup
}

// binding constructs one provider binding row with an optional designation.
function binding(providerId: number, billingGroupId: number | null): ProviderBinding {
  return {
    provider_id: providerId,
    provider_name: `provider-${providerId}`,
    platform: 'openai',
    status: 'active',
    billing_group_id: billingGroupId,
  }
}

describe('groups routing-only landed billing', () => {
  // New drafts start non-routing-only, saved values hydrate into the draft,
  // and both create and update payloads carry the flag to the API.
  it('defaults, hydrates, and serializes routing_only', () => {
    const draft = createGroupFormDraft()
    expect(draft.routing_only).toBe(false)

    hydrateGroupFormDraft(draft, buildGroup({ routing_only: true }))
    expect(draft.routing_only).toBe(true)

    const create = buildCreateGroupRequest(draft, [], createModelsListState(), null, (key) => key)
    expect(create.routing_only).toBe(true)
    const update = buildUpdateGroupRequest(draft, [], createModelsListState(), null, (key) => key)
    expect(update.routing_only).toBe(true)

    draft.routing_only = false
    expect(
      buildUpdateGroupRequest(draft, [], createModelsListState(), null, (key) => key).routing_only,
    ).toBe(false)
  })

  // Candidate billing groups exclude routing-only groups and the edited
  // group itself, and labels expose the rate landed requests will bill at.
  it('filters billing group candidates and labels their rates', () => {
    const groups = [
      buildGroup({ id: 10, name: 'Self', routing_only: true }),
      buildGroup({ id: 11, name: 'Cheap', rate_multiplier: 0.5 }),
      buildGroup({ id: 12, name: 'Other Router', routing_only: true }),
      buildGroup({ id: 13, name: 'Standard', rate_multiplier: 1.2 }),
    ]
    const options = buildBillingGroupOptions(groups, 10, (_key, params) =>
      params ? `${params.name} (${params.rate}x)` : '',
    )
    expect(options).toEqual([
      { value: 11, label: 'Cheap (0.5x)' },
      { value: 13, label: 'Standard (1.2x)' },
    ])
  })

  // Saving while routing-only stops before any request when bindings have
  // not loaded or a provider still lacks a billing group; fully assigned
  // and empty binding lists may proceed.
  it('blocks routing-only saves with unloaded or unset bindings', () => {
    expect(routingOnlySaveBlocker(null)).toBe('unloaded')
    expect(routingOnlySaveBlocker([binding(1, 11), binding(2, null)])).toBe('unset')
    expect(routingOnlySaveBlocker([binding(1, 11)])).toBeNull()
    expect(routingOnlySaveBlocker([])).toBeNull()

    const bindings = [binding(1, 11), binding(2, null), binding(3, null)]
    expect(unsetProviderBindings(bindings).map((row) => row.provider_name)).toEqual([
      'provider-2',
      'provider-3',
    ])
    expect(providerBindingUpdates(bindings)).toEqual([
      { provider_id: 1, billing_group_id: 11 },
      { provider_id: 2, billing_group_id: null },
      { provider_id: 3, billing_group_id: null },
    ])
  })

  // The settings form binds the toggle to the shared draft and renders the
  // bindings fields, and the modal persists bindings before updating the
  // group so enabling routing-only succeeds in one save.
  it('connects the toggle, bindings fields, and save order', () => {
    const settings = parseVue('components/admin/group/GroupSettingsForm.vue')
    expect(
      settings.elements.some(
        (element) =>
          element.tag === 'SettingToggleRow' && directive(element, 'model') === 'form.routing_only',
      ),
    ).toBe(true)
    expect(settings.elements.some((element) => element.tag === 'GroupProviderBindingsFields')).toBe(
      true,
    )

    const modal = readSource('views/admin/groups/GroupFormModal.vue')
    const bindingsSave = modal.indexOf('updateProviderBindings(')
    const groupSave = modal.indexOf('adminAPI.groups.update(')
    expect(bindingsSave).toBeGreaterThan(-1)
    expect(groupSave).toBeGreaterThan(bindingsSave)
    expect(modal).toContain('routingOnlySaveBlocker(providerBindings.value)')
  })
})
