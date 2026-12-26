package rawcapture

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	body := `{"model":"gpt-6.3-astra","messages":[{"role":"user","content":"hi"}],"api_key":"sk-secret-123","temperature":0.7}`
	req, _ := http.NewRequest("POST", "https://upstream.example/v1/chat/completions?key=sk-secret-123&x=1", strings.NewReader(body))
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
		Body: io.NopCloser(strings.NewReader("data: {\"id\":\"1\",\"choices\":[]}\n\ndata: [DONE]\n\n"))}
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
		Body: io.NopCloser(strings.NewReader(`{"id":"msg_1","content":[{"type":"text","text":"ok"}]}`))})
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
