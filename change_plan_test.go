package jormungandr

import (
	"path"
	"regexp"
	"strings"
	"testing"
)

// The step change-plan (change 2026-12-12-change-graph, CG-T13, spec §3.6): a copy of plan that plans the tasks of a
// change from the delta, the proposal and a copy of the project. It differs from plan in three marked sections, as
// plan-bound does, and the drift test here is plan-bound's, by the same helpers.

// changePlanSections are the sections of steps/change-plan/prompt.md that differ from steps/plan/prompt.md, in their
// order, each with the sha256 of the text of plan's prompt that it stands in place of.
var changePlanSections = []section{
	{"reads the delta and the proposal and the project", "e6d031014a2f9440c6c4152d912a9e7c23d5dbb20226806e86ec3e33979144a6"},
	{"a task names the files and functions it changes", "54301de2cda0a7d1d156468252b8f03ebd11a2482dfb5e5b61769473f7db71e8"},
	{"no user interface design", "69b023b5387297f767e9b754e9b3387eaf578636873cfef35b44b17a1ddfb6a6"},
}

func changePlanDrift(plan, change string) []string {
	return copyDrift("change-plan", plan, change, changePlanSections)
}

// TestChangePlanDiffersFromPlanOnlyInItsSections: change-plan's prompt is plan's, byte for byte, outside its marked
// sections, and each section stands in place of the text of plan's prompt it was written against.
func TestChangePlanDiffersFromPlanOnlyInItsSections(t *testing.T) {
	for _, p := range changePlanDrift(promptOf(t, "plan"), promptOf(t, "change-plan")) {
		t.Error(p)
	}
}

// TestTheChangePlanDriftTestFailsOnDrift: a one-word edit to plan outside the sections, one to change-plan outside
// them, one to plan inside a section's text, and a lost end marker are each found.
func TestTheChangePlanDriftTestFailsOnDrift(t *testing.T) {
	plan, change := promptOf(t, "plan"), promptOf(t, "change-plan")
	for _, c := range []struct{ name, which, old, new string }{
		{"plan changes outside the sections", "plan", "Prefer S.", "Prefer M."},
		{"change-plan changes outside the sections", "change-plan", "Prefer S.", "Prefer M."},
		{"plan changes its first line", "plan", "# Plan:", "# The plan:"},
		{"plan changes its last lines", "plan", "and what is built\nfirst.", "and what is built first."},
		{"plan changes inside the text of the first section", "plan", "Its leaves are the only layers", "Its leaves are the only layer"},
		{"plan changes inside the text of the second section", "plan", "is the words the implementer reads, whole.", "is the words the implementer reads."},
		{"plan changes inside the text of the third section", "plan", "A component the product has unchanged", "A component the product has"},
		{"change-plan loses a section's end", "change-plan", "<!-- change-plan end -->\n", ""},
	} {
		p, b := plan, change
		target := &p
		if c.which == "change-plan" {
			target = &b
		}
		if !strings.Contains(*target, c.old) {
			t.Fatalf("%s: the text %q is not in %s's prompt", c.name, c.old, c.which)
		}
		*target = strings.Replace(*target, c.old, c.new, 1)
		if got := changePlanDrift(p, b); len(got) == 0 {
			t.Errorf("%s: the drift test finds nothing", c.name)
		}
	}
}

// TestChangePlansManifestIsACopyOfPlans: change-plan's step.yaml is plan's but for its header, its name and its input.
func TestChangePlansManifestIsACopyOfPlans(t *testing.T) {
	head, body := yamlHeader(string(readFile(t, path.Join("steps", "change-plan", "step.yaml"))))
	planHead, planBody := yamlHeader(string(readFile(t, path.Join("steps", "plan", "step.yaml"))))
	if planHead != "" {
		t.Fatalf("steps/plan/step.yaml has a header now; carry it into change-plan's:\n%s", planHead)
	}
	for _, want := range []string{"steps/plan", "2026-12-12-change-graph", "change_plan_test.go"} {
		if !strings.Contains(head, want) {
			t.Errorf("change-plan's header does not name %q:\n%s", want, head)
		}
	}
	if !regexp.MustCompile(`\b[0-9a-f]{40}\b`).MatchString(head) {
		t.Errorf("change-plan's header names no Jormungandr commit (40 hex):\n%s", head)
	}
	if got := changePlanManifestAsPlan(body); got != planBody {
		t.Errorf("steps/change-plan/step.yaml differs from steps/plan/step.yaml in more than its header, its name and "+
			"its input\n--- change-plan as plan:\n%s--- plan:\n%s", got, planBody)
	}
	if got := changePlanManifestAsPlan(strings.Replace(body, "version: 1.0.0", "version: 1.1.0", 1)); got == planBody {
		t.Error("the manifest's drift test finds no drift in a changed version")
	}
}

// changePlanManifestAsPlan undoes change-plan's two changes to plan's manifest: its name and its input.
func changePlanManifestAsPlan(body string) string {
	body = strings.Replace(body, "name: change-plan\n", "name: plan\n", 1)
	return strings.Replace(body, "input: [spec, proposal, project, decisions, realm_rules, rejection, refusal, date]",
		"input: [spec, design, decisions, ui-design, realm_rules, rejection, refusal, date]", 1)
}

// TestTheChangePlanPromptAsksForFilesAndFunctions: each task's text names the files and functions it changes; the
// prompt reads the copy as project/, never says ui-design, and answers ygg.plan/v1.
func TestTheChangePlanPromptAsksForFilesAndFunctions(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "change-plan")), " ")
	for _, want := range []string{
		"Your input `spec` is the approved delta", "Your input `proposal`", "`project/`", "It is a copy",
		"what you write there is thrown away", "Read it; do not edit it",
		"names the files and functions it changes", "the contract `ygg.plan/v1`",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("steps/change-plan/prompt.md does not say %q", want)
		}
	}
	for _, never := range []string{"ui-design", "inputs/project", "Your input `design`"} {
		if strings.Contains(prompt, never) {
			t.Errorf("steps/change-plan/prompt.md says %q", never)
		}
	}
	if s := parseStepFile(t, "change-plan"); s.Output != "ygg.plan/v1" {
		t.Errorf("change-plan's output = %q", s.Output)
	}
}
