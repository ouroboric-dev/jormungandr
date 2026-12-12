package jormungandr

import (
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The first steps of the change graph (change 2026-12-12-change-graph, CG-T12): proposal turns a change request into
// a proposal, and change-spec turns the proposal into a delta, both reading a copy of the project (spec §3.6).

var changeStepShapes = []struct {
	name   string
	input  []string
	output schema.Contract
}{
	{"proposal", []string{"brief", "project", "decisions", "rejection", "date"}, schema.ContractProposal},
	{"change-spec", []string{"proposal", "project", "realm_rules", "decisions", "rejection", "refusal", "date"}, schema.ContractDelta},
	{"change-plan", []string{"spec", "proposal", "project", "decisions", "realm_rules", "rejection", "refusal", "date"}, schema.ContractPlan},
}

func TestTheChangeStepsParse(t *testing.T) {
	for _, want := range changeStepShapes {
		s := parseStepFile(t, want.name)
		if s.Name != want.name || s.Version != "1.0.0" || s.Role != "planner" || !s.Scratch || s.Prompt != "prompt.md" {
			t.Errorf("%s = %+v", want.name, s)
		}
		if s.Output != string(want.output) {
			t.Errorf("%s's output = %q, want %q", want.name, s.Output, want.output)
		}
		if !slices.Equal(s.Input, want.input) {
			t.Errorf("%s's input = %v, want %v", want.name, s.Input, want.input)
		}
		turns, ok := s.Params["turns"]
		if !ok || turns.Default != 40 || turns.Sets != "max_turns" {
			t.Errorf("%s's turns = %+v", want.name, turns)
		}
		timeout, ok := s.Params["timeout"]
		if !ok || timeout.Default != "30m" || timeout.Sets != "timeout" {
			t.Errorf("%s's timeout = %+v", want.name, timeout)
		}
	}
}

func TestTheChangeStepPromptsSayWhatTheyRead(t *testing.T) {
	flat := func(name string) string { return strings.ToLower(strings.Join(strings.Fields(promptOf(t, name)), " ")) }
	every := map[string][]string{
		"proposal": {
			"`project/`", "It is a copy", "what you write there is thrown away",
			"widens nothing", "`open_questions`",
		},
		"change-spec": {
			"`project/`", "It is a copy", "what you write there is thrown away",
			"name only leaves the project lists", "quotes `was`", "`modified`", "`removed`",
		},
		"change-plan": {"`project/`", "It is a copy", "what you write there is thrown away"},
	}
	for name, wants := range every {
		p := flat(name)
		for _, w := range wants {
			if !strings.Contains(p, strings.ToLower(w)) {
				t.Errorf("steps/%s/prompt.md lacks %q", name, w)
			}
		}
		if name != "change-plan" && strings.Contains(p, "ui-design") { // change-plan says there is none
			t.Errorf("steps/%s/prompt.md names ui-design", name)
		}
		if strings.Contains(p, "inputs/project") {
			t.Errorf("steps/%s/prompt.md names inputs/project/: the copy is project/, beside out/ and design/", name)
		}
	}
}

// TestTheChangeStepPromptsKeepTheirContractsRules pins two lines the review fixed: only a removed requirement has
// `why` (the delta schema refuses it on added and modified), and proposal settles nothing the request leaves open.
func TestTheChangeStepPromptsKeepTheirContractsRules(t *testing.T) {
	flat := func(name string) string { return strings.ToLower(strings.Join(strings.Fields(promptOf(t, name)), " ")) }
	spec := flat("change-spec")
	if strings.Contains(spec, "in its `why` or in `notes`") || !strings.Contains(spec, "cite its id in `notes`") ||
		!strings.Contains(spec, "only a `removed` requirement has `why`") {
		t.Error("steps/change-spec/prompt.md must send decision citations to `notes` and give `why` to `removed` only")
	}
	prop := flat("proposal")
	if strings.Contains(prop, "decide what the request leaves open") ||
		!strings.Contains(prop, "a point the request leaves open is not a decision of yours") {
		t.Error("steps/proposal/prompt.md must not invite the agent to settle what the request leaves open")
	}
}
