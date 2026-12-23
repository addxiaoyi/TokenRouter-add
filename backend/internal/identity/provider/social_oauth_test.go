package provider

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/identity"
)

// social_oauth_test.go checks authenticated identity extraction and code-exchange
// parameters with local provider responses. Signed Telegram tokens exercise the
// real cryptographic verifier, Discord and GitLab fixtures keep verified email
// hints separate from the stable user identifier, and Feishu and Alipay
// fixtures exercise their JSON and RSA2-signed exchanges end to end.

// TestSocialTelegramIdentityProof rejects invalid identity claims despite a valid
// browser nonce. Only the correctly signed, current, intended-audience proof exposes
// the stable subject and signed profile fields.
func TestSocialTelegramIdentityProof(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		require.NoError(t, json.NewEncoder(w).Encode(OidcJWKSet{Keys: []OidcJWK{buildRSAJWK("social", &key.PublicKey)}}))
	}))
	t.Cleanup(server.Close)
	cfg, err := (identity.SocialOAuthOptions{Provider: identity.SocialTelegram, ClientID: "123"}).ProtocolOptions()
	require.NoError(t, err)
	cfg.JWKSURL = server.URL
	for _, variant := range []string{"valid", "nonce", "issuer", "audience", "expired", "missing_exp", "missing_iat", "future_iat", "subject", "signature", "algorithm"} {
		t.Run(variant, func(t *testing.T) {
			claims := jwt.MapClaims{"iss": "https://oauth.telegram.org", "aud": "123", "sub": "456", "iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(time.Minute).Unix(), "nonce": "proof", "name": "Sample", "picture": "https://example.org/avatar.png"}
			signer := any(key)
			method := jwt.SigningMethod(jwt.SigningMethodRS256)
			switch variant {
			case "nonce":
				claims["nonce"] = "other"
			case "issuer":
				claims["iss"] = "https://attacker.example"
			case "audience":
				claims["aud"] = "another-client"
			case "expired":
				claims["exp"] = time.Now().Add(-time.Minute).Unix()
			case "missing_exp":
				delete(claims, "exp")
			case "missing_iat":
				delete(claims, "iat")
			case "future_iat":
				claims["iat"] = time.Now().Add(time.Hour).Unix()
			case "subject":
				claims["sub"] = "nickname"
			case "signature":
				signer = otherKey
			case "algorithm":
				method, signer = jwt.SigningMethodHS256, []byte("wrong-key")
			}
			token := jwt.NewWithClaims(method, claims)
			token.Header["kid"] = "social"
			signed, err := token.SignedString(signer)
			require.NoError(t, err)
			profile, err := socialTelegramProfile(context.Background(), cfg, signed, "proof")
			if variant != "valid" {
				require.Error(t, err)
				require.Nil(t, profile)
				require.NotContains(t, err.Error(), signed)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "456", profile.Subject)
			require.Equal(t, "Sample", profile.DisplayName)
			require.Equal(t, "https://example.org/avatar.png", profile.AvatarURL)
			require.Empty(t, profile.Email)
			_, err = socialTelegramProfile(context.Background(), cfg, signed, "")
			require.Error(t, err)
		})
	}
}

// TestSocialCodeExchangeCarriesPKCE checks Basic-auth providers against a local token
// endpoint. It protects Basic client authentication and the original callback and
// verifier values without putting the secret into the form or URL.
func TestSocialCodeExchangeCarriesPKCE(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		clientID, secret, ok := r.BasicAuth()
		require.True(t, ok)
		require.Equal(t, "client", clientID)
		require.Equal(t, "secret", secret)
		require.NoError(t, r.ParseForm())
		require.Equal(t, "code", r.Form.Get("code"))
		require.Equal(t, "verifier", r.Form.Get("code_verifier"))
		require.Equal(t, "https://shop.example/callback", r.Form.Get("redirect_uri"))
		require.Empty(t, r.Form.Get("client_secret"))
		_, err := w.Write([]byte(`{"access_token":"access","token_type":"Bearer","id_token":"signed"}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)
	for _, provider := range []string{identity.SocialTelegram, identity.SocialDiscord, identity.SocialGitLab} {
		cfg, err := (identity.SocialOAuthOptions{Provider: provider, ClientID: "client", ClientSecret: "secret"}).ProtocolOptions()
		require.NoError(t, err)
		cfg.TokenURL = server.URL
		_, err = OidcExchangeCode(context.Background(), cfg, "code", "https://shop.example/callback", "verifier")
		require.NoError(t, err)
	}
}

// TestSocialDiscordProfileRequiresStableIdentity checks email verification and
// avatar components independently. A nickname or path-shaped account identifier
// never becomes a usable authentication subject.
func TestSocialDiscordProfileRequiresStableIdentity(t *testing.T) {
	profile, err := socialDiscordProfile([]byte(`{"id":"123456789","username":"sample","email":"user@example.com","verified":false,"avatar":"../../elsewhere"}`))
	require.NoError(t, err)
	require.Equal(t, "sample", profile.DisplayName)
	require.Empty(t, profile.Email)
	require.Empty(t, profile.AvatarURL)
	profile, err = socialDiscordProfile([]byte(`{"id":"123456789","username":"sample","global_name":"Display","email":"user@example.com","verified":true,"avatar":"0123456789abcdef0123456789abcdef"}`))
	require.NoError(t, err)
	require.Equal(t, "user@example.com", profile.Email)
	require.Equal(t, "Display", profile.DisplayName)
	require.Equal(t, "https://cdn.discordapp.com/avatars/123456789/0123456789abcdef0123456789abcdef.png", profile.AvatarURL)
	for _, body := range []string{`{}`, `{"id":"../123"}`, `{"id":123}`, `invalid`} {
		_, err := socialDiscordProfile([]byte(body))
		require.Error(t, err)
	}
}

// TestSocialGiteeProfileRequiresStableIdentity checks the numeric subject,
// unverified public email handling, and avatar scheme independently. A login
// name or nonpositive ID never becomes a usable authentication subject.
func TestSocialGiteeProfileRequiresStableIdentity(t *testing.T) {
	profile, err := socialGiteeProfile([]byte(`{"id":123456789,"login":"sample","name":"Display","email":"user@example.com","avatar_url":"https://foruda.gitee.com/avatar.png"}`))
	require.NoError(t, err)
	require.Equal(t, "123456789", profile.Subject)
	require.Equal(t, "sample", profile.Username)
	require.Equal(t, "Display", profile.DisplayName)
	require.Empty(t, profile.Email)
	require.Equal(t, "https://foruda.gitee.com/avatar.png", profile.AvatarURL)
	profile, err = socialGiteeProfile([]byte(`{"id":42,"login":"sample","avatar_url":"http://example.com/avatar.png"}`))
	require.NoError(t, err)
	require.Equal(t, "sample", profile.DisplayName)
	require.Empty(t, profile.AvatarURL)
	for _, body := range []string{`{}`, `{"id":0}`, `{"id":-1}`, `{"id":"123"}`, `invalid`} {
		_, err := socialGiteeProfile([]byte(body))
		require.Error(t, err)
	}
	cfg, err := (identity.SocialOAuthOptions{Provider: identity.SocialGitee, ClientID: "client", ClientSecret: "secret"}).ProtocolOptions()
	require.NoError(t, err)
	require.Equal(t, "https://gitee.com/oauth/authorize", cfg.AuthorizeURL)
	require.Equal(t, "https://gitee.com/oauth/token", cfg.TokenURL)
	require.Equal(t, "https://gitee.com/api/v5/user", cfg.UserInfoURL)
	require.Equal(t, "user_info", cfg.Scopes)
	require.Equal(t, "client_secret_post", cfg.TokenAuthMethod)
	require.False(t, cfg.UsePKCE)
}

// TestSocialGitLabProfileRequiresStableIdentity checks the numeric subject,
// verified email handling, and avatar scheme independently. A username or
// non-numeric subject never becomes a usable authentication subject, and the
// fixed endpoints keep Basic authentication with PKCE.
func TestSocialGitLabProfileRequiresStableIdentity(t *testing.T) {
	profile, err := socialGitLabProfile([]byte(`{"sub":"123456789","preferred_username":"sample","name":"Display","email":"user@example.com","email_verified":true,"picture":"https://gitlab.com/avatar.png"}`))
	require.NoError(t, err)
	require.Equal(t, "123456789", profile.Subject)
	require.Equal(t, "sample", profile.Username)
	require.Equal(t, "Display", profile.DisplayName)
	require.Equal(t, "user@example.com", profile.Email)
	require.Equal(t, "https://gitlab.com/avatar.png", profile.AvatarURL)
	profile, err = socialGitLabProfile([]byte(`{"sub":"42","preferred_username":"sample","email":"user@example.com","email_verified":false,"picture":"http://example.com/avatar.png"}`))
	require.NoError(t, err)
	require.Equal(t, "sample", profile.DisplayName)
	require.Empty(t, profile.Email)
	require.Empty(t, profile.AvatarURL)
	for _, body := range []string{`{}`, `{"sub":"sample"}`, `{"sub":123}`, `invalid`} {
		_, err := socialGitLabProfile([]byte(body))
		require.Error(t, err)
	}
	cfg, err := (identity.SocialOAuthOptions{Provider: identity.SocialGitLab, ClientID: "client", ClientSecret: "secret"}).ProtocolOptions()
	require.NoError(t, err)
	require.Equal(t, "https://gitlab.com/oauth/authorize", cfg.AuthorizeURL)
	require.Equal(t, "https://gitlab.com/oauth/token", cfg.TokenURL)
	require.Equal(t, "https://gitlab.com/oauth/userinfo", cfg.UserInfoURL)
	require.Equal(t, "openid profile email", cfg.Scopes)
	require.Equal(t, "client_secret_basic", cfg.TokenAuthMethod)
	require.True(t, cfg.UsePKCE)
}

// TestSocialMicrosoftProfileDiscardsUnverifiedEmail checks the opaque subject
// and display name while email-shaped sign-in names stay out of the profile.
// Microsoft reports no verification flag, so no email suggestion survives,
// and the fixed endpoints keep body-carried credentials with PKCE.
func TestSocialMicrosoftProfileDiscardsUnverifiedEmail(t *testing.T) {
	profile, err := socialMicrosoftProfile([]byte(`{"sub":"opaque-subject_123","name":"Display","email":"user@example.com","preferred_username":"user@example.com"}`))
	require.NoError(t, err)
	require.Equal(t, "opaque-subject_123", profile.Subject)
	require.Equal(t, "Display", profile.DisplayName)
	require.Empty(t, profile.Username)
	require.Empty(t, profile.Email)
	profile, err = socialMicrosoftProfile([]byte(`{"sub":"abc","preferred_username":"sample"}`))
	require.NoError(t, err)
	require.Equal(t, "sample", profile.Username)
	require.Equal(t, "sample", profile.DisplayName)
	for _, body := range []string{`{}`, `{"sub":"has space"}`, `{"sub":123}`, `invalid`} {
		_, err := socialMicrosoftProfile([]byte(body))
		require.Error(t, err)
	}
	cfg, err := (identity.SocialOAuthOptions{Provider: identity.SocialMicrosoft, ClientID: "client", ClientSecret: "secret"}).ProtocolOptions()
	require.NoError(t, err)
	require.Equal(t, "https://login.microsoftonline.com/common/oauth2/v2.0/authorize", cfg.AuthorizeURL)
	require.Equal(t, "https://login.microsoftonline.com/common/oauth2/v2.0/token", cfg.TokenURL)
	require.Equal(t, "https://graph.microsoft.com/oidc/userinfo", cfg.UserInfoURL)
	require.Equal(t, "openid profile email", cfg.Scopes)
	require.Equal(t, "client_secret_post", cfg.TokenAuthMethod)
	require.True(t, cfg.UsePKCE)
}

// TestSocialFeishuResolveExchangesJSONCode runs the Feishu token and user-info
// calls against a local server. It protects the JSON grant fields, including
// the PKCE verifier and callback, and the wrapped open_id profile shape.
func TestSocialFeishuResolveExchangesJSONCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "application/json", r.Header.Get("Content-Type"))
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			var payload map[string]string
			require.NoError(t, json.Unmarshal(body, &payload))
			require.Equal(t, map[string]string{
				"grant_type": "authorization_code", "client_id": "client", "client_secret": "secret",
				"code": "code", "redirect_uri": "https://shop.example/callback", "code_verifier": "verifier",
			}, payload)
			_, err = w.Write([]byte(`{"code":0,"access_token":"access","refresh_token":"refresh","token_type":"Bearer","expires_in":7200,"scope":"docx:document:readonly"}`))
			require.NoError(t, err)
		case "/user_info":
			require.Equal(t, "Bearer access", r.Header.Get("Authorization"))
			_, err := w.Write([]byte(`{"code":0,"msg":"success","data":{"open_id":"ou_123456789","name":"Display","avatar_url":"https://example.com/avatar.png","email":"user@example.com"}}`))
			require.NoError(t, err)
		default:
			require.FailNow(t, "unexpected path", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	options := identity.SocialOAuthOptions{Provider: identity.SocialFeishu, ClientID: "client", ClientSecret: "secret", RedirectURL: "https://shop.example/callback"}
	cfg, err := options.ProtocolOptions()
	require.NoError(t, err)
	require.Equal(t, "https://accounts.feishu.cn/open-apis/authen/v1/authorize", cfg.AuthorizeURL)
	require.Equal(t, "https://open.feishu.cn/open-apis/authen/v2/oauth/token", cfg.TokenURL)
	require.Equal(t, "https://open.feishu.cn/open-apis/authen/v1/user_info", cfg.UserInfoURL)
	require.Empty(t, cfg.Scopes)
	require.True(t, cfg.UsePKCE)
	cfg.TokenURL = server.URL + "/token"
	cfg.UserInfoURL = server.URL + "/user_info"
	profile, grant, err := resolveFeishu(context.Background(), cfg, options, "code", "verifier")
	require.NoError(t, err)
	require.Equal(t, "ou_123456789", profile.Subject)
	require.NotNil(t, grant)
	require.Equal(t, "access", grant.AccessToken)
	require.Equal(t, "refresh", grant.RefreshToken)
	require.Equal(t, []string{"docx:document:readonly"}, grant.Scopes)
	require.False(t, grant.ExpiresAt.IsZero())
	require.Equal(t, "Display", profile.DisplayName)
	require.Equal(t, "https://example.com/avatar.png", profile.AvatarURL)
	require.Empty(t, profile.Email)
	for _, body := range []string{`{}`, `{"code":99991663,"data":{"open_id":"ou_1"}}`, `{"code":0,"data":{}}`, `invalid`} {
		_, err := socialFeishuProfile([]byte(body))
		require.Error(t, err)
	}
	_, err = socialFeishuGrant([]byte(`{"code":20002,"error":"invalid_grant"}`))
	require.Error(t, err)
	wrapped, err := socialFeishuGrant([]byte(`{"code":0,"data":{"access_token":"wrapped","token_type":"bearer"}}`))
	require.NoError(t, err)
	require.Equal(t, "wrapped", wrapped.AccessToken)
}

// TestSocialAlipayResolveSignsGatewayCalls runs both Alipay gateway methods
// against a local server that verifies the RSA2 signature. It protects the
// common parameters, the auth_code grant fields, the auth_token profile call,
// and both PEM and headerless base64 private key forms.
func TestSocialAlipayResolveSignsGatewayCalls(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		require.Equal(t, "app-fixture", r.Form.Get("app_id"))
		require.Equal(t, "JSON", r.Form.Get("format"))
		require.Equal(t, "utf-8", r.Form.Get("charset"))
		require.Equal(t, "RSA2", r.Form.Get("sign_type"))
		require.Equal(t, "1.0", r.Form.Get("version"))
		require.NotEmpty(t, r.Form.Get("timestamp"))
		verifyAlipaySignature(t, r.Form, &key.PublicKey)
		methods = append(methods, r.Form.Get("method"))
		switch r.Form.Get("method") {
		case "alipay.system.oauth.token":
			require.Equal(t, "authorization_code", r.Form.Get("grant_type"))
			require.Equal(t, "auth-code", r.Form.Get("code"))
			_, err := w.Write([]byte(`{"alipay_system_oauth_token_response":{"access_token":"access","refresh_token":"refresh","user_id":"2088000000000001","expires_in":3600},"sign":"ignored"}`))
			require.NoError(t, err)
		case "alipay.user.info.share":
			require.Equal(t, "access", r.Form.Get("auth_token"))
			_, err := w.Write([]byte(`{"alipay_user_info_share_response":{"code":"10000","msg":"Success","user_id":"2088000000000001","nick_name":"Display","avatar":"https://example.com/avatar.png"},"sign":"ignored"}`))
			require.NoError(t, err)
		default:
			require.FailNow(t, "unexpected method", r.Form.Get("method"))
		}
	}))
	t.Cleanup(server.Close)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	keyForms := map[string]string{
		"pem":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"base64": base64.StdEncoding.EncodeToString(der),
		"pkcs1":  base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key)),
	}
	for name, keyText := range keyForms {
		t.Run(name, func(t *testing.T) {
			methods = nil
			options := identity.SocialOAuthOptions{Provider: identity.SocialAlipay, ClientID: "app-fixture", ClientSecret: keyText}
			cfg, err := options.ProtocolOptions()
			require.NoError(t, err)
			require.Equal(t, "https://openauth.alipay.com/oauth2/publicAppAuthorize.htm", cfg.AuthorizeURL)
			require.Equal(t, "https://openapi.alipay.com/gateway.do", cfg.TokenURL)
			require.Equal(t, "https://openapi.alipay.com/gateway.do", cfg.UserInfoURL)
			require.Equal(t, "auth_user", cfg.Scopes)
			require.False(t, cfg.UsePKCE)
			cfg.TokenURL = server.URL
			cfg.UserInfoURL = server.URL
			profile, grant, err := resolveAlipay(context.Background(), cfg, options, "auth-code")
			require.NoError(t, err)
			require.Equal(t, "2088000000000001", profile.Subject)
			require.NotNil(t, grant)
			require.Equal(t, "access", grant.AccessToken)
			require.Equal(t, "refresh", grant.RefreshToken)
			require.False(t, grant.ExpiresAt.IsZero())
			require.Equal(t, "Display", profile.DisplayName)
			require.Equal(t, "https://example.com/avatar.png", profile.AvatarURL)
			require.Empty(t, profile.Email)
			require.Equal(t, []string{"alipay.system.oauth.token", "alipay.user.info.share"}, methods)
		})
	}
	for _, body := range []string{
		`{}`,
		`{"error_response":{"code":"40002","msg":"invalid auth_code"}}`,
		`{"alipay_user_info_share_response":{"code":"20001","user_id":"2088000000000001"}}`,
		`{"alipay_user_info_share_response":{"code":"10000","user_id":"sample"}}`,
		`invalid`,
	} {
		_, err := socialAlipayProfile([]byte(body))
		require.Error(t, err)
	}
	_, err = parseAlipayPrivateKey("not-a-key")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "not-a-key")
}

// TestSocialAlipayCertificateModeParams ensures certificate-mode serial
// numbers ride as signed gateway parameters under Alipay's parameter names.
func TestSocialAlipayCertificateModeParams(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var form url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		form = r.Form
		verifyAlipaySignature(t, r.Form, &key.PublicKey)
		_, err := w.Write([]byte(`{}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	options := identity.SocialOAuthOptions{
		Provider: identity.SocialAlipay, ClientID: "app-fixture",
		ClientSecret: base64.StdEncoding.EncodeToString(der),
		AppCertSN:    "app-sn-fixture", RootCertSN: "root-sn-fixture",
	}
	status, _, err := alipayGatewayCall(context.Background(), server.URL, options, "alipay.system.oauth.token", url.Values{"grant_type": {"authorization_code"}, "code": {"auth-code"}})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "app-sn-fixture", form.Get("app_cert_sn"))
	require.Equal(t, "root-sn-fixture", form.Get("alipay_root_cert_sn"))
}

// verifyAlipaySignature recomputes the gateway signing text from decoded form
// parameters and checks the RSA2 signature against the fixture public key.
func verifyAlipaySignature(t *testing.T, form url.Values, publicKey *rsa.PublicKey) {
	t.Helper()
	names := make([]string, 0, len(form))
	for name := range form {
		if name != "sign" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	pairs := make([]string, 0, len(names))
	for _, name := range names {
		pairs = append(pairs, name+"="+form.Get(name))
	}
	signature, err := base64.StdEncoding.DecodeString(form.Get("sign"))
	require.NoError(t, err)
	digest := sha256.Sum256([]byte(strings.Join(pairs, "&")))
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, digest[:], signature))
}
