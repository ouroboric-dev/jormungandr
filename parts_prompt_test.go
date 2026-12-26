package jormungandr

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// A change of several repositories (yggdrasil's change 2026-12-25-changes-across-repositories, R15): the delta says
// which leaf relies on another, the plan has a part for each, and a part's sessions read the files it needs there.

// says fails for each of want that the prompt of step lacks, line breaks aside.
func says(t *testing.T, step string, want ...string) {
	t.Helper()
	prompt := strings.Join(strings.Fields(promptOf(t, step)), " ")
	for _, w := range want {
		if !strings.Contains(prompt, w) {
			t.Errorf("steps/%s/prompt.md does not say %q", step, w)
		}
	}
}

// examplePlan is the example in change-plan's prompt that has parts.
func examplePlan(t *testing.T) schema.Plan {
	t.Helper()
	for i, block := range strings.Split(promptOf(t, "change-plan"), "```") {
		text, ok := strings.CutPrefix(block, "json\n")
		if i%2 == 0 || !ok || !strings.Contains(text, `"parts"`) {
			continue
		}
		var p schema.Plan
		d := json.NewDecoder(strings.NewReader(text))
		d.DisallowUnknownFields()
		if err := d.Decode(&p); err != nil {
			t.Fatalf("the example with parts is no plan: %v", err)
		}
		return p
	}
	t.Fatal("steps/change-plan/prompt.md has no example with parts")
	return schema.Plan{}
}

// TestThePlanPromptTeachesParts: change-plan says when a plan has parts and when it must not, what a need gives, when
// it says live, and what a ring of needs means. Its example is one that Gungnir takes.
func TestThePlanPromptTeachesParts(t *testing.T) {
	says(t, "change-plan",
		"When your tasks are in more than one leaf, the plan has `parts`",
		"When they are all in one leaf, or your input `spec` is empty, send no `parts`",
		"`consumes`", "`project/umbrella.yaml`", "`go.mod`",
		"Send `live` only when the spec or a decision asks for it",
		"in their input merged_files",
		"send `blocked`", "two requests",
	)

	p := examplePlan(t)
	if err := schema.CheckParts(p); err != nil {
		t.Errorf("the example's parts are refused: %v", err)
	}
	if len(p.Parts) < 2 {
		t.Fatalf("the example has %d parts, want several", len(p.Parts))
	}
	var files, across bool
	leaf := map[string]string{}
	for _, task := range p.Tasks {
		leaf[task.ID] = task.Layer
	}
	for _, task := range p.Tasks {
		across = across || slices.ContainsFunc(task.DependsOn, func(id string) bool { return leaf[id] != task.Layer })
	}
	for _, part := range p.Parts {
		for _, n := range part.Needs {
			files = files || len(n.Files) > 0
			if n.Live != "" {
				t.Errorf("the example's part %s says live, which a plan says only when it is asked to", part.Repository)
			}
		}
	}
	if !files || !across {
		t.Errorf("the example shows a need with files: %v, a task that depends on one of another part: %v; want both", files, across)
	}
}

// TestTheOtherPlannersSendNoParts: a graph that asks for no parts refuses a plan that has them, so only change-plan's
// prompt speaks of them.
func TestTheOtherPlannersSendNoParts(t *testing.T) {
	for _, step := range []string{"plan", "plan-bound", "redesign-plan"} {
		if strings.Contains(promptOf(t, step), "`parts`") {
			t.Errorf("steps/%s/prompt.md speaks of `parts`", step)
		}
	}
}

// TestTheDeltaSaysWhatReliesOnWhat: change-spec writes each reliance down, and the reviewer of the delta reports one
// that is missing, in a delta alone: a full spec of a new product names no reliance, and must not get a deviation.
func TestTheDeltaSaysWhatReliesOnWhat(t *testing.T) {
	says(t, "change-spec", "relies on something new", "in `notes`", "`<leaf> relies on <leaf>: <what is new there>`",
		"none of them relies on another", "must be live")
	says(t, "conformance", "relies on something new", "This holds only for a delta", "`kind`", "is not a deviation")
}

// TestTheLoopReadsMergedFiles: the implementer and its three reviewers get the files that the task's part needs.
func TestTheLoopReadsMergedFiles(t *testing.T) {
	for _, name := range everyLoop {
		file := path.Join("loops", name, "loop.yaml")
		l, err := schema.ParseLoop(file, readFile(t, file))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(l.Input, schema.SourceMergedFiles) {
			t.Errorf("%s: input %v lacks %s", file, l.Input, schema.SourceMergedFiles)
		}
	}
	for _, name := range []string{"spec-compliance", "simplicity", "quality"} {
		if in := parseStepFile(t, name).Input; !slices.Contains(in, schema.SourceMergedFiles) {
			t.Errorf("steps/%s: input %v lacks %s", name, in, schema.SourceMergedFiles)
		}
	}
}

// TestThePromptsNameNoInputTheirStepLacks: a graph with a step whose prompt names an input that the step does not
// declare is refused when it is loaded. The planner writes about merged_files, which only the loop's sessions get.
func TestThePromptsNameNoInputTheirStepLacks(t *testing.T) {
	for _, name := range everyStep {
		s := parseStepFile(t, name)
		for _, in := range schema.PromptInputs(promptOf(t, name), nil) {
			if !slices.Contains(s.Input, in) {
				t.Errorf("steps/%s/prompt.md names the input %s, which step.yaml does not declare", name, in)
			}
		}
	}
}
