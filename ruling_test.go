package jormungandr

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir"
)

// ruling is what a person of "Example Studio" wrote when sending the work back.
const ruling = "The realm's rule on the bucket wins: the API makes it when it is missing."

// ruledBook is a book whose one reviewer finding a person overruled in attempt 3.
func ruledBook(t *testing.T) *Book {
	t.Helper()
	var b Book
	b.Review(1, "spec", passed, report(findIndexBlocker()))
	ch, err := b.OverruleByPerson(3, "spec-1", ruling, []string{"test"})
	if err != nil || len(ch) != 1 || ch[0].Kind != Overruled || !ch[0].ByPerson {
		t.Fatalf("OverruleByPerson() = %+v, %v", ch, err)
	}
	return &b
}

func TestAPersonOverrulesAnOpenFindingOfAReviewer(t *testing.T) {
	b := ruledBook(t)
	if len(b.Open()) != 0 || len(b.Blocking()) != 0 || len(b.OpenFrom("spec")) != 0 {
		t.Errorf("open %v", ids(b.Open()))
	}
	r := b.Records["spec-1"]
	if r.Status != gungnir.FindingOverruled || !r.OverruledByPerson || r.OverruledBy != "" || r.Closed != 3 || r.Attempts() != 3 {
		t.Errorf("record = %+v", r)
	}
	if want := "A person overruled it: " + ruling; r.Proof != want {
		t.Errorf("proof = %q, want %q", r.Proof, want)
	}
	// The change is the one of a dispute that holds, and says who did it: no check settled anything.
	var other Book
	other.Review(1, "spec", passed, report(findIndexBlocker()))
	ch, _ := other.OverruleByPerson(3, "spec-1", ruling, nil)
	if len(ch) != 1 || ch[0].Check != "" || ch[0].Finding.Status != gungnir.FindingOverruled || ch[0].Attempts != 3 {
		t.Errorf("change = %+v", ch)
	}
	// A dispute's overruling does not say a person did it.
	if d := overruledBook(t).Records["spec-1"]; d.OverruledByPerson {
		t.Errorf("a dispute's record says a person overruled it: %+v", d)
	}
	// A saved state says it too, and one saved before this change reads as a check's overruling.
	raw, err := json.Marshal(b)
	if err != nil || !strings.Contains(string(raw), `"overruled_by_person":true`) {
		t.Fatalf("saved book = %s, %v", raw, err)
	}
	var back Book
	if err := json.Unmarshal(raw, &back); err != nil || !back.Records["spec-1"].OverruledByPerson {
		t.Errorf("read back: %+v, %v", back.Records["spec-1"], err)
	}
	old := `{"records":{"spec-1":{"id":"spec-1","source":"spec","severity":"blocker","location":"web/list.js:12","claim":"c","status":"overruled","proof":"p","raised":1,"closed":2,"overruled_by":"test"}}}`
	var before Book
	if err := json.Unmarshal([]byte(old), &before); err != nil || before.Records["spec-1"].OverruledByPerson || before.Records["spec-1"].OverruledBy != "test" {
		t.Errorf("an old state: %+v, %v", before.Records["spec-1"], err)
	}
}

func TestAPersonsReasonIsBoundedAsAProof(t *testing.T) {
	var b Book
	b.Review(1, "spec", passed, report(findIndexBlocker()))
	if _, err := b.OverruleByPerson(2, "spec-1", strings.Repeat("é", 3*gungnir.MaxProof), nil); err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(b.Records["spec-1"].Proof)); n != gungnir.MaxProof {
		t.Errorf("the proof has %d characters, want %d", n, gungnir.MaxProof)
	}
}

func TestAPersonOverrulesOnlyAnOpenFindingOfAReviewer(t *testing.T) {
	var b Book
	failed(&b, 1, finding("check-test", "test", gungnir.SeverityBlocker))
	// A check's finding under an id outside the checks' space: its source still says what it is.
	failed(&b, 1, finding("vet-1", "vet", gungnir.SeverityBlocker))
	b.Review(1, "spec", passed, report(findIndexBlocker(), finding("spec-2", "spec", gungnir.SeverityMajor)))
	b.Review(2, "spec", []string{"unit"}, report(findIndexBlocker(), fixed(finding("spec-2", "spec", gungnir.SeverityMajor), "api/auth.go:42; check unit passed")))
	before, _ := json.Marshal(b)
	checks := []string{"test", "vet"}
	for id, reason := range map[string]string{
		"check-test": ruling, // a check's finding, by its id
		"vet-1":      ruling, // a check's finding, by its source
		"nope":       ruling, // not in the book
		"spec-2":     ruling, // closed: not open
		"spec-1":     " \n",  // an open finding, and no reason
	} {
		ch, err := b.OverruleByPerson(3, id, reason, checks)
		if err == nil || len(ch) != 0 {
			t.Errorf("OverruleByPerson(%s, %q) = %+v, %v", id, reason, ch, err)
		}
	}
	if after, _ := json.Marshal(b); string(after) != string(before) {
		t.Errorf("a refusal changed the book:\n%s\n%s", before, after)
	}
	if _, err := b.OverruleByPerson(3, "spec-1", ruling, checks); err != nil {
		t.Fatal(err)
	}
	if _, err := b.OverruleByPerson(4, "spec-1", ruling, checks); err == nil {
		t.Error("an overruled finding was overruled again")
	}
}

func TestAReviewerRepeatingAFindingAPersonOverruledReopensItOnlyAtAnotherLocation(t *testing.T) {
	same := findIndexBlocker()
	b := ruledBook(t)
	// An empty report is fine, as for a dispute's overruling; so is the claim again at the same place.
	if ch, err := b.Review(4, "spec", passed, report()); err != nil || len(ch) != 0 {
		t.Errorf("an empty report: %+v, %v", ch, err)
	}
	if ch, err := b.Review(4, "spec", passed, report(same)); err != nil || len(ch) != 0 || len(b.Blocking()) != 0 {
		t.Errorf("a repeat at the same place: %+v, %v, blocking %v", ch, err, ids(b.Blocking()))
	}
	// A reviewer can neither close it as fixed nor overrule it itself.
	if ch, err := b.Review(4, "spec", passed, report(fixed(same, "web/list.js:12; check test passed"))); err != nil || len(ch) != 0 {
		t.Errorf("a fixed report: %+v, %v", ch, err)
	}
	moved := same
	moved.Location = "web/list.js:40"
	ch, err := b.Review(4, "spec", passed, report(moved))
	if err != nil || len(ch) != 1 || ch[0].Kind != Reopened || ch[0].Reopens != 1 || len(b.Blocking()) != 1 {
		t.Fatalf("a repeat at another place: %+v, %v", ch, err)
	}
	if r := b.Records["spec-1"]; r.OverruledByPerson || r.Closed != 0 || r.Status != gungnir.FindingOpen {
		t.Errorf("the reopened record = %+v", r)
	}
	// A dispute that then holds is a check's overruling, not a person's.
	if _, err := b.Overrule(5, findIndexDispute, settled); err != nil || b.Records["spec-1"].OverruledByPerson {
		t.Errorf("after a dispute held: %+v, %v", b.Records["spec-1"], err)
	}
}

func TestACheckThatFailsLaterDoesNotReopenAFindingAPersonOverruled(t *testing.T) {
	same := findIndexBlocker()
	for _, check := range []string{"test", "vet"} {
		b := ruledBook(t)
		failed(b, 4, finding("check-"+check, check, gungnir.SeverityBlocker))
		if r := b.Records["spec-1"]; r.CheckFailedSince {
			t.Errorf("after check %s failed: the record says a check that overruled it failed: %+v", check, r)
		}
		if ch, err := b.Review(4, "spec", passed, report(same)); err != nil || len(ch) != 0 {
			t.Errorf("after check %s failed, a repeat at the same place: %+v, %v", check, ch, err)
		}
		if r := b.Records["spec-1"]; r.Status != gungnir.FindingOverruled || !r.OverruledByPerson {
			t.Errorf("after check %s failed: record = %+v", check, r)
		}
	}
	// A state in which a person's overruling carries the mark of a failed check (it should not) still holds.
	b := ruledBook(t)
	b.Records["spec-1"].CheckFailedSince = true
	if ch, err := b.Review(4, "spec", passed, report(same)); err != nil || len(ch) != 0 {
		t.Errorf("with the mark set by hand: %+v, %v", ch, err)
	}
}
