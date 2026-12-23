// Package oauthconnections is the phase-1 foundation for using bound OAuth
// accounts beyond login: an encrypted per-user token vault, a capability
// catalog describing incremental scopes per provider, feature flags, and an
// audit trail. Nothing here charges money or calls provider APIs; callers
// must obtain explicit user consent for each capability (incremental
// authorization) before storing a grant, and auto-charge capabilities stay
// disabled until their platform product is approved and the user signs the
// platform agreement.
package oauthconnections

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// Encryptor is satisfied by identity.SecretEncryptor (AES-GCM, deployment key).
type Encryptor interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

// Capability is one user-consented use of a bound account.
type Capability struct {
	Key         string   // stable capability id, e.g. "git.read"
	Provider    string   // oauth provider type
	Scopes      []string // incremental scopes to request for this capability
	Description string
	// RequiresPlatformApproval marks capabilities gated on a platform
	// product review (e.g. Alipay periodic deduction); they cannot be
	// enabled by flag alone.
	RequiresPlatformApproval bool
	// AutoCharge marks capabilities that move money without a per-payment
	// confirmation; consent must record the signed platform agreement.
	AutoCharge bool
}

// Catalog lists planned capabilities. Login scopes stay minimal; every entry
// here is requested only when the user enables that feature.
var Catalog = []Capability{
	{Key: "git.read", Provider: "github", Scopes: []string{"read:user", "repo"}, Description: "搜索/读取仓库与代码"},
	{Key: "git.write", Provider: "github", Scopes: []string{"repo", "workflow"}, Description: "提交代码、开 PR"},
	{Key: "git.read", Provider: "gitlab", Scopes: []string{"read_api", "read_repository"}, Description: "搜索/读取仓库与代码"},
	{Key: "git.write", Provider: "gitlab", Scopes: []string{"api", "write_repository"}, Description: "提交代码、开 MR"},
	{Key: "git.read", Provider: "gitee", Scopes: []string{"projects", "pull_requests"}, Description: "读取仓库与 PR"},
	{Key: "git.write", Provider: "gitee", Scopes: []string{"projects", "pull_requests", "issues"}, Description: "提交代码、开 PR"},
	{Key: "pay.periodic", Provider: "alipay", Scopes: []string{"auth_user"}, Description: "周期扣款：订阅自动续费/余额自动充值", RequiresPlatformApproval: true, AutoCharge: true},
	{Key: "calendar.read", Provider: "google", Scopes: []string{"https://www.googleapis.com/auth/calendar.readonly"}, Description: "读取日历"},
	{Key: "drive.read", Provider: "google", Scopes: []string{"https://www.googleapis.com/auth/drive.readonly"}, Description: "读取 Drive 文件"},
	{Key: "calendar.read", Provider: "microsoft", Scopes: []string{"Calendars.Read"}, Description: "读取日历"},
	{Key: "files.read", Provider: "microsoft", Scopes: []string{"Files.Read"}, Description: "读取 OneDrive 文件"},
	{Key: "docs.read", Provider: "feishu", Scopes: []string{"docx:document:readonly", "drive:drive:readonly"}, Description: "读取飞书文档"},
	{Key: "guilds.read", Provider: "discord", Scopes: []string{"guilds"}, Description: "读取所在服务器"},
}

// CapabilitiesFor returns catalog entries for one provider.
func CapabilitiesFor(provider string) []Capability {
	var out []Capability
	for _, c := range Catalog {
		if c.Provider == provider {
			out = append(out, c)
		}
	}
	return out
}

// Flags gate the whole feature and each capability. Settings keys are
// oauth_connections_enabled and, per capability, either
// oauth_capability_<provider>:<key>_enabled or the underscore form
// oauth_capability_<provider>_<key>_enabled; both spellings name the same
// "<provider>:<key>" entry. Missing keys parse as off here; callers that
// want default-on behavior overlay their defaults before consulting Flags.
type Flags struct {
	Enabled    bool
	Capability map[string]bool // "<provider>:<key>" -> enabled
}

// CapabilityFlagName normalizes the middle of a capability flag setting key
// to "<provider>:<key>". The colon form passes through; the underscore form
// replaces its first underscore (the provider/key separator) with a colon,
// leaving underscores inside the capability key itself untouched.
func CapabilityFlagName(name string) string {
	if strings.Contains(name, ":") {
		return name
	}
	return strings.Replace(name, "_", ":", 1)
}

// CapabilityFlagKeys returns both accepted setting keys for one capability,
// underscore form first so the colon form wins when both are set.
func CapabilityFlagKeys(provider, key string) []string {
	return []string{
		"oauth_capability_" + provider + "_" + key + "_enabled",
		"oauth_capability_" + provider + ":" + key + "_enabled",
	}
}

// FlagsFromSettings parses the flag settings map (missing keys = off).
// Explicit "false" values are recorded as false entries so callers layering
// defaults can tell an admin opt-out from an absent key. When both key
// spellings are present the colon form wins, matching CapabilityFlagKeys
// order regardless of map iteration order.
func FlagsFromSettings(values map[string]string) Flags {
	f := Flags{Enabled: values["oauth_connections_enabled"] == "true", Capability: map[string]bool{}}
	for _, colonForm := range []bool{false, true} {
		for k, v := range values {
			if !strings.HasPrefix(k, "oauth_capability_") || !strings.HasSuffix(k, "_enabled") {
				continue
			}
			name := strings.TrimSuffix(strings.TrimPrefix(k, "oauth_capability_"), "_enabled")
			if strings.Contains(name, ":") != colonForm {
				continue
			}
			if v == "true" || v == "false" {
				f.Capability[CapabilityFlagName(name)] = v == "true"
			}
		}
	}
	return f
}

// Allowed reports whether a capability may be offered to users. Auto-charge
// capabilities additionally require platform approval to be recorded by the
// caller passing platformApproved=true.
func (f Flags) Allowed(c Capability, platformApproved bool) bool {
	if !f.Enabled || !f.Capability[c.Provider+":"+c.Key] {
		return false
	}
	if c.RequiresPlatformApproval && !platformApproved {
		return false
	}
	return true
}

// Grant is a decrypted-in-memory token set; never persist it directly.
type Grant struct {
	UserID          int64
	Provider        string
	ProviderSubject string
	Scopes          []string
	Capabilities    []string
	AccessToken     string
	RefreshToken    string
	ExpiresAt       time.Time
	ConsentVersion  string
}

// Record is the persisted form: ciphertext only.
type Record struct {
	ID                     int64
	UserID                 int64
	Provider               string
	ProviderSubject        string
	Status                 string
	Scopes                 string
	Capabilities           string
	AccessTokenCiphertext  string
	RefreshTokenCiphertext string
	TokenExpiresAt         *time.Time
	ConsentVersion         string
}

// Store persists connection records and audit entries.
type Store interface {
	Upsert(ctx context.Context, r Record) (int64, error)
	Get(ctx context.Context, userID int64, provider string) (Record, error)
	Revoke(ctx context.Context, userID int64, provider string) error
	Audit(ctx context.Context, connectionID *int64, userID int64, provider, action, detail string) error
}

var ErrNoEncryptor = errors.New("oauthconnections: secret encryptor unavailable; refusing to store tokens")

// Vault encrypts grants before persistence and decrypts on authorized use.
type Vault struct {
	store Store
	enc   Encryptor
	flags Flags
}

func NewVault(store Store, enc Encryptor, flags Flags) *Vault {
	return &Vault{store: store, enc: enc, flags: flags}
}

// SaveGrant stores a consented grant. It refuses when the feature is off or
// no encryptor is configured (never fall back to plaintext).
func (v *Vault) SaveGrant(ctx context.Context, g Grant) error {
	if !v.flags.Enabled {
		return errors.New("oauthconnections: feature disabled")
	}
	if v.enc == nil {
		return ErrNoEncryptor
	}
	at, err := v.enc.Encrypt(g.AccessToken)
	if err != nil {
		return err
	}
	rt := ""
	if g.RefreshToken != "" {
		if rt, err = v.enc.Encrypt(g.RefreshToken); err != nil {
			return err
		}
	}
	var exp *time.Time
	if !g.ExpiresAt.IsZero() {
		exp = &g.ExpiresAt
	}
	id, err := v.store.Upsert(ctx, Record{
		UserID: g.UserID, Provider: g.Provider, ProviderSubject: g.ProviderSubject,
		Status: "active", Scopes: joinSorted(g.Scopes), Capabilities: joinSorted(g.Capabilities),
		AccessTokenCiphertext: at, RefreshTokenCiphertext: rt, TokenExpiresAt: exp,
		ConsentVersion: g.ConsentVersion,
	})
	if err != nil {
		return err
	}
	return v.store.Audit(ctx, &id, g.UserID, g.Provider, "grant_saved", joinSorted(g.Capabilities))
}

// LoadGrant decrypts an active grant for an authorized capability call and
// writes an audit entry. Revoked/expired grants fail closed: an expired
// access token is never handed out for provider calls, even when a refresh
// token exists (use LoadGrantForRefresh for the refresh exchange itself).
func (v *Vault) LoadGrant(ctx context.Context, userID int64, provider, capability string) (Grant, error) {
	return v.loadGrant(ctx, userID, provider, capability, false)
}

func (v *Vault) loadGrant(ctx context.Context, userID int64, provider, capability string, forRefresh bool) (Grant, error) {
	if v.enc == nil {
		return Grant{}, ErrNoEncryptor
	}
	r, err := v.store.Get(ctx, userID, provider)
	if err != nil {
		return Grant{}, err
	}
	if r.Status != "active" {
		return Grant{}, errors.New("oauthconnections: connection not active")
	}
	if capability != "" && !contains(split(r.Capabilities), capability) {
		return Grant{}, errors.New("oauthconnections: capability not consented")
	}
	if r.TokenExpiresAt != nil && !r.TokenExpiresAt.After(time.Now()) && !forRefresh {
		return Grant{}, ErrGrantExpired
	}
	at, err := v.enc.Decrypt(r.AccessTokenCiphertext)
	if err != nil {
		return Grant{}, err
	}
	rt := ""
	if r.RefreshTokenCiphertext != "" {
		if rt, err = v.enc.Decrypt(r.RefreshTokenCiphertext); err != nil {
			return Grant{}, err
		}
	}
	_ = v.store.Audit(ctx, &r.ID, userID, provider, "grant_used", capability)
	g := Grant{UserID: userID, Provider: provider, ProviderSubject: r.ProviderSubject,
		Scopes: split(r.Scopes), Capabilities: split(r.Capabilities),
		AccessToken: at, RefreshToken: rt, ConsentVersion: r.ConsentVersion}
	if r.TokenExpiresAt != nil {
		g.ExpiresAt = *r.TokenExpiresAt
	}
	return g, nil
}

// Revoke marks the connection revoked and audits it. Provider-side token
// revocation is the caller's next step where the provider supports it.
func (v *Vault) Revoke(ctx context.Context, userID int64, provider string) error {
	if err := v.store.Revoke(ctx, userID, provider); err != nil {
		return err
	}
	return v.store.Audit(ctx, nil, userID, provider, "revoked", "")
}

func joinSorted(in []string) string {
	cp := append([]string(nil), in...)
	sort.Strings(cp)
	return strings.Join(cp, " ")
}
func split(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.Fields(s)
}
func contains(in []string, want string) bool {
	for _, s := range in {
		if s == want {
			return true
		}
	}
	return false
}
