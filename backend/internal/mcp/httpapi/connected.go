package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/oauthconnections"
	"github.com/TokenFlux/TokenRouter/internal/server/httpx"
)

// connected.go exposes the signed-in workspace user's consented OAuth
// connections as MCP-style tools: git search/read/commit/PR over
// GitHub/GitLab/Gitee, calendar and file reads over Google/Microsoft, and
// Feishu document listing. Every call re-checks current feature flags and
// the consented capability, then loads the grant through the vault, which
// audits the use. Write tools never execute on first sight: without
// confirm=true the call returns a confirmation_required preview and no
// grant is even decrypted, so a model cannot mutate a repository from an
// unreviewed tool call.

// ConnectedGrantSource is the application service behind connected tools:
// current flags, consent checks, audited grant loading, and audit writes.
type ConnectedGrantSource interface {
	ConnectedFlags(ctx context.Context) (oauthconnections.Flags, error)
	ConnectedHasCapability(ctx context.Context, userID int64, provider, capability string) (bool, error)
	ConnectedLoadGrant(ctx context.Context, userID int64, provider, capability string) (oauthconnections.Grant, error)
	ConnectedAudit(ctx context.Context, userID int64, provider, action, detail string) error
}

// connectedTool describes one tool/provider pairing and the capability a
// call must hold. Write tools require explicit confirmation per call.
type connectedTool struct {
	Name        string
	Provider    string
	Capability  string
	Write       bool
	Description string
	InputSchema map[string]any
}

// connectedTools is the static tool catalog; listing filters it by flags
// and consent, and calls resolve against it so unknown pairings fail.
var connectedTools = []connectedTool{
	{Name: "git_search", Provider: "github", Capability: "git.read", Description: "Search GitHub repositories or code", InputSchema: schema(map[string]string{"query": "string", "target": "string", "limit": "integer"}, "query")},
	{Name: "git_search", Provider: "gitlab", Capability: "git.read", Description: "Search GitLab repositories or code", InputSchema: schema(map[string]string{"query": "string", "target": "string", "limit": "integer"}, "query")},
	{Name: "git_search", Provider: "gitee", Capability: "git.read", Description: "Search Gitee repositories or code", InputSchema: schema(map[string]string{"query": "string", "target": "string", "limit": "integer"}, "query")},
	{Name: "git_read", Provider: "github", Capability: "git.read", Description: "Read a file from a GitHub repository", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "path": "string", "ref": "string"}, "owner", "repo", "path")},
	{Name: "git_read", Provider: "gitlab", Capability: "git.read", Description: "Read a file from a GitLab repository", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "path": "string", "ref": "string"}, "owner", "repo", "path")},
	{Name: "git_read", Provider: "gitee", Capability: "git.read", Description: "Read a file from a Gitee repository", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "path": "string", "ref": "string"}, "owner", "repo", "path")},
	{Name: "git_commit", Provider: "github", Capability: "git.write", Write: true, Description: "Create or update a file in a GitHub repository (requires confirmation)", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "path": "string", "branch": "string", "message": "string", "content": "string", "update": "boolean", "existing_sha": "string"}, "owner", "repo", "path", "branch", "message", "content")},
	{Name: "git_commit", Provider: "gitlab", Capability: "git.write", Write: true, Description: "Create or update a file in a GitLab repository (requires confirmation)", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "path": "string", "branch": "string", "message": "string", "content": "string", "update": "boolean", "existing_sha": "string"}, "owner", "repo", "path", "branch", "message", "content")},
	{Name: "git_commit", Provider: "gitee", Capability: "git.write", Write: true, Description: "Create or update a file in a Gitee repository (requires confirmation)", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "path": "string", "branch": "string", "message": "string", "content": "string", "update": "boolean", "existing_sha": "string"}, "owner", "repo", "path", "branch", "message", "content")},
	{Name: "git_pr", Provider: "github", Capability: "git.write", Write: true, Description: "Open a GitHub pull request (requires confirmation)", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "title": "string", "body": "string", "head": "string", "base": "string"}, "owner", "repo", "title", "head", "base")},
	{Name: "git_pr", Provider: "gitlab", Capability: "git.write", Write: true, Description: "Open a GitLab merge request (requires confirmation)", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "title": "string", "body": "string", "head": "string", "base": "string"}, "owner", "repo", "title", "head", "base")},
	{Name: "git_pr", Provider: "gitee", Capability: "git.write", Write: true, Description: "Open a Gitee pull request (requires confirmation)", InputSchema: schema(map[string]string{"owner": "string", "repo": "string", "title": "string", "body": "string", "head": "string", "base": "string"}, "owner", "repo", "title", "head", "base")},
	{Name: "calendar_read", Provider: "google", Capability: "calendar.read", Description: "List or read Google Calendar events", InputSchema: schema(map[string]string{"calendar_id": "string", "event_id": "string", "time_min": "string", "time_max": "string", "limit": "integer"})},
	{Name: "calendar_read", Provider: "microsoft", Capability: "calendar.read", Description: "List or read Microsoft calendar events", InputSchema: schema(map[string]string{"event_id": "string", "time_min": "string", "time_max": "string", "limit": "integer"})},
	{Name: "files_read", Provider: "google", Capability: "drive.read", Description: "List or read Google Drive files", InputSchema: schema(map[string]string{"file_id": "string", "query": "string", "limit": "integer", "download": "boolean"})},
	{Name: "files_read", Provider: "microsoft", Capability: "files.read", Description: "List or read OneDrive files", InputSchema: schema(map[string]string{"file_id": "string", "folder_id": "string", "limit": "integer", "download": "boolean"})},
	{Name: "docs_read", Provider: "feishu", Capability: "docs.read", Description: "List Feishu Drive documents", InputSchema: schema(map[string]string{"folder_token": "string", "limit": "integer"})},
}

// schema builds a small JSON-schema object for one tool's arguments.
func schema(properties map[string]string, required ...string) map[string]any {
	props := map[string]any{}
	for name, kind := range properties {
		props[name] = map[string]any{"type": kind}
	}
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

// googleWorkspace is the Google client surface connected tools use.
type googleWorkspace interface {
	ListEvents(ctx context.Context, calendarID string, timeMin, timeMax time.Time, limit int) ([]oauthconnections.CalendarEvent, error)
	GetEvent(ctx context.Context, calendarID, eventID string) (oauthconnections.CalendarEvent, error)
	ListDriveFiles(ctx context.Context, query string, limit int) ([]oauthconnections.DriveFile, error)
	GetDriveFile(ctx context.Context, fileID string) (oauthconnections.DriveFile, error)
	ReadDriveFile(ctx context.Context, fileID string) (oauthconnections.DriveFileContent, error)
}

// microsoftWorkspace is the Microsoft Graph surface connected tools use.
type microsoftWorkspace interface {
	ListEvents(ctx context.Context, start, end time.Time, limit int) ([]oauthconnections.CalendarEvent, error)
	GetEvent(ctx context.Context, eventID string) (oauthconnections.CalendarEvent, error)
	ListFiles(ctx context.Context, folderID string, limit int) ([]oauthconnections.DriveFile, error)
	GetFile(ctx context.Context, itemID string) (oauthconnections.DriveFile, error)
	ReadFile(ctx context.Context, itemID string) (oauthconnections.DriveFileContent, error)
}

// feishuWorkspace is the Feishu client surface connected tools use.
type feishuWorkspace interface {
	ListDocs(ctx context.Context, folderToken string, limit int) ([]oauthconnections.DocEntry, error)
}

// connectedClients builds provider clients from a loaded grant token.
// Production uses the oauthconnections constructors; tests inject fakes.
type connectedClients struct {
	git       func(provider, token string) (oauthconnections.GitClient, error)
	google    func(token string) (googleWorkspace, error)
	microsoft func(token string) (microsoftWorkspace, error)
	feishu    func(token string) (feishuWorkspace, error)
}

// defaultConnectedClients wires the real provider API clients.
func defaultConnectedClients() connectedClients {
	return connectedClients{
		git: func(provider, token string) (oauthconnections.GitClient, error) {
			switch provider {
			case "github":
				return oauthconnections.NewGitHubClient(token)
			case "gitlab":
				return oauthconnections.NewGitLabClient(token)
			case "gitee":
				return oauthconnections.NewGiteeClient(token)
			}
			return nil, fmt.Errorf("connected tools: unsupported git provider %q", provider)
		},
		google: func(token string) (googleWorkspace, error) {
			return oauthconnections.NewGoogleClient(token)
		},
		microsoft: func(token string) (microsoftWorkspace, error) {
			return oauthconnections.NewMicrosoftClient(token)
		},
		feishu: func(token string) (feishuWorkspace, error) {
			return oauthconnections.NewFeishuClient(token)
		},
	}
}

// connectedHandler serves the connected-tool routes for one grant source.
type connectedHandler struct {
	source  ConnectedGrantSource // flags, consent, grants, audit
	clients connectedClients     // provider client factories
}

// RegisterConnectedRoutes mounts connected-tool discovery and calls under
// the authenticated workspace MCP surface, behind the heavy limiter.
func RegisterConnectedRoutes(group *gin.RouterGroup, heavy gin.HandlerFunc, source ConnectedGrantSource) {
	handler := &connectedHandler{source: source, clients: defaultConnectedClients()}
	routes := group.Group("/user/chat/mcp/connected")
	routes.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	routes.POST("/tools", heavy, handler.tools)
	routes.POST("/call", heavy, handler.call)
}

// connectedUser resolves the signed-in user or writes the 401.
func connectedUser(c *gin.Context) (int64, bool) {
	subject, ok := authctx.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		httpx.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}

// toolAllowed reports whether flags currently allow the tool's capability.
func toolAllowed(flags oauthconnections.Flags, tool connectedTool) bool {
	for _, capability := range oauthconnections.Catalog {
		if capability.Provider == tool.Provider && capability.Key == tool.Capability {
			return flags.Allowed(capability, false)
		}
	}
	return false
}

// tools lists the connected tools the user can call right now: flag-allowed
// pairings whose capability the user has consented to and not let expire.
func (h *connectedHandler) tools(c *gin.Context) {
	userID, ok := connectedUser(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	flags, err := h.source.ConnectedFlags(ctx)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load connected tools")
		return
	}
	tools := make([]gin.H, 0, len(connectedTools))
	for _, tool := range connectedTools {
		if !toolAllowed(flags, tool) {
			continue
		}
		consented, err := h.source.ConnectedHasCapability(ctx, userID, tool.Provider, tool.Capability)
		if err != nil {
			httpx.Error(c, http.StatusInternalServerError, "Failed to load connected tools")
			return
		}
		if !consented {
			continue
		}
		tools = append(tools, gin.H{
			"name": tool.Name, "provider": tool.Provider, "capability": tool.Capability,
			"description": tool.Description, "input_schema": tool.InputSchema, "write": tool.Write,
		})
	}
	httpx.Success(c, tools)
}

// connectedCallRequest is one tool invocation from the workspace.
type connectedCallRequest struct {
	Name      string          `json:"name"`      // tool name, e.g. git_read
	Provider  string          `json:"provider"`  // oauth provider the grant belongs to
	Arguments json.RawMessage `json:"arguments"` // JSON object tool arguments
	Confirm   bool            `json:"confirm"`   // explicit approval for write tools
}

// call executes one connected tool after flag, consent, and (for writes)
// confirmation checks. An unconfirmed write returns a preview with status
// confirmation_required and executes nothing.
func (h *connectedHandler) call(c *gin.Context) {
	userID, ok := connectedUser(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, externalMaxBody)
	var input connectedCallRequest
	if err := httpx.BindJSONStrict(c, &input); err != nil {
		httpx.BadRequest(c, "Invalid connected tool request")
		return
	}
	var tool *connectedTool
	for i := range connectedTools {
		if connectedTools[i].Name == input.Name && connectedTools[i].Provider == input.Provider {
			tool = &connectedTools[i]
			break
		}
	}
	if tool == nil {
		httpx.BadRequest(c, "This connected tool is not available for the provider")
		return
	}
	arguments := map[string]any{}
	if len(input.Arguments) > 0 {
		if err := json.Unmarshal(input.Arguments, &arguments); err != nil || arguments == nil {
			httpx.BadRequest(c, "Connected tool arguments must be a JSON object")
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), externalTimeout)
	defer cancel()
	flags, err := h.source.ConnectedFlags(ctx)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load connected tools")
		return
	}
	if !toolAllowed(flags, *tool) {
		httpx.Forbidden(c, "This connected capability is disabled")
		return
	}
	consented, err := h.source.ConnectedHasCapability(ctx, userID, tool.Provider, tool.Capability)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "Failed to load connected tools")
		return
	}
	if !consented {
		httpx.Forbidden(c, "Connect this capability in your profile before using the tool")
		return
	}
	if tool.Write && !input.Confirm {
		httpx.Success(c, gin.H{
			"status": "confirmation_required", "is_error": false,
			"preview": gin.H{
				"name": tool.Name, "provider": tool.Provider,
				"description": tool.Description, "arguments": arguments,
			},
		})
		return
	}
	grant, err := h.source.ConnectedLoadGrant(ctx, userID, tool.Provider, tool.Capability)
	if err != nil {
		if errors.Is(err, oauthconnections.ErrGrantExpired) {
			httpx.Error(c, http.StatusConflict, "The connected grant has expired; reconnect the capability in your profile")
			return
		}
		httpx.Error(c, http.StatusBadGateway, "Failed to load the connected grant")
		return
	}
	result, err := h.execute(ctx, *tool, grant.AccessToken, arguments)
	if err != nil {
		httpx.Error(c, http.StatusBadGateway, "Connected tool call failed: "+err.Error())
		return
	}
	if tool.Write {
		// The vault already audited grant use; record the mutation itself
		// so write history is distinguishable from reads.
		_ = h.source.ConnectedAudit(ctx, userID, tool.Provider, "mcp_write", tool.Name)
	}
	httpx.Success(c, gin.H{"status": "ok", "is_error": false, "content": result})
}

// argString reads one string argument, empty when absent or mistyped.
func argString(arguments map[string]any, key string) string {
	value, _ := arguments[key].(string)
	return strings.TrimSpace(value)
}

// argRaw reads one string argument without trimming, for file content and
// pull-request bodies where surrounding whitespace is meaningful.
func argRaw(arguments map[string]any, key string) string {
	value, _ := arguments[key].(string)
	return value
}

// argBool reads one boolean argument, false when absent or mistyped.
func argBool(arguments map[string]any, key string) bool {
	value, _ := arguments[key].(bool)
	return value
}

// argLimit reads one integer limit argument, zero when absent so provider
// clients apply their own defaults and clamps.
func argLimit(arguments map[string]any) int {
	if value, ok := arguments["limit"].(float64); ok {
		return int(value)
	}
	return 0
}

// argTime parses one RFC3339 time argument; empty stays zero.
func argTime(arguments map[string]any, key string) (time.Time, error) {
	raw := argString(arguments, key)
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s must be RFC3339", key)
	}
	return parsed, nil
}

// execute dispatches one authorized call to its provider client and shapes
// the result as JSON-ready values with bounded file content.
func (h *connectedHandler) execute(ctx context.Context, tool connectedTool, token string, arguments map[string]any) (any, error) {
	switch tool.Name {
	case "git_search", "git_read", "git_commit", "git_pr":
		client, err := h.clients.git(tool.Provider, token)
		if err != nil {
			return nil, err
		}
		return executeGit(ctx, client, tool.Name, arguments)
	case "calendar_read":
		timeMin, err := argTime(arguments, "time_min")
		if err != nil {
			return nil, err
		}
		timeMax, err := argTime(arguments, "time_max")
		if err != nil {
			return nil, err
		}
		if tool.Provider == "google" {
			client, err := h.clients.google(token)
			if err != nil {
				return nil, err
			}
			if eventID := argString(arguments, "event_id"); eventID != "" {
				event, err := client.GetEvent(ctx, argString(arguments, "calendar_id"), eventID)
				return eventJSON(event), err
			}
			events, err := client.ListEvents(ctx, argString(arguments, "calendar_id"), timeMin, timeMax, argLimit(arguments))
			return eventsJSON(events), err
		}
		client, err := h.clients.microsoft(token)
		if err != nil {
			return nil, err
		}
		if eventID := argString(arguments, "event_id"); eventID != "" {
			event, err := client.GetEvent(ctx, eventID)
			return eventJSON(event), err
		}
		events, err := client.ListEvents(ctx, timeMin, timeMax, argLimit(arguments))
		return eventsJSON(events), err
	case "files_read":
		if tool.Provider == "google" {
			client, err := h.clients.google(token)
			if err != nil {
				return nil, err
			}
			if fileID := argString(arguments, "file_id"); fileID != "" {
				if argBool(arguments, "download") {
					content, err := client.ReadDriveFile(ctx, fileID)
					return driveContentJSON(content), err
				}
				file, err := client.GetDriveFile(ctx, fileID)
				return driveFileJSON(file), err
			}
			files, err := client.ListDriveFiles(ctx, argString(arguments, "query"), argLimit(arguments))
			return driveFilesJSON(files), err
		}
		client, err := h.clients.microsoft(token)
		if err != nil {
			return nil, err
		}
		if fileID := argString(arguments, "file_id"); fileID != "" {
			if argBool(arguments, "download") {
				content, err := client.ReadFile(ctx, fileID)
				return driveContentJSON(content), err
			}
			file, err := client.GetFile(ctx, fileID)
			return driveFileJSON(file), err
		}
		files, err := client.ListFiles(ctx, argString(arguments, "folder_id"), argLimit(arguments))
		return driveFilesJSON(files), err
	case "docs_read":
		client, err := h.clients.feishu(token)
		if err != nil {
			return nil, err
		}
		docs, err := client.ListDocs(ctx, argString(arguments, "folder_token"), argLimit(arguments))
		if err != nil {
			return nil, err
		}
		out := make([]gin.H, 0, len(docs))
		for _, doc := range docs {
			out = append(out, gin.H{"token": doc.Token, "name": doc.Name, "type": doc.Type, "url": doc.URL, "modified_at": doc.ModifiedAt})
		}
		return out, nil
	}
	return nil, fmt.Errorf("connected tools: unknown tool %q", tool.Name)
}

// executeGit runs one git tool against the shared git client surface.
func executeGit(ctx context.Context, client oauthconnections.GitClient, name string, arguments map[string]any) (any, error) {
	switch name {
	case "git_search":
		if argString(arguments, "target") == "code" {
			hits, err := client.SearchCode(ctx, argString(arguments, "query"), argLimit(arguments))
			if err != nil {
				return nil, err
			}
			out := make([]gin.H, 0, len(hits))
			for _, hit := range hits {
				out = append(out, gin.H{"repository": hit.Repository, "path": hit.Path, "ref": hit.Ref, "snippet": hit.Snippet, "url": hit.URL})
			}
			return out, nil
		}
		repos, err := client.SearchRepositories(ctx, argString(arguments, "query"), argLimit(arguments))
		if err != nil {
			return nil, err
		}
		out := make([]gin.H, 0, len(repos))
		for _, repo := range repos {
			out = append(out, gin.H{
				"id": repo.ID, "owner": repo.Owner, "name": repo.Name, "full_name": repo.FullName,
				"description": repo.Description, "url": repo.URL,
				"default_branch": repo.DefaultBranch, "private": repo.Private,
			})
		}
		return out, nil
	case "git_read":
		file, err := client.ReadFile(ctx, argString(arguments, "owner"), argString(arguments, "repo"),
			argString(arguments, "path"), argString(arguments, "ref"))
		if err != nil {
			return nil, err
		}
		return gin.H{"path": file.Path, "ref": file.Ref, "sha": file.SHA, "url": file.URL,
			"content": boundedContent(file.Content)}, nil
	case "git_commit":
		result, err := client.CommitFile(ctx, oauthconnections.CommitFileRequest{
			Owner: argString(arguments, "owner"), Repo: argString(arguments, "repo"),
			Path: argString(arguments, "path"), Branch: argString(arguments, "branch"),
			Message: argString(arguments, "message"), Content: []byte(argRaw(arguments, "content")),
			Update: argBool(arguments, "update"), ExistingSHA: argString(arguments, "existing_sha"),
		})
		if err != nil {
			return nil, err
		}
		return gin.H{"id": result.ID, "path": result.Path, "branch": result.Branch, "url": result.URL}, nil
	case "git_pr":
		result, err := client.CreatePullRequest(ctx, oauthconnections.PullRequestRequest{
			Owner: argString(arguments, "owner"), Repo: argString(arguments, "repo"),
			Title: argString(arguments, "title"), Body: argRaw(arguments, "body"),
			Head: argString(arguments, "head"), Base: argString(arguments, "base"),
		})
		if err != nil {
			return nil, err
		}
		return gin.H{"id": result.ID, "number": result.Number, "title": result.Title, "url": result.URL, "state": result.State}, nil
	}
	return nil, fmt.Errorf("connected tools: unknown git tool %q", name)
}

// boundedContent renders file bytes as text capped at the workspace output
// limit so one large file cannot flood the model context.
func boundedContent(content []byte) string {
	if len(content) > externalMaxOutput {
		content = content[:externalMaxOutput]
	}
	return string(content)
}

// eventJSON shapes one calendar event for the workspace.
func eventJSON(event oauthconnections.CalendarEvent) gin.H {
	return gin.H{
		"id": event.ID, "summary": event.Summary, "description": event.Description,
		"location": event.Location, "start": event.Start, "end": event.End,
		"time_zone": event.TimeZone, "url": event.URL, "organizer": event.Organizer,
	}
}

// eventsJSON shapes a calendar event list for the workspace.
func eventsJSON(events []oauthconnections.CalendarEvent) []gin.H {
	out := make([]gin.H, 0, len(events))
	for _, event := range events {
		out = append(out, eventJSON(event))
	}
	return out
}

// driveFileJSON shapes one Drive/OneDrive file entry for the workspace.
func driveFileJSON(file oauthconnections.DriveFile) gin.H {
	return gin.H{
		"id": file.ID, "name": file.Name, "mime_type": file.MimeType, "size": file.Size,
		"modified_at": file.ModifiedAt, "url": file.URL, "is_folder": file.IsFolder,
	}
}

// driveFilesJSON shapes a Drive/OneDrive file list for the workspace.
func driveFilesJSON(files []oauthconnections.DriveFile) []gin.H {
	out := make([]gin.H, 0, len(files))
	for _, file := range files {
		out = append(out, driveFileJSON(file))
	}
	return out
}

// driveContentJSON shapes downloaded file content for the workspace.
func driveContentJSON(content oauthconnections.DriveFileContent) gin.H {
	return gin.H{"file": driveFileJSON(content.File), "content": boundedContent(content.Content)}
}

// connectedToolNames returns the distinct tool names, for tests and docs.
func connectedToolNames() []string {
	var names []string
	for _, tool := range connectedTools {
		if !slices.Contains(names, tool.Name) {
			names = append(names, tool.Name)
		}
	}
	return names
}
