package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// cctest.go relays explicitly authorized checks to CCTest's fixed official API.
// The site JWT authenticates the local route, while a separate service key
// authenticates CCTest. The target key belongs only in the vendor's check body.
// No credentials, tasks, or reports are persisted by this relay, and neither
// request bodies nor upstream error bodies enter its diagnostic messages.
//
// Paid submissions have no automatic retry or redirect. A transport failure,
// server error, or malformed admission reply leaves the submission uncertain;
// callers recover an existing task instead of assuming that another submission
// is free. Responses expose an allowlist of report fields and redact supplied
// credentials from vendor-controlled strings before returning them to the browser.

const (
	// Request and reply limits bound transient credential and report processing
	// independently of the application's larger gateway upload limits.
	cctestRequestLimit = 16 << 10
	cctestReplyLimit   = 1 << 20
	cctestOrigin       = "https://cctest.ai/api/v1/check"
)

// Task identifiers remain path segments, never user-controlled upstream URLs.
var cctestTaskID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// CCTestHandler owns the fixed-origin transport for independently authorized checks.
type CCTestHandler struct {
	client *http.Client // fixed-origin vendor transport
}

// cctestInput separates third-party credentials from the site's bearer authorization.
type cctestInput struct {
	ServiceKey      string `json:"service_key"`       // CCTest service credential
	URL             string `json:"url"`               // target HTTPS base
	APIKey          string `json:"api_key"`           // target model credential
	Model           string `json:"model"`             // requested model identifier
	CheckTokenUsage bool   `json:"check_token_usage"` // optional token auditing
	Consent         bool   `json:"consent"`           // confirmed third-party charges
}

// cctestMetrics contains optional vendor observations in their published units.
type cctestMetrics struct {
	LatencyMS    *float64 `json:"latencyMs,omitempty"`    // milliseconds
	TTFBMS       *float64 `json:"ttfbMs,omitempty"`       // milliseconds
	TokensPerSec *float64 `json:"tokensPerSec,omitempty"` // tokens per second
	InputTokens  *float64 `json:"inputTokens,omitempty"`  // input token count
	OutputTokens *float64 `json:"outputTokens,omitempty"` // output token count
}

// cctestAudit retains numeric summaries without exposing vendor prompts or replies.
type cctestAudit struct {
	TotalCost         *float64 `json:"totalCost,omitempty"`         // vendor reported cost
	BaselineTotalCost *float64 `json:"baselineTotalCost,omitempty"` // vendor baseline cost
	OverallRatio      *float64 `json:"overallRatio,omitempty"`      // observed baseline ratio
	CacheHitRate      *float64 `json:"cacheHitRate,omitempty"`      // percent
}

// cctestReport exposes selected vendor observations, independently of local assessments.
type cctestReport struct {
	Status        string             `json:"status"`               // vendor task state
	Step          int                `json:"step"`                 // vendor step number
	StepName      string             `json:"stepName"`             // vendor step label
	Progress      float64            `json:"progress"`             // completion fraction
	ExpectedModel string             `json:"expectedModel"`        // claimed model identifier
	ResponseModel string             `json:"responseModel"`        // observed model identifier
	Scores        map[string]float64 `json:"scores"`               // published check scores
	VerdictKey    string             `json:"verdictKey"`           // vendor verdict code
	Total         *float64           `json:"total,omitempty"`      // vendor total score
	StreamChannel string             `json:"streamChannel"`        // streaming channel label
	NonStream     string             `json:"nonStreamChannel"`     // nonstreaming channel label
	HasVertex     *bool              `json:"hasVertex,omitempty"`  // vendor Vertex observation
	Metrics       *cctestMetrics     `json:"metrics,omitempty"`    // optional timing observations
	TokenAudit    *cctestAudit       `json:"tokenAudit,omitempty"` // optional numeric token audit
}

// NewCCTestHandler constructs a bounded vendor client with redirects disabled.
// A nil transport selects Go's shared default pool; callers may supply a transport
// for offline contract verification. Every outgoing URL still uses cctestOrigin.
func NewCCTestHandler(transport http.RoundTripper) *CCTestHandler {
	return &CCTestHandler{client: &http.Client{
		Transport: transport,
		Timeout:   25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// RegisterCCTest mounts credential-bearing operations beneath authenticated panel guards.
// The caller supplies JWT, backend-mode, and rate-limit middleware. These POST
// bodies bypass mutation auditing because they contain temporary third-party keys.
func RegisterCCTest(group *gin.RouterGroup) {
	handler := NewCCTestHandler(nil)
	group.POST("/tasks", handler.Start)
	group.POST("/tasks/:id/read", handler.Read)
}

// Start admits one paid vendor check after validating consent and separate keys.
// A successful vendor reply returns its task identifier. Uncertain outcomes remain
// explicit errors, and the caller must check vendor history before submitting again.
func (h *CCTestHandler) Start(c *gin.Context) {
	input, ok := bindCCTest(c)
	if !ok {
		return
	}
	target, err := url.Parse(strings.TrimSpace(input.URL))
	if !input.Consent || err != nil || !validCCTestTarget(target) ||
		!validCCTestKey(input.APIKey) || strings.TrimSpace(input.Model) == "" ||
		len(input.Model) > 200 || strings.ContainsAny(input.Model, "\r\n") {
		cctestError(c, http.StatusBadRequest, "CCTEST_INVALID_INPUT")
		return
	}
	payload := map[string]any{
		"url": target.String(), "apiKey": input.APIKey,
		"model": strings.TrimSpace(input.Model), "checkTokenUsage": input.CheckTokenUsage,
	}
	body, ok := h.exchange(c, input.ServiceKey, "", payload)
	if !ok {
		return
	}
	var admitted struct {
		TaskID string `json:"taskId"` // vendor task identifier
	}
	if json.Unmarshal(body, &admitted) != nil || !cctestTaskID.MatchString(admitted.TaskID) {
		cctestError(c, http.StatusBadGateway, "CCTEST_SUBMISSION_UNKNOWN")
		return
	}
	httpx.Success(c, admitted)
}

// Read retrieves an existing task using its independent service authorization.
// Read uses POST locally to keep the service key out of URLs. Only the vendor
// request uses GET; task access remains subject to CCTest's service-key permissions.
func (h *CCTestHandler) Read(c *gin.Context) {
	input, ok := bindCCTest(c)
	if !ok {
		return
	}
	id := c.Param("id")
	if !cctestTaskID.MatchString(id) {
		cctestError(c, http.StatusBadRequest, "CCTEST_INVALID_INPUT")
		return
	}
	body, ok := h.exchange(c, input.ServiceKey, id, nil)
	if !ok {
		return
	}
	var report cctestReport
	if json.Unmarshal(body, &report) != nil {
		cctestError(c, http.StatusBadGateway, "CCTEST_INVALID_REPORT")
		return
	}
	switch report.Status {
	case "pending", "running", "done", "error":
	default:
		cctestError(c, http.StatusBadGateway, "CCTEST_INVALID_REPORT")
		return
	}
	// Vendor fields may echo the supplied service credential. Keep display strings
	// bounded and redact that key before projecting the report into the local response.
	for _, field := range []*string{&report.StepName, &report.ExpectedModel, &report.ResponseModel, &report.StreamChannel, &report.NonStream} {
		*field = strings.ReplaceAll(*field, input.ServiceKey, "[redacted]")
		if len(*field) > 200 {
			*field = ""
		}
	}
	switch report.VerdictKey {
	case "official", "official_flawed", "unofficial", "reversed", "not_claude":
	default:
		report.VerdictKey = "unknown"
	}
	scores := make(map[string]float64)
	for _, name := range []string{"tag_check", "stream_structure", "non_stream", "websearch", "signature_proto", "output_config", "server_tool", "knowledge", "model_attribution", "doc_recognition", "image_recognition"} {
		if value, exists := report.Scores[name]; exists {
			scores[name] = value
		}
	}
	report.Scores = scores
	if report.Progress < 0 {
		report.Progress = 0
	} else if report.Progress > 1 {
		report.Progress = 1
	}
	httpx.Success(c, report)
}

// exchange performs exactly one application-level request to the fixed vendor origin.
// Redirects and upstream error bodies are discarded. Admission failures that could
// follow remote execution use an unknown-outcome code, while reads remain retryable.
func (h *CCTestHandler) exchange(c *gin.Context, key, taskID string, payload any) ([]byte, bool) {
	method, endpoint := http.MethodGet, cctestOrigin+"/"+taskID
	var encoded []byte
	if taskID == "" {
		method, endpoint = http.MethodPost, cctestOrigin
		var err error
		encoded, err = json.Marshal(payload)
		if err != nil {
			cctestError(c, http.StatusBadRequest, "CCTEST_INVALID_INPUT")
			return nil, false
		}
	}
	request, err := http.NewRequestWithContext(c.Request.Context(), method, endpoint, bytes.NewReader(encoded))
	if err != nil {
		cctestError(c, http.StatusBadRequest, "CCTEST_INVALID_INPUT")
		return nil, false
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	reply, err := h.client.Do(request)
	if err != nil {
		cctestExchangeFailed(c, taskID)
		return nil, false
	}
	// Close each response before returning so polling can reuse the shared pool;
	// rejected bodies stay unread. Closure errors do not change the vendor's admission outcome.
	defer func() {
		_ = reply.Body.Close()
	}()
	if reply.StatusCode < 200 || reply.StatusCode >= 300 {
		reason := "CCTEST_REJECTED"
		switch reply.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			reason = "CCTEST_AUTH"
		case http.StatusPaymentRequired:
			reason = "CCTEST_QUOTA"
		case http.StatusTooManyRequests:
			reason = "CCTEST_RATE_LIMIT"
		default:
			if reply.StatusCode >= 500 || reply.StatusCode < 400 || reply.StatusCode == http.StatusRequestTimeout {
				cctestExchangeFailed(c, taskID)
				return nil, false
			}
		}
		cctestError(c, http.StatusBadGateway, reason)
		return nil, false
	}
	body, err := io.ReadAll(io.LimitReader(reply.Body, cctestReplyLimit+1))
	if err != nil || len(body) > cctestReplyLimit {
		cctestExchangeFailed(c, taskID)
		return nil, false
	}
	return body, true
}

// bindCCTest validates bounded JSON and keeps credentials in request-local memory.
// Invalid bodies receive a fixed error without validation details, because decoder
// messages and upstream diagnostics can include the submitted secret values.
func bindCCTest(c *gin.Context) (cctestInput, bool) {
	c.Header("Cache-Control", "private, no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, cctestRequestLimit)
	var input cctestInput
	if httpx.BindJSONStrict(c, &input) != nil || !validCCTestKey(input.ServiceKey) {
		cctestError(c, http.StatusBadRequest, "CCTEST_INVALID_INPUT")
		return cctestInput{}, false
	}
	return input, true
}

// validCCTestKey rejects empty, oversized, or multiline vendor credential values.
func validCCTestKey(key string) bool {
	return strings.TrimSpace(key) == key && key != "" && len(key) <= 4096 && !strings.ContainsAny(key, "\r\n")
}

// validCCTestTarget accepts HTTPS destinations without embedded credentials or parameters.
// CCTest receives this address rather than the local HTTP client. Private literal
// addresses and local hostnames are rejected before passing the target to CCTest.
func validCCTestTarget(target *url.URL) bool {
	if target == nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil || target.RawQuery != "" || target.Fragment != "" || len(target.String()) > 2048 {
		return false
	}
	host := strings.ToLower(target.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return false
	}
	if address, err := netip.ParseAddr(host); err == nil {
		address = address.Unmap()
		return address.IsGlobalUnicast() && !address.IsPrivate()
	}
	return strings.Contains(host, ".")
}

// cctestExchangeFailed distinguishes uncertain paid submissions from failed progress reads.
func cctestExchangeFailed(c *gin.Context, taskID string) {
	if taskID == "" {
		cctestError(c, http.StatusBadGateway, "CCTEST_SUBMISSION_UNKNOWN")
		return
	}
	cctestError(c, http.StatusBadGateway, "CCTEST_READ_FAILED")
}

// cctestError exposes a stable reason without upstream bodies or transport diagnostics.
func cctestError(c *gin.Context, status int, reason string) {
	httpx.ErrorWithDetails(c, status, "CCTest request could not be completed", reason, nil)
}
