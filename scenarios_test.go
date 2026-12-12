package jormungandr

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir/process"
	"github.com/ouroboric-dev/gungnir/schema"
)

// The parts of a graph with scenarios (change 2026-12-12-binding-contract-and-scenarios, CS-T12): the step scenarios
// writes the product's scenarios from the spec, the binding contract and the UI design, and the loop
// implement-scenarios, a copy of implement, runs the scenarios that are due as its last rung.

// TestTheScenariosStepsManifestParses: scenarios is a scratch planner, as contract is, that reads the approved spec,
// the binding contract (the contract node's output), the realm's step patterns and the UI design, and answers the
// scenarios ygg.scenarios/v1.
func TestTheScenariosStepsManifestParses(t *testing.T) {
	s := parseStepFile(t, "scenarios")
	if s.Name != "scenarios" || s.Role != "planner" || !s.Scratch || s.Prompt != "prompt.md" {
		t.Errorf("scenarios = %+v", s)
	}
	if s.Output != string(schema.ContractScenarios) {
		t.Errorf("scenarios' output = %q, want %q", s.Output, schema.ContractScenarios)
	}
	want := []string{"spec", "contract", schema.SourceScenarioSteps, "design", "ui-design", "decisions", "rejection",
		"refusal", "date"}
	if !slices.Equal(s.Input, want) {
		t.Errorf("scenarios' input = %v, want %v", s.Input, want)
	}
}

// implementScenariosFile is the loop of a graph with scenarios.
var implementScenariosFile = path.Join("loops", "implement-scenarios", "loop.yaml")

// TestTheImplementScenariosLoopParses: implement-scenarios runs the scenarios that are due, and its implementer reads
// the scenarios its task names.
func TestTheImplementScenariosLoopParses(t *testing.T) {
	l, err := schema.ParseLoop(implementScenariosFile, readFile(t, implementScenariosFile))
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "implement-scenarios" || !l.Scenarios || l.Implementer != schema.LoopImplementerLeaf ||
		l.Output != string(schema.ContractImplement) {
		t.Errorf("implement-scenarios = %+v", l)
	}
	if !slices.Contains(l.Input, schema.SourceScenarios) {
		t.Errorf("implement-scenarios' input %v lacks %s", l.Input, schema.SourceScenarios)
	}
}

// pinnedParts are the parts this change must not touch, beside the twelve legacy prompts (promptHashes): implement's
// manifest, which software uses, so software's fingerprint stays (process library spec §3.8), and the prompts of the
// steps contract and plan-bound. A change to one of them is a change of its own, which moves its pin here.
var pinnedParts = []struct{ file, sha256 string }{
	{"loops/implement/loop.yaml", "9368ada42e18b4b2598451290d59e9c6662601a2dba801a39d0f6ccf3e015ed1"},
	{"steps/contract/prompt.md", "8117e9542810edc46a0895778f4627d37186355e419ce7ba5389c17690293e9b"},
	{"steps/plan-bound/prompt.md", "f71bdb19c57257154a223db6cf5f1310ee75f2b0070498d0893a9ff95295ad84"},
}

// TestTheImplementLoopAndTheBoundPromptsAreUnchanged: implement's manifest and the bound steps' prompts keep their
// bytes.
func TestTheImplementLoopAndTheBoundPromptsAreUnchanged(t *testing.T) {
	for _, p := range pinnedParts {
		if got := sha256Hex(string(readFile(t, p.file))); got != p.sha256 {
			t.Errorf("%s changed: sha256 %s, pinned %s", p.file, got, p.sha256)
		}
	}
}

// TestImplementScenariosIsACopyOfImplement: implement-scenarios' loop.yaml is implement's, but for its header, its
// name, scenarios: true and the input scenarios. Its header says where it came from, at which commit, and why.
func TestImplementScenariosIsACopyOfImplement(t *testing.T) {
	head, body := yamlHeader(string(readFile(t, implementScenariosFile)))
	implHead, implBody := yamlHeader(string(readFile(t, loopFile)))
	if implHead != "" {
		t.Fatalf("loops/implement/loop.yaml has a header now; carry it into implement-scenarios':\n%s", implHead)
	}
	for _, want := range []string{"loops/implement", "B-336", "2026-12-12-binding-contract-and-scenarios",
		"scenarios_test.go"} {
		if !strings.Contains(head, want) {
			t.Errorf("implement-scenarios' header does not name %q:\n%s", want, head)
		}
	}
	if !regexp.MustCompile(`\b[0-9a-f]{40}\b`).MatchString(head) {
		t.Errorf("implement-scenarios' header names no Jormungandr commit (40 hex):\n%s", head)
	}
	for _, p := range implementScenariosDrift(body, implBody) {
		t.Error(p)
	}
}

// TestTheImplementScenariosDriftTestFailsOnDrift proves the drift test: a change to either loop that is not one of
// implement-scenarios' three is found, and so is a copy that loses one of the three.
func TestTheImplementScenariosDriftTestFailsOnDrift(t *testing.T) {
	_, body := yamlHeader(string(readFile(t, implementScenariosFile)))
	_, implBody := yamlHeader(string(readFile(t, loopFile)))
	for _, c := range []struct{ name, which, old, new string }{
		{"implement changes its version", "implement", "version: 1.0.0", "version: 1.1.0"},
		{"implement-scenarios changes its version", "implement-scenarios", "version: 1.0.0", "version: 1.1.0"},
		{"implement gains an input", "implement", ", rejection, refusal]", ", rejection, refusal, date]"},
		{"implement-scenarios gains an input", "implement-scenarios", ", rejection, refusal]",
			", rejection, refusal, date]"},
		{"implement changes a default", "implement", "default: 60", "default: 70"},
		{"implement-scenarios changes a default", "implement-scenarios", "default: 60", "default: 70"},
		{"implement-scenarios loses scenarios: true", "implement-scenarios", "scenarios: true\n", ""},
		{"implement-scenarios loses the input scenarios", "implement-scenarios", ", scenarios, ", ", "},
	} {
		b, i := body, implBody
		target := &i
		if c.which == "implement-scenarios" {
			target = &b
		}
		if !strings.Contains(*target, c.old) {
			t.Fatalf("%s: the text %q is not in %s's loop.yaml", c.name, c.old, c.which)
		}
		*target = strings.Replace(*target, c.old, c.new, 1)
		if got := implementScenariosDrift(b, i); len(got) == 0 {
			t.Errorf("%s: the drift test finds nothing", c.name)
		}
	}
}

// implementScenariosChanges are implement-scenarios' three changes to implement's manifest, each as the text of
// implement-scenarios and the text of implement it stands in place of: its name, scenarios: true, and the input
// scenarios, right after api_contract.
var implementScenariosChanges = []struct{ copy, implement string }{
	{"\nname: implement-scenarios\n", "\nname: implement\n"},
	{"\nscenarios: true\n", "\n"},
	{", api_contract, scenarios, ", ", api_contract, "},
}

// implementScenariosDrift lists how implement-scenarios' manifest (its body, with no header) differs from
// implement's: a change of the three it lacks or makes twice, and any other difference.
func implementScenariosDrift(body, implBody string) []string {
	body = "\n" + body
	for _, c := range implementScenariosChanges {
		if n := strings.Count(body, c.copy); n != 1 {
			return []string{fmt.Sprintf("loops/implement-scenarios/loop.yaml holds %q %d times, want once", c.copy, n)}
		}
		body = strings.Replace(body, c.copy, c.implement, 1)
	}
	if got := body[1:]; got != implBody {
		return []string{fmt.Sprintf("loops/implement-scenarios/loop.yaml differs from loops/implement/loop.yaml in more "+
			"than its header, its name, scenarios: true and the input scenarios: copy the change to implement here\n"+
			"--- implement-scenarios as implement:\n%s--- implement:\n%s", got, implBody)}
	}
	return nil
}

// scenariosGraph is a graph that uses the step scenarios and the loop implement-scenarios as software-scenarios will:
// the scenarios step's node reads the contract node's output, and is not named scenarios, the loop's built-in source.
const scenariosGraph = `name: all
version: 1.0.0
schema: 3
serves: [midgard-react]
nodes:
  - { id: design, step: jormungandr/design }
  - { id: spec, step: jormungandr/spec }
  - { id: conformance, step: jormungandr/conformance, reviews: spec }
  - { id: contract, step: jormungandr/contract }
  - { id: ui-outline, step: jormungandr/ui-outline }
  - { id: ui-recipes, step: jormungandr/ui-recipes }
  - { id: ui-design, kind: fanout, over: ui-outline, assemble: ygg.ui/v1, parallel: 1, nodes: [{ id: ui-screen, step: jormungandr/ui-screen }] }
  - { id: write-scenarios, step: jormungandr/scenarios }
  - { id: plan, step: jormungandr/plan-bound }
  - { id: reuse-review, step: jormungandr/reuse-review, reviews: plan }
  - { id: tasks, kind: foreach, over: tasks, nodes: [{ id: implement, loop: jormungandr/implement-scenarios }] }
  - { id: grade, kind: grade }
  - { id: retro, step: jormungandr/retro }
`

// TestAScenariosGraphResolves: a graph with the step and the loop resolves through the library's own folder; their
// joins type-check, the step resolves with contract's turns and timeout, and the loop with implement's, its reviewers
// and scenarios: true.
func TestAScenariosGraphResolves(t *testing.T) {
	res, err := resolveGraph(t, scenariosGraph)
	if err != nil {
		t.Fatal(err)
	}
	s := nodeByID(t, res.Flat, "write-scenarios")
	if s.Output != string(schema.ContractScenarios) || !slices.Contains(s.Input, "contract") ||
		!slices.Contains(s.Input, schema.SourceScenarioSteps) || s.MaxTurns != 40 || s.Timeout != schema.Duration(30*time.Minute) {
		t.Errorf("scenarios resolved to output %s, input %v, max_turns %d, timeout %v; want %s, with contract and %s, 40, 30m",
			s.Output, s.Input, s.MaxTurns, time.Duration(s.Timeout), schema.ContractScenarios, schema.SourceScenarioSteps)
	}
	impl := nodeByID(t, res.Flat, "implement")
	if !impl.Scenarios || !slices.Contains(impl.Input, schema.SourceScenarios) {
		t.Errorf("implement-scenarios resolved to scenarios %v, input %v; want true, with %s", impl.Scenarios,
			impl.Input, schema.SourceScenarios)
	}
	plain := nodeByID(t, mustResolve(t, allGraph("")).Flat, "implement")
	if impl.MaxTurns != plain.MaxTurns || impl.Timeout != plain.Timeout || impl.Attempts != plain.Attempts ||
		fmt.Sprint(impl.Reviewers) != fmt.Sprint(plain.Reviewers) {
		t.Errorf("implement-scenarios resolved to max_turns %d, timeout %v, attempts %d, reviewers %+v; want "+
			"implement's: %d, %v, %d, %+v", impl.MaxTurns, time.Duration(impl.Timeout), impl.Attempts, impl.Reviewers,
			plain.MaxTurns, time.Duration(plain.Timeout), plain.Attempts, plain.Reviewers)
	}
	for _, id := range []string{"design", "spec", "conformance", "ui-outline", "ui-recipes", "ui-screen", "reuse-review",
		"retro"} {
		if !slices.Equal(nodeByID(t, res.Flat, id).Input, nodeByID(t, mustResolve(t, allGraph("")).Flat, id).Input) {
			t.Errorf("%s's input differs in a graph with scenarios", id)
		}
	}
}

// TestTheScenariosPromptNamesOnlyItsInputs: the prompt names, in backticks, no built-in source and no node of a graph
// with scenarios that the step does not declare (gungnir's CheckPrompts refuses such a prompt when a graph loads).
func TestTheScenariosPromptNamesOnlyItsInputs(t *testing.T) {
	res := mustResolve(t, scenariosGraph)
	var ids []string
	for _, n := range res.Flat.All() {
		ids = append(ids, n.ID)
	}
	input := parseStepFile(t, "scenarios").Input
	for _, name := range schema.PromptInputs(promptOf(t, "scenarios"), ids) {
		if !slices.Contains(input, name) {
			t.Errorf("steps/scenarios/prompt.md names the input `%s`, which the step does not declare", name)
		}
	}
}

func mustResolve(t *testing.T, graph string) *process.Resolved {
	t.Helper()
	res, err := resolveGraph(t, graph)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// scenariosPromptWords are what the scenarios prompt must say: the subset of Gherkin that ygg.scenarios/v1 reads
// (gungnir schema/scenarios.go), its tags, the inputs the answer check reads, the spike's rules (proposal, stage 2),
// what the realm's generic steps do (midgard-react devcontainer/checks/scenarios/steps.js), and how the answer is
// handed back.
var scenariosPromptWords = []string{
	// the subset
	"One `Feature:` per file", "At most one `Background:`", "no tags on the `Background:`", "`Scenario:`",
	"`Given`, `When`, `Then`, `And` or `But`", "`with:`", `"""`, "comment",
	"`Scenario Outline`", "`Examples`", "`Rule`", "data table", "backticks", "content type", "`*`",
	"tags on the `Feature:`", "`# language:`", "a description under a `Scenario:` or a `Background:`",
	// the tags
	"`@api`", "`@browser`", "exactly one id tag", "`@S01`", "exactly one level tag",
	// the answer check
	"`scenario_steps`", "matches one pattern", "I call", "an `operationId` of your input `contract`",
	// the spike's rules
	"the sixth try", `not "after five tries"`, "the reason code", "not only its status",
	"Write every setup with \"I call\"", "never through the page",
	"exactly as your input `ui-design` names them",
	// the steps' meaning
	"`{run}`", "one value for each run of a scenario", "I keep", "dotted path", "path parameter",
	"Any other `{`", "exact accessible name", "exact label", "waits for the page", "is not the browser's",
	`\"\"\"`,
	// what the scenarios are
	"tests one rule", "unattended", "a scenario no task can unblock", "Example Studio",
	// the answer
	"`features_dir`", "`out/scenarios/`", "`check`", "`submit`", "`blocked`",
}

// TestTheScenariosPromptTeachesTheRules: the prompt says each word above.
func TestTheScenariosPromptTeachesTheRules(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "scenarios")), " ")
	for _, want := range scenariosPromptWords {
		if !strings.Contains(prompt, want) {
			t.Errorf("steps/scenarios/prompt.md does not say %q", want)
		}
	}
}

// realmStepPatterns reads the web realm's step patterns, as copied into testdata from midgard-react's
// devcontainer/checks/scenarios/steps.txt (CS-T14).
func realmStepPatterns(t *testing.T) []schema.StepPattern {
	t.Helper()
	patterns, err := schema.ParseStepPatterns(string(readFile(t, path.Join("testdata", "scenarios", "steps.txt"))))
	if err != nil {
		t.Fatal(err)
	}
	return patterns
}

// TestTheScenariosPromptShowsEveryStepPattern: the prompt gives each of the realm's patterns, in backticks, with
// what it does.
func TestTheScenariosPromptShowsEveryStepPattern(t *testing.T) {
	prompt := promptOf(t, "scenarios")
	for _, p := range realmStepPatterns(t) {
		if !strings.Contains(prompt, "`"+p.String()+"`") {
			t.Errorf("steps/scenarios/prompt.md does not show the step pattern `%s`", p)
		}
	}
}

// gherkinBlocks returns the text of each fenced gherkin block of a Markdown file.
func gherkinBlocks(md string) []string {
	var blocks []string
	for _, m := range regexp.MustCompile("(?ms)^```gherkin\n(.*?)^```\n").FindAllStringSubmatch(md, -1) {
		blocks = append(blocks, m[1])
	}
	return blocks
}

// TestTheScenariosPromptsExamplePassesTheCheck: the prompt's example feature file is one that the output's check and
// the answer check accept, with the realm's patterns and the operations of the contract step's example contract, so
// the example cannot drift from the subset. It holds an @api and a @browser scenario.
func TestTheScenariosPromptsExamplePassesTheCheck(t *testing.T) {
	blocks := gherkinBlocks(promptOf(t, "scenarios"))
	if len(blocks) != 1 {
		t.Fatalf("steps/scenarios/prompt.md holds %d gherkin blocks, want 1, the example feature file", len(blocks))
	}
	answer := schema.Scenarios{Files: []schema.FeatureFile{{Name: "sign-in.feature", Text: blocks[0]}}}
	if err := answer.Check(); err != nil {
		t.Fatalf("the example is refused by %s's check: %v", schema.ContractScenarios, err)
	}
	contracts := yamlBlocks(promptOf(t, "contract"))
	if len(contracts) != 1 {
		t.Fatalf("steps/contract/prompt.md holds %d yaml blocks, want 1", len(contracts))
	}
	ops, err := schema.APIContract{OpenAPI: contracts[0]}.Operations()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, op := range ops {
		ids = append(ids, op.ID)
	}
	if err := answer.CheckAnswer(realmStepPatterns(t), ids); err != nil {
		t.Fatalf("the example is refused by the answer check, with the realm's patterns and the operations %v: %v", ids, err)
	}
	scenarios, err := answer.Read(realmStepPatterns(t))
	if err != nil {
		t.Fatal(err)
	}
	levels := map[string]bool{}
	for _, s := range scenarios {
		levels[s.Level] = true
	}
	if !levels[schema.LevelAPI] || !levels[schema.LevelBrowser] {
		t.Errorf("the example's levels are %v, want an @api and a @browser scenario", levels)
	}
	if !strings.Contains(blocks[0], "Example Studio") {
		t.Error("the example is not Example Studio's")
	}
}
