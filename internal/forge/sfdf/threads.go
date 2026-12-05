package sfdf

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/sfdf/wire"
)

var (
	_ forge.Advisor = (*Driver)(nil)
	_ forge.Waiver  = (*Driver)(nil)
)

// stateResolved is the state of a resolved thread of a person.
const stateResolved = "resolved"

// The states of a finding that close its thread.
var closedStates = map[string]bool{"resolved": true, "withdrawn": true, "waived": true}

// ListFindings reads the findings and the waivers of a pull request, with
// their states for its head.
func (d *Driver) ListFindings(ctx context.Context, pr *forge.PullRequestDetails) (*forge.FindingReport, error) {
	p, err := payloadOf(pr)
	if err != nil {
		return nil, err
	}
	path := "/v1/items/" + url.PathEscape(p.ID) + "/findings"
	if pr.HeadSHA != "" {
		path += "?head=" + url.QueryEscape(pr.HeadSHA)
	}
	var out forge.FindingReport
	if err = d.gw.get(ctx, "list_findings", path, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// threadList reads the threads of a pull request.
func (d *Driver) threadList(ctx context.Context, pr *forge.PullRequestDetails) ([]apiThread, error) {
	p, err := payloadOf(pr)
	if err != nil {
		return nil, err
	}
	var out struct {
		Threads []apiThread `json:"threads"`
	}
	if err = d.gw.get(ctx, "list_review_threads", "/v1/items/"+url.PathEscape(p.ID)+"/threads", &out); err != nil {
		return nil, err
	}
	return out.Threads, nil
}

func (d *Driver) threads(ctx context.Context, pr *forge.PullRequestDetails) ([]apiThread, map[string]forge.Finding, error) {
	threads, err := d.threadList(ctx, pr)
	if err != nil {
		return nil, nil, err
	}
	fs, err := d.ListFindings(ctx, pr)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]forge.Finding, len(fs.Findings))
	for _, f := range fs.Findings {
		byID[f.ID] = f
	}
	return threads, byID, nil
}

// silent tells if c only changed the state of its thread: an action with
// no reply. The lists leave it out, as the other forges show no comment
// for a resolution.
func silent(c apiComment) bool {
	return c.Action != "" && strings.TrimSpace(c.Body) == ""
}

// ListReviewThreads returns the threads with an anchor. A thread of a
// finding shows its severity; it is resolved when its agent resolved or
// withdrew it or a maintainer waived it, and outdated on an older head. A
// thread of a person has the state that the forge gives it (ADR-0069 of
// the forge): an author of the thread or of the pull request resolves it.
func (d *Driver) ListReviewThreads(ctx context.Context, pr *forge.PullRequestDetails) ([]forge.RemoteReviewThread, error) {
	threads, findings, err := d.threads(ctx, pr)
	if err != nil {
		return nil, err
	}
	var out []forge.RemoteReviewThread
	for _, t := range threads {
		if t.Anchor == nil || len(t.Comments) == 0 {
			continue
		}
		end := t.Anchor.End
		rt := forge.RemoteReviewThread{ID: t.ID, Path: t.Anchor.Path, Line: &end, Side: forge.SideNew}
		if t.Anchor.Side == sideOld {
			rt.Side = forge.SideOld
		}
		if t.Anchor.Start != t.Anchor.End {
			start := t.Anchor.Start
			rt.StartLine = &start
		}
		if f, ok := findings[t.ID]; ok {
			rt.IsResolved = closedStates[f.State]
			rt.IsOutdated = f.State == "outdated"
			if rt.IsResolved {
				rt.Disposition = f.State
			}
		} else {
			rt.IsResolved = t.State == stateResolved
		}
		for _, c := range t.Comments {
			if !silent(c) {
				rt.Comments = append(rt.Comments, comment(c, findings))
			}
		}
		out = append(out, rt)
	}
	return out, nil
}

// ListReviewSummaries returns the comments with no anchor and the
// summaries of agents, in the order of the log.
func (d *Driver) ListReviewSummaries(ctx context.Context, pr *forge.PullRequestDetails) ([]forge.RemoteReviewSummary, error) {
	threads, findings, err := d.threads(ctx, pr)
	if err != nil {
		return nil, err
	}
	var out []forge.RemoteReviewSummary
	for _, t := range threads {
		if t.Anchor != nil {
			continue
		}
		for _, c := range t.Comments {
			if silent(c) {
				continue
			}
			rc := comment(c, findings)
			out = append(out, forge.RemoteReviewSummary{ID: rc.ID, Author: rc.Author, Body: rc.Body,
				State: forge.ReviewCommented, CreatedAt: rc.CreatedAt})
		}
	}
	return out, nil
}

// comment maps a comment of a thread. An advisory starts with its
// severity, category and fingerprint, or its verdict for a summary.
func comment(c apiComment, findings map[string]forge.Finding) forge.RemoteReviewComment {
	created := c.CreatedAt
	body := c.Body
	if f, ok := findings[c.ID]; ok && c.Kind == wire.KindAdvisory {
		switch {
		case f.Form == formSummary:
			body = fmt.Sprintf("**Review summary** (%s, risk %d)\n\n%s", f.Verdict, f.Risk, body)
		case f.Severity != "":
			body = fmt.Sprintf("**[%s · %s]** `%s` (%s)\n\n%s", f.Severity, f.Category, f.FP, f.State, body)
		}
	}
	return forge.RemoteReviewComment{ID: c.ID, Author: c.Subject, Body: body, CreatedAt: &created, InReplyTo: c.ReplyTo}
}

// ReviewMetadata names the viewer. The read model does not give the head
// of each approval, so "commits since my last review" is not available.
func (d *Driver) ReviewMetadata(ctx context.Context, _ *forge.PullRequestDetails) (*forge.ReviewMetadata, error) {
	var who struct {
		Subject string `json:"subject"`
	}
	if err := d.gw.get(ctx, "review_metadata", "/v1/whoami", &who); err != nil {
		return nil, err
	}
	return &forge.ReviewMetadata{ViewerLogin: who.Subject}, nil
}
