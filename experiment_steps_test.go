package jormungandr

import (
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The two retrospectives of a loop experiment (loop experiments LX-T14): Retro A asks what the runs say about the
// factory and answers ygg.retro/v1, as the retro step does; Retro B asks whether the experiment could be trusted and
// answers ygg.experiment-retro/v1. Both are scratch sessions of the operator's retrospective role.

func TestTheExperimentRetroStepsParse(t *testing.T) {
	for _, want := range []struct {
		name   string
		output schema.Contract
	}{
		{"experiment-retro-factory", schema.ContractRetro},
		{"experiment-retro-method", schema.ContractExperimentRetro},
	} {
		s := parseStepFile(t, want.name)
		if s.Name != want.name || s.Version != "1.0.0" || s.Role != "retrospective" || !s.Scratch || s.Prompt != "prompt.md" {
			t.Errorf("%s = %+v", want.name, s)
		}
		if s.Output != string(want.output) {
			t.Errorf("%s's output = %q, want %q", want.name, s.Output, want.output)
		}
		if !slices.Equal(s.Input, []string{"brief", "project"}) {
			t.Errorf("%s's input = %v", want.name, s.Input)
		}
		if !slices.Equal(s.Skills, []string{want.name}) {
			t.Errorf("%s's skills = %v, want the skill of its own name", want.name, s.Skills)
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

func TestTheExperimentRetroPromptsSayWhatTheyRead(t *testing.T) {
	flat := func(name string) string { return strings.ToLower(strings.Join(strings.Fields(promptOf(t, name)), " ")) }
	every := map[string][]string{
		"experiment-retro-factory": {
			"`ygg.retro/v1`", "blind", "`brief`", "`project`", "the variant that would test it", "`screening:`",
			"not the experiment's method",
			// The layout of the blind copy, as experiment-retro-copy.py writes it (B-481).
			"`readme.md`", "`cells/<label>-<n>.json`", "`harness_causes`", "`cells/<label>-<n>/ledger.jsonl`",
			"`cells/<label>-<n>/transcripts/`", "`experiment.yaml`", "`weights.yaml`", "`run.log`", "`diagnostics.json`",
			// A ledger is a cell's own, so a `ledger:SEQ` alone does not say which: the entry names the cell.
			"names the cell",
		},
		"experiment-retro-method": {
			"`ygg.experiment-retro/v1`", "blind labels", "never changed", "cites one diagnostic", "`available: false`",
			"`noise_floor`", "`power`", "`gate_saturation`", "`clear_share`", "`order_effects`", "`weight_dominance`",
			"`judge_overlap`", "`confounding`", "`tooling_health`", "applies to the next experiment",
		},
	}
	for name, wants := range every {
		p := flat(name)
		for _, w := range wants {
			if !strings.Contains(p, strings.ToLower(w)) {
				t.Errorf("steps/%s/prompt.md lacks %q", name, w)
			}
		}
	}
}

// Retro B names every category of the contract, so that none is a surprise to the model.
func TestTheMethodRetroPromptNamesEveryCategory(t *testing.T) {
	p := promptOf(t, "experiment-retro-method")
	for _, c := range []string{schema.RetroNoise, schema.RetroPower, schema.RetroGate, schema.RetroConfounds,
		schema.RetroTaskCoverage, schema.RetroWeights, schema.RetroJudgeBias, schema.RetroTooling} {
		if !strings.Contains(p, "`"+c+"`") {
			t.Errorf("the prompt of experiment-retro-method does not name the category %s", c)
		}
	}
}
