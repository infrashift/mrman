package sfdf

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/submit"
)

// tagsOf returns the tags of a posted event as name=value... strings, after
// a check that its ID is the hash of its canonical form.
func tagsOf(t *testing.T, g *fakeGateway, i int) (int, []string, string) {
	t.Helper()
	ev := g.posts[i].Data
	ser, err := ev.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(ser)
	if hex.EncodeToString(sum[:]) != ev.ID || !strings.HasPrefix(ev.Sig, "-----BEGIN SSH SIGNATURE-----") {
		t.Fatalf("event %d is not signed: %+v", i, ev)
	}
	var out []string
	for _, tag := range ev.Tags {
		out = append(out, strings.Join(tag, "="))
	}
	return ev.Kind, out, ev.Content
}

func u32(n uint32) *uint32 { return new(n) }

// A thread of a person: the viewer resolves its own thread with a comment
// that has the tag resolves (ADR-0069 of the forge), and nothing else.
func TestResolveOwnPersonThread(t *testing.T) {
	f := newFixture(t)
	pr := f.open(t)
	ctx := context.Background()
	f.gw.answers["/v1/items/"+prID+"/findings?head="+pr.HeadSHA] = map[string]any{"findings": []any{}}
	root := func(id, subject string, kind int) []any {
		return []any{map[string]any{"id": id, "kind": kind, "subject": subject, "body": "why?"}}
	}
	f.gw.answers["/v1/items/"+prID+"/threads"] = map[string]any{"threads": []any{
		map[string]any{"id": "mine", "state": "open", "comments": root("mine", "forge/user:alice", 30003)},
		map[string]any{"id": "done", "state": "resolved", "comments": root("done", "forge/user:alice", 30003)},
		map[string]any{"id": "bobs", "state": "open", "comments": root("bobs", "forge/user:bob", 30003)},
		map[string]any{"id": "old", "comments": root("old", "forge/user:alice", 30003)},
		map[string]any{"id": "note", "comments": root("note", "forge/user:alice", 30010)},
	}}
	got, err := f.d.ResolveOwnThread(ctx, pr, "mine", "renamed")
	if err != nil || got != forge.ResolveResolved || len(f.gw.posts) != 1 {
		t.Fatalf("resolve %q %v (%d posts)", got, err, len(f.gw.posts))
	}
	kind, tags, body := tagsOf(t, f.gw, 0)
	if kind != 30003 || len(tags) != 3 || tags[2] != "resolves=mine" || body != "renamed" {
		t.Errorf("the resolution %d %v %q", kind, tags, body)
	}
	if got, err = f.d.ResolveOwnThread(ctx, pr, "done", ""); err != nil || got != forge.ResolveAlreadyResolved {
		t.Errorf("already resolved: %q %v", got, err)
	}
	for id, want := range map[string]forge.ErrorKind{"bobs": forge.ErrorForbidden, "old": forge.ErrorUnsupported,
		"note": forge.ErrorUnsupported, "nothing": forge.ErrorNotFound} {
		if _, err = f.d.ResolveOwnThread(ctx, pr, id, ""); !forge.IsKind(err, want) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if len(f.gw.posts) != 1 {
		t.Errorf("a refusal wrote an event: %d posts", len(f.gw.posts))
	}
	f.gw.failAfter = len(f.gw.posts)
	if _, err = f.d.ResolveOwnThread(ctx, pr, "mine", ""); err == nil {
		t.Error("a refused resolution")
	}
	delete(f.gw.answers, "/v1/whoami")
	if _, err = f.d.ResolveOwnThread(ctx, pr, "mine", ""); err == nil {
		t.Error("no whoami")
	}
	delete(f.gw.answers, "/v1/items/"+prID+"/threads")
	if _, err = f.d.ResolveOwnThread(ctx, pr, "mine", ""); err == nil {
		t.Error("no threads")
	}
}

func TestCreateReview(t *testing.T) {
	f := newFixture(t)
	pr := f.open(t)
	old := "old.txt"
	req := forge.CreateReviewRequest{Event: forge.SubmitApprove, Body: "looks <good> & fine", Comments: []submit.InlineComment{
		{Path: "a.txt", Line: 3, StartLine: u32(2), Side: forge.SideNew, Body: "here", CommentID: "l1"},
		{Path: "a.txt", Line: 1, Side: forge.SideOld, OldPath: &old, Body: "there", CommentID: "l2"},
	}}
	res, err := f.d.CreateReview(context.Background(), pr, req)
	if err != nil || res.State != "approved" || res.Partial != nil || len(f.gw.posts) != 4 {
		t.Fatalf("review %+v %v (%d posts)", res, err, len(f.gw.posts))
	}
	want := []struct {
		kind int
		tags string
	}{
		{30003, "repo=" + repoID + " parent=" + prID + " anchor=a.txt=2=3=new"},
		{30003, "repo=" + repoID + " parent=" + prID + " anchor=old.txt=1=1=old"},
		{30003, "repo=" + repoID + " parent=" + prID},
		{30004, "repo=" + repoID + " parent=" + prID + " disposition=approved head=" + f.head},
	}
	for i, w := range want {
		kind, tags, _ := tagsOf(t, f.gw, i)
		if kind != w.kind || strings.Join(tags, " ") != w.tags {
			t.Errorf("event %d: %d %v", i, kind, tags)
		}
	}
	if f.gw.posts[0].CorrelationID != f.gw.posts[3].CorrelationID || f.gw.posts[0].Subject != repoID {
		t.Error("one review is one correlation")
	}
	for _, ev := range []forge.SubmitEvent{forge.SubmitDraft, forge.SubmitRequestChanges} {
		if _, err := f.d.CreateReview(context.Background(), pr, forge.CreateReviewRequest{Event: ev}); !forge.IsKind(err, forge.ErrorUnsupported) {
			t.Errorf("event %d: %v", ev, err)
		}
	}
	if _, err := f.d.CreateReview(context.Background(), &forge.PullRequestDetails{}, req); err == nil {
		t.Error("no payload")
	}
}

func TestAReviewThatFailsPartWay(t *testing.T) {
	f := newFixture(t)
	pr := f.open(t)
	f.gw.failAfter = 1
	req := forge.CreateReviewRequest{Event: forge.SubmitComment, Comments: []submit.InlineComment{
		{Path: "a.txt", Line: 1, Body: "one", CommentID: "l1"}, {Path: "a.txt", Line: 2, Body: "two", CommentID: "l2"}}}
	res, err := f.d.CreateReview(context.Background(), pr, req)
	if err != nil || res.Partial == nil || res.Partial.FailedAt != 1 || len(res.Partial.SucceededCommentIDs) != 1 ||
		!forge.IsKind(res.Partial.Cause, forge.ErrorValidation) {
		t.Fatalf("partial %+v %v", res, err)
	}
	f.gw.failAfter = len(f.gw.posts)
	if _, err = f.d.CreateReview(context.Background(), pr, req); err == nil {
		t.Error("a failure of the first comment")
	}
	if _, err = f.d.CreateReview(context.Background(), pr, forge.CreateReviewRequest{Body: "b"}); err == nil {
		t.Error("a failure of the body")
	}
	if _, err = f.d.CreateReview(context.Background(), pr, forge.CreateReviewRequest{Event: forge.SubmitApprove}); err == nil {
		t.Error("a failure of the approval")
	}
}

func TestTheWaitForTheReadModel(t *testing.T) {
	f := newFixture(t)
	pr := f.open(t)
	p, _ := payloadOf(pr)
	f.gw.answers["/v1/items/"+prID+"/threads"] = map[string]any{"threads": []any{
		map[string]any{"id": "x", "comments": []any{map[string]any{"id": "x"}}}}}
	if !holds([]apiThread{{Comments: []apiComment{{ID: "x"}}}}, []string{"x"}) || holds(nil, []string{"x"}) {
		t.Error("holds")
	}
	f.d.waitFor(context.Background(), p, []string{"x"})
	// An ID that never comes: the wait ends at its bound.
	f.d.waitFor(context.Background(), p, []string{"never"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.d.waitFor(ctx, p, []string{"never"})
	f.d.waitFor(ctx, p, nil)
}

func TestRepliesAdvisoriesAndWaivers(t *testing.T) {
	f := newFixture(t)
	pr := f.open(t)
	ctx := context.Background()
	if _, err := f.d.ReplyToThread(ctx, pr, "t1", "", "an answer"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.ReplyToThread(ctx, pr, "t1", "c2", "to c2"); err != nil {
		t.Fatal(err)
	}
	_, tags, body := tagsOf(t, f.gw, 0)
	_, tags2, _ := tagsOf(t, f.gw, 1)
	if tags[2] != "reply_to=t1" || body != "an answer" || tags2[2] != "reply_to=c2" {
		t.Errorf("replies %v %v", tags, tags2)
	}
	advs := []struct {
		a    forge.Advisory
		tags string
	}{
		{forge.Advisory{Form: forge.FormFinding, Confidence: "high", Basis: "the diff", Head: "h", Path: "a.txt", StartLine: 2,
			EndLine: 3, Severity: "major", Category: "Bug", FP: "v1:aa", Run: "r", Supersedes: "f0"},
			"confidence=high basis=the diff head=h anchor=a.txt=2=3=new severity=major category=Bug fp=v1:aa run=r supersedes=f0"},
		{forge.Advisory{Form: forge.FormSummary, Confidence: "high", Basis: "b", Head: "h", Run: "r", Verdict: "clean", Risk: 5},
			"confidence=high basis=b head=h run=r verdict=clean risk=5"},
		{forge.Advisory{Form: forge.FormWithdrawal, Confidence: "low", Basis: "b", Target: "f1"}, "confidence=low basis=b withdraws=f1"},
		{forge.Advisory{Form: forge.FormResolution, Confidence: "high", Basis: "b", Target: "f1", Head: "h"},
			"confidence=high basis=b resolves=f1 head=h"},
	}
	for i, c := range advs {
		if _, err := f.d.PostAdvisory(ctx, pr, c.a); err != nil {
			t.Fatal(err)
		}
		kind, tags, _ := tagsOf(t, f.gw, 2+i)
		if kind != 30010 || strings.Join(tags[2:], " ") != c.tags {
			t.Errorf("%s: %v", c.a.Form, tags)
		}
	}
	if _, err := f.d.PostAdvisory(ctx, pr, forge.Advisory{Form: "opinion"}); !forge.IsKind(err, forge.ErrorValidation) {
		t.Errorf("a bad form: %v", err)
	}
	if _, err := f.d.Waive(ctx, pr, "v1:aa", "", "fine"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Waive(ctx, pr, "", f.head, "fine"); err != nil {
		t.Fatal(err)
	}
	_, w1, r1 := tagsOf(t, f.gw, 6)
	_, w2, _ := tagsOf(t, f.gw, 7)
	if w1[2] != "fp=v1:aa" || r1 != "fine" || w2[2] != "head="+f.head {
		t.Errorf("waivers %v %v", w1, w2)
	}
	for _, bad := range [][3]string{{"", "", "r"}, {"fp", "h", "r"}, {"fp", "", ""}} {
		if _, err := f.d.Waive(ctx, pr, bad[0], bad[1], bad[2]); !forge.IsKind(err, forge.ErrorValidation) {
			t.Errorf("waiver %q: %v", bad, err)
		}
	}
	empty := &forge.PullRequestDetails{}
	if _, err := f.d.Waive(ctx, empty, "fp", "", "r"); err == nil {
		t.Error("a waiver with no payload")
	}
	if _, err := f.d.PostAdvisory(ctx, empty, advs[0].a); err == nil {
		t.Error("an advisory with no payload")
	}
	if _, err := f.d.ReplyToThread(ctx, empty, "t", "", "b"); err == nil {
		t.Error("a reply with no payload")
	}
	f.gw.failAfter = len(f.gw.posts)
	if _, err := f.d.Waive(ctx, pr, "fp", "", "r"); err == nil {
		t.Error("a refused waiver")
	}
	if _, err := f.d.PostAdvisory(ctx, pr, advs[0].a); err == nil {
		t.Error("a refused advisory")
	}
	if _, err := f.d.ReplyToThread(ctx, pr, "t", "", "b"); err == nil {
		t.Error("a refused reply")
	}
}

func TestResolveOwnThread(t *testing.T) {
	f := newFixture(t)
	pr := f.open(t)
	ctx := context.Background()
	f.gw.answers["/v1/items/"+prID+"/findings?head="+pr.HeadSHA] = map[string]any{"findings": []any{
		map[string]any{"id": "mine", "form": "finding", "subject": "forge/user:alice", "state": "open"},
		map[string]any{"id": "done", "form": "finding", "subject": "forge/user:alice", "state": "resolved"},
		map[string]any{"id": "theirs", "form": "finding", "subject": "acp/agent:other", "state": "open"},
		map[string]any{"id": "sum", "form": "summary", "subject": "forge/user:alice", "state": "open"},
	}}
	got, err := f.d.ResolveOwnThread(ctx, pr, "mine", "fixed in the head")
	if err != nil || got != forge.ResolveResolved || len(f.gw.posts) != 1 {
		t.Fatalf("resolve %q %v (%d posts)", got, err, len(f.gw.posts))
	}
	kind, res, body := tagsOf(t, f.gw, 0)
	if kind != 30010 || res[4] != "resolves=mine" || res[5] != "head="+f.head || body != "fixed in the head" {
		t.Errorf("resolution %d %v %q", kind, res, body)
	}
	if got, err = f.d.ResolveOwnThread(ctx, pr, "done", ""); err != nil || got != forge.ResolveAlreadyResolved {
		t.Errorf("already resolved: %q %v", got, err)
	}
	if _, err = f.d.ResolveOwnThread(ctx, pr, "theirs", ""); !forge.IsKind(err, forge.ErrorForbidden) {
		t.Errorf("a finding of another subject: %v", err)
	}
	if _, err = f.d.ResolveOwnThread(ctx, pr, "sum", ""); !forge.IsKind(err, forge.ErrorUnsupported) {
		t.Errorf("the thread of a summary: %v", err)
	}
	f.gw.failAfter = len(f.gw.posts)
	if _, err = f.d.ResolveOwnThread(ctx, pr, "mine", ""); err == nil {
		t.Error("a refused resolution")
	}
	delete(f.gw.answers, "/v1/whoami")
	if _, err = f.d.ResolveOwnThread(ctx, pr, "mine", ""); err == nil {
		t.Error("no whoami")
	}
	if _, err = f.d.ResolveOwnThread(ctx, &forge.PullRequestDetails{}, "mine", ""); err == nil {
		t.Error("no payload")
	}
}
