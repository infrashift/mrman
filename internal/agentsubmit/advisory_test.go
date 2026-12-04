package agentsubmit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/persistence"
	"github.com/infrashift/mrman/internal/reviewcli"
)

// advisorForge is the submit fake with Advisor and Waiver.
type advisorForge struct {
	*submitForge
	posted  []forge.Advisory
	waivers [][3]string
	err     error
	// failOn, when above 0, fails the failOn-th PostAdvisory only.
	failOn int
}

func (f *advisorForge) base() *submitForge { return f.submitForge }

func (f *advisorForge) ListFindings(context.Context, *forge.PullRequestDetails) (*forge.FindingReport, error) {
	return &forge.FindingReport{Head: "head1234"}, f.err
}

func (f *advisorForge) PostAdvisory(_ context.Context, _ *forge.PullRequestDetails, a forge.Advisory) (string, error) {
	f.posted = append(f.posted, a)
	if f.failOn == len(f.posted) {
		return "", errors.New("refused")
	}
	return "adv" + strconv.Itoa(len(f.posted)), f.err
}

func (f *advisorForge) Waive(_ context.Context, _ *forge.PullRequestDetails, fp, head, reason string) (string, error) {
	f.waivers = append(f.waivers, [3]string{fp, head, reason})
	return "w1", f.err
}

func TestForgeFindings(t *testing.T) {
	fake := &advisorForge{submitForge: &submitForge{head: "head1234"}}
	store, path := sessionWithGrant(t, fake, nil)
	var out bytes.Buffer
	if err := ForgeFindings(store, reviewcli.Options{Session: path}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"viewer":"bot","head":"head1234","findings":[],"waivers":[]`) {
		t.Errorf("findings %s", out.String())
	}
	fake.err = errors.New("boom")
	if err := ForgeFindings(store, reviewcli.Options{Session: path}, &out); err == nil {
		t.Error("an error of the forge")
	}
	store, path = sessionWithGrant(t, plainForge{&submitForge{head: "head1234"}}, nil)
	if err := ForgeFindings(store, reviewcli.Options{Session: path}, &out); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Errorf("a forge with no findings: %v", err)
	}
	if err := ForgeFindings(store, reviewcli.Options{Session: "nope"}, &out); err == nil {
		t.Error("no session")
	}
}

func TestAdviseNeedsAGrantNamingAdvise(t *testing.T) {
	fake := &advisorForge{submitForge: &submitForge{head: "head1234"}}
	adv := []byte(`{"form":"summary","confidence":"high","basis":"b","head":"head1234","run":"r","verdict":"clean","body":"ok"}`)
	store, path := sessionWithGrant(t, fake, []string{"comment"})
	opts := AdviseOptions{Options: Options{Options: reviewcli.Options{Session: path}}, Advisory: adv}
	var out bytes.Buffer
	if err := Advise(store, opts, &out); err == nil {
		t.Fatal("advise with a grant of comment only")
	} else if denied, ok := errors.AsType[*SubmitDenied](err); !ok || denied.Reason != string(persistence.GrantEventNotAllowed) {
		t.Fatalf("err = %v", err)
	}
	store, path = sessionWithGrant(t, fake, []string{"advise"})
	opts.Session = path
	if err := Advise(store, opts, &out); err != nil {
		t.Fatal(err)
	}
	var got AdviseOutput
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.ID != "adv1" || got.Form != "summary" ||
		len(fake.posted) != 1 || fake.posted[0].Verdict != "clean" {
		t.Errorf("advise %+v %v %+v", got, err, fake.posted)
	}
	for _, bad := range []string{`not json`, `{"body":"no form"}`} {
		if err := Advise(store, AdviseOptions{Options: opts.Options, Advisory: []byte(bad)}, &out); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	fake.err = errors.New("refused")
	if err := Advise(store, opts, &out); err == nil {
		t.Error("a refused advisory")
	}
	store, path = sessionWithGrant(t, plainForge{&submitForge{head: "head1234"}}, []string{"advise"})
	if err := Advise(store, AdviseOptions{Options: Options{Options: reviewcli.Options{Session: path}}, Advisory: adv}, &out); err == nil {
		t.Error("a forge with no Advisor")
	}
}

func TestWaive(t *testing.T) {
	fake := &advisorForge{submitForge: &submitForge{head: "head1234"}}
	store, path := sessionWithGrant(t, fake, []string{"waive"})
	base := Options{Options: reviewcli.Options{Session: path}}
	var out bytes.Buffer
	if err := Waive(store, WaiveOptions{Options: base, FP: "v1:aa", Reason: "fine"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"id":"w1"`) || fake.waivers[0] != [3]string{"v1:aa", "", "fine"} {
		t.Errorf("waive %s %v", out.String(), fake.waivers)
	}
	for _, bad := range []WaiveOptions{{Options: base, Reason: "r"}, {Options: base, FP: "a", Head: "b", Reason: "r"},
		{Options: base, FP: "a"}} {
		if err := Waive(store, bad, &out); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
	fake.err = errors.New("refused")
	if err := Waive(store, WaiveOptions{Options: base, Head: "head1234", Reason: "r"}, &out); err == nil {
		t.Error("a refused waiver")
	}
	store, path = sessionWithGrant(t, fake, nil)
	if err := Waive(store, WaiveOptions{Options: Options{Options: reviewcli.Options{Session: path}}, FP: "a", Reason: "r"}, &out); err == nil {
		t.Error("a waiver with no grant")
	}
	store, path = sessionWithGrant(t, plainForge{&submitForge{head: "head1234"}}, []string{"waive"})
	if err := Waive(store, WaiveOptions{Options: Options{Options: reviewcli.Options{Session: path}}, FP: "a", Reason: "r"}, &out); err == nil {
		t.Error("a forge with no Waiver")
	}
	if err := Waive(store, WaiveOptions{Options: Options{Options: reviewcli.Options{Session: "nope"}}, FP: "a", Reason: "r"}, &out); err == nil {
		t.Error("no session")
	}
}

func TestAdviseAndWaiveByPolicy(t *testing.T) {
	fake := &advisorForge{submitForge: &submitForge{head: "head1234"}}
	store, path := sessionWithGrant(t, fake, nil)
	input := fakeGarmr(t, `{"decision":"allow","results":[]}`, 0, nil)
	opts := Options{Options: reviewcli.Options{Session: path}, GrantPolicy: policyDir(t), RunID: "r1", Agent: "vizzini-bot"}
	var out bytes.Buffer
	if err := Advise(store, AdviseOptions{Options: opts, Advisory: []byte(`{"form":"withdrawal","target":"f1"}`)}, &out); err != nil {
		t.Fatal(err)
	}
	var sent PolicyInput
	if err := json.Unmarshal(*input, &sent); err != nil || sent.Event != "advise" {
		t.Errorf("policy input %s", *input)
	}
	if err := Waive(store, WaiveOptions{Options: opts, FP: "v1:aa", Reason: "r"}, &out); err != nil {
		t.Fatal(err)
	}
	fakeGarmr(t, `{"decision":"deny","results":[]}`, 1, nil)
	if err := Advise(store, AdviseOptions{Options: opts, Advisory: []byte(`{"form":"summary"}`)}, &out); err == nil {
		t.Error("a deny must refuse the advisory")
	}
	if err := Waive(store, WaiveOptions{Options: opts, FP: "v1:aa", Reason: "r"}, &out); err == nil {
		t.Error("a deny must refuse the waiver")
	}
	if len(fake.posted) != 1 || len(fake.waivers) != 1 {
		t.Errorf("writes after a deny: %d %d", len(fake.posted), len(fake.waivers))
	}
}

func TestAdviseAList(t *testing.T) {
	fake := &advisorForge{submitForge: &submitForge{head: "head1234"}}
	store, path := sessionWithGrant(t, fake, nil)
	input := fakeGarmr(t, `{"decision":"allow","results":[]}`, 0, nil)
	opts := Options{Options: reviewcli.Options{Session: path}, GrantPolicy: policyDir(t), RunID: "r1", Agent: "vizzini-bot"}
	list := []byte(` [{"form":"finding","fp":"v1:aa","body":"a"},{"form":"summary","verdict":"findings","body":"s"}]`)
	var out bytes.Buffer
	if err := Advise(store, AdviseOptions{Options: opts, Advisory: list}, &out); err != nil {
		t.Fatal(err)
	}
	var got AdviseListOutput
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got.Posted) != 2 || got.Posted[1].ID != "adv2" ||
		got.Posted[1].Form != "summary" || got.FailedAt != nil || got.Authorization == nil {
		t.Errorf("list %s %v", out.String(), err)
	}
	var sent PolicyInput
	if err := json.Unmarshal(*input, &sent); err != nil || sent.Event != "advise" || sent.Comments != 2 {
		t.Errorf("one check counts the list: %s", *input)
	}

	fake.posted, fake.failOn = nil, 2
	out.Reset()
	three := []byte(`[{"form":"finding","body":"a"},{"form":"finding","body":"b"},{"form":"summary","body":"c"}]`)
	err := Advise(store, AdviseOptions{Options: opts, Advisory: three}, &out)
	if !errors.Is(err, ErrPartialAdvise) {
		t.Fatalf("a partial list: %v", err)
	}
	got = AdviseListOutput{}
	if jerr := json.Unmarshal(out.Bytes(), &got); jerr != nil || len(got.Posted) != 1 || got.FailedAt == nil ||
		*got.FailedAt != 1 || got.Error == "" || len(fake.posted) != 2 {
		t.Errorf("a partial list prints what it wrote: %s %d", out.String(), len(fake.posted))
	}

	many := "[" + strings.Repeat(`{"form":"finding"},`, MaxAdvisories) + `{"form":"finding"}]`
	for _, bad := range []string{`[]`, `[{"body":"no form"}]`, `[1]`, many} {
		if err := Advise(store, AdviseOptions{Options: opts, Advisory: []byte(bad)}, &out); err == nil || errors.Is(err, ErrPartialAdvise) {
			t.Errorf("%.40s: %v", bad, err)
		}
	}
}
