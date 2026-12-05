package forge

import (
	"context"
	"time"
)

// Advisor is implemented by drivers whose forge stores structured findings
// of a review agent (ADR-0004): sshadowforge. Optional, like ThreadResolver;
// the other forges carry findings as comments with markers.
type Advisor interface {
	// ListFindings reads the findings, the summaries and the waivers of pr,
	// with their states for the head of pr.
	ListFindings(ctx context.Context, pr *PullRequestDetails) (*FindingReport, error)
	// PostAdvisory writes one advisory and returns its id.
	PostAdvisory(ctx context.Context, pr *PullRequestDetails, a Advisory) (string, error)
}

// AsAdvisor returns f's Advisor, looking beneath wrappers.
func AsAdvisor(f Forge) (Advisor, bool) { return unwrapAs[Advisor](f) }

// Waiver is implemented by drivers whose forge lets a maintainer waive a
// finding, or the review of one head, with a reason. Optional.
type Waiver interface {
	// Waive waives the fingerprint fp, or the review of head when fp is "",
	// on pr, and returns the id of the waiver.
	Waive(ctx context.Context, pr *PullRequestDetails, fp, head, reason string) (string, error)
}

// AsWaiver returns f's Waiver, looking beneath wrappers.
func AsWaiver(f Forge) (Waiver, bool) { return unwrapAs[Waiver](f) }

// The forms of an advisory.
const (
	FormFinding    = "finding"
	FormSummary    = "summary"
	FormWithdrawal = "withdrawal"
	FormResolution = "resolution"
)

// Advisory is one advisory of an agent. Which fields apply depends on Form:
//
//   - finding: Head, Path, StartLine, EndLine, Side, Severity, Category, FP,
//     Run, and optionally Supersedes.
//   - summary: Head, Run, Verdict ("clean" or "findings"), Risk (0 to 100).
//   - withdrawal: Target, the id of an own finding.
//   - resolution: Target and Head, the head that fixes it.
//
// Confidence ("high", "medium" or "low") and Basis (what the agent read)
// apply to each form.
type Advisory struct {
	Form       string `json:"form"`
	Confidence string `json:"confidence"`
	Basis      string `json:"basis"`
	Head       string `json:"head,omitempty"`
	Path       string `json:"path,omitempty"`
	StartLine  uint32 `json:"start_line,omitempty"`
	EndLine    uint32 `json:"end_line,omitempty"`
	Side       Side   `json:"side,omitempty"`
	Severity   string `json:"severity,omitempty"`
	Category   string `json:"category,omitempty"`
	FP         string `json:"fp,omitempty"`
	Run        string `json:"run,omitempty"`
	Supersedes string `json:"supersedes,omitempty"`
	Verdict    string `json:"verdict,omitempty"`
	Risk       int    `json:"risk,omitempty"`
	Target     string `json:"target,omitempty"`
	Body       string `json:"body"`
}

// Finding is a finding or a summary of an agent, as the forge reads it for
// one head. State is open, resolved, withdrawn, waived or outdated.
type Finding struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	Form      string    `json:"form"`
	Head      string    `json:"head"`
	Run       string    `json:"run"`
	Path      string    `json:"path,omitempty"`
	Start     uint32    `json:"start,omitempty"`
	End       uint32    `json:"end,omitempty"`
	Side      string    `json:"side,omitempty"`
	Severity  string    `json:"severity,omitempty"`
	Category  string    `json:"category,omitempty"`
	FP        string    `json:"fp,omitempty"`
	Verdict   string    `json:"verdict,omitempty"`
	Risk      int       `json:"risk,omitempty"`
	State     string    `json:"state"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	WaivedBy  string    `json:"waived_by,omitempty"`
}

// FindingWaiver is a waiver of a maintainer: of a fingerprint, or of the
// review of one head.
type FindingWaiver struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	FP        string    `json:"fp,omitempty"`
	Head      string    `json:"head,omitempty"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// FindingReport is the findings and the waivers of a pull request for one
// head.
type FindingReport struct {
	Head     string          `json:"head"`
	Findings []Finding       `json:"findings"`
	Waivers  []FindingWaiver `json:"waivers"`
}
