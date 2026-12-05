package sfdf

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/forgetypes"
	"github.com/infrashift/mrman/internal/model"
	"github.com/infrashift/mrman/internal/vcs"
)

// The forms and the kinds that the threads hold.
const (
	formSummary = "summary"
	sideOld     = "old"
)

func (d *Driver) summary(repo forgetypes.Repository, p apiPull) forge.PullRequestSummary {
	created := p.CreatedAt
	return forge.PullRequestSummary{
		Repository: repo, Number: p.Number, Title: p.Title, Author: p.Author,
		HeadRefName: p.HeadRef, BaseRefName: p.BaseRef, UpdatedAt: &created,
		URL: prURL(repo, p.Number), State: p.Status,
	}
}

// ListPullRequests lists the open pull requests of a repository, the
// highest number first, in one page. The forge has no filter of the review
// requests of a person.
func (d *Driver) ListPullRequests(ctx context.Context, q forge.ListQuery) (*forge.PullRequestPage, error) {
	id, err := d.gw.repoID(ctx, q.Repository.Name)
	if err != nil {
		return nil, err
	}
	var out struct {
		Pulls []apiPull `json:"pulls"`
	}
	if err = d.gw.get(ctx, "list_pull_requests", "/v1/repos/"+url.PathEscape(id)+"/pulls?status=open", &out); err != nil {
		return nil, err
	}
	page := &forge.PullRequestPage{Items: make([]forge.PullRequestSummary, 0, len(out.Pulls))}
	for _, p := range out.Pulls {
		page.Items = append(page.Items, d.summary(q.Repository, p))
	}
	return page, nil
}

// GetPullRequest reads a pull request by number, fetches the mirror and
// reads its commits there: the read model names only the branches.
func (d *Driver) GetPullRequest(ctx context.Context, target forge.Target) (*forge.PullRequestDetails, error) {
	const op = "get_pull_request"
	if target.Repository == nil {
		return nil, forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorValidation,
			fmt.Errorf("%q names no repository", target.Original))
	}
	repo := *target.Repository
	id, err := d.gw.repoID(ctx, repo.Name)
	if err != nil {
		return nil, err
	}
	var p apiPull
	if err = d.gw.get(ctx, op, fmt.Sprintf("/v1/repos/%s/pulls/%d", url.PathEscape(id), target.Number), &p); err != nil {
		return nil, err
	}
	det := &forge.PullRequestDetails{PullRequestSummary: d.summary(repo, p), Body: p.Body,
		ForgePayload: payload{ID: p.ID, RepoID: id, BaseRef: p.BaseRef, HeadRef: p.HeadRef}.raw()}
	switch p.Status {
	case "merged":
		// The read model has no time of the merge; the time of the pull
		// request marks it read-only.
		det.MergedAt = &p.CreatedAt
	case "closed":
		det.Closed = true
	}
	if err = d.commitsOf(repo, det); err != nil {
		return nil, err
	}
	return det, nil
}

// commitsOf sets HeadSHA and BaseSHA from the mirror. The base is the fork
// point of the head, so the old side of the diff is the base of the files.
func (d *Driver) commitsOf(repo forgetypes.Repository, det *forge.PullRequestDetails) error {
	const op = "fetch"
	m, err := d.mirrorOf(repo)
	if err != nil {
		return err
	}
	if err = m.sync(); err != nil {
		return d.gitErr(op, err)
	}
	det.HeadSHA = m.branch(det.HeadRefName)
	base := m.branch(det.BaseRefName)
	if det.HeadSHA == "" || base == "" {
		if det.IsReadOnly() {
			return nil
		}
		return forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorNotFound,
			fmt.Errorf("sfd-gitd has no branch %q or %q", det.HeadRefName, det.BaseRefName))
	}
	if det.BaseSHA, err = m.mergeBase(base, det.HeadSHA); err != nil {
		return d.gitErr(op, err)
	}
	return nil
}

// GetDiff is the diff from the fork point to the head.
func (d *Driver) GetDiff(ctx context.Context, pr *forge.PullRequestDetails) (string, error) {
	return d.GetCommitRangeDiff(ctx, pr, pr.BaseSHA, pr.HeadSHA)
}

// GetCommitRangeDiff is the diff between two commits of the pull request.
func (d *Driver) GetCommitRangeDiff(_ context.Context, pr *forge.PullRequestDetails, startSHA, endSHA string) (string, error) {
	m, err := d.mirrorOf(pr.Repository)
	if err != nil {
		return "", err
	}
	out, err := m.diff(startSHA, endSHA)
	if err != nil {
		return "", d.gitErr("get_diff", err)
	}
	return out, nil
}

// ListCommits lists the commits of the pull request, oldest first.
func (d *Driver) ListCommits(_ context.Context, pr *forge.PullRequestDetails) ([]forge.Commit, error) {
	m, err := d.mirrorOf(pr.Repository)
	if err != nil {
		return nil, err
	}
	out, err := m.commits(pr.BaseSHA, pr.HeadSHA)
	if err != nil {
		return nil, d.gitErr("list_commits", err)
	}
	return out, nil
}

// FetchFileLines reads lines of a file at a side of the pull request.
func (d *Driver) FetchFileLines(_ context.Context, req forge.FileLinesRequest) ([]model.DiffLine, error) {
	if req.StartLine == 0 || req.StartLine > req.EndLine {
		return nil, nil
	}
	content, err := d.file(req)
	if err != nil {
		return nil, err
	}
	return vcs.SliceContextLines(content, req.StartLine, req.EndLine), nil
}

// FileLineCount counts the lines of a file at a side of the pull request.
func (d *Driver) FileLineCount(_ context.Context, req forge.FileLinesRequest) (int, error) {
	content, err := d.file(req)
	if err != nil {
		return 0, err
	}
	if content == "" {
		return 0, nil
	}
	n := strings.Count(content, "\n")
	if !strings.HasSuffix(content, "\n") {
		n++
	}
	return n, nil
}

func (d *Driver) file(req forge.FileLinesRequest) (string, error) {
	m, err := d.mirrorOf(req.Repository)
	if err != nil {
		return "", err
	}
	out, err := m.show(req.SHA(), req.Path)
	if err != nil {
		return "", forge.NewError(forgetypes.KindSshadowforge, "fetch_file_lines", d.opts.Host, forge.ErrorNotFound, err)
	}
	return out, nil
}
