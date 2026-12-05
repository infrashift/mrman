package sfdf

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/forgetypes"
	"github.com/infrashift/mrman/internal/forge/submit"
	"github.com/infrashift/mrman/internal/livetest"
)

// liveWait bounds each wait for the read model of the live stack.
const liveWait = 60 * time.Second

func liveDriver(t *testing.T, e livetest.SFDEnv, o Options) *Driver {
	t.Helper()
	o.Host, o.APIBase, o.SSHAddress, o.CacheDir = "live", e.Gateway, e.SSH, t.TempDir()
	d, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// eventually polls cond until it holds, or fails the test after liveWait.
func eventually(t *testing.T, what string, cond func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(liveWait)
	var last error
	for time.Now().Before(deadline) {
		ok, err := cond()
		if ok {
			return
		}
		last = err
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("%s: not after %s (last error %v)", what, liveWait, last)
}

func liveFP(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "v1:" + hex.EncodeToString(b)
}

// TestLiveSshadowforge runs the driver against a stack of the forge: as a
// person, a review with an anchored comment and an approval, a reply, a
// waiver and the resolution of the own thread; as an agent machine, two
// findings and a summary, the resolution of one finding, and the reads.
func TestLiveSshadowforge(t *testing.T) {
	e, missing := livetest.SFD()
	if missing != "" {
		t.Skipf("set %s (and the rest of the MRMAN_LIVE_SFD_* variables) to run against a forge", missing)
	}
	ctx := context.Background()
	agent := liveDriver(t, e, Options{KeyFile: e.AgentKey, Token: e.AgentToken})
	po := Options{KeyFile: e.PersonKey, WaitFor: time.Second}
	if e.PersonInAgent() {
		po = Options{}
	}
	person := liveDriver(t, e, po)
	reader := agent
	if e.PersonInAgent() {
		reader = person
	}
	repo := forgetypes.Repository{Kind: forgetypes.KindSshadowforge, Host: "live", Name: e.Repo}
	pr := liveOpen(ctx, t, reader, repo, e)
	thread := liveReview(ctx, t, person, reader, pr, e.File)
	liveFindings(ctx, t, agent, person, reader, pr, e.File, thread)
	if !e.PersonInAgent() {
		t.Log("the person signs with a plain key, which cannot read, so it cannot resolve its thread; the lab part mrman of the forge does it with a person certificate")
		return
	}
	liveResolve(ctx, t, person, reader, pr, thread)
}

// liveResolve: the person resolves the own thread with a reply (ADR-0069 of
// the forge), and a second call finds it resolved. A resolution reads the
// threads and the viewer first, so the person needs a certificate.
func liveResolve(ctx context.Context, t *testing.T, person, reader *Driver, pr *forge.PullRequestDetails, thread string) {
	t.Helper()
	if got, err := person.ResolveOwnThread(ctx, pr, thread, "live: renamed"); err != nil || got != forge.ResolveResolved {
		t.Fatalf("resolve the thread of the person: %q %v", got, err)
	}
	eventually(t, "the thread of the person resolved", func() (bool, error) {
		threads, err := reader.ListReviewThreads(ctx, pr)
		return slices.ContainsFunc(threads, func(th forge.RemoteReviewThread) bool {
			return th.ID == thread && th.IsResolved && th.Comments[len(th.Comments)-1].Body == "live: renamed"
		}), err
	})
	if got, err := person.ResolveOwnThread(ctx, pr, thread, ""); err != nil || got != forge.ResolveAlreadyResolved {
		t.Errorf("resolve the thread of the person again: %q %v", got, err)
	}
}

func liveOpen(ctx context.Context, t *testing.T, d *Driver, repo forgetypes.Repository, e livetest.SFDEnv) *forge.PullRequestDetails {
	t.Helper()
	page, err := d.ListPullRequests(ctx, forge.ListQuery{Repository: repo})
	if err != nil || !slices.ContainsFunc(page.Items, func(s forge.PullRequestSummary) bool { return s.Number == e.PR }) {
		t.Fatalf("the list has no #%d: %+v %v", e.PR, page, err)
	}
	pr, err := d.GetPullRequest(ctx, forge.Target{Repository: &repo, Number: e.PR, Original: "live"})
	if err != nil || pr.HeadSHA == "" || pr.BaseSHA == "" || pr.IsReadOnly() {
		t.Fatalf("open #%d: %+v %v", e.PR, pr, err)
	}
	diff, err := d.GetDiff(ctx, pr)
	if err != nil || !strings.Contains(diff, "+++ b/"+e.File) {
		t.Fatalf("the diff has no %s: %v\n%s", e.File, err, diff)
	}
	commits, err := d.ListCommits(ctx, pr)
	if err != nil || len(commits) == 0 {
		t.Fatalf("commits %v %v", commits, err)
	}
	lines, err := d.FetchFileLines(ctx, forge.FileLinesRequest{Repository: repo, Path: e.File, Side: forge.FileSideHead,
		HeadSHA: pr.HeadSHA, BaseSHA: pr.BaseSHA, StartLine: 1, EndLine: 2})
	if err != nil || len(lines) != 2 {
		t.Fatalf("lines of %s: %v %v", e.File, lines, err)
	}
	return pr
}

// liveReview: the person approves with an anchored comment and a body, then
// answers in the thread. It returns the thread.
func liveReview(ctx context.Context, t *testing.T, person, reader *Driver, pr *forge.PullRequestDetails, file string) string {
	t.Helper()
	marker := "live " + time.Now().UTC().Format(time.RFC3339Nano)
	res, err := person.CreateReview(ctx, pr, forge.CreateReviewRequest{Event: forge.SubmitApprove, Body: marker + ": the body",
		Comments: []submit.InlineComment{{Path: file, Line: 2, StartLine: new(uint32(1)), Side: forge.SideNew,
			Body: marker + ": on the lines", CommentID: "c1"}}})
	if err != nil || res.State != string(forge.ReviewApproved) || res.Partial != nil {
		t.Fatalf("the review: %+v %v", res, err)
	}
	var thread string
	eventually(t, "the anchored thread", func() (bool, error) {
		threads, err := reader.ListReviewThreads(ctx, pr)
		for _, th := range threads {
			if th.Path == file && *th.Line == 2 && th.StartLine != nil && *th.StartLine == 1 &&
				strings.Contains(th.Comments[0].Body, marker) {
				thread = th.ID
			}
		}
		return thread != "", err
	})
	eventually(t, "the body as a summary", func() (bool, error) {
		sums, err := reader.ListReviewSummaries(ctx, pr)
		return slices.ContainsFunc(sums, func(s forge.RemoteReviewSummary) bool { return strings.HasPrefix(s.Body, marker) }), err
	})
	if _, err = person.ReplyToThread(ctx, pr, thread, "", marker+": a reply"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the reply", func() (bool, error) {
		threads, err := reader.ListReviewThreads(ctx, pr)
		return slices.ContainsFunc(threads, func(th forge.RemoteReviewThread) bool {
			return th.ID == thread && len(th.Comments) == 2 && th.Comments[1].InReplyTo == thread
		}), err
	})
	return thread
}

// liveFindings: the agent writes two findings and a summary and resolves
// one finding; the person waives the other.
func liveFindings(ctx context.Context, t *testing.T, agent, person, reader *Driver, pr *forge.PullRequestDetails, file, personThread string) {
	t.Helper()
	run := "live-" + strings.TrimPrefix(liveFP(t), "v1:")
	post := func(a forge.Advisory) string {
		t.Helper()
		a.Confidence, a.Basis, a.Head, a.Run = "high", "the live test", pr.HeadSHA, run
		id, err := agent.PostAdvisory(ctx, pr, a)
		if err != nil {
			t.Fatalf("%s: %v", a.Form, err)
		}
		return id
	}
	fpA, fpB := liveFP(t), liveFP(t)
	finding := forge.Advisory{Form: forge.FormFinding, Path: file, StartLine: 1, EndLine: 2, Side: forge.SideNew,
		Severity: "major", Category: "Security", FP: fpA, Body: "live finding A"}
	idA := post(finding)
	finding.FP, finding.Severity, finding.Body = fpB, "minor", "live finding B"
	idB := post(finding)
	post(forge.Advisory{Form: forge.FormSummary, Verdict: "findings", Risk: 20, Body: "live summary"})
	if _, err := agent.ResolveOwnThread(ctx, pr, personThread, ""); !forge.IsKind(err, forge.ErrorForbidden) {
		t.Errorf("the agent resolves a thread of a person: %v", err)
	}
	if got, err := agent.ResolveOwnThread(ctx, pr, idA, "live: fixed"); err != nil || got != forge.ResolveResolved {
		t.Fatalf("resolve A: %q %v", got, err)
	}
	if _, err := person.Waive(ctx, pr, fpB, "", "live: a test value"); err != nil {
		t.Fatalf("waive B: %v", err)
	}
	eventually(t, "A resolved and B waived", func() (bool, error) {
		rep, err := reader.ListFindings(ctx, pr)
		if err != nil {
			return false, err
		}
		states := map[string]string{}
		for _, f := range rep.Findings {
			states[f.ID] = f.State
		}
		return states[idA] == "resolved" && states[idB] == "waived" && len(rep.Waivers) > 0, nil
	})
	if got, err := agent.ResolveOwnThread(ctx, pr, idA, ""); err != nil || got != forge.ResolveAlreadyResolved {
		t.Errorf("resolve A again: %q %v", got, err)
	}
	threads, err := reader.ListReviewThreads(ctx, pr)
	if err != nil || !slices.ContainsFunc(threads, func(th forge.RemoteReviewThread) bool { return th.ID == idA && th.IsResolved }) {
		t.Errorf("the thread of A is not resolved: %v", err)
	}
}
