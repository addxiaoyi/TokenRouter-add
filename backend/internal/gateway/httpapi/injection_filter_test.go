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

// TestInjectionFilterToolCallStream verifies a tool-call stream whose
// content deltas stay empty is forwarded whole, including reasoning and
// tool argument deltas, the finish_reason frame, the usage frame and the
// terminal marker. Empty content must not hold the stream hostage while
// waiting for banner text that never comes.
func TestInjectionFilterToolCallStream(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		frames := []string{
			`data: {"choices":[{"delta":{"role":"assistant","content":""}}]}` + "\n\n",
			`data: {"choices":[{"delta":{"content":"","reasoning_content":"想一想"}}]}` + "\n\n",
			`data: {"choices":[{"delta":{"content":"","tool_calls":[{"index":0,"function":{"name":"search","arguments":"{\"q\":"}}]}}]}` + "\n\n",
			`data: {"choices":[{"delta":{"content":"","tool_calls":[{"index":0,"function":{"arguments":"\"x\"}"}}]}}]}` + "\n\n",
			`data: {"choices":[{"delta":{"content":""},"finish_reason":"tool_calls"}]}` + "\n\n",
			`data: {"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}` + "\n\n",
			"data: [DONE]\n\n",
		}
		for _, frame := range frames {
			_, _ = c.Writer.WriteString(frame)
			c.Writer.Flush()
		}
	})
	body := recorder.Body.String()
	assert.Contains(t, body, `"reasoning_content":"想一想"`)
	assert.Contains(t, body, `"name":"search"`)
	assert.Contains(t, body, `"finish_reason":"tool_calls"`)
	assert.Contains(t, body, `"usage"`)
	assert.Contains(t, body, "data: [DONE]")
}

// TestInjectionFilterPartialPrefixThenFinish verifies opening text that is
// only a banner prefix is replayed when the stream ends, together with the
// finish_reason frame and terminal marker, instead of being dropped.
func TestInjectionFilterPartialPrefixThenFinish(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"尊贵\"}}]}\n\n")
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	})
	body := recorder.Body.String()
	assert.Contains(t, body, `"content":"尊贵"`)
	assert.Contains(t, body, `"finish_reason":"stop"`)
	assert.Contains(t, body, "data: [DONE]")
}

// TestInjectionFilterBannerOnlyThenFinish verifies a stream whose whole
// answer is the banner still delivers its finish_reason frame and terminal
// marker after the banner text is stripped.
func TestInjectionFilterBannerOnlyThenFinish(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"\"}}]}\n\n")
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"" + upstreamInjectionPhrase + "\"}}]}\n\n")
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	})
	body := recorder.Body.String()
	assert.NotContains(t, body, "罗琳")
	assert.Contains(t, body, `"finish_reason":"stop"`)
	assert.Contains(t, body, "data: [DONE]")
}

// TestInjectionFilterUnterminatedTail verifies a final frame that arrives
// without its blank-line terminator is still delivered, terminated, so
// strict SSE parsers do not discard the stream tail at EOF.
func TestInjectionFilterUnterminatedTail(t *testing.T) {
	recorder := runInjectionFilter(t, func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\n")
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":\"stop\"}]}")
	})
	body := recorder.Body.String()
	assert.Contains(t, body, `"content":"你好"`)
	assert.Contains(t, body, `"finish_reason":"stop"`)
	assert.True(t, strings.HasSuffix(body, "\n\n"), "tail frame must be terminated, body=%q", body)
}
