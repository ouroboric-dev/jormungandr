package jormungandr

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir"
)

// When the checks fail every attempt but the last, the reviewers first look at the last attempt. A blocking finding
// they raise there gets the loop one attempt more, once (spec §4.2, §7.3): the implementer has an attempt to answer
// a reviewer.
func TestAFirstLookOnTheLastAttemptGetsOneMoreAttempt(t *testing.T) {
	major := finding("spec-1", "spec", gungnir.SeverityMajor)
	f := &fakeSteps{
		check:  map[string][]bool{"test": {false, false, true, true}},
		review: map[string][]answer{"spec": {{rev: rep(major)}, {rev: rep(fixed(major, "api/auth.go:44 does it; check test passed"))}}},
	}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Passed || out.Attempts != 4 {
		t.Fatalf("Run() = %+v, %v; want a pass in a fourth attempt", out, err)
	}
	if !f.ran("review 3 spec") || f.ran("review 2 spec") || !f.ran("implement 4") || !f.ran("review 4 spec") {
		t.Errorf("calls = %v; the reviewers first look at attempt 3, and attempt 4 answers them", f.calls)
	}
	if got := f.inputs[3].Open; len(got) != 1 || got[0].ID != "spec-1" {
		t.Errorf("attempt 4 was given %+v; it must carry the reviewer's finding", got)
	}
	if st.FirstLook != 3 || st.Extra != 4 || st.Limit != 4 {
		t.Errorf("first look %d, extra %d, limit %d; want 3, 4, 4: the state says why there was a fourth attempt", st.FirstLook, st.Extra, st.Limit)
	}
	// The extra attempt is in the state that is saved before its implementer runs, so a resume keeps it.
	i := slices.Index(f.calls, "implement 4")
	saved := slices.IndexFunc(f.saved, func(s State) bool { return s.Attempt == 4 && s.Phase == PhaseImplement })
	if i < 0 || saved < 0 || f.saved[saved].Extra != 4 || f.saved[saved].Limit != 4 {
		t.Errorf("no saved state of attempt 4 with the extra attempt in it: %+v", f.saved)
	}
}

// The extra attempt is given once. When the reviewers still block after it, the loop runs out of attempts, and its
// detail says that its last attempt was one more than the bound, and why.
func TestTheExtraAttemptIsGivenOnce(t *testing.T) {
	major := finding("spec-1", "spec", gungnir.SeverityMajor)
	f := &fakeSteps{
		check:  map[string][]bool{"test": {false, false}},
		review: map[string][]answer{"spec": {{rev: rep(major)}, {rev: rep(major)}, {rev: rep(major)}}},
	}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonExhausted || out.Attempts != 4 {
		t.Fatalf("Run() = %+v, %v; want the loop to run out of attempts after the fourth", out, err)
	}
	if f.ran("implement 5") {
		t.Errorf("calls = %v; there is no second extra attempt", f.calls)
	}
	for _, want := range []string{"4 attempts", "one more than the bound of 3", "first looked at attempt 3"} {
		if !strings.Contains(out.Detail, want) {
			t.Errorf("detail %q does not say %q", out.Detail, want)
		}
	}
}

// A loop whose reviewers looked at an earlier attempt gets no extra attempt: they had a look that the implementer
// could answer.
func TestNoExtraAttemptWhenTheReviewersLookedAtAnEarlierAttempt(t *testing.T) {
	major := finding("spec-1", "spec", gungnir.SeverityMajor)
	f := &fakeSteps{
		check:  map[string][]bool{"test": {false, true, true}},
		review: map[string][]answer{"spec": {{rev: rep(major)}, {rev: rep(major)}}},
	}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonExhausted || out.Attempts != 3 {
		t.Fatalf("Run() = %+v, %v; want the loop to run out of attempts after the third", out, err)
	}
	if f.ran("implement 4") || st.Extra != 0 || st.FirstLook != 2 {
		t.Errorf("calls %v, extra %d, first look %d; the reviewers first looked at attempt 2", f.calls, st.Extra, st.FirstLook)
	}
	if strings.Contains(out.Detail, "one more") {
		t.Errorf("detail %q speaks of an extra attempt that was not given", out.Detail)
	}
}

// A first look on the last attempt that raises nothing blocking passes, as before, and uses nothing.
func TestAFirstLookOnTheLastAttemptWithNoBlockingFindingPasses(t *testing.T) {
	f := &fakeSteps{
		check:  map[string][]bool{"test": {false, false, true}},
		review: map[string][]answer{"quality": {{rev: rep(finding("q-1", "quality", gungnir.SeverityMinor))}}},
	}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Passed || out.Attempts != 3 || st.Extra != 0 || st.Limit != 3 {
		t.Fatalf("Run() = %+v, %v, extra %d, limit %d; want a pass in attempt 3 with no extra attempt", out, err, st.Extra, st.Limit)
	}
}

// A last attempt that fails a check gets no extra attempt: no reviewer looked at it.
func TestALastAttemptThatFailsACheckGetsNoExtraAttempt(t *testing.T) {
	f := &fakeSteps{check: map[string][]bool{"test": {false, false, false}}}
	st := NewState(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonExhausted || out.Attempts != 3 || st.Extra != 0 || st.FirstLook != 0 {
		t.Fatalf("Run() = %+v, %v, extra %d, first look %d", out, err, st.Extra, st.FirstLook)
	}
}

// A person's rejection or a reopening gives a fresh set of attempts, and keeps what the state says of the first look
// and the extra attempt: a loop that had its extra attempt never gets a second.
func TestAnExtendedLoopGetsNoSecondExtraAttempt(t *testing.T) {
	major := finding("spec-1", "spec", gungnir.SeverityMajor)
	f := &fakeSteps{
		check:  map[string][]bool{"test": {false, false}},
		review: map[string][]answer{"spec": slices.Repeat([]answer{{rev: rep(major)}}, 7)},
	}
	st := NewState(three)
	if out, err := Run(context.Background(), three, st, f); err != nil || out.Attempts != 4 {
		t.Fatalf("Run() = %+v, %v; want the extra attempt used", out, err)
	}
	st.Extend(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonExhausted || out.Attempts != 7 {
		t.Fatalf("Run() after Extend = %+v, %v; want attempts 5 to 7 and no more", out, err)
	}
	if f.ran("implement 8") || st.Extra != 4 || st.FirstLook != 3 {
		t.Errorf("calls %v, extra %d, first look %d; the extended set gets no extra attempt", f.calls, st.Extra, st.FirstLook)
	}
}

// A loop whose reviewers never looked (every attempt failed a check) keeps its one extra attempt for when they do:
// after a person sends it back, a first look on the last attempt of the new set still gets it.
func TestALoopThatNoReviewerSawKeepsItsExtraAttemptAcrossAnExtension(t *testing.T) {
	major := finding("spec-1", "spec", gungnir.SeverityMajor)
	f := &fakeSteps{
		check:  map[string][]bool{"test": {false, false, false, false, false, true, true}},
		review: map[string][]answer{"spec": {{rev: rep(major)}, {rev: rep(fixed(major, "api/auth.go:44 does it; check test passed"))}}},
	}
	st := NewState(three)
	if out, err := Run(context.Background(), three, st, f); err != nil || out.Reason != ReasonExhausted || out.Attempts != 3 {
		t.Fatalf("Run() = %+v, %v", out, err)
	}
	st.Extend(three)
	out, err := Run(context.Background(), three, st, f)
	if err != nil || out.Kind != Passed || out.Attempts != 7 || st.FirstLook != 6 || st.Extra != 7 {
		t.Fatalf("Run() = %+v, %v, first look %d, extra %d; want a pass in the extra attempt 7", out, err, st.FirstLook, st.Extra)
	}
}

// A round that stops in its middle on the last attempt, for a quota, still gives the extra attempt when it goes on:
// the first look is the attempt in which the first reviewer's report was taken.
func TestAResumedFirstLookOnTheLastAttemptGetsTheExtraAttempt(t *testing.T) {
	major := finding("spec-1", "spec", gungnir.SeverityMajor)
	f := &fakeSteps{
		check:  map[string][]bool{"test": {false, false}},
		review: map[string][]answer{"spec": {{rev: rep(major)}}, "simplicity": {{err: &QuotaError{Reason: "credits used up"}}}},
	}
	st := NewState(three)
	if out, err := Run(context.Background(), three, st, f); err != nil || out.Kind != Paused {
		t.Fatalf("Run() = %+v, %v; want a pause in the round of attempt 3", out, err)
	}
	resumed := f.saved[len(f.saved)-1]
	if resumed.FirstLook != 3 || resumed.Extra != 0 {
		t.Fatalf("saved first look %d, extra %d; want 3 and none yet", resumed.FirstLook, resumed.Extra)
	}
	g := &fakeSteps{review: map[string][]answer{"spec": {{rev: rep(fixed(major, "api/auth.go:44 does it; check test passed"))}}}}
	out, err := Run(context.Background(), three, &resumed, g)
	if err != nil || out.Kind != Passed || out.Attempts != 4 || resumed.Extra != 4 {
		t.Fatalf("resumed Run() = %+v, %v, extra %d; want a pass in the extra attempt", out, err, resumed.Extra)
	}
}

// A state saved before the first look was kept has none: the attempts that reviewers last looked at stand for it, so
// a loop whose reviewers looked before the last attempt gets no extra attempt. The finding is a blocker, which a
// later look keeps as it is.
func TestAStateWithoutFirstLookReadsItFromLooked(t *testing.T) {
	major := finding("spec-1", "spec", gungnir.SeverityBlocker)
	st := &State{Attempt: 3, Limit: 3, Phase: PhaseLadder, Looked: map[string]int{"spec": 2, "simplicity": 2, "quality": 2}}
	g := &fakeSteps{review: map[string][]answer{"spec": {{rev: rep(major)}}}}
	out, err := Run(context.Background(), three, st, g)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonExhausted || g.ran("implement 4") || st.Extra != 0 || st.FirstLook != 2 {
		t.Errorf("Run() = %+v, %v, calls %v, extra %d, first look %d", out, err, g.calls, st.Extra, st.FirstLook)
	}
}

// A loop that passed and is reopened, for a merge gate's refusal or a pointer move, gets a fresh set of attempts and
// no extra one: its reviewers looked at its work before, so a first look on the new set's last attempt is not theirs.
// The finding is a blocker, which a later look keeps as it is.
func TestAReopenedLoopGetsNoExtraAttempt(t *testing.T) {
	blocker := finding("spec-1", "spec", gungnir.SeverityBlocker)
	f := &fakeSteps{check: map[string][]bool{"test": {false, false, true}}}
	st := NewState(three)
	if out, err := Run(context.Background(), three, st, f); err != nil || out.Kind != Passed || out.Attempts != 3 || st.FirstLook != 3 {
		t.Fatalf("Run() = %+v, %v, first look %d; want a pass in attempt 3", out, err, st.FirstLook)
	}
	st.Reopen(three)
	g := &fakeSteps{
		check:  map[string][]bool{"test": {false, false, true}},
		review: map[string][]answer{"spec": {{rev: rep(blocker)}}},
	}
	out, err := Run(context.Background(), three, st, g)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonExhausted || out.Attempts != 6 {
		t.Fatalf("Run() after Reopen = %+v, %v; want the loop to run out of attempts after the sixth", out, err)
	}
	if g.ran("implement 7") || st.Extra != 0 || st.FirstLook != 3 {
		t.Errorf("calls %v, extra %d, first look %d; a reopened loop gets no extra attempt", g.calls, st.Extra, st.FirstLook)
	}
}
