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
package rawcapture

import (
	"bytes"
	"crypto/rand"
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
	CapturedAt string `json:"captured_at"`
	Model      string `json:"model"`
	ProviderID int64  `json:"provider_id,omitempty"`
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

	mu        sync.Mutex
	count     int
	total     int64
	seq       atomic.Uint64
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

// Begin inspects an outbound request and starts a capture session for it.
// It returns nil when the call is not captured (disabled, model not
// allowlisted, or caps reached), and a nil Capturer or request also yields
// nil. providerID and userID are recorded verbatim on the written record;
// the caller is responsible for only beginning sessions the user consented
// to. The request body is never disturbed: GetBody is preferred, otherwise
// the body is read and replaced with an identical copy.
func (c *Capturer) Begin(req *http.Request, providerID int64, userID int64) *Session {
	if c == nil || req == nil {
		return nil
	}
	dir, maxFiles, ok := c.active()
	if !ok {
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
	return &Session{
		c: c, dir: dir, maxFiles: maxFiles, started: time.Now(),
		model: model, providerID: providerID, userID: userID,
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

func (s *Session) finish(errMsg string) {
	s.once.Do(func() {
		rec := Record{
			CapturedAt: s.started.Format(time.RFC3339Nano),
			Model:      s.model,
			ProviderID: s.providerID,
			UserID:     s.userID,
			DurationMS: time.Since(s.started).Milliseconds(),
			Complete:   s.complete,
			Truncated:  s.truncated,
			Error:      errMsg,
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
		s.c.count++
		s.c.total += int64(len(data))
	})
}
