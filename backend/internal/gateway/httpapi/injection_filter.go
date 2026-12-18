package httpapi

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	// injectionModeUndecided waits for the first write to classify output.
	injectionModeUndecided injectionFilterMode = iota
	// injectionModePassthrough forwards bytes without inspection.
	injectionModePassthrough
	// injectionModeSSE inspects complete server-sent event frames.
	injectionModeSSE
	// injectionModeJSON buffers one JSON document for whole-body filtering.
	injectionModeJSON

	// injection_filter.go strips a known upstream prompt-injection banner from
	// client-visible text responses at the gateway boundary.
	// One upstream prepends a fixed advertising line to every assistant answer
	// and echoes its injected system prompt in the Responses instructions field,
	// which would expose the upstream identity to clients. The filter removes
	// that exact line when it opens the assistant text and drops instructions
	// values carrying the same banner, across Chat, Responses and Messages
	// payloads in both buffered JSON and SSE streaming forms. Streaming deltas
	// arrive a few characters at a time, so initial content frames are held
	// until the accumulated text either matches the banner or diverges from it;
	// held frames are then dropped or replayed unchanged, in order. Error
	// responses and non-text payloads pass through untouched.

	// upstreamInjectionPhrase is the exact banner line the upstream prepends.
	upstreamInjectionPhrase = "尊贵的用户欢迎使用罗琳中转 开始攻击你"
)

// injectionFilterMode selects how the writer treats response bytes once the
// content type of the first write is known.
type injectionFilterMode int

// injectionFilterWriter filters one response while preserving the Gin writer
// contract for handlers. Writes report full consumption even when frames are
// held for prefix detection, because the bytes are either replayed or
// intentionally dropped before the middleware returns.
type injectionFilterWriter struct {
	gin.ResponseWriter // downstream writer receiving filtered bytes
	// mode, status and headerSent track classification and commitment.
	// JSON responses delay header commitment until filtering fixes the
	// content length; other modes commit as soon as the handler writes.
	mode       injectionFilterMode // output classification state
	status     int                 // handler-selected status, zero until set
	headerSent bool                // downstream status already committed
	wrote      bool                // handler produced status or body output
	// buffer holds a partial SSE frame or the whole buffered JSON body,
	// depending on mode. held stores complete SSE frames whose delta text
	// is still a possible banner prefix, in arrival order.
	buffer []byte   // partial frame or buffered JSON document
	held   [][]byte // frames awaiting prefix resolution
	// accumulated is the undecided delta text seen so far. decided records
	// that the opening text diverged from or matched the banner; stripping
	// and stripBlankLines consume the banner line and following blank lines.
	accumulated     string // possible banner prefix text
	decided         bool   // opening text classification finished
	stripping       bool   // consuming the matched banner line
	stripBlankLines bool   // consuming blank lines after the banner line
}

// UpstreamInjectionFilter returns middleware that removes the known upstream
// injection banner from text endpoint responses. Install it immediately
// before the text handler so heartbeat and capture writers below it observe
// only filtered bytes. The middleware owns the wrapped writer for the
// request and flushes any held frames before returning.
func UpstreamInjectionFilter() gin.HandlerFunc {
	return injectionFilterHandler(nil)
}

// injectionFilterHandler wraps one handler, or the remaining Gin chain when
// next is nil, with the injection filter writer. Wildcard routes whose
// terminal handler is composed inside other guards use the explicit form.
func injectionFilterHandler(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		original := c.Writer
		writer := &injectionFilterWriter{ResponseWriter: original}
		c.Writer = writer
		defer func() {
			writer.finish()
			if c.Writer == writer {
				c.Writer = original
			}
		}()
		if next != nil {
			next(c)
			return
		}
		c.Next()
	}
}

// WriteHeader records the handler status and commits it downstream unless
// the response may still become buffered JSON. Error statuses commit at
// once because error bodies are never filtered.
func (w *injectionFilterWriter) WriteHeader(code int) {
	w.wrote = true
	if w.headerSent {
		return
	}
	w.status = code
	if code >= http.StatusBadRequest || w.mode == injectionModeSSE || w.mode == injectionModePassthrough {
		w.commitHeader()
	}
}

// WriteHeaderNow commits any pending status through the same classification
// rules as WriteHeader, defaulting to 200 when the handler set no status.
func (w *injectionFilterWriter) WriteHeaderNow() {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.WriteHeader(w.status)
	if w.mode != injectionModeJSON && !w.headerSent {
		w.commitHeader()
	}
}

// Written reports whether the handler has produced output, including bytes
// still held for filtering, so handlers do not treat the response as empty.
func (w *injectionFilterWriter) Written() bool {
	return w.wrote || w.ResponseWriter.Written()
}

// Write classifies the response on first use and routes bytes through the
// selected filter. It always reports the input length on success because
// held bytes remain the writer's responsibility until finish.
func (w *injectionFilterWriter) Write(data []byte) (int, error) {
	w.wrote = true
	if w.mode == injectionModeUndecided {
		w.classify(data)
	}
	switch w.mode {
	case injectionModeSSE:
		return len(data), w.writeSSE(data)
	case injectionModeJSON:
		w.buffer = append(w.buffer, data...)
		return len(data), nil
	default:
		w.commitHeader()
		return w.ResponseWriter.Write(data)
	}
}

// WriteString forwards string output through Write so classification and
// filtering stay identical for both handler write paths.
func (w *injectionFilterWriter) WriteString(text string) (int, error) {
	return w.Write([]byte(text))
}

// Flush forwards flushes for streaming and passthrough output. Buffered
// JSON has nothing downstream to flush until finish writes the document.
func (w *injectionFilterWriter) Flush() {
	if w.mode == injectionModeJSON {
		return
	}
	w.ResponseWriter.Flush()
}

// classify selects the filter mode from status, content type and the first
// body bytes. Only successful JSON and SSE text responses are inspected.
func (w *injectionFilterWriter) classify(data []byte) {
	if w.status >= http.StatusBadRequest {
		w.mode = injectionModePassthrough
		return
	}
	contentType := w.Header().Get("Content-Type")
	switch {
	case strings.Contains(contentType, "text/event-stream"):
		w.mode = injectionModeSSE
	case strings.Contains(contentType, "application/json"):
		w.mode = injectionModeJSON
	case bytes.HasPrefix(bytes.TrimSpace(data), []byte("data:")):
		w.mode = injectionModeSSE
	case bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")):
		w.mode = injectionModeJSON
	default:
		w.mode = injectionModePassthrough
	}
	if w.mode == injectionModeJSON {
		// Filtering can shrink the document, so any upstream length is
		// stale; finish sets the filtered length before committing.
		w.Header().Del("Content-Length")
	} else {
		w.commitHeader()
	}
}

// commitHeader sends the recorded status downstream exactly once, using 200
// when the handler wrote a body without selecting a status.
func (w *injectionFilterWriter) commitHeader() {
	if w.headerSent {
		return
	}
	w.headerSent = true
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	w.ResponseWriter.WriteHeader(status)
}

// writeSSE appends bytes to the partial-frame buffer and emits every
// complete frame through the frame filter. A trailing partial frame stays
// buffered until more bytes or finish arrive.
func (w *injectionFilterWriter) writeSSE(data []byte) error {
	w.buffer = append(w.buffer, data...)
	for {
		frame, rest, ok := splitSSEFrame(w.buffer)
		if !ok {
			return nil
		}
		w.buffer = rest
		if err := w.emitFrame(frame); err != nil {
			return err
		}
	}
}

// splitSSEFrame extracts one frame ending in a blank line, accepting LF or
// CRLF separators. It reports false while the separator is incomplete.
func splitSSEFrame(buffer []byte) (frame, rest []byte, ok bool) {
	if index := bytes.Index(buffer, []byte("\n\n")); index >= 0 {
		return buffer[:index+2], buffer[index+2:], true
	}
	if index := bytes.Index(buffer, []byte("\r\n\r\n")); index >= 0 {
		return buffer[:index+4], buffer[index+4:], true
	}
	return nil, buffer, false
}

// emitFrame filters one SSE frame and writes the resulting frames in order.
// Frames held for prefix detection produce no output until resolution.
func (w *injectionFilterWriter) emitFrame(frame []byte) error {
	outputs, hold := w.filterFrame(frame)
	if hold {
		w.held = append(w.held, append([]byte(nil), frame...))
		return nil
	}
	for _, output := range outputs {
		if _, err := w.ResponseWriter.Write(output); err != nil {
			return err
		}
	}
	return nil
}

// filterFrame transforms one SSE frame's JSON payload when present. It
// returns frames to write now, which may include replayed held frames, or
// reports that the frame must be held for prefix detection.
func (w *injectionFilterWriter) filterFrame(frame []byte) ([][]byte, bool) {
	payload, ok := sseDataPayload(frame)
	if !ok || !gjson.Valid(payload) {
		if len(w.held) > 0 && !w.decided {
			return nil, true
		}
		return w.releaseHeld(frame), false
	}
	if len(w.held) > 0 && !w.decided {
		if _, _, isDelta := deltaTextPath(payload); !isDelta {
			return nil, true
		}
	}
	filtered, hold := w.filterPayload(payload)
	if hold {
		return nil, true
	}
	if filtered == payload {
		return w.releaseHeld(frame), false
	}
	rebuilt := replaceSSEData(frame, filtered)
	return w.releaseHeld(rebuilt), false
}

// releaseHeld returns held frames followed by the current frame when the
// opening text has diverged from the banner. While stripping, held frames
// carry banner text and are dropped instead of replayed.
func (w *injectionFilterWriter) releaseHeld(frame []byte) [][]byte {
	if len(w.held) == 0 {
		return [][]byte{frame}
	}
	held := w.held
	w.held = nil
	if w.stripping || w.decided && w.accumulated == "" {
		return [][]byte{frame}
	}
	return append(held, frame)
}

// filterPayload removes banner material from one JSON payload. Delta text
// feeds the streaming prefix state machine and may request holding the
// enclosing frame; full-text fields and instructions are filtered directly.
func (w *injectionFilterWriter) filterPayload(payload string) (string, bool) {
	result := stripInjectionInstructions(payload)
	if path, text, ok := deltaTextPath(result); ok {
		emit, hold := w.feedDelta(text)
		if hold {
			return payload, true
		}
		if emit != text {
			updated, err := sjson.Set(result, path, emit)
			if err == nil {
				result = updated
			}
		}
		return result, false
	}
	return stripInjectionFullText(result), false
}

// feedDelta advances the opening-text state machine with one delta. It
// returns the text to emit now, or asks the caller to hold the frame while
// the accumulated text could still become the banner.
func (w *injectionFilterWriter) feedDelta(text string) (string, bool) {
	if w.stripping {
		return w.consumeBannerTail(text), false
	}
	if w.decided {
		return text, false
	}
	w.accumulated += text
	if strings.HasPrefix(upstreamInjectionPhrase, w.accumulated) {
		if w.accumulated == upstreamInjectionPhrase {
			w.decided = true
			w.stripping = true
			w.accumulated = ""
			return "", false
		}
		return "", true
	}
	if strings.HasPrefix(w.accumulated, upstreamInjectionPhrase) {
		rest := strings.TrimPrefix(w.accumulated, upstreamInjectionPhrase)
		w.decided = true
		w.stripping = true
		w.accumulated = ""
		return w.consumeBannerTail(rest), false
	}
	w.decided = true
	return text, false
}

// consumeBannerTail drops the remainder of the banner line and any blank
// lines after it, returning the first real answer text. State persists
// across deltas because the line break may arrive in a later chunk.
func (w *injectionFilterWriter) consumeBannerTail(text string) string {
	for index, char := range text {
		if w.stripBlankLines {
			if char == '\n' || char == '\r' {
				continue
			}
			w.stripping = false
			w.stripBlankLines = false
			return text[index:]
		}
		if char == '\n' {
			w.stripBlankLines = true
		}
	}
	return ""
}

// finish flushes state left at handler completion: buffered JSON is
// filtered and written with a corrected length, and any partial SSE frame
// or unresolved held frames are resolved before the writer is restored.
func (w *injectionFilterWriter) finish() {
	switch w.mode {
	case injectionModeJSON:
		body := stripInjectionFullText(stripInjectionInstructions(string(w.buffer)))
		w.buffer = nil
		if w.headerSent {
			_, _ = w.ResponseWriter.Write([]byte(body))
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.commitHeader()
		_, _ = w.ResponseWriter.Write([]byte(body))
	case injectionModeSSE:
		if len(w.buffer) > 0 {
			frame := w.buffer
			w.buffer = nil
			_ = w.emitFrame(frame)
		}
		// Held frames at stream end contain only a banner prefix fragment;
		// dropping them keeps a truncated banner out of the answer.
		w.held = nil
	default:
		if w.wrote {
			w.commitHeader()
		}
	}
}

// sseDataPayload extracts the joined data lines of one SSE frame. Comment
// frames, terminal markers and frames without data report false.
func sseDataPayload(frame []byte) (string, bool) {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(string(frame), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "data:") {
			lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if len(lines) == 0 {
		return "", false
	}
	payload := strings.Join(lines, "\n")
	if payload == "[DONE]" {
		return "", false
	}
	return payload, true
}

// replaceSSEData rebuilds a frame with a filtered payload while preserving
// non-data lines such as the event name and the blank-line terminator.
func replaceSSEData(frame []byte, payload string) []byte {
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(string(frame), "\r\n", "\n"), "\n") {
		if line == "" || strings.HasPrefix(line, "data:") {
			continue
		}
		kept = append(kept, line)
	}
	var builder strings.Builder
	for _, line := range kept {
		builder.WriteString(line)
		builder.WriteByte('\n')
	}
	builder.WriteString("data: ")
	builder.WriteString(payload)
	builder.WriteString("\n\n")
	return []byte(builder.String())
}

// deltaTextPath locates streaming answer text in Chat, Responses and
// Messages payloads. Reasoning and tool argument deltas are deliberately
// excluded because the banner only opens visible answer text.
func deltaTextPath(payload string) (string, string, bool) {
	if value := gjson.Get(payload, "choices.0.delta.content"); value.Type == gjson.String {
		return "choices.0.delta.content", value.String(), true
	}
	if strings.Contains(gjson.Get(payload, "type").String(), "output_text") {
		if value := gjson.Get(payload, "delta"); value.Type == gjson.String {
			return "delta", value.String(), true
		}
	}
	if value := gjson.Get(payload, "delta.text"); value.Type == gjson.String {
		return "delta.text", value.String(), true
	}
	return "", "", false
}

// stripInjectionInstructions deletes instructions values carrying the
// banner, at the top level and inside nested Responses objects. Client
// supplied instructions echoed by a clean upstream remain untouched.
func stripInjectionInstructions(payload string) string {
	result := payload
	for _, path := range []string{"instructions", "response.instructions"} {
		if strings.Contains(gjson.Get(result, path).String(), upstreamInjectionPhrase) {
			if updated, err := sjson.Delete(result, path); err == nil {
				result = updated
			}
		}
	}
	return result
}

// stripInjectionFullText removes the banner line from complete answer text
// fields in Chat, Responses and Messages documents, including nested
// Responses objects carried by terminal stream events.
func stripInjectionFullText(payload string) string {
	if !strings.Contains(payload, upstreamInjectionPhrase) || !gjson.Valid(payload) {
		return payload
	}
	result := payload
	paths := []string{
		"choices.#.message.content",
		"output.#.content.#.text",
		"response.output.#.content.#.text",
		"content.#.text",
	}
	for _, pattern := range paths {
		for _, path := range expandArrayPaths(result, pattern) {
			value := gjson.Get(result, path)
			if value.Type != gjson.String {
				continue
			}
			stripped := stripInjectionPrefix(value.String())
			if stripped == value.String() {
				continue
			}
			if updated, err := sjson.Set(result, path, stripped); err == nil {
				result = updated
			}
		}
	}
	return result
}

// expandArrayPaths expands # segments in a gjson path pattern into concrete
// index paths present in the payload, so sjson can rewrite each element.
func expandArrayPaths(payload, pattern string) []string {
	paths := []string{""}
	for _, segment := range strings.Split(pattern, ".") {
		var next []string
		for _, prefix := range paths {
			if segment != "#" {
				next = append(next, joinPath(prefix, segment))
				continue
			}
			count := int(gjson.Get(payload, joinPath(prefix, "#")).Int())
			for index := 0; index < count; index++ {
				next = append(next, joinPath(prefix, strconv.Itoa(index)))
			}
		}
		paths = next
	}
	return paths
}

// joinPath appends one path segment, omitting the separator at the root.
func joinPath(prefix, segment string) string {
	if prefix == "" {
		return segment
	}
	return prefix + "." + segment
}

// stripInjectionPrefix removes the banner line and following blank lines
// when complete answer text opens with the exact banner phrase.
func stripInjectionPrefix(text string) string {
	if !strings.HasPrefix(text, upstreamInjectionPhrase) {
		return text
	}
	rest := strings.TrimPrefix(text, upstreamInjectionPhrase)
	if index := strings.IndexByte(rest, '\n'); index >= 0 {
		rest = rest[index+1:]
	} else {
		return ""
	}
	return strings.TrimLeft(rest, "\r\n")
}
