package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/modelquality/httpapi"
)

// cctest_test.go exercises vendor authorization and paid-admission boundaries with
// an in-memory transport. No fixture reaches CCTest or a model endpoint. Cases
// cover credential isolation, malformed admission, fixed destination, sanitized
// reports, and validation before any potentially charged vendor operation.

// cctestTransport substitutes an offline response at the outbound HTTP boundary.
type cctestTransport func(*http.Request) (*http.Response, error)

// RoundTrip delegates one outgoing request to the offline fixture callback.
func (transport cctestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

// cctestReply constructs a readable offline response without opening network sockets.
func cctestReply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

// cctestRequest runs a local handler request with a distinct site bearer token.
// The caller supplies temporary placeholder vendor credentials in the JSON body;
// no real account authorization participates in these contract checks.
func cctestRequest(handler *httpapi.CCTestHandler, path, body string) *httptest.ResponseRecorder {
	router := gin.New()
	router.POST("/tasks", handler.Start)
	router.POST("/tasks/:id/read", handler.Read)
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer site-placeholder")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

// TestCCTestStartSeparatesAuthorization inspects the exact paid request produced by
// the relay. Only the independently supplied service key authenticates CCTest;
// the target key remains in the payload and the site token never leaves.
func TestCCTestStartSeparatesAuthorization(t *testing.T) {
	calls := 0
	handler := httpapi.NewCCTestHandler(cctestTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "https://cctest.ai/api/v1/check", request.URL.String())
		require.Equal(t, http.MethodPost, request.Method)
		require.Equal(t, "Bearer vendor-placeholder", request.Header.Get("Authorization"))
		require.Empty(t, request.Header.Get("Cookie"))
		var payload map[string]any
		require.NoError(t, json.NewDecoder(request.Body).Decode(&payload))
		require.Equal(t, map[string]any{"url": "https://example.com", "apiKey": "target-placeholder", "model": "claude-example", "checkTokenUsage": true}, payload)
		return cctestReply(200, `{"taskId":"task-example"}`), nil
	}))
	reply := cctestRequest(handler, "/tasks", `{"service_key":"vendor-placeholder","url":"https://example.com","api_key":"target-placeholder","model":"claude-example","check_token_usage":true,"consent":true}`)
	require.Equal(t, 200, reply.Code)
	require.Contains(t, reply.Body.String(), `"taskId":"task-example"`)
	require.Equal(t, "private, no-store", reply.Header().Get("Cache-Control"))
	require.Equal(t, 1, calls)
}

// TestCCTestValidationPrecedesAdmission rejects missing consent and unsafe targets
// before contacting the vendor. Every case keeps the outbound call count zero,
// including unknown fields that could otherwise conceal an unexpected option.
func TestCCTestValidationPrecedesAdmission(t *testing.T) {
	for _, patch := range []map[string]any{
		{"consent": false},
		{"url": "http://example.com"},
		{"url": "https://127.0.0.1"},
		{"url": "https://example.com?key=private"},
		{"url": "https://user:pass@example.com"},
		{"service_key": "bad\r\nkey"},
		{"api_key": ""},
		{"api_key_id": 0},
		{"api_key_id": -1},
		{"api_key_id": 12},
		{"extra": "unsupported"},
	} {
		input := map[string]any{"service_key": "vendor-placeholder", "url": "https://example.com", "api_key": "target-placeholder", "model": "claude-example", "consent": true}
		maps.Copy(input, patch)
		body, err := json.Marshal(input)
		require.NoError(t, err)
		calls := 0
		handler := httpapi.NewCCTestHandler(cctestTransport(func(*http.Request) (*http.Response, error) {
			calls++
			return cctestReply(200, `{"taskId":"unexpected"}`), nil
		}))
		reply := cctestRequest(handler, "/tasks", string(body))
		require.Equal(t, 400, reply.Code)
		require.Equal(t, 0, calls)
	}
}

// TestCCTestPersonalTargetUsesServerIdentity resolves a saved personal Key under
// the authenticated subject. A submitted foreign URL cannot redirect that Key,
// and the response exposes the admitted task without returning either credential.
func TestCCTestPersonalTargetUsesServerIdentity(test *testing.T) {
	previous := http.DefaultTransport
	http.DefaultTransport = cctestTransport(func(request *http.Request) (*http.Response, error) {
		var payload map[string]any
		require.NoError(test, json.NewDecoder(request.Body).Decode(&payload))
		require.Equal(test, "https://site.example/v1", payload["url"])
		require.Equal(test, "personal-placeholder", payload["apiKey"])
		require.Equal(test, "Bearer vendor-placeholder", request.Header.Get("Authorization"))
		return cctestReply(http.StatusOK, `{"taskId":"personal-task"}`), nil
	})
	test.Cleanup(func() { http.DefaultTransport = previous })
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(authctx.ContextKeyUser, authctx.AuthSubject{UserID: 7})
	})
	resolved := 0
	httpapi.RegisterCCTest(router.Group(""), func(_ context.Context, userID, keyID int64) (string, string, error) {
		resolved++
		require.Equal(test, int64(7), userID)
		require.Equal(test, int64(12), keyID)
		return "https://site.example/v1", "personal-placeholder", nil
	})
	request := httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{"service_key":"vendor-placeholder","api_key_id":12,"url":"https://foreign.example","model":"claude-example","consent":true}`))
	request.Header.Set("Content-Type", "application/json")
	reply := httptest.NewRecorder()
	router.ServeHTTP(reply, request)
	require.Equal(test, http.StatusOK, reply.Code)
	require.Equal(test, 1, resolved)
	require.Contains(test, reply.Body.String(), "personal-task")
	require.NotContains(test, reply.Body.String(), "personal-placeholder")
	require.NotContains(test, reply.Body.String(), "vendor-placeholder")
}

// TestCCTestPersonalResolutionPrecedesAdmission rejects unavailable Key and site
// configuration results before contacting CCTest. Each failure exposes a fixed
// reason and keeps the paid-admission transport count at zero.
func TestCCTestPersonalResolutionPrecedesAdmission(test *testing.T) {
	previous := http.DefaultTransport
	calls := 0
	http.DefaultTransport = cctestTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return cctestReply(http.StatusOK, `{"taskId":"unexpected"}`), nil
	})
	test.Cleanup(func() { http.DefaultTransport = previous })
	for _, failure := range []error{httpapi.ErrCCTestKeyUnavailable, httpapi.ErrCCTestSiteURLUnavailable} {
		test.Run(failure.Error(), func(test *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set(authctx.ContextKeyUser, authctx.AuthSubject{UserID: 7})
			})
			httpapi.RegisterCCTest(router.Group(""), func(context.Context, int64, int64) (string, string, error) {
				return "", "", failure
			})
			request := httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{"service_key":"vendor-placeholder","api_key_id":12,"model":"claude-example","consent":true}`))
			request.Header.Set("Content-Type", "application/json")
			reply := httptest.NewRecorder()
			router.ServeHTTP(reply, request)
			require.Equal(test, http.StatusBadRequest, reply.Code)
			require.Contains(test, reply.Body.String(), failure.Error())
			require.Equal(test, 0, calls)
		})
	}
}

// TestCCTestAdmissionFailureIsNotRetried reproduces ambiguous admission responses.
// Each attempt performs one request and reports uncertainty without reflecting
// upstream error bodies, malformed task identifiers, or transport diagnostics.
func TestCCTestAdmissionFailureIsNotRetried(t *testing.T) {
	for _, status := range []int{0, 200, 302, 500} {
		calls := 0
		handler := httpapi.NewCCTestHandler(cctestTransport(func(*http.Request) (*http.Response, error) {
			calls++
			if status == 0 {
				return nil, errors.New("vendor-placeholder transport detail")
			}
			reply := cctestReply(status, `{"taskId":"../vendor-placeholder","error":"target-placeholder"}`)
			reply.Header.Set("Location", "https://other.example/collect")
			return reply, nil
		}))
		reply := cctestRequest(handler, "/tasks", `{"service_key":"vendor-placeholder","url":"https://example.com","api_key":"target-placeholder","model":"claude-example","consent":true}`)
		require.Equal(t, 502, reply.Code)
		require.Contains(t, reply.Body.String(), "CCTEST_SUBMISSION_UNKNOWN")
		require.NotContains(t, reply.Body.String(), "placeholder")
		require.Equal(t, 1, calls)
	}
}

// TestCCTestReadProjectsReport retrieves a vendor task without target credentials.
// The local response preserves independent vendor totals and zero measurements,
// while raw errors, unknown score keys, and audit conversation rows stay private.
func TestCCTestReadProjectsReport(t *testing.T) {
	handler := httpapi.NewCCTestHandler(cctestTransport(func(request *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodGet, request.Method)
		require.Equal(t, "https://cctest.ai/api/v1/check/task-example", request.URL.String())
		require.Equal(t, "Bearer vendor-placeholder", request.Header.Get("Authorization"))
		return cctestReply(200, `{"status":"done","total":100,"verdictKey":"official","progress":1,"stepName":"vendor-placeholder","scores":{"tag_check":0,"secret":99},"error":"target-placeholder","apiKey":"target-placeholder","metrics":{"ttfbMs":0},"tokenAudit":{"totalCost":0,"rows":["target-placeholder"]}}`), nil
	}))
	reply := cctestRequest(handler, "/tasks/task-example/read", `{"service_key":"vendor-placeholder"}`)
	require.Equal(t, 200, reply.Code)
	require.Contains(t, reply.Body.String(), `"total":100`)
	require.Contains(t, reply.Body.String(), `"tag_check":0`)
	require.Contains(t, reply.Body.String(), `"ttfbMs":0`)
	require.Contains(t, reply.Body.String(), `"totalCost":0`)
	require.NotContains(t, reply.Body.String(), "placeholder")
	require.NotContains(t, reply.Body.String(), "secret")
	require.NotContains(t, reply.Body.String(), "rows")
}

// TestCCTestVendorAuthorizationDoesNotExpireSiteSession maps third-party denial to
// a relay error. The local endpoint must not return a site-authentication 401
// or forward an upstream message that contains a temporary credential.
func TestCCTestVendorAuthorizationDoesNotExpireSiteSession(t *testing.T) {
	handler := httpapi.NewCCTestHandler(cctestTransport(func(*http.Request) (*http.Response, error) {
		return cctestReply(401, `{"error":"vendor-placeholder"}`), nil
	}))
	reply := cctestRequest(handler, "/tasks/task-example/read", `{"service_key":"vendor-placeholder"}`)
	require.Equal(t, 502, reply.Code)
	require.Contains(t, reply.Body.String(), "CCTEST_AUTH")
	require.NotContains(t, reply.Body.String(), "vendor-placeholder")
}
