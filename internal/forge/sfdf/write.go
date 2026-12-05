package sfdf

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/forgetypes"
	"github.com/infrashift/mrman/internal/forge/sfdf/wire"
)

var (
	_ forge.ThreadReplier  = (*Driver)(nil)
	_ forge.ThreadResolver = (*Driver)(nil)
)

// pollEvery is the pause between two reads of the read model after a write.
const pollEvery = 200 * time.Millisecond

func (d *Driver) unsupported(op, what string) error {
	return forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorUnsupported, errors.New(what))
}

// anchorTag is the anchor of a comment: path, first line, last line, side.
func anchorTag(path string, start, end uint32, side forge.Side) []string {
	s := "new"
	if side == forge.SideOld {
		s = sideOld
	}
	if start == 0 {
		start = end
	}
	return []string{"anchor", path, strconv.FormatUint(uint64(start), 10), strconv.FormatUint(uint64(end), 10), s}
}

// base is the first tags of each event on a pull request.
func base(p payload) [][]string {
	return [][]string{{"repo", p.RepoID}, {"parent", p.ID}}
}

// CreateReview writes a review as events, in one correlation: a comment
// (30003) with an anchor for each inline comment, a comment for the body,
// then an approval (30004) of the head. It is not atomic: a failure part
// way returns the comments that the gateway admitted.
func (d *Driver) CreateReview(ctx context.Context, pr *forge.PullRequestDetails, req forge.CreateReviewRequest) (*forge.SubmitResult, error) {
	const op = "create_review"
	switch req.Event {
	case forge.SubmitDraft:
		return nil, d.unsupported(op, "sshadowforge has no draft review")
	case forge.SubmitRequestChanges:
		return nil, d.unsupported(op, "sshadowforge has no request for changes: comment, or leave the approval out")
	}
	p, err := payloadOf(pr)
	if err != nil {
		return nil, err
	}
	corr, err := uuid.NewV7()
	if err != nil {
		return nil, d.unsupported(op, err.Error())
	}
	res := &forge.SubmitResult{URL: prURL(pr.Repository, pr.Number), State: string(forge.ReviewCommented)}
	var written, succeeded []string
	for i, c := range req.Comments {
		tags := append(base(p), anchorTag(commentPath(c.Path, c.OldPath, c.Side), startOf(c.StartLine), c.Line, c.Side))
		acc, err := d.gw.submit(ctx, op, wire.NewEvent(wire.KindComment, tags, c.Body), corr.String())
		if err != nil {
			if i == 0 {
				return nil, err
			}
			res.Partial = &forge.PartialFailure{SucceededCommentIDs: succeeded, FailedAt: i, Cause: err}
			return res, nil
		}
		written, succeeded = append(written, acc.EventID), append(succeeded, c.CommentID)
		res.ReviewID = acc.EventID
	}
	if req.Body != "" {
		acc, err := d.gw.submit(ctx, op, wire.NewEvent(wire.KindComment, base(p), req.Body), corr.String())
		if err != nil {
			return nil, err
		}
		written, res.ReviewID = append(written, acc.EventID), acc.EventID
	}
	if req.Event == forge.SubmitApprove {
		head := req.CommitID
		if head == "" {
			head = pr.HeadSHA
		}
		tags := append(base(p), []string{"disposition", "approved"}, []string{"head", head})
		acc, err := d.gw.submit(ctx, op, wire.NewEvent(wire.KindDisposition, tags, ""), corr.String())
		if err != nil {
			return nil, err
		}
		res.ReviewID, res.State = acc.EventID, string(forge.ReviewApproved)
	}
	d.waitFor(ctx, p, written)
	return res, nil
}

func startOf(p *uint32) uint32 {
	if p == nil {
		return 0
	}
	return *p
}

// commentPath is the path of the side of a comment: a comment on the old
// side of a renamed file names the old path.
func commentPath(path string, oldPath *string, side forge.Side) string {
	if side == forge.SideOld && oldPath != nil && *oldPath != "" {
		return *oldPath
	}
	return path
}

// waitFor waits, with the bound WaitFor, until the threads of the pull
// request hold each id. The gateway admitted the events: a timeout is not an
// error, and a reload shows them later.
func (d *Driver) waitFor(ctx context.Context, p payload, ids []string) {
	if len(ids) == 0 {
		return
	}
	deadline := d.opts.Now().Add(d.opts.WaitFor)
	for d.opts.Now().Before(deadline) {
		var out struct {
			Threads []apiThread `json:"threads"`
		}
		if err := d.gw.get(ctx, "wait", "/v1/items/"+url.PathEscape(p.ID)+"/threads", &out); err == nil && holds(out.Threads, ids) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollEvery):
		}
	}
}

func holds(threads []apiThread, ids []string) bool {
	seen := map[string]bool{}
	for _, t := range threads {
		for _, c := range t.Comments {
			seen[c.ID] = true
		}
	}
	for _, id := range ids {
		if !seen[id] {
			return false
		}
	}
	return true
}

// ReplyToThread writes a comment (30003) that answers parentID, or the
// first comment of the thread.
func (d *Driver) ReplyToThread(ctx context.Context, pr *forge.PullRequestDetails, threadID, parentID, body string) (string, error) {
	p, err := payloadOf(pr)
	if err != nil {
		return "", err
	}
	to := parentID
	if to == "" {
		to = threadID
	}
	acc, err := d.gw.submit(ctx, "reply_to_thread", wire.NewEvent(wire.KindComment, append(base(p), []string{"reply_to", to}), body), "")
	if err != nil {
		return "", err
	}
	d.waitFor(ctx, p, []string{acc.EventID})
	return acc.EventID, nil
}

// ResolveOwnThread resolves an own thread. The thread of an own finding
// gets the form resolution for the head of pr, with the reply as its body:
// an agent has the relation agent, which writes advisories and not
// comments. The thread of an own comment gets a comment (30003) with the
// tag resolves and the reply as its body (ADR-0069 of the forge).
func (d *Driver) ResolveOwnThread(ctx context.Context, pr *forge.PullRequestDetails, threadID, reply string) (forge.ResolveOutcome, error) {
	const op = "resolve_thread"
	report, err := d.ListFindings(ctx, pr)
	if err != nil {
		return "", err
	}
	var f *forge.Finding
	for i := range report.Findings {
		if report.Findings[i].ID == threadID {
			f = &report.Findings[i]
		}
	}
	if f == nil {
		return d.resolvePersonThread(ctx, pr, threadID, reply)
	}
	if f.Form != forge.FormFinding {
		return "", d.unsupported(op, "sshadowforge resolves the thread of a finding, not of a "+f.Form)
	}
	meta, err := d.ReviewMetadata(ctx, pr)
	if err != nil {
		return "", err
	}
	if f.Subject != meta.ViewerLogin {
		return "", forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorForbidden,
			fmt.Errorf("the finding is of %s, not of %s", f.Subject, meta.ViewerLogin))
	}
	if closedStates[f.State] {
		return forge.ResolveAlreadyResolved, nil
	}
	_, err = d.PostAdvisory(ctx, pr, forge.Advisory{Form: forge.FormResolution, Confidence: "high",
		Basis: "the diff of " + short(pr.HeadSHA), Target: threadID, Head: pr.HeadSHA, Body: reply})
	if err != nil {
		return "", err
	}
	return forge.ResolveResolved, nil
}

// resolvePersonThread resolves the thread threadID that a comment of the
// viewer starts. The forge also lets the author of the pull request do it,
// but ResolveOwnThread closes only the threads of the viewer. A forge that
// gives a thread of a person no state does not know the tag resolves, so
// the driver refuses before it writes.
func (d *Driver) resolvePersonThread(ctx context.Context, pr *forge.PullRequestDetails, threadID, reply string) (forge.ResolveOutcome, error) {
	const op = "resolve_thread"
	p, err := payloadOf(pr)
	if err != nil {
		return "", err
	}
	threads, err := d.threadList(ctx, pr)
	if err != nil {
		return "", err
	}
	idx := slices.IndexFunc(threads, func(t apiThread) bool { return t.ID == threadID })
	if idx < 0 || len(threads[idx].Comments) == 0 || threads[idx].Comments[0].ID != threadID {
		return "", forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorNotFound,
			fmt.Errorf("no thread %s on the pull request", threadID))
	}
	t := threads[idx]
	if t.Comments[0].Kind != wire.KindComment {
		return "", d.unsupported(op, "sshadowforge resolves the thread of a comment or of a finding")
	}
	if t.State == "" {
		return "", d.unsupported(op, "this sshadowforge gives a thread of a person no state; it needs ADR-0069 of the forge")
	}
	meta, err := d.ReviewMetadata(ctx, pr)
	if err != nil {
		return "", err
	}
	if t.Comments[0].Subject != meta.ViewerLogin {
		return "", forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorForbidden,
			fmt.Errorf("the thread is of %s, not of %s", t.Comments[0].Subject, meta.ViewerLogin))
	}
	if t.State == stateResolved {
		return forge.ResolveAlreadyResolved, nil
	}
	acc, err := d.gw.submit(ctx, op, wire.NewEvent(wire.KindComment, append(base(p), []string{"resolves", threadID}), reply), "")
	if err != nil {
		return "", err
	}
	d.waitFor(ctx, p, []string{acc.EventID})
	return forge.ResolveResolved, nil
}

// PostAdvisory writes one advisory (30010). The gateway checks the
// contract and refuses a withdrawal or a resolution of another subject.
func (d *Driver) PostAdvisory(ctx context.Context, pr *forge.PullRequestDetails, a forge.Advisory) (string, error) {
	p, err := payloadOf(pr)
	if err != nil {
		return "", err
	}
	tags, err := advisoryTags(p, a)
	if err != nil {
		return "", forge.NewError(forgetypes.KindSshadowforge, "post_advisory", d.opts.Host, forge.ErrorValidation, err)
	}
	acc, err := d.gw.submit(ctx, "post_advisory", wire.NewEvent(wire.KindAdvisory, tags, a.Body), "")
	if err != nil {
		return "", err
	}
	if a.Form == forge.FormFinding || a.Form == forge.FormSummary {
		d.waitFor(ctx, p, []string{acc.EventID})
	}
	return acc.EventID, nil
}

// advisoryTags are the tags of each form, in the order of the contract.
func advisoryTags(p payload, a forge.Advisory) ([][]string, error) {
	tags := append(base(p), []string{"confidence", a.Confidence}, []string{"basis", a.Basis})
	switch a.Form {
	case forge.FormFinding:
		tags = append(tags, []string{"head", a.Head}, anchorTag(a.Path, a.StartLine, a.EndLine, a.Side),
			[]string{"severity", a.Severity}, []string{"category", a.Category}, []string{"fp", a.FP}, []string{"run", a.Run})
		if a.Supersedes != "" {
			tags = append(tags, []string{"supersedes", a.Supersedes})
		}
	case forge.FormSummary:
		tags = append(tags, []string{"head", a.Head}, []string{"run", a.Run}, []string{"verdict", a.Verdict},
			[]string{"risk", strconv.Itoa(a.Risk)})
	case forge.FormWithdrawal:
		tags = append(tags, []string{"withdraws", a.Target})
	case forge.FormResolution:
		tags = append(tags, []string{"resolves", a.Target}, []string{"head", a.Head})
	default:
		return nil, fmt.Errorf("the form of an advisory is finding, summary, withdrawal or resolution, not %q", a.Form)
	}
	return tags, nil
}

// Waive writes a waiver (30019) of a fingerprint, or of the review of a
// head when fp is "". The gateway refuses a waiver of the author of the
// pull request, and of a person who is not a maintainer.
func (d *Driver) Waive(ctx context.Context, pr *forge.PullRequestDetails, fp, head, reason string) (string, error) {
	const op = "waive"
	if (fp == "") == (head == "") || reason == "" {
		return "", forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorValidation,
			errors.New("a waiver names a fingerprint or a head, not both, and gives a reason"))
	}
	p, err := payloadOf(pr)
	if err != nil {
		return "", err
	}
	third := []string{"fp", fp}
	if head != "" {
		third = []string{"head", head}
	}
	acc, err := d.gw.submit(ctx, op, wire.NewEvent(wire.KindWaiver, append(base(p), third), reason), "")
	if err != nil {
		return "", err
	}
	return acc.EventID, nil
}
