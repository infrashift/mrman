// advisory.go is the CLI of structured findings (mrman ADR-0004): `review
// findings` reads them, `review advise` writes an advisory of an agent, and
// `review waive` waives a finding or the review of a head. The writes sit
// behind the same interlock as a submit. On a forge without the optional
// interfaces (all but sshadowforge), each command fails as unsupported.

package agentsubmit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/persistence"
	"github.com/infrashift/mrman/internal/reviewcli"
)

// adviseEvent and waiveEvent are the grant and policy events.
const (
	adviseEvent = "advise"
	waiveEvent  = "waive"
)

// ForgeFindingsOutput is what `review findings` prints. Viewer is the
// subject the credentials of mrman act as, so an agent can tell its own
// findings from those of others.
type ForgeFindingsOutput struct {
	PR     string `json:"pr"`
	Viewer string `json:"viewer"`
	*forge.FindingReport
}

// ForgeFindings prints the structured findings of the session's PR. It only
// reads.
func ForgeFindings(store *persistence.Store, opts reviewcli.Options, out io.Writer) error {
	path, err := reviewcli.ResolveSessionPath(store, opts.Repo, opts.Session)
	if err != nil {
		return err
	}
	backend, details, pr, err := prForSession(store, path, opts.Session)
	if err != nil {
		return err
	}
	advisor, ok := forge.AsAdvisor(backend)
	if !ok {
		return unsupportedAdvisory(backend)
	}
	report, err := advisor.ListFindings(context.Background(), details)
	if err != nil {
		return err
	}
	meta, err := backend.ReviewMetadata(context.Background(), details)
	if err != nil {
		return err
	}
	if report.Findings == nil {
		report.Findings = []forge.Finding{}
	}
	if report.Waivers == nil {
		report.Waivers = []forge.FindingWaiver{}
	}
	return json.NewEncoder(out).Encode(ForgeFindingsOutput{PR: pr, Viewer: meta.ViewerLogin, FindingReport: report})
}

func unsupportedAdvisory(backend forge.Forge) error {
	return fmt.Errorf("%s: structured findings are not supported on this forge; vizzini-bot writes comments with markers there", backend.ID())
}

// AdviseOptions configures `review advise`.
type AdviseOptions struct {
	// Options carries the session and the grant settings (Event is ignored).
	Options
	// Advisory is the JSON of a forge.Advisory.
	Advisory []byte
}

// AdviseOutput is what `review advise` prints for one advisory.
type AdviseOutput struct {
	ID            string               `json:"id"`
	Form          string               `json:"form"`
	Authorization *AuthorizationRecord `json:"authorization,omitempty"`
}

// AdviseListOutput is what `review advise` prints for a list. Posted holds
// the advisories written, in order. When one fails, FailedAt is its index,
// Error says why, and the advisories after it are not written.
type AdviseListOutput struct {
	Posted        []AdviseOutput       `json:"posted"`
	FailedAt      *int                 `json:"failed_at,omitempty"`
	Error         string               `json:"error,omitempty"`
	Authorization *AuthorizationRecord `json:"authorization,omitempty"`
}

// MaxAdvisories bounds the advisories of one `review advise`.
const MaxAdvisories = 500

// ErrPartialAdvise reports a list that was written only in part.
var ErrPartialAdvise = errors.New("review advise: the list was written only in part")

// parseAdvisories reads one advisory or a JSON array of them. list is true
// for an array.
func parseAdvisories(data []byte) (all []forge.Advisory, list bool, err error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		list = true
		if err := json.Unmarshal(trimmed, &all); err != nil {
			return nil, true, fmt.Errorf("the advisories are not a JSON array of advisories: %w", err)
		}
		if len(all) == 0 || len(all) > MaxAdvisories {
			return nil, true, fmt.Errorf("a list holds 1 to %d advisories, not %d", MaxAdvisories, len(all))
		}
	} else {
		var a forge.Advisory
		if err := json.Unmarshal(trimmed, &a); err != nil {
			return nil, false, fmt.Errorf("the advisory is not JSON: %w", err)
		}
		all = []forge.Advisory{a}
	}
	for i := range all {
		if all[i].Form == "" {
			return nil, list, fmt.Errorf("advisory %d has no form: finding, summary, withdrawal or resolution", i)
		}
	}
	return all, list, nil
}

// Advise writes one advisory, or a list of them in order, to the session's
// PR, behind the interlock (event advise). A list is authorized once, with
// comments counting its advisories. The forge checks the contract, and
// refuses a withdrawal or a resolution of an advisory of another subject.
func Advise(store *persistence.Store, opts AdviseOptions, out io.Writer) error {
	all, list, err := parseAdvisories(opts.Advisory)
	if err != nil {
		return err
	}
	backend, details, pr, path, err := grantedPR(store, &opts.Options, adviseEvent)
	if err != nil {
		return err
	}
	advisor, ok := forge.AsAdvisor(backend)
	if !ok {
		return unsupportedAdvisory(backend)
	}
	var auth *AuthorizationRecord
	if opts.GrantPolicy != "" {
		if auth, err = authorizeAction(&opts.Options, adviseEvent, backend, details, pr, path, len(all)); err != nil {
			return err
		}
	}
	if !list {
		id, err := advisor.PostAdvisory(context.Background(), details, all[0])
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(AdviseOutput{ID: id, Form: all[0].Form, Authorization: auth})
	}
	output := AdviseListOutput{Posted: make([]AdviseOutput, 0, len(all)), Authorization: auth}
	for i := range all {
		id, err := advisor.PostAdvisory(context.Background(), details, all[i])
		if err != nil {
			output.FailedAt, output.Error = &i, err.Error()
			break
		}
		output.Posted = append(output.Posted, AdviseOutput{ID: id, Form: all[i].Form})
	}
	if err := json.NewEncoder(out).Encode(output); err != nil {
		return err
	}
	if output.FailedAt != nil {
		return fmt.Errorf("%w: %d of %d written; advisory %d: %s", ErrPartialAdvise, len(output.Posted), len(all), *output.FailedAt, output.Error)
	}
	return nil
}

// WaiveOptions configures `review waive`.
type WaiveOptions struct {
	// Options carries the session and the grant settings (Event is ignored).
	Options
	// FP or Head names what to waive; Reason says why.
	FP, Head, Reason string
}

// WaiveOutput is what `review waive` prints.
type WaiveOutput struct {
	ID            string               `json:"id"`
	Authorization *AuthorizationRecord `json:"authorization,omitempty"`
}

// Waive waives a finding or the review of a head on the session's PR,
// behind the interlock (event waive). The forge refuses the author of the
// pull request and a person who is not a maintainer.
func Waive(store *persistence.Store, opts WaiveOptions, out io.Writer) error {
	if (opts.FP == "") == (opts.Head == "") || opts.Reason == "" {
		return errors.New("give one of --fp and --head, and --reason")
	}
	backend, details, pr, path, err := grantedPR(store, &opts.Options, waiveEvent)
	if err != nil {
		return err
	}
	waiver, ok := forge.AsWaiver(backend)
	if !ok {
		return unsupportedAdvisory(backend)
	}
	var output WaiveOutput
	if opts.GrantPolicy != "" {
		if output.Authorization, err = authorizeAction(&opts.Options, waiveEvent, backend, details, pr, path, 1); err != nil {
			return err
		}
	}
	if output.ID, err = waiver.Waive(context.Background(), details, opts.FP, opts.Head, opts.Reason); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(output)
}

// grantedPR resolves the session, checks the human grant of event (when no
// policy is given) and opens the PR.
func grantedPR(store *persistence.Store, opts *Options, event string) (forge.Forge, *forge.PullRequestDetails, string, string, error) {
	path, err := reviewcli.ResolveSessionPath(store, opts.Repo, opts.Session)
	if err != nil {
		return nil, nil, "", "", err
	}
	if opts.GrantPolicy == "" {
		granted, reason, gerr := store.AgentSubmitGrant(path, event)
		if gerr != nil {
			return nil, nil, "", "", gerr
		}
		if reason != persistence.GrantOK {
			return nil, nil, "", "", denial(reason, event, granted)
		}
	}
	backend, details, pr, err := prForSession(store, path, opts.Session)
	return backend, details, pr, path, err
}
