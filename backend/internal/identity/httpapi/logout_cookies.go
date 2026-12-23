package httpapi

import (
	"github.com/gin-gonic/gin"
)

// logout_cookies.go expires pending-login, current-user binding, and provider
// callback cookies during logout. Cookie writers use provider-specific paths,
// so cleanup calls the same provider helpers with the request HTTPS decision
// to expire the browser values at their matching paths.

// ClearOAuthLoginCookies expires shared pending cookies and provider callback
// cookies, including Telegram, Discord, Gitee, GitLab, Microsoft, Feishu,
// and Alipay, for this browser. Secure attributes follow
// IsRequestHTTPS; provider helpers determine each cookie path and emit
// deletion headers.
func ClearOAuthLoginCookies(c *gin.Context) {
	secureCookie := IsRequestHTTPS(c)

	ClearOAuthPendingSessionCookie(c, secureCookie)
	ClearOAuthPendingBrowserCookie(c, secureCookie)
	ClearOAuthBindAccessTokenCookie(c, secureCookie)
	for _, provider := range []string{"telegram", "discord", "gitee", "gitlab", "microsoft", "feishu", "alipay"} {
		for _, field := range []string{"state", "verifier", "nonce", "intent", "target", "redirect", "callback"} {
			setSocialCookie(c, provider, field, "", -1)
		}
	}

	LinuxDoClearCookie(c, LinuxDoOAuthStateCookieName, secureCookie)
	LinuxDoClearCookie(c, LinuxDoOAuthVerifierCookie, secureCookie)
	LinuxDoClearCookie(c, LinuxDoOAuthRedirectCookie, secureCookie)
	LinuxDoClearCookie(c, LinuxDoOAuthIntentCookieName, secureCookie)
	LinuxDoClearCookie(c, LinuxDoOAuthBindUserCookieName, secureCookie)

	OIDCClearCookie(c, OidcOAuthStateCookieName, secureCookie)
	OIDCClearCookie(c, OidcOAuthVerifierCookie, secureCookie)
	OIDCClearCookie(c, OidcOAuthRedirectCookie, secureCookie)
	OIDCClearCookie(c, OidcOAuthNonceCookie, secureCookie)
	OIDCClearCookie(c, OidcOAuthIntentCookieName, secureCookie)
	OIDCClearCookie(c, OidcOAuthBindUserCookieName, secureCookie)

	WeChatClearCookie(c, WechatOAuthStateCookieName, secureCookie)
	WeChatClearCookie(c, WechatOAuthRedirectCookieName, secureCookie)
	WeChatClearCookie(c, WechatOAuthIntentCookieName, secureCookie)
	WeChatClearCookie(c, WechatOAuthModeCookieName, secureCookie)
	WeChatClearCookie(c, WechatOAuthBindUserCookieName, secureCookie)
}
