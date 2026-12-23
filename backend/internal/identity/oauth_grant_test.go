package identity

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// oauth_grant_test.go covers grant construction, scope merging, capability
// key validation, and signed consent round-trips. These values cross the
// browser redirect, so tampering and cross-cookie substitution must fail.

// TestOAuthGrantFromTokenFieldsSurfacesGrant checks refresh token, scope
// splitting, and expiry anchoring, plus the nil grant for a missing access
// token that capability save must reject.
func TestOAuthGrantFromTokenFieldsSurfacesGrant(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	grant := OAuthGrantFromTokenFields(" access ", "refresh", "Bearer", "repo read:user,repo", 3600, now)
	require.NotNil(t, grant)
	require.Equal(t, "access", grant.AccessToken)
	require.Equal(t, "refresh", grant.RefreshToken)
	require.Equal(t, []string{"repo", "read:user"}, grant.Scopes)
	require.Equal(t, now.Add(time.Hour), grant.ExpiresAt)
	require.True(t, grant.Usable())

	require.Nil(t, OAuthGrantFromTokenFields(" ", "refresh", "Bearer", "", 0, now))
	require.False(t, (*OAuthGrant)(nil).Usable())
	require.False(t, (&OAuthGrant{AccessToken: "two words"}).Usable())
}

// TestMergeOAuthScopesDedupesInOrder checks login scopes stay ahead of
// incremental capability scopes without duplicates.
func TestMergeOAuthScopesDedupesInOrder(t *testing.T) {
	require.Equal(t,
		[]string{"openid", "profile", "repo", "workflow"},
		MergeOAuthScopes([]string{"openid", "profile"}, []string{"repo", "profile", " workflow "}))
	require.Empty(t, MergeOAuthScopes(nil, []string{" "}))
}

// TestValidOAuthCapabilityKey checks the stable lowercase dotted form and
// rejection of values that cannot name a catalog capability.
func TestValidOAuthCapabilityKey(t *testing.T) {
	for _, key := range []string{"git.read", "pay.periodic", "docs.read", "a"} {
		require.True(t, ValidOAuthCapabilityKey(key), key)
	}
	for _, key := range []string{"", "Git.Read", "git read", ".git", "git/read", strings.Repeat("a", 65)} {
		require.False(t, ValidOAuthCapabilityKey(key), key)
	}
}

// TestOAuthCapabilityConsentRoundTrip checks signed consent survives the
// cookie encoding and that tampering, wrong secrets, and user-ID cookies
// never verify as consent.
func TestOAuthCapabilityConsentRoundTrip(t *testing.T) {
	signer := NewOAuthBindingSigner("consent-secret")
	consent := OAuthCapabilityConsent{
		Provider: "github", Capability: "git.read",
		Scopes: []string{"repo", "read:user", "repo"}, ConsentVersion: "v1", UserID: 53,
	}
	value, err := signer.SignOAuthCapabilityConsent(consent)
	require.NoError(t, err)
	got, err := signer.VerifyOAuthCapabilityConsent(value)
	require.NoError(t, err)
	require.Equal(t, "github", got.Provider)
	require.Equal(t, "git.read", got.Capability)
	require.Equal(t, []string{"repo", "read:user"}, got.Scopes)
	require.Equal(t, int64(53), got.UserID)

	_, err = NewOAuthBindingSigner("other-secret").VerifyOAuthCapabilityConsent(value)
	require.Error(t, err)
	_, err = signer.VerifyOAuthCapabilityConsent(value + "x")
	require.Error(t, err)

	// A signed user-ID cookie shares the secret but must not verify as a
	// consent payload, and the reverse substitution must fail too.
	userCookie, err := signer.Sign(53)
	require.NoError(t, err)
	_, err = signer.VerifyOAuthCapabilityConsent(userCookie)
	require.Error(t, err)
	_, err = signer.Verify(value)
	require.Error(t, err)

	_, err = signer.SignOAuthCapabilityConsent(OAuthCapabilityConsent{Provider: "github", Capability: "git.read"})
	require.ErrorIs(t, err, ErrOAuthCapabilityInvalid)
}

// TestEmailOAuthTokenGrantAtSurfacesRefresh checks the email token response
// conversion used for GitHub and Google capability storage.
func TestEmailOAuthTokenGrantAtSurfacesRefresh(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	token := &EmailOAuthTokenResponse{
		AccessToken: "access", RefreshToken: "refresh", TokenType: "bearer",
		Scope: "repo", ExpiresIn: 60,
	}
	grant := token.GrantAt(now)
	require.NotNil(t, grant)
	require.Equal(t, "refresh", grant.RefreshToken)
	require.Equal(t, now.Add(time.Minute), grant.ExpiresAt)
	require.Nil(t, (*EmailOAuthTokenResponse)(nil).GrantAt(now))
}
