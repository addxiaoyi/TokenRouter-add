package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// group_provider_bindings_test.go checks the provider-bindings endpoints'
// wire shapes through the registered admin routes. A fixture administration
// service records decoded assignments so request mapping and response
// fields are verified without storage.

// providerBindingsAdminStub supplies binding reads and records assignment
// writes for endpoint tests.
type providerBindingsAdminStub struct {
	// GroupAdministration provides promoted methods this fixture does not
	// implement; the embedded interface remains nil.
	GroupAdministration // unused embedded administration methods
	// bindings is returned by both binding operations.
	bindings []routing.GroupProviderBinding // supplied binding rows
	// updates records the decoded assignment argument.
	updates []routing.GroupProviderBindingUpdate // recorded assignments
	// groupID records the route group of the latest call.
	groupID int64 // recorded route group ID
}

// ListGroupProviderBindings records the group and returns supplied rows.
func (s *providerBindingsAdminStub) ListGroupProviderBindings(_ context.Context, groupID int64) ([]routing.GroupProviderBinding, error) {
	s.groupID = groupID
	return s.bindings, nil
}

// UpdateGroupProviderBindings records decoded assignments and returns the
// supplied rows as the refreshed list.
func (s *providerBindingsAdminStub) UpdateGroupProviderBindings(_ context.Context, groupID int64, updates []routing.GroupProviderBindingUpdate) ([]routing.GroupProviderBinding, error) {
	s.groupID = groupID
	s.updates = updates
	return s.bindings, nil
}

// TestGroupProviderBindingsEndpoints reads and updates bindings through
// the registered routes. Responses carry provider identity, platform,
// status, and billing_group_id (null when unset) inside the success
// envelope, and the PUT body decodes provider and billing group IDs.
func TestGroupProviderBindingsEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	billingGroupID := int64(12)
	svc := &providerBindingsAdminStub{bindings: []routing.GroupProviderBinding{
		{ProviderID: 21, ProviderName: "assigned", Platform: "openai", Status: "active", BillingGroupID: &billingGroupID},
		{ProviderID: 22, ProviderName: "unset", Platform: "anthropic", Status: "active"},
	}}
	router := gin.New()
	RegisterGroupRoutes(router.Group("/api/v1/admin"), NewGroupHandler(svc))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/admin/groups/11/provider-bindings", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, int64(11), svc.groupID)
	var envelope struct {
		Code int                            `json:"code"`
		Data []GroupProviderBindingResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
	require.Equal(t, 0, envelope.Code)
	require.Len(t, envelope.Data, 2)
	require.Equal(t, "assigned", envelope.Data[0].ProviderName)
	require.Equal(t, "openai", envelope.Data[0].Platform)
	require.NotNil(t, envelope.Data[0].BillingGroupID)
	require.Equal(t, int64(12), *envelope.Data[0].BillingGroupID)
	require.Nil(t, envelope.Data[1].BillingGroupID)
	require.Contains(t, recorder.Body.String(), `"billing_group_id":null`)

	recorder = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/v1/admin/groups/11/provider-bindings",
		strings.NewReader(`{"bindings":[{"provider_id":22,"billing_group_id":12},{"provider_id":21,"billing_group_id":null}]}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Len(t, svc.updates, 2)
	require.Equal(t, int64(22), svc.updates[0].ProviderID)
	require.NotNil(t, svc.updates[0].BillingGroupID)
	require.Equal(t, int64(12), *svc.updates[0].BillingGroupID)
	require.Equal(t, int64(21), svc.updates[1].ProviderID)
	require.Nil(t, svc.updates[1].BillingGroupID)
}
