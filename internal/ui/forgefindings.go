// forgefindings.go shows the structured findings of a forge that has them
// (sshadowforge, mrman ADR-0004) in the view of a Vizzini report, and waives
// one with :waive <reason>.

package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/infrashift/mrman/internal/app"
	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/input"
	"github.com/infrashift/mrman/internal/risk"
)

// forgeTimeout bounds one call of the forge from a command of the TUI.
const forgeTimeout = 15 * time.Second

// forgeReport converts the findings of the forge into a report: each open
// or waived finding on the new side, with its state and fingerprint, and the
// summaries and the waivers of the head as the summary. It returns the
// fingerprints by index, and the count of findings on the old side, which
// the view cannot mark.
func forgeReport(rep *forge.FindingReport) (*risk.Report, []string, int) {
	r := &risk.Report{Findings: []risk.Finding{}}
	fps := []string{}
	reasons := map[string]string{}
	var summary []string
	oldSide := 0
	for _, w := range rep.Waivers {
		if w.FP != "" {
			reasons[w.FP] = w.Subject + ": " + w.Reason
		} else {
			summary = append(summary, fmt.Sprintf("The review of %s is waived by %s: %s", short(w.Head), w.Subject, w.Reason))
		}
	}
	for _, f := range rep.Findings {
		switch {
		case f.Head != rep.Head:
			// A finding or a summary of an earlier head is outdated, and its
			// lines are those of that head: not this diff.
		case f.Form == forge.FormSummary:
			summary = append(summary, fmt.Sprintf("%s · verdict %s · risk %d · %s", f.Subject, f.Verdict, f.Risk, f.Body))
			r.RiskScore = max(r.RiskScore, f.Risk)
		case f.Form != forge.FormFinding:
		case f.Side == "old":
			oldSide++
		default:
			r.Findings = append(r.Findings, forgeFinding(f, reasons[f.FP]))
			fps = append(fps, f.FP)
		}
	}
	r.Summary = strings.Join(summary, "\n")
	return r, fps, oldSide
}

func forgeFinding(f forge.Finding, waiver string) risk.Finding {
	start := f.Start
	if start == 0 {
		start = f.End
	}
	title := f.State
	if f.WaivedBy != "" {
		title = "waived by " + f.WaivedBy
	}
	body := f.Body
	if waiver != "" {
		body += "\n\nWaived by " + waiver
	}
	sev := f.Severity
	if sev != "" {
		sev = strings.ToUpper(sev[:1]) + sev[1:]
	}
	return risk.Finding{File: f.Path, StartLine: int(start), EndLine: int(f.End), Severity: sev, Category: f.Category,
		Title: title + " · " + f.Subject, Body: body,
		Citations: []string{"fp " + f.FP, "finding " + f.ID, "head " + short(f.Head)}}
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// forgeFindingsMsg carries the findings of the forge for one head.
type forgeFindingsMsg struct {
	Head   string
	Report *forge.FindingReport
	Err    error
}

// loadForgeFindings fetches the findings of the head, when the forge has
// them and no report file was given (a report file wins). It runs on each
// open and reload of a pull request, with the threads.
func (m *Model) loadForgeFindings() tea.Cmd {
	a := m.App
	if a.Pr == nil || a.Pr.Details == nil || (a.Vizzini != nil && a.Vizzini.FPs == nil) {
		return nil
	}
	advisor, ok := forge.AsAdvisor(a.Pr.Backend)
	if !ok {
		return nil
	}
	details := a.Pr.Details
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), forgeTimeout)
		defer cancel()
		rep, err := advisor.ListFindings(ctx, details)
		return forgeFindingsMsg{Head: details.HeadSHA, Report: rep, Err: err}
	}
}

// handleForgeFindings shows the findings, unless the pull request moved to
// another head since the fetch.
func (m *Model) handleForgeFindings(msg forgeFindingsMsg) {
	a := m.App
	if a.Pr == nil || a.Pr.Details == nil || a.Pr.Details.HeadSHA != msg.Head {
		return
	}
	for _, w := range applyForgeReport(a, msg.Report, msg.Err) {
		a.SetWarning(w)
	}
	a.RebuildAnnotations()
	m.syncViewport()
}

// applyForgeReport loads a fetched report. It returns the warnings.
func applyForgeReport(a *app.App, rep *forge.FindingReport, err error) []string {
	if err != nil {
		return []string{"Findings of the forge not loaded: " + err.Error()}
	}
	r, fps, oldSide := forgeReport(rep)
	a.LoadForgeFindings(r, fps)
	var warnings []string
	if oldSide > 0 {
		warnings = append(warnings, strconv.Itoa(oldSide)+" finding(s) of the forge are on the old side; `mrman review findings` lists them")
	}
	return append(warnings, vizziniWarnings(a.Vizzini)...)
}

// waiveFinding is :waive <reason>: a waiver of the fingerprint of the most
// severe finding of the forge at the cursor. The forge refuses it unless the
// user is a maintainer and is not the author.
func waiveFinding(m *Model, cmd input.Command) bool {
	a := m.App
	if a.Pr == nil {
		a.SetError(":waive needs a pull request")
		return false
	}
	waiver, ok := forge.AsWaiver(a.Pr.Backend)
	if !ok {
		a.SetError(":waive needs a forge with findings (sshadowforge)")
		return false
	}
	if cmd.Arg == "" {
		a.SetError("Give a reason: :waive <reason>")
		return false
	}
	idx, fp, ok := a.FindingAtCursor()
	if !ok {
		a.SetError("No finding of the forge at the cursor (F jumps to the next)")
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), forgeTimeout)
	defer cancel()
	if _, err := waiver.Waive(ctx, a.Pr.Details, fp, "", cmd.Arg); err != nil {
		a.SetError("Waiver refused: " + err.Error())
		return false
	}
	f := &a.Vizzini.Report.Findings[idx]
	f.Title = "waived by you · " + f.Title
	a.SetMessage("Waived " + fp + " (the forge records the waiver; :e reloads)")
	return false
}
