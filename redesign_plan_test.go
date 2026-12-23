package jormungandr

import (
	"path"
	"regexp"
	"strings"
	"testing"
)

// The step redesign-plan (change 2026-12-23-redesign-steps): a copy of plan that plans changes to the existing code
// from the spec, the proposal, a copy of the project and the UI design. It differs from plan in four marked sections,
// and the drift test here is change-plan's, by the same helpers.

// redesignPlanSections are the sections of steps/redesign-plan/prompt.md that differ from steps/plan/prompt.md, in
// their order, each with the sha256 of the text of plan's prompt that it stands in place of.
var redesignPlanSections = []section{
	{"reads the spec the proposal and the project", "610e1920d7eb6cb460113ec19abb4c0fa0941d97a8607142e351e87fbbc48ff1"},
	{"a task names the files and functions it changes", "54301de2cda0a7d1d156468252b8f03ebd11a2482dfb5e5b61769473f7db71e8"},
	{"changes of the api add then move then remove", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	{"the shell first and old tests with their screen", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
}

func redesignPlanDrift(plan, redesign string) []string {
	return copyDrift("redesign-plan", plan, redesign, redesignPlanSections)
}

// TestRedesignPlanDiffersFromPlanOnlyInItsSections: redesign-plan's prompt is plan's, byte for byte, outside its marked
// sections, and each section stands in place of the text of plan's prompt it was written against.
func TestRedesignPlanDiffersFromPlanOnlyInItsSections(t *testing.T) {
	for _, p := range redesignPlanDrift(promptOf(t, "plan"), promptOf(t, "redesign-plan")) {
		t.Error(p)
	}
}

// TestTheRedesignPlanDriftTestFailsOnDrift: an edit to either prompt outside the sections, one to plan inside a
// section's text, and a lost end marker are each found.
func TestTheRedesignPlanDriftTestFailsOnDrift(t *testing.T) {
	plan, redesign := promptOf(t, "plan"), promptOf(t, "redesign-plan")
	for _, c := range []struct{ name, which, old, new string }{
		{"plan changes outside the sections", "plan", "Prefer S.", "Prefer M."},
		{"redesign-plan changes outside the sections", "redesign-plan", "Prefer S.", "Prefer M."},
		{"plan changes its first line", "plan", "# Plan:", "# The plan:"},
		{"plan changes its last lines", "plan", "and what is built\nfirst.", "and what is built first."},
		{"plan changes inside the text of the first section", "plan", "is the approved design.", "is the design."},
		{"plan changes inside the text of the second section", "plan", "is the words the implementer reads, whole.", "is the words the implementer reads."},
		{"redesign-plan loses a section's end", "redesign-plan", "<!-- redesign-plan end -->\n", ""},
	} {
		p, b := plan, redesign
		target := &p
		if c.which == "redesign-plan" {
			target = &b
		}
		if !strings.Contains(*target, c.old) {
			t.Fatalf("%s: the text %q is not in %s's prompt", c.name, c.old, c.which)
		}
		*target = strings.Replace(*target, c.old, c.new, 1)
		if got := redesignPlanDrift(p, b); len(got) == 0 {
			t.Errorf("%s: the drift test finds nothing", c.name)
		}
	}
}

// TestRedesignPlansManifestIsACopyOfPlans: redesign-plan's step.yaml is plan's but for its header, its name, its input
// and its turns and timeout defaults.
func TestRedesignPlansManifestIsACopyOfPlans(t *testing.T) {
	head, body := yamlHeader(string(readFile(t, path.Join("steps", "redesign-plan", "step.yaml"))))
	planHead, planBody := yamlHeader(string(readFile(t, path.Join("steps", "plan", "step.yaml"))))
	if planHead != "" {
		t.Fatalf("steps/plan/step.yaml has a header now; carry it into redesign-plan's:\n%s", planHead)
	}
	for _, want := range []string{"steps/plan", "2026-12-23-redesign-steps", "redesign_plan_test.go"} {
		if !strings.Contains(head, want) {
			t.Errorf("redesign-plan's header does not name %q:\n%s", want, head)
		}
	}
	if !regexp.MustCompile(`\b[0-9a-f]{40}\b`).MatchString(head) {
		t.Errorf("redesign-plan's header names no Jormungandr commit (40 hex):\n%s", head)
	}
	if got := redesignPlanManifestAsPlan(body); got != planBody {
		t.Errorf("steps/redesign-plan/step.yaml differs from steps/plan/step.yaml in more than its header, its name, "+
			"its input and its defaults\n--- redesign-plan as plan:\n%s--- plan:\n%s", got, planBody)
	}
	if got := redesignPlanManifestAsPlan(strings.Replace(body, "version: 1.0.0", "version: 1.1.0", 1)); got == planBody {
		t.Error("the manifest's drift test finds no drift in a changed version")
	}
}

// redesignPlanManifestAsPlan undoes redesign-plan's changes to plan's manifest: its name, its input and its defaults.
func redesignPlanManifestAsPlan(body string) string {
	body = strings.Replace(body, "name: redesign-plan\n", "name: plan\n", 1)
	body = strings.Replace(body, "input: [spec, proposal, project, decisions, ui-design, realm_rules, rejection, refusal, date, resources]",
		"input: [spec, design, decisions, ui-design, realm_rules, rejection, refusal, date, resources]", 1)
	body = strings.Replace(body, "default: 60\n", "default: 40\n", 1)
	return strings.Replace(body, "default: 45m\n", "default: 30m\n", 1)
}

// TestTheRedesignPlanPromptReadsTheProjectAndTheUIDesign: the prompt reads the copy as project/, keeps the UI design,
// asks for the files and functions each task changes, and answers ygg.plan/v1.
func TestTheRedesignPlanPromptReadsTheProjectAndTheUIDesign(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "redesign-plan")), " ")
	for _, want := range []string{
		"`project/`", "It is a copy", "what you write there is thrown away", "Your input `proposal`", "`ui-design`",
		"names the files and functions it changes", "shell", "first", "old test", "`AGENTS.md`", "differs",
		"the contract `ygg.plan/v1`",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("steps/redesign-plan/prompt.md does not say %q", want)
		}
	}
	for _, never := range []string{"inputs/project", "Your input `design`"} {
		if strings.Contains(prompt, never) {
			t.Errorf("steps/redesign-plan/prompt.md says %q", never)
		}
	}
	if s := parseStepFile(t, "redesign-plan"); s.Output != "ygg.plan/v1" {
		t.Errorf("redesign-plan's output = %q", s.Output)
	}
}

// TestTheRedesignPlanPromptOrdersAPIChangesSoEveryPointerMoveIsAccepted: a pointer move of the API refuses one that
// removes or changes what the web app's copy of the contract has (change 2026-12-23-redesign-data-and-api).
func TestTheRedesignPlanPromptOrdersAPIChangesSoEveryPointerMoveIsAccepted(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "redesign-plan")), " ")
	for _, w := range []string{
		"**Add, move, remove.**", "refuses an API that removes or changes", "end-to-end tests", "new operation beside the old one",
		"new migration file", "takes it out of the web app's copy of the contract", "depends on",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/redesign-plan/prompt.md does not say %q", w)
		}
	}
}
