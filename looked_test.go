package jormungandr

import (
	"context"
	"slices"
	"testing"

	"github.com/ouroboric-dev/gungnir"
)

var three = Config{Attempts: 3, Checks: []string{"vet", "test"}, Reviewers: []string{"spec", "simplicity", "quality"}}

// Every reviewer looks at an attempt whose checks pass, whatever a reviewer before it found (spec §9.5, rung 6):
// the implementer's next attempt gets every finding at once.
func TestEveryReviewerLooksAtAnAttemptThatPassesItsChecks(t *testing.T) {
	spec := finding("spec-1", "spec", gungnir.SeverityMajor)
	simple := finding("simple-1", "simplicity", gungnir.SeverityMajor)
	quality := finding("q-1", "quality", gungnir.SeverityBlocker)
	proof := "api/auth.go:44 does it; check test passed"
	f := &fakeSteps{review: map[string][]answer{
		"spec":       {{rev: rep(spec)}, {rev: rep(fixed(spec, proof))}},
		"simplicity": {{rev: rep(simple)}, {rev: rep(fixed(simple, proof))}},
		"quality":    {{rev: rep(quality)}, {rev: rep(fixed(quality, proof))}},
	}}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Passed || out.Attempts != 2 {
		t.Fatalf("Run() = %+v, %v; want a pass in attempt 2", out, err)
	}
	want := []string{"implement 1", "check 1 vet", "check 1 test", "review 1 spec", "review 1 simplicity", "review 1 quality",
		"implement 2", "check 2 vet", "check 2 test", "review 2 spec", "review 2 simplicity", "review 2 quality"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v\nwant    %v; a blocking finding of one reviewer must not keep the next from looking", f.calls, want)
	}
	var got []string
	for _, o := range f.inputs[1].Open {
		got = append(got, o.ID)
	}
	if !slices.Equal(got, []string{"q-1", "simple-1", "spec-1"}) {
		t.Errorf("attempt 2 was given %v; it must carry the findings of all three reviewers", got)
	}
	for _, rv := range three.Reviewers {
		if st.Looked[rv] != 2 {
			t.Errorf("Looked[%s] = %d, want 2: the state says which attempt each reviewer last looked at", rv, st.Looked[rv])
		}
	}
}

// The loop passes only when no blocking finding is open after the last reviewer has looked.
func TestTheLoopDoesNotPassWhileTheLastReviewerBlocks(t *testing.T) {
	quality := finding("q-1", "quality", gungnir.SeverityMajor)
	f := &fakeSteps{review: map[string][]answer{"quality": {{rev: rep(quality)}, {rev: rep(quality)}, {rev: rep(quality)}}}}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonExhausted || st.Passed {
		t.Fatalf("Run() = %+v, %v; want the loop to run out of attempts on the last reviewer's finding", out, err)
	}
	if !f.ran("review 3 spec") || !f.ran("review 3 simplicity") || !f.ran("review 3 quality") {
		t.Errorf("calls = %v; every reviewer looks at each attempt", f.calls)
	}
}

// A reviewer that looked at an attempt is not asked about it again: a round that stopped in its middle, for a quota
// or a cap, goes on with the reviewers that have not answered. The checks run again, as before.
func TestAResumeInTheMiddleOfARoundAsksOnlyTheReviewersThatHaveNotLooked(t *testing.T) {
	spec := finding("spec-1", "spec", gungnir.SeverityMajor)
	q := &QuotaError{Reason: "credits used up"}
	f := &fakeSteps{review: map[string][]answer{"spec": {{rev: rep(spec)}}, "quality": {{err: q}}}}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Paused || st.Phase != PhaseLadder {
		t.Fatalf("Run() = %+v, %v, state %+v; want a pause at the third reviewer", out, err, st)
	}
	resumed := f.saved[len(f.saved)-1]
	if resumed.Looked["spec"] != 1 || resumed.Looked["simplicity"] != 1 || resumed.Looked["quality"] != 0 {
		t.Fatalf("the saved state's Looked = %v; want spec and simplicity at attempt 1", resumed.Looked)
	}
	g := &fakeSteps{}
	if _, err := Run(context.Background(), three, &resumed, g); err != nil {
		t.Fatal(err)
	}
	want := []string{"check 1 vet", "check 1 test", "review 1 quality", "implement 2"}
	if len(g.calls) < len(want) || !slices.Equal(g.calls[:len(want)], want) {
		t.Errorf("resume: calls = %v\nwant them to start with %v: spec's finding still sends the work back", g.calls, want)
	}
	if got := g.inputs[0].Open; len(got) != 1 || got[0].ID != "spec-1" {
		t.Errorf("attempt 2 was given %+v; the finding of the reviewer that was not asked again must be kept", got)
	}
}

// A state saved before the field existed has none: every reviewer is asked.
func TestAStateWithoutLookedAsksEveryReviewer(t *testing.T) {
	st := &State{Attempt: 1, Limit: 3, Phase: PhaseLadder}
	g := &fakeSteps{}
	out, err := Run(context.Background(), three, st, g)
	if err != nil || out.Kind != Passed || !g.ran("review 1 spec") || !g.ran("review 1 simplicity") || !g.ran("review 1 quality") {
		t.Errorf("Run() = %+v, %v, calls %v", out, err, g.calls)
	}
}
