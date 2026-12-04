// advisory.go is the CLI of structured findings (mrman ADR-0004): `review
// findings` reads them, `review advise` writes an advisory of an agent, and
// `review waive` waives a finding or the review of a head. The writes sit
// behind the same interlock as a submit. On a forge without the optional
// interfaces (all but sshadowforge), each command fails as unsupported.

package agentsubmit

import (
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

// ForgeFindingsOutput is what `review findings` prints.
type ForgeFindingsOutput struct {
	PR string `json:"pr"`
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
	if report.Findings == nil {
		report.Findings = []forge.Finding{}
	}
	if report.Waivers == nil {
		report.Waivers = []forge.FindingWaiver{}
	}
	return json.NewEncoder(out).Encode(ForgeFindingsOutput{PR: pr, FindingReport: report})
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

// AdviseOutput is what `review advise` prints.
type AdviseOutput struct {
	ID            string               `json:"id"`
	Form          string               `json:"form"`
	Authorization *AuthorizationRecord `json:"authorization,omitempty"`
}

// Advise writes one advisory to the session's PR, behind the interlock
// (event advise). The forge checks the contract, and refuses a withdrawal or
// a resolution of an advisory of another subject.
func Advise(store *persistence.Store, opts AdviseOptions, out io.Writer) error {
	var a forge.Advisory
	if err := json.Unmarshal(opts.Advisory, &a); err != nil {
		return fmt.Errorf("the advisory is not JSON: %w", err)
	}
	if a.Form == "" {
		return errors.New("the advisory has no form: finding, summary, withdrawal or resolution")
	}
	backend, details, pr, path, err := grantedPR(store, &opts.Options, adviseEvent)
	if err != nil {
		return err
	}
	advisor, ok := forge.AsAdvisor(backend)
	if !ok {
		return unsupportedAdvisory(backend)
	}
	output := AdviseOutput{Form: a.Form}
	if opts.GrantPolicy != "" {
		if output.Authorization, err = authorizeAction(&opts.Options, adviseEvent, backend, details, pr, path, 1); err != nil {
			return err
		}
	}
	if output.ID, err = advisor.PostAdvisory(context.Background(), details, a); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(output)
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
