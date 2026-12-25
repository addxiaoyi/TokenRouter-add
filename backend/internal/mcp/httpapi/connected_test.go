package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/identity/httpapi/authctx"
	"github.com/TokenFlux/TokenRouter/internal/oauthconnections"
)

// connected_test.go verifies workspace connected-tool discovery filtering
// and call admission: flags, consent, write confirmation previews, audited
// execution, and unknown-tool rejection, all against fake grants/clients.
// It also pins the Google data isolation rule: Google Calendar and Drive
// never appear in the MCP catalog and calls naming them are rejected,
// because an MCP client may forward tool results to a model.

// fakeConnectedSource is an in-memory ConnectedGrantSource.
type fakeConnectedSource struct {
	flags     oauthconnections.Flags // flags returned to handlers
	consented map[string]bool        // "provider:capability" consent
	loads     int                    // grant loads performed
	audits    []string               // audit actions recorded
}

// ConnectedFlags returns the configured flags.
func (f *fakeConnectedSource) ConnectedFlags(context.Context) (oauthconnections.Flags, error) {
	return f.flags, nil
}

// ConnectedHasCapability reports configured consent.
func (f *fakeConnectedSource) ConnectedHasCapability(_ context.Context, _ int64, provider, capability string) (bool, error) {
	return f.consented[provider+":"+capability], nil
}

// ConnectedLoadGrant counts loads and returns a fixed grant.
func (f *fakeConnectedSource) ConnectedLoadGrant(context.Context, int64, string, string) (oauthconnections.Grant, error) {
	f.loads++
	return oauthconnections.Grant{AccessToken: "token"}, nil
}

// ConnectedAudit records the action.
func (f *fakeConnectedSource) ConnectedAudit(_ context.Context, _ int64, _, action, _ string) error {
	f.audits = append(f.audits, action)
	return nil
}

// fakeConnectedGit records git tool execution.
type fakeConnectedGit struct {
	commits int // CommitFile calls
	reads   int // ReadFile calls
}

// SearchRepositories returns one fixed repository.
func (f *fakeConnectedGit) SearchRepositories(context.Context, string, int) ([]oauthconnections.Repository, error) {
	return []oauthconnections.Repository{{FullName: "octo/repo"}}, nil
}

// SearchCode returns no hits.
func (f *fakeConnectedGit) SearchCode(context.Context, string, int) ([]oauthconnections.CodeHit, error) {
	return nil, nil
}

// ReadFile returns fixed content and counts the read.
func (f *fakeConnectedGit) ReadFile(context.Context, string, string, string, string) (oauthconnections.FileContent, error) {
	f.reads++
	return oauthconnections.FileContent{Path: "README.md", Content: []byte("hello")}, nil
}

// CommitFile counts the write and returns a fixed commit.
func (f *fakeConnectedGit) CommitFile(context.Context, oauthconnections.CommitFileRequest) (oauthconnections.CommitResult, error) {
	f.commits++
	return oauthconnections.CommitResult{ID: "abc", Branch: "main"}, nil
}

// CreatePullRequest returns a fixed pull request.
func (f *fakeConnectedGit) CreatePullRequest(context.Context, oauthconnections.PullRequestRequest) (oauthconnections.PullRequest, error) {
	return oauthconnections.PullRequest{Number: 1, State: "open"}, nil
}

// connectedTestRouter mounts connected routes over fakes for user 7.
func connectedTestRouter(source *fakeConnectedSource, git *fakeConnectedGit) *gin.Engine {
	gin.SetMode(gin.TestMode)
	handler := &connectedHandler{source: source, clients: connectedClients{
		git: func(string, string) (oauthconnections.GitClient, error) { return git, nil },
	}}
	router := gin.New()
	group := router.Group("/api/v1")
	group.Use(func(c *gin.Context) {
		c.Set(authctx.ContextKeyUser, authctx.AuthSubject{UserID: 7})
		c.Next()
	})
	routes := group.Group("/user/chat/mcp/connected")
	routes.POST("/tools", handler.tools)
	routes.POST("/call", handler.call)
	return router
}

// connectedPost sends one JSON POST and returns the recorder.
func connectedPost(router *gin.Engine, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)
	return recorder
}

// allConnectedFlags enables every catalog capability.
func allConnectedFlags() oauthconnections.Flags {
	flags := oauthconnections.Flags{Enabled: true, Capability: map[string]bool{}}
	for _, capability := range oauthconnections.Catalog {
		flags.Capability[capability.Provider+":"+capability.Key] = true
	}
	return flags
}

// TestConnectedToolsFiltering checks discovery lists only flag-allowed,
// consented pairings and covers every required tool name.
func TestConnectedToolsFiltering(t *testing.T) {
	require.ElementsMatch(t,
		[]string{"git_search", "git_read", "git_commit", "git_pr", "calendar_read", "files_read", "docs_read"},
		connectedToolNames())
	source := &fakeConnectedSource{
		flags: allConnectedFlags(),
		consented: map[string]bool{
			"github:git.read": true, "github:git.write": true, "feishu:docs.read": true,
			"google:calendar.read": true, "google:drive.read": true,
			"microsoft:calendar.read": true, "microsoft:files.read": true,
		},
	}
	source.flags.Capability["feishu:docs.read"] = false
	router := connectedTestRouter(source, &fakeConnectedGit{})
	recorder := connectedPost(router, "/api/v1/user/chat/mcp/connected/tools", `{}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var payload struct {
		Data []struct {
			Name     string `json:"name"`
			Provider string `json:"provider"`
			Write    bool   `json:"write"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.Len(t, payload.Data, 6, "github read/write plus microsoft calendar/files; feishu flag-disabled")
	for _, tool := range payload.Data {
		require.NotEqual(t, "google", tool.Provider, "Google data must not reach MCP clients")
	}
}

// TestConnectedCallConfirmation checks an unconfirmed write returns a
// preview without loading the grant or executing, and a confirmed write
// executes once and audits the mutation.
func TestConnectedCallConfirmation(t *testing.T) {
	source := &fakeConnectedSource{
		flags:     allConnectedFlags(),
		consented: map[string]bool{"github:git.write": true, "github:git.read": true},
	}
	git := &fakeConnectedGit{}
	router := connectedTestRouter(source, git)
	body := `{"name":"git_commit","provider":"github","arguments":{"owner":"octo","repo":"repo","path":"a.txt","branch":"main","message":"add","content":"hi"}}`
	recorder := connectedPost(router, "/api/v1/user/chat/mcp/connected/call", body)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), "confirmation_required")
	require.Contains(t, recorder.Body.String(), "a.txt")
	require.Zero(t, git.commits, "unconfirmed write must not execute")
	require.Zero(t, source.loads, "unconfirmed write must not decrypt the grant")

	confirmed := strings.Replace(body, `"arguments"`, `"confirm":true,"arguments"`, 1)
	recorder = connectedPost(router, "/api/v1/user/chat/mcp/connected/call", confirmed)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, 1, git.commits)
	require.Equal(t, 1, source.loads)
	require.Contains(t, source.audits, "mcp_write")

	// Reads execute without confirmation.
	recorder = connectedPost(router, "/api/v1/user/chat/mcp/connected/call",
		`{"name":"git_read","provider":"github","arguments":{"owner":"octo","repo":"repo","path":"README.md"}}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), "hello")
	require.Equal(t, 1, git.reads)
}

// TestConnectedCallAdmission checks unknown tools, disabled flags, and
// missing consent are rejected before any grant load.
func TestConnectedCallAdmission(t *testing.T) {
	source := &fakeConnectedSource{flags: allConnectedFlags(), consented: map[string]bool{}}
	git := &fakeConnectedGit{}
	router := connectedTestRouter(source, git)

	recorder := connectedPost(router, "/api/v1/user/chat/mcp/connected/call",
		`{"name":"git_read","provider":"feishu","arguments":{}}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	// Google calendar/files are not MCP tools at all, even fully consented:
	// the pairing does not resolve, so no grant is loaded.
	source.consented["google:calendar.read"] = true
	source.consented["google:drive.read"] = true
	for _, name := range []string{"calendar_read", "files_read"} {
		recorder = connectedPost(router, "/api/v1/user/chat/mcp/connected/call",
			`{"name":"`+name+`","provider":"google","arguments":{}}`)
		require.Equal(t, http.StatusBadRequest, recorder.Code, name+" via google must be rejected")
	}
	require.Zero(t, source.loads)

	recorder = connectedPost(router, "/api/v1/user/chat/mcp/connected/call",
		`{"name":"git_read","provider":"github","arguments":{}}`)
	require.Equal(t, http.StatusForbidden, recorder.Code, "not consented")

	source.consented["github:git.read"] = true
	source.flags.Capability["github:git.read"] = false
	recorder = connectedPost(router, "/api/v1/user/chat/mcp/connected/call",
		`{"name":"git_read","provider":"github","arguments":{}}`)
	require.Equal(t, http.StatusForbidden, recorder.Code, "flag disabled")
	require.Zero(t, source.loads)
	require.Zero(t, git.reads)
}
