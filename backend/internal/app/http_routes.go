package app

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	apikeyhttp "github.com/TokenFlux/TokenRouter/internal/apikey/httpapi"
	batchhttp "github.com/TokenFlux/TokenRouter/internal/batchimage/httpapi"
	billinghttp "github.com/TokenFlux/TokenRouter/internal/billing/httpapi"
	creativehttp "github.com/TokenFlux/TokenRouter/internal/creative/httpapi"
	gatewayhttp "github.com/TokenFlux/TokenRouter/internal/gateway/httpapi"
	wshttp "github.com/TokenFlux/TokenRouter/internal/gateway/ws/httpapi"
	helaxishttp "github.com/TokenFlux/TokenRouter/internal/helaxis/httpapi"
	"github.com/TokenFlux/TokenRouter/internal/idempotency"
	identityhttp "github.com/TokenFlux/TokenRouter/internal/identity/httpapi"
	mcphttp "github.com/TokenFlux/TokenRouter/internal/mcp/httpapi"
	qualityhttp "github.com/TokenFlux/TokenRouter/internal/modelquality/httpapi"
	notificationhttp "github.com/TokenFlux/TokenRouter/internal/notification/httpapi"
	opshttp "github.com/TokenFlux/TokenRouter/internal/ops/httpapi"
	paymenthttp "github.com/TokenFlux/TokenRouter/internal/payment/httpapi"
	promotionhttp "github.com/TokenFlux/TokenRouter/internal/promotion/httpapi"
	routinghttp "github.com/TokenFlux/TokenRouter/internal/routing/httpapi"
	"github.com/TokenFlux/TokenRouter/internal/routing/httpapi/dto"
	servermiddleware "github.com/TokenFlux/TokenRouter/internal/server/middleware"
	"github.com/TokenFlux/TokenRouter/internal/site"
	sitehttp "github.com/TokenFlux/TokenRouter/internal/site/httpapi"
	supporthttp "github.com/TokenFlux/TokenRouter/internal/support/httpapi"
	teamhttp "github.com/TokenFlux/TokenRouter/internal/team/httpapi"
	usagehttp "github.com/TokenFlux/TokenRouter/internal/usage/httpapi"
)

// http_routes.go composes application HTTP route families on shared Gin engines
// and security middleware. Route mounts keep public, authenticated,
// administrative, gateway, payment, and HelAxis device-consent entry points
// ordered under one application assembly. Authentication mounts share current
// user and administrator guards, public-IP and panel limits, and mutation audit
// middleware. HelAxis also uses a fail-closed authentication limiter for native
// device actions, while browser review requires a current user session and
// approval records one audited choice from that user's personal group scope.

// httpRouteSecurity carries the assembled guards and limiters used by route
// families.
type httpRouteSecurity struct {
	// JWT, Admin, Audit, StepUp, BackendAuth, and BackendUser are supplied
	// once by router assembly. Each route family chooses the guards and their execution order.
	// JWT: panel bearer authentication.
	// Admin: administrator access authentication.
	// Audit: panel activity recording.
	// StepUp: sensitive action verification.
	// BackendAuth: authentication backend policy.
	// BackendUser: user backend policy.
	JWT, Admin, Audit, StepUp, BackendAuth, BackendUser gin.HandlerFunc
	Panel                                               *servermiddleware.PanelRateLimiter // panel request limits
	AuthLimiter                                         *servermiddleware.RateLimiter      // public authentication limits
}

type (
	// authRouteMount registers authentication and public panel routes with shared guards.
	authRouteMount func(*gin.RouterGroup, httpRouteSecurity)
	// userRouteMount registers authenticated user resources with shared security middleware.
	userRouteMount func(*gin.RouterGroup, httpRouteSecurity)
	// adminRouteMount registers administrator resources and the supplied protocol catalogue.
	adminRouteMount func(*gin.RouterGroup, httpRouteSecurity, gin.HandlerFunc)
	// gatewayRouteMount registers protocol endpoints directly on the Gin engine.
	gatewayRouteMount func(*gin.Engine)
	// pluginRouteMount registers plugin contributions with shared panel security middleware.
	pluginRouteMount func(*gin.RouterGroup, httpRouteSecurity)
	// paymentRouteMount registers payment routes under the supplied panel group.
	paymentRouteMount func(*gin.RouterGroup, httpRouteSecurity)
)

// provideHTTPRouteMount returns the ordered application route registration
// callback. It mounts panel families under /api/v1, passes the engine to
// gateway registration, and retains idempotency dependencies as Wire
// construction requirements.
func provideHTTPRouteMount(auth authRouteMount, user userRouteMount, admin adminRouteMount, gateway gatewayRouteMount, payment paymentRouteMount, plugins pluginRouteMount,
	_ *idempotency.IdempotencyCoordinator, _ *idempotency.IdempotencyCleanupService,
) httpRouteMount {
	return func(r *gin.Engine, security httpRouteSecurity, catalog gin.HandlerFunc, pages func(*gin.RouterGroup)) {
		v1 := r.Group("/api/v1")
		auth(v1, security)
		user(v1, security)
		admin(v1, security, catalog)
		plugins(v1, security)
		gateway(r)
		payment(v1, security)
		pages(v1)
	}
}

// provideAuthRouteMount binds authentication, public settings, marketplace,
// session, model-quality, and helAxis consent routes. It composes profile and
// security-sensitive handlers with shared guards, then adds the personal API
// Key model reader and fixed-site CCTest adapter. Public browser settings use a
// public-IP panel limit; signed-in routes use global panel and user-mode guards.
// Native pairing and polling require fail-closed Redis limits, while browser
// approval uses the signed-in account context and mutation audit. CCTest checks
// personal credential ownership and lifecycle against configured site URLs.
func provideAuthRouteMount(eModelMarketplace *routinghttp.MarketplaceHandler,
	ePublicSettings *sitehttp.PublicHandler,
	eNotification *notificationhttp.Handler,
	ePasskey *identityhttp.PasskeyHandler,
	eAuth *identityHTTP,
	eQuality *qualityhttp.Handler,
	eKeys *apikey.APIKeyService,
	eSite *site.PublicService,
	eModels *gatewayhttp.ModelsHandler,
	eHelaxis *helaxishttp.Handler,
) authRouteMount {
	return func(v1 *gin.RouterGroup, security httpRouteSecurity) {
		v1.GET("/model-quality", security.Panel.PublicIP(), eQuality.List)
		gatewayhttp.RegisterKeyModels(v1.Group("/model-quality", security.JWT, security.BackendUser, security.Panel.Global()), eKeys,
			func(ctx context.Context, key *apikey.APIKey) ([]gatewayhttp.KeyModel, error) {
				_, _, subscription, err := eKeys.KeyResolveAPIKeyBillingConfiguration(ctx, key.UserID, key.BillingMode, key.PreferredSubscriptionID)
				if err != nil {
					return nil, gatewayhttp.ErrPersonalKeyUnavailable
				}
				return eModels.KeyModels(ctx, key, subscription)
			})
		// Third-party keys stay out of mutation audit bodies; JWT and panel
		// admission still apply before the fixed-origin CCTest relay receives them.
		qualityhttp.RegisterCCTest(v1.Group("/model-quality/cctest", security.JWT, security.BackendUser, security.Panel.Global()),
			func(ctx context.Context, userID, keyID int64) (string, string, error) {
				// Collapse storage and ownership failures into one public error so the
				// third-party relay cannot disclose whether another user's credential exists.
				key, err := eKeys.GetByID(ctx, keyID)
				if err != nil || key == nil || key.UserID != userID || key.TeamID != nil ||
					!key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() {
					return "", "", qualityhttp.ErrCCTestKeyUnavailable
				}
				settings, err := eSite.GetPublicSettings(ctx)
				if err != nil || settings == nil {
					return "", "", qualityhttp.ErrCCTestSiteURLUnavailable
				}
				targetURL := strings.TrimSpace(settings.APIBaseURL)
				// An unset advertised API base uses the configured public site,
				// supporting embedded deployments without trusting request Host headers.
				if targetURL == "" {
					targetURL = strings.TrimSpace(settings.FrontendURL)
				}
				return targetURL, key.Key, nil
			})
		guards := identityhttp.AuthRouteMiddleware{JWT: security.JWT, Audit: security.Audit, BackendAuth: security.BackendAuth, BackendUser: security.BackendUser, Panel: security.Panel.Global(), Limit: func(key string, n int, window time.Duration) gin.HandlerFunc {
			return security.AuthLimiter.LimitWithOptions(key, n, window, servermiddleware.RateLimitOptions{FailureMode: servermiddleware.RateLimitFailClose})
		}}
		identityhttp.RegisterAuthenticationRoutes(v1, eAuth, ePasskey, guards, func(group *gin.RouterGroup) { paymenthttp.RegisterWeChatAuthRoutes(group, eAuth) })
		public := v1.Group("/settings")
		public.Use(security.Panel.PublicIP())
		sitehttp.RegisterPublicSettingsRoutes(public, ePublicSettings)
		notificationhttp.RegisterUnsubscribeRoute(public, eNotification)
		routinghttp.RegisterPublicMarketplaceRoutes(v1, eModelMarketplace)
		identityhttp.RegisterSessionRoutes(v1, eAuth, guards)
		registerHelaxisDeviceRoutes(v1, security, eHelaxis)
	}
}

// registerHelaxisDeviceRoutes mounts native start and polling endpoints behind
// fail-closed authentication limits, on both the generic OAuth device paths
// (/oauth/device/start, /oauth/device/status, /oauth/device/authorization)
// and the legacy helAxis paths kept for already-shipped clients. Browser
// review and approval require the signed-in user's session, current user
// backend mode, and panel admission. The approval write also receives
// mutation audit, and the desktop receives its credential only through native
// polling after the browser records its choice.
func registerHelaxisDeviceRoutes(v1 *gin.RouterGroup, security httpRouteSecurity, handler *helaxishttp.Handler) {
	failClose := servermiddleware.RateLimitOptions{FailureMode: servermiddleware.RateLimitFailClose}
	v1.POST("/oauth/device/start", security.AuthLimiter.LimitWithOptions("oauth-device-start", 10, time.Minute, failClose), handler.Start)
	v1.POST("/oauth/device/status", security.AuthLimiter.LimitWithOptions("oauth-device-poll", 240, time.Minute, failClose), handler.Poll)
	oauthAuthorization := v1.Group("/oauth/device/authorization", security.JWT, security.BackendUser, security.Panel.Global())
	oauthAuthorization.GET("", handler.Review)
	oauthAuthorization.POST("", security.Audit, handler.Approve)

	v1.POST("/helaxis/device", security.AuthLimiter.LimitWithOptions("helaxis-device-start", 10, time.Minute, failClose), handler.Start)
	v1.POST("/helaxis/device/status", security.AuthLimiter.LimitWithOptions("helaxis-device-poll", 240, time.Minute, failClose), handler.Poll)
	authorization := v1.Group("/helaxis/device/authorization", security.JWT, security.BackendUser, security.Panel.Global())
	authorization.GET("", handler.Review)
	authorization.POST("", security.Audit, handler.Approve)
	account := v1.Group("/helaxis/account")
	account.GET("/quota", security.JWT, security.BackendUser, security.Panel.Global(), handler.AccountQuota)
	account.GET("/device-quota", handler.DeviceAccountQuota)
	account.GET("/groups", handler.AccountGroups)
	account.GET("/grants", security.JWT, security.BackendUser, security.Panel.Global(), handler.AccountGrants)
	account.DELETE("/grants/:id", security.JWT, security.BackendUser, security.Panel.Global(), security.Audit, handler.RevokeAccountGrant)
}

// provideGatewayRouteMount returns gateway registration with the assembled
// protocol handlers and middleware. Responses WS and public usage method
// callbacks are captured, and batch-image routes are added through the gateway
// registrar callback.
func provideGatewayRouteMount(eCountTokensHTTP *gatewayhttp.CountTokensHandler,
	eGeminiNativeHTTP *gatewayhttp.GeminiNativeHandler,
	eOpenAITextHTTP *gatewayhttp.OpenAITextHandler,
	eOpenAITokensHTTP *gatewayhttp.OpenAITokensHandler,
	eResponsesWSHTTP *wshttp.ResponsesWSHandler,
	eModelsHTTP *gatewayhttp.ModelsHandler,
	eMessagesHTTP *gatewayhttp.MessagesHandler,
	eMediaHTTP *gatewayhttp.MediaHandler,
	eAuxiliaryHTTP *gatewayhttp.AuxiliaryHandler,
	eLiveHTTP *gatewayhttp.LiveHandler,
	eSearchHTTP *gatewayhttp.SearchHandler,
	ePublicUsage *usagehttp.PublicUsageHandler,
	batch *batchhttp.BatchImageHandler,
	options gatewayhttp.RouteMiddleware,
) gatewayRouteMount {
	return func(r *gin.Engine) {
		gatewayhttp.RegisterGatewayRoutes(r, gatewayhttp.RouteEndpoints{CountTokens: eCountTokensHTTP, GeminiNative: eGeminiNativeHTTP, OpenAIText: eOpenAITextHTTP, OpenAITokens: eOpenAITokensHTTP, ResponsesWS: eResponsesWSHTTP.ResponsesWebSocket, Models: eModelsHTTP, Messages: eMessagesHTTP, Media: eMediaHTTP, Auxiliary: eAuxiliaryHTTP, Live: eLiveHTTP, Search: eSearchHTTP, PublicUsage: ePublicUsage.Usage}, options, func(group *gin.RouterGroup) { batchhttp.RegisterGatewayRoutes(group, batch) })
	}
}

// providePaymentRouteMount binds payment handlers with user, administrator,
// backend-mode, panel, and audit guards. The returned callback passes those
// shared instances to paymenthttp.RegisterRoutes, which applies them to its
// route families.
func providePaymentRouteMount(user *paymenthttp.PaymentHandler, webhook *paymenthttp.PaymentWebhookHandler, admin *paymenthttp.AdminHandler, plans *billinghttp.PlanHandler) paymentRouteMount {
	return func(v1 *gin.RouterGroup, security httpRouteSecurity) {
		paymenthttp.RegisterRoutes(v1, user, webhook, admin, plans, paymenthttp.RouteMiddleware{JWT: security.JWT, BackendMode: security.BackendUser, Panel: security.Panel.Global(), Admin: security.Admin, Audit: security.Audit, PublicPanel: security.Panel.PublicIP()})
	}
}

// provideUserRouteMount mounts user resources after JWT, backend-mode, panel,
// and audit middleware. Team routes receive step-up protection, usage plus
// creative registrars plus task history receive the heavy-query limiter, and signed usage-export
// downloads mount on /api/v1 under the public-IP limiter.
func provideUserRouteMount(
	eSupport *supporthttp.Handler,
	eMonitoring *opshttp.UserMonitoringHandler,
	eTaskHistory *batchhttp.HistoryHandler,
	eModelMarketplace *routinghttp.MarketplaceHandler,
	eUserPromotion *promotionhttp.UserHandler,
	eSubscription *billinghttp.SubscriptionHandler,
	eAnnouncement *sitehttp.AnnouncementHandler,
	eCreative *creativehttp.CreativeHandler,
	ePasskey *identityhttp.PasskeyHandler,
	eAPIKey *apikeyhttp.APIKeyHandler[dto.Group],
	eRedeem *billinghttp.RedeemHandler,
	eUsage *usagehttp.UsageHandler,
	eTeam *teamhttp.UserHandler,
	eTotp *identityhttp.TotpHandler,
	eUser *identityhttp.UserHandler,
	eConnections *oauthConnectionService,
) userRouteMount {
	return func(v1 *gin.RouterGroup, security httpRouteSecurity) {
		authenticated := v1.Group("")
		authenticated.Use(security.JWT)
		authenticated.Use(security.BackendUser)
		// Per-user panel limits bound database load from frequent requests.
		authenticated.Use(security.Panel.Global())
		// Audit user mutations, including TOTP changes, step-up verification, and password changes.
		authenticated.Use(security.Audit)
		identityhttp.RegisterUserRoutes(authenticated, eUser, eTotp, ePasskey)
		mcphttp.RegisterExternalRoutes(authenticated, security.Panel.Heavy())
		eConnections.registerOAuthConnectionRoutes(authenticated)
		mcphttp.RegisterConnectedRoutes(authenticated, security.Panel.Heavy(), eConnections)
		promotionhttp.RegisterUserRoutes(authenticated, eUserPromotion)
		apikeyhttp.RegisterUserRoutes(authenticated, eAPIKey)
		routinghttp.RegisterUserMarketplaceRoutes(authenticated, eModelMarketplace)
		teamhttp.RegisterUserRoutes(authenticated, eTeam, security.StepUp)
		usagehttp.RegisterUserRoutes(authenticated, eUsage, security.Panel.Heavy())
		usagehttp.RegisterPublicExportDownloadRoutes(v1, eUsage, security.Panel.PublicIP())
		creativehttp.RegisterUserRoutes(authenticated, eCreative, security.Panel.Heavy())
		batchhttp.RegisterUserHistory(authenticated, eTaskHistory, security.Panel.Heavy())
		sitehttp.RegisterUserRoutes(authenticated, eAnnouncement)
		supporthttp.RegisterUser(authenticated, eSupport)
		opshttp.RegisterUserMonitoring(authenticated, eMonitoring, security.Panel.Heavy())
		billinghttp.RegisterUserRoutes(authenticated, eRedeem, eSubscription)
	}
}
