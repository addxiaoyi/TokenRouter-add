package routing

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	infraerrors "github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
	"github.com/TokenFlux/TokenRouter/internal/protocol"
)

// group_admin_rules.go filters administrative model choices and validates or
// sanitizes saved group controls.
// Custom model choices can include names that current provider and group rules
// cannot serve. Administrative candidates intersect the requestable patterns
// with a normalized custom list, keeping the administrator's selected order.
// When every selected name is ineligible, that intersection remains empty in
// GroupAdmin's candidate response.
//
// The same saved group settings also govern fallback validation and
// compatibility controls. An unavailable-fallback target must be saved and
// active, and a persisted source group cannot name itself as that target.
// Administrative reasoning controls are sanitized through OpenAI's effort
// vocabulary, while the legacy Messages flag follows authoritative protocol
// admission before GroupAdmin returns the group.

// ValidateUnavailableFallbackGroup requires an existing active
// unavailable-fallback target and rejects the source group itself. Pass zero
// for a group being created; platform is retained in the signature but does not
// constrain the target.
func (s *GroupAdmin) ValidateUnavailableFallbackGroup(ctx context.Context, currentGroupID int64, platform string, fallbackGroupID int64) error {
	if currentGroupID > 0 && currentGroupID == fallbackGroupID {
		return fmt.Errorf("cannot set self as unavailable fallback group")
	}
	fallbackGroup, err := s.groupRepo.GetByIDLite(ctx, fallbackGroupID)
	if err != nil {
		return fmt.Errorf("unavailable fallback group not found: %w", err)
	}
	if !fallbackGroup.IsActive() {
		return fmt.Errorf("unavailable fallback group must be active")
	}
	return nil
}

// FilterModelsListCandidates returns selected model IDs admitted by exact or
// trailing-wildcard candidate patterns, in the administrator's selected order.
// It trims and deduplicates selected names before checking them, while candidate
// patterns are trimmed for comparison.
//
// An empty candidate slice or a selection with no usable names returns nil.
// Populated inputs with no matching names return an allocated empty slice,
// allowing GroupAdmin's candidate response to retain an empty intersection.
// The returned collection has its own storage.
func FilterModelsListCandidates(candidates []string, selectedModels []string) []string {
	normalizedSelected := NormalizeGroupModelsListConfig(GroupModelsListConfig{
		Enabled: true,
		Models:  selectedModels,
	}).Models
	if len(normalizedSelected) == 0 {
		return nil
	}

	if len(candidates) == 0 {
		return nil
	}

	allowed := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" {
			allowed = append(allowed, candidate)
		}
	}

	// Iterate selected names when intersecting with requestable patterns so the
	// model picker retains administrator order even after candidate enumeration is
	// sorted.
	filtered := make([]string, 0, len(normalizedSelected))
	for _, model := range normalizedSelected {
		if ModelsListCandidateAllowsModel(allowed, model) {
			filtered = append(filtered, model)
		}
	}
	return filtered
}

// ModelsListCandidateAllowsModel reports whether an exact or trailing-wildcard
// candidate admits the selected ID. Matching is case-sensitive and inputs are
// used as supplied; a bare asterisk accepts every model.
func ModelsListCandidateAllowsModel(availablePatterns []string, model string) bool {
	for _, pattern := range availablePatterns {
		if pattern == model {
			return true
		}
		if strings.HasSuffix(pattern, "*") && strings.HasPrefix(model, strings.TrimSuffix(pattern, "*")) {
			return true
		}
	}
	return false
}

// SanitizeGroupReasoningEffortPolicy normalizes stored effort caps and mappings
// in place using the OpenAI effort vocabulary. Nil groups are ignored; invalid
// caps are cleared, invalid mapping collections become empty, and unsupported
// over-limit actions select downgrade.
func SanitizeGroupReasoningEffortPolicy(group *Group) {
	if group == nil {
		return
	}
	maxEffort, maxErr := NormalizeMaxReasoningEffortForPlatform(PlatformOpenAI, group.MaxReasoningEffort)
	mappings, mappingsErr := NormalizeReasoningEffortMappings(PlatformOpenAI, group.ReasoningEffortMappings)
	// Invalid saved caps and mapping collections are cleared independently so one
	// unusable control does not erase another valid reasoning setting on the
	// group.
	if maxErr != nil {
		maxEffort = ""
	}
	if mappingsErr != nil {
		mappings = []ReasoningEffortMapping{}
	}
	overLimit := NormalizeMaxReasoningEffortOverLimit(group.MaxReasoningEffortOverLimit)
	// Unrecognized saved actions use downgrade, matching the administrative
	// default that caps excessive effort instead of introducing a rejection
	// policy.
	if overLimit == "" {
		overLimit = ReasoningEffortOverLimitDowngrade
	}
	group.MaxReasoningEffort = maxEffort
	group.MaxReasoningEffortOverLimit = overLimit
	group.ReasoningEffortMappings = mappings
}

// SanitizeGroupMessagesDispatchFields updates the legacy Messages flag from
// authoritative protocol admission. Nil groups are ignored, and
// DefaultMappedModel remains stored separately so this compatibility mirror
// cannot change a configured model mapping.
func SanitizeGroupMessagesDispatchFields(g *Group) {
	if g == nil {
		return
	}

	// Synchronize the compatibility mirror before GroupAdmin returns a group;
	// request admission consults AllowedProtocols, so this field follows that
	// authoritative selection.
	g.AllowMessagesDispatch = g.AllowsClientProtocol(protocol.ProtocolAnthropicMessages)
}

// validateBillingGroupTarget checks one landed billing group selection for
// the group identified by groupID. The target must exist, must not be the
// group itself, and must not be routing-only, because a routing-only group
// has no price of its own to bill from. Soft-deleted targets read as
// missing through GetByIDLite and are rejected the same way.
func (s *GroupAdmin) validateBillingGroupTarget(ctx context.Context, groupID, billingGroupID int64) error {
	if billingGroupID == groupID {
		return infraerrors.Newf(infraerrors.Category(400), "INVALID_BILLING_GROUP", "billing group cannot be the group itself")
	}
	target, err := s.groupRepo.GetByIDLite(ctx, billingGroupID)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return infraerrors.Newf(infraerrors.Category(400), "INVALID_BILLING_GROUP", "billing group %d not found", billingGroupID)
		}
		return err
	}
	if target.RoutingOnly {
		return infraerrors.Newf(infraerrors.Category(400), "INVALID_BILLING_GROUP", "billing group %d (%s) is routing-only and cannot price requests", target.ID, target.Name)
	}
	return nil
}

// validateRoutingOnlyBindings requires every binding of a group becoming
// routing-only to name a valid billing group, so no landed provider can
// serve a request without a price source. The error lists each unset
// provider by ID and name, plus any binding whose stored billing group no
// longer validates.
func (s *GroupAdmin) validateRoutingOnlyBindings(ctx context.Context, groupID int64) error {
	bindings, err := s.groupRepo.ListProviderBindings(ctx, groupID)
	if err != nil {
		return err
	}
	var unset []string
	validated := make(map[int64]error)
	for _, binding := range bindings {
		if binding.BillingGroupID == nil {
			unset = append(unset, fmt.Sprintf("%d (%s)", binding.ProviderID, binding.ProviderName))
			continue
		}
		targetID := *binding.BillingGroupID
		if _, seen := validated[targetID]; !seen {
			validated[targetID] = s.validateBillingGroupTarget(ctx, groupID, targetID)
		}
		if validated[targetID] != nil {
			return validated[targetID]
		}
	}
	if len(unset) > 0 {
		return infraerrors.Newf(infraerrors.Category(400), "ROUTING_ONLY_BINDINGS_UNSET",
			"routing-only group requires a billing group on every provider binding; unset providers: %s", strings.Join(unset, ", "))
	}
	return nil
}

// validateNotReferencedAsBillingGroup rejects making a group routing-only
// while bindings in other groups name it as their billing group, because
// those requests would lose their price source.
func (s *GroupAdmin) validateNotReferencedAsBillingGroup(ctx context.Context, groupID int64) error {
	count, err := s.groupRepo.CountProviderBindingsByBillingGroup(ctx, groupID, groupID)
	if err != nil {
		return err
	}
	if count > 0 {
		return infraerrors.Newf(infraerrors.Category(400), "GROUP_IS_BILLING_GROUP",
			"group is the billing group for %d provider binding(s) in other groups and cannot become routing-only", count)
	}
	return nil
}

// routingOnlyCopiedProvidersError reports copied providers that would enter
// a routing-only group without billing groups. Membership copying binds
// providers without landed billing assignments, so creation and replacement
// copies cannot satisfy the routing-only invariant on their own.
func routingOnlyCopiedProvidersError(providerIDs []int64) error {
	ids := append([]int64(nil), providerIDs...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	parts := make([]string, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		parts = append(parts, fmt.Sprintf("%d", id))
	}
	return infraerrors.Newf(infraerrors.Category(400), "ROUTING_ONLY_BINDINGS_UNSET",
		"routing-only group requires a billing group on every provider binding; copied providers have none: %s", strings.Join(parts, ", "))
}
