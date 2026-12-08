package jormungandr

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir"
)

// at is a reviewer's open finding at a place.
func at(id, source string, sev gungnir.Severity, location string) gungnir.Finding {
	f := finding(id, source, sev)
	f.Location = location
	return f
}

// since is what changed since the reviewer's last look in these tests: lines 40 to 44 of api/auth.go.
var since = Changed{"api/auth.go": {{From: 40, To: 44}}}

// A reviewer's later look is bounded (spec §4.6): a finding it raises for the first time then keeps its severity
// when it is a blocker, or lies in a changed line or within three lines of one. Any other is kept as minor, and
// the book keeps the severity the reviewer gave.
func TestAFindingFirstRaisedOnALaterLookIsBoundedByWhatChanged(t *testing.T) {
	cases := map[string]struct {
		f     gungnir.Finding
		want  gungnir.Severity
		given gungnir.Severity
	}{
		"a blocker anywhere":                    {at("spec-2", "spec", gungnir.SeverityBlocker, "web/app.tsx:900"), gungnir.SeverityBlocker, ""},
		"a major on a changed line":             {at("spec-2", "spec", gungnir.SeverityMajor, "api/auth.go:42"), gungnir.SeverityMajor, ""},
		"a major three lines after the change":  {at("spec-2", "spec", gungnir.SeverityMajor, "api/auth.go:47"), gungnir.SeverityMajor, ""},
		"a major three lines before it":         {at("spec-2", "spec", gungnir.SeverityMajor, "api/auth.go:37"), gungnir.SeverityMajor, ""},
		"a major whose lines end beside it":     {at("spec-2", "spec", gungnir.SeverityMajor, "api/auth.go:30-37"), gungnir.SeverityMajor, ""},
		"a major four lines after the change":   {at("spec-2", "spec", gungnir.SeverityMajor, "api/auth.go:48"), gungnir.SeverityMinor, gungnir.SeverityMajor},
		"a major elsewhere in the file":         {at("spec-2", "spec", gungnir.SeverityMajor, "api/auth.go:200"), gungnir.SeverityMinor, gungnir.SeverityMajor},
		"a major in a file that did not change": {at("spec-2", "spec", gungnir.SeverityMajor, "api/store.go:42"), gungnir.SeverityMinor, gungnir.SeverityMajor},
		"a minor elsewhere":                     {at("spec-2", "spec", gungnir.SeverityMinor, "api/store.go:42"), gungnir.SeverityMinor, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var b Book
			if _, err := b.Review(1, "spec", passed, report()); err != nil {
				t.Fatal(err)
			}
			ch, err := b.ReviewLater(2, "spec", passed, report(c.f), since)
			if err != nil || len(ch) != 1 || ch[0].Kind != Raised {
				t.Fatalf("ReviewLater() = %+v, %v; want one finding raised", ch, err)
			}
			r := b.Records["spec-2"]
			if r.Severity != c.want || r.Given != c.given {
				t.Errorf("the record: severity %s, given %q; want %s, %q", r.Severity, r.Given, c.want, c.given)
			}
			if ch[0].Finding.Severity != c.want || ch[0].Given != c.given {
				t.Errorf("the change: severity %s, given %q; want %s, %q: the ledger line reads it", ch[0].Finding.Severity, ch[0].Given, c.want, c.given)
			}
			if blocks := len(b.Blocking()) == 1; blocks != (c.want != gungnir.SeverityMinor) {
				t.Errorf("Blocking() = %v for a finding kept as %s", ids(b.Blocking()), c.want)
			}
		})
	}
}

// The rule is for a later look only: on a first look a finding keeps the severity the reviewer gave, wherever it is.
func TestAFindingOfAFirstLookIsNotBounded(t *testing.T) {
	var b Book
	ch, err := b.Review(1, "spec", passed, report(at("spec-1", "spec", gungnir.SeverityMajor, "api/store.go:42")))
	if err != nil || len(ch) != 1 || ch[0].Given != "" || b.Records["spec-1"].Severity != gungnir.SeverityMajor || b.Records["spec-1"].Given != "" {
		t.Fatalf("Review() = %+v, %v, record %+v; a first look is not bounded", ch, err, b.Records["spec-1"])
	}
}

// A finding that was open before the later look is not changed by the rule: it keeps its severity, far from the
// change as it may be.
func TestAFindingThatWasOpenBeforeIsNotBounded(t *testing.T) {
	var b Book
	f := at("spec-1", "spec", gungnir.SeverityMajor, "api/store.go:42")
	b.Review(1, "spec", passed, report(f))
	ch, err := b.ReviewLater(2, "spec", passed, report(f), since)
	if err != nil || len(ch) != 0 {
		t.Fatalf("ReviewLater() = %+v, %v; the finding was open and is open", ch, err)
	}
	if r := b.Records["spec-1"]; r.Severity != gungnir.SeverityMajor || r.Given != "" || len(b.Blocking()) != 1 {
		t.Errorf("the record = %+v; a finding of the first look still blocks", r)
	}
}

// A finding kept as minor stays minor while its reviewer repeats it, also after it closed and came back: else the
// next look would undo the rule. Only a blocker lifts it, since a blocker always keeps its severity.
func TestAFindingKeptAsMinorStaysMinorUnlessItsReviewerCallsItABlocker(t *testing.T) {
	var b Book
	far := at("spec-2", "spec", gungnir.SeverityMajor, "api/store.go:42")
	b.Review(1, "spec", passed, report())
	b.ReviewLater(2, "spec", passed, report(far), since)
	if _, err := b.ReviewLater(3, "spec", passed, report(far), Changed{"api/store.go": {{From: 42, To: 42}}}); err != nil {
		t.Fatal(err)
	}
	if r := b.Records["spec-2"]; r.Severity != gungnir.SeverityMinor || r.Given != gungnir.SeverityMajor {
		t.Fatalf("repeated as major: %+v; want it kept as minor, given major", r)
	}
	if _, err := b.ReviewLater(4, "spec", passed, report(fixed(far, "api/store.go:42 is gone; check test passed")), since); err != nil {
		t.Fatal(err)
	}
	ch, err := b.ReviewLater(5, "spec", passed, report(far), since)
	if err != nil || len(ch) != 1 || ch[0].Kind != Reopened || ch[0].Finding.Severity != gungnir.SeverityMinor || ch[0].Given != gungnir.SeverityMajor {
		t.Fatalf("reopened: %+v, %v; want it back as minor, given major", ch, err)
	}
	blocker := far
	blocker.Severity = gungnir.SeverityBlocker
	if _, err := b.ReviewLater(6, "spec", passed, report(blocker), since); err != nil {
		t.Fatal(err)
	}
	if r := b.Records["spec-2"]; r.Severity != gungnir.SeverityBlocker || r.Given != "" || len(b.Blocking()) != 1 {
		t.Errorf("called a blocker: %+v; a blocker keeps its severity anywhere", r)
	}
}

// The severity the reviewer gave is saved with the loop's state, under "given".
func TestTheGivenSeverityIsSavedWithTheRecord(t *testing.T) {
	var b Book
	b.Review(1, "spec", passed, report())
	b.ReviewLater(2, "spec", passed, report(at("spec-2", "spec", gungnir.SeverityMajor, "api/store.go:42")), since)
	raw, err := json.Marshal(b)
	if err != nil || !strings.Contains(string(raw), `"given":"major"`) {
		t.Fatalf("the book as JSON = %s, %v", raw, err)
	}
	var back Book
	if err := json.Unmarshal(raw, &back); err != nil || back.Records["spec-2"].Given != gungnir.SeverityMajor {
		t.Errorf("read back: %+v, %v", back.Records["spec-2"], err)
	}
	plain, _ := json.Marshal(Record{Finding: finding("spec-1", "spec", gungnir.SeverityMajor), Raised: 1})
	if strings.Contains(string(plain), "given") {
		t.Errorf("a record that was not bounded = %s; it has no given severity", plain)
	}
}

// A report that breaks a rule changes nothing on a later look either.
func TestALaterReportThatBreaksARuleChangesNothing(t *testing.T) {
	var b Book
	b.Review(1, "spec", passed, report(finding("spec-1", "spec", gungnir.SeverityMajor)))
	_, err := b.ReviewLater(2, "spec", passed, report(at("spec-2", "spec", gungnir.SeverityMajor, "api/store.go:42")), since)
	var re *ReportError
	if !errors.As(err, &re) || len(b.Records) != 1 {
		t.Fatalf("ReviewLater() = %v, records %d; a report that drops an open finding is refused whole", err, len(b.Records))
	}
}

func TestNearSaysWhetherAPlaceIsInTheChangeOrWithinThreeLinesOfIt(t *testing.T) {
	c := Changed{"api/auth.go": {{From: 10, To: 12}, {From: 80, To: 80}}, "api/gone.go": nil}
	cases := map[string]bool{
		"api/auth.go:10":    true,
		"api/auth.go:7":     true,
		"api/auth.go:6":     false,
		"api/auth.go:15":    true,
		"api/auth.go:16":    false,
		"api/auth.go:1-7":   true,
		"api/auth.go:1-6":   false,
		"api/auth.go:16-76": false,
		"api/auth.go:16-77": true,
		"api/auth.go:83":    true,
		"api/other.go:10":   false,
		"api/gone.go:1":     false,
		"./api/auth.go:10":  true,
		"api/auth.go":       false,
		"api/auth.go:x":     false,
		"":                  false,
	}
	for loc, want := range cases {
		if got := c.Near(loc); got != want {
			t.Errorf("Near(%q) = %v, want %v", loc, got, want)
		}
	}
	if (Changed(nil)).Near("api/auth.go:10") {
		t.Error("nothing changed, and a place was near the change")
	}
}

// The loop asks what changed since a reviewer's last look when that reviewer raises a new finding on a later look,
// and a major outside the change does not hold the task: the loop passes, and the change it records says what the
// reviewer gave.
func TestAMajorOutsideTheChangeOnALaterLookDoesNotHoldTheTask(t *testing.T) {
	q := finding("q-1", "quality", gungnir.SeverityMajor)
	late := at("spec-2", "spec", gungnir.SeverityMajor, "api/store.go:42")
	f := &fakeSteps{
		review: map[string][]answer{
			"spec":    {{rev: rep()}, {rev: rep(late)}},
			"quality": {{rev: rep(q)}, {rev: rep(fixed(q, "api/auth.go:42 does it; check test passed"))}},
		},
		since: map[string]Changed{"spec": since},
	}
	st := NewState(cfg)
	out := run(t, st, f)
	if out.Kind != Passed || out.Attempts != 2 {
		t.Fatalf("Run() = %+v; want a pass in attempt 2: the late major is outside the change", out)
	}
	if !f.ran("changed 2 spec since 1") || f.ran("changed 2 quality since 1") || f.ran("changed 1 spec since 0") {
		t.Errorf("calls = %v; the loop asks what changed only for a later look that raises a new finding", f.calls)
	}
	i := slices.IndexFunc(f.changes, func(c Change) bool { return c.Finding.ID == "spec-2" })
	if i < 0 || f.changes[i].Kind != Raised || f.changes[i].Finding.Severity != gungnir.SeverityMinor || f.changes[i].Given != gungnir.SeverityMajor {
		t.Errorf("recorded = %+v; want spec-2 raised as minor, given major", f.changes)
	}
	if open := st.Book.Open(); len(open) != 1 || open[0].ID != "spec-2" {
		t.Errorf("open = %v; the finding is kept, for the report and the implementer's list", ids(open))
	}
}

// The same finding in the lines that changed holds the task, as before.
func TestAMajorInTheChangeOnALaterLookHoldsTheTask(t *testing.T) {
	q := finding("q-1", "quality", gungnir.SeverityMajor)
	late := at("spec-2", "spec", gungnir.SeverityMajor, "api/auth.go:45")
	f := &fakeSteps{
		review: map[string][]answer{
			"spec":    {{rev: rep()}, {rev: rep(late)}, {rev: rep(fixed(late, "api/auth.go:45 is right; check test passed"))}},
			"quality": {{rev: rep(q)}, {rev: rep(fixed(q, "api/auth.go:42 does it; check test passed"))}},
		},
		since: map[string]Changed{"spec": since},
	}
	out := run(t, NewState(cfg), f)
	if out.Kind != Passed || out.Attempts != 3 || !f.ran("implement 3") {
		t.Fatalf("Run() = %+v, calls %v; want the finding in the change to send the work back once more", out, f.calls)
	}
}

// When Odin can't say what changed since the last look (a state saved before it kept the commit), the look is
// judged as a first look: nothing is lowered on a guess.
func TestALaterLookWithNoKnownChangeIsNotBounded(t *testing.T) {
	late := at("spec-2", "spec", gungnir.SeverityMajor, "api/store.go:42")
	q := finding("q-1", "quality", gungnir.SeverityMajor)
	f := &fakeSteps{
		review: map[string][]answer{
			"spec":    {{rev: rep()}, {rev: rep(late)}, {rev: rep(late)}},
			"quality": {{rev: rep(q)}, {rev: rep(fixed(q, "api/auth.go:42 does it; check test passed"))}},
		},
		unknown: true,
	}
	st := NewState(cfg)
	out := run(t, st, f)
	if out.Kind != Escalated || st.Book.Records["spec-2"].Severity != gungnir.SeverityMajor || st.Book.Records["spec-2"].Given != "" {
		t.Fatalf("Run() = %+v, record %+v; want the major kept as given", out, st.Book.Records["spec-2"])
	}
}

// An error of the step that says what changed ends the run of the loop as it is, and the report is not taken: the
// reviewer has not looked, so a resume asks it again.
func TestAnErrorWhileReadingTheChangeEndsTheRunOfTheLoop(t *testing.T) {
	boom := errors.New("git: the commit is gone")
	q := finding("q-1", "quality", gungnir.SeverityMajor)
	f := &fakeSteps{
		review: map[string][]answer{
			"spec":    {{rev: rep()}, {rev: rep(at("spec-2", "spec", gungnir.SeverityMajor, "api/store.go:42"))}},
			"quality": {{rev: rep(q)}},
		},
		sinceErr: boom,
	}
	st := NewState(cfg)
	_, err := Run(context.Background(), cfg, st, f)
	if !errors.Is(err, boom) || st.Looked["spec"] != 1 || st.Book.Records["spec-2"] != nil {
		t.Fatalf("Run() = %v, Looked %v, record %+v; want the error, and the report not taken", err, st.Looked, st.Book.Records["spec-2"])
	}
}
