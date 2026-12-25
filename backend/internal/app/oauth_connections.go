package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/config"
	"github.com/TokenFlux/TokenRouter/internal/identity"
	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/oauthconnections"
	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
	"github.com/TokenFlux/TokenRouter/internal/settings"
)

// oauth_connections.go assembles the OAuth connection center: it adapts the
// oauthconnections catalog and encrypted vault to identity's capability
// connect contract, serves the signed-in user's connection list, revocation,
// notification preferences, and read-only Google Calendar view, and sends
// notifications to bound Discord/Telegram/Feishu accounts. Feature flags are read from settings on
// every request so an admin toggle takes effect without a restart; absent
// settings mean the feature and every catalog capability are on, except
// Alipay periodic deduction, which additionally needs platform approval and
// therefore stays off until both an explicit flag and that approval exist.
// Only an explicit "false" setting disables anything.

// oauthConnectionConsentVersion identifies the consent text capability
// connects are recorded under; bump it when that text changes materially.
const oauthConnectionConsentVersion = "oauth-connections-v1"

// oauthNotificationKeys are the per-user notification toggles the profile
// connection center renders, in display order.
var oauthNotificationKeys = []string{"announcements", "balance", "security"}

// oauthSettingsStore is the settings surface the connection service reads
// and writes: flag and bot-token reads plus per-user preference writes.
type oauthSettingsStore interface {
	GetMultiple(ctx context.Context, keys []string) (map[string]string, error)
	GetValue(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}

// oauthConnectionService owns connection-center state for one deployment.
// The vault is rebuilt per request from current flags; the store, settings,
// and encryptor are shared. A nil encryptor (no configured deployment key)
// makes grant saves fail closed while listing and revocation keep working.
type oauthConnectionService struct {
	store    oauthconnections.Store // connection records and audit trail
	settings oauthSettingsStore     // flags, bot tokens, notification prefs
	enc      oauthconnections.Encryptor
	// subjectLookup resolves the bound external subject for notifications;
	// production reads auth_identities, tests substitute a fake.
	subjectLookup func(ctx context.Context, userID int64, provider string) (string, error)
	// notifierFactory builds a sender for one provider from its bot or
	// tenant token; tests substitute a recording fake.
	notifierFactory func(provider, token string) (oauthconnections.Notifier, error)
	// googleCalendarFactory builds the read-only Google Calendar client for
	// the in-site calendar view; tests substitute a fake. This is the only
	// production path that reads Google Calendar data, and it serves the
	// signed-in user in the connection center, never a model or MCP client.
	googleCalendarFactory func(token string) (googleCalendarReader, error)
	// httpClient and feishuBase serve the Feishu tenant-token exchange.
	httpClient *http.Client
	feishuBase string
}

// googleCalendarReader is the Google Calendar surface the connection
// center's read-only calendar view uses.
type googleCalendarReader interface {
	ListEvents(ctx context.Context, calendarID string, timeMin, timeMax time.Time, limit int) ([]oauthconnections.CalendarEvent, error)
}

// defaultGoogleCalendarReader builds the production Google client. Only
// its calendar listing is reachable through googleCalendarReader, so Drive
// data has no consumer in the connection center.
func defaultGoogleCalendarReader(token string) (googleCalendarReader, error) {
	return oauthconnections.NewGoogleClient(token)
}

// provideOAuthConnections constructs the connection service from shared
// storage, settings, and encryption. When the deployment secret key is not
// configured the encryptor is dropped, matching MCP token issuance, so
// grants are never stored under an ephemeral key that a restart would lose.
func provideOAuthConnections(db *sql.DB, store *settings.Store, cipher identity.SecretEncryptor, cfg *config.Config) *oauthConnectionService {
	var enc oauthconnections.Encryptor
	if cfg != nil && cfg.Security.SecretEncryptionKeyConfigured && cipher != nil {
		enc = cipher
	}
	return &oauthConnectionService{
		store:    oauthconnections.PostgresStore{DB: db},
		settings: store,
		enc:      enc,
		subjectLookup: func(ctx context.Context, userID int64, provider string) (string, error) {
			var subject string
			err := db.QueryRowContext(ctx, `
SELECT provider_subject FROM auth_identities
WHERE user_id=$1 AND provider_type=$2 ORDER BY updated_at DESC LIMIT 1`,
				userID, provider).Scan(&subject)
			return subject, err
		},
		notifierFactory:       defaultOAuthNotifier,
		googleCalendarFactory: defaultGoogleCalendarReader,
		httpClient:            &http.Client{Timeout: 15 * time.Second},
		feishuBase:            "https://open.feishu.cn",
	}
}

// defaultOAuthNotifier builds the production sender for a notify provider.
func defaultOAuthNotifier(provider, token string) (oauthconnections.Notifier, error) {
	switch provider {
	case "discord":
		return oauthconnections.NewDiscordNotifier(token)
	case "telegram":
		return oauthconnections.NewTelegramNotifier(token)
	case "feishu":
		return oauthconnections.NewFeishuNotifier(token)
	}
	return nil, fmt.Errorf("oauth connections: notifications are not supported for provider %q", provider)
}

// flagSettingKeys lists every settings key flags() consults: the master
// switch plus both spellings of each catalog capability flag.
func flagSettingKeys() []string {
	keys := []string{"oauth_connections_enabled"}
	for _, capability := range oauthconnections.Catalog {
		keys = append(keys, oauthconnections.CapabilityFlagKeys(capability.Provider, capability.Key)...)
	}
	return keys
}

// flags resolves current feature flags from settings. Absent settings
// default the feature and each capability on, except capabilities that
// require platform approval (Alipay periodic deduction), which default
// off; an explicit "false" disables and an explicit "true" enables, with
// the colon key spelling winning over the underscore spelling. A settings
// read failure is returned so callers fail closed instead of guessing.
func (s *oauthConnectionService) flags(ctx context.Context) (oauthconnections.Flags, error) {
	values, err := s.settings.GetMultiple(ctx, flagSettingKeys())
	if err != nil {
		return oauthconnections.Flags{}, err
	}
	flags := oauthconnections.Flags{Enabled: true, Capability: map[string]bool{}}
	if value, ok := values["oauth_connections_enabled"]; ok {
		flags.Enabled = value != "false"
	}
	explicit := oauthconnections.FlagsFromSettings(values).Capability
	for _, capability := range oauthconnections.Catalog {
		name := capability.Provider + ":" + capability.Key
		if value, ok := explicit[name]; ok {
			flags.Capability[name] = value
		} else {
			flags.Capability[name] = !capability.RequiresPlatformApproval
		}
	}
	return flags, nil
}

// vault builds a per-request vault carrying the flags current right now,
// so flag changes apply to the very next save, load, or revoke.
func (s *oauthConnectionService) vault(ctx context.Context) (*oauthconnections.Vault, oauthconnections.Flags, error) {
	flags, err := s.flags(ctx)
	if err != nil {
		return nil, oauthconnections.Flags{}, err
	}
	return oauthconnections.NewVault(s.store, s.enc, flags), flags, nil
}

// catalogCapability finds one catalog entry by provider and key.
func catalogCapability(provider, key string) (oauthconnections.Capability, bool) {
	for _, capability := range oauthconnections.Catalog {
		if capability.Provider == provider && capability.Key == key {
			return capability, true
		}
	}
	return oauthconnections.Capability{}, false
}

// capabilityScopes returns the incremental scopes a connect requests.
// Microsoft additionally needs offline_access or Graph issues no refresh
// token and the connection dies with the first access token.
func capabilityScopes(capability oauthconnections.Capability) []string {
	scopes := slices.Clone(capability.Scopes)
	if capability.Provider == "microsoft" && !slices.Contains(scopes, "offline_access") {
		scopes = append(scopes, "offline_access")
	}
	return scopes
}

// ResolveOAuthCapability implements identity.OAuthCapabilityResolver: it
// admits a capability connect only when the catalog entry exists and
// current flags allow it, returning the incremental scopes to request.
// Platform-approval capabilities are never admitted here because no
// approval is recorded yet.
func (s *oauthConnectionService) ResolveOAuthCapability(ctx context.Context, userID int64, provider, capability string) (identity.OAuthCapabilityConsent, error) {
	entry, ok := catalogCapability(provider, capability)
	if !ok {
		return identity.OAuthCapabilityConsent{}, identity.ErrOAuthCapabilityInvalid
	}
	flags, err := s.flags(ctx)
	if err != nil {
		return identity.OAuthCapabilityConsent{}, err
	}
	if !flags.Allowed(entry, false) {
		return identity.OAuthCapabilityConsent{}, identity.ErrOAuthCapabilityInvalid
	}
	return identity.OAuthCapabilityConsent{
		Provider: provider, Capability: capability,
		Scopes: capabilityScopes(entry), ConsentVersion: oauthConnectionConsentVersion,
		UserID: userID,
	}, nil
}

// SaveOAuthConnectionGrant implements identity.OAuthConnectionVault. It
// merges the new capability and scopes into any active grant for the same
// provider subject, so connecting a second capability never drops the
// first, and it retains the stored refresh token when the provider issued
// none this time. A grant for a different subject starts fresh.
func (s *oauthConnectionService) SaveOAuthConnectionGrant(ctx context.Context, grant identity.OAuthConnectionGrant) error {
	entry, ok := catalogCapability(grant.Provider, grant.Capability)
	if !ok {
		return identity.ErrOAuthCapabilityInvalid
	}
	vault, flags, err := s.vault(ctx)
	if err != nil {
		return err
	}
	if !flags.Allowed(entry, false) {
		return identity.ErrOAuthCapabilityInvalid
	}
	capabilities := []string{grant.Capability}
	scopes := capabilityScopes(oauthconnections.Capability{Provider: grant.Provider, Scopes: grant.Scopes})
	refreshToken := grant.Grant.RefreshToken
	if existing, err := s.store.Get(ctx, grant.UserID, grant.Provider); err == nil &&
		existing.Status == "active" && existing.ProviderSubject == grant.ProviderSubject {
		capabilities = identity.MergeOAuthScopes(strings.Fields(existing.Capabilities), capabilities)
		scopes = identity.MergeOAuthScopes(strings.Fields(existing.Scopes), scopes)
		if refreshToken == "" {
			// Reuse the stored refresh token; a decrypt failure here must
			// not block saving the fresh access token, so it only loses
			// the retained token.
			if prior, err := vault.LoadGrantForRefresh(ctx, grant.UserID, grant.Provider, ""); err == nil {
				refreshToken = prior.RefreshToken
			}
		}
	}
	return vault.SaveGrant(ctx, oauthconnections.Grant{
		UserID: grant.UserID, Provider: grant.Provider, ProviderSubject: grant.ProviderSubject,
		Scopes: scopes, Capabilities: capabilities,
		AccessToken: grant.Grant.AccessToken, RefreshToken: refreshToken,
		ExpiresAt: grant.Grant.ExpiresAt, ConsentVersion: grant.ConsentVersion,
	})
}

// ConnectedFlags exposes current flags to the workspace MCP connected
// tools, which check them before listing or calling a tool.
func (s *oauthConnectionService) ConnectedFlags(ctx context.Context) (oauthconnections.Flags, error) {
	return s.flags(ctx)
}

// ConnectedHasCapability reports whether the user holds an active,
// unexpired grant consented for the capability. A missing connection is
// false, not an error, so tool listing can filter quietly.
func (s *oauthConnectionService) ConnectedHasCapability(ctx context.Context, userID int64, provider, capability string) (bool, error) {
	vault, _, err := s.vault(ctx)
	if err != nil {
		return false, err
	}
	ok, err := vault.HasCapability(ctx, userID, provider, capability)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// ConnectedLoadGrant decrypts the grant for one authorized MCP tool call;
// the vault audits the use and fails closed on revoked or expired grants.
func (s *oauthConnectionService) ConnectedLoadGrant(ctx context.Context, userID int64, provider, capability string) (oauthconnections.Grant, error) {
	vault, _, err := s.vault(ctx)
	if err != nil {
		return oauthconnections.Grant{}, err
	}
	return vault.LoadGrant(ctx, userID, provider, capability)
}

// ConnectedAudit records one MCP connected-tool action in the connection
// audit trail alongside the vault's own grant-use entries.
func (s *oauthConnectionService) ConnectedAudit(ctx context.Context, userID int64, provider, action, detail string) error {
	return s.store.Audit(ctx, nil, userID, provider, action, detail)
}

// registerOAuthConnectionRoutes mounts the connection center under the
// authenticated user group. Registration itself touches no service state,
// so route inventory assembly with a nil service stays safe.
func (s *oauthConnectionService) registerOAuthConnectionRoutes(group *gin.RouterGroup) {
	group.GET("/user/oauth-connections", s.listConnections)
	group.GET("/user/oauth-connections/google/calendar", s.googleCalendarEvents)
	group.DELETE("/user/oauth-connections/:provider", s.revokeConnection)
	group.PUT("/user/oauth-connections/notifications", s.updateNotificationPreference)
	group.POST("/user/oauth-connections/notifications/test", s.testNotification)
}

// oauthConnectionUser resolves the signed-in user or writes the 401.
func oauthConnectionUser(c *gin.Context) (int64, bool) {
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		httpx.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}

// notificationPreferenceKey is the settings key holding one user's toggle.
func notificationPreferenceKey(userID int64, key string) string {
	return "oauth_notify_" + strconv.FormatInt(userID, 10) + "_" + key
}

// notificationPreferences reads the user's toggles; unset keys are off,
// so notifications stay opt-in until the user enables one.
func (s *oauthConnectionService) notificationPreferences(ctx context.Context, userID int64) ([]gin.H, error) {
	keys := make([]string, 0, len(oauthNotificationKeys))
	for _, key := range oauthNotificationKeys {
		keys = append(keys, notificationPreferenceKey(userID, key))
	}
	values, err := s.settings.GetMultiple(ctx, keys)
	if err != nil {
		return nil, err
	}
	prefs := make([]gin.H, 0, len(oauthNotificationKeys))
	for _, key := range oauthNotificationKeys {
		prefs = append(prefs, gin.H{"key": key, "enabled": values[notificationPreferenceKey(userID, key)] == "true"})
	}
	return prefs, nil
}

// listConnections returns the catalog with per-capability enabled and
// consented state, the user's active connections, and notification
// preferences, in the shape the profile connection center consumes.
func (s *oauthConnectionService) listConnections(c *gin.Context) {
	userID, ok := oauthConnectionUser(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	vault, flags, err := s.vault(ctx)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load OAuth connections")
		return
	}
	summaries, err := vault.List(ctx, userID)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load OAuth connections")
		return
	}
	connections := make([]gin.H, 0, len(summaries))
	consented := map[string]bool{}
	for _, summary := range summaries {
		if summary.Status != "active" {
			continue
		}
		status := "active"
		if summary.Expired {
			status = "expired"
		} else {
			for _, capability := range summary.Capabilities {
				consented[summary.Provider+":"+capability] = true
			}
		}
		capabilities := summary.Capabilities
		if capabilities == nil {
			capabilities = []string{}
		}
		scopes := summary.Scopes
		if scopes == nil {
			scopes = []string{}
		}
		connection := gin.H{
			"provider": summary.Provider, "status": status,
			"capabilities": capabilities, "scopes": scopes,
		}
		if summary.TokenExpiresAt != nil {
			connection["token_expires_at"] = summary.TokenExpiresAt.Format(time.RFC3339)
		}
		connections = append(connections, connection)
	}
	catalog := make([]gin.H, 0, len(oauthconnections.Catalog))
	for _, capability := range oauthconnections.Catalog {
		catalog = append(catalog, gin.H{
			"provider": capability.Provider, "key": capability.Key,
			"description": capability.Description,
			"enabled":     flags.Allowed(capability, false),
			"consented":   consented[capability.Provider+":"+capability.Key],
			"scopes":      capabilityScopes(capability),
		})
	}
	prefs, err := s.notificationPreferences(ctx, userID)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load OAuth connections")
		return
	}
	httpx.Success(c, gin.H{
		"enabled": flags.Enabled, "catalog": catalog,
		"connections": connections, "notifications": prefs,
	})
}

// googleCalendarEvents returns the signed-in user's own Google Calendar
// events for the connection center's read-only list. This endpoint is the
// sole consumer of the google calendar.read capability: Google user data
// is shown to its owner in the browser and is never exposed to MCP tools
// or model agents, per the Google API Services User Data Policy (Limited
// Use). The response is no-store, the window and page size are bounded,
// and every successful read is written to the connection audit trail
// before any event leaves the server; if that audit write fails, the
// events are withheld. Audit detail carries only the event count, never
// event content.
func (s *oauthConnectionService) googleCalendarEvents(c *gin.Context) {
	userID, ok := oauthConnectionUser(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()

	entry, found := catalogCapability("google", "calendar.read")
	if !found {
		httpx.Error(c, http.StatusInternalServerError, "Google Calendar is not available")
		return
	}
	vault, flags, err := s.vault(ctx)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load Google Calendar")
		return
	}
	if !flags.Allowed(entry, false) {
		httpx.Forbidden(c, "Google Calendar connection is disabled")
		return
	}

	now := time.Now().UTC()
	timeMin, timeMax, limit, valid := parseCalendarWindow(c, now)
	if !valid {
		httpx.BadRequest(c, "Invalid calendar window")
		return
	}

	consented, err := vault.HasCapability(ctx, userID, "google", "calendar.read")
	if errors.Is(err, sql.ErrNoRows) {
		consented, err = false, nil
	}
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load Google Calendar")
		return
	}
	if !consented {
		httpx.Forbidden(c, "Connect Google Calendar in the connection center before viewing events")
		return
	}

	grant, err := vault.LoadGrant(ctx, userID, "google", "calendar.read")
	if err != nil {
		if errors.Is(err, oauthconnections.ErrGrantExpired) {
			httpx.Error(c, http.StatusConflict, "The Google Calendar grant has expired; reconnect it in the connection center")
			return
		}
		httpx.Error(c, http.StatusBadGateway, "Failed to load the Google Calendar grant")
		return
	}
	factory := s.googleCalendarFactory
	if factory == nil {
		factory = defaultGoogleCalendarReader
	}
	client, err := factory(grant.AccessToken)
	if err != nil {
		httpx.Error(c, http.StatusBadGateway, "Failed to load Google Calendar")
		return
	}
	events, err := client.ListEvents(ctx, "primary", timeMin, timeMax, limit)
	if err != nil {
		httpx.Error(c, http.StatusBadGateway, "Failed to load Google Calendar events")
		return
	}
	if err := s.store.Audit(ctx, nil, userID, "google", "calendar_read",
		fmt.Sprintf("events=%d", len(events))); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to record the calendar read")
		return
	}

	out := make([]gin.H, 0, len(events))
	for _, event := range events {
		out = append(out, gin.H{
			"id": event.ID, "summary": event.Summary, "description": event.Description,
			"location": event.Location, "start": event.Start, "end": event.End,
			"time_zone": event.TimeZone, "url": event.URL, "organizer": event.Organizer,
		})
	}
	httpx.Success(c, gin.H{"provider": "google", "events": out})
}

// parseCalendarWindow reads the optional time_min, time_max (RFC3339) and
// limit query parameters for the calendar view. Defaults cover the next
// 30 days with at most 50 events; explicit windows are capped at 92 days
// and 100 events so one request stays a list view, not an export.
func parseCalendarWindow(c *gin.Context, now time.Time) (time.Time, time.Time, int, bool) {
	timeMin := now
	timeMax := now.Add(30 * 24 * time.Hour)
	limit := 50
	if raw := strings.TrimSpace(c.Query("time_min")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, time.Time{}, 0, false
		}
		timeMin = parsed
	}
	if raw := strings.TrimSpace(c.Query("time_max")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, time.Time{}, 0, false
		}
		timeMax = parsed
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			return time.Time{}, time.Time{}, 0, false
		}
		limit = parsed
	}
	if limit > 100 {
		limit = 100
	}
	if !timeMax.After(timeMin) || timeMax.Sub(timeMin) > 92*24*time.Hour {
		return time.Time{}, time.Time{}, 0, false
	}
	return timeMin, timeMax, limit, true
}

// revokeConnection revokes every capability granted through one provider.
// It stays available while the feature is disabled so users can always
// withdraw a grant.
func (s *oauthConnectionService) revokeConnection(c *gin.Context) {
	userID, ok := oauthConnectionUser(c)
	if !ok {
		return
	}
	provider := strings.TrimSpace(c.Param("provider"))
	if provider == "" || strings.ContainsAny(provider, " \t\r\n/") {
		httpx.BadRequest(c, "Invalid provider")
		return
	}
	vault, _, err := s.vault(c.Request.Context())
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to revoke OAuth connection")
		return
	}
	if err := vault.Revoke(c.Request.Context(), userID, provider); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to revoke OAuth connection")
		return
	}
	httpx.Success(c, gin.H{"provider": provider, "revoked": true})
}

// updateNotificationPreference persists one notification toggle for the
// signed-in user under its oauth_notify_<user>_<key> settings key.
func (s *oauthConnectionService) updateNotificationPreference(c *gin.Context) {
	userID, ok := oauthConnectionUser(c)
	if !ok {
		return
	}
	var input struct {
		Key     string `json:"key"`
		Enabled bool   `json:"enabled"`
	}
	if err := httpx.BindJSONStrict(c, &input); err != nil || !slices.Contains(oauthNotificationKeys, input.Key) {
		httpx.BadRequest(c, "Invalid notification preference")
		return
	}
	value := "false"
	if input.Enabled {
		value = "true"
	}
	if err := s.settings.Set(c.Request.Context(), notificationPreferenceKey(userID, input.Key), value); err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to update notification preference")
		return
	}
	httpx.Success(c, gin.H{"key": input.Key, "enabled": input.Enabled})
}

// testNotification sends one test message to the user's bound account at
// the named provider, surfacing the exact configuration gap when the bot
// token or binding is missing.
func (s *oauthConnectionService) testNotification(c *gin.Context) {
	userID, ok := oauthConnectionUser(c)
	if !ok {
		return
	}
	var input struct {
		Provider string `json:"provider"`
		Text     string `json:"text"`
	}
	if err := httpx.BindJSONStrict(c, &input); err != nil {
		httpx.BadRequest(c, "Invalid notification test request")
		return
	}
	text := strings.TrimSpace(input.Text)
	if text == "" {
		text = "This is a test notification from your connected account."
	}
	if err := s.SendConnectionNotification(c.Request.Context(), userID, strings.TrimSpace(input.Provider), text); err != nil {
		httpx.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	httpx.Success(c, gin.H{"provider": input.Provider, "sent": true})
}

// SendConnectionNotification delivers text to the user's bound account at
// one notify provider (discord, telegram, feishu), addressed by the
// subject recorded in auth_identities. Missing bindings and missing bot
// configuration return errors naming exactly what to configure; the
// attempt is audited either way once a destination is known.
//
// Destination semantics follow the oauthconnections senders: Telegram
// accepts the bound user id as chat id once the user has started the bot;
// Discord first opens the DM channel with the bound user, and Feishu
// addresses the bound open_id directly.
func (s *oauthConnectionService) SendConnectionNotification(ctx context.Context, userID int64, provider, text string) error {
	if !slices.Contains([]string{"discord", "telegram", "feishu"}, provider) {
		return fmt.Errorf("oauth connections: notifications are not supported for provider %q", provider)
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("oauth connections: notification text is empty")
	}
	subject, err := s.subjectLookup(ctx, userID, provider)
	if errors.Is(err, sql.ErrNoRows) || strings.TrimSpace(subject) == "" {
		return fmt.Errorf("oauth connections: no bound %s account to notify", provider)
	}
	if err != nil {
		return fmt.Errorf("oauth connections: look up bound %s account: %w", provider, err)
	}
	token, err := s.notificationToken(ctx, provider)
	if err != nil {
		return err
	}
	notifier, err := s.notifierFactory(provider, token)
	if err != nil {
		return err
	}
	send := notifier.Send
	if dm, ok := notifier.(oauthconnections.DMNotifier); ok {
		send = dm.SendDM
	}
	if err := send(ctx, strings.TrimSpace(subject), text); err != nil {
		_ = s.store.Audit(ctx, nil, userID, provider, "notification_failed", "")
		return fmt.Errorf("oauth connections: send %s notification: %w", provider, err)
	}
	return s.store.Audit(ctx, nil, userID, provider, "notification_sent", "")
}

// notificationToken resolves the bot or tenant token for one provider from
// settings, naming the missing key when it is not configured. Feishu app
// credentials exchange for a tenant access token; the OAuth client
// credentials double as the app credentials when no dedicated pair is set.
func (s *oauthConnectionService) notificationToken(ctx context.Context, provider string) (string, error) {
	setting := func(key string) string {
		value, err := s.settings.GetValue(ctx, key)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(value)
	}
	switch provider {
	case "discord", "telegram":
		key := provider + "_bot_token"
		if token := setting(key); token != "" {
			return token, nil
		}
		return "", fmt.Errorf("oauth connections: %s is not configured", key)
	case "feishu":
		appID := setting("feishu_app_id")
		if appID == "" {
			appID = setting("feishu_oauth_client_id")
		}
		appSecret := setting("feishu_app_secret")
		if appSecret == "" {
			appSecret = setting("feishu_oauth_client_secret")
		}
		if appID == "" || appSecret == "" {
			return "", errors.New("oauth connections: feishu app credentials are not configured (feishu_app_id/feishu_app_secret)")
		}
		return s.feishuTenantToken(ctx, appID, appSecret)
	}
	return "", fmt.Errorf("oauth connections: notifications are not supported for provider %q", provider)
}

// feishuTenantToken exchanges Feishu app credentials for a tenant access
// token. The response is bounded and the secret travels only in the JSON
// body to the pinned Feishu host.
func (s *oauthConnectionService) feishuTenantToken(ctx context.Context, appID, appSecret string) (string, error) {
	body, err := json.Marshal(map[string]string{"app_id": appID, "app_secret": appSecret})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.feishuBase+"/open-apis/auth/v3/tenant_access_token/internal", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("oauth connections: feishu tenant token request failed: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		return "", err
	}
	var parsed struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.Code != 0 || parsed.TenantAccessToken == "" {
		return "", fmt.Errorf("oauth connections: feishu tenant token exchange failed (code %d)", parsed.Code)
	}
	return parsed.TenantAccessToken, nil
}
