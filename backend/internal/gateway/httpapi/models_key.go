package httpapi

import (
	"context"
	"errors"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	"github.com/TokenFlux/TokenRouter/internal/billing"
	"github.com/TokenFlux/TokenRouter/internal/routing"
	"github.com/TokenFlux/TokenRouter/internal/routing/capability"
)

// models_key.go provides credential-free model choices for authenticated panel
// workflows. Selection shares the gateway's custom-list and Key-alias rules,
// while routing supplies the supported protocols. Display metadata enriches
// eligible identities and never contributes additional requestable names.
//
// Composite choices preserve binding order and prepend the saved group prefix
// after resolving aliases within that group. This keeps a public request ID
// attached to its own authorized target rather than borrowing another group's
// availability. The caller validates Key ownership and lifecycle before invoking
// this reader; subscription-only choices also require an effective owned grant.

// KeyModel describes a request identity without exposing its credential.
type KeyModel struct {
	ID          string                  `json:"id"`           // complete request identity
	DisplayName string                  `json:"display_name"` // effective model label
	Protocols   []capability.ProtocolID `json:"protocols"`    // supported entry protocols
}

// KeyModels reads model choices for a previously authenticated personal Key.
// Callers supply the effective pinned subscription in subscription-only mode.
// Unavailable groups remain absent and resolver failures return an error instead
// of a partial catalogue. This operation performs no upstream model requests.
func (h *ModelsHandler) KeyModels(ctx context.Context, key *apikey.APIKey, subscription *billing.UserSubscription) ([]KeyModel, error) {
	if h == nil || h.backend == nil || !h.backend.Available() || key == nil {
		return nil, errors.New("model catalogue unavailable")
	}
	choices := make([]KeyModel, 0)
	bindings := key.CompositeGroups
	if !key.IsComposite {
		bindings = []apikey.APIKeyCompositeGroup{{Group: key.Group}}
	}
	seen := make(map[string]bool)
	for _, binding := range bindings {
		group := binding.Group
		if group != nil && !CompositeGroupAvailableToUser(key, subscription, group) {
			continue
		}
		if key.IsComposite && group == nil {
			continue
		}
		var groupID *int64
		if group != nil {
			groupID = &group.ID
		}
		resolution := h.backend.Resolve(ctx, groupID, "")
		if resolution.Err != nil {
			return nil, resolution.Err
		}
		labels := make(map[string]string)
		if h.attributes != nil && groupID != nil {
			attributes, err := h.attributes.ResolveModels(ctx, *groupID, resolution.Models)
			if err != nil {
				return nil, err
			}
			for id, attributes := range attributes {
				if attributes.Attributes.DisplayName != nil {
					labels[id] = *attributes.Attributes.DisplayName
				}
			}
		}
		byID := make(map[string]routing.RequestableModel, len(resolution.Models))
		for _, model := range resolution.Models {
			byID[model.ID] = model
		}
		for _, id := range keyGroupModelIDs(key, group, resolution.Models) {
			target := id
			if mapped, changed := key.ResolveModelMapping(id); changed {
				target = mapped
			}
			label := labels[target]
			if label == "" && h.catalog != nil {
				label = h.catalog.Model(target).DisplayName
			}
			if label == "" {
				label = target
			}
			publicID := id
			if key.IsComposite {
				publicID = binding.Prefix + "/" + id
			}
			if seen[publicID] {
				continue
			}
			seen[publicID] = true
			protocols := append([]capability.ProtocolID{}, byID[target].Protocols...)
			choices = append(choices, KeyModel{ID: publicID, DisplayName: label, Protocols: protocols})
		}
	}
	return choices, nil
}

// keyGroupModelIDs applies display restrictions before expanding concrete aliases.
// Gateway and panel callers share this ordering so an alias appears only when
// its target survives the same group's configured model-list restrictions.
func keyGroupModelIDs(key *apikey.APIKey, group *routing.Group, models []routing.RequestableModel) []string {
	ids := routing.RequestableModelIDs(models)
	if customListEnabled(group) {
		ids = FilterModelsByCustomList(ids, nil, group.ModelsListConfig.Models)
	}
	if key != nil {
		ids = apikey.AppendAPIKeyModelAliases(ids, key.ModelMapping)
	}
	return ids
}
