package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/infrashift/mrman/internal/app"
	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/input"
)

// advisorUIForge is the UI fake with findings and waivers.
type advisorUIForge struct {
	*uiFakeForge
	report  *forge.FindingReport
	listErr error
	waived  [][2]string
	waveErr error
}

func (f *advisorUIForge) ListFindings(context.Context, *forge.PullRequestDetails) (*forge.FindingReport, error) {
	return f.report, f.listErr
}

func (f *advisorUIForge) PostAdvisory(context.Context, *forge.PullRequestDetails, forge.Advisory) (string, error) {
	return "", nil
}

func (f *advisorUIForge) Waive(_ context.Context, _ *forge.PullRequestDetails, fp, _, reason string) (string, error) {
	f.waived = append(f.waived, [2]string{fp, reason})
	return "w1", f.waveErr
}

func sampleForgeReport() *forge.FindingReport {
	return &forge.FindingReport{Head: "headsha", Findings: []forge.Finding{
		{ID: "f1", Subject: "acp/agent:vizzini-bot", Form: forge.FormFinding, Head: "headsha", Path: "src/x.go", Start: 2, End: 3,
			Side: "new", Severity: "critical", Category: "Security", FP: "v1:aa", State: "open", Body: "a magic \x1b[31mnumber"},
		{ID: "f2", Form: forge.FormFinding, Head: "headsha", Path: "src/x.go", End: 1, Side: "new", Severity: "minor", FP: "v1:bb",
			State: "open", WaivedBy: "forge/user:ana"},
		{ID: "f3", Form: forge.FormFinding, Head: "headsha", Path: "src/x.go", End: 1, Side: "old", FP: "v1:cc"},
		{ID: "s1", Subject: "acp/agent:vizzini-bot", Form: forge.FormSummary, Head: "headsha", Verdict: "blocking", Risk: 71, Body: "one problem"},
		{ID: "f4", Form: forge.FormFinding, Head: "older", Path: "src/x.go", End: 3, Side: "new", Severity: "critical", FP: "v1:dd", State: "outdated"},
		{ID: "s0", Form: forge.FormSummary, Head: "older", Verdict: "findings", Risk: 99, Body: "the review of an older head"},
		{ID: "x", Form: "withdrawal"},
	}, Waivers: []forge.FindingWaiver{
		{Subject: "forge/user:ana", FP: "v1:bb", Reason: "a test value"},
		{Subject: "forge/user:ana", Head: "0123456789abcdef", Reason: "a hotfix"},
	}}
}

func TestTheReportOfTheForge(t *testing.T) {
	r, fps, oldSide := forgeReport(sampleForgeReport())
	if len(r.Findings) != 2 || oldSide != 1 || fps[0] != "v1:aa" || fps[1] != "v1:bb" || r.RiskScore != 71 {
		t.Fatalf("report %+v %v %d", r, fps, oldSide)
	}
	f := r.Findings[0]
	if f.Severity != "Critical" || f.StartLine != 2 || f.EndLine != 3 || !strings.HasPrefix(f.Title, "open") ||
		f.Citations[0] != "fp v1:aa" {
		t.Errorf("finding %+v", f)
	}
	if w := r.Findings[1]; w.StartLine != 1 || !strings.HasPrefix(w.Title, "waived by forge/user:ana") ||
		!strings.Contains(w.Body, "a test value") {
		t.Errorf("waived finding %+v", w)
	}
	for _, want := range []string{"verdict blocking · risk 71", "The review of 0123456789ab is waived by forge/user:ana: a hotfix"} {
		if !strings.Contains(r.Summary, want) {
			t.Errorf("summary lacks %q: %s", want, r.Summary)
		}
	}
}

func forgeModel(t *testing.T, f *advisorUIForge) (*Model, []string) {
	t.Helper()
	_, m := testLifecycle(t)
	m.App.Pr = &app.PrState{Backend: f, Details: &forge.PullRequestDetails{HeadSHA: "headsha"}}
	cmd := m.loadForgeFindings()
	if cmd == nil {
		t.Fatal("no fetch of the findings")
	}
	msg := cmd().(forgeFindingsMsg)
	m.handleForgeFindings(msg)
	return m, applyForgeReport(m.App, msg.Report, msg.Err)
}

func TestTheFindingsOfTheForgeInTheView(t *testing.T) {
	f := &advisorUIForge{uiFakeForge: &uiFakeForge{}, report: sampleForgeReport()}
	m, warnings := forgeModel(t, f)
	if m.App.Vizzini == nil || m.App.Vizzini.Stale {
		t.Fatalf("not loaded, or stale: %+v", m.App.Vizzini)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "1 finding(s) of the forge are on the old side") {
		t.Errorf("warnings %q", warnings)
	}
	if strings.ContainsRune(m.App.Vizzini.Report.Findings[0].Body, '\x1b') {
		t.Error("the body is not sanitized")
	}
	view := plainView(m)
	for _, want := range []string{"forge findings · risk 71 · 2 findings", "◆"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
	f.listErr = errors.New("down")
	if _, w := forgeModel(t, f); len(w) != 1 || !strings.Contains(w[0], "not loaded: down") {
		t.Errorf("an error of the forge: %q", w)
	}
	// A result for another head is dropped.
	m.App.Vizzini = nil
	m.handleForgeFindings(forgeFindingsMsg{Head: "old", Report: sampleForgeReport()})
	if m.App.Vizzini != nil {
		t.Error("the findings of another head were shown")
	}
	// A report file wins; a forge with no findings fetches nothing.
	m.App.Vizzini = &app.VizziniState{}
	if m.loadForgeFindings() != nil {
		t.Error("a fetch over a report file")
	}
	m.App.Vizzini = nil
	m.App.Pr.Backend = &uiFakeForge{}
	if m.loadForgeFindings() != nil {
		t.Error("a fetch from a forge with no findings")
	}
	m.App.Pr = nil
	if m.loadForgeFindings() != nil {
		t.Error("a fetch with no pull request")
	}
}

func TestWaiveAtTheCursor(t *testing.T) {
	f := &advisorUIForge{uiFakeForge: &uiFakeForge{}, report: sampleForgeReport()}
	m, _ := forgeModel(t, f)
	waive := func(arg string) {
		t.Helper()
		m.runCommand(input.ParseCommand("waive " + arg))
	}
	waive("")
	if !strings.Contains(m.App.Message.Content, "Give a reason") {
		t.Errorf("no reason: %q", m.App.Message.Content)
	}
	m.App.NextFinding()
	waive("a test value")
	if len(f.waived) != 1 || f.waived[0] != [2]string{"v1:bb", "a test value"} && f.waived[0] != [2]string{"v1:aa", "a test value"} {
		t.Fatalf("waived %v (%q)", f.waived, m.App.Message.Content)
	}
	if !strings.Contains(m.App.Message.Content, "Waived v1:") {
		t.Errorf("message %q", m.App.Message.Content)
	}
	f.waveErr = errors.New("not a maintainer")
	waive("again")
	if !strings.Contains(m.App.Message.Content, "Waiver refused: not a maintainer") {
		t.Errorf("refusal %q", m.App.Message.Content)
	}
	m.App.Vizzini = nil
	waive("r")
	if !strings.Contains(m.App.Message.Content, "No finding of the forge") {
		t.Errorf("no finding %q", m.App.Message.Content)
	}
	m.App.Pr.Backend = &uiFakeForge{}
	waive("r")
	if !strings.Contains(m.App.Message.Content, "needs a forge with findings") {
		t.Errorf("no waiver %q", m.App.Message.Content)
	}
	m.App.Pr = nil
	waive("r")
	if !strings.Contains(m.App.Message.Content, "needs a pull request") {
		t.Errorf("no pr %q", m.App.Message.Content)
	}
}
