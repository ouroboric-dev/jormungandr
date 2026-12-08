package jormungandr

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir"
)

const noDatabase = "postgres at postgres:5432 did not answer in 60s"

func unavailable() CheckOutcome { return CheckOutcome{Unavailable: noDatabase} }

// A check that could not reach a service the sandbox gives it is asked once more in the same attempt (spec §9.5).
// When it then passes, the round goes on to the next rung and the reviewers, and nothing is raised.
func TestACheckWithNoServiceIsAskedOnceMore(t *testing.T) {
	f := &fakeSteps{results: map[string][]CheckOutcome{"vet": {unavailable(), {Passed: true}}}}
	st := NewState(cfg)
	out := run(t, st, f)
	if out.Kind != Passed || out.Attempts != 1 {
		t.Fatalf("Run() = %+v; want a pass in attempt 1", out)
	}
	want := []string{"implement 1", "check 1 vet", "check 1 vet", "check 1 test", "review 1 spec", "review 1 quality"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v\nwant    %v", f.calls, want)
	}
	if len(f.changes) != 0 || len(st.Book.All()) != 0 {
		t.Errorf("changes = %+v, book = %+v; a check with no service raises no finding", f.changes, st.Book.All())
	}
}

// Twice in one attempt, the loop gives up with check-unavailable: no finding is raised, no attempt is used, no rung
// after it and no reviewer runs, and the outcome names the check and the service.
func TestACheckWithNoServiceTwiceEscalates(t *testing.T) {
	f := &fakeSteps{results: map[string][]CheckOutcome{"vet": {unavailable(), unavailable()}}}
	st := NewState(cfg)
	out := run(t, st, f)
	if out.Kind != Escalated || out.Reason != ReasonCheckUnavailable || ReasonCheckUnavailable != "check-unavailable" {
		t.Fatalf("Run() = %+v; want an escalation with check-unavailable", out)
	}
	if out.Attempts != 1 || st.Attempt != 1 || st.Phase != PhaseLadder || st.Passed {
		t.Errorf("outcome attempts %d, state %+v; the attempt must stand where it was, at its ladder", out.Attempts, st)
	}
	if out.Check != "vet" || out.Service != noDatabase || !strings.Contains(out.Detail, "vet") || !strings.Contains(out.Detail, noDatabase) {
		t.Errorf("check %q, service %q, detail %q; the outcome must name the check and the service", out.Check, out.Service, out.Detail)
	}
	want := []string{"implement 1", "check 1 vet", "check 1 vet"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v, want %v: no later rung and no reviewer", f.calls, want)
	}
	if len(f.changes) != 0 || len(st.Book.All()) != 0 || len(out.Open) != 0 {
		t.Errorf("changes = %+v, book = %+v; no finding goes to the implementer", f.changes, st.Book.All())
	}

	// The operator sends it back: the ladder runs again on the same work, from the checks. The implementer does
	// not run, and the check has its two tries again.
	f.results["vet"] = append(f.results["vet"], unavailable(), CheckOutcome{Passed: true})
	out = run(t, st, f)
	if out.Kind != Passed || out.Attempts != 1 {
		t.Fatalf("Run() after the escalation = %+v; want a pass in attempt 1", out)
	}
	want = append(want, "check 1 vet", "check 1 vet", "check 1 test", "review 1 spec", "review 1 quality")
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v\nwant    %v", f.calls, want)
	}
}

// What the check raised in an earlier attempt stays as it is: a run with no service neither closes nor reopens it.
func TestACheckWithNoServiceLeavesItsFindingsAsTheyAre(t *testing.T) {
	f := &fakeSteps{results: map[string][]CheckOutcome{"test": {{Passed: false}, unavailable(), unavailable()}}}
	st := NewState(cfg)
	out := run(t, st, f)
	if out.Kind != Escalated || out.Reason != ReasonCheckUnavailable || out.Attempts != 2 || st.Attempt != 2 {
		t.Fatalf("Run() = %+v, attempt %d; want check-unavailable in attempt 2", out, st.Attempt)
	}
	if len(f.changes) != 1 || f.changes[0].Kind != Raised || f.changes[0].Finding.ID != "check-test" {
		t.Fatalf("changes = %+v; want only the finding of attempt 1", f.changes)
	}
	open := st.Book.Open()
	if len(open) != 1 || open[0].ID != "check-test" || open[0].Status != gungnir.FindingOpen || len(out.Open) != 1 {
		t.Errorf("open = %+v; the finding of attempt 1 stays open", open)
	}
	if rec := st.Book.Records["check-test"]; rec.Reopens != 0 || rec.Closed != 0 {
		t.Errorf("record = %+v; neither closed nor reopened", rec)
	}
}

// A second try that fails as a check fails is the work's failure: its findings are raised and the attempt is used.
func TestACheckThatFailsOnItsSecondTryFailsTheAttempt(t *testing.T) {
	f := &fakeSteps{results: map[string][]CheckOutcome{"vet": {unavailable(), {Passed: false}}}}
	st := NewState(cfg)
	out := run(t, st, f)
	if out.Kind != Passed || out.Attempts != 2 {
		t.Fatalf("Run() = %+v; want a pass in attempt 2", out)
	}
	want := []string{"implement 1", "check 1 vet", "check 1 vet", "implement 2", "check 2 vet", "check 2 test", "review 2 spec", "review 2 quality"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v\nwant    %v", f.calls, want)
	}
	if len(f.inputs) != 2 || len(f.inputs[1].Open) != 1 || f.inputs[1].Open[0].ID != "check-vet" {
		t.Errorf("attempt 2 was given %+v; want the check's finding", f.inputs)
	}
}

// An outcome that says both "passed" and "no service" contradicts itself: the loop stops with an error.
func TestAnOutcomeThatPassedWithNoServiceIsRefused(t *testing.T) {
	f := &fakeSteps{results: map[string][]CheckOutcome{"vet": {{Passed: true, Unavailable: noDatabase}}}}
	if out, err := Run(context.Background(), cfg, NewState(cfg), f); err == nil {
		t.Fatalf("Run() = %+v, nil; want an error", out)
	}
}
