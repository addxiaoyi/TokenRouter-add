package provider

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TokenFlux/TokenRouter/internal/identity"
	"github.com/TokenFlux/TokenRouter/internal/infra/httpclient"
)

// social_oauth.go resolves the fixed social login providers through their
// authorization protocols. Telegram, Discord, Gitee, GitLab, Microsoft,
// Feishu, and Alipay share the pending login boundary, but their proofs
// differ: Telegram reuses the OIDC code exchange and cryptographic ID-token
// verifier, Discord, Gitee, GitLab, and Microsoft read an authenticated user
// resource, Feishu exchanges its code through a JSON token endpoint, and
// Alipay signs gateway calls with the application RSA2 private key. No
// provider's nickname or email can replace the stable external subject used
// by pending login and account binding.
//
// Verified provider fields become optional profile suggestions, and an email
// suggestion survives only with the provider's explicit verification flag.
// ResolveWithGrant also surfaces the exchanged token grant for consented
// capability storage, while Resolve discards it. Tokens, private keys,
// signatures, and provider response bodies stay outside returned errors and
// local profile metadata so credential failures do not disclose upstream
// access credentials to browser clients or application logs.

var (
	// Account IDs and avatar hashes are provider-defined path components; accepting
	// only their documented characters prevents profile responses from changing CDN destinations.
	socialSubject = regexp.MustCompile(`^[0-9]{1,32}$`)
	discordAvatar = regexp.MustCompile(`^(a_)?[a-fA-F0-9]{32}$`)
)

// SocialClient resolves fixed social providers using the existing bounded OAuth transport.
type SocialClient struct{}

// Resolve exchanges a code and returns only an authenticated stable account identity.
// It delegates to ResolveWithGrant and discards the token grant, preserving
// the login-only boundary for callers without capability consent.
func (c SocialClient) Resolve(ctx context.Context, options identity.SocialOAuthOptions, code, verifier, nonce string) (*identity.SocialOAuthProfile, error) {
	profile, _, err := c.ResolveWithGrant(ctx, options, code, verifier, nonce)
	return profile, err
}

// ResolveWithGrant exchanges a code and returns an authenticated stable
// account identity plus the provider token grant from the same exchange.
// The callback and verifier come from the browser ceremony. Telegram validates
// signature, issuer, audience, expiration, and nonce before exposing profile claims;
// the userinfo providers require a successful Bearer-authenticated response
// with a stable subject, Feishu exchanges through its JSON token endpoint, and
// Alipay signs its gateway token and user-info calls with RSA2.
//
// Email is retained only with an explicit verification flag from Discord or
// GitLab. The local continuation still requires account proof before binding
// an existing user, so an email match does not turn this provider response
// into account ownership. The grant is a credential for consented capability
// storage only; it never enters profile claims or error text.
func (SocialClient) ResolveWithGrant(ctx context.Context, options identity.SocialOAuthOptions, code, verifier, nonce string) (*identity.SocialOAuthProfile, *identity.OAuthGrant, error) {
	cfg, err := options.ProtocolOptions()
	if err != nil {
		return nil, nil, err
	}
	if !cfg.UsePKCE {
		// Providers without documented PKCE support receive no verifier, matching
		// the authorization request that omitted the challenge.
		verifier = ""
	}
	if options.Provider == identity.SocialFeishu {
		return resolveFeishu(ctx, cfg, options, code, verifier)
	}
	if options.Provider == identity.SocialAlipay {
		return resolveAlipay(ctx, cfg, options, code)
	}
	token, err := OidcExchangeCode(ctx, cfg, code, options.RedirectURL, verifier)
	if err != nil {
		return nil, nil, fmt.Errorf("%s authorization code exchange failed", options.Provider)
	}
	grant := token.GrantAt(time.Now())
	if options.Provider == identity.SocialTelegram {
		profile, err := socialTelegramProfile(ctx, cfg, token.IDToken, nonce)
		if err != nil {
			return nil, nil, err
		}
		return profile, grant, nil
	}
	if token.AccessToken == "" || strings.ContainsAny(token.AccessToken, " \t\r\n") || !strings.EqualFold(token.TokenType, "Bearer") {
		return nil, nil, fmt.Errorf("%s did not return a usable access token", options.Provider)
	}
	status, body, err := doIdentityOAuthRequest(ctx, http.MethodGet, cfg.UserInfoURL, "Bearer "+token.AccessToken, nil, nil)
	if err != nil || status != http.StatusOK {
		return nil, nil, fmt.Errorf("%s account lookup failed", options.Provider)
	}
	var profile *identity.SocialOAuthProfile
	switch options.Provider {
	case identity.SocialGitee:
		profile, err = socialGiteeProfile(body)
	case identity.SocialGitLab:
		profile, err = socialGitLabProfile(body)
	case identity.SocialMicrosoft:
		profile, err = socialMicrosoftProfile(body)
	default:
		profile, err = socialDiscordProfile(body)
	}
	if err != nil {
		return nil, nil, err
	}
	// Grant scopes stay as reported: an empty list means the provider omitted
	// them, and capability save falls back to the consented scopes instead of
	// guessing from the login request.
	return profile, grant, nil
}

// socialTelegramProfile verifies a signed Telegram token before exposing account hints.
// The caller supplies fixed Telegram protocol options and the saved browser nonce.
// Missing expiration, issuance time, or a stable numeric subject rejects the proof.
//
// The shared JWT verifier checks signature, audience, issuer, expiry, and nonce.
// Telegram's required claim checks run afterward because generic OIDC settings
// permit providers with fewer claims. No email is inferred from a Telegram
// nickname or subject, so pending signup still needs a local account decision.
func socialTelegramProfile(ctx context.Context, cfg identity.OIDCOAuthOptions, token, nonce string) (*identity.SocialOAuthProfile, error) {
	claims, err := OidcParseAndValidateIDToken(ctx, cfg, token, nonce)
	if err != nil || nonce == "" || claims == nil || claims.ExpiresAt == nil || claims.IssuedAt == nil ||
		claims.IssuedAt.After(time.Now()) || !socialSubject.MatchString(claims.Subject) {
		return nil, fmt.Errorf("telegram identity token could not be verified")
	}
	return &identity.SocialOAuthProfile{Subject: claims.Subject, Username: claims.PreferredUsername, DisplayName: claims.Name, AvatarURL: claims.Picture}, nil
}

// socialDiscordProfile interprets authenticated Discord user fields without inferring ownership.
// A numeric ID is mandatory. Missing names and avatars remain optional, and an
// unverified email is discarded instead of becoming a local signup suggestion.
func socialDiscordProfile(body []byte) (*identity.SocialOAuthProfile, error) {
	var user struct {
		ID         string `json:"id"`          // stable Discord account ID
		Username   string `json:"username"`    // public account username
		GlobalName string `json:"global_name"` // public display name
		Avatar     string `json:"avatar"`      // optional CDN avatar hash
		Email      string `json:"email"`       // optional upstream email hint
		Verified   bool   `json:"verified"`    // upstream email verification flag
	}
	if err := json.Unmarshal(body, &user); err != nil || !socialSubject.MatchString(user.ID) {
		return nil, fmt.Errorf("discord returned an invalid account identity")
	}
	profile := &identity.SocialOAuthProfile{Subject: user.ID, Username: user.Username, DisplayName: user.GlobalName}
	if profile.DisplayName == "" {
		// Accounts without a global display name still provide their public username,
		// which remains an optional profile suggestion and never an identity key.
		profile.DisplayName = user.Username
	}
	if user.Verified {
		profile.Email = strings.TrimSpace(user.Email)
	}
	if discordAvatar.MatchString(user.Avatar) {
		profile.AvatarURL = "https://cdn.discordapp.com/avatars/" + user.ID + "/" + user.Avatar + ".png"
	}
	return profile, nil
}

// socialGiteeProfile interprets authenticated Gitee user fields without inferring ownership.
// A positive numeric ID is mandatory and becomes the stable subject. The login
// name and display name remain optional suggestions. Gitee reports no email
// verification flag, so its public email field is discarded instead of becoming
// a signup suggestion; pending signup collects and verifies an email locally.
// Only HTTPS avatar URLs are retained as profile suggestions.
func socialGiteeProfile(body []byte) (*identity.SocialOAuthProfile, error) {
	var user struct {
		ID        int64  `json:"id"`         // stable Gitee account ID
		Login     string `json:"login"`      // public account username
		Name      string `json:"name"`       // public display name
		AvatarURL string `json:"avatar_url"` // optional public avatar URL
	}
	if err := json.Unmarshal(body, &user); err != nil || user.ID <= 0 {
		return nil, fmt.Errorf("gitee returned an invalid account identity")
	}
	profile := &identity.SocialOAuthProfile{
		Subject: strconv.FormatInt(user.ID, 10), Username: strings.TrimSpace(user.Login),
		DisplayName: strings.TrimSpace(user.Name),
	}
	if profile.DisplayName == "" {
		// Accounts without a display name still provide their public login name,
		// which remains an optional profile suggestion and never an identity key.
		profile.DisplayName = profile.Username
	}
	profile.AvatarURL = socialHTTPSAvatarURL(user.AvatarURL)
	return profile, nil
}

// socialHTTPSAvatarURL retains only absolute HTTPS avatar suggestions. Other
// schemes and hostless values become empty so a profile response cannot steer
// the browser to a local or downgraded image destination.
func socialHTTPSAvatarURL(raw string) string {
	avatar, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || avatar.Scheme != "https" || avatar.Hostname() == "" {
		return ""
	}
	return avatar.String()
}

// socialSubjectText reports whether an opaque provider subject is safe to
// persist as an identity key. Empty, oversized, or whitespace-bearing values
// are rejected because they cannot name one stable external account.
func socialSubjectText(subject string) bool {
	return subject != "" && len(subject) <= 512 && !strings.ContainsAny(subject, " \t\r\n")
}

// socialGitLabProfile interprets authenticated GitLab userinfo without inferring ownership.
// The numeric sub claim is mandatory and becomes the stable subject. Username
// and display name remain optional suggestions, and the email suggestion is
// retained only when GitLab reports it verified.
func socialGitLabProfile(body []byte) (*identity.SocialOAuthProfile, error) {
	var user struct {
		Subject           string `json:"sub"`                // stable GitLab account ID
		PreferredUsername string `json:"preferred_username"` // public account username
		Name              string `json:"name"`               // public display name
		Picture           string `json:"picture"`            // optional public avatar URL
		Email             string `json:"email"`              // optional upstream email hint
		EmailVerified     bool   `json:"email_verified"`     // upstream email verification flag
	}
	if err := json.Unmarshal(body, &user); err != nil || !socialSubject.MatchString(strings.TrimSpace(user.Subject)) {
		return nil, fmt.Errorf("gitlab returned an invalid account identity")
	}
	profile := &identity.SocialOAuthProfile{
		Subject: strings.TrimSpace(user.Subject), Username: strings.TrimSpace(user.PreferredUsername),
		DisplayName: strings.TrimSpace(user.Name), AvatarURL: socialHTTPSAvatarURL(user.Picture),
	}
	if profile.DisplayName == "" {
		// Accounts without a display name still provide their public username,
		// which remains an optional profile suggestion and never an identity key.
		profile.DisplayName = profile.Username
	}
	if user.EmailVerified {
		profile.Email = strings.TrimSpace(user.Email)
	}
	return profile, nil
}

// socialMicrosoftProfile interprets authenticated Microsoft userinfo without inferring ownership.
// The opaque sub claim is mandatory and becomes the stable subject. Microsoft
// reports no email verification flag here, so the email field and an
// email-shaped preferred_username are discarded instead of becoming signup
// suggestions; pending signup collects and verifies an email locally.
func socialMicrosoftProfile(body []byte) (*identity.SocialOAuthProfile, error) {
	var user struct {
		Subject           string `json:"sub"`                // stable Microsoft account subject
		Name              string `json:"name"`               // public display name
		PreferredUsername string `json:"preferred_username"` // sign-in name, often an email address
	}
	if err := json.Unmarshal(body, &user); err != nil || !socialSubjectText(strings.TrimSpace(user.Subject)) {
		return nil, fmt.Errorf("microsoft returned an invalid account identity")
	}
	profile := &identity.SocialOAuthProfile{
		Subject: strings.TrimSpace(user.Subject), DisplayName: strings.TrimSpace(user.Name),
	}
	if username := strings.TrimSpace(user.PreferredUsername); !strings.Contains(username, "@") {
		// A non-email sign-in name can suggest a local username; an
		// email-shaped one is an unverified address and stays discarded.
		profile.Username = username
	}
	if profile.DisplayName == "" {
		profile.DisplayName = profile.Username
	}
	return profile, nil
}

// resolveFeishu exchanges a Feishu code through its JSON token endpoint and
// then reads the authenticated user resource. The saved PKCE verifier and
// callback accompany the client credentials in the JSON body because Feishu
// does not accept the form-encoded grant the shared OIDC exchange sends.
// Failures return a generic error without the provider response body.
func resolveFeishu(ctx context.Context, cfg identity.OIDCOAuthOptions, options identity.SocialOAuthOptions, code, verifier string) (*identity.SocialOAuthProfile, *identity.OAuthGrant, error) {
	payload := map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     options.ClientID,
		"client_secret": options.ClientSecret,
		"code":          code,
		"redirect_uri":  options.RedirectURL,
		"code_verifier": verifier,
	}
	status, body, err := doIdentityOAuthJSONRequest(ctx, cfg.TokenURL, payload)
	if err != nil || status != http.StatusOK {
		return nil, nil, fmt.Errorf("feishu authorization code exchange failed")
	}
	grant, err := socialFeishuGrant(body)
	if err != nil {
		return nil, nil, err
	}
	status, body, err = doIdentityOAuthRequest(ctx, http.MethodGet, cfg.UserInfoURL, "Bearer "+grant.AccessToken, nil, nil)
	if err != nil || status != http.StatusOK {
		return nil, nil, fmt.Errorf("feishu account lookup failed")
	}
	profile, err := socialFeishuProfile(body)
	if err != nil {
		return nil, nil, err
	}
	return profile, grant, nil
}

// socialFeishuGrant extracts the token grant from a Feishu token reply.
// The reply may carry tokens at the top level or inside a data object, and
// a nonzero code field marks a provider error even on an HTTP success. The
// access token must be whitespace-free so it can form one Authorization
// header; refresh token, lifetime, and scope surface for capability storage.
func socialFeishuGrant(body []byte) (*identity.OAuthGrant, error) {
	type tokenFields struct {
		AccessToken  string `json:"access_token"`  // bearer token
		RefreshToken string `json:"refresh_token"` // optional renewal token
		TokenType    string `json:"token_type"`    // token type
		ExpiresIn    int64  `json:"expires_in"`    // access lifetime in seconds
		Scope        string `json:"scope"`         // granted scope text
	}
	var reply struct {
		Code *int `json:"code"` // provider result code, zero on success
		tokenFields
		Data *tokenFields `json:"data"` // wrapped token fields
	}
	if err := json.Unmarshal(body, &reply); err != nil || (reply.Code != nil && *reply.Code != 0) {
		return nil, fmt.Errorf("feishu authorization code exchange failed")
	}
	fields := reply.tokenFields
	if strings.TrimSpace(fields.AccessToken) == "" && reply.Data != nil {
		fields = *reply.Data
	}
	grant := identity.OAuthGrantFromTokenFields(fields.AccessToken, fields.RefreshToken, fields.TokenType, fields.Scope, fields.ExpiresIn, time.Now())
	if !grant.Usable() ||
		(fields.TokenType != "" && !strings.EqualFold(strings.TrimSpace(fields.TokenType), "Bearer")) {
		return nil, fmt.Errorf("feishu did not return a usable access token")
	}
	return grant, nil
}

// socialFeishuProfile interprets the wrapped Feishu user resource without inferring ownership.
// A nonzero result code or a missing open_id rejects the proof. The display
// name and HTTPS avatar remain optional suggestions, and no email is adopted
// because the response carries no verification flag for it.
func socialFeishuProfile(body []byte) (*identity.SocialOAuthProfile, error) {
	var reply struct {
		Code *int `json:"code"` // provider result code, zero on success
		Data *struct {
			OpenID    string `json:"open_id"`    // stable Feishu account ID for this application
			Name      string `json:"name"`       // public display name
			EnName    string `json:"en_name"`    // optional English display name
			AvatarURL string `json:"avatar_url"` // optional public avatar URL
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &reply); err != nil || (reply.Code != nil && *reply.Code != 0) ||
		reply.Data == nil || !socialSubjectText(strings.TrimSpace(reply.Data.OpenID)) {
		return nil, fmt.Errorf("feishu returned an invalid account identity")
	}
	profile := &identity.SocialOAuthProfile{
		Subject: strings.TrimSpace(reply.Data.OpenID), DisplayName: strings.TrimSpace(reply.Data.Name),
		AvatarURL: socialHTTPSAvatarURL(reply.Data.AvatarURL),
	}
	if profile.DisplayName == "" {
		profile.DisplayName = strings.TrimSpace(reply.Data.EnName)
	}
	return profile, nil
}

// doIdentityOAuthJSONRequest posts one JSON payload through the shared
// thirty-second HTTP client pool with a 4 MiB response cap. It exists for
// providers whose token endpoint rejects the form encoding the shared OAuth
// request helper sends; the payload may carry credentials, so callers keep it
// out of errors and logs.
func doIdentityOAuthJSONRequest(ctx context.Context, targetURL string, payload map[string]string) (int, []byte, error) {
	client, err := httpclient.GetClient(httpclient.Options{Timeout: 30 * time.Second})
	if err != nil {
		return 0, nil, err
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(encoded))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// Cap identity OAuth response reads at 4 MiB to bound memory per login exchange.
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, bodyBytes, nil
}

// resolveAlipay exchanges an Alipay auth_code and reads the user profile
// through RSA2-signed gateway calls. The configured client ID is the Alipay
// application ID and the configured secret is its RSA private key. When the
// token reply names a user_id, the profile reply must name the same account
// before any identity is exposed to pending login or binding.
func resolveAlipay(ctx context.Context, cfg identity.OIDCOAuthOptions, options identity.SocialOAuthOptions, code string) (*identity.SocialOAuthProfile, *identity.OAuthGrant, error) {
	status, body, err := alipayGatewayCall(ctx, cfg.TokenURL, options, "alipay.system.oauth.token", url.Values{
		"grant_type": {"authorization_code"},
		"code":       {code},
	})
	if err != nil || status != http.StatusOK {
		return nil, nil, fmt.Errorf("alipay authorization code exchange failed")
	}
	grant, tokenUserID, err := socialAlipayGrant(body)
	if err != nil {
		return nil, nil, err
	}
	status, body, err = alipayGatewayCall(ctx, cfg.UserInfoURL, options, "alipay.user.info.share", url.Values{
		"auth_token": {grant.AccessToken},
	})
	if err != nil || status != http.StatusOK {
		return nil, nil, fmt.Errorf("alipay account lookup failed")
	}
	profile, err := socialAlipayProfile(body)
	if err != nil {
		return nil, nil, err
	}
	if tokenUserID != "" && tokenUserID != profile.Subject {
		// A profile for a different account than the token grant must not
		// become a login or binding identity for this ceremony.
		return nil, nil, fmt.Errorf("alipay returned an invalid account identity")
	}
	// The gateway token reply names no scope, so grant scopes stay empty and
	// capability save records the consented scopes.
	return profile, grant, nil
}

// alipayGatewayCall signs and posts one Alipay open-platform gateway method.
// Common parameters name the application, method, JSON format, UTF-8 charset,
// RSA2 signing, version, and a GMT+8 timestamp; method parameters ride as
// top-level form fields, which is where the OAuth token and user-info methods
// expect them. The signature covers every parameter except itself.
func alipayGatewayCall(ctx context.Context, gatewayURL string, options identity.SocialOAuthOptions, method string, extra url.Values) (int, []byte, error) {
	params := url.Values{
		"app_id":    {options.ClientID},
		"method":    {method},
		"format":    {"JSON"},
		"charset":   {"utf-8"},
		"sign_type": {"RSA2"},
		"timestamp": {time.Now().In(time.FixedZone("CST", 8*60*60)).Format("2006-01-02 15:04:05")},
		"version":   {"1.0"},
	}
	// Certificate mode identifies the signing certificate chain to the
	// gateway; both serial numbers join the signed parameter set.
	if strings.TrimSpace(options.AppCertSN) != "" && strings.TrimSpace(options.RootCertSN) != "" {
		params.Set("app_cert_sn", strings.TrimSpace(options.AppCertSN))
		params.Set("alipay_root_cert_sn", strings.TrimSpace(options.RootCertSN))
	}
	for key, values := range extra {
		params[key] = values
	}
	signature, err := alipaySignParams(params, options.ClientSecret)
	if err != nil {
		return 0, nil, err
	}
	params.Set("sign", signature)
	return doIdentityOAuthRequest(ctx, http.MethodPost, gatewayURL, "", nil, params)
}

// alipaySignParams returns the base64 RSA2 signature over sorted name=value
// pairs joined with ampersands, excluding the sign parameter itself. Values
// are signed as their raw text, not their form encoding, matching the
// gateway's verification of the decoded request parameters.
func alipaySignParams(params url.Values, privateKeyText string) (string, error) {
	key, err := parseAlipayPrivateKey(privateKeyText)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(params))
	for name := range params {
		if name != "sign" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	pairs := make([]string, 0, len(names))
	for _, name := range names {
		pairs = append(pairs, name+"="+params.Get(name))
	}
	digest := sha256.Sum256([]byte(strings.Join(pairs, "&")))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("alipay request signing failed")
	}
	return base64.StdEncoding.EncodeToString(signature), nil
}

// parseAlipayPrivateKey reads an RSA private key from PEM text or from the
// headerless base64 form the Alipay console presents. Both PKCS#8 and PKCS#1
// encodings are accepted; anything else fails without echoing key material.
func parseAlipayPrivateKey(text string) (*rsa.PrivateKey, error) {
	trimmed := strings.TrimSpace(text)
	var der []byte
	if strings.Contains(trimmed, "-----BEGIN") {
		block, _ := pem.Decode([]byte(trimmed))
		if block == nil {
			return nil, fmt.Errorf("alipay private key could not be parsed")
		}
		der = block.Bytes
	} else {
		compact := strings.Join(strings.Fields(trimmed), "")
		decoded, err := base64.StdEncoding.DecodeString(compact)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(compact)
			if err != nil {
				return nil, fmt.Errorf("alipay private key could not be parsed")
			}
		}
		der = decoded
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		if key, ok := parsed.(*rsa.PrivateKey); ok {
			return key, nil
		}
		return nil, fmt.Errorf("alipay private key could not be parsed")
	}
	key, err := x509.ParsePKCS1PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("alipay private key could not be parsed")
	}
	return key, nil
}

// socialAlipayGrant extracts the token grant and granted user_id from a
// gateway token reply. An error_response object or a missing token fails
// the exchange, and the token must be whitespace-free for its next request.
// Refresh token and access lifetime surface for capability storage; the
// gateway reports no scope or token type here.
func socialAlipayGrant(body []byte) (*identity.OAuthGrant, string, error) {
	var reply struct {
		Response *struct {
			AccessToken  string          `json:"access_token"`  // granted user access token
			RefreshToken string          `json:"refresh_token"` // optional renewal token
			ExpiresIn    int64           `json:"expires_in"`    // access lifetime in seconds
			UserID       json.RawMessage `json:"user_id"`       // granted Alipay account ID
		} `json:"alipay_system_oauth_token_response"`
		ErrorResponse json.RawMessage `json:"error_response"` // gateway error object
	}
	if err := json.Unmarshal(body, &reply); err != nil || len(reply.ErrorResponse) > 0 || reply.Response == nil {
		return nil, "", fmt.Errorf("alipay authorization code exchange failed")
	}
	grant := identity.OAuthGrantFromTokenFields(reply.Response.AccessToken, reply.Response.RefreshToken, "", "", reply.Response.ExpiresIn, time.Now())
	if !grant.Usable() {
		return nil, "", fmt.Errorf("alipay did not return a usable access token")
	}
	return grant, socialAlipayUserID(reply.Response.UserID), nil
}

// socialAlipayProfile interprets the Alipay user-info reply without inferring ownership.
// The numeric user_id is mandatory and becomes the stable subject; a result
// code other than the gateway success code rejects the proof. Nickname and
// HTTPS avatar remain optional suggestions, and no email is adopted.
func socialAlipayProfile(body []byte) (*identity.SocialOAuthProfile, error) {
	var reply struct {
		Response *struct {
			Code     string          `json:"code"`      // gateway result code, 10000 on success
			UserID   json.RawMessage `json:"user_id"`   // stable Alipay account ID
			NickName string          `json:"nick_name"` // public display name
			Avatar   string          `json:"avatar"`    // optional public avatar URL
		} `json:"alipay_user_info_share_response"`
		ErrorResponse json.RawMessage `json:"error_response"` // gateway error object
	}
	if err := json.Unmarshal(body, &reply); err != nil || len(reply.ErrorResponse) > 0 || reply.Response == nil ||
		(reply.Response.Code != "" && reply.Response.Code != "10000") {
		return nil, fmt.Errorf("alipay returned an invalid account identity")
	}
	subject := socialAlipayUserID(reply.Response.UserID)
	if !socialSubject.MatchString(subject) {
		return nil, fmt.Errorf("alipay returned an invalid account identity")
	}
	nickname := strings.TrimSpace(reply.Response.NickName)
	return &identity.SocialOAuthProfile{
		Subject: subject, Username: nickname, DisplayName: nickname,
		AvatarURL: socialHTTPSAvatarURL(reply.Response.Avatar),
	}, nil
}

// socialAlipayUserID reads an Alipay user_id that may arrive as a JSON string
// or number, returning its trimmed decimal text. Other shapes become empty so
// callers reject them as missing identity instead of guessing a subject.
func socialAlipayUserID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.TrimSpace(text)
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		return ""
	}
	return strings.TrimSpace(number.String())
}
