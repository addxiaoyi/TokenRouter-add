package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/identity"
	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/oauthconnections"
)

// oauth_connections_test.go verifies connection-center flag defaults, grant
// merging, the user-facing handlers, and notification delivery decisions.
// Settings, storage, encryption, subjects, and senders are fakes so no
// provider or database is contacted.

// fakeOAuthSettings is an in-memory oauthSettingsStore.
type fakeOAuthSettings struct {
	values map[string]string // stored setting values by key
}

// GetMultiple returns the stored subset of the requested keys.
func (f *fakeOAuthSettings) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, key := range keys {
		if value, ok := f.values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

// GetValue returns one stored value or sql.ErrNoRows when absent.
func (f *fakeOAuthSettings) GetValue(_ context.Context, key string) (string, error) {
	value, ok := f.values[key]
	if !ok {
		return "", sql.ErrNoRows
	}
	return value, nil
}

// Set stores one value, creating the map on first use.
func (f *fakeOAuthSettings) Set(_ context.Context, key, value string) error {
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[key] = value
	return nil
}

// fakeOAuthStore is an in-memory oauthconnections.Store with listing.
type fakeOAuthStore struct {
	records map[string]oauthconnections.Record // by provider
	audits  []string                           // audit actions in order
	nextID  int64                              // last assigned record id
}

// Upsert stores the record under its provider, replacing any prior one.
func (f *fakeOAuthStore) Upsert(_ context.Context, record oauthconnections.Record) (int64, error) {
	if f.records == nil {
		f.records = map[string]oauthconnections.Record{}
	}
	f.nextID++
	record.ID = f.nextID
	f.records[record.Provider] = record
	return record.ID, nil
}

// Get returns the provider record or sql.ErrNoRows.
func (f *fakeOAuthStore) Get(_ context.Context, _ int64, provider string) (oauthconnections.Record, error) {
	record, ok := f.records[provider]
	if !ok {
		return oauthconnections.Record{}, sql.ErrNoRows
	}
	return record, nil
}

// Revoke marks the provider record revoked and clears its ciphertext.
func (f *fakeOAuthStore) Revoke(_ context.Context, _ int64, provider string) error {
	record := f.records[provider]
	record.Status = "revoked"
	record.AccessTokenCiphertext = ""
	record.RefreshTokenCiphertext = ""
	f.records[provider] = record
	return nil
}

// Audit records the action name for assertions.
func (f *fakeOAuthStore) Audit(_ context.Context, _ *int64, _ int64, _, action, _ string) error {
	f.audits = append(f.audits, action)
	return nil
}

// List returns every stored record.
func (f *fakeOAuthStore) List(_ context.Context, _ int64) ([]oauthconnections.Record, error) {
	out := make([]oauthconnections.Record, 0, len(f.records))
	for _, record := range f.records {
		out = append(out, record)
	}
	return out, nil
}

// fakeOAuthEncryptor prefixes ciphertext so tests can prove encryption ran.
type fakeOAuthEncryptor struct{}

// Encrypt marks plaintext as ciphertext.
func (fakeOAuthEncryptor) Encrypt(plaintext string) (string, error) { return "enc:" + plaintext, nil }

// Decrypt strips the test ciphertext marker.
func (fakeOAuthEncryptor) Decrypt(ciphertext string) (string, error) {
	return strings.TrimPrefix(ciphertext, "enc:"), nil
}

// newOAuthConnectionTestService builds a service over fresh fakes.
func newOAuthConnectionTestService(values map[string]string) (*oauthConnectionService, *fakeOAuthSettings, *fakeOAuthStore) {
	settings := &fakeOAuthSettings{values: values}
	store := &fakeOAuthStore{}
	service := &oauthConnectionService{
		store: store, settings: settings, enc: fakeOAuthEncryptor{},
		subjectLookup: func(context.Context, int64, string) (string, error) { return "", sql.ErrNoRows },
		notifierFactory: func(provider, token string) (oauthconnections.Notifier, error) {
			return defaultOAuthNotifier(provider, token)
		},
		httpClient: http.DefaultClient, feishuBase: "https://open.feishu.cn",
	}
	return service, settings, store
}

// TestOAuthConnectionFlagDefaults checks absent settings enable the feature
// and ordinary capabilities while Alipay periodic deduction stays off, and
// that explicit false values in either key spelling disable selectively.
func TestOAuthConnectionFlagDefaults(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newOAuthConnectionTestService(nil)
	flags, err := service.flags(ctx)
	require.NoError(t, err)
	require.True(t, flags.Enabled)
	for _, capability := range oauthconnections.Catalog {
		if capability.Key == "pay.periodic" {
			require.False(t, flags.Allowed(capability, false), "periodic must default off")
			require.False(t, flags.Capability["alipay:pay.periodic"])
		} else {
			require.True(t, flags.Allowed(capability, false), capability.Provider+":"+capability.Key)
		}
	}

	// Underscore spelling disables one capability; colon spelling wins a
	// conflict; an explicit periodic opt-in still needs platform approval.
	service, _, _ = newOAuthConnectionTestService(map[string]string{
		"oauth_capability_github_git.read_enabled":     "false",
		"oauth_capability_gitlab_git.read_enabled":     "false",
		"oauth_capability_gitlab:git.read_enabled":     "true",
		"oauth_capability_alipay_pay.periodic_enabled": "true",
	})
	flags, err = service.flags(ctx)
	require.NoError(t, err)
	require.False(t, flags.Capability["github:git.read"])
	require.True(t, flags.Capability["gitlab:git.read"], "colon form wins")
	periodic, _ := catalogCapability("alipay", "pay.periodic")
	require.True(t, flags.Capability["alipay:pay.periodic"])
	require.False(t, flags.Allowed(periodic, false), "platform approval still required")

	service, _, _ = newOAuthConnectionTestService(map[string]string{"oauth_connections_enabled": "false"})
	flags, err = service.flags(ctx)
	require.NoError(t, err)
	require.False(t, flags.Enabled)
}

// TestOAuthCapabilityFlagKeyForms checks FlagsFromSettings accepts both
// provider:key and provider_key spellings and records explicit false.
func TestOAuthCapabilityFlagKeyForms(t *testing.T) {
	flags := oauthconnections.FlagsFromSettings(map[string]string{
		"oauth_connections_enabled":                "true",
		"oauth_capability_github_git.read_enabled": "true",
		"oauth_capability_gitee:git.write_enabled": "false",
	})
	require.True(t, flags.Capability["github:git.read"])
	value, ok := flags.Capability["gitee:git.write"]
	require.True(t, ok)
	require.False(t, value)
}

// TestResolveOAuthCapability checks scope resolution, the Microsoft
// offline_access addition, and rejection of unknown or disabled entries.
func TestResolveOAuthCapability(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newOAuthConnectionTestService(nil)
	consent, err := service.ResolveOAuthCapability(ctx, 7, "microsoft", "calendar.read")
	require.NoError(t, err)
	require.Contains(t, consent.Scopes, "Calendars.Read")
	require.Contains(t, consent.Scopes, "offline_access")
	require.Equal(t, oauthConnectionConsentVersion, consent.ConsentVersion)

	_, err = service.ResolveOAuthCapability(ctx, 7, "github", "nope.read")
	require.Error(t, err)
	_, err = service.ResolveOAuthCapability(ctx, 7, "alipay", "pay.periodic")
	require.Error(t, err, "periodic is never admitted without platform approval")

	service, _, _ = newOAuthConnectionTestService(map[string]string{
		"oauth_capability_github:git.read_enabled": "false",
	})
	_, err = service.ResolveOAuthCapability(ctx, 7, "github", "git.read")
	require.Error(t, err)
}

// TestSaveOAuthConnectionGrantMerges checks a second capability connect for
// the same subject unions capabilities and scopes and retains the stored
// refresh token, while a different subject starts from only its own grant.
func TestSaveOAuthConnectionGrantMerges(t *testing.T) {
	ctx := context.Background()
	service, _, store := newOAuthConnectionTestService(nil)
	save := func(subject, capability string, scopes []string, access, refresh string) {
		require.NoError(t, service.SaveOAuthConnectionGrant(ctx, identity.OAuthConnectionGrant{
			UserID: 7, Provider: "github", ProviderSubject: subject, Capability: capability,
			Scopes: scopes, ConsentVersion: oauthConnectionConsentVersion,
			Grant: identity.OAuthGrant{AccessToken: access, RefreshToken: refresh},
		}))
	}
	save("42", "git.read", []string{"repo"}, "access-1", "refresh-1")
	save("42", "git.write", []string{"workflow"}, "access-2", "")
	record := store.records["github"]
	require.Equal(t, "git.read git.write", record.Capabilities)
	require.Contains(t, record.Scopes, "repo")
	require.Contains(t, record.Scopes, "workflow")
	require.Equal(t, "enc:access-2", record.AccessTokenCiphertext)
	require.Equal(t, "enc:refresh-1", record.RefreshTokenCiphertext, "refresh token retained")

	save("99", "git.read", []string{"repo"}, "access-3", "")
	record = store.records["github"]
	require.Equal(t, "git.read", record.Capabilities, "different subject does not inherit capabilities")
	require.Empty(t, record.RefreshTokenCiphertext)
}

// oauthConnectionRouter mounts the handlers behind a fixed signed-in user.
func oauthConnectionRouter(service *oauthConnectionService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api/v1")
	group.Use(func(c *gin.Context) {
		c.Set(authctx.ContextKeyUser, authctx.AuthSubject{UserID: 7})
		c.Next()
	})
	service.registerOAuthConnectionRoutes(group)
	return router
}

// TestOAuthConnectionHandlers checks the list payload shape, notification
// preference round-trip through settings keys, and revocation.
func TestOAuthConnectionHandlers(t *testing.T) {
	ctx := context.Background()
	service, settings, store := newOAuthConnectionTestService(nil)
	require.NoError(t, service.SaveOAuthConnectionGrant(ctx, identity.OAuthConnectionGrant{
		UserID: 7, Provider: "github", ProviderSubject: "42", Capability: "git.read",
		Scopes: []string{"repo"}, ConsentVersion: oauthConnectionConsentVersion,
		Grant: identity.OAuthGrant{AccessToken: "access"},
	}))
	router := oauthConnectionRouter(service)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/user/oauth-connections", nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var payload struct {
		Data struct {
			Enabled bool `json:"enabled"`
			Catalog []struct {
				Provider  string `json:"provider"`
				Key       string `json:"key"`
				Enabled   bool   `json:"enabled"`
				Consented bool   `json:"consented"`
			} `json:"catalog"`
			Connections []struct {
				Provider     string   `json:"provider"`
				Status       string   `json:"status"`
				Capabilities []string `json:"capabilities"`
			} `json:"connections"`
			Notifications []struct {
				Key     string `json:"key"`
				Enabled bool   `json:"enabled"`
			} `json:"notifications"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.True(t, payload.Data.Enabled)
	require.Len(t, payload.Data.Connections, 1)
	require.Equal(t, "github", payload.Data.Connections[0].Provider)
	require.Len(t, payload.Data.Notifications, 3)
	consented := false
	for _, entry := range payload.Data.Catalog {
		if entry.Provider == "github" && entry.Key == "git.read" {
			consented = entry.Consented && entry.Enabled
		}
		if entry.Key == "pay.periodic" {
			require.False(t, entry.Enabled)
		}
	}
	require.True(t, consented)

	recorder = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/v1/user/oauth-connections/notifications",
		strings.NewReader(`{"key":"balance","enabled":true}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "true", settings.values["oauth_notify_7_balance"])

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPut, "/api/v1/user/oauth-connections/notifications",
		strings.NewReader(`{"key":"unknown","enabled":true}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/api/v1/user/oauth-connections/github", nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "revoked", store.records["github"].Status)
	require.Contains(t, store.audits, "revoked")
}

// recordingNotifier captures one notification delivery.
type recordingNotifier struct {
	destination string // destination id passed to Send
	text        string // message text passed to Send
}

// Send records the delivery and succeeds.
func (n *recordingNotifier) Send(_ context.Context, destinationID, text string) error {
	n.destination, n.text = destinationID, text
	return nil
}

// TestSendConnectionNotification checks clear errors for unbound accounts
// and unconfigured bot tokens, delivery to the bound subject, and the
// Feishu tenant-token exchange from app credentials.
func TestSendConnectionNotification(t *testing.T) {
	ctx := context.Background()
	service, _, store := newOAuthConnectionTestService(nil)
	err := service.SendConnectionNotification(ctx, 7, "telegram", "hello")
	require.ErrorContains(t, err, "no bound telegram account")

	service.subjectLookup = func(context.Context, int64, string) (string, error) { return "12345", nil }
	err = service.SendConnectionNotification(ctx, 7, "telegram", "hello")
	require.ErrorContains(t, err, "telegram_bot_token is not configured")

	service.settings.(*fakeOAuthSettings).values = map[string]string{"telegram_bot_token": "bot-token"}
	notifier := &recordingNotifier{}
	var gotToken string
	service.notifierFactory = func(_, token string) (oauthconnections.Notifier, error) {
		gotToken = token
		return notifier, nil
	}
	require.NoError(t, service.SendConnectionNotification(ctx, 7, "telegram", "hello"))
	require.Equal(t, "bot-token", gotToken)
	require.Equal(t, "12345", notifier.destination)
	require.Equal(t, "hello", notifier.text)
	require.Contains(t, store.audits, "notification_sent")

	// Feishu exchanges app credentials for a tenant token before sending.
	feishu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/open-apis/auth/v3/tenant_access_token/internal", r.URL.Path)
		_, _ = w.Write([]byte(`{"code":0,"tenant_access_token":"tenant-token"}`))
	}))
	defer feishu.Close()
	service.feishuBase = feishu.URL
	service.settings.(*fakeOAuthSettings).values = map[string]string{
		"feishu_app_id": "app-id", "feishu_app_secret": "app-secret",
	}
	require.NoError(t, service.SendConnectionNotification(ctx, 7, "feishu", "hi"))
	require.Equal(t, "tenant-token", gotToken)

	service.settings.(*fakeOAuthSettings).values = nil
	err = service.SendConnectionNotification(ctx, 7, "feishu", "hi")
	require.ErrorContains(t, err, "feishu app credentials are not configured")
	err = service.SendConnectionNotification(ctx, 7, "github", "hi")
	require.ErrorContains(t, err, "not supported")
}

// fakeGoogleCalendarReader returns fixed events and records its window.
type fakeGoogleCalendarReader struct {
	events []oauthconnections.CalendarEvent // events returned to the handler
	calls  int                              // ListEvents calls performed
}

// ListEvents records the call and returns the fixed events.
func (f *fakeGoogleCalendarReader) ListEvents(_ context.Context, _ string, _, _ time.Time, _ int) ([]oauthconnections.CalendarEvent, error) {
	f.calls++
	return f.events, nil
}

// TestGoogleCalendarEvents checks the in-site calendar endpoint admission
// and audit trail: unauthenticated and unconsented reads are rejected, a
// consented read returns only the owner's events with no-store caching,
// and the read is audited before the response. This endpoint is the sole
// consumer of google calendar.read; MCP tools never see Google data.
func TestGoogleCalendarEvents(t *testing.T) {
	ctx := context.Background()
	service, _, store := newOAuthConnectionTestService(nil)
	reader := &fakeGoogleCalendarReader{events: []oauthconnections.CalendarEvent{
		{ID: "evt-1", Summary: "Dentist", Start: "2026-12-26T09:00:00Z", End: "2026-12-26T10:00:00Z"},
	}}
	service.googleCalendarFactory = func(token string) (googleCalendarReader, error) {
		require.Equal(t, "access", token)
		return reader, nil
	}
	router := oauthConnectionRouter(service)
	path := "/api/v1/user/oauth-connections/google/calendar"

	// No consented capability yet: rejected before any calendar read.
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	require.Zero(t, reader.calls)

	// Unauthenticated: rejected even though the route exists.
	gin.SetMode(gin.TestMode)
	anon := gin.New()
	service.registerOAuthConnectionRoutes(anon.Group("/api/v1"))
	recorder = httptest.NewRecorder()
	anon.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusUnauthorized, recorder.Code, recorder.Body.String())

	require.NoError(t, service.SaveOAuthConnectionGrant(ctx, identity.OAuthConnectionGrant{
		UserID: 7, Provider: "google", ProviderSubject: "sub-1", Capability: "calendar.read",
		Scopes:         []string{"https://www.googleapis.com/auth/calendar.readonly"},
		ConsentVersion: oauthConnectionConsentVersion,
		Grant:          identity.OAuthGrant{AccessToken: "access"},
	}))

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path+"?limit=0", nil))
	require.Equal(t, http.StatusBadRequest, recorder.Code, "invalid window")
	require.Zero(t, reader.calls)

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	require.Contains(t, recorder.Body.String(), "Dentist")
	require.Equal(t, 1, reader.calls)
	require.Contains(t, store.audits, "calendar_read", "every calendar read is audited")
	require.Contains(t, store.audits, "grant_used", "vault grant use is audited too")

	// A disabled capability flag rejects the read even with consent.
	service.settings.(*fakeOAuthSettings).values = map[string]string{
		"oauth_capability_google:calendar.read_enabled": "false",
	}
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	require.Equal(t, 1, reader.calls, "flag-disabled read must not reach Google")
}
