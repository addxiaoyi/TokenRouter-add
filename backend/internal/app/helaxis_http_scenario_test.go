package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	"github.com/TokenFlux/TokenRouter/internal/helaxis"
	helaxishttp "github.com/TokenFlux/TokenRouter/internal/helaxis/httpapi"
	helaxisredis "github.com/TokenFlux/TokenRouter/internal/helaxis/rediscache"
	"github.com/TokenFlux/TokenRouter/internal/identity"
	identityhttp "github.com/TokenFlux/TokenRouter/internal/identity/httpapi"
	"github.com/TokenFlux/TokenRouter/internal/modelcatalog"
	"github.com/TokenFlux/TokenRouter/internal/protocol"
	"github.com/TokenFlux/TokenRouter/internal/provider"
	"github.com/TokenFlux/TokenRouter/internal/routing"
	"github.com/TokenFlux/TokenRouter/internal/routing/capability"
	"github.com/TokenFlux/TokenRouter/internal/server/middleware"
)

// helaxis_http_scenario_test.go exercises pairing through registered HTTP handlers
// for both the legacy helAxis routes and the generic OAuth device routes,
// production API Key creation, and requestable-model resolution. Miniredis stores
// the short-lived ceremony, while focused repository and session fixtures retain
// current account permissions, the accepted group binding, and one-time Key writes.

// helaxisKeyRepository records credentials persisted by the API Key service.
type helaxisKeyRepository struct {
	apikey.APIKeyRepository
	keys []*apikey.APIKey // generated personal credentials
}

// helaxisUserRepository supplies the current account for Key creation.
type helaxisUserRepository struct {
	user *identity.User // active authenticated fixture account
}

// helaxisGroupRepository supplies active groups for listing and Key binding.
type helaxisGroupRepository struct {
	routing.GroupRepository
	groups []routing.Group // account-visible fixture groups
}

// helaxisCatalogueRules provides finite configured request names for one provider.
type helaxisCatalogueRules struct {
	models []string // configured requestable model identifiers
}

// helaxisCataloguePolicies supplies the account group's currently admitted protocol.
type helaxisCataloguePolicies struct {
	routing.CataloguePolicies
	groupID int64 // policy owner used by resolver reads
}

// helaxisWindowAllower admits test requests without external rate storage.
type helaxisWindowAllower struct{}

// helaxisSessionUsers resolves the active account used by JWT validation.
type helaxisSessionUsers struct {
	user *identity.User // currently signed-in test account
}

// GetByKeyForAuth returns a fresh persisted fixture record for current credential authentication.
func (r *helaxisKeyRepository) GetByKeyForAuth(_ context.Context, text string) (*apikey.APIKey, error) {
	for _, key := range r.keys {
		if key.Key == text {
			return apikey.CopyAPIKey(key), nil
		}
	}
	return nil, apikey.ErrAPIKeyNotFound
}

// ListHelAxisAccountKeys returns this owner's account credentials for the management route.
func (r *helaxisKeyRepository) ListHelAxisAccountKeys(_ context.Context, userID int64) ([]apikey.APIKey, error) {
	keys := make([]apikey.APIKey, 0)
	for _, key := range r.keys {
		if key.UserID == userID && apikey.IsHelAxisAccountKey(key) {
			keys = append(keys, *apikey.CopyAPIKey(key))
		}
	}
	return keys, nil
}

// GetByID returns the currently stored grant for ownership validation before revocation.
func (r *helaxisKeyRepository) GetByID(_ context.Context, id int64) (*apikey.APIKey, error) {
	for _, key := range r.keys {
		if key.ID == id {
			return apikey.CopyAPIKey(key), nil
		}
	}
	return nil, apikey.ErrAPIKeyNotFound
}

// DeleteWithAudit removes one credential, making all later authenticated reads reject it.
func (r *helaxisKeyRepository) DeleteWithAudit(_ context.Context, id int64) error {
	for i, key := range r.keys {
		if key.ID == id {
			r.keys = append(r.keys[:i], r.keys[i+1:]...)
			return nil
		}
	}
	return apikey.ErrAPIKeyNotFound
}

// Create stores one Key record and fills its fixture ID.
func (r *helaxisKeyRepository) Create(_ context.Context, key *apikey.APIKey) error {
	key.ID = int64(len(r.keys) + 1)
	r.keys = append(r.keys, key)
	return nil
}

// GetByID returns the configured fixture account.
func (r helaxisUserRepository) GetByID(context.Context, int64) (*identity.User, error) {
	return r.user, nil
}

// GetByID returns the selected group from the current fixture.
func (r helaxisGroupRepository) GetByID(_ context.Context, groupID int64) (*routing.Group, error) {
	for index := range r.groups {
		if r.groups[index].ID == groupID {
			return &r.groups[index], nil
		}
	}
	return nil, routing.ErrGroupNotFound
}

// GetByIDLite reads a target using the group's ordinary repository view.
func (r helaxisGroupRepository) GetByIDLite(ctx context.Context, groupID int64) (*routing.Group, error) {
	return r.GetByID(ctx, groupID)
}

// ListActive returns only fixture groups whose saved state is enabled.
func (r helaxisGroupRepository) ListActive(context.Context) ([]routing.Group, error) {
	active := make([]routing.Group, 0, len(r.groups))
	for _, group := range r.groups {
		if group.IsActive() {
			active = append(active, group)
		}
	}
	return active, nil
}

// ConfiguredModels returns saved request names for resolver candidate generation.
func (r helaxisCatalogueRules) ConfiguredModels() []string { return r.models }

// Mapping reports that the scenario provider has no model alias rules.
func (helaxisCatalogueRules) Mapping() map[string]string { return nil }

// Supports admits candidates that came from the configured provider model list.
func (helaxisCatalogueRules) Supports(context.Context, string) bool { return true }

// UpstreamModels keeps supported client candidates on the saved provider identity.
func (r helaxisCatalogueRules) UpstreamModels(_ context.Context, model string) []string {
	for _, candidate := range r.models {
		if candidate == model {
			return []string{candidate}
		}
	}
	return nil
}

// GetGroupPolicy admits OpenAI Responses for the selected routing group.
func (p helaxisCataloguePolicies) GetGroupPolicy(_ context.Context, groupID int64) (*routing.GroupPolicyView, error) {
	if groupID != p.groupID {
		return nil, routing.ErrGroupNotFound
	}
	return &routing.GroupPolicyView{GroupRoutingPolicy: routing.GroupRoutingPolicy{Enabled: true}, AllowedProtocols: []protocol.ProtocolID{protocol.ProtocolOpenAIResponses}}, nil
}

// GetPricingConfigForGroup leaves the resolver on its default billing identity.
func (helaxisCataloguePolicies) GetPricingConfigForGroup(context.Context, int64) (*routing.PricingConfig, error) {
	return nil, nil
}

// Allow reports an accepted request for each registered route bucket.
func (helaxisWindowAllower) Allow(context.Context, string, int, time.Duration) (bool, int64, time.Duration, error) {
	return true, 1, 0, nil
}

// GetByID supplies current account status and token version to JWTAuth.
func (r helaxisSessionUsers) GetByID(context.Context, int64) (*identity.User, error) {
	return r.user, nil
}

// TestHelAxisDeviceAuthorizationHTTP follows native pairing, browser login,
// model review, approval, and API Key receipt through registered production routes.
// Only the authenticated browser may select its current personal group, and only
// the native poller may receive that group's one-time, thirty-day credential.
// A repeated approval or poll retains its conflict or consumed behavior without
// inserting a second Key, protecting the account against duplicate billing identities.
func TestHelAxisDeviceAuthorizationHTTP(t *testing.T) {
	miniredisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: miniredisServer.Addr()})
	// Close the Redis client after route execution has finished using its test server.
	t.Cleanup(func() { require.NoError(t, redisClient.Close()) })

	now := time.Date(2026, time.December, 20, 6, 0, 0, 0, time.UTC)
	user := &identity.User{ID: 41, Email: "helaxis@example.com", Role: identity.RoleUser, Status: identity.StatusActive}
	user.TokenVersion = identity.ResolvedTokenVersion(user)
	user.TokenVersionResolved = true
	group := routing.Group{ID: 23, Name: "standard", DisplayName: "Standard models", RateMultiplier: 1, RoutingOnly: true, Status: routing.StatusActive}
	keyRepository := &helaxisKeyRepository{}
	emptyGroup := routing.Group{ID: 24, Name: "empty", RateMultiplier: 1, Status: routing.StatusActive}
	claudeCodeGroup := routing.Group{ID: 25, Name: "claude-code", RateMultiplier: 1, Status: routing.StatusActive, ClaudeCodeOnly: true}
	groups := helaxisGroupRepository{groups: []routing.Group{group, emptyGroup, claudeCodeGroup}}
	keyService := apikey.NewAPIKeyService(
		keyRepository,
		helaxisUserRepository{user: user},
		groups,
		nil,
		nil,
		nil,
		&apikey.Options{Now: func() time.Time { return now }},
	)

	groupID := group.ID
	catalogueReads := 0
	catalogueProvider := routing.CatalogueProvider{
		ProviderSnapshot: provider.ProviderSnapshot{
			ID: 7, Platform: capability.PlatformOpenAI, Type: capability.ProviderTypeAPIKey,
			EnabledProtocols: []capability.ProtocolID{capability.ProtocolOpenAIResponses},
		},
		ProviderGroupIDs: []int64{groupID},
		Rules:            helaxisCatalogueRules{models: []string{"gpt-scenario"}},
	}
	unrelatedProvider := catalogueProvider
	unrelatedProvider.ID = 8
	unrelatedProvider.ProviderGroupIDs = []int64{99}
	unrelatedProvider.Rules = helaxisCatalogueRules{models: []string{"private-model"}}
	catalogue := &routing.RequestableCatalogue{
		Read: func(_ context.Context, scope *int64) ([]routing.CatalogueProvider, error) {
			catalogueReads++
			if scope == nil {
				return []routing.CatalogueProvider{catalogueProvider, unrelatedProvider}, nil
			}
			if *scope == groupID {
				return []routing.CatalogueProvider{catalogueProvider}, nil
			}
			return nil, nil
		},
		Resolver: routing.RequestableResolver{
			Attributes: &routing.ModelAttributeService{
				Catalog: routing.ModelAttributeCatalog{Lookup: func(string) modelcatalog.Attributes { return modelcatalog.Attributes{} }},
			},
			GroupPolicies: helaxisCataloguePolicies{groupID: groupID},
		},
	}
	handler := &helaxishttp.Handler{
		Service: &helaxis.Service{Pairings: helaxisredis.New(redisClient), Keys: keyService, Catalogue: catalogue},
		Keys:    keyService,
		URLs: func(context.Context) (string, string, error) {
			return "https://site.example.com", "https://api.example.com/gateway/v1", nil
		},
	}

	gin.SetMode(gin.TestMode)
	sessionService := identity.NewSessionService(identity.SessionOptions{Secret: "helaxis-http-scenario", ExpireHour: 1}, nil, nil, nil, nil)
	accessToken, err := sessionService.GenerateToken(t.Context(), user)
	require.NoError(t, err)
	security := httpRouteSecurity{
		JWT:         identityhttp.JWTAuth(sessionService, helaxisSessionUsers{user: user}, nil, nil, nil),
		BackendUser: func(c *gin.Context) { c.Next() },
		Audit:       func(c *gin.Context) { c.Next() },
		Panel:       middleware.NewPanelRateLimiter(nil, nil),
		AuthLimiter: middleware.NewRateLimiter(helaxisWindowAllower{}),
	}
	router := gin.New()
	registerHelaxisDeviceRoutes(router.Group("/api/v1"), security, handler)

	unauthenticatedReview := httptest.NewRecorder()
	router.ServeHTTP(unauthenticatedReview, httptest.NewRequest(http.MethodGet, "/api/v1/helaxis/device/authorization?user_code=ABCD-EFGH", nil))
	require.Equal(t, http.StatusUnauthorized, unauthenticatedReview.Code)

	started := helaxisHTTPPost(router, "/api/v1/helaxis/device", "{\"client_name\":\"helAxis\"}", "")
	require.Equal(t, http.StatusOK, started.Code, started.Body.String())
	deviceCode := gjson.Get(started.Body.String(), "data.device_code").String()
	userCode := gjson.Get(started.Body.String(), "data.user_code").String()
	require.NotEmpty(t, deviceCode)
	require.Equal(t, "https://site.example.com/helaxis/authorize?user_code="+userCode, gjson.Get(started.Body.String(), "data.verification_uri_complete").String())

	pollBody := "{\"device_code\":" + jsonString(t, deviceCode) + "}"
	initialPoll := helaxisHTTPPost(router, "/api/v1/helaxis/device/status", pollBody, "")
	require.Equal(t, http.StatusOK, initialPoll.Code, initialPoll.Body.String())
	require.Equal(t, "pending", gjson.Get(initialPoll.Body.String(), "data.status").String())
	require.False(t, gjson.Get(initialPoll.Body.String(), "data.credential").Exists())

	reviewed := httptest.NewRecorder()
	router.ServeHTTP(reviewed, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/device/authorization?user_code="+userCode, "", accessToken))
	require.Equal(t, http.StatusOK, reviewed.Code, reviewed.Body.String())
	require.Equal(t, 1, catalogueReads)
	require.Equal(t, userCode, gjson.Get(reviewed.Body.String(), "data.user_code").String())
	require.Equal(t, "helAxis", gjson.Get(reviewed.Body.String(), "data.client_name").String())
	require.Equal(t, int64(30), gjson.Get(reviewed.Body.String(), "data.key_lifetime_days").Int())
	require.Equal(t, "standard", gjson.Get(reviewed.Body.String(), "data.groups.0.name").String())
	require.True(t, gjson.Get(reviewed.Body.String(), "data.groups.0.available").Bool())
	require.True(t, gjson.Get(reviewed.Body.String(), "data.groups.0.routing_only").Bool())
	require.Equal(t, "gpt-scenario", gjson.Get(reviewed.Body.String(), "data.groups.0.models.0").String())
	require.Equal(t, string(protocol.ProtocolOpenAIResponses), gjson.Get(reviewed.Body.String(), "data.groups.0.model_protocols.gpt-scenario.0").String())
	require.Equal(t, int64(2), gjson.Get(reviewed.Body.String(), "data.groups.#").Int())
	require.Equal(t, "empty", gjson.Get(reviewed.Body.String(), "data.groups.1.name").String())
	require.False(t, gjson.Get(reviewed.Body.String(), "data.groups.1.available").Bool())
	require.Equal(t, "no-chat-models", gjson.Get(reviewed.Body.String(), "data.groups.1.unavailable_reason").String())
	require.NotContains(t, reviewed.Body.String(), "private-model")
	require.NotContains(t, reviewed.Body.String(), "device_code")
	require.NotContains(t, reviewed.Body.String(), "access_token")

	claudeCodeApproval := httptest.NewRecorder()
	claudeCodeBody := "{\"user_code\":" + jsonString(t, userCode) + ",\"group_id\":25}"
	router.ServeHTTP(claudeCodeApproval, helaxisAuthenticatedRequest(http.MethodPost, "/api/v1/helaxis/device/authorization", claudeCodeBody, accessToken))
	require.Equal(t, http.StatusForbidden, claudeCodeApproval.Code, claudeCodeApproval.Body.String())
	require.Equal(t, 1, catalogueReads)

	approvalBody := "{\"user_code\":" + jsonString(t, userCode) + ",\"group_id\":23}"
	approved := httptest.NewRecorder()
	router.ServeHTTP(approved, helaxisAuthenticatedRequest(http.MethodPost, "/api/v1/helaxis/device/authorization", approvalBody, accessToken))
	require.Equal(t, http.StatusOK, approved.Code, approved.Body.String())
	require.Equal(t, 2, catalogueReads)
	require.Equal(t, "approved", gjson.Get(approved.Body.String(), "data.status").String())
	require.Equal(t, groupID, gjson.Get(approved.Body.String(), "data.group.id").Int())
	require.NotContains(t, approved.Body.String(), "access_token")
	require.Empty(t, keyRepository.keys)

	repeatedApproval := httptest.NewRecorder()
	router.ServeHTTP(repeatedApproval, helaxisAuthenticatedRequest(http.MethodPost, "/api/v1/helaxis/device/authorization", approvalBody, accessToken))
	require.Equal(t, http.StatusConflict, repeatedApproval.Code, repeatedApproval.Body.String())

	credentialPoll := helaxisHTTPPost(router, "/api/v1/helaxis/device/status", pollBody, "")
	require.Equal(t, http.StatusOK, credentialPoll.Code, credentialPoll.Body.String())
	require.Equal(t, 3, catalogueReads)
	require.Equal(t, "approved", gjson.Get(credentialPoll.Body.String(), "data.status").String())
	require.NotEmpty(t, gjson.Get(credentialPoll.Body.String(), "data.credential.access_token").String())
	require.Equal(t, "https://api.example.com/gateway/v1", gjson.Get(credentialPoll.Body.String(), "data.credential.base_url").String())
	require.Equal(t, "https://api.example.com/gateway/v1", gjson.Get(credentialPoll.Body.String(), "data.credential.protocol_base_urls.openai_responses").String())
	require.Len(t, keyRepository.keys, 1)
	require.Equal(t, groupID, *keyRepository.keys[0].GroupID)
	require.Equal(t, "helAxis · standard", keyRepository.keys[0].Name)
	require.Equal(t, 30*24*time.Hour, keyRepository.keys[0].ExpiresAt.Sub(now))
	require.NotContains(t, credentialPoll.Body.String(), deviceCode)

	consumedPoll := helaxisHTTPPost(router, "/api/v1/helaxis/device/status", pollBody, "")
	require.Equal(t, http.StatusOK, consumedPoll.Code, consumedPoll.Body.String())
	require.Equal(t, "consumed", gjson.Get(consumedPoll.Body.String(), "data.status").String())
	require.False(t, gjson.Get(consumedPoll.Body.String(), "data.credential").Exists())
	require.Len(t, keyRepository.keys, 1)

	// The generic OAuth device routes serve Magpie end to end: the generic
	// verification page, a 365-day lifetime disclosed at review, and a
	// Magpie-named credential delivered only through polling.
	invalidClient := helaxisHTTPPost(router, "/api/v1/oauth/device/start", "{\"client_name\":\"UnknownClient\"}", "")
	require.Equal(t, http.StatusBadRequest, invalidClient.Code, invalidClient.Body.String())

	magpieStarted := helaxisHTTPPost(router, "/api/v1/oauth/device/start", "{\"client_name\":\"Magpie\"}", "")
	require.Equal(t, http.StatusOK, magpieStarted.Code, magpieStarted.Body.String())
	magpieDeviceCode := gjson.Get(magpieStarted.Body.String(), "data.device_code").String()
	magpieUserCode := gjson.Get(magpieStarted.Body.String(), "data.user_code").String()
	require.NotEmpty(t, magpieDeviceCode)
	require.Equal(t, "https://site.example.com/authorize", gjson.Get(magpieStarted.Body.String(), "data.verification_uri").String())
	require.Equal(t, "https://site.example.com/authorize?user_code="+magpieUserCode, gjson.Get(magpieStarted.Body.String(), "data.verification_uri_complete").String())

	magpiePollBody := "{\"device_code\":" + jsonString(t, magpieDeviceCode) + "}"
	magpiePending := helaxisHTTPPost(router, "/api/v1/oauth/device/status", magpiePollBody, "")
	require.Equal(t, http.StatusOK, magpiePending.Code, magpiePending.Body.String())
	require.Equal(t, "pending", gjson.Get(magpiePending.Body.String(), "data.status").String())

	unauthenticatedOAuthReview := httptest.NewRecorder()
	router.ServeHTTP(unauthenticatedOAuthReview, httptest.NewRequest(http.MethodGet, "/api/v1/oauth/device/authorization?user_code="+magpieUserCode, nil))
	require.Equal(t, http.StatusUnauthorized, unauthenticatedOAuthReview.Code)

	magpieReviewed := httptest.NewRecorder()
	router.ServeHTTP(magpieReviewed, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/oauth/device/authorization?user_code="+magpieUserCode, "", accessToken))
	require.Equal(t, http.StatusOK, magpieReviewed.Code, magpieReviewed.Body.String())
	require.Equal(t, "Magpie", gjson.Get(magpieReviewed.Body.String(), "data.client_name").String())
	require.Equal(t, int64(365), gjson.Get(magpieReviewed.Body.String(), "data.key_lifetime_days").Int())
	require.NotContains(t, magpieReviewed.Body.String(), "device_code")
	require.NotContains(t, magpieReviewed.Body.String(), "access_token")

	magpieApprovalBody := "{\"user_code\":" + jsonString(t, magpieUserCode) + ",\"group_id\":23}"
	magpieApproved := httptest.NewRecorder()
	router.ServeHTTP(magpieApproved, helaxisAuthenticatedRequest(http.MethodPost, "/api/v1/oauth/device/authorization", magpieApprovalBody, accessToken))
	require.Equal(t, http.StatusOK, magpieApproved.Code, magpieApproved.Body.String())
	require.Equal(t, "approved", gjson.Get(magpieApproved.Body.String(), "data.status").String())
	require.NotContains(t, magpieApproved.Body.String(), "access_token")
	require.Len(t, keyRepository.keys, 1)

	magpieCredentialPoll := helaxisHTTPPost(router, "/api/v1/oauth/device/status", magpiePollBody, "")
	require.Equal(t, http.StatusOK, magpieCredentialPoll.Code, magpieCredentialPoll.Body.String())
	require.Equal(t, "approved", gjson.Get(magpieCredentialPoll.Body.String(), "data.status").String())
	require.NotEmpty(t, gjson.Get(magpieCredentialPoll.Body.String(), "data.credential.access_token").String())
	require.Len(t, keyRepository.keys, 2)
	require.Equal(t, groupID, *keyRepository.keys[1].GroupID)
	require.Equal(t, "Magpie · standard", keyRepository.keys[1].Name)
	require.Equal(t, 365*24*time.Hour, keyRepository.keys[1].ExpiresAt.Sub(now))
	require.NotContains(t, magpieCredentialPoll.Body.String(), magpieDeviceCode)

	// Explicit account consent must never be inferred from an old group submission.
	// The desktop receives a persistent credential only on the first successful poll.
	accountStart := helaxisHTTPPost(router, "/api/v1/helaxis/device", `{"client_name":"helAxis","account_scoped":true}`, "")
	require.Equal(t, http.StatusOK, accountStart.Code)
	accountCode := gjson.Get(accountStart.Body.String(), "data.user_code").String()
	accountPoll := `{"device_code":` + jsonString(t, gjson.Get(accountStart.Body.String(), "data.device_code").String()) + "}"
	review := httptest.NewRecorder()
	router.ServeHTTP(review, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/oauth/device/authorization?user_code="+accountCode, "", accessToken))
	require.True(t, gjson.Get(review.Body.String(), "data.account_scoped").Bool())
	require.Equal(t, int64(0), gjson.Get(review.Body.String(), "data.key_lifetime_days").Int())
	require.Equal(t, "g23", gjson.Get(review.Body.String(), "data.groups.0.prefix").String())
	require.Equal(t, "no-chat-models", gjson.Get(review.Body.String(), "data.groups.1.unavailable_reason").String())
	require.Equal(t, "client-restricted", gjson.Get(review.Body.String(), "data.groups.2.unavailable_reason").String())
	consent := `{"user_code":` + jsonString(t, accountCode)
	wrongScope := helaxisHTTPPost(router, "/api/v1/oauth/device/authorization", consent+`,"group_id":23}`, accessToken)
	require.Equal(t, http.StatusBadRequest, wrongScope.Code)
	for index := range groups.groups {
		groups.groups[index].Status = routing.StatusDisabled
	}
	decision := helaxisHTTPPost(router, "/api/v1/oauth/device/authorization", consent+`,"account_scoped":true}`, accessToken)
	require.Equal(t, http.StatusOK, decision.Code)
	require.True(t, gjson.Get(decision.Body.String(), "data.account_scoped").Bool())
	require.NotContains(t, decision.Body.String(), "access_token")
	require.Len(t, keyRepository.keys, 2)
	issued := helaxisHTTPPost(router, "/api/v1/helaxis/device/status", accountPoll, "")
	require.Equal(t, http.StatusOK, issued.Code)
	credential := gjson.Get(issued.Body.String(), "data.credential")
	require.True(t, credential.Get("account_scoped").Bool())
	require.Equal(t, "null", credential.Get("expires_at").Raw)
	require.Equal(t, int64(0), credential.Get("groups.#").Int())
	require.False(t, credential.Get("group").Exists())
	require.NotEmpty(t, credential.Get("access_token").String())
	require.Len(t, keyRepository.keys, 3)
	require.Nil(t, keyRepository.keys[2].GroupID)
	require.Nil(t, keyRepository.keys[2].ExpiresAt)
	require.True(t, keyRepository.keys[2].IsComposite)
	require.Equal(t, "helaxis_account", *keyRepository.keys[2].ManagedBy)
	replay := helaxisHTTPPost(router, "/api/v1/helaxis/device/status", accountPoll, "")
	require.Equal(t, "consumed", gjson.Get(replay.Body.String(), "data.status").String())
	require.Len(t, keyRepository.keys, 3)

	// The same account grant provides current group metadata and funding to the desktop.
	// Browser management keeps credentials private and revocation removes later access.
	accountToken := credential.Get("access_token").String()
	currentGroups := httptest.NewRecorder()
	router.ServeHTTP(currentGroups, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/account/groups", "", accountToken))
	require.Equal(t, http.StatusOK, currentGroups.Code, currentGroups.Body.String())
	require.Equal(t, int64(0), gjson.Get(currentGroups.Body.String(), "data.groups.#").Int())
	for index := range groups.groups {
		groups.groups[index].Status = routing.StatusActive
	}
	currentGroups = httptest.NewRecorder()
	router.ServeHTTP(currentGroups, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/account/groups", "", accountToken))
	require.Equal(t, http.StatusOK, currentGroups.Code, currentGroups.Body.String())
	require.Equal(t, int64(3), gjson.Get(currentGroups.Body.String(), "data.groups.#").Int())
	require.True(t, gjson.Get(currentGroups.Body.String(), "data.account_scoped").Bool())
	require.Equal(t, "https://api.example.com/gateway/v1", gjson.Get(currentGroups.Body.String(), "data.base_url").String())
	require.Equal(t, "https://api.example.com/gateway/v1", gjson.Get(currentGroups.Body.String(), "data.protocol_base_urls.openai_responses").String())
	require.Equal(t, "g23", gjson.Get(currentGroups.Body.String(), "data.groups.0.prefix").String())
	require.Equal(t, "gpt-scenario", gjson.Get(currentGroups.Body.String(), "data.groups.0.models.0").String())

	deviceQuota := httptest.NewRecorder()
	router.ServeHTTP(deviceQuota, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/account/device-quota", "", accountToken))
	require.Equal(t, http.StatusOK, deviceQuota.Code, deviceQuota.Body.String())
	require.Equal(t, "USD", gjson.Get(deviceQuota.Body.String(), "data.unit").String())
	websiteQuota := httptest.NewRecorder()
	router.ServeHTTP(websiteQuota, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/account/quota", "", accessToken))
	require.Equal(t, http.StatusOK, websiteQuota.Code, websiteQuota.Body.String())

	listed := httptest.NewRecorder()
	router.ServeHTTP(listed, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/account/grants", "", accessToken))
	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	require.Equal(t, int64(1), gjson.Get(listed.Body.String(), "data.grants.#").Int())
	require.NotContains(t, listed.Body.String(), accountToken)
	require.NotContains(t, listed.Body.String(), "access_token")

	// Account permissions change between requests while the device retains its original credential.
	// An exclusive group disappears immediately when this owner lacks an explicit grant.
	groups.groups[0].IsExclusive = true
	groups.groups[0].RateMultiplier = 0
	changedGroups := httptest.NewRecorder()
	router.ServeHTTP(changedGroups, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/account/groups", "", accountToken))
	require.Equal(t, http.StatusOK, changedGroups.Code, changedGroups.Body.String())
	require.NotContains(t, changedGroups.Body.String(), "gpt-scenario")
	currentKey, err := keyService.GetByKey(t.Context(), accountToken)
	require.NoError(t, err)
	for _, binding := range currentKey.CompositeGroups {
		require.NotEqual(t, groupID, binding.GroupID)
	}
	groups.groups[0].IsExclusive = false

	revoked := httptest.NewRecorder()
	router.ServeHTTP(revoked, helaxisAuthenticatedRequest(http.MethodDelete, "/api/v1/helaxis/account/grants/3", "", accessToken))
	require.Equal(t, http.StatusOK, revoked.Code, revoked.Body.String())
	_, err = keyService.GetByKey(t.Context(), accountToken)
	require.ErrorIs(t, err, apikey.ErrAPIKeyNotFound)
	deniedQuota := httptest.NewRecorder()
	router.ServeHTTP(deniedQuota, helaxisAuthenticatedRequest(http.MethodGet, "/api/v1/helaxis/account/device-quota", "", accountToken))
	require.Equal(t, http.StatusUnauthorized, deniedQuota.Code)
	require.Len(t, keyRepository.keys, 2)
}

// helaxisHTTPPost submits one JSON request through a registered device endpoint.
func helaxisHTTPPost(router http.Handler, path string, body string, accessToken string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

// helaxisAuthenticatedRequest sends one browser consent operation with its JWT.
func helaxisAuthenticatedRequest(method string, path string, body string, accessToken string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+accessToken)
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	return request
}

// jsonString encodes dynamic fixture text for one request body.
func jsonString(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return string(encoded)
}
