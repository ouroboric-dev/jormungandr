package jormungandr

import (
	"context"
	"slices"
	"testing"
)

var cfgFirst = Config{Attempts: 3, Checks: []string{"vet", "test"}, Reviewers: []string{"spec", "quality"}, ChecksFirst: true}

func TestChecksFirstPassedStartsNoSession(t *testing.T) {
	f := &fakeSteps{}
	st := NewState(cfgFirst)
	if st.Phase != PhaseChecks {
		t.Fatalf("NewState phase = %q, want %q", st.Phase, PhaseChecks)
	}
	out, err := Run(context.Background(), cfgFirst, st, f)
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if out.Kind != Passed || out.Attempts != 1 || !st.Passed {
		t.Fatalf("Run() = %+v, passed %v", out, st.Passed)
	}
	want := []string{"check 1 vet", "check 1 test"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v, want %v", f.calls, want)
	}
}

func TestChecksFirstFailureReachesFirstSession(t *testing.T) {
	f := &fakeSteps{check: map[string][]bool{"vet": {false}}}
	st := NewState(cfgFirst)
	out, err := Run(context.Background(), cfgFirst, st, f)
	if err != nil || out.Kind != Passed || out.Attempts != 1 {
		t.Fatalf("Run() = %+v, %v", out, err)
	}
	want := []string{"check 1 vet", "implement 1", "check 1 vet", "check 1 test", "review 1 spec", "review 1 quality"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v, want %v; the check after the failed one must not run early", f.calls, want)
	}
	if got := f.inputs[0].Open; len(got) != 1 || got[0].ID != "check-vet" {
		t.Errorf("first session was given %+v; it must carry the failed check's finding", f.inputs[0])
	}
}

func TestChecksFirstOffKeepsOrder(t *testing.T) {
	f := &fakeSteps{}
	c := cfgFirst
	c.ChecksFirst = false
	st := NewState(c)
	if st.Phase != PhaseImplement {
		t.Fatalf("phase = %q", st.Phase)
	}
	if _, err := Run(context.Background(), c, st, f); err != nil {
		t.Fatal(err)
	}
	want := []string{"implement 1", "check 1 vet", "check 1 test", "review 1 spec", "review 1 quality"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v, want %v", f.calls, want)
	}
}

func TestChecksFirstWithoutChecksStartsInImplement(t *testing.T) {
	if st := NewState(Config{Attempts: 3, ChecksFirst: true}); st.Phase != PhaseImplement {
		t.Errorf("phase = %q, want implement", st.Phase)
	}
}

func TestChecksFirstResume(t *testing.T) {
	f := &fakeSteps{check: map[string][]bool{"test": {false}}}
	if _, err := Run(context.Background(), cfgFirst, NewState(cfgFirst), f); err != nil {
		t.Fatal(err)
	}
	// f.saved[0] is the state after the first rung (passed), f.saved[1] after the second (failed): both still in checks.
	for i, wantOpen := range []int{0, 1} {
		saved := f.saved[i]
		if saved.Phase != PhaseChecks || len(saved.Book.Open()) != wantOpen {
			t.Fatalf("saved[%d] = phase %q, open %v", i, saved.Phase, saved.Book.Open())
		}
		g := &fakeSteps{check: map[string][]bool{"test": {false}}}
		if _, err := Run(context.Background(), cfgFirst, &saved, g); err != nil {
			t.Fatal(err)
		}
		if len(g.inputs) == 0 || len(g.inputs[0].Open) != 1 || g.inputs[0].Open[0].ID != "check-test" {
			t.Errorf("saved[%d]: first session was given %+v; the finding must reach it", i, g.inputs)
		}
	}
}

func TestChecksFirstUnavailableStaysInChecks(t *testing.T) {
	f := &fakeSteps{results: map[string][]CheckOutcome{"vet": {{Unavailable: "registry"}, {Unavailable: "registry"}}}}
	st := NewState(cfgFirst)
	out, err := Run(context.Background(), cfgFirst, st, f)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonCheckUnavailable {
		t.Fatalf("Run() = %+v, %v", out, err)
	}
	if st.Phase != PhaseChecks || f.ran("implement 1") {
		t.Errorf("phase %q, calls %v; no session may start", st.Phase, f.calls)
	}
}

func TestChecksFirstLeavesOldPhasesAlone(t *testing.T) {
	for _, ph := range []Phase{PhaseImplement, PhaseLadder} {
		f := &fakeSteps{}
		st := &State{Attempt: 1, Limit: 3, Phase: ph}
		if _, err := Run(context.Background(), cfgFirst, st, f); err != nil {
			t.Fatal(err)
		}
		want := []string{"implement 1", "check 1 vet", "check 1 test", "review 1 spec", "review 1 quality"}
		if ph == PhaseLadder {
			want = want[1:]
		}
		if !slices.Equal(f.calls, want) {
			t.Errorf("phase %s: calls = %v, want %v", ph, f.calls, want)
		}
	}
}
