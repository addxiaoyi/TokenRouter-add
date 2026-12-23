package oauthconnections

// Bounded, host-pinned HTTP plumbing shared by the provider API clients in
// this package. Constructors pin each client to its provider's official
// HTTPS host; there is deliberately no exported base-URL override, so a
// caller-supplied URL can never redirect a user's token to another host.
// (Tests in this package point the unexported base at an httptest server;
// plain HTTP is accepted only for loopback hosts.)

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTimeout       = 15 * time.Second
	maxTimeout           = 60 * time.Second
	defaultMaxRespBytes  = 2 << 20 // 2 MiB
	maxMaxRespBytes      = 10 << 20
	maxRequestBytes      = 4 << 20
	maxCommitContentSize = 1 << 20
)

// HTTPDoer is the subset of http.Client the provider clients need.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// ProviderError is a non-2xx provider response. It carries only the
// provider name and status: response bodies are never included, because a
// provider (or a proxy in front of it) may echo request data, including
// tokens, in error payloads.
type ProviderError struct {
	Provider string
	Status   int
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("oauthconnections: %s API returned HTTP %d", e.Provider, e.Status)
}

var (
	// ErrTransport wraps any transport failure without the underlying
	// *url.Error, whose message embeds the request URL (which for some
	// providers, e.g. Telegram, contains the bot token).
	ErrTransport        = errors.New("oauthconnections: provider request failed")
	ErrResponseTooLarge = errors.New("oauthconnections: provider response exceeds size limit")
	ErrEmptyToken       = errors.New("oauthconnections: empty provider token")
)

type httpCore struct {
	provider string
	doer     HTTPDoer
	timeout  time.Duration
	maxBytes int64
}

// ClientOption tunes a provider client. It cannot change the pinned host.
type ClientOption func(*httpCore)

// WithHTTPClient supplies a custom HTTP client (e.g. with a proxy). If it
// is an *http.Client it is copied and redirects are disabled on the copy
// so credentials are never forwarded to a redirect target.
func WithHTTPClient(c HTTPDoer) ClientOption {
	return func(h *httpCore) {
		if c != nil {
			h.doer = noRedirect(c)
		}
	}
}

// WithTimeout bounds each request; values are clamped to [1s, 60s].
func WithTimeout(d time.Duration) ClientOption {
	return func(h *httpCore) {
		if d < time.Second {
			d = time.Second
		}
		if d > maxTimeout {
			d = maxTimeout
		}
		h.timeout = d
	}
}

// WithMaxResponseBytes bounds response bodies; clamped to [1KiB, 10MiB].
func WithMaxResponseBytes(n int64) ClientOption {
	return func(h *httpCore) {
		if n < 1024 {
			n = 1024
		}
		if n > maxMaxRespBytes {
			n = maxMaxRespBytes
		}
		h.maxBytes = n
	}
}

func newCore(provider string, opts []ClientOption) httpCore {
	h := httpCore{
		provider: provider,
		doer:     noRedirect(&http.Client{}),
		timeout:  defaultTimeout,
		maxBytes: defaultMaxRespBytes,
	}
	for _, opt := range opts {
		opt(&h)
	}
	return h
}

func noRedirect(c HTTPDoer) HTTPDoer {
	if hc, ok := c.(*http.Client); ok {
		cp := *hc
		cp.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		return &cp
	}
	return c
}

// joinURL builds base+"/"+path and verifies the result stays on the base
// host over HTTPS (loopback HTTP allowed for tests).
func joinURL(base, path string) (string, error) {
	if strings.Contains(path, "://") || strings.HasPrefix(path, "//") {
		return "", errors.New("oauthconnections: invalid provider path")
	}
	raw := strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("oauthconnections: invalid provider URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopbackHost(u.Hostname())) {
		return "", errors.New("oauthconnections: provider URL must be https")
	}
	return raw, nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// do performs one bounded request. authHeader, when non-empty, is sent as
// the Authorization header value. body is JSON-marshaled when non-nil.
// The returned bytes are the raw response body on 2xx.
func (h httpCore) do(ctx context.Context, method, rawURL, authHeader string, headers map[string]string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if len(encoded) > maxRequestBytes {
			return nil, errors.New("oauthconnections: request body too large")
		}
		reader = bytes.NewReader(encoded)
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return nil, ErrTransport
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := h.doer.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrTransport
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, h.maxBytes+1))
	if err != nil {
		return nil, ErrTransport
	}
	if int64(len(data)) > h.maxBytes {
		return nil, ErrResponseTooLarge
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &ProviderError{Provider: h.provider, Status: resp.StatusCode}
	}
	return data, nil
}

// doJSON is do plus JSON decoding into out (out may be nil to discard).
func (h httpCore) doJSON(ctx context.Context, method, rawURL, authHeader string, headers map[string]string, body, out any) error {
	data, err := h.do(ctx, method, rawURL, authHeader, headers, body)
	if err != nil {
		return err
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("oauthconnections: decode %s response: %w", h.provider, err)
	}
	return nil
}

func jsonUnmarshal(data []byte, out any) error { return json.Unmarshal(data, out) }

// --- shared validation helpers ---

func requireToken(token string) error {
	if strings.TrimSpace(token) == "" {
		return ErrEmptyToken
	}
	return nil
}

// validSegment reports whether s is a safe single URL path segment for
// owner/repo/branch-style identifiers.
func validSegment(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > 200 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

// validRepoPath validates a slash-separated repo file path: relative, no
// parent traversal, no backslashes or control characters.
func validRepoPath(p string) bool {
	if p == "" || len(p) > 1024 || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		for _, r := range seg {
			if r < 0x20 || r == 0x7f {
				return false
			}
		}
	}
	return true
}

// escapeRepoPath URL-escapes each segment of a repo file path.
func escapeRepoPath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

func clampLimit(limit, def, max int) int {
	if limit <= 0 {
		return def
	}
	if limit > max {
		return max
	}
	return limit
}

func boundedText(s string, max int, field string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("oauthconnections: %s is required", field)
	}
	if len(s) > max {
		return fmt.Errorf("oauthconnections: %s exceeds %d bytes", field, max)
	}
	return nil
}
