package httpapi

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/routing"
	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// group_provider_bindings.go handles landed billing group assignments on a
// group's provider bindings.
// A routing-only group only selects providers; each binding names the
// billing group that prices the requests it lands. Administrators read the
// current assignments and replace selected ones in bulk through these
// endpoints, while GroupAdmin owns validation of bound providers and
// billing group targets.

// GroupProviderBindingResponse is one provider binding with its landed
// billing group assignment.
type GroupProviderBindingResponse struct {
	ProviderID   int64  `json:"provider_id"`   // bound provider identifier
	ProviderName string `json:"provider_name"` // bound provider display name
	Platform     string `json:"platform"`      // bound provider platform name
	Status       string `json:"status"`        // bound provider availability status
	// BillingGroupID names the group pricing requests this binding serves
	// for a routing-only entry group; null keeps entry-group billing.
	BillingGroupID *int64 `json:"billing_group_id"`
}

// UpdateGroupProviderBindingsRequest carries bulk landed billing group
// assignments for existing bindings of the route's group.
type UpdateGroupProviderBindingsRequest struct {
	// Bindings lists the assignments to apply; unlisted bindings keep their
	// current billing group, and a null billing_group_id clears one.
	Bindings []GroupProviderBindingUpdateRequest `json:"bindings"`
}

// GroupProviderBindingUpdateRequest assigns one bound provider its landed
// billing group.
type GroupProviderBindingUpdateRequest struct {
	ProviderID     int64  `json:"provider_id"`      // bound provider identifier
	BillingGroupID *int64 `json:"billing_group_id"` // landed billing group, or null to clear
}

// groupProviderBindingResponses maps administration bindings into the
// response shape, always returning an allocated slice so an unbound group
// serializes as an empty array.
func groupProviderBindingResponses(bindings []routing.GroupProviderBinding) []GroupProviderBindingResponse {
	out := make([]GroupProviderBindingResponse, 0, len(bindings))
	for _, binding := range bindings {
		out = append(out, GroupProviderBindingResponse{
			ProviderID:     binding.ProviderID,
			ProviderName:   binding.ProviderName,
			Platform:       binding.Platform,
			Status:         binding.Status,
			BillingGroupID: binding.BillingGroupID,
		})
	}
	return out
}

// ListProviderBindings returns the route group's provider bindings with
// their landed billing groups. Parse failures become bad requests, and a
// missing group surfaces the administration error.
func (h *GroupHandler) ListProviderBindings(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		httpx.BadRequest(c, "Invalid group ID")
		return
	}
	bindings, err := h.adminService.ListGroupProviderBindings(c.Request.Context(), groupID)
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, groupProviderBindingResponses(bindings))
}

// UpdateProviderBindings strictly decodes bulk landed billing group
// assignments for the route's group and returns the refreshed binding
// list. GroupAdmin rejects providers not bound to the group and billing
// groups that are missing, the group itself, or routing-only.
func (h *GroupHandler) UpdateProviderBindings(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		httpx.BadRequest(c, "Invalid group ID")
		return
	}
	var req UpdateGroupProviderBindingsRequest
	if err := httpx.BindJSONStrict(c, &req); err != nil {
		httpx.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	updates := make([]routing.GroupProviderBindingUpdate, 0, len(req.Bindings))
	for _, binding := range req.Bindings {
		updates = append(updates, routing.GroupProviderBindingUpdate{
			ProviderID:     binding.ProviderID,
			BillingGroupID: binding.BillingGroupID,
		})
	}
	bindings, err := h.adminService.UpdateGroupProviderBindings(c.Request.Context(), groupID, updates)
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, groupProviderBindingResponses(bindings))
}
