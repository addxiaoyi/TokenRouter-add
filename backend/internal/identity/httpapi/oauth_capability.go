package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/identity"
	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
)

// oauth_capability.go carries capability-connect consent from bind start to
// callback. A bind start naming a capability resolves its incremental scopes
// through the injected catalog, then records the authenticated target's
// consent in a signed HttpOnly cookie scoped to the provider ceremony. The
// callback verifies that cookie against the bind target before handing the
// exchanged grant to the injected vault, so query parameters cannot widen
// scopes or redirect a grant to another account after authorization.
//
// Both injected dependencies are optional. A capability request with either
// missing fails closed at start, before browser navigation, instead of
// collecting consent for a grant that cannot be stored. Ordinary login and
// binding never read the consent cookie.

// oauthCapabilityCookieName isolates each provider's consent cookie.
func oauthCapabilityCookieName(provider string) string {
	return provider + "_oauth_capability"
}

// BeginOAuthCapability validates one capability connect request and records
// signed consent for the authenticated bind target. It returns the
// incremental scopes the authorize request must add. Malformed keys and
// catalog rejections are bad requests; missing injected dependencies are
// service unavailable, so the caller stops before provider navigation.
func (h *OAuthBindHandler) BeginOAuthCapability(c *gin.Context, provider, capability, cookiePath string, targetUserID int64) ([]string, error) {
	capability = strings.TrimSpace(capability)
	if !identity.ValidOAuthCapabilityKey(capability) || targetUserID <= 0 {
		return nil, identity.ErrOAuthCapabilityInvalid
	}
	if h == nil || h.CapabilityResolver == nil || h.ConnectionVault == nil {
		return nil, identity.ErrOAuthCapabilityUnavailable
	}
	consent, err := h.CapabilityResolver.ResolveOAuthCapability(c.Request.Context(), targetUserID, provider, capability)
	if err != nil {
		if _, ok := errors.AsType[*apperror.ApplicationError](err); ok {
			return nil, err
		}
		// Catalog and flag details stay server-side; the browser only learns
		// that this capability cannot be connected.
		return nil, identity.ErrOAuthCapabilityInvalid
	}
	// The ceremony, not the catalog reply, owns provider and target identity.
	consent.Provider = provider
	consent.Capability = capability
	consent.UserID = targetUserID
	consent.Scopes = identity.MergeOAuthScopes(consent.Scopes)
	value, err := h.Signer.SignOAuthCapabilityConsent(consent)
	if err != nil {
		return nil, identity.ErrOAuthCapabilityUnavailable
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: oauthCapabilityCookieName(provider), Value: EncodeCookieValue(value),
		Path: cookiePath, MaxAge: OauthPendingCookieMaxAgeSec,
		HttpOnly: true, Secure: IsRequestHTTPS(c), SameSite: http.SameSiteLaxMode,
	})
	return consent.Scopes, nil
}

// ClearOAuthCapabilityCookie expires one provider's consent cookie at the
// path its ceremony used. Callbacks clear it on every exit so consent cannot
// be replayed into a later ceremony.
func ClearOAuthCapabilityCookie(c *gin.Context, provider, cookiePath string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: oauthCapabilityCookieName(provider), Value: "",
		Path: cookiePath, MaxAge: -1,
		HttpOnly: true, Secure: IsRequestHTTPS(c), SameSite: http.SameSiteLaxMode,
	})
}

// CompleteOAuthCapability saves the exchanged grant when a consent cookie is
// present for this provider. It reports whether consent was present; absent
// consent is an ordinary binding and returns no error. Present consent must
// verify against the callback's provider and bind target, carry a usable
// grant, and save through the injected vault, otherwise the callback fails
// instead of pretending the capability connected.
//
// Reported granted scopes win over consented scopes because a provider may
// grant less than requested. When the provider reports none, the consented
// scopes are the record. The cookie is cleared on every present-consent
// exit, including failures.
func (h *OAuthBindHandler) CompleteOAuthCapability(c *gin.Context, provider, cookiePath string, targetUserID int64, subject string, grant *identity.OAuthGrant) (bool, error) {
	value, err := ReadCookieDecoded(c, oauthCapabilityCookieName(provider))
	if err != nil || strings.TrimSpace(value) == "" {
		return false, nil
	}
	defer ClearOAuthCapabilityCookie(c, provider, cookiePath)
	if h == nil || h.ConnectionVault == nil {
		return true, identity.ErrOAuthCapabilityUnavailable
	}
	consent, err := h.Signer.VerifyOAuthCapabilityConsent(value)
	if err != nil {
		return true, identity.ErrOAuthCapabilityInvalid
	}
	if consent.Provider != provider || consent.UserID != targetUserID || targetUserID <= 0 {
		return true, identity.ErrOAuthCapabilityInvalid
	}
	if !grant.Usable() || strings.TrimSpace(subject) == "" {
		return true, identity.ErrOAuthCapabilityUnavailable
	}
	scopes := grant.Scopes
	if len(scopes) == 0 {
		scopes = consent.Scopes
	}
	err = h.ConnectionVault.SaveOAuthConnectionGrant(c.Request.Context(), identity.OAuthConnectionGrant{
		UserID:          targetUserID,
		Provider:        provider,
		ProviderSubject: strings.TrimSpace(subject),
		Capability:      consent.Capability,
		Scopes:          identity.MergeOAuthScopes(scopes),
		ConsentVersion:  consent.ConsentVersion,
		Grant:           *grant,
	})
	return true, err
}

// MergeOAuthAuthorizeScopes unions login scope text with incremental
// capability scopes for one authorize request, preserving login scopes first
// and dropping duplicates providers would reject or double-count.
func MergeOAuthAuthorizeScopes(loginScopes string, capabilityScopes []string) string {
	return strings.Join(identity.MergeOAuthScopes(identity.ParseOAuthScopeText(loginScopes), capabilityScopes), " ")
}
