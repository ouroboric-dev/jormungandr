package jormungandr

import (
	"path"
	"regexp"
	"strings"
	"testing"
)

// The step change-plan (change 2026-12-12-change-graph, CG-T13, spec §3.6): a copy of plan that plans the tasks of a
// change from the delta, the proposal and a copy of the project. It differs from plan in marked sections (changePlanSections), as
// plan-bound does, and the drift test here is plan-bound's, by the same helpers.

// changePlanSections are the sections of steps/change-plan/prompt.md that differ from steps/plan/prompt.md, in their
// order, each with the sha256 of the text of plan's prompt that it stands in place of.
var changePlanSections = []section{
	{"reads the delta and the proposal and the project", "e6d031014a2f9440c6c4152d912a9e7c23d5dbb20226806e86ec3e33979144a6"},
	{"a task names the files and functions it changes", "54301de2cda0a7d1d156468252b8f03ebd11a2482dfb5e5b61769473f7db71e8"},
	{"the contract and the api paths only where the realm asks", "5e97d3a9ff94307fbb6208ec93c77473ea65f329272626f466cadf1b5abd18eb"},
	{"no user interface design", "69b023b5387297f767e9b754e9b3387eaf578636873cfef35b44b17a1ddfb6a6"},
	{"every task changes behaviour", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	{"the start script and the web app only where the realm asks", "b741125a0c5823a755372933ecaf47d81d9dedf97dce19fd22ee6eced1007308"},
	{"the parts of a change in several leaves", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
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
		{"plan changes inside the text of the third section", "plan", "The contract first.", "The contract second."},
		{"plan changes inside the text of the fourth section", "plan", "A component the product has unchanged", "A component the product has"},
		{"plan changes inside the text of the last section", "plan", "No task makes the API serve the web", "No task makes the API serve the web site"},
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
	return strings.Replace(body, "input: [spec, proposal, project, decisions, realm_rules, rejection, refusal, date, resources]",
		"input: [spec, design, decisions, ui-design, realm_rules, rejection, refusal, date, resources]", 1)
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
	for _, never := range []string{"ui-design", "inputs/project", "Your input `design`", "A change has no screens"} {
		if strings.Contains(prompt, never) {
			t.Errorf("steps/change-plan/prompt.md says %q", never)
		}
	}
	if s := parseStepFile(t, "change-plan"); s.Output != "ygg.plan/v1" {
		t.Errorf("change-plan's output = %q", s.Output)
	}
}

// TestTheChangePlanPromptAsksForNoApiPathOrContractUnconditionally: plan's cuts for a web product (paths under /api/,
// a task's contract with OpenAPI text, start.sh, the API not serving the web app) apply only where the leaf's realm
// rules ask for them, and nidavellir-go's do not. The prompt says so, and keeps none of plan's unconditional lines.
func TestTheChangePlanPromptAsksForNoApiPathOrContractUnconditionally(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "change-plan")), " ")
	for _, never := range []string{
		"Every path of the contract starts with `/api/`",
		"When a task changes the API's contract, give the full text",
		"A task that adds or calls a route also has `contract`",
		"No task writes a `start.sh` anywhere",
		"no task writes a `start.sh` anywhere, `/app/start.sh` included. No task makes the API serve the web app.",
	} {
		if strings.Contains(prompt, never) {
			t.Errorf("steps/change-plan/prompt.md says %q unconditionally", never)
		}
	}
	// Each sentence that names /api/ or the contract field says under which rules it applies.
	for _, sentence := range strings.Split(prompt, ". ") {
		if (strings.Contains(sentence, "`/api/") || strings.Contains(sentence, "in `contract`") ||
			strings.Contains(sentence, "also has `contract`")) && !strings.Contains(strings.ToLower(sentence), "where ") {
			t.Errorf("steps/change-plan/prompt.md: a sentence about /api/ or the contract field has no condition: %q", sentence)
		}
	}
	for _, want := range []string{
		"only where the realm asks", "Where the rules ask for none of these, a task has no `contract`",
		"where the rules of the task's leaf (your input `realm_rules`) ask for a contract",
		"a task follows its leaf's realm rules",
		"No user interface design.", "found in `project/`",
		"No task makes the API serve the web app",
	} {
		if !strings.Contains(strings.ToLower(prompt), strings.ToLower(want)) {
			t.Errorf("steps/change-plan/prompt.md does not say %q", want)
		}
	}
}

// TestChangePlanSaysWhatToDoWhenThereIsNoSpec: the change-small graph unbinds the spec input, so on a small change the
// prompt must say that the input is empty and what stands in its place: the proposal's success criteria as the
// requirements, and the leaves of the project as the only layers.
func TestChangePlanSaysWhatToDoWhenThereIsNoSpec(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "change-plan")), " ")
	for _, want := range []string{
		"On a small change there is no spec stage and this input is empty",
		"the proposal's success criteria are the requirements",
		"every one must be covered by a task",
		"the only layers a task may name are the leaves your input `project` lists",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("change-plan's prompt does not say %q", want)
		}
	}
}
