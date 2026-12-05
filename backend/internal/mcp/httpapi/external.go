package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// external.go connects authenticated workspace users to approved external MCP
// reading tools. Service addresses and permitted operations come from the local
// catalog. Credentials belong to one browser request and its remote session;
// neither a global service account nor this site's administrator MCP token is
// used to authorize external work.
//
// Each request owns its client, deadline, and session cleanup. Tool discovery
// and execution independently check the catalog, so editing a browser request
// cannot select another host or invoke an unlisted operation. Model calls and
// their billing remain on the existing API-key gateway; these routes only
// discover tools and return external text to the workspace.

// External limits bound panel input, remote session duration, and model-visible
// output while allowing documentation tools to return useful excerpts.
const (
	externalTimeout       = 45 * time.Second
	externalMaxBody       = 128 * 1024
	externalMaxOutput     = 64 * 1024
	externalMaxResponse   = 2 * 1024 * 1024
	externalMaxToolCount  = 64
	externalMaxCredential = 8192
)

// externalRequest carries request-scoped credentials and optional tool execution input.
type externalRequest struct {
	AccessToken string          `json:"access_token"` // Optional service bearer credential.
	Name        string          `json:"name"`         // Upstream permitted tool name.
	Arguments   json.RawMessage `json:"arguments"`    // JSON object tool arguments.
}

// externalTool exposes a reading tool without server protocol metadata or credentials.
type externalTool struct {
	Name        string `json:"name"`         // Upstream operation lookup name.
	Description string `json:"description"`  // Model-visible operation description.
	InputSchema any    `json:"input_schema"` // Upstream JSON parameter schema.
}

// externalTransport attaches a credential exclusively to its pinned service requests.
type externalTransport struct {
	Base        http.RoundTripper // Shared underlying HTTP connection transport.
	AccessToken string            // Request-owned bearer credential value.
	GitHub      bool              // Enables GitHub's upstream readonly header.
}

// externalBody bounds remote reads while retaining the original response cleanup.
type externalBody struct {
	io.Reader // Bounded remote response reader.
	io.Closer // Original remote connection closer.
}

// RegisterExternalRoutes mounts catalog, discovery, and execution under authenticated routes.
// The caller supplies JWT and backend-user middleware. Discovery and calls also
// use the supplied heavy limiter; responses contain request-private tool content.
func RegisterExternalRoutes(group *gin.RouterGroup, heavy gin.HandlerFunc) {
	routes := group.Group("/user/chat/mcp")
	routes.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	routes.GET("/servers", func(c *gin.Context) {
		httpx.Success(c, externalServers())
	})
	routes.POST("/servers/:server/tools", heavy, externalTools)
	routes.POST("/servers/:server/call", heavy, externalCall)
}

// externalTools lists only catalog-permitted tools from a fresh remote session.
// Credentials are consumed for this request and discarded when the session
// closes. An unavailable service returns a failure instead of an empty catalog.
func externalTools(c *gin.Context) {
	server, input, ok := externalInput(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), externalTimeout)
	defer cancel()
	session, err := externalConnect(ctx, server, input.AccessToken)
	if err != nil {
		httpx.Error(c, http.StatusBadGateway, "External MCP connection failed; check credentials and service availability")
		return
	}
	// Session shutdown releases remote resources after the request result is decided;
	// a shutdown error cannot replace the discovery response already being produced.
	defer func() { _ = session.Close() }()
	tools := make([]externalTool, 0)
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			httpx.Error(c, http.StatusBadGateway, "External MCP tool discovery failed")
			return
		}
		if len(tools) >= externalMaxToolCount {
			break
		}
		if tool != nil && slices.Contains(server.AllowedTools, tool.Name) {
			tools = append(tools, externalTool{
				Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema,
			})
		}
	}
	httpx.Success(c, tools)
}

// externalCall executes one catalog-permitted reading tool and returns bounded text.
// The workspace supplies the raw upstream name, an object argument, and its own
// service credential. Remote tool errors retain their text and explicit status.
func externalCall(c *gin.Context) {
	server, input, ok := externalInput(c)
	if !ok {
		return
	}
	if !slices.Contains(server.AllowedTools, input.Name) {
		httpx.Error(c, http.StatusBadRequest, "This MCP tool is not available in the workspace")
		return
	}
	var arguments map[string]any
	if err := json.Unmarshal(input.Arguments, &arguments); err != nil || arguments == nil {
		httpx.Error(c, http.StatusBadRequest, "MCP tool arguments must be a JSON object")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), externalTimeout)
	defer cancel()
	session, err := externalConnect(ctx, server, input.AccessToken)
	if err != nil {
		httpx.Error(c, http.StatusBadGateway, "External MCP connection failed; check credentials and service availability")
		return
	}
	// Session shutdown releases remote resources after the request result is decided;
	// a shutdown error cannot replace the tool response already being produced.
	defer func() { _ = session.Close() }()
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: input.Name, Arguments: arguments})
	if err != nil || reply == nil {
		httpx.Error(c, http.StatusBadGateway, "External MCP tool request failed")
		return
	}
	text, truncated, err := externalText(reply)
	if err != nil {
		httpx.Error(c, http.StatusBadGateway, "External MCP returned unsupported structured output")
		return
	}
	httpx.Success(c, gin.H{"content": text, "is_error": reply.IsError, "truncated": truncated})
}

// externalInput resolves a known service and validates a strictly decoded request.
// Credentials use the standard access_token field for panel audit redaction.
// A required credential must be supplied by the requesting user's workspace.
func externalInput(c *gin.Context) (externalServer, externalRequest, bool) {
	var server externalServer
	for _, candidate := range externalServers() {
		if candidate.ID == c.Param("server") {
			server = candidate
			break
		}
	}
	if server.ID == "" {
		httpx.Error(c, http.StatusNotFound, "Unknown external MCP service")
		return server, externalRequest{}, false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, externalMaxBody)
	var input externalRequest
	if err := httpx.BindJSONStrict(c, &input); err != nil {
		httpx.Error(c, http.StatusBadRequest, "Invalid external MCP request")
		return server, input, false
	}
	input.AccessToken = strings.TrimSpace(input.AccessToken)
	if len(input.AccessToken) > externalMaxCredential || strings.ContainsAny(input.AccessToken, "\r\n") {
		httpx.Error(c, http.StatusBadRequest, "Invalid external MCP credential")
		return server, input, false
	}
	if server.Auth == "required" && input.AccessToken == "" {
		httpx.Error(c, http.StatusBadRequest, "This MCP service requires your own access token")
		return server, input, false
	}
	return server, input, true
}

// externalConnect initializes a remote client tied to the caller's deadline.
// Callers close successful sessions. Redirects are rejected to keep credentials
// on their catalog host, and SDK reconnect retries remain disabled for calls.
func externalConnect(ctx context.Context, server externalServer, token string) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "TokenRouter-workspace", Version: "1.0.0"}, nil)
	return client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: server.Endpoint, MaxRetries: -1, DisableStandaloneSSE: true,
		MaxEventSize: externalMaxResponse,
		HTTPClient: &http.Client{
			Timeout:   externalTimeout,
			Transport: externalTransport{Base: http.DefaultTransport, AccessToken: token, GitHub: server.ID == "github"},
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return errors.New("external MCP redirects are disabled")
			},
		},
	}, nil)
}

// RoundTrip adds request-local authentication without mutating the SDK-owned request.
// The caller closes the response body. JSON and streaming responses share a
// bounded reader while retaining the original closer for connection cleanup.
func (transport externalTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	outbound := request.Clone(request.Context())
	if transport.AccessToken != "" {
		outbound.Header.Set("Authorization", "Bearer "+transport.AccessToken)
	}
	if transport.GitHub {
		outbound.Header.Set("X-MCP-Readonly", "true")
	}
	response, err := transport.Base.RoundTrip(outbound)
	if err == nil && response != nil && response.Body != nil {
		// Both JSON and SSE bodies are bounded before SDK decoding so remote binary
		// payloads cannot bypass the workspace's smaller model-visible text limit.
		response.Body = &externalBody{Reader: io.LimitReader(response.Body, externalMaxResponse), Closer: response.Body}
	}
	return response, err
}

// externalText extracts textual tool output and marks UTF-8-safe excerpt truncation.
// Structured content is used when text blocks are absent. Binary and embedded
// resources are excluded from this text-only chat workspace's tool results.
func externalText(reply *mcp.CallToolResult) (string, bool, error) {
	var parts []string
	for _, content := range reply.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	if len(parts) == 0 && reply.StructuredContent != nil {
		encoded, err := json.Marshal(reply.StructuredContent)
		if err != nil {
			return "", false, err
		}
		parts = append(parts, string(encoded))
	}
	text := strings.Join(parts, "\n")
	if len(text) <= externalMaxOutput {
		return text, false, nil
	}
	// Moving backward to a character boundary retains valid UTF-8 when a tool's
	// excerpt ends inside a multibyte character; the caller receives a truncation flag.
	end := externalMaxOutput
	for end > 0 && text[end]&0xc0 == 0x80 {
		end--
	}
	return text[:end], true, nil
}
