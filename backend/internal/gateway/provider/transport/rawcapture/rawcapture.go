// Package rawcapture stores one JSON file per upstream gateway call for an
// explicit model allowlist. It lives under the gateway provider transport
// (internal/gateway/provider/transport/rawcapture) and is driven by that
// transport, which begins a session only for requests whose context carries
// an affirmative training-data consent (see WithTrainingConsent). Request and response bodies are preserved as
// received (JSON bodies embedded verbatim via json.RawMessage, streaming
// SSE bodies kept as the exact text). Credentials never reach disk:
// Authorization / api-key style headers, credential query parameters and
// credential-named JSON fields are redacted before writing.
//
// Capture is opt-in and self-limiting: it runs only when RAW_CAPTURE_DIR is
// set or the sentinel file /app/data/raw-capture.enable exists, and it stops
// after MaxFiles files (default 150) or MaxTotalBytes (default 1.5 GiB).
//
// Only native flagship exchanges are recorded. The inbound and upstream
// protocols must both be the model's own protocol (Anthropic Messages for
// Claude, OpenAI Responses for GPT, Gemini generateContent for Gemini),
// the group must not be Free, and the finished response must carry the
// vendor reasoning ciphertext (thinking signature, encrypted_content, or
// thoughtSignature). Converted chat-completions traffic, error attempts,
// and placeholder reasoning text are discarded instead of written, and
// per-user, per-session, and exact-duplicate caps keep one long
// conversation from filling the whole capture.
package rawcapture

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// rawcapture.go implements allowlist-gated capture of raw upstream gateway
// exchanges to one JSON file per call. Bodies are preserved as received while
// credential headers, query parameters and JSON fields are redacted, so a
// captured file never carries upstream secrets.
// Capture is opt-in through the environment or sentinel file and stops at
// configured file and byte caps. The caller owns consent gating: this package
// records whatever session it is asked to begin, and the transport begins one
// only when the request context proves the acting user consented.

// DefaultModels is the owner-requested allowlist. Names are canonicalised
// (lowercase, "." -> "-") before comparison, so claude-opus-5.5 and
// claude-opus-5-5 both match, as do provider-prefixed forms.
var DefaultModels = []string{
	"gpt-6-astra",
	"gpt-6.2-astra",
	"gpt-6.2-sol",
	"gpt-6.1-sol",
	"gpt-6.3-astra",
	"claude-fable-5",
	"claude-fable-5.1",
	"claude-fable-5.2",
	"claude-opus-5",
	"claude-opus-5.5",
	"claude-opus-5.6",
	"gemini-4-carbon",
	"gemini-4-neon",
}

const (
	defaultMaxFiles      = 150
	defaultMaxTotalBytes = 1536 << 20 // 1.5 GiB
	maxBodyBuffer        = 32 << 20   // per request/response buffer cap
	sentinelPath         = "/app/data/raw-capture.enable"
	defaultCaptureDir    = "/app/data/raw-capture"
	// Dedup caps bound how much of one capture a single user, session, or
	// user/model pair may occupy, so incremental resends of one long
	// conversation cannot crowd out every other conversation.
	maxPerUser      = 30
	maxPerSession   = 5
	maxPerUserModel = 20
)

func canonicalModel(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ReplaceAll(name, ".", "-")
	name = strings.TrimSuffix(name, "-thinking")
	return name
}

var allowSet = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range DefaultModels {
		m[canonicalModel(n)] = true
	}
	// Bare family forms seen on some upstreams.
	for _, n := range []string{"fable-5", "fable-5-1", "fable-5-2", "opus-5", "opus-5-5", "opus-5-6", "gemini-carbon", "gemini-neon"} {
		m[n] = true
	}
	return m
}()

// ModelAllowed reports whether an upstream model name is on the allowlist.
func ModelAllowed(name string) bool {
	if name == "" {
		return false
	}
	return allowSet[canonicalModel(name)]
}

// modelFamily classifies an allowlisted model into the vendor protocol
// family whose native exchange capture accepts. Unknown names return the
// empty string and are never captured.
func modelFamily(model string) string {
	c := canonicalModel(model)
	switch {
	case strings.Contains(c, "fable") || strings.Contains(c, "opus"):
		return "claude"
	case strings.HasPrefix(c, "gpt-6"):
		return "gpt"
	case strings.Contains(c, "gemini") || strings.Contains(c, "carbon") || strings.Contains(c, "neon"):
		return "gemini"
	}
	return ""
}

// nativeProtocol reports whether one endpoint path speaks the family's
// native protocol, returning the protocol label recorded on the file.
// Converted endpoints such as /v1/chat/completions never match, which is
// what keeps protocol-translated pool traffic out of the capture.
func nativeProtocol(family, path string) (string, bool) {
	path = strings.ToLower(path)
	switch family {
	case "claude":
		if strings.HasSuffix(path, "/messages") {
			return "anthropic-messages", true
		}
	case "gpt":
		if strings.HasSuffix(path, "/responses") {
			return "openai-responses", true
		}
	case "gemini":
		if strings.Contains(path, ":generatecontent") || strings.Contains(path, ":streamgeneratecontent") {
			return "gemini-generate-content", true
		}
	}
	return "", false
}

// placeholderReasoning reports whether a request history carries the fixed
// reasoning_content filler some clients synthesize when replaying tool
// calls. That text is not model reasoning, so the exchange is discarded.
func placeholderReasoning(body []byte) bool {
	return bytes.Contains(body, []byte("reasoning_content")) &&
		bytes.Contains(body, []byte("Calling the requested tool."))
}

// requestsEncryptedReasoning reports whether a Responses request asks for
// reasoning.encrypted_content. PrepareRequest adds it while capture is
// active; requests that still lack it at BeginMeta are skipped.
func requestsEncryptedReasoning(body []byte) bool {
	return bytes.Contains(body, []byte("reasoning.encrypted_content"))
}

// hasCiphertextField reports whether body carries field with a non-empty
// string value, in either JSON or SSE framing.
func hasCiphertextField(body []byte, field string) bool {
	needle := []byte(`"` + field + `":"`)
	for {
		i := bytes.Index(body, needle)
		if i < 0 {
			return false
		}
		rest := body[i+len(needle):]
		if len(rest) > 0 && rest[0] != '"' {
			return true
		}
		body = rest
	}
}

// responseHasReasoningCiphertext verifies the finished native response
// actually carries vendor reasoning ciphertext for the family: a thinking
// signature for Claude, encrypted_content for GPT, or a thoughtSignature
// for Gemini. Responses without it (thinking disabled, converted pools,
// fake success) are discarded at finish instead of written.
func responseHasReasoningCiphertext(family string, body []byte) bool {
	switch family {
	case "claude":
		return hasCiphertextField(body, "signature") || bytes.Contains(body, []byte("signature_delta"))
	case "gpt":
		return hasCiphertextField(body, "encrypted_content")
	case "gemini":
		return hasCiphertextField(body, "thoughtSignature") || hasCiphertextField(body, "thought_signature")
	}
	return false
}

// hashID returns a stable truncated SHA-256 identifier for value, so
// session identifiers group records without storing the raw client value.
func hashID(value string) string {
	sum := sha256.Sum256([]byte(value))
	return "sha256:" + hex.EncodeToString(sum[:16])
}

// nativeSessionIdentity returns the hashed session identifier only when
// the client itself supplied an independent session identifier, either in
// an ingress session header or as an explicit session field in the request
// body. Prompt cache keys, user fields, and conversation fingerprints are
// not session identifiers and are never promoted into one: a request with
// no native session identifier yields empty values, and the record omits
// the session fields entirely instead of backfilling them.
func nativeSessionIdentity(meta Meta, body []byte) (string, string) {
	if meta.SessionHint != "" {
		return hashID("hint:" + meta.SessionHint), "ingress-header"
	}
	var probe struct {
		SessionID string `json:"session_id"`
		SessionId string `json:"sessionId"`
		Metadata  struct {
			SessionID string `json:"session_id"`
			SessionId string `json:"sessionId"`
			UserID    string `json:"user_id"`
		} `json:"metadata"`
	}
	if json.Unmarshal(body, &probe) != nil {
		return "", ""
	}
	for _, v := range []string{probe.SessionID, probe.SessionId, probe.Metadata.SessionID, probe.Metadata.SessionId} {
		if strings.TrimSpace(v) != "" {
			return hashID("body:" + strings.TrimSpace(v)), "request-body"
		}
	}
	// Claude Code packs its session UUID inside metadata.user_id as a JSON
	// string; only that explicit session_id member counts as evidence.
	if probe.Metadata.UserID != "" {
		var packed struct {
			SessionID string `json:"session_id"`
		}
		if json.Unmarshal([]byte(probe.Metadata.UserID), &packed) == nil && strings.TrimSpace(packed.SessionID) != "" {
			return hashID("body:" + strings.TrimSpace(packed.SessionID)), "request-body"
		}
	}
	return "", ""
}

// dedupIdentity fingerprints one exchange for the internal per-session
// cap. It prefers the native session identity when present and otherwise
// hashes the conversation opening, so incremental resends of one long
// history still share a cap bucket. The fingerprint is internal state
// only; it is never written to a record as a session identifier.
func dedupIdentity(meta Meta, body []byte, model, sessionID string) string {
	if sessionID != "" {
		return sessionID
	}
	return hashID(fmt.Sprintf("prefix:%d:%s:%s", meta.UserID, canonicalModel(model), conversationOpening(body)))
}

// streamSequenceValid reports whether the sequence_number values in an
// SSE body form one contiguous run. OpenAI Responses streams number every
// event; a gap, duplicate, or reordering means events were dropped or
// rewritten between the vendor and capture, so the exchange is discarded
// rather than renumbered into a fabricated raw stream. Bodies without any
// sequence_number (non-streaming JSON, Anthropic or Gemini streams) pass.
func streamSequenceValid(body []byte) bool {
	var prev int64
	seen := false
	for _, line := range bytes.Split(body, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(line[len("data:"):])
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			continue
		}
		var event struct {
			SequenceNumber *int64 `json:"sequence_number"`
		}
		if json.Unmarshal(payload, &event) != nil || event.SequenceNumber == nil {
			continue
		}
		if seen && *event.SequenceNumber != prev+1 {
			return false
		}
		seen = true
		prev = *event.SequenceNumber
	}
	return true
}

// conversationOpening serializes the system prompt and first history
// items of a native request body. Later incremental turns of the same
// conversation share this opening even as the full history grows, while
// unrelated conversations almost never collide.
func conversationOpening(body []byte) string {
	var doc map[string]json.RawMessage
	if json.Unmarshal(body, &doc) != nil {
		if len(body) > 4096 {
			return string(body[:4096])
		}
		return string(body)
	}
	var b strings.Builder
	for _, key := range []string{"system", "instructions", "systemInstruction"} {
		if v, ok := doc[key]; ok {
			b.Write(v)
		}
	}
	for _, key := range []string{"messages", "input", "contents"} {
		raw, ok := doc[key]
		if !ok {
			continue
		}
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) == nil {
			for i, item := range items {
				if i >= 1 {
					break
				}
				b.Write(item)
			}
		} else {
			b.Write(raw)
		}
		break
	}
	if b.Len() == 0 && len(body) > 4096 {
		return string(body[:4096])
	}
	return b.String()
}

// ExtractModel finds the model for an upstream request: JSON body "model"
// field first, then Gemini-style URL path ".../models/{model}:action".
func ExtractModel(req *http.Request, body []byte) string {
	if len(body) > 0 {
		var probe struct {
			Model string `json:"model"`
		}
		if json.Unmarshal(body, &probe) == nil && probe.Model != "" {
			return probe.Model
		}
	}
	if req != nil && req.URL != nil {
		p := req.URL.Path
		if i := strings.Index(p, "/models/"); i >= 0 {
			rest := p[i+len("/models/"):]
			if j := strings.IndexAny(rest, ":/"); j >= 0 {
				rest = rest[:j]
			}
			return rest
		}
	}
	return ""
}

var credentialKeys = map[string]bool{
	"authorization": true, "x-api-key": true, "api-key": true, "apikey": true,
	"api_key": true, "x-goog-api-key": true, "cookie": true, "set-cookie": true,
	"access_token": true, "refresh_token": true, "token": true, "key": true,
	"password": true, "secret": true, "client_secret": true,
	"proxy-authorization": true, "x-auth-token": true,
}

func redactHeaders(h http.Header) map[string][]string {
	out := make(map[string][]string, len(h))
	for k, vs := range h {
		if credentialKeys[strings.ToLower(k)] {
			out[k] = []string{"[REDACTED]"}
			continue
		}
		cp := make([]string, len(vs))
		copy(cp, vs)
		out[k] = cp
	}
	return out
}

func redactURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	cp := *u
	if cp.User != nil {
		cp.User = url.User("[REDACTED]")
	}
	q := cp.Query()
	changed := false
	for k := range q {
		if credentialKeys[strings.ToLower(k)] {
			q.Set(k, "[REDACTED]")
			changed = true
		}
	}
	if changed {
		cp.RawQuery = q.Encode()
	}
	return cp.String()
}

// redactJSONBody returns the body verbatim unless it contains
// credential-named fields, in which case those values are replaced.
// Non-JSON bodies pass through unchanged.
func redactJSONBody(body []byte) []byte {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || (trimmed[0] != '{' && trimmed[0] != '[') {
		return body
	}
	// Fast path: no credential key names anywhere in the raw bytes.
	lower := bytes.ToLower(trimmed)
	hit := false
	for k := range credentialKeys {
		if bytes.Contains(lower, []byte(`"`+k+`"`)) {
			hit = true
			break
		}
	}
	if !hit {
		return body
	}
	var v any
	if json.Unmarshal(trimmed, &v) != nil {
		return body
	}
	redactValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return body
	}
	return out
}

func redactValue(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if credentialKeys[strings.ToLower(k)] {
				if _, isStr := val.(string); isStr {
					t[k] = "[REDACTED]"
					continue
				}
			}
			redactValue(val)
		}
	case []any:
		for _, e := range t {
			redactValue(e)
		}
	}
}

// bodyField embeds JSON bodies verbatim; other bodies (SSE streams, plain
// text) are stored as the exact string with a format marker.
func bodyField(body []byte) (json.RawMessage, string) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed) {
		return json.RawMessage(trimmed), "json"
	}
	if bytes.Contains(body, []byte("data:")) {
		s, _ := json.Marshal(string(body))
		return s, "sse"
	}
	s, _ := json.Marshal(string(body))
	return s, "text"
}

// Record is the on-disk JSON document, one per upstream call.
type Record struct {
	// RequestStartedAt is when the logical client request entered the
	// gateway, UpstreamStartedAt when this attempt was dispatched, and
	// CapturedAt when the finished record was written. Keeping all three
	// separates request initiation from response-object creation and from
	// capture completion.
	RequestStartedAt  string `json:"request_started_at,omitempty"`
	UpstreamStartedAt string `json:"upstream_started_at"`
	CapturedAt        string `json:"captured_at"`
	// RequestID is the station-internal logical request identifier shared
	// by every failover attempt of the same client request.
	RequestID string `json:"request_id"`
	// Attempt numbers upstream tries within RequestID starting at 1, so
	// retries can be grouped and deduplicated downstream.
	Attempt int `json:"attempt"`
	// SessionID is the hashed native session identity and SessionSource
	// where the client supplied it. Both are omitted when the request
	// carried no independent session identifier; capture never derives or
	// backfills one.
	SessionID     string `json:"session_id,omitempty"`
	SessionSource string `json:"session_source,omitempty"`
	// GroupID and GroupName identify the admitted key group.
	GroupID   int64  `json:"group_id,omitempty"`
	GroupName string `json:"group_name,omitempty"`
	// InboundEndpoint is the client-facing path and Protocol the native
	// protocol both sides spoke, proving the exchange was not converted.
	InboundEndpoint string `json:"inbound_endpoint,omitempty"`
	Protocol        string `json:"protocol"`
	Model           string `json:"model"`
	ProviderID      int64  `json:"provider_id,omitempty"`
	// UserID identifies the consenting acting user whose traffic this call
	// served; zero when the caller supplied no user.
	UserID     int64  `json:"user_id,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	Complete   bool   `json:"complete"` // response body read to EOF
	Truncated  bool   `json:"truncated,omitempty"`
	Error      string `json:"error,omitempty"`
	Request    struct {
		Method  string              `json:"method"`
		URL     string              `json:"url"`
		Headers map[string][]string `json:"headers"`
		Body    json.RawMessage     `json:"body"`
		Format  string              `json:"body_format"`
	} `json:"request"`
	Response *struct {
		Status  int                 `json:"status"`
		Headers map[string][]string `json:"headers"`
		Body    json.RawMessage     `json:"body"`
		Format  string              `json:"body_format"`
	} `json:"response"`
}

// Capturer decides per request whether to record and writes files.
type Capturer struct {
	Dir           string
	MaxFiles      int
	MaxTotalBytes int64

	mu    sync.Mutex
	count int
	total int64
	seq   atomic.Uint64
	// Dedup state counts written files only, guarded by mu. Attempts are
	// numbered per logical request even when the attempt is later
	// discarded, so a written retry keeps its true position.
	attempts   map[string]int
	perUser    map[int64]int
	perSession map[string]int
	perUserMod map[string]int
	bodyHashes map[string]bool
	// stats counts capture outcomes by reason for operator diagnostics;
	// it holds no request content and is mirrored to capture-stats.log.
	stats     map[string]int
	checkMu   sync.Mutex
	checkedAt time.Time
	enabled   bool
	dir       string
	maxFiles  int
}

// NewFromEnv builds a Capturer honouring RAW_CAPTURE_DIR /
// RAW_CAPTURE_MAX_FILES, falling back to the sentinel file toggle.
func NewFromEnv() *Capturer {
	c := &Capturer{MaxFiles: defaultMaxFiles, MaxTotalBytes: defaultMaxTotalBytes}
	if v := os.Getenv("RAW_CAPTURE_MAX_FILES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			c.MaxFiles = n
		}
	}
	c.Dir = os.Getenv("RAW_CAPTURE_DIR")
	return c
}

// active resolves enablement, caching the sentinel stat for 2 seconds.
// Sentinel file content may hold a max-files integer.
func (c *Capturer) active() (dir string, maxFiles int, ok bool) {
	if c.Dir != "" {
		return c.Dir, c.MaxFiles, true
	}
	c.checkMu.Lock()
	defer c.checkMu.Unlock()
	if time.Since(c.checkedAt) < 2*time.Second {
		return c.dir, c.maxFiles, c.enabled
	}
	c.checkedAt = time.Now()
	c.enabled = false
	c.dir, c.maxFiles = defaultCaptureDir, c.MaxFiles
	if raw, err := os.ReadFile(sentinelPath); err == nil {
		c.enabled = true
		if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && n > 0 {
			c.maxFiles = n
		}
	}
	return c.dir, c.maxFiles, c.enabled
}

// PrepareRequest adds reasoning.encrypted_content to the include list of
// an allowlisted native GPT Responses request while capture is active and
// the user consented. Most non-Codex clients never ask for the ciphertext,
// so without this the native GPT lane yields no reasoning data at all.
// The injection is bounded: it applies only to the allowlisted models on
// the native protocol outside the Free group, skips requests that disable
// reasoning, and stops the moment the sentinel is removed. The captured
// record stores the request exactly as sent upstream, include included.
func (c *Capturer) PrepareRequest(req *http.Request, meta Meta) {
	if c == nil || req == nil || req.URL == nil || !meta.Allowed {
		return
	}
	if strings.EqualFold(strings.TrimSpace(meta.GroupName), "Free") {
		return
	}
	if _, _, ok := c.active(); !ok {
		return
	}
	if req.Body == nil || req.Body == http.NoBody {
		return
	}
	var body []byte
	if req.GetBody != nil {
		rc, err := req.GetBody()
		if err != nil {
			return
		}
		body, _ = io.ReadAll(io.LimitReader(rc, maxBodyBuffer+1))
		rc.Close()
	} else {
		raw, err := io.ReadAll(io.LimitReader(req.Body, maxBodyBuffer+1))
		if err != nil {
			return
		}
		body = raw
		req.Body = io.NopCloser(bytes.NewReader(raw))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(raw)), nil
		}
	}
	if len(body) > maxBodyBuffer {
		return
	}
	model := ExtractModel(req, body)
	if !ModelAllowed(model) || modelFamily(model) != "gpt" {
		return
	}
	if _, native := nativeProtocol("gpt", req.URL.Path); !native {
		return
	}
	if _, native := nativeProtocol("gpt", meta.InboundEndpoint); !native {
		return
	}
	if requestsEncryptedReasoning(body) {
		return
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(body, &doc) != nil {
		return
	}
	if raw, ok := doc["reasoning"]; ok {
		var reasoning struct {
			Effort string `json:"effort"`
		}
		if json.Unmarshal(raw, &reasoning) == nil &&
			(reasoning.Effort == "none" || reasoning.Effort == "disabled") {
			return
		}
	}
	var include []string
	if raw, ok := doc["include"]; ok {
		_ = json.Unmarshal(raw, &include)
	}
	include = append(include, "reasoning.encrypted_content")
	encoded, err := json.Marshal(include)
	if err != nil {
		return
	}
	doc["include"] = encoded
	out, err := json.Marshal(doc)
	if err != nil {
		return
	}
	req.Body = io.NopCloser(bytes.NewReader(out))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(out)), nil
	}
	req.ContentLength = int64(len(out))
	req.Header.Del("Content-Length")
}

// note records one capture outcome reason and mirrors the aggregate
// counters to capture-stats.log beside the captured files. It stores counts
// only, never request content, so operators can see which quality gate
// is discarding traffic without inspecting user data.
func (c *Capturer) note(dir, reason string) {
	if c == nil || dir == "" {
		return
	}
	c.mu.Lock()
	if c.stats == nil {
		c.stats = map[string]int{}
	}
	c.stats[reason]++
	snapshot := make(map[string]int, len(c.stats))
	for k, v := range c.stats {
		snapshot[k] = v
	}
	c.mu.Unlock()
	data, err := json.Marshal(snapshot)
	if err != nil {
		return
	}
	if os.MkdirAll(dir, 0o700) == nil {
		_ = os.WriteFile(filepath.Join(dir, "capture-stats.log"), data, 0o600)
	}
}

// Begin starts a capture session without ingress identity, treating the
// upstream path as the inbound endpoint. Gateway traffic uses BeginMeta;
// this form remains for direct callers and tests.
func (c *Capturer) Begin(req *http.Request, providerID int64, userID int64) *Session {
	meta := Meta{UserID: userID, Allowed: true}
	if req != nil && req.URL != nil {
		meta.InboundEndpoint = req.URL.Path
	}
	return c.BeginMeta(req, providerID, meta)
}

// BeginMeta inspects an outbound request and starts a capture session for
// it. It returns nil when the call is not captured: capture disabled, the
// model is not allowlisted, the group is Free, either side speaks a
// converted protocol instead of the model's native one, a GPT request
// does not ask for encrypted reasoning, the history carries placeholder
// reasoning, or the file and byte caps are already reached. The caller is
// responsible for only beginning sessions the user consented to. The
// request body is never disturbed: GetBody is preferred, otherwise the
// body is read and replaced with an identical copy.
func (c *Capturer) BeginMeta(req *http.Request, providerID int64, meta Meta) *Session {
	if c == nil || req == nil || req.URL == nil {
		return nil
	}
	dir, maxFiles, ok := c.active()
	if !ok {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(meta.GroupName), "Free") {
		c.note(dir, "skip_free_group")
		return nil
	}
	c.mu.Lock()
	full := c.count >= maxFiles || c.total >= c.MaxTotalBytes
	c.mu.Unlock()
	if full {
		return nil
	}
	var body []byte
	if req.Body != nil && req.Body != http.NoBody {
		if req.GetBody != nil {
			rc, err := req.GetBody()
			if err != nil {
				return nil
			}
			body, _ = io.ReadAll(io.LimitReader(rc, maxBodyBuffer+1))
			rc.Close()
		} else {
			raw, err := io.ReadAll(io.LimitReader(req.Body, maxBodyBuffer+1))
			if err != nil {
				return nil
			}
			body = raw
			req.Body = io.NopCloser(bytes.NewReader(raw))
			req.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(raw)), nil
			}
		}
	}
	model := ExtractModel(req, body)
	if !ModelAllowed(model) {
		return nil
	}
	family := modelFamily(model)
	protocol, native := nativeProtocol(family, req.URL.Path)
	if !native {
		return nil
	}
	if _, inboundNative := nativeProtocol(family, meta.InboundEndpoint); !inboundNative {
		return nil
	}
	if family == "gpt" && !requestsEncryptedReasoning(body) {
		return nil
	}
	if placeholderReasoning(body) {
		return nil
	}
	if meta.RequestID == "" {
		// Authorization normally supplies the station request ID. The
		// generated fallback keeps every record identifiable and groups
		// attempts even for callers that could not supply one.
		var rnd [8]byte
		_, _ = rand.Read(rnd[:])
		meta.RequestID = "cap-" + hex.EncodeToString(rnd[:])
	}
	sessionID, sessionSrc := nativeSessionIdentity(meta, body)
	dedupID := dedupIdentity(meta, body, model, sessionID)
	bodySum := sha256.Sum256(body)
	c.mu.Lock()
	if c.attempts == nil {
		c.attempts = map[string]int{}
	}
	if len(c.attempts) > 10000 {
		// Attempt numbering only needs to span one capture run; clearing
		// bounds memory when a long-lived process sees many requests.
		c.attempts = map[string]int{}
	}
	c.attempts[meta.RequestID]++
	attempt := c.attempts[meta.RequestID]
	c.mu.Unlock()
	return &Session{
		c: c, dir: dir, maxFiles: maxFiles, started: time.Now(),
		meta: meta, attempt: attempt,
		sessionID: sessionID, sessionSrc: sessionSrc, dedupID: dedupID,
		protocol: protocol, family: family,
		bodyHash: hex.EncodeToString(bodySum[:]),
		model:    model, providerID: providerID, userID: meta.UserID,
		method: req.Method, url: redactURL(req.URL),
		reqHeaders: redactHeaders(req.Header),
		reqBody:    redactJSONBody(body),
		truncated:  len(body) > maxBodyBuffer,
	}
}

// Session is one in-flight captured call.
type Session struct {
	c          *Capturer
	dir        string
	maxFiles   int
	started    time.Time
	meta       Meta
	attempt    int
	sessionID  string
	sessionSrc string
	// dedupID is the internal cap bucket; see dedupIdentity.
	dedupID    string
	protocol   string
	family     string
	bodyHash   string
	model      string
	providerID int64
	userID     int64
	method     string
	url        string
	reqHeaders map[string][]string
	reqBody    []byte
	truncated  bool

	status     int
	respHeader map[string][]string
	buf        bytes.Buffer
	complete   bool
	once       sync.Once
}

// WrapResponse tees the response body so the exact bytes the caller reads
// are retained, and finalises the file when the body is closed.
func (s *Session) WrapResponse(resp *http.Response) *http.Response {
	if s == nil || resp == nil {
		return resp
	}
	s.status = resp.StatusCode
	s.respHeader = redactHeaders(resp.Header)
	if resp.Body != nil {
		resp.Body = &teeBody{rc: resp.Body, s: s}
	} else {
		s.complete = true
		s.finish("")
	}
	return resp
}

// Fail records a transport-level error (no response received).
func (s *Session) Fail(err error) {
	if s == nil {
		return
	}
	s.finish(err.Error())
}

type teeBody struct {
	rc io.ReadCloser
	s  *Session
}

func (t *teeBody) Read(p []byte) (int, error) {
	n, err := t.rc.Read(p)
	if n > 0 {
		if t.s.buf.Len() < maxBodyBuffer {
			room := maxBodyBuffer - t.s.buf.Len()
			if n > room {
				t.s.buf.Write(p[:room])
				t.s.truncated = true
			} else {
				t.s.buf.Write(p[:n])
			}
		} else {
			t.s.truncated = true
		}
	}
	if err == io.EOF {
		t.s.complete = true
	}
	return n, err
}

func (t *teeBody) Close() error {
	err := t.rc.Close()
	t.s.finish("")
	return err
}

// finish validates and writes the record exactly once. Only a complete
// successful native response carrying reasoning ciphertext is written:
// transport errors, non-2xx attempts, truncated bodies, and responses
// without ciphertext are discarded so failover retries and converted
// pool answers never enter the training set. Dedup caps are enforced
// here, under the capturer lock, against written files only.
func (s *Session) finish(errMsg string) {
	s.once.Do(func() {
		if errMsg != "" || s.status < 200 || s.status >= 300 || !s.complete || s.truncated {
			s.c.note(s.dir, "discard_error_or_incomplete")
			return
		}
		if !responseHasReasoningCiphertext(s.family, s.buf.Bytes()) {
			s.c.note(s.dir, "discard_no_ciphertext")
			return
		}
		if !streamSequenceValid(s.buf.Bytes()) {
			s.c.note(s.dir, "discard_stream_sequence")
			return
		}
		rec := Record{
			UpstreamStartedAt: s.started.UTC().Format(time.RFC3339Nano),
			CapturedAt:        time.Now().UTC().Format(time.RFC3339Nano),
			RequestID:         s.meta.RequestID,
			Attempt:           s.attempt,
			SessionID:         s.sessionID,
			SessionSource:     s.sessionSrc,
			GroupID:           s.meta.GroupID,
			GroupName:         s.meta.GroupName,
			InboundEndpoint:   s.meta.InboundEndpoint,
			Protocol:          s.protocol,
			Model:             s.model,
			ProviderID:        s.providerID,
			UserID:            s.userID,
			DurationMS:        time.Since(s.started).Milliseconds(),
			Complete:          s.complete,
			Truncated:         s.truncated,
			Error:             errMsg,
		}
		if !s.meta.RequestStartedAt.IsZero() {
			rec.RequestStartedAt = s.meta.RequestStartedAt.UTC().Format(time.RFC3339Nano)
		}
		rec.Request.Method = s.method
		rec.Request.URL = s.url
		rec.Request.Headers = s.reqHeaders
		rec.Request.Body, rec.Request.Format = bodyField(s.reqBody)
		if s.status != 0 {
			respBody := redactJSONBody(s.buf.Bytes())
			rec.Response = &struct {
				Status  int                 `json:"status"`
				Headers map[string][]string `json:"headers"`
				Body    json.RawMessage     `json:"body"`
				Format  string              `json:"body_format"`
			}{Status: s.status, Headers: s.respHeader}
			rec.Response.Body, rec.Response.Format = bodyField(respBody)
		}
		data, err := json.Marshal(rec)
		if err != nil {
			return
		}
		s.c.mu.Lock()
		defer s.c.mu.Unlock()
		if s.c.count >= s.maxFiles || s.c.total+int64(len(data)) > s.c.MaxTotalBytes {
			return
		}
		userModel := fmt.Sprintf("%d:%s", s.userID, canonicalModel(s.model))
		if s.c.perUser[s.userID] >= maxPerUser ||
			s.c.perSession[s.dedupID] >= maxPerSession ||
			s.c.perUserMod[userModel] >= maxPerUserModel ||
			s.c.bodyHashes[s.bodyHash] {
			// note takes the lock itself, so release before recording.
			s.c.mu.Unlock()
			s.c.note(s.dir, "discard_dedup_cap")
			s.c.mu.Lock()
			return
		}
		if err := os.MkdirAll(s.dir, 0o700); err != nil {
			return
		}
		var rnd [4]byte
		_, _ = rand.Read(rnd[:])
		name := fmt.Sprintf("%s_%s_%06d_%s.json",
			s.started.Format("20060102-150405.000"),
			canonicalModel(s.model),
			s.c.seq.Add(1),
			hex.EncodeToString(rnd[:]))
		tmp := filepath.Join(s.dir, ".tmp-"+name)
		if err := os.WriteFile(tmp, data, 0o600); err != nil {
			return
		}
		if err := os.Rename(tmp, filepath.Join(s.dir, name)); err != nil {
			_ = os.Remove(tmp)
			return
		}
		if s.c.perUser == nil {
			s.c.perUser = map[int64]int{}
			s.c.perSession = map[string]int{}
			s.c.perUserMod = map[string]int{}
			s.c.bodyHashes = map[string]bool{}
		}
		s.c.perUser[s.userID]++
		s.c.perSession[s.dedupID]++
		s.c.perUserMod[userModel]++
		s.c.bodyHashes[s.bodyHash] = true
		if s.c.stats == nil {
			s.c.stats = map[string]int{}
		}
		s.c.stats["written"]++
		s.c.count++
		s.c.total += int64(len(data))
	})
}
