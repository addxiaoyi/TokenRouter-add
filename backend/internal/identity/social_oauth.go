package identity

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
)

// social_oauth.go defines the fixed social login providers, their authorization
// settings, and their verified identity boundary. Telegram, Discord, Gitee,
// GitLab, Microsoft, Feishu, and Alipay each exchange a browser authorization
// code, but the proof differs: Telegram signs an ID token, most others expose
// an authenticated user endpoint, and Alipay signs gateway calls with the
// application private key. Provider endpoints and scopes belong to these
// definitions so an administrator cannot redirect an existing client's secret
// or private key to another authorization server.
//
// Stored settings contain only enablement, credentials, and the registered local
// callback. Browser login and current-account binding share those settings while
// keeping their pending intent distinct. Profile email is a suggestion, and
// existing account ownership always comes from the persisted provider subject.

const (
	// Social provider labels are persisted identity types and settings prefixes;
	// changing them would require migrating existing bindings and pending sessions.
	SocialTelegram  = "telegram"  // Telegram login identity
	SocialDiscord   = "discord"   // Discord login identity
	SocialGitee     = "gitee"     // Gitee login identity
	SocialGitLab    = "gitlab"    // GitLab login identity
	SocialMicrosoft = "microsoft" // Microsoft login identity
	SocialFeishu    = "feishu"    // Feishu login identity
	SocialAlipay    = "alipay"    // Alipay login identity
)

// SocialOAuthOptions retains one provider's credentials and registered callback address.
type SocialOAuthOptions struct {
	Provider string // canonical identity provider type
	// ClientID is the registered authorization client ID; for Alipay it
	// carries the open-platform application ID (app_id) instead.
	ClientID string
	// ClientSecret is the server-only authorization client secret; for
	// Alipay it carries the RSA2 application private key in PEM or base64.
	ClientSecret string
	RedirectURL  string // optional explicit backend callback
	// AppCertSN and RootCertSN carry Alipay certificate-mode serial numbers;
	// both empty selects key mode and exactly one set fails closed.
	AppCertSN  string // Alipay application certificate SN (app_cert_sn)
	RootCertSN string // Alipay root certificate SN (alipay_root_cert_sn)
}

// SocialOAuthProfile contains identity and profile fields verified through the provider.
type SocialOAuthProfile struct {
	Subject     string // stable external account subject
	Username    string // optional public username suggestion
	DisplayName string // optional public display-name suggestion
	AvatarURL   string // optional public avatar suggestion
	// Email is populated only when the provider reports it verified. It remains
	// a signup hint and never authorizes merging with an existing local account.
	Email string
}

// SocialOAuthClient exchanges browser authorization for verified external identity.
type SocialOAuthClient interface {
	// Resolve exchanges the code using the saved PKCE verifier and callback
	// where the provider supports PKCE. Telegram additionally requires a
	// matching ID-token nonce; all failures must return before creating a
	// local pending login or binding session.
	Resolve(context.Context, SocialOAuthOptions, string, string, string) (*SocialOAuthProfile, error)
}

// SocialOAuthGrantClient additionally surfaces the provider token grant from
// the same exchange. Capability connect uses it when the client implements
// it; the grant may be nil when the provider issued no usable access token,
// and callers must keep it out of profile claims, logs, and redirects.
type SocialOAuthGrantClient interface {
	SocialOAuthClient
	// ResolveWithGrant behaves like Resolve and also returns the exchanged
	// token grant for consented capability storage.
	ResolveWithGrant(context.Context, SocialOAuthOptions, string, string, string) (*SocialOAuthProfile, *OAuthGrant, error)
}

// SocialOAuthSettingKeys returns the supported providers' public and secret setting names.
func SocialOAuthSettingKeys() []string {
	var keys []string
	for _, provider := range []string{SocialTelegram, SocialDiscord, SocialGitee, SocialGitLab, SocialMicrosoft, SocialFeishu, SocialAlipay} {
		for _, suffix := range []string{"enabled", "client_id", "client_secret", "redirect_url"} {
			keys = append(keys, provider+"_oauth_"+suffix)
		}
	}
	keys = append(keys, "alipay_oauth_app_cert_sn", "alipay_oauth_root_cert_sn")
	return keys
}

// GetSocialOAuthConfig loads an enabled provider's current credentials for one ceremony.
// Missing credentials fail closed. An omitted callback is derived from the
// current public request origin by the HTTP handler and retained for code exchange.
func (s *OAuthSettings) GetSocialOAuthConfig(ctx context.Context, provider string) (SocialOAuthOptions, error) {
	if provider != SocialTelegram && provider != SocialDiscord && provider != SocialGitee &&
		provider != SocialGitLab && provider != SocialMicrosoft && provider != SocialFeishu && provider != SocialAlipay {
		return SocialOAuthOptions{}, apperror.BadRequest("OAUTH_PROVIDER_INVALID", "unsupported login provider")
	}
	if s == nil || s.settingRepo == nil {
		return SocialOAuthOptions{}, apperror.ServiceUnavailable("CONFIG_NOT_READY", "login settings are unavailable")
	}
	prefix := provider + "_oauth_"
	values, err := s.settingRepo.GetMultiple(ctx, []string{prefix + "enabled", prefix + "client_id", prefix + "client_secret", prefix + "redirect_url", prefix + "app_cert_sn", prefix + "root_cert_sn"})
	if err != nil {
		return SocialOAuthOptions{}, fmt.Errorf("read %s login settings: %w", provider, err)
	}
	if values[prefix+"enabled"] != "true" {
		return SocialOAuthOptions{}, apperror.ServiceUnavailable("OAUTH_DISABLED", "this login provider is disabled")
	}
	options := SocialOAuthOptions{
		Provider: provider, ClientID: strings.TrimSpace(values[prefix+"client_id"]),
		ClientSecret: strings.TrimSpace(values[prefix+"client_secret"]), RedirectURL: strings.TrimSpace(values[prefix+"redirect_url"]),
		AppCertSN: strings.TrimSpace(values[prefix+"app_cert_sn"]), RootCertSN: strings.TrimSpace(values[prefix+"root_cert_sn"]),
	}
	if provider == SocialAlipay && (options.AppCertSN == "") != (options.RootCertSN == "") {
		return SocialOAuthOptions{}, apperror.ServiceUnavailable("OAUTH_CONFIG_INVALID", "alipay app_cert_sn and root_cert_sn must be configured together for certificate mode")
	}
	if options.ClientID == "" || options.ClientSecret == "" {
		return SocialOAuthOptions{}, apperror.ServiceUnavailable("OAUTH_CONFIG_INVALID", "login client ID and client secret are required")
	}
	if options.RedirectURL != "" && !SocialOAuthRedirectAllowed(options.RedirectURL) {
		return SocialOAuthOptions{}, apperror.BadRequest("OAUTH_CONFIG_INVALID", "login callback must be an absolute HTTPS URL")
	}
	return options, nil
}

// SocialOAuthRedirectAllowed checks registered callback URLs before browser authorization.
// HTTPS is required outside loopback development; credentials, fragments, and
// query parameters are rejected because the authorization server supplies its query.
func SocialOAuthRedirectAllowed(raw string) bool {
	callback, err := url.Parse(raw)
	if err != nil || callback.Hostname() == "" || callback.User != nil || callback.RawQuery != "" || callback.Fragment != "" {
		return false
	}
	loopback := callback.Hostname() == "localhost" || callback.Hostname() == "127.0.0.1" || callback.Hostname() == "::1"
	return callback.Scheme == "https" || callback.Scheme == "http" && loopback
}

// ProtocolOptions returns fixed endpoints and verification policy for the selected provider.
// Telegram requires RS256 identity tokens and no userinfo request. Discord uses
// its authenticated user resource and the identify/email scopes without requesting bot access.
// Gitee uses its authenticated user resource with the user_info scope, body-carried
// client credentials, and no PKCE, which its authorization server does not document.
// GitLab and Microsoft use OpenID Connect userinfo with PKCE; GitLab accepts
// Basic client authentication while Microsoft expects credentials in the token
// request body. Feishu authorizes with PKCE and exchanges the code through its
// JSON token endpoint, so it requests no scope. Alipay authorizes with the
// auth_user scope and no PKCE, then signs gateway token and user-info calls
// with RSA2; its token and user-info URLs are the same gateway address.
func (o SocialOAuthOptions) ProtocolOptions() (OIDCOAuthOptions, error) {
	options := OIDCOAuthOptions{
		ClientID: o.ClientID, ClientSecret: o.ClientSecret, RedirectURL: o.RedirectURL,
		TokenAuthMethod: "client_secret_basic", UsePKCE: true,
	}
	switch o.Provider {
	case SocialTelegram:
		options.IssuerURL = "https://oauth.telegram.org"
		options.AuthorizeURL = "https://oauth.telegram.org/auth"
		options.TokenURL = "https://oauth.telegram.org/token"
		options.JWKSURL = "https://oauth.telegram.org/.well-known/jwks.json"
		options.Scopes = "openid profile"
		options.ValidateIDToken = true
		options.AllowedSigningAlgs = "RS256"
	case SocialDiscord:
		options.IssuerURL = "https://discord.com"
		options.AuthorizeURL = "https://discord.com/oauth2/authorize"
		options.TokenURL = "https://discord.com/api/oauth2/token"
		options.UserInfoURL = "https://discord.com/api/v10/users/@me"
		options.Scopes = "identify email"
	case SocialGitee:
		options.IssuerURL = "https://gitee.com"
		options.AuthorizeURL = "https://gitee.com/oauth/authorize"
		options.TokenURL = "https://gitee.com/oauth/token"
		options.UserInfoURL = "https://gitee.com/api/v5/user"
		options.Scopes = "user_info"
		options.TokenAuthMethod = "client_secret_post"
		options.UsePKCE = false
	case SocialGitLab:
		options.IssuerURL = "https://gitlab.com"
		options.AuthorizeURL = "https://gitlab.com/oauth/authorize"
		options.TokenURL = "https://gitlab.com/oauth/token"
		options.UserInfoURL = "https://gitlab.com/oauth/userinfo"
		options.Scopes = "openid profile email"
	case SocialMicrosoft:
		options.IssuerURL = "https://login.microsoftonline.com/common/v2.0"
		options.AuthorizeURL = "https://login.microsoftonline.com/common/oauth2/v2.0/authorize"
		options.TokenURL = "https://login.microsoftonline.com/common/oauth2/v2.0/token"
		options.UserInfoURL = "https://graph.microsoft.com/oidc/userinfo"
		options.Scopes = "openid profile email"
		options.TokenAuthMethod = "client_secret_post"
	case SocialFeishu:
		options.IssuerURL = "https://accounts.feishu.cn"
		options.AuthorizeURL = "https://accounts.feishu.cn/open-apis/authen/v1/authorize"
		options.TokenURL = "https://open.feishu.cn/open-apis/authen/v2/oauth/token"
		options.UserInfoURL = "https://open.feishu.cn/open-apis/authen/v1/user_info"
		options.TokenAuthMethod = "client_secret_post"
	case SocialAlipay:
		options.IssuerURL = "https://openauth.alipay.com"
		options.AuthorizeURL = "https://openauth.alipay.com/oauth2/publicAppAuthorize.htm"
		options.TokenURL = "https://openapi.alipay.com/gateway.do"
		options.UserInfoURL = "https://openapi.alipay.com/gateway.do"
		options.Scopes = "auth_user"
		options.TokenAuthMethod = "none"
		options.UsePKCE = false
	default:
		return OIDCOAuthOptions{}, fmt.Errorf("unsupported social login provider")
	}
	return options, nil
}
