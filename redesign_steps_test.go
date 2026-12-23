package jormungandr

import (
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The steps of the redesign graph (change 2026-12-23-redesign-steps): redesign-spec turns an approved proposal and a
// copy of the project into a full spec of the product as it will be.

var redesignStepShapes = []struct {
	name   string
	role   string
	input  []string
	output schema.Contract
}{
	{"redesign-spec", "planner", []string{"proposal", "project", "realm_rules", "decisions", "rejection", "refusal", "date", "resources"}, schema.ContractSpec},
	{"redesign-conformance", "reviewer", []string{"spec", "proposal", "project", "decisions", "resources"}, schema.ContractConformance},
	{"redesign-plan", "planner", []string{"spec", "proposal", "project", "decisions", "ui-design", "realm_rules", "rejection", "refusal", "date", "resources"}, schema.ContractPlan},
}

func TestTheRedesignStepsParse(t *testing.T) {
	for _, want := range redesignStepShapes {
		s := parseStepFile(t, want.name)
		if s.Name != want.name || s.Version != "1.0.0" || s.Role != want.role || !s.Scratch || s.Prompt != "prompt.md" {
			t.Errorf("%s = %+v", want.name, s)
		}
		if s.Output != string(want.output) {
			t.Errorf("%s's output = %q, want %q", want.name, s.Output, want.output)
		}
		if !slices.Equal(s.Input, want.input) {
			t.Errorf("%s's input = %v, want %v", want.name, s.Input, want.input)
		}
	}
}

var redesignDefaults = []struct {
	name    string
	turns   int
	timeout string
}{
	{"redesign-spec", 80, "60m"},
	{"redesign-conformance", 30, "30m"},
	{"redesign-plan", 60, "45m"},
}

func TestTheRedesignStepsDeclareTheirTurnsAndTimeout(t *testing.T) {
	for _, want := range redesignDefaults {
		s := parseStepFile(t, want.name)
		turns, ok := s.Params["turns"]
		if !ok || turns.Kind != schema.ParamCount || turns.Default != want.turns || turns.Min == nil || *turns.Min != 1 || turns.Max == nil || *turns.Max != 200 || turns.Sets != "max_turns" {
			t.Errorf("%s's turns = %+v", want.name, turns)
		}
		timeout, ok := s.Params["timeout"]
		if !ok || timeout.Kind != schema.ParamDuration || timeout.Default != want.timeout || timeout.Sets != "timeout" {
			t.Errorf("%s's timeout = %+v", want.name, timeout)
		}
	}
}

func TestTheRedesignSpecPromptSaysWhatItReads(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "redesign-spec")), " ")
	for _, w := range []string{
		"`project/`", "It is a copy", "what you write there is thrown away", "`ygg.spec/v1`", "every screen",
		"redesigned", "removed", "unchanged", "`umbrella.yaml`", "path", "realm", "version", "`consumes`", "the same order", "`AGENTS.md`", "differs",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/redesign-spec/prompt.md lacks %q", w)
		}
	}
	for _, w := range []string{"inputs/project", "ui-design"} {
		if strings.Contains(p, w) {
			t.Errorf("steps/redesign-spec/prompt.md says %q", w)
		}
	}
}

func TestTheRedesignConformancePromptChecksStatementsAgainstTheProject(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "redesign-conformance")), " ")
	for _, w := range []string{"not a deviation", "`project/`", "It is a copy", "`AGENTS.md`", "differs", "`ygg.conformance/v1`"} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/redesign-conformance/prompt.md lacks %q", w)
		}
	}
	for _, w := range []string{"Your input `design`", "realm_rules"} {
		if strings.Contains(p, w) {
			t.Errorf("steps/redesign-conformance/prompt.md says %q", w)
		}
	}
}

// A standalone web app has no API leaf and no data of its own (change 2026-12-23-web-only-product, step 7).
func TestTheRedesignSpecPromptTakesAStandaloneProduct(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "redesign-spec")), " ")
	for _, w := range []string{
		"A standalone web app", "`consumes` is empty", "no data of its own", "no model, field or storage",
		"a new read", "public, read-only API", "the proposal asks for it", "as given", "/api/", "never from memory",
		"rewrite, rename or prefix", "forms that send data", "accounts", "uploads", "payments", "`blocked`",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/redesign-spec/prompt.md lacks %q", w)
		}
	}
}

// A redesign changes data and the API where the approved proposal asks (change 2026-12-23-redesign-data-and-api).
func TestTheRedesignSpecPromptChangesDataAndTheAPIWhereTheProposalAsks(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "redesign-spec")), " ")
	for _, w := range []string{
		"where the proposal asks", "before and after", "new migration file", "never edit", "added, changed or removed",
		"a new operation beside the old one", "only when the proposal says so", "needs no login", "resource file",
		"adds no behaviour",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/redesign-spec/prompt.md lacks %q", w)
		}
	}
}

func TestTheRedesignConformancePromptReportsAnUnaskedDataOrAPIChange(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "redesign-conformance")), " ")
	for _, w := range []string{
		"stored data or an operation of the API that the proposal does not ask for", "does not say goes",
		"an exact word or value from a resource file", "what is new",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/redesign-conformance/prompt.md lacks %q", w)
		}
	}
}
