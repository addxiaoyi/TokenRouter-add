package identity

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
)

// oauth_grant.go defines the provider token grant surfaced by OAuth callbacks
// and the capability-consent contract used to store it for later use.
// Login ceremonies historically discarded provider tokens after profile
// lookup. Capability connect instead requests incremental scopes with
// explicit consent during current-account binding, then hands the resulting
// grant to an injected vault. Identity owns only these value types and
// interfaces; the application layer adapts them to its capability catalog,
// feature flags, and encrypted connection store, so a nil resolver or vault
// disables capability connect without changing ordinary login or binding.

var (
	// ErrOAuthCapabilityInvalid marks a malformed capability key or a consent
	// record that does not match the callback's provider and bind target.
	ErrOAuthCapabilityInvalid = apperror.BadRequest("OAUTH_CAPABILITY_INVALID", "unsupported capability")
	// ErrOAuthCapabilityUnavailable marks capability connect requested while
	// no resolver or vault is injected, so the flow fails closed instead of
	// silently downgrading to login-only scopes.
	ErrOAuthCapabilityUnavailable = apperror.ServiceUnavailable("OAUTH_CAPABILITY_UNAVAILABLE", "capability connect is unavailable")
)

// OAuthGrant carries one provider token set in memory. It is a credential:
// callers must not log it, serialize it into pending claims or profile
// metadata, or place it in a browser redirect. Only the injected
// OAuthConnectionVault may persist it, under its own encryption.
type OAuthGrant struct {
	AccessToken  string    // provider access credential
	RefreshToken string    // optional provider renewal credential
	TokenType    string    // provider token scheme, usually Bearer
	Scopes       []string  // granted scopes as reported; empty when unreported
	ExpiresAt    time.Time // access-token expiry; zero when unreported
}

// Usable reports whether the grant carries a header-safe access token. A nil
// grant, blank token, or whitespace-bearing token cannot call provider APIs
// or be stored as a connection.
func (g *OAuthGrant) Usable() bool {
	return g != nil && strings.TrimSpace(g.AccessToken) != "" &&
		!strings.ContainsAny(g.AccessToken, " \t\r\n")
}

// OAuthGrantFromTokenFields builds a grant from provider token-response
// fields, returning nil when no access token was issued. A positive
// expiresIn is anchored at now; providers that omit lifetime or scope leave
// ExpiresAt zero and Scopes empty for the caller to fill from the consent
// record. Scope text splits on spaces and commas because providers report
// granted scopes in both forms.
func OAuthGrantFromTokenFields(accessToken, refreshToken, tokenType, scope string, expiresIn int64, now time.Time) *OAuthGrant {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil
	}
	grant := &OAuthGrant{
		AccessToken:  accessToken,
		RefreshToken: strings.TrimSpace(refreshToken),
		TokenType:    strings.TrimSpace(tokenType),
		Scopes:       ParseOAuthScopeText(scope),
	}
	if expiresIn > 0 {
		grant.ExpiresAt = now.Add(time.Duration(expiresIn) * time.Second)
	}
	return grant
}

// ParseOAuthScopeText splits provider scope text on whitespace and commas,
// dropping blanks and duplicates while preserving first-seen order.
func ParseOAuthScopeText(text string) []string {
	return MergeOAuthScopes(strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ','
	}))
}

// MergeOAuthScopes unions scope groups, trimming blanks and duplicates while
// preserving first-seen order so login scopes stay ahead of incremental
// capability scopes in the authorize request.
func MergeOAuthScopes(groups ...[]string) []string {
	seen := map[string]bool{}
	var merged []string
	for _, group := range groups {
		for _, scope := range group {
			scope = strings.TrimSpace(scope)
			if scope == "" || seen[scope] {
				continue
			}
			seen[scope] = true
			merged = append(merged, scope)
		}
	}
	return merged
}

// OAuthCapabilityConsent records one capability the bind target agreed to
// connect, with the incremental scopes requested for it. The signed consent
// cookie carries this value from bind start to callback, so the callback
// trusts the cookie's provider, capability, scopes, and user rather than any
// query parameter the browser could alter after authorization.
type OAuthCapabilityConsent struct {
	Provider       string   `json:"provider"`                  // canonical provider type
	Capability     string   `json:"capability"`                // stable capability key, e.g. git.read
	Scopes         []string `json:"scopes"`                    // incremental scopes requested for the capability
	ConsentVersion string   `json:"consent_version,omitempty"` // consent text or agreement version accepted
	UserID         int64    `json:"user_id"`                   // authenticated bind target who consented
}

// OAuthCapabilityResolver decides whether a capability may be connected for
// one provider and user, returning its incremental scopes and consent
// version. The application implementation owns the capability catalog and
// feature flags; an error rejects the connect attempt before browser
// navigation, and the returned UserID is overwritten with the authenticated
// bind target by the caller.
type OAuthCapabilityResolver interface {
	ResolveOAuthCapability(ctx context.Context, userID int64, provider, capability string) (OAuthCapabilityConsent, error)
}

// OAuthConnectionGrant is one consented grant ready for vault storage. Scopes
// are the granted scopes when the provider reported them, otherwise the
// consented scopes; Grant carries the credential itself.
type OAuthConnectionGrant struct {
	UserID          int64      // local account that consented
	Provider        string     // canonical provider type
	ProviderSubject string     // stable external account subject
	Capability      string     // consented capability key
	Scopes          []string   // granted or consented scopes for the connection
	ConsentVersion  string     // consent version accepted at connect time
	Grant           OAuthGrant // provider credential to encrypt and store
}

// OAuthConnectionVault persists consented connection grants. The application
// implementation encrypts tokens before storage and audits each save; a nil
// vault disables capability connect. Implementations must refuse plaintext
// fallback when encryption is unavailable.
type OAuthConnectionVault interface {
	SaveOAuthConnectionGrant(ctx context.Context, grant OAuthConnectionGrant) error
}

// ValidOAuthCapabilityKey reports whether a capability key has the stable
// lowercase dotted form catalog entries use. Catalog membership and feature
// flags remain the resolver's decision; this check only rejects values that
// cannot name a capability before they reach cookies or logs.
func ValidOAuthCapabilityKey(key string) bool {
	if len(key) == 0 || len(key) > 64 {
		return false
	}
	for _, r := range key {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '.' && r != '_' && r != '-' {
			return false
		}
	}
	return key[0] >= 'a' && key[0] <= 'z'
}

// SignOAuthCapabilityConsent encodes a consent record into a signed cookie
// value. Provider, capability, and a positive user ID are required so an
// incomplete record cannot be replayed as consent for another account.
func (s OAuthBindingSigner) SignOAuthCapabilityConsent(consent OAuthCapabilityConsent) (string, error) {
	consent.Provider = strings.TrimSpace(consent.Provider)
	consent.Capability = strings.TrimSpace(consent.Capability)
	consent.Scopes = MergeOAuthScopes(consent.Scopes)
	if consent.Provider == "" || !ValidOAuthCapabilityKey(consent.Capability) || consent.UserID <= 0 {
		return "", ErrOAuthCapabilityInvalid
	}
	encoded, err := json.Marshal(consent)
	if err != nil {
		return "", err
	}
	return s.SignPayload(string(encoded))
}

// VerifyOAuthCapabilityConsent authenticates a consent cookie value and
// returns its record. Signature failure, malformed JSON, or an incomplete
// record returns an error; the caller still matches provider and bind target
// against the callback before saving any grant.
func (s OAuthBindingSigner) VerifyOAuthCapabilityConsent(value string) (OAuthCapabilityConsent, error) {
	payload, err := s.VerifyPayload(value)
	if err != nil {
		return OAuthCapabilityConsent{}, err
	}
	var consent OAuthCapabilityConsent
	if err := json.Unmarshal([]byte(payload), &consent); err != nil {
		return OAuthCapabilityConsent{}, ErrOAuthCapabilityInvalid
	}
	consent.Provider = strings.TrimSpace(consent.Provider)
	consent.Capability = strings.TrimSpace(consent.Capability)
	consent.Scopes = MergeOAuthScopes(consent.Scopes)
	if consent.Provider == "" || !ValidOAuthCapabilityKey(consent.Capability) || consent.UserID <= 0 {
		return OAuthCapabilityConsent{}, ErrOAuthCapabilityInvalid
	}
	return consent, nil
}
