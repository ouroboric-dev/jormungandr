package jormungandr

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/ouroboric-dev/gungnir"
	"github.com/ouroboric-dev/gungnir/schema"
)

// Phase is where a loop is within an attempt.
type Phase string

const (
	PhaseChecks    Phase = "checks"    // the early run of the checks, before any session (Config.ChecksFirst)
	PhaseImplement Phase = "implement" // the attempt's implementer session has not finished
	PhaseLadder    Phase = "ladder"    // the implementer finished: the checks and reviewers judge its work
)

// Config is what a loop is made of (spec §4.2): a bound on its attempts, and the ladder of checks and
// reviewers that judge each one, in order, fast to slow (spec §9.5).
type Config struct {
	Attempts int      // the implementer attempts before the loop escalates; 3 by default in a graph; see State.Extra
	Checks   []string // check names, in order
	// ChecksFirst runs the checks before the first implementer session: work that already passes them starts no session
	// (scoped checks design 5.3).
	ChecksFirst bool
	Reviewers   []string // reviewer ids, in order; all of them look at an attempt in which every check passed, side by side when the steps let them (SideBySide), their reports taken in this order
}

// State is everything a loop must remember to go on after it stops for a budget cap, a quota or a
// restart. Odin keeps it in run.json and saves it at every boundary, so a resume never repeats an
// attempt or loses a finding.
type State struct {
	Attempt    int            `json:"attempt"`              // the attempt in progress, from 1
	Limit      int            `json:"limit"`                // the last attempt before the loop escalates
	Phase      Phase          `json:"phase"`                // where the attempt stands
	Passed     bool           `json:"passed,omitempty"`     // the loop finished: the work passed its ladder
	Book       Book           `json:"book"`                 // the findings, open and closed
	Failure    string         `json:"failure,omitempty"`    // how the last implementer session failed, for the next attempt
	Unreadable map[string]int `json:"unreadable,omitempty"` // reviewer id: unreadable answers in a row
	// Looked is, for each reviewer, the attempt it last looked at: the last one in which its report was taken into
	// the book. A reviewer is asked once about an attempt, so a round that stopped in its middle goes on with the
	// reviewers that have not answered; and Odin reads it to say what each reviewer has seen (spec §7.3).
	Looked map[string]int `json:"looked,omitempty"`
	// FirstLook is the attempt in which a reviewer's report was first taken into the book: the reviewers' first look
	// at the loop's work. 0 while no reviewer has looked.
	FirstLook int `json:"first_look,omitempty"`
	// Extra is the attempt the loop got beyond its bound, because the reviewers' first look came on its last attempt
	// and raised a blocking finding (spec §4.2, §7.3). A loop gets it once: 0 while it has not.
	Extra int `json:"extra,omitempty"`
	// Disputes are the implementer's disputes of this attempt that the ladder has not decided yet. Rejected
	// are those that did not hold in the latest attempt that disputed: the next attempt is told, and a loop
	// that runs out of attempts with one of them still open escalates as disputed.
	Disputes []gungnir.Dispute `json:"disputes,omitempty"`
	Rejected []Rejection       `json:"rejected,omitempty"`
}

// NewState starts a loop at attempt 1.
func NewState(cfg Config) *State {
	phase := PhaseImplement
	if cfg.ChecksFirst && len(cfg.Checks) > 0 {
		phase = PhaseChecks
	}
	return &State{Attempt: 1, Limit: cfg.Attempts, Phase: phase}
}

// Extend gives an escalated loop another full set of attempts, after an operator sent the work back
// (spec §7.3). The findings stay, and a reviewer that was unreadable is asked again. The first look and the extra
// attempt stay as they were: a loop that had its extra attempt, or whose reviewers looked before, gets none in the
// new set; one whose reviewers never looked still may, once.
func (s *State) Extend(cfg Config) {
	s.Limit = max(s.Limit, s.Attempt+cfg.Attempts-1)
	s.Unreadable = nil
}

// Reopen sends a loop back for another set of attempts after something downstream refused its work, such
// as the merge gate (spec §4.5). A loop that passed starts a new attempt, with attempts up to the full
// set again; one that has not finished is extended as an operator's rejection extends it. The findings
// stay, open or closed, as they were, and so do the first look and the extra attempt, as Extend keeps them.
func (s *State) Reopen(cfg Config) {
	if !s.Passed {
		s.Extend(cfg)
		return
	}
	s.Passed = false
	s.Attempt++
	s.Phase, s.Failure, s.Unreadable = PhaseImplement, "", nil
	s.Limit = max(s.Limit, s.Attempt+cfg.Attempts-1)
}

// Input is what an implementer attempt needs besides its prompt.
type Input struct {
	Open        []gungnir.Finding // the findings to fix
	Rejected    []Rejection       // the implementer's disputes that did not hold last attempt, and why
	LastFailure string            // how the last implementer session ended, when it failed
}

// CheckOutcome is how one check ended on this attempt.
type CheckOutcome struct {
	Passed bool
	Check  string // the check's name
	// Findings are what a failed check reports, one per failure (ygg.check/v1, read by gleipnir): each is open,
	// has the id check-<name>-<12 hex> and the check as its source. A failing check's outcome always carries at
	// least one finding: when its result lists no failure (no typed result, a crash, a timeout), the check
	// package gives one, check-<name>-result. Book.CheckFailed refuses an outcome without.
	Findings []gungnir.Finding
	Proof    string   // when it passed: the evidence that it ran and passed, which closes its findings
	Failed   []string // the ids of the tests the typed result says failed
	// PassedTests are the ids of the tests the typed result says ran and passed (ygg.check/v1 passed_tests). A
	// dispute holds only on a test listed here.
	PassedTests []string
	// Unavailable is set when the check could not run because a service that the sandbox gives it did not answer
	// (ygg.check/v1: every failure is of the kind service, spec §9.5). It says which, in the check's words. Such an
	// outcome judges nothing: Passed is false, and its Findings, Failed and PassedTests are not read. The loop asks
	// for the check once more in the same attempt, and gives up with check-unavailable when it says so again.
	Unavailable string
}

// Steps are the side effects of a loop, which Odin implements. A step that stops the loop for a budget
// cap or a quota returns a *gungnir.CapError or a *QuotaError; a session that failed as an agent does
// returns an *AgentFailure; anything else is an error the loop passes on.
type Steps interface {
	// Implement runs one implementer session, fresh, and commits what it did. The attempt counts from 1. It
	// returns the implementer's answer, read and decoded as a ygg.implement/v1 document: one that can't be
	// read is an *AgentFailure.
	Implement(ctx context.Context, attempt int, in Input) (schema.Implement, error)
	// Check runs one check of the ladder on the committed work.
	Check(ctx context.Context, attempt int, name string) (CheckOutcome, error)
	// Review runs one read-only reviewer and returns its report, read and decoded as a ygg.review/v1
	// document: an answer that can't be read is an *UnreadableError. open is what it reported before and
	// still holds open; passed lists the checks that passed on this attempt. Steps that are also SideBySide take
	// calls of it for several reviewers of one attempt at once.
	Review(ctx context.Context, attempt int, reviewer string, open []gungnir.Finding, passed []string) (schema.Review, error)
	// Changed says what changed in the work between the attempt the reviewer last looked at and this one, for a
	// later look that raises a new finding (spec §4.6, Book.ReviewLater). It runs no session. known is false when
	// that can't be said, as for a state saved before the commit of a look was kept: the look is then judged as a
	// first look, and nothing is lowered.
	Changed(ctx context.Context, attempt int, reviewer string, looked int) (changed Changed, known bool, err error)
	// Record writes the changes to the findings to the ledger.
	Record(attempt int, changes []Change) error
	// Save keeps the loop's state, durably, before the loop goes on.
	Save(s *State) error
}

// OutcomeKind says how a run of the loop ended.
type OutcomeKind string

const (
	Passed    OutcomeKind = "passed"    // no blocking finding is open: the work may go on
	Escalated OutcomeKind = "escalated" // the loop gave up: a person decides (spec §7.3)
	Capped    OutcomeKind = "capped"    // a budget cap is reached: the run stops at budget-cap, resumable
	Paused    OutcomeKind = "paused"    // the provider takes no more requests for now: the run pauses, resumable
)

// Reasons a loop escalates.
const (
	ReasonExhausted  = "attempts-exhausted"
	ReasonDisputed   = "finding-disputed" // the implementer disputed a finding that no check settled
	ReasonUnreadable = "reviewer-unreadable"
	ReasonBlocked    = "implementer-blocked" // the implementer answered that it could not do the work: a person decides
	// ReasonReviewerBlocked: a reviewer answered twice in a row that it could not review the work.
	ReasonReviewerBlocked = "reviewer-blocked"
	// ReasonCheckUnavailable: a check could not reach a service it needs, twice in one attempt (spec §7.3). The
	// work was not judged: no finding is raised and no attempt is used.
	ReasonCheckUnavailable = "check-unavailable"
)

// Outcome is how a run of the loop ended.
type Outcome struct {
	Kind     OutcomeKind
	Attempts int // the attempt the loop ended in
	// Escalated: why, in words, and the findings still open.
	Reason string
	Detail string
	Open   []gungnir.Finding
	// Escalated as reviewer-unreadable or reviewer-blocked: the reviewer that ended the round.
	Reviewer string
	// Escalated as check-unavailable: the check, and the service that did not answer, in the check's words.
	Check   string
	Service string
	// Capped: the cap. Paused: why the provider takes no more requests for now.
	Cap   *gungnir.CapError
	Quota *QuotaError
}

// Run runs the loop from where st stands until it passes, escalates, or must stop. It changes st and
// saves it at every boundary. Any other error ends the run of the loop as it is: an infrastructure
// failure, transient failures that outlasted their retries, a hard stop of Odin's, a cancelled context.
func Run(ctx context.Context, cfg Config, st *State, steps Steps) (Outcome, error) {
	if st.Passed {
		return Outcome{Kind: Passed, Attempts: st.Attempt}, nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return Outcome{}, err
		}
		if st.Phase == PhaseChecks {
			out, done, err := ladder(ctx, cfg, st, steps, true)
			if err != nil || done {
				return out, err
			}
			// The work failed a check: the first session starts, told of the findings. The next boundary saves.
			st.Phase = PhaseImplement
		}
		if st.Phase == PhaseImplement {
			if st.Attempt > st.Limit {
				if ids := disputedBlocking(st); len(ids) > 0 {
					return escalate(st, ReasonDisputed, disputeDetail(st, ids))
				}
				return escalate(st, ReasonExhausted, exhausted(cfg, st))
			}
			if err := steps.Save(st); err != nil {
				return Outcome{}, err
			}
			ans, err := steps.Implement(ctx, st.Attempt, Input{Open: st.Book.Open(), Rejected: st.Rejected, LastFailure: st.Failure})
			var af *AgentFailure
			switch {
			case err == nil && ans.Blocked != nil:
				// The attempt ends here: no check or reviewer judges work its author says it could not do. A
				// person decides; if they send it back, the next attempt starts and is told why.
				o, _ := escalate(st, ReasonBlocked, ans.Blocked.Reason)
				st.Failure, st.Disputes, st.Rejected = "you answered that you were blocked: "+ans.Blocked.Reason, nil, nil
				st.Attempt, st.Phase, st.Unreadable = st.Attempt+1, PhaseImplement, nil
				return o, steps.Save(st)
			case err == nil:
				// What this attempt disputes replaces what the last one did.
				st.Failure, st.Phase, st.Disputes, st.Rejected = "", PhaseLadder, ans.Disputes, nil
				if err := steps.Save(st); err != nil {
					return Outcome{}, err
				}
			case errors.As(err, &af):
				// A session that failed as an agent does is an attempt used (spec §12).
				st.Failure = af.Reason
				st.Attempt++
				continue
			default:
				return stopped(st, err)
			}
		}
		out, done, err := ladder(ctx, cfg, st, steps, false)
		if err != nil || done {
			return out, err
		}
		st.Attempt, st.Phase, st.Unreadable = st.Attempt+1, PhaseImplement, nil
	}
}

// ladder judges the attempt's work. done is true when the loop ends here: it passed, escalated or
// must stop. Otherwise the work failed the ladder, and the next attempt starts. early is the run of the checks before
// the first session: the disputes and the reviewers have nothing to judge yet, so only the checks run.
func ladder(ctx context.Context, cfg Config, st *State, steps Steps, early bool) (out Outcome, done bool, err error) {
	var passed []string
	ran := map[string]CheckOutcome{} // this attempt's outcomes, by check: the disputes are settled on them
	clear := true
	for _, name := range cfg.Checks {
		co, err := check(ctx, st, steps, name)
		if err != nil {
			return Outcome{}, true, err
		}
		if co.Unavailable != "" {
			// The work was not judged. The attempt stands at its ladder, with its number: when a person sends
			// it back, the checks run again on the same work, and the implementer does not.
			o, err := escalate(st, ReasonCheckUnavailable, fmt.Sprintf("check %s could not run, twice in attempt %d: %s", name, st.Attempt, co.Unavailable))
			o.Check, o.Service = name, co.Unavailable
			return o, true, err
		}
		ran[name] = co
		var changes []Change
		var cerr error
		if co.Passed {
			passed = append(passed, name)
			changes, cerr = st.Book.CheckPassed(st.Attempt, name, co.Proof)
		} else {
			clear = false
			changes, cerr = st.Book.CheckFailed(st.Attempt, name, co.Findings)
		}
		if cerr != nil {
			return Outcome{}, true, cerr
		}
		// Saved with each rung, so a stop in the middle of the ladder repeats no line of the ledger.
		if err := recorded(st, steps, changes); err != nil {
			return Outcome{}, true, err
		}
		if !co.Passed {
			break // the ladder stops at the first rung that fails: the slower ones wait
		}
	}
	if !early {
		if out, stop, err := settleDisputes(cfg, st, steps, ran); err != nil || stop {
			return out, true, err
		}
	}
	if clear && !early {
		if out, stop, err := round(ctx, cfg, st, steps, passed); err != nil || stop {
			return out, true, err
		}
	}
	if clear && len(st.Book.Blocking()) == 0 {
		st.Passed = true
		if err := steps.Save(st); err != nil {
			return Outcome{}, true, err
		}
		return Outcome{Kind: Passed, Attempts: st.Attempt}, true, nil
	}
	if clear && !early && st.Attempt == st.Limit && st.FirstLook == st.Attempt && st.Extra == 0 {
		// The reviewers' first look came on the last attempt, because every attempt before it failed a check or was
		// lost, and a blocking finding is open. The implementer has not had an attempt to answer a reviewer: the loop
		// gets one more, once (spec §4.2, §7.3). The next boundary saves it.
		st.Limit++
		st.Extra = st.Limit
	}
	return Outcome{}, false, nil
}

// SideBySide is what Steps may also do (change reviewers-side-by-side): say, before a round of reviews, whether
// reviewers, those of the round in the graph's order, may be asked at the same time. Steps that say yes take calls of
// Review from several goroutines at once, one for each reviewer, and no call of another step meanwhile. Steps without
// it have their reviewers asked one after another.
type SideBySide interface {
	SideBySide(attempt int, reviewers []string) bool
}

// reply is a reviewer's answer to one ask: its report, or the error of its session.
type reply struct {
	report schema.Review
	err    error
}

// round asks the reviewers of an attempt whose checks all passed. Every reviewer looks at it, whatever a reviewer
// before it found (spec §9.5): the next attempt gets every finding at once. One that already looked at this attempt is
// not asked again, so a round that stopped in its middle goes on where it stopped. stop is true when the loop ends
// here.
//
// When the steps let them (SideBySide), the reviewers that have not looked are asked at the same time, each with what
// it is given today: its own open findings and the checks that passed. Nothing in st changes while they run. Then
// their answers are taken one by one in the graph's order, whatever order they came in, so the book and the ledger
// are those of the reviewers asked one after another. An answer that can't be used is asked again on its own, in that
// order (review). When a reviewer ends the round, for a cap, a quota or an escalation, the later reviewers' answers
// are still taken (late), and the outcome is that of the first reviewer, in the graph's order, that ended it. Any
// other error ends the round at once.
func round(ctx context.Context, cfg Config, st *State, steps Steps, passed []string) (out Outcome, stop bool, err error) {
	var pending []string
	for _, rv := range cfg.Reviewers {
		if st.Looked[rv] != st.Attempt {
			pending = append(pending, rv)
		}
	}
	sb, ok := steps.(SideBySide)
	if !ok || len(pending) < 2 || !sb.SideBySide(st.Attempt, slices.Clone(pending)) {
		for _, rv := range pending {
			if out, stop, err := review(ctx, st, steps, rv, passed, nil); err != nil || stop {
				return out, true, err
			}
		}
		return Outcome{}, false, nil
	}
	replies := make([]reply, len(pending))
	var wg sync.WaitGroup
	for i, rv := range pending {
		open := st.Book.OpenFrom(rv)
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := steps.Review(ctx, st.Attempt, rv, open, slices.Clone(passed))
			replies[i] = reply{r, err}
		}()
	}
	wg.Wait()
	var ended *Outcome
	for i, rv := range pending {
		if ended != nil {
			if err := late(ctx, st, steps, rv, passed, replies[i]); err != nil {
				return Outcome{}, true, err
			}
			continue
		}
		out, stop, err := review(ctx, st, steps, rv, passed, &replies[i])
		switch {
		case err != nil:
			return Outcome{}, true, err
		case stop:
			ended = &out
		}
	}
	if ended != nil {
		return *ended, true, nil
	}
	return Outcome{}, false, nil
}

// late takes the answer of reviewer rv after an earlier reviewer of the round ended it. A report that can be used is
// taken; an answer that can't counts, as one in a row, and the reviewer is not asked again here: it is after the
// person's decision or the resume. A cap or a quota changes nothing: the round's outcome is the earlier reviewer's. Any
// other error is returned: the steps' own, which the loop never drops.
func late(ctx context.Context, st *State, steps Steps, rv string, passed []string, r reply) error {
	var af *AgentFailure
	var ue *UnreadableError
	var q *QuotaError
	_, isCap := IsCap(r.err)
	switch {
	case r.err == nil && r.report.Blocked == nil:
		changes, err := take(ctx, st, steps, rv, passed, gungnir.Report{Findings: r.report.Findings})
		var re *ReportError
		switch {
		case err == nil:
			return looked(st, steps, rv, changes)
		case !errors.As(err, &re):
			return err
		}
	case r.err == nil, errors.As(r.err, &ue), errors.As(r.err, &af):
	case isCap, errors.As(r.err, &q):
		return nil
	default:
		return r.err
	}
	if st.Unreadable == nil {
		st.Unreadable = map[string]int{}
	}
	st.Unreadable[rv]++
	return steps.Save(st)
}

// check runs one check of the ladder. A check that says a service it needs did not answer is asked once more, in
// the same attempt (spec §9.5): the first such outcome raises nothing and uses nothing. The outcome returned is
// the last one, so one that is still Unavailable said so twice. The count is not saved: a run of the loop that
// starts the ladder again, after a stop or a person's decision, gives each check its two tries again.
func check(ctx context.Context, st *State, steps Steps, name string) (CheckOutcome, error) {
	var co CheckOutcome
	for try := 0; try < 2; try++ {
		var err error
		if co, err = steps.Check(ctx, st.Attempt, name); err != nil {
			return CheckOutcome{}, err
		}
		if co.Passed && co.Unavailable != "" {
			return CheckOutcome{}, fmt.Errorf("check %s says it passed and that a service did not answer (%s)", name, co.Unavailable)
		}
		if co.Unavailable == "" {
			break
		}
	}
	return co, nil
}

// recorded writes changes to the ledger, then saves the state that holds them.
func recorded(st *State, steps Steps, changes []Change) error {
	if err := steps.Record(st.Attempt, changes); err != nil {
		return err
	}
	return steps.Save(st)
}

// review asks one reviewer, and asks it once more if its answer can't be used: an answer that can't be
// read, one that says it is blocked, one that drops a finding, one that closes a finding without proof, or a
// session that failed. Neither runs the implementer again. Twice in a row, the loop escalates (spec §4.6): as
// reviewer-blocked when the second answer said it was blocked, with its reason, and as reviewer-unreadable
// otherwise. stop is true when the loop ends here.
//
// first, when set, is the reviewer's answer to the round's ask, which ran beside the others' (round): it is used in
// place of the first ask.
func review(ctx context.Context, st *State, steps Steps, rv string, passed []string, first *reply) (out Outcome, stop bool, err error) {
	for {
		var report schema.Review
		if first != nil {
			report, err, first = first.report, first.err, nil
		} else {
			report, err = steps.Review(ctx, st.Attempt, rv, st.Book.OpenFrom(rv), passed)
		}
		var af *AgentFailure
		var ue *UnreadableError
		var why error
		blocked := ""
		switch {
		case err == nil && report.Blocked != nil:
			// A reviewer that says it could not do its work gave no report: it is asked once more, then a person decides.
			blocked = report.Blocked.Reason
		case err == nil:
			changes, rerr := take(ctx, st, steps, rv, passed, gungnir.Report{Findings: report.Findings})
			var re *ReportError
			if rerr != nil && !errors.As(rerr, &re) {
				return Outcome{}, true, rerr // the step that says what changed failed: the report is not taken
			}
			if rerr == nil {
				return Outcome{}, false, looked(st, steps, rv, changes)
			}
			why = rerr
		case errors.As(err, &ue):
			why = ue
		case errors.As(err, &af):
			why = af
		default:
			o, err := stopped(st, err)
			return o, true, err
		}
		if st.Unreadable == nil {
			st.Unreadable = map[string]int{}
		}
		st.Unreadable[rv]++
		if err := steps.Save(st); err != nil {
			return Outcome{}, true, err
		}
		switch {
		case st.Unreadable[rv] < 2:
		case blocked != "":
			o, err := escalate(st, ReasonReviewerBlocked, fmt.Sprintf("reviewer %s is blocked: %s", rv, blocked))
			o.Reviewer = rv
			return o, true, err
		default:
			o, err := escalate(st, ReasonUnreadable, fmt.Sprintf("reviewer %s gave an answer that can't be used twice in a row; the last time: %v", rv, why))
			o.Reviewer = rv
			return o, true, err
		}
	}
}

// looked records that reviewer rv's report of this attempt was taken, with changes, its changes to the book: the count
// of its answers that could not be used starts again, and the attempt is the one it last looked at. Then it writes
// the changes to the ledger and saves the state.
func looked(st *State, steps Steps, rv string, changes []Change) error {
	delete(st.Unreadable, rv)
	if st.Looked == nil {
		st.Looked = map[string]int{}
	}
	if st.FirstLook == 0 {
		st.FirstLook = firstLook(st)
	}
	st.Looked[rv] = st.Attempt
	return recorded(st, steps, changes)
}

// take puts a reviewer's report into the book. A look after the reviewer's first is a later look (spec §4.6): when
// its report raises a finding the book does not hold, the steps say what changed since the attempt the reviewer
// last looked at, and the book bounds the new findings by it. An error that is no *ReportError is the steps'.
func take(ctx context.Context, st *State, steps Steps, rv string, passed []string, report gungnir.Report) ([]Change, error) {
	looked := st.Looked[rv]
	raises := slices.ContainsFunc(report.Findings, func(f gungnir.Finding) bool { return st.Book.Records[f.ID] == nil })
	if looked == 0 || !raises {
		return st.Book.Review(st.Attempt, rv, passed, report)
	}
	changed, known, err := steps.Changed(ctx, st.Attempt, rv, looked)
	switch {
	case err != nil:
		return nil, err
	case !known:
		return st.Book.Review(st.Attempt, rv, passed, report)
	}
	return st.Book.ReviewLater(st.Attempt, rv, passed, report, changed)
}

// stopped turns a budget cap, or a provider that takes no more requests for now, into the loop's outcome, with the
// state saved; any other error is the caller's.
func stopped(st *State, err error) (Outcome, error) {
	var q *QuotaError
	switch c, isCap := IsCap(err); {
	case isCap:
		return Outcome{Kind: Capped, Attempts: st.Attempt, Cap: c}, nil
	case errors.As(err, &q):
		return Outcome{Kind: Paused, Attempts: st.Attempt, Quota: q}, nil
	}
	return Outcome{}, err
}

func escalate(st *State, reason, detail string) (Outcome, error) {
	return Outcome{Kind: Escalated, Attempts: min(st.Attempt, st.Limit), Reason: reason, Detail: detail, Open: st.Book.Open()}, nil
}

// firstLook is the attempt of the reviewers' first look, when a reviewer's report is taken and none was before: this
// attempt. A state saved before the first look was kept may hold earlier looks in Looked; the earliest of them
// stands for it, so such a loop is not taken for one whose reviewers never looked.
func firstLook(st *State) int {
	first := st.Attempt
	for _, a := range st.Looked {
		if a > 0 && a < first {
			first = a
		}
	}
	return first
}

func exhausted(cfg Config, st *State) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d attempts ended with %d blocking finding(s) open", st.Limit, len(st.Book.Blocking()))
	if st.Extra != 0 {
		fmt.Fprintf(&b, "; attempt %d was one more than the bound of %d attempts, given once because the reviewers first looked at attempt %d, the last within the bound",
			st.Extra, cfg.Attempts, st.FirstLook)
	}
	if st.Failure != "" {
		fmt.Fprintf(&b, "; the last session failed: %s", st.Failure)
	}
	return b.String()
}
