package jormungandr

import (
	"path"
	"strconv"
	"strings"

	"github.com/ouroboric-dev/gungnir"
)

// Span is a run of lines of a file, both ends included, counted from 1.
type Span struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// Changed is what changed in the work since a reviewer's last look (spec §4.6): for each file that changed, by its
// path as a finding's location names it, the lines of the work as it is now that the change wrote. Where the
// change only took lines away, the caller gives the lines that now stand beside the gap. A file that changed and
// has no such line, one that was removed, has no span and nothing is near it.
type Changed map[string][]Span

// Reach is how far from a changed line a finding of a later look may lie and keep its severity (spec §4.6).
const Reach = 3

// Near reports whether location, a finding's file:line or file:line-line, is in a changed line or within Reach
// lines of one. A location that can't be read is near nothing.
func (c Changed) Near(location string) bool {
	file, lines, ok := strings.Cut(location, ":")
	if !ok {
		return false
	}
	first, last, ranged := strings.Cut(lines, "-")
	from, err := strconv.Atoi(first)
	if err != nil {
		return false
	}
	to := from
	if ranged {
		if to, err = strconv.Atoi(last); err != nil {
			return false
		}
	}
	file = path.Clean(file)
	for name, spans := range c {
		if path.Clean(name) != file {
			continue
		}
		for _, s := range spans {
			if from <= s.To+Reach && to >= s.From-Reach {
				return true
			}
		}
	}
	return false
}

// ReviewLater applies the report of a reviewer's later look: a look at a loop's work after its first. It is
// Review, with one more rule (spec §4.6): a finding that the report raises for the first time keeps its severity
// only when it is a blocker, or when changed.Near its location. Any other is recorded as minor, and its record
// and its Raised change say in Given what the reviewer gave. A finding that was open before the look is not
// changed by the rule.
//
// A finding recorded that way stays minor while its reviewer reports it again, also after it closed and came
// back, whatever changed in between: only a report that calls it a blocker lifts it, and then Given is empty again.
func (b *Book) ReviewLater(attempt int, reviewer string, passed []string, report gungnir.Report, changed Changed) ([]Change, error) {
	return b.review(attempt, reviewer, passed, report, func(f gungnir.Finding) bool {
		return f.Severity == gungnir.SeverityBlocker || changed.Near(f.Location)
	})
}

// bound applies the rule of a later look to a report's finding before the book takes it. r is the finding's
// record, nil for one the book does not hold; keeps says whether a new finding keeps its severity. It returns the
// finding as the book keeps it, and the severity the reviewer gave when the book keeps another.
func bound(r *Record, f gungnir.Finding, keeps func(gungnir.Finding) bool) (gungnir.Finding, gungnir.Severity) {
	lowered := r != nil && r.Given != "" || r == nil && keeps != nil && !keeps(f)
	if !lowered || f.Severity == gungnir.SeverityBlocker {
		return f, ""
	}
	given := f.Severity
	if r != nil && severityRank(r.Given) < severityRank(given) {
		given = r.Given // the highest the reviewer has given
	}
	if given == gungnir.SeverityMinor {
		return f, "" // nothing was lowered
	}
	f.Severity = gungnir.SeverityMinor
	return f, given
}
