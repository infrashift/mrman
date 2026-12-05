package sfdf

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/forgetypes"
	"github.com/infrashift/mrman/internal/forge/sfdf/wire"
)

const (
	repoID = "01a2-repo"
	prID   = "01a2-pr"
)

// certSigner is a person certificate of a throwaway CA.
func certSigner(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	ca, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{2}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	cert := &ssh.Certificate{Key: key.PublicKey(), CertType: ssh.UserCert, KeyId: "forge/user:alice",
		ValidPrincipals: []string{"alice"}, ValidBefore: ssh.CertTimeInfinity}
	if err = cert.SignCert(rand.Reader, ca); err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewCertSigner(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// git runs git in dir for a fixture.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@x", "GIT_COMMITTER_NAME=a",
		"GIT_COMMITTER_EMAIL=a@x", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// source is a repository with main and a branch topic of one commit.
func source(t *testing.T) (dir, base, head string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir = t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	base = git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "checkout", "-q", "-b", "topic")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\nTWO\nthree\nfour"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "commit", "-q", "-am", "change two")
	head = git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "checkout", "-q", "main")
	return dir, base, head
}

// fakeGateway serves the query API from canned answers. It checks that each
// read carries a signed read of the certificate, or the token.
type fakeGateway struct {
	t       *testing.T
	token   string
	answers map[string]any
	mu      sync.Mutex
	posts   []wire.Envelope
	status  int
	// failAfter fails each POST after that many; 0 never fails.
	failAfter int
}

func (g *fakeGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	if r.Method == http.MethodPost {
		var env wire.Envelope
		if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		g.mu.Lock()
		if g.failAfter > 0 && len(g.posts) >= g.failAfter {
			g.mu.Unlock()
			http.Error(w, "the contract refuses it", http.StatusBadRequest)
			return
		}
		g.posts = append(g.posts, env)
		g.mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{"event_id": env.Data.ID, "correlation_id": env.CorrelationID})
		return
	}
	if g.token != "" && auth != "Bearer "+g.token || g.token == "" && !strings.HasPrefix(auth, wire.ReadScheme+" ") {
		http.Error(w, "no credential", http.StatusUnauthorized)
		return
	}
	if g.status != 0 {
		http.Error(w, "boom", g.status)
		return
	}
	a, ok := g.answers[r.URL.RequestURI()]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(a)
}

type fixture struct {
	d    *Driver
	gw   *fakeGateway
	repo forgetypes.Repository
	base string
	head string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	src, base, head := source(t)
	created := time.Unix(1700000000, 0).UTC()
	pull := map[string]any{"id": prID, "repo_id": repoID, "title": "a change", "status": "open", "base_ref": "main",
		"head_ref": "topic", "created_at": created, "number": 1, "author": "forge/user:bob", "body": "the body"}
	gw := &fakeGateway{t: t, answers: map[string]any{
		"/v1/repositories?name=hello":                map[string]string{"id": repoID},
		"/v1/repos/" + repoID + "/pulls?status=open": map[string]any{"pulls": []any{pull}},
		"/v1/repos/" + repoID + "/pulls/1":           pull,
		"/v1/whoami":                                 map[string]string{"subject": "forge/user:alice"},
	}}
	srv := httptest.NewServer(gw)
	t.Cleanup(srv.Close)
	d, err := New(Options{Host: "forge.example", APIBase: srv.URL + "/", Signer: certSigner(t), CacheDir: t.TempDir(),
		WaitFor: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	d.remote = func(string) string { return src }
	return &fixture{d: d, gw: gw, base: base, head: head,
		repo: forgetypes.Repository{Kind: forgetypes.KindSshadowforge, Host: "forge.example", Name: "hello"}}
}

func (f *fixture) open(t *testing.T) *forge.PullRequestDetails {
	t.Helper()
	pr, err := f.d.GetPullRequest(context.Background(), forge.Target{Repository: &f.repo, Number: 1})
	if err != nil {
		t.Fatal(err)
	}
	return pr
}

func TestListAndOpenAPullRequest(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	page, err := f.d.ListPullRequests(ctx, forge.ListQuery{Repository: f.repo})
	if err != nil || len(page.Items) != 1 || page.Items[0].Number != 1 || page.Items[0].URL != "sfd://forge.example/hello#1" {
		t.Fatalf("list: %+v %v", page, err)
	}
	pr := f.open(t)
	if pr.HeadSHA != f.head || pr.BaseSHA != f.base || pr.Body != "the body" || pr.IsReadOnly() || pr.Author != "forge/user:bob" {
		t.Fatalf("details %+v", pr)
	}
	diff, err := f.d.GetDiff(ctx, pr)
	if err != nil || !strings.Contains(diff, "-two\n+TWO") {
		t.Fatalf("diff %q %v", diff, err)
	}
	commits, err := f.d.ListCommits(ctx, pr)
	if err != nil || len(commits) != 1 || commits[0].OID != f.head || commits[0].Summary != "change two" ||
		commits[0].ShortOID != f.head[:7] || commits[0].Timestamp == nil {
		t.Fatalf("commits %+v %v", commits, err)
	}
	req := forge.FileLinesRequest{Repository: f.repo, BaseSHA: pr.BaseSHA, HeadSHA: pr.HeadSHA, Path: "a.txt",
		Side: forge.FileSideHead, StartLine: 2, EndLine: 3}
	lines, err := f.d.FetchFileLines(ctx, req)
	if err != nil || len(lines) != 2 {
		t.Fatalf("lines %+v %v", lines, err)
	}
	if n, err := f.d.FileLineCount(ctx, req); err != nil || n != 4 {
		t.Errorf("head count %d %v", n, err)
	}
	req.Side = forge.FileSideBase
	if n, err := f.d.FileLineCount(ctx, req); err != nil || n != 3 {
		t.Errorf("base count %d %v", n, err)
	}
	if got, _ := f.d.FetchFileLines(ctx, forge.FileLinesRequest{StartLine: 3, EndLine: 2}); got != nil {
		t.Error("an empty range")
	}
	req.Path = "none.txt"
	if _, err = f.d.FileLineCount(ctx, req); !forge.IsKind(err, forge.ErrorNotFound) {
		t.Errorf("a file that does not exist: %v", err)
	}
	// A second open fetches into the same mirror.
	if again := f.open(t); again.HeadSHA != f.head {
		t.Error("the second open")
	}
}

func TestThreadsSummariesAndFindings(t *testing.T) {
	f := newFixture(t)
	at := time.Unix(1700000100, 0).UTC()
	f.gw.answers["/v1/items/"+prID+"/threads"] = map[string]any{"threads": []any{
		map[string]any{"id": "f1", "anchor": map[string]any{"path": "a.txt", "start": 2, "end": 3, "side": "new"},
			"comments": []any{
				map[string]any{"id": "f1", "kind": 30010, "subject": "acp/agent:vizzini", "body": "a bug", "created_at": at},
				map[string]any{"id": "c2", "kind": 30003, "subject": "forge/user:alice", "reply_to": "f1", "body": "no", "created_at": at},
			}},
		map[string]any{"id": "c3", "state": "open", "anchor": map[string]any{"path": "a.txt", "start": 1, "end": 1, "side": "old"},
			"comments": []any{map[string]any{"id": "c3", "kind": 30003, "subject": "forge/user:bob", "body": "why", "created_at": at}}},
		map[string]any{"id": "c4", "state": "resolved", "anchor": map[string]any{"path": "a.txt", "start": 4, "end": 4, "side": "new"},
			"comments": []any{
				map[string]any{"id": "c4", "kind": 30003, "subject": "forge/user:bob", "body": "typo", "created_at": at},
				map[string]any{"id": "c5", "kind": 30003, "subject": "forge/user:bob", "reply_to": "c4", "action": "resolve", "created_at": at},
			}},
		map[string]any{"id": "c6", "state": "resolved", "comments": []any{
			map[string]any{"id": "c6", "kind": 30003, "subject": "forge/user:bob", "body": "a general note", "created_at": at},
			map[string]any{"id": "c7", "kind": 30003, "subject": "forge/user:bob", "reply_to": "c6", "action": "resolve", "created_at": at},
			map[string]any{"id": "c8", "kind": 30003, "subject": "forge/user:bob", "reply_to": "c6", "action": "reopen", "body": "again", "created_at": at},
		}},
		map[string]any{"id": "s1", "comments": []any{
			map[string]any{"id": "s1", "kind": 30010, "subject": "acp/agent:vizzini", "body": "one bug", "created_at": at}}},
		map[string]any{"id": "o1", "anchor": map[string]any{"path": "a.txt", "start": 1, "end": 1, "side": "new"},
			"comments": []any{map[string]any{"id": "o1", "kind": 30010, "subject": "acp/agent:vizzini", "body": "old", "created_at": at}}},
		map[string]any{"id": "empty", "anchor": map[string]any{"path": "a.txt", "start": 1, "end": 1, "side": "new"}},
	}}
	pr := f.open(t)
	f.gw.answers["/v1/items/"+prID+"/findings?head="+pr.HeadSHA] = map[string]any{"head": pr.HeadSHA, "findings": []any{
		map[string]any{"id": "f1", "form": "finding", "severity": "critical", "category": "Security", "fp": "v1:aa", "state": "waived"},
		map[string]any{"id": "s1", "form": "summary", "verdict": "findings", "risk": 70, "state": "open"},
		map[string]any{"id": "o1", "form": "finding", "severity": "minor", "category": "Style", "fp": "v1:bb", "state": "outdated"},
	}, "waivers": []any{map[string]any{"id": "w1", "subject": "forge/user:alice", "fp": "v1:aa", "reason": "fine"}}}
	ctx := context.Background()
	threads, err := f.d.ListReviewThreads(ctx, pr)
	if err != nil || len(threads) != 4 {
		t.Fatalf("threads %+v %v", threads, err)
	}
	t0 := threads[0]
	if !t0.IsResolved || t0.Disposition != "waived" || *t0.Line != 3 || *t0.StartLine != 2 || len(t0.Comments) != 2 ||
		!strings.HasPrefix(t0.Comments[0].Body, "**[critical · Security]** `v1:aa`") || t0.Comments[1].InReplyTo != "f1" {
		t.Errorf("the thread of a finding %+v", t0)
	}
	if t1 := threads[1]; t1.Side != forge.SideOld || t1.StartLine != nil || t1.IsResolved || t1.Comments[0].Body != "why" {
		t.Errorf("the thread of a person %+v", t1)
	}
	if t2 := threads[2]; t2.ID != "c4" || !t2.IsResolved || len(t2.Comments) != 1 {
		t.Errorf("a resolved thread of a person shows no comment for the resolution: %+v", t2)
	}
	if !threads[3].IsOutdated || threads[3].IsResolved {
		t.Errorf("an outdated finding %+v", threads[3])
	}
	sums, err := f.d.ListReviewSummaries(ctx, pr)
	if err != nil || len(sums) != 3 || sums[0].Body != "a general note" || sums[1].Body != "again" ||
		!strings.HasPrefix(sums[2].Body, "**Review summary** (findings, risk 70)") {
		t.Errorf("summaries %+v %v", sums, err)
	}
	fs, err := f.d.ListFindings(ctx, pr)
	if err != nil || len(fs.Findings) != 3 || len(fs.Waivers) != 1 || fs.Waivers[0].Reason != "fine" {
		t.Errorf("findings %+v %v", fs, err)
	}
	meta, err := f.d.ReviewMetadata(ctx, pr)
	if err != nil || meta.ViewerLogin != "forge/user:alice" {
		t.Errorf("metadata %+v %v", meta, err)
	}
}

func TestTheErrorsOfTheDriver(t *testing.T) {
	ctx := context.Background()
	if _, err := New(Options{Host: "h"}); !forge.IsKind(err, forge.ErrorValidation) {
		t.Errorf("no api_base: %v", err)
	}
	f := newFixture(t)
	f.gw.status = http.StatusForbidden
	if _, err := f.d.ListPullRequests(ctx, forge.ListQuery{Repository: f.repo}); !forge.IsKind(err, forge.ErrorForbidden) {
		t.Errorf("403: %v", err)
	}
	f.gw.status = 0
	f.gw.token = "t"
	if _, err := f.d.ListPullRequests(ctx, forge.ListQuery{Repository: f.repo}); !forge.IsKind(err, forge.ErrorAuth) ||
		!strings.Contains(forge.Describe(err), "acpctl login") {
		t.Errorf("401 with a hint: %v", err)
	}
	f.d.opts.Token, f.d.gw.token = "t", "t"
	if _, err := f.d.ListPullRequests(ctx, forge.ListQuery{Repository: f.repo}); err != nil {
		t.Errorf("a read with the token: %v", err)
	}
	f.d.gw.token = ""
	plain, _ := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32)))
	f.d.opts.Signer = plain
	if _, err := f.d.ListPullRequests(ctx, forge.ListQuery{Repository: f.repo}); !forge.IsKind(err, forge.ErrorAuth) {
		t.Errorf("a read with a plain key: %v", err)
	}
	f.d.opts.Signer = certSigner(t)
	f.gw.token = ""
	other := forgetypes.Repository{Kind: forgetypes.KindSshadowforge, Host: "forge.example", Name: "other"}
	if _, err := f.d.GetPullRequest(ctx, forge.Target{Repository: &other, Number: 1}); !forge.IsKind(err, forge.ErrorNotFound) {
		t.Errorf("no repository: %v", err)
	}
	if _, err := f.d.GetPullRequest(ctx, forge.Target{Original: "1"}); !forge.IsKind(err, forge.ErrorValidation) {
		t.Errorf("no repository in the target: %v", err)
	}
	if _, err := f.d.ListReviewThreads(ctx, &forge.PullRequestDetails{}); !forge.IsKind(err, forge.ErrorValidation) {
		t.Errorf("no payload: %v", err)
	}
}

func TestTheMirrorErrors(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.d.remote = nil
	if _, err := f.d.GetPullRequest(ctx, forge.Target{Repository: &f.repo, Number: 1}); !forge.IsKind(err, forge.ErrorValidation) {
		t.Errorf("no ssh_address: %v", err)
	}
	f.d.remote = func(string) string { return filepath.Join(t.TempDir(), "none") }
	if _, err := f.d.GetPullRequest(ctx, forge.Target{Repository: &f.repo, Number: 1}); !forge.IsKind(err, forge.ErrorNetwork) {
		t.Errorf("a remote that does not exist: %v", err)
	}
	g := newFixture(t)
	pull := g.gw.answers["/v1/repos/"+repoID+"/pulls/1"].(map[string]any)
	pull["head_ref"] = "gone"
	if _, err := g.d.GetPullRequest(ctx, forge.Target{Repository: &g.repo, Number: 1}); !forge.IsKind(err, forge.ErrorNotFound) {
		t.Errorf("an open pull request with no branch: %v", err)
	}
	pull["status"] = "merged"
	pr, err := g.d.GetPullRequest(ctx, forge.Target{Repository: &g.repo, Number: 1})
	if err != nil || pr.ReadOnlyReason() != "merged" || pr.HeadSHA != "" {
		t.Errorf("a merged pull request with no branch: %+v %v", pr, err)
	}
	pull["status"] = "closed"
	if pr, err = g.d.GetPullRequest(ctx, forge.Target{Repository: &g.repo, Number: 1}); err != nil || !pr.Closed {
		t.Errorf("a closed pull request: %+v %v", pr, err)
	}
	if _, err = g.d.GetCommitRangeDiff(ctx, pr, "nope", "nope"); !forge.IsKind(err, forge.ErrorNetwork) {
		t.Errorf("a bad range: %v", err)
	}
	if _, err = g.d.ListCommits(ctx, pr); err == nil {
		t.Error("commits of a pull request with no head")
	}
}

func TestTheOptionsOfTheDriver(t *testing.T) {
	d, err := New(Options{Host: "h", APIBase: "https://h", KeyFile: "~/k"})
	if err != nil {
		t.Fatal(err)
	}
	if d.ID() != forgetypes.KindSshadowforge || d.LocalCheckoutPath() != "" || !d.Capabilities().Approve ||
		d.Capabilities().AtomicSubmit || !d.Capabilities().StructuredFindings || d.Capabilities().SummaryThreads || strings.HasPrefix(d.opts.KeyFile, "~") || d.opts.CacheDir == "" {
		t.Errorf("driver %+v", d.opts)
	}
	if _, err = d.signer(); err == nil {
		t.Error("a key file that does not exist")
	}
	d.opts.KeyFile = ""
	t.Setenv("SSH_AUTH_SOCK", "")
	if _, err = d.signer(); err == nil {
		t.Error("no agent")
	}
	if got := sshCommand("/a b/it's"); got != `ssh -o BatchMode=yes -o IdentitiesOnly=yes -i '/a b/it'\''s'` {
		t.Errorf("sshCommand %s", got)
	}
	if sshCommand("") != "ssh -o BatchMode=yes" || short("abc") != "abc" {
		t.Error("sshCommand or short")
	}
}

func TestAPayloadWithNoID(t *testing.T) {
	_, err := payloadOf(&forge.PullRequestDetails{ForgePayload: []byte(`{}`)})
	if err == nil || strings.Contains(err.Error(), "%!") || !strings.Contains(err.Error(), "no ID") {
		t.Errorf("payload with no ID: %v", err)
	}
}
