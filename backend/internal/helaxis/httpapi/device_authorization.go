package httpapi

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/helaxis"
	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/pkg/locale"
	"github.com/TokenFlux/TokenRouter/internal/protocol"
	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// device_authorization.go exposes native pairing and authenticated browser
// consent endpoints for the supported desktop clients (helAxis, Magpie, and
// OpenCode) through both the generic OAuth device routes and the legacy
// helAxis routes. Device-code requests and one-time credential
// responses use no-store headers, while browser review and approval rely on
// the caller's ordinary website JWT middleware and current personal account.
// The handlers resolve configured public addresses before delegating to the
// authorization service, so each step uses deployment-owned destinations.
//
// Inference endpoints share a deployment prefix that may sit below the host
// root. URL resolution normalizes the OpenAI version suffix once, then derives
// each protocol address from that complete URL. Browser review and approval
// receive the same protocol availability as native polling, while only native
// polling returns the resolved addresses alongside an issued credential.

// PublicURLs supplies deployment-configured website and inference addresses.
type PublicURLs func(context.Context) (frontendURL string, apiBaseURL string, err error)

// Handler translates device pairing requests into the shared authorization service.
type Handler struct {
	Service *helaxis.Service // device ceremony and credential issuer
	URLs    PublicURLs       // configured public endpoint resolver
}

// startRequest names the supported native client in the pairing request.
type startRequest struct {
	ClientName string `json:"client_name" binding:"required"` // supported client label, canonicalized by the service
}

// statusRequest carries the opaque native polling capability only in request bodies.
type statusRequest struct {
	DeviceCode string `json:"device_code" binding:"required"` // native-only polling capability
}

// approvalRequest selects one current personal group for a displayed approval code.
type approvalRequest struct {
	UserCode string `json:"user_code" binding:"required"`     // browser's human-readable pairing identifier
	GroupID  int64  `json:"group_id" binding:"required,gt=0"` // currently authorized group choice
}

// Start returns website navigation and an opaque polling capability to the
// native caller. Configured URLs are resolved before pairing creation so the
// browser never receives an unconfigured or request-controlled destination.
func (h *Handler) Start(c *gin.Context) {
	privateResponse(c)
	var request startRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.BadRequest(c, "A supported desktop client name is required")
		return
	}
	frontendURL, _, _, err := h.publicURLs(c.Request.Context())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	result, err := h.Service.Start(c.Request.Context(), request.ClientName, frontendURL, time.Now())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, result)
}

// Poll exchanges one approved pairing for a native-only group credential.
// The handler receives device codes in POST bodies, keeps responses private,
// and delegates one-time consumption before any API Key is created.
func (h *Handler) Poll(c *gin.Context) {
	privateResponse(c)
	var request statusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.BadRequest(c, "A device code is required")
		return
	}
	_, baseURL, protocolURLs, err := h.publicURLs(c.Request.Context())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	result, err := h.Service.Poll(c.Request.Context(), request.DeviceCode, baseURL, protocolURLs, time.Now())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, result)
}

// Review shows a pending request and choices for the currently authenticated
// browser account. It excludes device codes and credentials, and every review
// refreshes current group permissions rather than trusting browser-supplied choices.
func (h *Handler) Review(c *gin.Context) {
	privateResponse(c)
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		httpx.Unauthorized(c, "User not authenticated")
		return
	}
	_, _, protocolURLs, err := h.publicURLs(c.Request.Context())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	result, err := h.Service.Review(c.Request.Context(), subject.UserID, c.Query("user_code"), locale.FromContext(c.Request.Context()), protocolURLs, time.Now())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, result)
}

// Approve records one signed-in user's selected group for native exchange.
// The browser receives a public completion summary only; the native polling
// capability remains the sole route that can receive an issued credential.
func (h *Handler) Approve(c *gin.Context) {
	privateResponse(c)
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		httpx.Unauthorized(c, "User not authenticated")
		return
	}
	var request approvalRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.BadRequest(c, "An approval code and available group are required")
		return
	}
	_, _, protocolURLs, err := h.publicURLs(c.Request.Context())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	group, err := h.Service.Approve(c.Request.Context(), subject.UserID, request.UserCode, request.GroupID, locale.FromContext(c.Request.Context()), protocolURLs, time.Now())
	if err != nil {
		httpx.ErrorFrom(c, err)
		return
	}
	httpx.Success(c, gin.H{"status": "approved", "group": group})
}

// publicURLs validates configured HTTPS addresses and normalizes the gateway
// version path. An absent API address uses the configured website address,
// including its complete deployment prefix.
func (h *Handler) publicURLs(ctx context.Context) (string, string, helaxis.ProtocolBaseURLs, error) {
	frontendURL, apiURL, err := h.URLs(ctx)
	if err != nil {
		return "", "", nil, err
	}
	frontend, err := url.Parse(strings.TrimRight(strings.TrimSpace(frontendURL), "/"))
	if err != nil || frontend.Scheme != "https" || frontend.Host == "" || frontend.User != nil || frontend.RawQuery != "" || frontend.Fragment != "" {
		return "", "", nil, helaxis.ErrAuthorizationUnavailable
	}
	if strings.TrimSpace(apiURL) == "" {
		apiURL = frontend.String()
	}
	api, err := url.Parse(strings.TrimRight(strings.TrimSpace(apiURL), "/"))
	if err != nil || api.Scheme != "https" || api.Host == "" || api.User != nil || api.RawQuery != "" || api.Fragment != "" {
		return "", "", nil, helaxis.ErrAuthorizationUnavailable
	}
	if !strings.HasSuffix(api.Path, "/v1") {
		api.Path = strings.TrimRight(api.Path, "/") + "/v1"
	}
	return frontend.String(), api.String(), protocolBaseURLs(api), nil
}

// protocolBaseURLs derives native protocol endpoints from the complete validated
// deployment URL. The caller supplies an HTTPS API URL ending in /v1, with user
// information, queries, and fragments already rejected by publicURLs. Removing
// only that version suffix preserves any deployment prefix for Anthropic and
// Gemini, while OpenAI endpoints retain the normalized API URL. Consequently,
// all protocol adapters address the same configured deployment even when a
// reverse proxy mounts the gateway below the host root.
func protocolBaseURLs(api *url.URL) helaxis.ProtocolBaseURLs {
	baseURL := api.String()
	gatewayURL := strings.TrimSuffix(baseURL, "/v1")
	return helaxis.ProtocolBaseURLs{
		protocol.ProtocolAnthropicMessages:     gatewayURL,
		protocol.ProtocolOpenAIResponses:       baseURL,
		protocol.ProtocolResponsesCompact:      baseURL,
		protocol.ProtocolOpenAIChatCompletions: baseURL,
		protocol.ProtocolGeminiGenerateContent: gatewayURL + "/v1beta",
	}
}

// privateResponse keeps authorization payloads out of browser caches and referrers.
func privateResponse(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("Pragma", "no-cache")
	c.Header("Referrer-Policy", "no-referrer")
}
