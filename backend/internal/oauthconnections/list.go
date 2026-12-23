package oauthconnections

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrGrantExpired is returned when a grant's access token has expired.
// Callers must refresh (LoadGrantForRefresh) or re-consent; the expired
// token is never returned for provider calls.
var ErrGrantExpired = errors.New("oauthconnections: grant expired")

// ErrListUnsupported is returned by Vault.List when the underlying Store
// does not implement Lister.
var ErrListUnsupported = errors.New("oauthconnections: store does not support listing connections")

// Lister is the optional Store extension for listing a user's connections.
// It is separate from Store so existing Store implementations keep working.
type Lister interface {
	List(ctx context.Context, userID int64) ([]Record, error)
}

// ConnectionSummary is the token-free view of a connection, safe to return
// to API clients. It never carries token material or ciphertext.
type ConnectionSummary struct {
	ID              int64
	UserID          int64
	Provider        string
	ProviderSubject string
	Status          string
	Scopes          []string
	Capabilities    []string
	TokenExpiresAt  *time.Time
	Expired         bool
	ConsentVersion  string
}

func summarize(r Record, now time.Time) ConnectionSummary {
	return ConnectionSummary{
		ID: r.ID, UserID: r.UserID, Provider: r.Provider,
		ProviderSubject: r.ProviderSubject, Status: r.Status,
		Scopes: split(r.Scopes), Capabilities: split(r.Capabilities),
		TokenExpiresAt: r.TokenExpiresAt,
		Expired:        r.TokenExpiresAt != nil && !r.TokenExpiresAt.After(now),
		ConsentVersion: r.ConsentVersion,
	}
}

// List returns token-free summaries of all of a user's connections.
func (v *Vault) List(ctx context.Context, userID int64) ([]ConnectionSummary, error) {
	lister, ok := v.store.(Lister)
	if !ok {
		return nil, ErrListUnsupported
	}
	records, err := lister.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]ConnectionSummary, 0, len(records))
	for _, r := range records {
		out = append(out, summarize(r, now))
	}
	return out, nil
}

// recordHasCapability reports whether a record is usable for a capability
// right now: active, consented, and not expired. Empty capability means
// "any active, unexpired connection".
func recordHasCapability(r Record, capability string, now time.Time) bool {
	if r.Status != "active" {
		return false
	}
	if r.TokenExpiresAt != nil && !r.TokenExpiresAt.After(now) {
		return false
	}
	return capability == "" || contains(split(r.Capabilities), capability)
}

// HasCapability reports whether the user has an active, unexpired,
// consented connection for provider+capability. It decrypts nothing and
// writes no audit entry; LoadGrant remains the audited token path.
func (v *Vault) HasCapability(ctx context.Context, userID int64, provider, capability string) (bool, error) {
	r, err := v.store.Get(ctx, userID, provider)
	if err != nil {
		return false, err
	}
	return recordHasCapability(r, capability, time.Now()), nil
}

// HasCapability is the PostgresStore form of Vault.HasCapability.
func (s PostgresStore) HasCapability(ctx context.Context, userID int64, provider, capability string) (bool, error) {
	r, err := s.Get(ctx, userID, provider)
	if err != nil {
		return false, err
	}
	return recordHasCapability(r, capability, time.Now()), nil
}

// List returns all connection records for a user, newest first. Records
// contain ciphertext only; use Vault.List for a token-free summary.
func (s PostgresStore) List(ctx context.Context, userID int64) ([]Record, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT id, user_id, provider, provider_subject, status, scopes, capabilities,
  access_token_ciphertext, refresh_token_ciphertext, token_expires_at, consent_version
FROM oauth_connections WHERE user_id=$1 ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list oauth connections: %w", err)
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.ID, &r.UserID, &r.Provider, &r.ProviderSubject, &r.Status,
			&r.Scopes, &r.Capabilities, &r.AccessTokenCiphertext, &r.RefreshTokenCiphertext,
			&r.TokenExpiresAt, &r.ConsentVersion); err != nil {
			return nil, fmt.Errorf("scan oauth connection: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list oauth connections: %w", err)
	}
	return out, nil
}

// LoadGrantForRefresh decrypts a grant solely so the caller can exchange
// its refresh token. Unlike LoadGrant it tolerates an expired access
// token, but it clears AccessToken so the stale token cannot be used for
// provider calls, and it fails when no refresh token is stored.
func (v *Vault) LoadGrantForRefresh(ctx context.Context, userID int64, provider, capability string) (Grant, error) {
	g, err := v.loadGrant(ctx, userID, provider, capability, true)
	if err != nil {
		return Grant{}, err
	}
	if g.RefreshToken == "" {
		return Grant{}, errors.New("oauthconnections: no refresh token stored")
	}
	g.AccessToken = ""
	return g, nil
}
