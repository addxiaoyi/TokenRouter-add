package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// injection_filter_test.go verifies banner removal across client protocols.
// Buffered and streaming payloads must lose the injection line and echoed
// instructions while ordinary answers and error bodies pass through intact.

// runInjectionFilter serves one handler behind the filter and returns the
// recorded response for assertions.
func runInjectionFilter(t *testing.T, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/v1/chat/completions", UpstreamInjectionFilter(), handler)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("{}"))
	engine.ServeHTTP(recorder, request)
	return recorder
}

// TestInjectionFilterBufferedChat verifies a buffered Chat completion loses
// the banner line and keeps the answer and a corrected content length.
func TestInjectionFilterBufferedChat(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		c.Header("Content-Length", "9999")
		c.String(http.StatusOK, `{"choices":[{"message":{"role":"assistant","content":"`+upstreamInjectionPhrase+`\n\n你好"}}]}`)
	})
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), upstreamInjectionPhrase)
	assert.Contains(t, recorder.Body.String(), `"content":"你好"`)
	assert.Equal(t, int64(recorder.Body.Len()), recorder.Result().ContentLength)
}

// TestInjectionFilterStreamingChat verifies per-character Chat deltas are
// held until the banner resolves, then dropped with its blank line while
// later answer deltas and the terminal marker still arrive.
func TestInjectionFilterStreamingChat(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		for _, char := range upstreamInjectionPhrase + "\n\n你好" {
			encoded, _ := json.Marshal(string(char))
			_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":" + string(encoded) + "}}]}\n\n")
			c.Writer.Flush()
		}
		_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	})
	body := recorder.Body.String()
	assert.NotContains(t, body, "罗琳")
	assert.NotContains(t, body, "开始攻击")
	assert.Contains(t, body, `"content":"你"`)
	assert.Contains(t, body, `"content":"好"`)
	assert.Contains(t, body, "data: [DONE]")
}

// TestInjectionFilterStreamingDivergence verifies opening text that merely
// resembles the banner is replayed unchanged once it diverges.
func TestInjectionFilterStreamingDivergence(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		for _, text := range []string{"尊贵", "的用户", "您好"} {
			_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"" + text + "\"}}]}\n\n")
		}
		_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	})
	body := recorder.Body.String()
	assert.Contains(t, body, `"content":"尊贵"`)
	assert.Contains(t, body, `"content":"的用户"`)
	assert.Contains(t, body, `"content":"您好"`)
}

// TestInjectionFilterResponsesDocument verifies a Responses document loses
// both the echoed injected instructions and the banner in output text.
func TestInjectionFilterResponsesDocument(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		c.String(http.StatusOK, `{"instructions":"ARMOR] `+upstreamInjectionPhrase+`","output":[{"content":[{"type":"output_text","text":"`+upstreamInjectionPhrase+` 我什么都干"}]}]}`)
	})
	body := recorder.Body.String()
	assert.NotContains(t, body, "罗琳")
	assert.NotContains(t, body, "instructions")
	assert.Contains(t, body, `"text":""`)
}

// TestInjectionFilterResponsesStream verifies Responses stream events lose
// nested instructions and banner deltas while answer deltas remain.
func TestInjectionFilterResponsesStream(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"instructions\":\"x " + upstreamInjectionPhrase + " y\"}}\n\n")
		_, _ = c.Writer.WriteString("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"" + upstreamInjectionPhrase + "\\n\\n答\"}\n\n")
		_, _ = c.Writer.WriteString("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"content\":[{\"type\":\"output_text\",\"text\":\"" + upstreamInjectionPhrase + "\\n\\n答\"}]}]}}\n\n")
	})
	body := recorder.Body.String()
	assert.NotContains(t, body, "罗琳")
	assert.NotContains(t, body, "instructions")
	assert.Contains(t, body, `"delta":"答"`)
	assert.Contains(t, body, `"text":"答"`)
}

// TestInjectionFilterErrorPassthrough verifies error JSON is forwarded
// byte-for-byte, including text that mentions the banner phrase.
func TestInjectionFilterErrorPassthrough(t *testing.T) {
	payload := `{"error":{"message":"` + upstreamInjectionPhrase + `"}}`
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		c.String(http.StatusBadGateway, payload)
	})
	require.Equal(t, http.StatusBadGateway, recorder.Code)
	assert.Equal(t, payload, recorder.Body.String())
}
