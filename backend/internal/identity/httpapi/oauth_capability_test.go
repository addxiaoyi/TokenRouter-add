package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/identity"
	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
)

// oauth_capability_test.go exercises capability connect across social and
// email bind ceremonies. It covers incremental scope threading, signed
// consent cookies, vault saving on callback, and fail-closed behavior when
// the injected resolver or vault is absent.

// capabilityResolverFake grants fixed scopes for known provider capabilities.
type capabilityResolverFake struct{}

// ResolveOAuthCapability returns fixture scopes or rejects unknown pairs.
func (capabilityResolverFake) ResolveOAuthCapability(_ context.Context, _ int64, provider, capability string) (identity.OAuthCapabilityConsent, error) {
	scopes := map[string][]string{
		"gitlab:git.read":   {"read_api", "read_repository"},
		"github:git.read":   {"repo"},
		"google:drive.read": {"https://www.googleapis.com/auth/drive.readonly"},
		"feishu:docs.read":  {"docx:document:readonly"},
	}[provider+":"+capability]
	if scopes == nil {
		return identity.OAuthCapabilityConsent{}, errors.New("unknown capability")
	}
	return identity.OAuthCapabilityConsent{Scopes: scopes, ConsentVersion: "v1"}, nil
}

// capabilityVaultFake captures saved connection grants.
type capabilityVaultFake struct {
	saved []identity.OAuthConnectionGrant // captured vault saves
}

// SaveOAuthConnectionGrant records the grant for assertions.
func (v *capabilityVaultFake) SaveOAuthConnectionGrant(_ context.Context, grant identity.OAuthConnectionGrant) error {
	v.saved = append(v.saved, grant)
	return nil
}

// socialGrantClientFake returns a fixture profile with a token grant.
type socialGrantClientFake struct{}

// Resolve returns the fixture profile without a grant.
func (socialGrantClientFake) Resolve(context.Context, identity.SocialOAuthOptions, string, string, string) (*identity.SocialOAuthProfile, error) {
	return &identity.SocialOAuthProfile{Subject: "123456789", DisplayName: "Display"}, nil
}

// ResolveWithGrant returns the fixture profile and grant.
func (c socialGrantClientFake) ResolveWithGrant(ctx context.Context, options identity.SocialOAuthOptions, code, verifier, nonce string) (*identity.SocialOAuthProfile, *identity.OAuthGrant, error) {
	profile, err := c.Resolve(ctx, options, code, verifier, nonce)
	return profile, &identity.OAuthGrant{
		AccessToken: "access", RefreshToken: "refresh", TokenType: "Bearer",
		Scopes: []string{"read_api", "read_repository"},
	}, err
}

// emailGrantClientFake returns a fixture token and verified profile.
type emailGrantClientFake struct{}

// ExchangeCode returns a token carrying a refresh credential.
func (emailGrantClientFake) ExchangeCode(context.Context, identity.EmailOAuthOptions, string) (*identity.EmailOAuthTokenResponse, error) {
	return &identity.EmailOAuthTokenResponse{
		AccessToken: "access", RefreshToken: "refresh", TokenType: "bearer",
		Scope: "repo", ExpiresIn: 3600,
	}, nil
}

// FetchProfile returns the fixture verified GitHub profile.
func (emailGrantClientFake) FetchProfile(context.Context, string, identity.EmailOAuthOptions, *identity.EmailOAuthTokenResponse) (*identity.EmailOAuthProfile, error) {
	return &identity.EmailOAuthProfile{
		Subject: "4242", Email: "user@example.com", EmailVerified: true, Username: "octo",
	}, nil
}

// capabilitySocialFixture builds a social handler with capability deps wired.
func capabilitySocialFixture(vault *capabilityVaultFake) (*SocialHandler, *socialPendingStore) {
	handler := socialStartFixture(false)
	handler.authService = identity.NewAuthService(&identity.AuthDependencies{}, nil)
	store := &socialPendingStore{}
	handler.flow = &identity.PendingFlow{Store: store, Database: &socialPendingDatabase{}}
	handler.client = socialGrantClientFake{}
	handler.binding.CapabilityResolver = capabilityResolverFake{}
	handler.binding.ConnectionVault = vault
	return handler, store
}

// bindStartContext builds an authenticated bind-start request context.
func bindStartContext(recorder *httptest.ResponseRecorder, target string) *gin.Context {
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, target, nil)
	c.Set(string(authctx.ContextKeyUser), authctx.AuthSubject{UserID: 53})
	return c
}

// TestSocialCapabilityBindStartThreadsScopes checks incremental scopes join
// the authorize request and signed consent is recorded for the bind target.
func TestSocialCapabilityBindStartThreadsScopes(t *testing.T) {
	vault := &capabilityVaultFake{}
	handler, _ := capabilitySocialFixture(vault)
	recorder := httptest.NewRecorder()
	c := bindStartContext(recorder, "https://shop.example/api/v1/auth/oauth/gitlab/bind/start?intent=bind_current_user&capability=git.read&redirect=%2Fprofile")
	c.Set(socialProviderContext, identity.SocialGitLab)
	handler.SocialOAuthStart(c)
	require.Equal(t, http.StatusFound, recorder.Code)
	authorize, err := url.Parse(recorder.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "openid profile email read_api read_repository", authorize.Query().Get("scope"))

	var consentValue string
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "gitlab_oauth_capability" {
			consentValue, err = DecodeCookieValue(cookie.Value)
			require.NoError(t, err)
			require.True(t, cookie.HttpOnly)
		}
	}
	require.NotEmpty(t, consentValue)
	consent, err := handler.binding.Signer.VerifyOAuthCapabilityConsent(consentValue)
	require.NoError(t, err)
	require.Equal(t, int64(53), consent.UserID)
	require.Equal(t, "git.read", consent.Capability)
	require.Equal(t, []string{"read_api", "read_repository"}, consent.Scopes)
}

// TestSocialCapabilityBindCallbackSavesGrant replays the bind ceremony into
// the callback and checks the vault receives the consented grant while the
// pending binding targets the authenticated account.
func TestSocialCapabilityBindCallbackSavesGrant(t *testing.T) {
	vault := &capabilityVaultFake{}
	handler, store := capabilitySocialFixture(vault)
	startRecorder := httptest.NewRecorder()
	start := bindStartContext(startRecorder, "https://shop.example/api/v1/auth/oauth/gitlab/bind/start?intent=bind_current_user&capability=git.read&redirect=%2Fprofile")
	start.Set(socialProviderContext, identity.SocialGitLab)
	handler.SocialOAuthStart(start)
	require.Equal(t, http.StatusFound, startRecorder.Code)
	authorize, err := url.Parse(startRecorder.Header().Get("Location"))
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set(socialProviderContext, identity.SocialGitLab)
	c.Request = httptest.NewRequest(http.MethodGet,
		"https://shop.example/api/v1/auth/oauth/gitlab/callback?code=code&state="+url.QueryEscape(authorize.Query().Get("state")), nil)
	for _, cookie := range startRecorder.Result().Cookies() {
		c.Request.AddCookie(cookie)
	}
	handler.SocialOAuthCallback(c)
	require.Equal(t, "/auth/gitlab/callback", recorder.Header().Get("Location"))
	require.Len(t, vault.saved, 1)
	saved := vault.saved[0]
	require.Equal(t, int64(53), saved.UserID)
	require.Equal(t, "gitlab", saved.Provider)
	require.Equal(t, "123456789", saved.ProviderSubject)
	require.Equal(t, "git.read", saved.Capability)
	require.Equal(t, "access", saved.Grant.AccessToken)
	require.Equal(t, "refresh", saved.Grant.RefreshToken)
	require.Equal(t, []string{"read_api", "read_repository"}, saved.Scopes)
	require.Equal(t, "v1", saved.ConsentVersion)
	require.NotNil(t, store.input.TargetUserID)
	require.Equal(t, int64(53), *store.input.TargetUserID)
	require.Equal(t, OauthIntentBindCurrentUser, store.input.Intent)
	// The grant must never enter pending claims.
	require.NotContains(t, store.input.UpstreamIdentityClaims, "access_token")
}

// TestSocialCapabilityFailsClosedWithoutDeps checks capability requests are
// rejected when the resolver or vault is not injected, and on login starts.
func TestSocialCapabilityFailsClosedWithoutDeps(t *testing.T) {
	handler := socialStartFixture(false)
	recorder := httptest.NewRecorder()
	c := bindStartContext(recorder, "https://shop.example/api/v1/auth/oauth/gitlab/bind/start?intent=bind_current_user&capability=git.read")
	c.Set(socialProviderContext, identity.SocialGitLab)
	handler.SocialOAuthStart(c)
	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)

	vault := &capabilityVaultFake{}
	handler, _ = capabilitySocialFixture(vault)
	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Set(socialProviderContext, identity.SocialGitLab)
	c.Request = httptest.NewRequest(http.MethodGet, "https://shop.example/api/v1/auth/oauth/gitlab/start?capability=git.read", nil)
	handler.SocialOAuthStart(c)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Empty(t, vault.saved)
}

// TestEmailCapabilityBindConnectsGitHub checks the GitHub bind start threads
// incremental scopes and its callback saves the grant and creates a pending
// binding for the authenticated target instead of logging in.
func TestEmailCapabilityBindConnectsGitHub(t *testing.T) {
	vault := &capabilityVaultFake{}
	social, store := capabilitySocialFixture(vault)
	handler := NewEmailOAuthHandler(social.PendingHandler, emailGrantClientFake{}, func(context.Context, string) (identity.EmailOAuthOptions, error) {
		return identity.EmailOAuthOptions{
			ClientID: "client", AuthorizeURL: "https://github.com/login/oauth/authorize",
			Scopes: "read:user user:email", RedirectURL: "https://shop.example/api/v1/auth/oauth/github/callback",
			FrontendRedirectURL: "/auth/oauth/callback",
		}, nil
	})
	handler.Binding = social.binding

	startRecorder := httptest.NewRecorder()
	start := bindStartContext(startRecorder, "https://shop.example/api/v1/auth/oauth/github/bind/start?intent=bind_current_user&capability=git.read&redirect=%2Fprofile")
	handler.GitHubOAuthStart(start)
	require.Equal(t, http.StatusFound, startRecorder.Code)
	authorize, err := url.Parse(startRecorder.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "read:user user:email repo", authorize.Query().Get("scope"))

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet,
		"https://shop.example/api/v1/auth/oauth/github/callback?code=code&state="+url.QueryEscape(authorize.Query().Get("state")), nil)
	for _, cookie := range startRecorder.Result().Cookies() {
		c.Request.AddCookie(cookie)
	}
	handler.GitHubOAuthCallback(c)
	require.Equal(t, "/auth/oauth/callback", recorder.Header().Get("Location"))
	require.Len(t, vault.saved, 1)
	require.Equal(t, int64(53), vault.saved[0].UserID)
	require.Equal(t, "github", vault.saved[0].Provider)
	require.Equal(t, "4242", vault.saved[0].ProviderSubject)
	require.Equal(t, "refresh", vault.saved[0].Grant.RefreshToken)
	require.Equal(t, OauthIntentBindCurrentUser, store.input.Intent)
	require.NotNil(t, store.input.TargetUserID)
	require.Equal(t, int64(53), *store.input.TargetUserID)
}

// TestCompleteOAuthCapabilityAbsentConsentIsOrdinaryBinding checks callbacks
// without consent skip the vault entirely.
func TestCompleteOAuthCapabilityAbsentConsentIsOrdinaryBinding(t *testing.T) {
	vault := &capabilityVaultFake{}
	handler, _ := capabilitySocialFixture(vault)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "https://shop.example/callback", nil)
	present, err := handler.binding.CompleteOAuthCapability(c, "gitlab", "/api/v1/auth/oauth/gitlab", 53, "123", &identity.OAuthGrant{AccessToken: "access"})
	require.NoError(t, err)
	require.False(t, present)
	require.Empty(t, vault.saved)
}

// TestProviderBindingsRouteAliases checks the panel's provider-bindings
// spelling registers beside account-bindings for the same handlers.
func TestProviderBindingsRouteAliases(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	RegisterUserRoutes(engine.Group("/api/v1"), &UserHandler{}, &TotpHandler{}, &PasskeyHandler{})
	routes := map[string]bool{}
	for _, route := range engine.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"POST /api/v1/user/account-bindings/email/send-code",
		"POST /api/v1/user/provider-bindings/email/send-code",
		"POST /api/v1/user/provider-bindings/email",
		"DELETE /api/v1/user/provider-bindings/:provider",
	} {
		require.True(t, routes[want], want)
	}
}
