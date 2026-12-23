package identity

import (
	"strconv"
	"strings"

	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
)

// social_settings.go prepares runtime Telegram, Discord, Gitee, GitLab, Microsoft, Feishu, and Alipay settings and their
// administrator views. Credentials remain available only in internal snapshots
// and submitted updates; response views replace each secret with a presence flag.
// Blank submitted secrets retain stored credentials, while an empty callback
// selects the public request origin during authorization start.
//
// Partial updates are checked against the stored values after field-presence
// filtering. Enabling a provider therefore requires its effective client ID and
// secret even when those fields were saved in earlier requests. Disabling another
// provider or changing unrelated settings does not force incomplete drafts to
// become valid. Fixed protocol endpoints remain outside administrator configuration.

// SocialOAuthSettings carries runtime provider settings through internal administrator snapshots.
type SocialOAuthSettings struct {
	TelegramOAuthEnabled  bool   `json:"telegram_oauth_enabled"`   // Telegram login switch
	TelegramOAuthClientID string `json:"telegram_oauth_client_id"` // Telegram authorization client ID
	// TelegramOAuthClientSecret stays server-side; blank update text retains the
	// saved credential, and response serialization uses SocialOAuthView instead.
	TelegramOAuthClientSecret string `json:"telegram_oauth_client_secret"`
	TelegramOAuthRedirectURL  string `json:"telegram_oauth_redirect_url"` // optional registered backend callback
	DiscordOAuthEnabled       bool   `json:"discord_oauth_enabled"`       // Discord login switch
	DiscordOAuthClientID      string `json:"discord_oauth_client_id"`     // Discord authorization client ID
	// DiscordOAuthClientSecret stays server-side; blank update text retains the
	// saved credential, and response serialization uses SocialOAuthView instead.
	DiscordOAuthClientSecret string `json:"discord_oauth_client_secret"`
	DiscordOAuthRedirectURL  string `json:"discord_oauth_redirect_url"` // optional registered backend callback
	GiteeOAuthEnabled        bool   `json:"gitee_oauth_enabled"`        // Gitee login switch
	GiteeOAuthClientID       string `json:"gitee_oauth_client_id"`      // Gitee authorization client ID
	// GiteeOAuthClientSecret stays server-side; blank update text retains the
	// saved credential, and response serialization uses SocialOAuthView instead.
	GiteeOAuthClientSecret string `json:"gitee_oauth_client_secret"`
	GiteeOAuthRedirectURL  string `json:"gitee_oauth_redirect_url"` // optional registered backend callback
	GitLabOAuthEnabled     bool   `json:"gitlab_oauth_enabled"`     // GitLab login switch
	GitLabOAuthClientID    string `json:"gitlab_oauth_client_id"`   // GitLab authorization client ID
	// GitLabOAuthClientSecret stays server-side; blank update text retains the
	// saved credential, and response serialization uses SocialOAuthView instead.
	GitLabOAuthClientSecret string `json:"gitlab_oauth_client_secret"`
	GitLabOAuthRedirectURL  string `json:"gitlab_oauth_redirect_url"` // optional registered backend callback
	MicrosoftOAuthEnabled   bool   `json:"microsoft_oauth_enabled"`   // Microsoft login switch
	MicrosoftOAuthClientID  string `json:"microsoft_oauth_client_id"` // Microsoft authorization client ID
	// MicrosoftOAuthClientSecret stays server-side; blank update text retains the
	// saved credential, and response serialization uses SocialOAuthView instead.
	MicrosoftOAuthClientSecret string `json:"microsoft_oauth_client_secret"`
	MicrosoftOAuthRedirectURL  string `json:"microsoft_oauth_redirect_url"` // optional registered backend callback
	FeishuOAuthEnabled         bool   `json:"feishu_oauth_enabled"`         // Feishu login switch
	FeishuOAuthClientID        string `json:"feishu_oauth_client_id"`       // Feishu authorization client ID
	// FeishuOAuthClientSecret stays server-side; blank update text retains the
	// saved credential, and response serialization uses SocialOAuthView instead.
	FeishuOAuthClientSecret string `json:"feishu_oauth_client_secret"`
	FeishuOAuthRedirectURL  string `json:"feishu_oauth_redirect_url"` // optional registered backend callback
	AlipayOAuthEnabled      bool   `json:"alipay_oauth_enabled"`      // Alipay login switch
	AlipayOAuthClientID     string `json:"alipay_oauth_client_id"`    // Alipay application ID (app_id)
	// AlipayOAuthClientSecret holds the RSA2 application private key (PEM or
	// base64) server-side; blank update text retains it, and response
	// serialization uses SocialOAuthView instead.
	AlipayOAuthClientSecret string `json:"alipay_oauth_client_secret"`
	AlipayOAuthRedirectURL  string `json:"alipay_oauth_redirect_url"` // optional registered backend callback
	// AlipayOAuthAppCertSN and AlipayOAuthRootCertSN select certificate signing
	// mode; both empty keeps key mode, exactly one set is invalid.
	AlipayOAuthAppCertSN  string `json:"alipay_oauth_app_cert_sn"`  // application certificate SN (app_cert_sn)
	AlipayOAuthRootCertSN string `json:"alipay_oauth_root_cert_sn"` // Alipay root certificate SN (alipay_root_cert_sn)
}

// SocialOAuthView exposes editable provider configuration without returning client secrets.
type SocialOAuthView struct {
	TelegramOAuthEnabled                 bool   `json:"telegram_oauth_enabled"`                   // Telegram login switch
	TelegramOAuthClientID                string `json:"telegram_oauth_client_id"`                 // Telegram authorization client ID
	TelegramOAuthClientSecretConfigured  bool   `json:"telegram_oauth_client_secret_configured"`  // saved credential presence
	TelegramOAuthRedirectURL             string `json:"telegram_oauth_redirect_url"`              // optional registered backend callback
	DiscordOAuthEnabled                  bool   `json:"discord_oauth_enabled"`                    // Discord login switch
	DiscordOAuthClientID                 string `json:"discord_oauth_client_id"`                  // Discord authorization client ID
	DiscordOAuthClientSecretConfigured   bool   `json:"discord_oauth_client_secret_configured"`   // saved credential presence
	DiscordOAuthRedirectURL              string `json:"discord_oauth_redirect_url"`               // optional registered backend callback
	GiteeOAuthEnabled                    bool   `json:"gitee_oauth_enabled"`                      // Gitee login switch
	GiteeOAuthClientID                   string `json:"gitee_oauth_client_id"`                    // Gitee authorization client ID
	GiteeOAuthClientSecretConfigured     bool   `json:"gitee_oauth_client_secret_configured"`     // saved credential presence
	GiteeOAuthRedirectURL                string `json:"gitee_oauth_redirect_url"`                 // optional registered backend callback
	GitLabOAuthEnabled                   bool   `json:"gitlab_oauth_enabled"`                     // GitLab login switch
	GitLabOAuthClientID                  string `json:"gitlab_oauth_client_id"`                   // GitLab authorization client ID
	GitLabOAuthClientSecretConfigured    bool   `json:"gitlab_oauth_client_secret_configured"`    // saved credential presence
	GitLabOAuthRedirectURL               string `json:"gitlab_oauth_redirect_url"`                // optional registered backend callback
	MicrosoftOAuthEnabled                bool   `json:"microsoft_oauth_enabled"`                  // Microsoft login switch
	MicrosoftOAuthClientID               string `json:"microsoft_oauth_client_id"`                // Microsoft authorization client ID
	MicrosoftOAuthClientSecretConfigured bool   `json:"microsoft_oauth_client_secret_configured"` // saved credential presence
	MicrosoftOAuthRedirectURL            string `json:"microsoft_oauth_redirect_url"`             // optional registered backend callback
	FeishuOAuthEnabled                   bool   `json:"feishu_oauth_enabled"`                     // Feishu login switch
	FeishuOAuthClientID                  string `json:"feishu_oauth_client_id"`                   // Feishu authorization client ID
	FeishuOAuthClientSecretConfigured    bool   `json:"feishu_oauth_client_secret_configured"`    // saved credential presence
	FeishuOAuthRedirectURL               string `json:"feishu_oauth_redirect_url"`                // optional registered backend callback
	AlipayOAuthEnabled                   bool   `json:"alipay_oauth_enabled"`                     // Alipay login switch
	AlipayOAuthClientID                  string `json:"alipay_oauth_client_id"`                   // Alipay application ID (app_id)
	AlipayOAuthClientSecretConfigured    bool   `json:"alipay_oauth_client_secret_configured"`    // saved credential presence
	AlipayOAuthRedirectURL               string `json:"alipay_oauth_redirect_url"`                // optional registered backend callback
	AlipayOAuthAppCertSN                 string `json:"alipay_oauth_app_cert_sn"`                 // application certificate SN (app_cert_sn)
	AlipayOAuthRootCertSN                string `json:"alipay_oauth_root_cert_sn"`                // Alipay root certificate SN (alipay_root_cert_sn)
}

// SocialOAuthSettingsFromValues reads stored social credentials without startup fallbacks.
// Missing switches remain disabled, and credential whitespace is removed. This
// internal value must pass through PublicView before entering an administrator response.
func SocialOAuthSettingsFromValues(values map[string]string) SocialOAuthSettings {
	return SocialOAuthSettings{
		TelegramOAuthEnabled:       values["telegram_oauth_enabled"] == "true",
		TelegramOAuthClientID:      strings.TrimSpace(values["telegram_oauth_client_id"]),
		TelegramOAuthClientSecret:  strings.TrimSpace(values["telegram_oauth_client_secret"]),
		TelegramOAuthRedirectURL:   strings.TrimSpace(values["telegram_oauth_redirect_url"]),
		DiscordOAuthEnabled:        values["discord_oauth_enabled"] == "true",
		DiscordOAuthClientID:       strings.TrimSpace(values["discord_oauth_client_id"]),
		DiscordOAuthClientSecret:   strings.TrimSpace(values["discord_oauth_client_secret"]),
		DiscordOAuthRedirectURL:    strings.TrimSpace(values["discord_oauth_redirect_url"]),
		GiteeOAuthEnabled:          values["gitee_oauth_enabled"] == "true",
		GiteeOAuthClientID:         strings.TrimSpace(values["gitee_oauth_client_id"]),
		GiteeOAuthClientSecret:     strings.TrimSpace(values["gitee_oauth_client_secret"]),
		GiteeOAuthRedirectURL:      strings.TrimSpace(values["gitee_oauth_redirect_url"]),
		GitLabOAuthEnabled:         values["gitlab_oauth_enabled"] == "true",
		GitLabOAuthClientID:        strings.TrimSpace(values["gitlab_oauth_client_id"]),
		GitLabOAuthClientSecret:    strings.TrimSpace(values["gitlab_oauth_client_secret"]),
		GitLabOAuthRedirectURL:     strings.TrimSpace(values["gitlab_oauth_redirect_url"]),
		MicrosoftOAuthEnabled:      values["microsoft_oauth_enabled"] == "true",
		MicrosoftOAuthClientID:     strings.TrimSpace(values["microsoft_oauth_client_id"]),
		MicrosoftOAuthClientSecret: strings.TrimSpace(values["microsoft_oauth_client_secret"]),
		MicrosoftOAuthRedirectURL:  strings.TrimSpace(values["microsoft_oauth_redirect_url"]),
		FeishuOAuthEnabled:         values["feishu_oauth_enabled"] == "true",
		FeishuOAuthClientID:        strings.TrimSpace(values["feishu_oauth_client_id"]),
		FeishuOAuthClientSecret:    strings.TrimSpace(values["feishu_oauth_client_secret"]),
		FeishuOAuthRedirectURL:     strings.TrimSpace(values["feishu_oauth_redirect_url"]),
		AlipayOAuthEnabled:         values["alipay_oauth_enabled"] == "true",
		AlipayOAuthClientID:        strings.TrimSpace(values["alipay_oauth_client_id"]),
		AlipayOAuthClientSecret:    strings.TrimSpace(values["alipay_oauth_client_secret"]),
		AlipayOAuthRedirectURL:     strings.TrimSpace(values["alipay_oauth_redirect_url"]),
		AlipayOAuthAppCertSN:       strings.TrimSpace(values["alipay_oauth_app_cert_sn"]),
		AlipayOAuthRootCertSN:      strings.TrimSpace(values["alipay_oauth_root_cert_sn"]),
	}
}

// PublicView replaces internal social client secrets with configuration presence flags.
func (s SocialOAuthSettings) PublicView() SocialOAuthView {
	return SocialOAuthView{
		TelegramOAuthEnabled:                 s.TelegramOAuthEnabled,
		TelegramOAuthClientID:                s.TelegramOAuthClientID,
		TelegramOAuthClientSecretConfigured:  s.TelegramOAuthClientSecret != "",
		TelegramOAuthRedirectURL:             s.TelegramOAuthRedirectURL,
		DiscordOAuthEnabled:                  s.DiscordOAuthEnabled,
		DiscordOAuthClientID:                 s.DiscordOAuthClientID,
		DiscordOAuthClientSecretConfigured:   s.DiscordOAuthClientSecret != "",
		DiscordOAuthRedirectURL:              s.DiscordOAuthRedirectURL,
		GiteeOAuthEnabled:                    s.GiteeOAuthEnabled,
		GiteeOAuthClientID:                   s.GiteeOAuthClientID,
		GiteeOAuthClientSecretConfigured:     s.GiteeOAuthClientSecret != "",
		GiteeOAuthRedirectURL:                s.GiteeOAuthRedirectURL,
		GitLabOAuthEnabled:                   s.GitLabOAuthEnabled,
		GitLabOAuthClientID:                  s.GitLabOAuthClientID,
		GitLabOAuthClientSecretConfigured:    s.GitLabOAuthClientSecret != "",
		GitLabOAuthRedirectURL:               s.GitLabOAuthRedirectURL,
		MicrosoftOAuthEnabled:                s.MicrosoftOAuthEnabled,
		MicrosoftOAuthClientID:               s.MicrosoftOAuthClientID,
		MicrosoftOAuthClientSecretConfigured: s.MicrosoftOAuthClientSecret != "",
		MicrosoftOAuthRedirectURL:            s.MicrosoftOAuthRedirectURL,
		FeishuOAuthEnabled:                   s.FeishuOAuthEnabled,
		FeishuOAuthClientID:                  s.FeishuOAuthClientID,
		FeishuOAuthClientSecretConfigured:    s.FeishuOAuthClientSecret != "",
		FeishuOAuthRedirectURL:               s.FeishuOAuthRedirectURL,
		AlipayOAuthEnabled:                   s.AlipayOAuthEnabled,
		AlipayOAuthClientID:                  s.AlipayOAuthClientID,
		AlipayOAuthClientSecretConfigured:    s.AlipayOAuthClientSecret != "",
		AlipayOAuthRedirectURL:               s.AlipayOAuthRedirectURL,
		AlipayOAuthAppCertSN:                 s.AlipayOAuthAppCertSN,
		AlipayOAuthRootCertSN:                s.AlipayOAuthRootCertSN,
	}
}

// appendUpdates prepares social fields while preserving previously saved blank-secret inputs.
// Callers apply their submitted-field filter before saving this map. Empty
// callback text is a meaningful update that selects automatic callback construction.
func (s SocialOAuthSettings) appendUpdates(updates map[string]string) {
	updates["telegram_oauth_enabled"] = strconv.FormatBool(s.TelegramOAuthEnabled)
	updates["telegram_oauth_client_id"] = strings.TrimSpace(s.TelegramOAuthClientID)
	updates["telegram_oauth_redirect_url"] = strings.TrimSpace(s.TelegramOAuthRedirectURL)
	updates["discord_oauth_enabled"] = strconv.FormatBool(s.DiscordOAuthEnabled)
	updates["discord_oauth_client_id"] = strings.TrimSpace(s.DiscordOAuthClientID)
	updates["discord_oauth_redirect_url"] = strings.TrimSpace(s.DiscordOAuthRedirectURL)
	updates["gitee_oauth_enabled"] = strconv.FormatBool(s.GiteeOAuthEnabled)
	updates["gitee_oauth_client_id"] = strings.TrimSpace(s.GiteeOAuthClientID)
	updates["gitee_oauth_redirect_url"] = strings.TrimSpace(s.GiteeOAuthRedirectURL)
	updates["gitlab_oauth_enabled"] = strconv.FormatBool(s.GitLabOAuthEnabled)
	updates["gitlab_oauth_client_id"] = strings.TrimSpace(s.GitLabOAuthClientID)
	updates["gitlab_oauth_redirect_url"] = strings.TrimSpace(s.GitLabOAuthRedirectURL)
	updates["microsoft_oauth_enabled"] = strconv.FormatBool(s.MicrosoftOAuthEnabled)
	updates["microsoft_oauth_client_id"] = strings.TrimSpace(s.MicrosoftOAuthClientID)
	updates["microsoft_oauth_redirect_url"] = strings.TrimSpace(s.MicrosoftOAuthRedirectURL)
	updates["feishu_oauth_enabled"] = strconv.FormatBool(s.FeishuOAuthEnabled)
	updates["feishu_oauth_client_id"] = strings.TrimSpace(s.FeishuOAuthClientID)
	updates["feishu_oauth_redirect_url"] = strings.TrimSpace(s.FeishuOAuthRedirectURL)
	updates["alipay_oauth_enabled"] = strconv.FormatBool(s.AlipayOAuthEnabled)
	updates["alipay_oauth_client_id"] = strings.TrimSpace(s.AlipayOAuthClientID)
	updates["alipay_oauth_redirect_url"] = strings.TrimSpace(s.AlipayOAuthRedirectURL)
	updates["alipay_oauth_app_cert_sn"] = strings.TrimSpace(s.AlipayOAuthAppCertSN)
	updates["alipay_oauth_root_cert_sn"] = strings.TrimSpace(s.AlipayOAuthRootCertSN)
	if secret := strings.TrimSpace(s.TelegramOAuthClientSecret); secret != "" {
		updates["telegram_oauth_client_secret"] = secret
	}
	if secret := strings.TrimSpace(s.DiscordOAuthClientSecret); secret != "" {
		updates["discord_oauth_client_secret"] = secret
	}
	if secret := strings.TrimSpace(s.GiteeOAuthClientSecret); secret != "" {
		updates["gitee_oauth_client_secret"] = secret
	}
	if secret := strings.TrimSpace(s.GitLabOAuthClientSecret); secret != "" {
		updates["gitlab_oauth_client_secret"] = secret
	}
	if secret := strings.TrimSpace(s.MicrosoftOAuthClientSecret); secret != "" {
		updates["microsoft_oauth_client_secret"] = secret
	}
	if secret := strings.TrimSpace(s.FeishuOAuthClientSecret); secret != "" {
		updates["feishu_oauth_client_secret"] = secret
	}
	if secret := strings.TrimSpace(s.AlipayOAuthClientSecret); secret != "" {
		updates["alipay_oauth_client_secret"] = secret
	}
}

// validateSocialOAuthUpdates checks effective credentials after submitted-field filtering.
// Only touched providers are checked. A disabled provider may retain incomplete
// credentials, but any explicit callback must satisfy the public HTTPS policy.
//
// Each selected value overrides its saved counterpart before validation, so a
// request cannot enable a provider by omitting its required credentials or erase
// a live client ID while leaving it enabled. Secret preservation has already
// removed blank secrets from updates; those entries consequently use storage.
func validateSocialOAuthUpdates(updates, current map[string]string) error {
	for _, provider := range []string{SocialTelegram, SocialDiscord, SocialGitee, SocialGitLab, SocialMicrosoft, SocialFeishu, SocialAlipay} {
		prefix := provider + "_oauth_"
		fields := []string{"enabled", "client_id", "client_secret", "redirect_url"}
		if provider == SocialAlipay {
			fields = append(fields, "app_cert_sn", "root_cert_sn")
		}
		effective := make(map[string]string, len(fields))
		touched := false
		for _, field := range fields {
			key := prefix + field
			effective[field] = current[key]
			if value, ok := updates[key]; ok {
				effective[field] = value
				touched = true
			}
		}
		if !touched {
			continue
		}
		if callback := effective["redirect_url"]; callback != "" && !SocialOAuthRedirectAllowed(callback) {
			return apperror.BadRequest("OAUTH_CONFIG_INVALID", provider+" callback must be an absolute HTTPS URL")
		}
		if effective["enabled"] == "true" && (strings.TrimSpace(effective["client_id"]) == "" || strings.TrimSpace(effective["client_secret"]) == "") {
			return apperror.BadRequest("OAUTH_CONFIG_INVALID", provider+" client ID and client secret are required when enabled")
		}
		if provider == SocialAlipay {
			appSN := strings.TrimSpace(effective["app_cert_sn"])
			rootSN := strings.TrimSpace(effective["root_cert_sn"])
			if (appSN == "") != (rootSN == "") {
				return apperror.BadRequest("OAUTH_CONFIG_INVALID", "alipay app_cert_sn and root_cert_sn must be configured together for certificate mode")
			}
		}
	}
	return nil
}

// SocialOAuthPublicEnabled reports readiness without disclosing a provider's credentials.
// Missing or incomplete settings hide the browser button. An automatic callback
// remains valid here because the start handler validates the actual public origin.
func SocialOAuthPublicEnabled(values map[string]string, provider string) bool {
	prefix := provider + "_oauth_"
	callback := strings.TrimSpace(values[prefix+"redirect_url"])
	if provider == SocialAlipay {
		appSN := strings.TrimSpace(values[prefix+"app_cert_sn"])
		rootSN := strings.TrimSpace(values[prefix+"root_cert_sn"])
		if (appSN == "") != (rootSN == "") {
			return false
		}
	}
	return values[prefix+"enabled"] == "true" &&
		strings.TrimSpace(values[prefix+"client_id"]) != "" &&
		strings.TrimSpace(values[prefix+"client_secret"]) != "" &&
		(callback == "" || SocialOAuthRedirectAllowed(callback))
}
