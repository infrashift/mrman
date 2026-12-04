// Package cli parses the mrman command line into a plain Args value.
//
// The command tree and flag semantics are ported from tuicr's clap definition
// (.reference/tuicr/src/cli.rs): the same TUI options are accepted at the root
// and on the tui/pr subcommands, review subcommands reject TUI options, and
// a hyphen-leading --revisions value is tolerated. A review-add comment that
// starts with "-" goes after the standard "--" terminator (see hyphen.go).
package cli

// Command identifies which top-level operation was requested.
type Command int

const (
	// CommandNone means no command ran (help or version was printed).
	CommandNone Command = iota
	// CommandTui opens the interactive review TUI (the default).
	CommandTui
	// CommandPr opens the TUI on a forge pull/merge request target.
	CommandPr
	// CommandReviewList lists persisted review sessions as JSON.
	CommandReviewList
	// CommandReviewAdd adds a comment to a session non-interactively.
	CommandReviewAdd
	// CommandReviewComments prints a session's comments as JSON.
	CommandReviewComments
	// CommandReviewWatch streams session changes as newline-delimited JSON.
	CommandReviewWatch
	// CommandReviewSubmit posts a review, behind the agent-submit grant.
	CommandReviewSubmit
	// CommandReviewThreads prints the PR's existing review threads as JSON.
	CommandReviewThreads
	// CommandReviewResolve resolves threads the token's identity started,
	// behind the same grant as a submit.
	CommandReviewResolve
	// CommandReviewReply answers in an existing thread, behind the same
	// grant as a submit.
	CommandReviewReply
	// CommandReviewEdit edits a pull-request-level comment the token's
	// identity wrote, behind the same grant as a submit.
	CommandReviewEdit
	// CommandReviewFindings prints the structured findings of the PR, on
	// a forge that has them (ADR-0004).
	CommandReviewFindings
	// CommandReviewAdvise writes one advisory of an agent, behind the grant.
	CommandReviewAdvise
	// CommandReviewWaive waives a finding or the review of a head, behind
	// the grant.
	CommandReviewWaive
	// CommandVersion prints the version line.
	CommandVersion
)

// TuiOptions carries every flag accepted by the TUI entrypoints. The zero
// value means "not set"; bools merge with OR and strings with later-wins, as
// in tuicr's TuiOptions::merge.
type TuiOptions struct {
	Revisions   string
	Theme       string
	Appearance  string
	Path        string
	WorkingTree bool
	File        string
	AllFiles    bool
	// Patch is a .patch, .diff or mbox artifact to review without a
	// repository; PatchStrip is how many leading path components to drop
	// from the paths it declares (0 means the -p1 convention).
	Patch string
	// VizziniReport is a Vizzini review report (pr-review --format json)
	// whose findings are shown on the diff and can be promoted to comments.
	VizziniReport string
	PatchStrip    int
	// DiffOld and DiffNew are the two paths of `mrman diff <old> <new>`,
	// empty unless that subcommand ran. They live here rather than beside
	// PrTarget so the subcommand can resolve to CommandTui and reuse the
	// ordinary ui.Run entry point.
	DiffOld string
	DiffNew string
	Stdout  bool
	RepoURL string
	Forge   string
	// JSON opens a pull-request session headlessly and prints it, instead
	// of launching the TUI.
	JSON bool
	// AutoSet records that --auto was given; GrantedEvents is what it
	// authorizes. Kept separate so "flag absent" and "flag present but
	// granting nothing" cannot be confused.
	AutoSet       bool
	GrantedEvents []string
}

// ReviewOptions carries the flags of the review subcommands.
type ReviewOptions struct {
	Repo       string
	All        bool
	Session    string
	Input      string
	Type       string
	TargetFile string
	Line       uint32
	EndLine    uint32
	Side       string
	Username   string
	Comment    string
	// Event is the submit event for `review submit`.
	Event string
	// GrantPolicy, GrantNamespace and Garmr authorize `review submit` by a
	// committed garmr policy instead of a human grant (Vizzini ADR-0016);
	// RunID and Agent identify the caller's run for it and the audit.
	GrantPolicy    string
	GrantNamespace string
	Garmr          string
	RunID          string
	Agent          string
	// ThreadIDs and Reply drive `review resolve`; ThreadIDs[0], ParentID
	// and Comment drive `review reply`.
	ThreadIDs []string
	Reply     string
	ParentID  string
	// SummaryID and Comment drive `review edit`.
	SummaryID string
	// FP, Head and Reason drive `review waive`; Input drives `review
	// advise` (a JSON advisory).
	FP     string
	Head   string
	Reason string
	// Findings makes `review threads` print the findings view (Vizzini
	// ISSUE-027): vizzini-bot's threads, decoded.
	Findings bool
	// TimeoutSeconds and IntervalMS bound `review watch`; Since resumes it.
	TimeoutSeconds int
	IntervalMS     int
	Since          string
}

// Args is the fully parsed command line handed to main for dispatch.
type Args struct {
	Command  Command
	Tui      TuiOptions
	PrTarget string
	Review   ReviewOptions
}
