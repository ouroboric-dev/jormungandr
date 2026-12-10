package jormungandr

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir"
	"github.com/ouroboric-dev/gungnir/schema"
)

// sideSteps are fakeSteps whose reviewers may run side by side (change reviewers-side-by-side). Their sessions wait
// until every reviewer of the round has started, then end in the reverse of the graph's order. Review is safe to call
// from several goroutines; the other steps are the loop's alone.
type sideSteps struct {
	*fakeSteps
	together bool       // what SideBySide answers
	rounds   [][]string // the reviewers each SideBySide call was asked about

	mu       sync.Mutex
	inflight int      // sessions running now
	most     int      // the most sessions that ran at once
	ended    []string // the order the sessions ended in
}

func side(f *fakeSteps) *sideSteps { return &sideSteps{fakeSteps: f, together: true} }

func (s *sideSteps) SideBySide(_ int, reviewers []string) bool {
	s.rounds = append(s.rounds, slices.Clone(reviewers))
	return s.together
}

func (s *sideSteps) Review(ctx context.Context, attempt int, reviewer string, open []gungnir.Finding, passed []string) (schema.Review, error) {
	s.mu.Lock()
	s.inflight++
	s.most = max(s.most, s.inflight)
	want := 1
	if s.together && len(s.rounds) > 0 {
		want = len(s.rounds[len(s.rounds)-1])
	}
	s.mu.Unlock()
	// Wait until the whole round has started, or give up after a while: a loop that asks one at a time never gets there.
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		s.mu.Lock()
		n := s.most
		s.mu.Unlock()
		if n >= want {
			break
		}
	}
	// The later in the graph's order, the sooner it ends.
	time.Sleep(time.Duration(len(three.Reviewers)-slices.Index(three.Reviewers, reviewer)) * 5 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	rev, err := s.fakeSteps.Review(ctx, attempt, reviewer, open, passed)
	s.ended = append(s.ended, reviewer)
	s.inflight--
	return rev, err
}

func roundFindings() (spec, simple, quality gungnir.Finding) {
	return finding("spec-1", "spec", gungnir.SeverityMinor), finding("simple-1", "simplicity", gungnir.SeverityMinor),
		finding("q-1", "quality", gungnir.SeverityMinor)
}

func raisedIDs(cs []Change) []string {
	var out []string
	for _, c := range cs {
		if c.Kind == Raised {
			out = append(out, c.Finding.ID)
		}
	}
	return out
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The reviewers of an attempt run at the same time, and their reports are taken in the graph's order whatever order
// they end in: the book, the changes and the state are those of the reviewers asked one after another.
func TestTheReviewersOfAnAttemptRunSideBySideAndAreTakenInTheGraphsOrder(t *testing.T) {
	spec, simple, quality := roundFindings()
	script := func() map[string][]answer {
		return map[string][]answer{"spec": {{rev: rep(spec)}}, "simplicity": {{rev: rep(simple)}}, "quality": {{rev: rep(quality)}}}
	}
	s := side(&fakeSteps{review: script()})
	st := NewState(three)
	out, err := Run(context.Background(), three, st, s)
	if err != nil || out.Kind != Passed {
		t.Fatalf("Run() = %+v, %v; want a pass", out, err)
	}
	if s.most != 3 {
		t.Errorf("at most %d reviewer(s) ran at once; want all 3", s.most)
	}
	if !slices.Equal(s.ended, []string{"quality", "simplicity", "spec"}) {
		t.Fatalf("the sessions ended in %v; the test wants them to end in reverse", s.ended)
	}
	if got := raisedIDs(s.changes); !slices.Equal(got, []string{"spec-1", "simple-1", "q-1"}) {
		t.Errorf("the findings were taken as %v; want the graph's order", got)
	}
	inOrder := &fakeSteps{review: script()}
	alone := NewState(three)
	if _, err := Run(context.Background(), three, alone, inOrder); err != nil {
		t.Fatal(err)
	}
	if jsonOf(t, st) != jsonOf(t, alone) || jsonOf(t, s.changes) != jsonOf(t, inOrder.changes) {
		t.Errorf("side by side:\n%s\n%s\none at a time:\n%s\n%s", jsonOf(t, st), jsonOf(t, s.changes), jsonOf(t, alone), jsonOf(t, inOrder.changes))
	}
	if len(s.rounds) != 1 || !slices.Equal(s.rounds[0], three.Reviewers) {
		t.Errorf("SideBySide was asked about %v; want one round of every reviewer", s.rounds)
	}
}

// When the steps say no, the reviewers are asked one after another, as before.
func TestTheReviewersAreAskedInOrderWhenTheStepsSaySo(t *testing.T) {
	s := side(&fakeSteps{})
	s.together = false
	if out, err := Run(context.Background(), three, NewState(three), s); err != nil || out.Kind != Passed {
		t.Fatalf("Run() = %+v, %v", out, err)
	}
	if s.most != 1 || !slices.Equal(s.ended, three.Reviewers) {
		t.Errorf("most at once %d, ended %v; want one at a time in the graph's order", s.most, s.ended)
	}
}

// A resume in the middle of a round asks only the reviewers that have not answered this attempt, side by side.
func TestAResumeInTheMiddleOfARoundAsksTheOthersSideBySide(t *testing.T) {
	st := &State{Attempt: 1, Limit: 3, Phase: PhaseLadder, Looked: map[string]int{"spec": 1}, FirstLook: 1}
	s := side(&fakeSteps{})
	if out, err := Run(context.Background(), three, st, s); err != nil || out.Kind != Passed {
		t.Fatalf("Run() = %+v, %v", out, err)
	}
	if len(s.rounds) != 1 || !slices.Equal(s.rounds[0], []string{"simplicity", "quality"}) || s.ran("review 1 spec") {
		t.Errorf("rounds %v, calls %v; want simplicity and quality asked together, and spec not again", s.rounds, s.calls)
	}
}

// An answer that can't be used is asked again on its own, in the graph's order: the next reviewer's report is taken
// after it.
func TestAnAnswerThatCantBeUsedIsAskedAgainInOrder(t *testing.T) {
	spec, simple, quality := roundFindings()
	unreadable := &UnreadableError{Reviewer: "simplicity", Err: errors.New("no JSON")}
	s := side(&fakeSteps{review: map[string][]answer{
		"spec": {{rev: rep(spec)}}, "simplicity": {{err: unreadable}, {rev: rep(simple)}}, "quality": {{rev: rep(quality)}}}})
	st := NewState(three)
	if out, err := Run(context.Background(), three, st, s); err != nil || out.Kind != Passed {
		t.Fatalf("Run() = %+v, %v", out, err)
	}
	if got := raisedIDs(s.changes); !slices.Equal(got, []string{"spec-1", "simple-1", "q-1"}) {
		t.Errorf("the findings were taken as %v; want the graph's order", got)
	}
	if n := slices.Index(s.calls, "review 1 simplicity"); n < 0 || slices.Index(s.calls[n+1:], "review 1 simplicity") < 0 {
		t.Errorf("calls = %v; simplicity must be asked again", s.calls)
	}
	if st.Unreadable["simplicity"] != 0 {
		t.Errorf("Unreadable = %v; a usable answer clears the count", st.Unreadable)
	}
}

// Two answers in a row that can't be used escalate, and the outcome names the reviewer. The other reviewers' answers
// of the round are taken: they were paid for, and the person sees every finding.
func TestTwoUnusableAnswersEscalateNameTheReviewerAndTheOthersAreTaken(t *testing.T) {
	spec, _, quality := roundFindings()
	unreadable := &UnreadableError{Reviewer: "simplicity", Err: errors.New("no JSON")}
	s := side(&fakeSteps{review: map[string][]answer{
		"spec": {{rev: rep(spec)}}, "simplicity": {{err: unreadable}, {err: unreadable}}, "quality": {{rev: rep(quality)}}}})
	st := NewState(three)
	out, err := Run(context.Background(), three, st, s)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonUnreadable || out.Reviewer != "simplicity" {
		t.Fatalf("Run() = %+v, %v; want reviewer-unreadable naming simplicity", out, err)
	}
	if st.Looked["spec"] != 1 || st.Looked["quality"] != 1 || st.Looked["simplicity"] != 0 {
		t.Errorf("Looked = %v; want spec and quality taken, simplicity not", st.Looked)
	}
	if got := raisedIDs(s.changes); !slices.Equal(got, []string{"spec-1", "q-1"}) {
		t.Errorf("the findings were taken as %v", got)
	}
}

// In order, the outcome names the reviewer too.
func TestAReviewerBlockedTwiceInOrderIsNamed(t *testing.T) {
	blocked := schema.Review{Blocked: &gungnir.Blocked{Reason: "the diff is empty"}}
	f := &fakeSteps{review: map[string][]answer{"quality": {{rev: blocked}, {rev: blocked}}}}
	out, err := Run(context.Background(), three, NewState(three), f)
	if err != nil || out.Kind != Escalated || out.Reason != ReasonReviewerBlocked || out.Reviewer != "quality" {
		t.Fatalf("Run() = %+v, %v; want reviewer-blocked naming quality", out, err)
	}
}

// A cap met by one reviewer stops the run at the end of the round. The others' reports are taken, so a resume asks
// only the one that met the cap.
func TestACapInTheMiddleOfARoundTakesTheOthersAndTheResumeAsksTheRest(t *testing.T) {
	_, simple, quality := roundFindings()
	capped := &gungnir.CapError{Scope: gungnir.CapRun, Dimension: gungnir.CapUSD, Used: 20, Limit: 20}
	s := side(&fakeSteps{review: map[string][]answer{
		"spec": {{err: capped}}, "simplicity": {{rev: rep(simple)}}, "quality": {{rev: rep(quality)}}}})
	st := NewState(three)
	out, err := Run(context.Background(), three, st, s)
	if err != nil || out.Kind != Capped || out.Cap != capped {
		t.Fatalf("Run() = %+v, %v; want the cap", out, err)
	}
	if st.Looked["spec"] != 0 || st.Looked["simplicity"] != 1 || st.Looked["quality"] != 1 {
		t.Fatalf("Looked = %v; want the others taken", st.Looked)
	}
	resumed := s.saved[len(s.saved)-1]
	g := side(&fakeSteps{})
	if out, err := Run(context.Background(), three, &resumed, g); err != nil || out.Kind != Passed {
		t.Fatalf("resume: Run() = %+v, %v", out, err)
	}
	if !g.ran("review 1 spec") || g.ran("review 1 simplicity") || g.ran("review 1 quality") {
		t.Errorf("resume: calls = %v; want spec asked, and only spec", g.calls)
	}
}

// The first reviewer in the graph's order that ended the round decides its outcome, whatever the later ones met.
func TestTheFirstReviewerInOrderThatEndsTheRoundDecides(t *testing.T) {
	spec, _, _ := roundFindings()
	q := &QuotaError{Reason: "credits used up"}
	capped := &gungnir.CapError{Scope: gungnir.CapRun, Dimension: gungnir.CapUSD, Used: 20, Limit: 20}
	unreadable := &UnreadableError{Reviewer: "quality", Err: errors.New("no JSON")}
	s := side(&fakeSteps{review: map[string][]answer{
		"spec": {{rev: rep(spec)}}, "simplicity": {{err: q}}, "quality": {{err: capped}, {err: unreadable}}}})
	st := NewState(three)
	out, err := Run(context.Background(), three, st, s)
	if err != nil || out.Kind != Paused || out.Quota != q {
		t.Fatalf("Run() = %+v, %v; want the pause simplicity met, before quality's cap", out, err)
	}
	if st.Looked["spec"] != 1 || s.nr["quality"] != 1 {
		t.Errorf("Looked = %v, quality asked %d time(s); want spec taken and quality not asked again", st.Looked, s.nr["quality"])
	}
}

// After the round has ended, a later reviewer's answer that can't be used counts, and the reviewer is not asked
// again: it is, after the person's decision or the resume.
func TestALaterUnusableAnswerCountsAndIsNotAskedAgain(t *testing.T) {
	q := &QuotaError{Reason: "credits used up"}
	unreadable := &UnreadableError{Reviewer: "quality", Err: errors.New("no JSON")}
	s := side(&fakeSteps{review: map[string][]answer{"spec": {{err: q}}, "quality": {{err: unreadable}}}})
	st := NewState(three)
	out, err := Run(context.Background(), three, st, s)
	if err != nil || out.Kind != Paused {
		t.Fatalf("Run() = %+v, %v; want the pause", out, err)
	}
	if st.Unreadable["quality"] != 1 || s.nr["quality"] != 1 || st.Looked["simplicity"] != 1 {
		t.Errorf("Unreadable = %v, quality asked %d time(s), Looked %v", st.Unreadable, s.nr["quality"], st.Looked)
	}
}

// An error of the steps that is no cap, quota or failure of the agent ends the round at once: the reports after it are
// not taken, and Run returns it. So does one a later reviewer met after the round ended: such an error, a hard stop of
// Odin's at policy-violation among them, is never dropped.
func TestAnErrorOfTheStepsEndsTheRoundAtOnce(t *testing.T) {
	spec, _, quality := roundFindings()
	boom := errors.New("the sandbox is gone")
	s := side(&fakeSteps{review: map[string][]answer{"spec": {{rev: rep(spec)}}, "simplicity": {{err: boom}}, "quality": {{rev: rep(quality)}}}})
	st := NewState(three)
	if _, err := Run(context.Background(), three, st, s); !errors.Is(err, boom) {
		t.Fatalf("Run() error = %v; want the steps' error", err)
	}
	if st.Looked["spec"] != 1 || st.Looked["quality"] != 0 {
		t.Errorf("Looked = %v; want spec taken and quality not", st.Looked)
	}

	q := &QuotaError{Reason: "credits used up"}
	s = side(&fakeSteps{review: map[string][]answer{"spec": {{err: q}}, "quality": {{err: boom}}}})
	if _, err := Run(context.Background(), three, NewState(three), s); !errors.Is(err, boom) {
		t.Errorf("Run() error = %v; a later reviewer's error must not be dropped", err)
	}
}
