package forge

// Capabilities declares what a forge driver supports so the app can gate
// commands and views before any network call, replacing silent defaults
// with an explicit, honest matrix per forge. `mrman pr --json` prints it,
// so an agent such as vizzini-bot picks its behaviour by capability rather
// than by the shape of a URL.
type Capabilities struct {
	// DraftReviews means the forge holds a server-side pending review.
	DraftReviews bool `json:"draft_reviews"`
	// Approve means the forge supports an approval review event.
	Approve bool `json:"approve"`
	// RequestChanges means the forge supports a changes-requested event.
	RequestChanges bool `json:"request_changes"`
	// ReviewSummaries means the forge has a review object whose body is
	// distinct from its threads. The app asks every driver for summaries
	// regardless: a forge without review objects returns its general,
	// file-less discussions there instead.
	ReviewSummaries bool `json:"review_summaries"`
	// ReviewThreads means the forge exposes discussion threads.
	ReviewThreads bool `json:"review_threads"`
	// ThreadResolution means the resolved state is faithfully exposed
	// (false when approximated).
	ThreadResolution bool `json:"thread_resolution"`
	// ThreadOutdated means outdated detection is faithful (false when
	// approximated).
	ThreadOutdated bool `json:"thread_outdated"`
	// MultiLineComments means inline comments can span line ranges;
	// false triggers the submit.DowngradeMultiline pass.
	MultiLineComments bool `json:"multi_line_comments"`
	// CommitRangeDiff means the forge serves a diff for a commit range.
	// Without it the commit strip still shows, but narrowing to a range
	// keeps the whole merge request's diff and says so.
	CommitRangeDiff bool `json:"commit_range_diff"`
	// ReviewRequestedFilter means listing can filter to review-requested
	// pull requests.
	ReviewRequestedFilter bool `json:"review_requested_filter"`
	// AtomicSubmit means reviews post in one request; false means an
	// N+1 sequence that can partially fail (drives progress UI and
	// PartialFailure handling).
	AtomicSubmit bool `json:"atomic_submit"`
	// CommitScopedReviews means review records carry commit OIDs, so
	// "commits since my last review" works.
	CommitScopedReviews bool `json:"commit_scoped_reviews"`
	// StructuredFindings means the forge keeps the findings of an agent as
	// data (forge.Advisor and forge.Waiver): sshadowforge.
	StructuredFindings bool `json:"structured_findings"`
	// ThreadDispositions means a resolved thread says why it was resolved
	// (won't fix, by design): Azure DevOps.
	ThreadDispositions bool `json:"thread_dispositions"`
	// SummaryThreads means a pull-request-level comment is a thread that
	// starts active, so a branch policy that requires each comment resolved
	// blocks on it until it is resolved: Azure DevOps.
	SummaryThreads bool `json:"summary_threads"`
}
