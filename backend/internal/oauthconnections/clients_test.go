package oauthconnections

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testToken = "tok-secret-value"

type recorded struct {
	method, path, query, auth string
	body                      []byte
}

func recorder(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *[]recorded) {
	t.Helper()
	var got []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, recorded{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Authorization"), body})
		if h, ok := routes[r.Method+" "+r.URL.EscapedPath()]; ok {
			h(w, r)
			return
		}
		if h, ok := routes[r.URL.EscapedPath()]; ok {
			h(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"no route"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func jsonReply(payload string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}
}

func TestGitHubClient(t *testing.T) {
	srv, got := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"GET /search/repositories": jsonReply(`{"items":[{"id":1,"name":"r","full_name":"o/r","html_url":"https://github.com/o/r","default_branch":"main","owner":{"login":"o"}}]}`),
		"GET /search/code":         jsonReply(`{"items":[{"path":"a.go","html_url":"u","repository":{"full_name":"o/r"},"text_matches":[{"fragment":"func main"}]}]}`),
		"GET /repos/o/r/contents/dir/f.txt": jsonReply(
			`{"path":"dir/f.txt","sha":"abc","type":"file","encoding":"base64","content":"` +
				base64.StdEncoding.EncodeToString([]byte("hello")) + `"}`),
		"PUT /repos/o/r/contents/dir/f.txt": jsonReply(`{"commit":{"sha":"c1","html_url":"u"}}`),
		"POST /repos/o/r/pulls":             jsonReply(`{"id":9,"number":3,"title":"T","html_url":"u","state":"open"}`),
	})
	c, err := NewGitHubClient(testToken)
	if err != nil {
		t.Fatal(err)
	}
	if c.base != "https://api.github.com" {
		t.Fatalf("base not pinned: %s", c.base)
	}
	c.base = srv.URL
	ctx := context.Background()
	repos, err := c.SearchRepositories(ctx, "r", 10)
	if err != nil || len(repos) != 1 || repos[0].FullName != "o/r" {
		t.Fatalf("search repos: %v %+v", err, repos)
	}
	hits, err := c.SearchCode(ctx, "main", 10)
	if err != nil || len(hits) != 1 || hits[0].Snippet != "func main" {
		t.Fatalf("search code: %v %+v", err, hits)
	}
	f, err := c.ReadFile(ctx, "o", "r", "dir/f.txt", "main")
	if err != nil || string(f.Content) != "hello" || f.SHA != "abc" {
		t.Fatalf("read: %v %+v", err, f)
	}
	res, err := c.CommitFile(ctx, CommitFileRequest{Owner: "o", Repo: "r", Path: "dir/f.txt",
		Branch: "feat", Message: "m", Content: []byte("x"), Update: true, ExistingSHA: "abc"})
	if err != nil || res.ID != "c1" {
		t.Fatalf("commit: %v %+v", err, res)
	}
	pr, err := c.CreatePullRequest(ctx, PullRequestRequest{Owner: "o", Repo: "r",
		Title: "T", Head: "feat", Base: "main"})
	if err != nil || pr.Number != 3 {
		t.Fatalf("pr: %v %+v", err, pr)
	}
	for _, r := range *got {
		if r.auth != "Bearer "+testToken {
			t.Fatalf("auth header: %q", r.auth)
		}
		if strings.Contains(r.query, testToken) {
			t.Fatal("token leaked into query")
		}
	}
	// Update without SHA and path traversal fail before any request.
	if _, err := c.CommitFile(ctx, CommitFileRequest{Owner: "o", Repo: "r", Path: "f",
		Message: "m", Update: true}); err == nil {
		t.Fatal("update without sha must fail")
	}
	if _, err := c.ReadFile(ctx, "o", "r", "../secret", ""); err == nil {
		t.Fatal("traversal must fail")
	}
}

func TestGitLabClient(t *testing.T) {
	srv, got := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"GET /projects": jsonReply(`[{"id":2,"path":"r","path_with_namespace":"g/sub/r","web_url":"u","default_branch":"main","visibility":"private","namespace":{"path":"g"}}]`),
		"GET /search":   jsonReply(`[{"path":"a.go","ref":"main","project_id":2,"data":"func main"}]`),
		"GET /projects/g%2Fsub%2Fr/repository/files/dir%2Ff.txt": jsonReply(
			`{"file_path":"dir/f.txt","ref":"main","encoding":"base64","blob_id":"b1","content":"` +
				base64.StdEncoding.EncodeToString([]byte("hi")) + `"}`),
		"PUT /projects/g%2Fsub%2Fr/repository/files/dir%2Ff.txt": jsonReply(`{"file_path":"dir/f.txt","branch":"feat"}`),
		"POST /projects/g%2Fsub%2Fr/merge_requests":              jsonReply(`{"id":5,"iid":7,"title":"T","web_url":"u","state":"opened"}`),
	})
	c, _ := NewGitLabClient(testToken)
	if c.base != "https://gitlab.com/api/v4" {
		t.Fatalf("base not pinned: %s", c.base)
	}
	c.base = srv.URL
	ctx := context.Background()
	if repos, err := c.SearchRepositories(ctx, "r", 10); err != nil || len(repos) != 1 || !repos[0].Private {
		t.Fatalf("repos: %v %+v", err, repos)
	}
	if hits, err := c.SearchCode(ctx, "main", 10); err != nil || len(hits) != 1 || hits[0].RepoID != "2" {
		t.Fatalf("code: %v %+v", err, hits)
	}
	if f, err := c.ReadFile(ctx, "g/sub", "r", "dir/f.txt", "main"); err != nil || string(f.Content) != "hi" {
		t.Fatalf("read: %v %+v", err, f)
	}
	if _, err := c.CommitFile(ctx, CommitFileRequest{Owner: "g/sub", Repo: "r", Path: "dir/f.txt",
		Branch: "feat", Message: "m", Content: []byte("x"), Update: true}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if pr, err := c.CreatePullRequest(ctx, PullRequestRequest{Owner: "g/sub", Repo: "r",
		Title: "T", Head: "feat", Base: "main"}); err != nil || pr.Number != 7 {
		t.Fatalf("mr: %v %+v", err, pr)
	}
	for _, r := range *got {
		if r.auth != "Bearer "+testToken {
			t.Fatalf("auth: %q", r.auth)
		}
	}
}

func TestGiteeClient(t *testing.T) {
	srv, got := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"GET /search/repositories": jsonReply(`[{"id":3,"path":"r","full_name":"o/r","html_url":"u","owner":{"path":"o"}}]`),
		"GET /search/code":         jsonReply(`{"items":[{"path":"a.go","repository":{"full_name":"o/r"}}]}`),
		"GET /repos/o/r/contents/f.txt": jsonReply(`{"path":"f.txt","sha":"s1","type":"file","content":"` +
			base64.StdEncoding.EncodeToString([]byte("yo")) + `"}`),
		"POST /repos/o/r/contents/new.txt": jsonReply(`{"commit":{"sha":"c9"}}`),
		"POST /repos/o/r/pulls":            jsonReply(`{"id":4,"number":2,"title":"T","state":"open"}`),
	})
	c, _ := NewGiteeClient(testToken)
	if c.base != "https://gitee.com/api/v5" {
		t.Fatalf("base not pinned: %s", c.base)
	}
	c.base = srv.URL
	ctx := context.Background()
	if repos, err := c.SearchRepositories(ctx, "r", 10); err != nil || len(repos) != 1 {
		t.Fatalf("repos: %v %+v", err, repos)
	}
	if hits, err := c.SearchCode(ctx, "main", 10); err != nil || len(hits) != 1 {
		t.Fatalf("code: %v %+v", err, hits)
	}
	if f, err := c.ReadFile(ctx, "o", "r", "f.txt", ""); err != nil || string(f.Content) != "yo" {
		t.Fatalf("read: %v %+v", err, f)
	}
	if res, err := c.CommitFile(ctx, CommitFileRequest{Owner: "o", Repo: "r", Path: "new.txt",
		Message: "m", Content: []byte("x")}); err != nil || res.ID != "c9" {
		t.Fatalf("commit: %v %+v", err, res)
	}
	if pr, err := c.CreatePullRequest(ctx, PullRequestRequest{Owner: "o", Repo: "r",
		Title: "T", Head: "feat", Base: "main"}); err != nil || pr.Number != 2 {
		t.Fatalf("pr: %v %+v", err, pr)
	}
	for _, r := range *got {
		if r.auth != "token "+testToken || strings.Contains(r.query, testToken) {
			t.Fatalf("auth/query leak: %q %q", r.auth, r.query)
		}
	}
}

func TestProviderErrorDoesNotLeakTokenAndBounds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("bad token " + testToken))
	}))
	defer srv.Close()
	c, _ := NewGitHubClient(testToken)
	c.base = srv.URL
	_, err := c.SearchRepositories(context.Background(), "x", 1)
	var perr *ProviderError
	if !errors.As(err, &perr) || perr.Status != 401 || strings.Contains(err.Error(), testToken) {
		t.Fatalf("error leaks or wrong type: %v", err)
	}

	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 5000)))
	}))
	defer big.Close()
	c2, _ := NewGitHubClient(testToken, WithMaxResponseBytes(1024))
	c2.base = big.URL
	if _, err := c2.SearchRepositories(context.Background(), "x", 1); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected too large, got %v", err)
	}

	// Redirects are not followed, so credentials cannot leave the host.
	hitTarget := false
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/target" {
			hitTarget = true
			_, _ = w.Write([]byte(`{"items":[]}`))
			return
		}
		http.Redirect(w, r, "/target", http.StatusFound)
	}))
	defer redir.Close()
	c3, _ := NewGitHubClient(testToken)
	c3.base = redir.URL
	if _, err := c3.SearchRepositories(context.Background(), "x", 1); err == nil || hitTarget {
		t.Fatalf("redirect followed: err=%v hit=%v", err, hitTarget)
	}
	if _, err := NewGitHubClient(""); !errors.Is(err, ErrEmptyToken) {
		t.Fatalf("empty token: %v", err)
	}
}

func TestGoogleClient(t *testing.T) {
	srv, _ := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"GET /calendars/primary/events": jsonReply(`{"items":[{"id":"e1","summary":"S","start":{"dateTime":"2026-12-24T10:00:00Z"},"end":{"dateTime":"2026-12-24T11:00:00Z"}}]}`),
		"GET /calendars/primary/events/e1": jsonReply(
			`{"id":"e1","summary":"S","start":{"date":"2026-12-24"},"end":{"date":"2026-12-25"}}`),
		"GET /files": jsonReply(`{"files":[{"id":"f1","name":"a.txt","mimeType":"text/plain","size":"5"}]}`),
		"GET /files/f1": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("alt") == "media" {
				_, _ = w.Write([]byte("hello"))
				return
			}
			jsonReply(`{"id":"f1","name":"a.txt","mimeType":"text/plain","size":"5"}`)(w, r)
		},
		"GET /files/d1":        jsonReply(`{"id":"d1","name":"Doc","mimeType":"application/vnd.google-apps.document"}`),
		"GET /files/d1/export": jsonReply(`exported text`),
	})
	c, _ := NewGoogleClient(testToken)
	if !strings.HasPrefix(c.calBase, "https://www.googleapis.com/") ||
		!strings.HasPrefix(c.driveBase, "https://www.googleapis.com/") {
		t.Fatalf("bases not pinned: %s %s", c.calBase, c.driveBase)
	}
	c.calBase, c.driveBase = srv.URL, srv.URL
	ctx := context.Background()
	if evs, err := c.ListEvents(ctx, "", time.Now(), time.Now().Add(time.Hour), 10); err != nil ||
		len(evs) != 1 || evs[0].Summary != "S" {
		t.Fatalf("events: %v %+v", err, evs)
	}
	if ev, err := c.GetEvent(ctx, "", "e1"); err != nil || ev.Start != "2026-12-24" {
		t.Fatalf("event: %v %+v", err, ev)
	}
	if files, err := c.ListDriveFiles(ctx, "name contains 'a'", 10); err != nil || len(files) != 1 || files[0].Size != 5 {
		t.Fatalf("files: %v %+v", err, files)
	}
	if dl, err := c.ReadDriveFile(ctx, "f1"); err != nil || string(dl.Content) != "hello" {
		t.Fatalf("download: %v %+v", err, dl)
	}
	if dl, err := c.ReadDriveFile(ctx, "d1"); err != nil || string(dl.Content) != "exported text" {
		t.Fatalf("export: %v %+v", err, dl)
	}
}

func TestMicrosoftClient(t *testing.T) {
	srv, _ := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"GET /me/calendarView": jsonReply(`{"value":[{"id":"e1","subject":"S","start":{"dateTime":"2026-12-24T10:00:00","timeZone":"Asia/Shanghai"},"end":{"dateTime":"2026-12-24T11:00:00","timeZone":"Asia/Shanghai"}}]}`),
		"GET /me/events/e1":    jsonReply(`{"id":"e1","subject":"S","start":{"dateTime":"2026-12-24T10:00:00"},"end":{"dateTime":"2026-12-24T11:00:00"}}`),
		"GET /me/drive/root/children": jsonReply(
			`{"value":[{"id":"i1","name":"a.txt","size":5,"file":{"mimeType":"text/plain"}},{"id":"i2","name":"dir","folder":{"childCount":1}}]}`),
		"GET /me/drive/items/i1":         jsonReply(`{"id":"i1","name":"a.txt","size":5,"file":{"mimeType":"text/plain"}}`),
		"GET /me/drive/items/i1/content": jsonReply(`hello`),
	})
	c, _ := NewMicrosoftClient(testToken)
	if c.base != "https://graph.microsoft.com/v1.0" {
		t.Fatalf("base not pinned: %s", c.base)
	}
	c.base = srv.URL
	ctx := context.Background()
	now := time.Now()
	if evs, err := c.ListEvents(ctx, now, now.Add(time.Hour), 10); err != nil ||
		len(evs) != 1 || evs[0].TimeZone != "Asia/Shanghai" {
		t.Fatalf("events: %v %+v", err, evs)
	}
	if _, err := c.ListEvents(ctx, now, now, 10); err == nil {
		t.Fatal("empty window must fail")
	}
	if ev, err := c.GetEvent(ctx, "e1"); err != nil || ev.Summary != "S" {
		t.Fatalf("event: %v %+v", err, ev)
	}
	if files, err := c.ListFiles(ctx, "", 10); err != nil || len(files) != 2 || !files[1].IsFolder {
		t.Fatalf("files: %v %+v", err, files)
	}
	if dl, err := c.ReadFile(ctx, "i1"); err != nil || string(dl.Content) != "hello" {
		t.Fatalf("download: %v %+v", err, dl)
	}
}

func TestFeishuListAndNotify(t *testing.T) {
	srv, got := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"GET /drive/v1/files":  jsonReply(`{"code":0,"data":{"files":[{"token":"t1","name":"Doc","type":"docx","url":"u"}]}}`),
		"POST /im/v1/messages": jsonReply(`{"code":0,"data":{"message_id":"m1"}}`),
	})
	c, _ := NewFeishuClient(testToken)
	if c.base != "https://open.feishu.cn/open-apis" {
		t.Fatalf("base not pinned: %s", c.base)
	}
	c.base = srv.URL
	docs, err := c.ListDocs(context.Background(), "", 10)
	if err != nil || len(docs) != 1 || docs[0].Token != "t1" {
		t.Fatalf("docs: %v %+v", err, docs)
	}
	n := &FeishuNotifier{client: c}
	if err := n.Send(context.Background(), "oc_chat1", "hi"); err != nil {
		t.Fatalf("send: %v", err)
	}
	last := (*got)[len(*got)-1]
	var body struct {
		ReceiveID string `json:"receive_id"`
		Content   string `json:"content"`
	}
	if err := json.Unmarshal(last.body, &body); err != nil || body.ReceiveID != "oc_chat1" ||
		!strings.Contains(body.Content, "hi") || last.query != "receive_id_type=chat_id" {
		t.Fatalf("notify body: %s query %s", last.body, last.query)
	}
	// DM addresses the bound open_id directly.
	if err := n.SendDM(context.Background(), "ou_user1", "hi"); err != nil {
		t.Fatalf("send dm: %v", err)
	}
	last = (*got)[len(*got)-1]
	if last.query != "receive_id_type=open_id" ||
		!strings.Contains(string(last.body), `"receive_id":"ou_user1"`) {
		t.Fatalf("dm body: %s query %s", last.body, last.query)
	}

	// Feishu code != 0 on HTTP 200 is an error without the msg echo.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":99991663,"msg":"bad ` + testToken + `"}`))
	}))
	defer bad.Close()
	c2, _ := NewFeishuClient(testToken)
	c2.base = bad.URL
	if _, err := c2.ListDocs(context.Background(), "", 1); err == nil ||
		strings.Contains(err.Error(), testToken) {
		t.Fatalf("feishu code error: %v", err)
	}
}

func TestDiscordAndTelegramNotify(t *testing.T) {
	srv, got := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"POST /channels/123456789/messages": jsonReply(`{"id":"1"}`),
		"POST /users/@me/channels":          jsonReply(`{"id":"123456789"}`),
	})
	d, _ := NewDiscordNotifier(testToken)
	if d.base != "https://discord.com/api/v10" {
		t.Fatalf("base not pinned: %s", d.base)
	}
	d.base = srv.URL
	if err := d.Send(context.Background(), "123456789", "@everyone hi"); err != nil {
		t.Fatal(err)
	}
	if (*got)[0].auth != "Bot "+testToken ||
		!strings.Contains(string((*got)[0].body), `"parse":[]`) {
		t.Fatalf("discord request: %+v", (*got)[0])
	}
	if err := d.Send(context.Background(), "not-a-channel", "hi"); err == nil {
		t.Fatal("invalid channel must fail")
	}
	// DM opens the channel with the bound user first, then posts there.
	before := len(*got)
	if err := d.SendDM(context.Background(), "987654321", "hi"); err != nil {
		t.Fatal(err)
	}
	if len(*got) != before+2 ||
		(*got)[before].path != "/users/@me/channels" ||
		!strings.Contains(string((*got)[before].body), `"recipient_id":"987654321"`) ||
		(*got)[before+1].path != "/channels/123456789/messages" {
		t.Fatalf("dm requests: %+v", (*got)[before:])
	}

	botToken := "123456789:" + strings.Repeat("a", 35)
	tsrv, tgot := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"POST /bot" + botToken + "/sendMessage": jsonReply(`{"ok":true}`),
	})
	tg, err := NewTelegramNotifier(botToken)
	if err != nil {
		t.Fatal(err)
	}
	if tg.base != "https://api.telegram.org" {
		t.Fatalf("base not pinned: %s", tg.base)
	}
	tg.base = tsrv.URL
	if err := tg.Send(context.Background(), "-100123", "hi"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string((*tgot)[0].body), botToken) {
		t.Fatal("token in body")
	}
	if _, err := NewTelegramNotifier("bad/../token"); err == nil {
		t.Fatal("malformed token must fail")
	}
	// Transport/HTTP errors never echo the token-bearing URL.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("echo " + r.URL.Path))
	}))
	defer bad.Close()
	tg.base = bad.URL
	if err := tg.Send(context.Background(), "123", "hi"); err == nil ||
		strings.Contains(err.Error(), botToken) {
		t.Fatalf("telegram error leaks token: %v", err)
	}
}

func TestGitHubAppJWTAndExchange(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key)})
	app, err := NewGitHubApp("12345", pemBytes)
	if err != nil {
		t.Fatal(err)
	}
	jwt, err := app.MintJWT(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt parts: %d", len(parts))
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
		t.Fatalf("jwt signature: %v", err)
	}
	claimsJSON, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Iss string `json:"iss"`
		Iat int64  `json:"iat"`
		Exp int64  `json:"exp"`
	}
	if err := json.Unmarshal(claimsJSON, &claims); err != nil ||
		claims.Iss != "12345" || claims.Exp-claims.Iat != 600 {
		t.Fatalf("claims: %s", claimsJSON)
	}

	srv, got := recorder(t, map[string]func(w http.ResponseWriter, r *http.Request){
		"POST /app/installations/42/access_tokens": jsonReply(
			`{"token":"ghs_install","expires_at":"2026-12-24T00:00:00Z","permissions":{"contents":"read"}}`),
	})
	app.base = srv.URL
	tok, err := app.ExchangeInstallationToken(context.Background(), 42,
		InstallationTokenOptions{RepositoryIDs: []int64{1}})
	if err != nil || tok.Token != "ghs_install" || tok.Permissions["contents"] != "read" {
		t.Fatalf("exchange: %v %+v", err, tok)
	}
	if !strings.HasPrefix((*got)[0].auth, "Bearer eyJ") {
		t.Fatalf("jwt auth header: %q", (*got)[0].auth)
	}
	if strings.Contains(tok.String(), "ghs_install") {
		t.Fatal("String() leaks token")
	}
	if _, err := app.ExchangeInstallationToken(context.Background(), 0, InstallationTokenOptions{}); err == nil {
		t.Fatal("invalid installation id must fail")
	}
	if _, err := NewGitHubApp("1", []byte("not pem")); err == nil {
		t.Fatal("bad key must fail")
	}
}

func TestAlipayPeriodicDisabled(t *testing.T) {
	if _, err := (DisabledPeriodicCharger{}).Charge(context.Background(),
		PeriodicChargeRequest{}); !errors.Is(err, ErrPeriodicDisabled) {
		t.Fatalf("charger must be disabled: %v", err)
	}
	flags := FlagsFromSettings(map[string]string{
		"oauth_connections_enabled":                    "true",
		"oauth_capability_alipay:pay.periodic_enabled": "true",
	})
	if PeriodicAllowed(flags, false, true) || PeriodicAllowed(flags, true, false) {
		t.Fatal("gate must require approval and signed agreement")
	}
	if !PeriodicAllowed(flags, true, true) {
		t.Fatal("gate should open with flags+approval+agreement")
	}
	plan := PeriodicPlan{UserID: 1, AmountFen: 990, IntervalDays: 30,
		Status: PeriodicActive, AgreementNo: "A1", NextChargeAt: time.Now().Add(-time.Hour)}
	if err := plan.Validate(); err != nil || !plan.Due(time.Now()) {
		t.Fatalf("plan: %v due=%v", err, plan.Due(time.Now()))
	}
	plan.AgreementNo = ""
	if err := plan.Validate(); err == nil {
		t.Fatal("active plan without agreement must fail validation")
	}
	plan.NextChargeAt = time.Time{}
	if plan.Due(time.Now()) {
		t.Fatal("zero NextChargeAt must never be due")
	}
}
