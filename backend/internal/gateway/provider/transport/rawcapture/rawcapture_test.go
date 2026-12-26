package rawcapture

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestModelAllowed checks allowlist canonicalisation across dotted, dashed
// and provider-prefixed model names. Non-allowlisted and empty names must
// stay denied so capture never widens beyond the owner-requested set.
func TestModelAllowed(t *testing.T) {
	yes := []string{"gpt-6-astra", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-sol", "gpt-6.3-astra",
		"claude-fable-5", "claude-fable-5.1", "claude-fable-5-2", "claude-opus-5", "claude-opus-5-5",
		"claude-opus-5.6", "gemini-4-carbon", "gemini-4-neon", "anthropic/claude-opus-5.5",
		"claude-opus-5-5-thinking"}
	no := []string{"gpt-6-luna", "gpt-6.1-terra", "claude-opus-4-8", "claude-sonnet-5", "gemini-4-hydrogen", "", "deepseek-v4.1-flash"}
	for _, m := range yes {
		if !ModelAllowed(m) {
			t.Errorf("expected allowed: %s", m)
		}
	}
	for _, m := range no {
		if ModelAllowed(m) {
			t.Errorf("expected denied: %s", m)
		}
	}
}

// TestCaptureRedactsAndPreserves captures a streaming exchange carrying
// credential header, query and JSON values. The written record must keep
// the bodies and user/provider IDs while containing none of the secrets.
func TestCaptureRedactsAndPreserves(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 10, MaxTotalBytes: 1 << 30}
	body := `{"model":"gpt-6.3-astra","input":[{"role":"user","content":"hi"}],"include":["reasoning.encrypted_content"],"api_key":"sk-secret-123","temperature":0.7}`
	req, _ := http.NewRequest("POST", "https://upstream.example/v1/responses?key=sk-secret-123&x=1", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer sk-secret-123")
	req.Header.Set("X-Api-Key", "sk-secret-123")
	req.Header.Set("Content-Type", "application/json")

	s := c.Begin(req, 42, 7)
	if s == nil {
		t.Fatal("session nil")
	}
	// Original request body must remain readable and identical.
	raw, _ := io.ReadAll(req.Body)
	if string(raw) != body {
		t.Fatalf("request body disturbed: %s", raw)
	}
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}, "Set-Cookie": {"a=b"}},
		Body: io.NopCloser(strings.NewReader("data: {\"id\":\"1\",\"output\":[{\"type\":\"reasoning\",\"encrypted_content\":\"cipher-abc\"}]}\n\ndata: [DONE]\n\n"))}
	resp = s.WrapResponse(resp)
	out, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(out), "[DONE]") {
		t.Fatal("response disturbed")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("files=%d", len(files))
	}
	data, _ := os.ReadFile(files[0])
	if strings.Contains(string(data), "sk-secret-123") {
		t.Fatalf("secret leaked: %s", data)
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Model != "gpt-6.3-astra" || rec.ProviderID != 42 || rec.UserID != 7 || !rec.Complete || rec.Response == nil || rec.Response.Format != "sse" {
		t.Fatalf("bad record: %+v", rec)
	}
	var reqBody map[string]any
	if err := json.Unmarshal(rec.Request.Body, &reqBody); err != nil {
		t.Fatal(err)
	}
	if reqBody["temperature"] != 0.7 || reqBody["api_key"] != "[REDACTED]" {
		t.Fatalf("request fields not preserved/redacted: %v", reqBody)
	}
}

// TestCaptureSkipsOtherModelsAndCaps verifies that a non-allowlisted model
// starts no session and that the file cap stops later captures. Exactly one
// file may exist after the capped second attempt.
func TestCaptureSkipsOtherModelsAndCaps(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 1, MaxTotalBytes: 1 << 30}
	mk := func(model string) *http.Request {
		req, _ := http.NewRequest("POST", "https://u.example/v1/messages",
			strings.NewReader(`{"model":"`+model+`","messages":[]}`))
		return req
	}
	if s := c.Begin(mk("claude-sonnet-5"), 1, 7); s != nil {
		t.Fatal("non-allowlisted captured")
	}
	s := c.Begin(mk("claude-fable-5.2"), 1, 7)
	if s == nil {
		t.Fatal("allowlisted skipped")
	}
	resp := s.WrapResponse(&http.Response{StatusCode: 200, Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(`{"id":"msg_1","content":[{"type":"thinking","thinking":"","signature":"sig-abc"},{"type":"text","text":"ok"}]}`))})
	io.ReadAll(resp.Body)
	resp.Body.Close()
	if s2 := c.Begin(mk("claude-fable-5.2"), 1, 7); s2 != nil {
		t.Fatal("cap not enforced")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("files=%d", len(files))
	}
}

// TestGeminiPathModel extracts the model from a Gemini-style URL path when
// the body carries none. The action suffix after the colon must not leak
// into the extracted name.
func TestGeminiPathModel(t *testing.T) {
	req, _ := http.NewRequest("POST", "https://u.example/v1beta/models/gemini-4-neon:generateContent?key=abc",
		strings.NewReader(`{"contents":[]}`))
	if got := ExtractModel(req, []byte(`{"contents":[]}`)); got != "gemini-4-neon" {
		t.Fatalf("got %s", got)
	}
}

// TestCaptureRejectsConvertedAndFreeTraffic verifies the native-only gate:
// converted chat-completions exchanges, Free-group traffic, GPT requests
// without encrypted reasoning, and placeholder reasoning histories must
// start no session, while the same model on its native protocol does.
func TestCaptureRejectsConvertedAndFreeTraffic(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 10, MaxTotalBytes: 1 << 30}
	mk := func(url, body string) *http.Request {
		req, _ := http.NewRequest("POST", url, strings.NewReader(body))
		return req
	}
	claudeChat := mk("https://u.example/v1/chat/completions", `{"model":"claude-opus-5-5","messages":[]}`)
	if s := c.BeginMeta(claudeChat, 1, Meta{UserID: 7, Allowed: true, InboundEndpoint: "/v1/messages"}); s != nil {
		t.Fatal("converted upstream protocol captured")
	}
	claudeNative := mk("https://u.example/v1/messages", `{"model":"claude-opus-5-5","messages":[]}`)
	if s := c.BeginMeta(claudeNative, 1, Meta{UserID: 7, Allowed: true, InboundEndpoint: "/v1/chat/completions"}); s != nil {
		t.Fatal("converted inbound protocol captured")
	}
	freeNative := mk("https://u.example/v1/messages", `{"model":"claude-opus-5-5","messages":[]}`)
	if s := c.BeginMeta(freeNative, 1, Meta{UserID: 7, Allowed: true, GroupName: "Free", InboundEndpoint: "/v1/messages"}); s != nil {
		t.Fatal("Free group captured")
	}
	gptNoInclude := mk("https://u.example/v1/responses", `{"model":"gpt-6.3-astra","input":[]}`)
	if s := c.BeginMeta(gptNoInclude, 1, Meta{UserID: 7, Allowed: true, InboundEndpoint: "/v1/responses"}); s != nil {
		t.Fatal("GPT without encrypted reasoning captured")
	}
	placeholder := mk("https://u.example/v1/messages", `{"model":"claude-opus-5-5","messages":[{"role":"assistant","reasoning_content":"Calling the requested tool."}]}`)
	if s := c.BeginMeta(placeholder, 1, Meta{UserID: 7, Allowed: true, InboundEndpoint: "/v1/messages"}); s != nil {
		t.Fatal("placeholder reasoning captured")
	}
	okReq := mk("https://u.example/v1/messages", `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"hi"}]}`)
	if s := c.BeginMeta(okReq, 1, Meta{UserID: 7, Allowed: true, GroupName: "paid", InboundEndpoint: "/v1/messages"}); s == nil {
		t.Fatal("native paid exchange skipped")
	}
}

// TestCaptureDiscardsErrorsAndMissingCiphertext verifies finish-time
// validation: error attempts and successful responses without reasoning
// ciphertext write nothing, while a signed native response writes one
// record carrying request, group, and protocol identity and no
// backfilled session identifier.
func TestCaptureDiscardsErrorsAndMissingCiphertext(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 10, MaxTotalBytes: 1 << 30}
	meta := Meta{UserID: 7, Allowed: true, RequestID: "req-1", GroupID: 9, GroupName: "paid", InboundEndpoint: "/v1/messages"}
	run := func(status int, respBody, prompt string) {
		body := `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"` + prompt + `"}]}`
		req, _ := http.NewRequest("POST", "https://u.example/v1/messages", strings.NewReader(body))
		s := c.BeginMeta(req, 42, meta)
		if s == nil {
			t.Fatal("session nil")
		}
		resp := s.WrapResponse(&http.Response{StatusCode: status, Header: http.Header{},
			Body: io.NopCloser(strings.NewReader(respBody))})
		io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	run(503, `{"error":"queue"}`, "first")
	run(200, `{"id":"msg_1","content":[{"type":"text","text":"ok"}]}`, "second")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 0 {
		t.Fatalf("discarded attempts wrote %d files", len(files))
	}
	run(200, `{"id":"msg_2","content":[{"type":"thinking","thinking":"","signature":"sig-abc"}]}`, "third")
	files, _ = filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("files=%d", len(files))
	}
	data, _ := os.ReadFile(files[0])
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.RequestID != "req-1" || rec.Attempt != 3 || rec.SessionID != "" || rec.SessionSource != "" ||
		rec.GroupName != "paid" || rec.Protocol != "anthropic-messages" || rec.InboundEndpoint != "/v1/messages" {
		t.Fatalf("identity missing: %+v", rec)
	}
}

// TestCaptureDedupCaps verifies exact-duplicate bodies and repeated turns
// of one derived session cannot fill the capture: identical resends write
// once, and one conversation opening stops at the per-session cap.
func TestCaptureDedupCaps(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 50, MaxTotalBytes: 1 << 30}
	meta := Meta{UserID: 7, Allowed: true, GroupName: "paid", InboundEndpoint: "/v1/messages"}
	run := func(body string) {
		req, _ := http.NewRequest("POST", "https://u.example/v1/messages", strings.NewReader(body))
		s := c.BeginMeta(req, 42, meta)
		if s == nil {
			t.Fatal("session nil")
		}
		resp := s.WrapResponse(&http.Response{StatusCode: 200, Header: http.Header{},
			Body: io.NopCloser(strings.NewReader(`{"id":"msg","content":[{"type":"thinking","thinking":"","signature":"sig"}]}`))})
		io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	opening := `{"model":"claude-opus-5-5","system":"sys","messages":[{"role":"user","content":"start"}`
	run(opening + `]}`)
	run(opening + `]}`)
	for i := 0; i < 6; i++ {
		run(opening + `,{"role":"assistant","content":"turn` + strings.Repeat("x", i+1) + `"}]}`)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != maxPerSession {
		t.Fatalf("files=%d want per-session cap %d", len(files), maxPerSession)
	}
}

// TestPrepareRequestInjectsEncryptedReasoning verifies capture-time include
// injection: a native GPT request without the include gains it, while Free
// group, converted protocol, and reasoning-disabled requests stay untouched.
func TestPrepareRequestInjectsEncryptedReasoning(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 10, MaxTotalBytes: 1 << 30}
	meta := Meta{UserID: 7, Allowed: true, GroupName: "paid", InboundEndpoint: "/v1/responses"}
	mk := func(url, body string) *http.Request {
		req, _ := http.NewRequest("POST", url, strings.NewReader(body))
		return req
	}
	req := mk("https://u.example/v1/responses", `{"model":"gpt-6.3-astra","input":[],"include":["file_search_call.results"]}`)
	c.PrepareRequest(req, meta)
	raw, _ := io.ReadAll(req.Body)
	if !strings.Contains(string(raw), "reasoning.encrypted_content") || !strings.Contains(string(raw), "file_search_call.results") {
		t.Fatalf("include not injected: %s", raw)
	}
	free := mk("https://u.example/v1/responses", `{"model":"gpt-6.3-astra","input":[]}`)
	freeMeta := meta
	freeMeta.GroupName = "Free"
	c.PrepareRequest(free, freeMeta)
	raw, _ = io.ReadAll(free.Body)
	if strings.Contains(string(raw), "encrypted_content") {
		t.Fatalf("Free request mutated: %s", raw)
	}
	disabled := mk("https://u.example/v1/responses", `{"model":"gpt-6.3-astra","input":[],"reasoning":{"effort":"none"}}`)
	c.PrepareRequest(disabled, meta)
	raw, _ = io.ReadAll(disabled.Body)
	if strings.Contains(string(raw), "encrypted_content") {
		t.Fatalf("reasoning-disabled request mutated: %s", raw)
	}
}

// TestCaptureSessionAndTimingFields verifies session identifiers are never
// backfilled: prompt_cache_key alone writes no session_id, an explicit
// body session_id is hashed and recorded, and request/upstream/capture
// timestamps are recorded separately.
func TestCaptureSessionAndTimingFields(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 10, MaxTotalBytes: 1 << 30}
	started := time.Date(2026, 12, 27, 1, 2, 3, 0, time.UTC)
	run := func(body string) {
		req, _ := http.NewRequest("POST", "https://u.example/v1/responses", strings.NewReader(body))
		s := c.BeginMeta(req, 42, Meta{UserID: 7, Allowed: true, RequestID: "r", RequestStartedAt: started, GroupName: "paid", InboundEndpoint: "/v1/responses"})
		if s == nil {
			t.Fatal("session nil")
		}
		resp := s.WrapResponse(&http.Response{StatusCode: 200, Header: http.Header{},
			Body: io.NopCloser(strings.NewReader("data: {\"sequence_number\":0,\"output\":[{\"type\":\"reasoning\",\"encrypted_content\":\"cipher\"}]}\n\ndata: {\"sequence_number\":1}\n\ndata: [DONE]\n\n"))})
		io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	run(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":"a"}],"include":["reasoning.encrypted_content"],"prompt_cache_key":"cache-1"}`)
	run(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":"b"}],"include":["reasoning.encrypted_content"],"session_id":"native-1"}`)
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 2 {
		t.Fatalf("files=%d", len(files))
	}
	seen := map[string]bool{}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		if raw["request_started_at"] != "2026-12-27T01:02:03Z" || raw["upstream_started_at"] == "" || raw["captured_at"] == "" {
			t.Fatalf("timing fields: %v", raw)
		}
		if sid, _ := raw["session_id"].(string); sid == "native-1" {
			t.Fatal("top-level session id not hashed")
		}
		_, has := raw["session_id"]
		seen[map[bool]string{true: "with", false: "without"}[has]] = true
	}
	if !seen["with"] || !seen["without"] {
		t.Fatalf("session presence: %v", seen)
	}
}

// TestCaptureDiscardsBrokenStreamSequence verifies a gapped
// sequence_number run writes nothing instead of being renumbered.
func TestCaptureDiscardsBrokenStreamSequence(t *testing.T) {
	dir := t.TempDir()
	c := &Capturer{Dir: dir, MaxFiles: 10, MaxTotalBytes: 1 << 30}
	body := `{"model":"gpt-6.3-astra","input":[],"include":["reasoning.encrypted_content"]}`
	req, _ := http.NewRequest("POST", "https://u.example/v1/responses", strings.NewReader(body))
	s := c.BeginMeta(req, 42, Meta{UserID: 7, Allowed: true, GroupName: "paid", InboundEndpoint: "/v1/responses"})
	if s == nil {
		t.Fatal("session nil")
	}
	resp := s.WrapResponse(&http.Response{StatusCode: 200, Header: http.Header{},
		Body: io.NopCloser(strings.NewReader("data: {\"sequence_number\":5,\"output\":[{\"type\":\"reasoning\",\"encrypted_content\":\"cipher\"}]}\n\ndata: {\"sequence_number\":46}\n\n"))})
	io.ReadAll(resp.Body)
	resp.Body.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 0 {
		t.Fatalf("broken sequence wrote %d files", len(files))
	}
}
