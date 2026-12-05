package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

// external_test.go verifies workspace MCP catalog and HTTP admission rules
// without connecting to an external provider. It covers pinned service addresses,
// request-scoped credentials, tool allowlists, strict input, and bounded Unicode
// output independently from administrator MCP authorization.

// TestExternalCatalog verifies all configured services pin credential-free HTTPS addresses.
// Reading allowlists exclude account mutations and the generic Hugging Face filesystem tool.
func TestExternalCatalog(t *testing.T) {
	seen := make(map[string]bool)
	for _, server := range externalServers() {
		require.False(t, seen[server.ID])
		seen[server.ID] = true
		endpoint, err := url.Parse(server.Endpoint)
		require.NoError(t, err)
		require.Equal(t, "https", endpoint.Scheme)
		require.Nil(t, endpoint.User)
		require.NotEmpty(t, server.AllowedTools)
		require.NotContains(t, server.AllowedTools, "hf_fs")
	}
	require.Len(t, seen, 9)
}

// TestExternalAdmission rejects unauthorized input before contacting any remote service.
// Unknown services, malformed bodies, absent credentials, and unlisted tools remain explicit failures.
func TestExternalAdmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterExternalRoutes(router.Group(""), func(c *gin.Context) { c.Next() })
	for _, fixture := range []struct {
		name   string // Admission scenario display name.
		path   string // Requested service operation path.
		body   string // Untrusted panel JSON request.
		status int    // Expected rejection HTTP status.
	}{
		{"unknown server", "/servers/unknown/tools", `{}`, http.StatusNotFound},
		{"custom endpoint", "/servers/deepwiki/tools", `{"endpoint":"https://example.com"}`, http.StatusBadRequest},
		{"required token", "/servers/github/tools", `{}`, http.StatusBadRequest},
		{"unlisted tool", "/servers/deepwiki/call", `{"name":"delete_repository","arguments":{}}`, http.StatusBadRequest},
		{"array arguments", "/servers/deepwiki/call", `{"name":"ask_wiki_question","arguments":[]}`, http.StatusBadRequest},
		{"header injection", "/servers/deepwiki/tools", `{"access_token":"bad\r\nheader"}`, http.StatusBadRequest},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/user/chat/mcp"+fixture.path, strings.NewReader(fixture.body))
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			require.Equal(t, fixture.status, recorder.Code)
			require.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
		})
	}
}

// TestExternalText retains valid Unicode when a documentation result exceeds the excerpt limit.
// Structured-only output remains usable while binary blocks stay outside text chat results.
func TestExternalText(t *testing.T) {
	text, truncated, err := externalText(&mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: strings.Repeat("字", externalMaxOutput)}},
	})
	require.NoError(t, err)
	require.True(t, truncated)
	encoded, err := json.Marshal(text)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "\\ufffd")
	require.LessOrEqual(t, len(text), externalMaxOutput)
	text, truncated, err = externalText(&mcp.CallToolResult{StructuredContent: map[string]any{"answer": "docs"}})
	require.NoError(t, err)
	require.False(t, truncated)
	require.JSONEq(t, `{"answer":"docs"}`, text)
}

// TestExternalSession exercises the actual SDK transport against a local MCP service.
// Request-owned authentication and GitHub readonly policy survive discovery and a complete tool result round trip.
func TestExternalSession(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "workspace-fixture", Version: "1.0.0"}, nil)
	server.AddTool(&mcp.Tool{Name: "search", Description: "Read documentation", InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Verified documentation"}}}, nil
		})
	transport := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true})
	remote := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer fixture-token" {
			t.Error("request-scoped authorization was not forwarded")
		}
		if request.Header.Get("X-MCP-Readonly") != "true" {
			t.Error("GitHub readonly policy was not forwarded")
		}
		transport.ServeHTTP(writer, request)
	}))
	defer remote.Close()
	ctx, cancel := context.WithTimeout(context.Background(), externalTimeout)
	defer cancel()
	session, err := externalConnect(ctx, externalServer{ID: "github", Endpoint: remote.URL}, "fixture-token")
	require.NoError(t, err)
	defer func() { require.NoError(t, session.Close()) }()
	tools, err := session.ListTools(ctx, nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 1)
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "search", Arguments: map[string]any{}})
	require.NoError(t, err)
	text, truncated, err := externalText(reply)
	require.NoError(t, err)
	require.False(t, truncated)
	require.Equal(t, "Verified documentation", text)
}
