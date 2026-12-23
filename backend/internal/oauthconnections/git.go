package oauthconnections

// Git provider clients (GitHub, GitLab, Gitee) sharing one method set:
// search repositories/code, read a file, commit a file via the API, and
// open a pull/merge request. Tokens come from the vault (LoadGrant with
// git.read/git.write) and are sent only in the Authorization header to the
// pinned provider host. Write methods require the git.write capability;
// enforcing that is the caller's job via LoadGrant.

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// Repository is a search result entry.
type Repository struct {
	ID            string
	Owner         string
	Name          string
	FullName      string
	Description   string
	URL           string
	DefaultBranch string
	Private       bool
}

// CodeHit is one code-search result.
type CodeHit struct {
	Repository string // full name when known
	RepoID     string // provider project id when that is all search returns
	Path       string
	Ref        string
	Snippet    string
	URL        string
}

// FileContent is a decoded repository file.
type FileContent struct {
	Path    string
	Ref     string
	SHA     string // blob sha / last commit id, for later updates
	Content []byte
	URL     string
}

// CommitFileRequest creates or updates one file in a single API commit.
// Set Update (and ExistingSHA where the provider requires it: GitHub and
// Gitee) when the file already exists.
type CommitFileRequest struct {
	Owner       string
	Repo        string
	Path        string
	Branch      string
	Message     string
	Content     []byte
	Update      bool
	ExistingSHA string
}

// CommitResult identifies the created commit where the provider reports it.
type CommitResult struct {
	ID     string
	Path   string
	Branch string
	URL    string
}

// PullRequestRequest opens a PR/MR from Head into Base.
type PullRequestRequest struct {
	Owner string
	Repo  string
	Title string
	Body  string
	Head  string // source branch
	Base  string // target branch
}

// PullRequest is the created PR/MR.
type PullRequest struct {
	ID     string
	Number int
	Title  string
	URL    string
	State  string
}

// GitClient is the shared method set of the three git clients.
type GitClient interface {
	SearchRepositories(ctx context.Context, query string, limit int) ([]Repository, error)
	SearchCode(ctx context.Context, query string, limit int) ([]CodeHit, error)
	ReadFile(ctx context.Context, owner, repo, path, ref string) (FileContent, error)
	CommitFile(ctx context.Context, req CommitFileRequest) (CommitResult, error)
	CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error)
}

func validateOwnerRepo(owner, repo string, allowNestedOwner bool) error {
	if !validSegment(repo) {
		return errors.New("oauthconnections: invalid repository name")
	}
	if allowNestedOwner {
		for _, seg := range strings.Split(owner, "/") {
			if !validSegment(seg) {
				return errors.New("oauthconnections: invalid repository owner")
			}
		}
		return nil
	}
	if !validSegment(owner) {
		return errors.New("oauthconnections: invalid repository owner")
	}
	return nil
}

func validateCommit(req CommitFileRequest, allowNestedOwner bool) error {
	if err := validateOwnerRepo(req.Owner, req.Repo, allowNestedOwner); err != nil {
		return err
	}
	if !validRepoPath(req.Path) {
		return errors.New("oauthconnections: invalid file path")
	}
	if req.Branch != "" && !validRepoPath(req.Branch) {
		return errors.New("oauthconnections: invalid branch")
	}
	if err := boundedText(req.Message, 2000, "commit message"); err != nil {
		return err
	}
	if len(req.Content) > maxCommitContentSize {
		return errors.New("oauthconnections: file content exceeds 1MiB commit limit")
	}
	return nil
}

func validatePR(req PullRequestRequest, allowNestedOwner bool) error {
	if err := validateOwnerRepo(req.Owner, req.Repo, allowNestedOwner); err != nil {
		return err
	}
	if err := boundedText(req.Title, 500, "pull request title"); err != nil {
		return err
	}
	if len(req.Body) > 20000 {
		return errors.New("oauthconnections: pull request body too large")
	}
	if !validRepoPath(req.Head) || !validRepoPath(req.Base) {
		return errors.New("oauthconnections: invalid head/base branch")
	}
	return nil
}

func decodeBase64Content(s string) ([]byte, error) {
	s = strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(s)
	return base64.StdEncoding.DecodeString(s)
}

// ---------------------------------------------------------------- GitHub

// GitHubClient talks to api.github.com with a user OAuth token or a
// GitHub App installation token.
type GitHubClient struct {
	core  httpCore
	token string
	base  string
}

func NewGitHubClient(token string, opts ...ClientOption) (*GitHubClient, error) {
	if err := requireToken(token); err != nil {
		return nil, err
	}
	return &GitHubClient{core: newCore("github", opts), token: token, base: "https://api.github.com"}, nil
}

func (c *GitHubClient) headers() map[string]string {
	return map[string]string{
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	}
}

func (c *GitHubClient) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	raw, err := joinURL(c.base, path)
	if err != nil {
		return err
	}
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	return c.core.doJSON(ctx, method, raw, "Bearer "+c.token, c.headers(), body, out)
}

type ghRepo struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	HTMLURL       string `json:"html_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
}

func (c *GitHubClient) SearchRepositories(ctx context.Context, query string, limit int) ([]Repository, error) {
	if err := boundedText(query, 500, "search query"); err != nil {
		return nil, err
	}
	var resp struct {
		Items []ghRepo `json:"items"`
	}
	q := url.Values{"q": {query}, "per_page": {strconv.Itoa(clampLimit(limit, 30, 100))}}
	if err := c.call(ctx, "GET", "search/repositories", q, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]Repository, 0, len(resp.Items))
	for _, r := range resp.Items {
		out = append(out, Repository{ID: strconv.FormatInt(r.ID, 10), Owner: r.Owner.Login,
			Name: r.Name, FullName: r.FullName, Description: r.Description, URL: r.HTMLURL,
			DefaultBranch: r.DefaultBranch, Private: r.Private})
	}
	return out, nil
}

func (c *GitHubClient) SearchCode(ctx context.Context, query string, limit int) ([]CodeHit, error) {
	if err := boundedText(query, 500, "search query"); err != nil {
		return nil, err
	}
	var resp struct {
		Items []struct {
			Name       string `json:"name"`
			Path       string `json:"path"`
			HTMLURL    string `json:"html_url"`
			Repository struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
			TextMatches []struct {
				Fragment string `json:"fragment"`
			} `json:"text_matches"`
		} `json:"items"`
	}
	q := url.Values{"q": {query}, "per_page": {strconv.Itoa(clampLimit(limit, 30, 100))}}
	if err := c.call(ctx, "GET", "search/code", q, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]CodeHit, 0, len(resp.Items))
	for _, it := range resp.Items {
		hit := CodeHit{Repository: it.Repository.FullName, Path: it.Path, URL: it.HTMLURL}
		if len(it.TextMatches) > 0 {
			hit.Snippet = it.TextMatches[0].Fragment
		}
		out = append(out, hit)
	}
	return out, nil
}

func (c *GitHubClient) ReadFile(ctx context.Context, owner, repo, path, ref string) (FileContent, error) {
	if err := validateOwnerRepo(owner, repo, false); err != nil {
		return FileContent{}, err
	}
	if !validRepoPath(path) {
		return FileContent{}, errors.New("oauthconnections: invalid file path")
	}
	var resp struct {
		Path     string `json:"path"`
		SHA      string `json:"sha"`
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
		HTMLURL  string `json:"html_url"`
		Type     string `json:"type"`
	}
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	p := "repos/" + owner + "/" + repo + "/contents/" + escapeRepoPath(path)
	if err := c.call(ctx, "GET", p, q, nil, &resp); err != nil {
		return FileContent{}, err
	}
	if resp.Type != "" && resp.Type != "file" {
		return FileContent{}, errors.New("oauthconnections: path is not a file")
	}
	if resp.Encoding != "base64" {
		return FileContent{}, errors.New("oauthconnections: unsupported file encoding (file may exceed API size limit)")
	}
	content, err := decodeBase64Content(resp.Content)
	if err != nil {
		return FileContent{}, errors.New("oauthconnections: decode file content")
	}
	return FileContent{Path: resp.Path, Ref: ref, SHA: resp.SHA, Content: content, URL: resp.HTMLURL}, nil
}

func (c *GitHubClient) CommitFile(ctx context.Context, req CommitFileRequest) (CommitResult, error) {
	if err := validateCommit(req, false); err != nil {
		return CommitResult{}, err
	}
	if req.Update && req.ExistingSHA == "" {
		return CommitResult{}, errors.New("oauthconnections: ExistingSHA required to update a GitHub file")
	}
	body := map[string]any{
		"message": req.Message,
		"content": base64.StdEncoding.EncodeToString(req.Content),
	}
	if req.Branch != "" {
		body["branch"] = req.Branch
	}
	if req.ExistingSHA != "" {
		body["sha"] = req.ExistingSHA
	}
	var resp struct {
		Commit struct {
			SHA     string `json:"sha"`
			HTMLURL string `json:"html_url"`
		} `json:"commit"`
	}
	p := "repos/" + req.Owner + "/" + req.Repo + "/contents/" + escapeRepoPath(req.Path)
	if err := c.call(ctx, "PUT", p, nil, body, &resp); err != nil {
		return CommitResult{}, err
	}
	return CommitResult{ID: resp.Commit.SHA, Path: req.Path, Branch: req.Branch, URL: resp.Commit.HTMLURL}, nil
}

func (c *GitHubClient) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	if err := validatePR(req, false); err != nil {
		return PullRequest{}, err
	}
	var resp struct {
		ID      int64  `json:"id"`
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		State   string `json:"state"`
	}
	body := map[string]any{"title": req.Title, "body": req.Body, "head": req.Head, "base": req.Base}
	p := "repos/" + req.Owner + "/" + req.Repo + "/pulls"
	if err := c.call(ctx, "POST", p, nil, body, &resp); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{ID: strconv.FormatInt(resp.ID, 10), Number: resp.Number,
		Title: resp.Title, URL: resp.HTMLURL, State: resp.State}, nil
}

// ---------------------------------------------------------------- GitLab

// GitLabClient talks to gitlab.com/api/v4 with a user OAuth token. Owner
// may be a nested group path ("group/subgroup").
type GitLabClient struct {
	core  httpCore
	token string
	base  string
}

func NewGitLabClient(token string, opts ...ClientOption) (*GitLabClient, error) {
	if err := requireToken(token); err != nil {
		return nil, err
	}
	return &GitLabClient{core: newCore("gitlab", opts), token: token, base: "https://gitlab.com/api/v4"}, nil
}

func (c *GitLabClient) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	raw, err := joinURL(c.base, path)
	if err != nil {
		return err
	}
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	return c.core.doJSON(ctx, method, raw, "Bearer "+c.token, nil, body, out)
}

func gitlabProject(owner, repo string) string {
	return url.PathEscape(owner + "/" + repo)
}

func (c *GitLabClient) SearchRepositories(ctx context.Context, query string, limit int) ([]Repository, error) {
	if err := boundedText(query, 500, "search query"); err != nil {
		return nil, err
	}
	var resp []struct {
		ID            int64  `json:"id"`
		Name          string `json:"name"`
		Path          string `json:"path"`
		PathWithNS    string `json:"path_with_namespace"`
		Description   string `json:"description"`
		WebURL        string `json:"web_url"`
		DefaultBranch string `json:"default_branch"`
		Visibility    string `json:"visibility"`
		Namespace     struct {
			Path string `json:"path"`
		} `json:"namespace"`
	}
	q := url.Values{"search": {query}, "per_page": {strconv.Itoa(clampLimit(limit, 30, 100))}}
	if err := c.call(ctx, "GET", "projects", q, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]Repository, 0, len(resp))
	for _, r := range resp {
		out = append(out, Repository{ID: strconv.FormatInt(r.ID, 10), Owner: r.Namespace.Path,
			Name: r.Path, FullName: r.PathWithNS, Description: r.Description, URL: r.WebURL,
			DefaultBranch: r.DefaultBranch, Private: r.Visibility != "public"})
	}
	return out, nil
}

func (c *GitLabClient) SearchCode(ctx context.Context, query string, limit int) ([]CodeHit, error) {
	if err := boundedText(query, 500, "search query"); err != nil {
		return nil, err
	}
	var resp []struct {
		Path      string `json:"path"`
		Ref       string `json:"ref"`
		ProjectID int64  `json:"project_id"`
		Data      string `json:"data"`
	}
	q := url.Values{"scope": {"blobs"}, "search": {query},
		"per_page": {strconv.Itoa(clampLimit(limit, 30, 100))}}
	if err := c.call(ctx, "GET", "search", q, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]CodeHit, 0, len(resp))
	for _, it := range resp {
		out = append(out, CodeHit{RepoID: strconv.FormatInt(it.ProjectID, 10),
			Path: it.Path, Ref: it.Ref, Snippet: it.Data})
	}
	return out, nil
}

func (c *GitLabClient) ReadFile(ctx context.Context, owner, repo, path, ref string) (FileContent, error) {
	if err := validateOwnerRepo(owner, repo, true); err != nil {
		return FileContent{}, err
	}
	if !validRepoPath(path) {
		return FileContent{}, errors.New("oauthconnections: invalid file path")
	}
	if ref == "" {
		return FileContent{}, errors.New("oauthconnections: ref (branch) is required for GitLab file reads")
	}
	var resp struct {
		FilePath   string `json:"file_path"`
		Ref        string `json:"ref"`
		Content    string `json:"content"`
		Encoding   string `json:"encoding"`
		LastCommit string `json:"last_commit_id"`
		BlobID     string `json:"blob_id"`
	}
	q := url.Values{"ref": {ref}}
	p := "projects/" + gitlabProject(owner, repo) + "/repository/files/" + url.PathEscape(path)
	if err := c.call(ctx, "GET", p, q, nil, &resp); err != nil {
		return FileContent{}, err
	}
	var content []byte
	switch resp.Encoding {
	case "base64":
		decoded, err := decodeBase64Content(resp.Content)
		if err != nil {
			return FileContent{}, errors.New("oauthconnections: decode file content")
		}
		content = decoded
	case "text", "":
		content = []byte(resp.Content)
	default:
		return FileContent{}, errors.New("oauthconnections: unsupported file encoding")
	}
	sha := resp.BlobID
	if sha == "" {
		sha = resp.LastCommit
	}
	return FileContent{Path: resp.FilePath, Ref: resp.Ref, SHA: sha, Content: content}, nil
}

func (c *GitLabClient) CommitFile(ctx context.Context, req CommitFileRequest) (CommitResult, error) {
	if err := validateCommit(req, true); err != nil {
		return CommitResult{}, err
	}
	if req.Branch == "" {
		return CommitResult{}, errors.New("oauthconnections: branch is required for GitLab commits")
	}
	method := "POST"
	if req.Update {
		method = "PUT"
	}
	body := map[string]any{
		"branch":         req.Branch,
		"content":        base64.StdEncoding.EncodeToString(req.Content),
		"encoding":       "base64",
		"commit_message": req.Message,
	}
	var resp struct {
		FilePath string `json:"file_path"`
		Branch   string `json:"branch"`
	}
	p := "projects/" + gitlabProject(req.Owner, req.Repo) + "/repository/files/" + url.PathEscape(req.Path)
	if err := c.call(ctx, method, p, nil, body, &resp); err != nil {
		return CommitResult{}, err
	}
	return CommitResult{Path: resp.FilePath, Branch: resp.Branch}, nil
}

func (c *GitLabClient) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	if err := validatePR(req, true); err != nil {
		return PullRequest{}, err
	}
	var resp struct {
		ID     int64  `json:"id"`
		IID    int    `json:"iid"`
		Title  string `json:"title"`
		WebURL string `json:"web_url"`
		State  string `json:"state"`
	}
	body := map[string]any{
		"source_branch": req.Head, "target_branch": req.Base,
		"title": req.Title, "description": req.Body,
	}
	p := "projects/" + gitlabProject(req.Owner, req.Repo) + "/merge_requests"
	if err := c.call(ctx, "POST", p, nil, body, &resp); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{ID: strconv.FormatInt(resp.ID, 10), Number: resp.IID,
		Title: resp.Title, URL: resp.WebURL, State: resp.State}, nil
}

// ----------------------------------------------------------------- Gitee

// GiteeClient talks to gitee.com/api/v5. The token goes in the
// Authorization header, never in the query string (URLs end up in logs).
type GiteeClient struct {
	core  httpCore
	token string
	base  string
}

func NewGiteeClient(token string, opts ...ClientOption) (*GiteeClient, error) {
	if err := requireToken(token); err != nil {
		return nil, err
	}
	return &GiteeClient{core: newCore("gitee", opts), token: token, base: "https://gitee.com/api/v5"}, nil
}

func (c *GiteeClient) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	raw, err := joinURL(c.base, path)
	if err != nil {
		return err
	}
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	return c.core.doJSON(ctx, method, raw, "token "+c.token, nil, body, out)
}

type giteeRepo struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	HTMLURL       string `json:"html_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	Owner         struct {
		Login string `json:"login"`
		Path  string `json:"path"`
	} `json:"owner"`
}

func (c *GiteeClient) SearchRepositories(ctx context.Context, query string, limit int) ([]Repository, error) {
	if err := boundedText(query, 500, "search query"); err != nil {
		return nil, err
	}
	var resp []giteeRepo
	q := url.Values{"q": {query}, "per_page": {strconv.Itoa(clampLimit(limit, 30, 100))}}
	if err := c.call(ctx, "GET", "search/repositories", q, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]Repository, 0, len(resp))
	for _, r := range resp {
		owner := r.Owner.Path
		if owner == "" {
			owner = r.Owner.Login
		}
		name := r.Path
		if name == "" {
			name = r.Name
		}
		out = append(out, Repository{ID: strconv.FormatInt(r.ID, 10), Owner: owner, Name: name,
			FullName: r.FullName, Description: r.Description, URL: r.HTMLURL,
			DefaultBranch: r.DefaultBranch, Private: r.Private})
	}
	return out, nil
}

func (c *GiteeClient) SearchCode(ctx context.Context, query string, limit int) ([]CodeHit, error) {
	if err := boundedText(query, 500, "search query"); err != nil {
		return nil, err
	}
	// Gitee's code search has returned both a bare array and an
	// {items:[...]} envelope across versions; accept either.
	type hit struct {
		Path       string `json:"path"`
		Name       string `json:"name"`
		HTMLURL    string `json:"html_url"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
	}
	q := url.Values{"q": {query}, "per_page": {strconv.Itoa(clampLimit(limit, 30, 100))}}
	raw, err := joinURL(c.base, "search/code")
	if err != nil {
		return nil, err
	}
	data, err := c.core.do(ctx, "GET", raw+"?"+q.Encode(), "token "+c.token, nil, nil)
	if err != nil {
		return nil, err
	}
	var hits []hit
	if err := jsonUnmarshal(data, &hits); err != nil {
		var envelope struct {
			Items []hit `json:"items"`
		}
		if err := jsonUnmarshal(data, &envelope); err != nil {
			return nil, errors.New("oauthconnections: decode gitee response")
		}
		hits = envelope.Items
	}
	out := make([]CodeHit, 0, len(hits))
	for _, h := range hits {
		p := h.Path
		if p == "" {
			p = h.Name
		}
		out = append(out, CodeHit{Repository: h.Repository.FullName, Path: p, URL: h.HTMLURL})
	}
	return out, nil
}

func (c *GiteeClient) ReadFile(ctx context.Context, owner, repo, path, ref string) (FileContent, error) {
	if err := validateOwnerRepo(owner, repo, false); err != nil {
		return FileContent{}, err
	}
	if !validRepoPath(path) {
		return FileContent{}, errors.New("oauthconnections: invalid file path")
	}
	var resp struct {
		Path     string `json:"path"`
		SHA      string `json:"sha"`
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
		HTMLURL  string `json:"html_url"`
		Type     string `json:"type"`
	}
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	p := "repos/" + owner + "/" + repo + "/contents/" + escapeRepoPath(path)
	if err := c.call(ctx, "GET", p, q, nil, &resp); err != nil {
		return FileContent{}, err
	}
	if resp.Type != "" && resp.Type != "file" {
		return FileContent{}, errors.New("oauthconnections: path is not a file")
	}
	content, err := decodeBase64Content(resp.Content)
	if err != nil {
		return FileContent{}, errors.New("oauthconnections: decode file content")
	}
	return FileContent{Path: resp.Path, Ref: ref, SHA: resp.SHA, Content: content, URL: resp.HTMLURL}, nil
}

func (c *GiteeClient) CommitFile(ctx context.Context, req CommitFileRequest) (CommitResult, error) {
	if err := validateCommit(req, false); err != nil {
		return CommitResult{}, err
	}
	method := "POST"
	body := map[string]any{
		"message": req.Message,
		"content": base64.StdEncoding.EncodeToString(req.Content),
	}
	if req.Branch != "" {
		body["branch"] = req.Branch
	}
	if req.Update {
		if req.ExistingSHA == "" {
			return CommitResult{}, errors.New("oauthconnections: ExistingSHA required to update a Gitee file")
		}
		method = "PUT"
		body["sha"] = req.ExistingSHA
	}
	var resp struct {
		Commit struct {
			SHA     string `json:"sha"`
			HTMLURL string `json:"html_url"`
		} `json:"commit"`
	}
	p := "repos/" + req.Owner + "/" + req.Repo + "/contents/" + escapeRepoPath(req.Path)
	if err := c.call(ctx, method, p, nil, body, &resp); err != nil {
		return CommitResult{}, err
	}
	return CommitResult{ID: resp.Commit.SHA, Path: req.Path, Branch: req.Branch, URL: resp.Commit.HTMLURL}, nil
}

func (c *GiteeClient) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	if err := validatePR(req, false); err != nil {
		return PullRequest{}, err
	}
	var resp struct {
		ID      int64  `json:"id"`
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		State   string `json:"state"`
	}
	body := map[string]any{"title": req.Title, "body": req.Body, "head": req.Head, "base": req.Base}
	p := "repos/" + req.Owner + "/" + req.Repo + "/pulls"
	if err := c.call(ctx, "POST", p, nil, body, &resp); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{ID: strconv.FormatInt(resp.ID, 10), Number: resp.Number,
		Title: resp.Title, URL: resp.HTMLURL, State: resp.State}, nil
}
