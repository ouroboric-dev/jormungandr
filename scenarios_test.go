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
	"go.yaml.in/yaml/v3"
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
		"refusal", "date", "resources"}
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
	// moved by steps-read-resources, which adds the input resources, and by cross-repo-T017, which adds merged_files
	{"loops/implement/loop.yaml", "7fabd7b258bfae956eb4cb16fd70a498a846f42c68cbce5a191176417509aed4"},
	{"steps/contract/prompt.md", "8117e9542810edc46a0895778f4627d37186355e419ce7ba5389c17690293e9b"},
	// moved by CS-T12b, whose section teaches the scenarios a task names
	{"steps/plan-bound/prompt.md", "ed6c3de74d7d2330023c0073ebfad622333ac35dccf2e4b57d153052bcd276be"},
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

// TestTheImplementScenariosLoopTakesScenariosTimeout: implement-scenarios has the param scenarios-timeout, a duration
// of 15m by default that sets the loop's scenarios_timeout, the scenarios rung's time limit (CS-T11c).
func TestTheImplementScenariosLoopTakesScenariosTimeout(t *testing.T) {
	l, err := schema.ParseLoop(implementScenariosFile, readFile(t, implementScenariosFile))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := l.Params["scenarios-timeout"]
	if !ok || p.Kind != schema.ParamDuration || fmt.Sprint(p.Default) != "15m" || p.Sets != "scenarios_timeout" {
		t.Errorf("implement-scenarios' param scenarios-timeout = %+v (present %v), want kind duration, default 15m, "+
			"sets scenarios_timeout", p, ok)
	}
}

// TestAGraphSetsTheScenariosTimeout: a loop use of implement-scenarios that sets scenarios-timeout, with with or
// through a graph param whose sets names the loop node's param, resolves with that ScenariosTimeout; one that does
// not resolves with the param's default, which is Gungnir's DefaultScenariosTimeout.
func TestAGraphSetsTheScenariosTimeout(t *testing.T) {
	use := "loop: jormungandr/implement-scenarios"
	if !strings.Contains(scenariosGraph, use+" }") || !strings.Contains(scenariosGraph, "\nnodes:\n") {
		t.Fatalf("the scenarios graph has no %q or no nodes", use)
	}
	for _, c := range []struct {
		name, with, params string
		want               schema.Duration
	}{
		{"unset", "", "", schema.DefaultScenariosTimeout},
		{"with", ", with: { scenarios-timeout: 25m }", "", schema.Duration(25 * time.Minute)},
		{"a graph param", "",
			"params:\n  scenarios-time: { kind: duration, default: 40m, sets: tasks.implement.scenarios-timeout }\n",
			schema.Duration(40 * time.Minute)},
	} {
		graph := strings.Replace(scenariosGraph, use+" }", use+c.with+" }", 1)
		graph = strings.Replace(graph, "\nnodes:\n", "\n"+c.params+"nodes:\n", 1)
		res := mustResolve(t, graph)
		if got := nodeByID(t, res.Flat, "implement").ScenariosTimeout; got != c.want {
			t.Errorf("%s: scenarios_timeout = %v, want %v", c.name, time.Duration(got), time.Duration(c.want))
		}
	}
	if schema.DefaultScenariosTimeout != schema.Duration(15*time.Minute) {
		t.Errorf("Gungnir's DefaultScenariosTimeout is %v, and the param's default 15m no longer matches it",
			time.Duration(schema.DefaultScenariosTimeout))
	}
}

// TestImplementScenariosIsACopyOfImplement: implement-scenarios' loop.yaml is implement's, but for its header, its
// name, scenarios: true, the input scenarios and the param scenarios-timeout. Its header says where it came from, at
// which commit, and why.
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
// implement-scenarios' four is found, and so is a copy that loses one of the four.
func TestTheImplementScenariosDriftTestFailsOnDrift(t *testing.T) {
	_, body := yamlHeader(string(readFile(t, implementScenariosFile)))
	_, implBody := yamlHeader(string(readFile(t, loopFile)))
	for _, c := range []struct{ name, which, old, new string }{
		{"implement changes its version", "implement", "version: 1.0.0", "version: 1.1.0"},
		{"implement-scenarios changes its version", "implement-scenarios", "version: 1.0.0", "version: 1.1.0"},
		{"implement gains an input", "implement", ", merged_files, resources]", ", merged_files, resources, date]"},
		{"implement-scenarios gains an input", "implement-scenarios", ", merged_files, resources]",
			", merged_files, resources, date]"},
		{"implement changes a default", "implement", "default: 60", "default: 70"},
		{"implement-scenarios changes a default", "implement-scenarios", "default: 60", "default: 70"},
		{"implement-scenarios loses scenarios: true", "implement-scenarios", "scenarios: true\n", ""},
		{"implement-scenarios loses the input scenarios", "implement-scenarios", ", scenarios, ", ", "},
		{"implement-scenarios loses the param scenarios-timeout", "implement-scenarios", scenariosTimeoutParam, ""},
		{"implement-scenarios changes scenarios-timeout's default", "implement-scenarios", "default: 15m", "default: 20m"},
		{"implement-scenarios gains another param", "implement-scenarios", "params:\n",
			"params:\n  rounds:\n    kind: count\n    default: 2\n    sets: attempts\n"},
		{"implement gains the param scenarios-timeout", "implement", "    sets: timeout\n",
			"    sets: timeout\n" + scenariosTimeoutParam},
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

// scenariosTimeoutParam is the one param implement-scenarios has and implement has not, with its comment: the
// scenarios rung's time limit (CS-T11c).
const scenariosTimeoutParam = `  # The scenarios rung's time limit (CS-T11c); a graph sets it through its loop node's param scenarios-timeout.
  scenarios-timeout:
    kind: duration
    default: 15m
    sets: scenarios_timeout
`

// implementScenariosChanges are implement-scenarios' four changes to implement's manifest, each as the text of
// implement-scenarios and the text of implement it stands in place of: its name, scenarios: true, the input
// scenarios, right after api_contract, and the param scenarios-timeout, right after timeout.
var implementScenariosChanges = []struct{ copy, implement string }{
	{"\nname: implement-scenarios\n", "\nname: implement\n"},
	{"\nscenarios: true\n", "\n"},
	{", api_contract, scenarios, ", ", api_contract, "},
	{"    sets: timeout\n" + scenariosTimeoutParam, "    sets: timeout\n"},
}

// implementScenariosDrift lists how implement-scenarios' manifest (its body, with no header) differs from
// implement's: a change of the four it lacks or makes twice, and any other difference.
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
			"than its header, its name, scenarios: true, the input scenarios and the param scenarios-timeout: copy the "+
			"change to implement here\n"+
			"--- implement-scenarios as implement:\n%s--- implement:\n%s", got, implBody)}
	}
	return nil
}

// scenariosGraph is a graph that uses the step scenarios and the loop implement-scenarios as software-scenarios will:
// the scenarios step's node reads the contract node's output, and is not named scenarios, the loop's built-in source.
// plan-bound reads its output as its input feature-scenarios.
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
  - { id: plan, step: jormungandr/plan-bound, bind: { feature-scenarios: write-scenarios } }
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
	plan := nodeByID(t, res.Flat, "plan")
	if !slices.Contains(plan.Input, "write-scenarios") || plan.InputNames["write-scenarios"] != "feature-scenarios" ||
		len(plan.Unbound) != 0 {
		t.Errorf("plan-bound resolved to input %v, names %v, unbound %v; want write-scenarios as feature-scenarios",
			plan.Input, plan.InputNames, plan.Unbound)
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
	"Any other `{name}` fails the step", "stays as it is", "exact accessible name", "exact label", "holds exactly",
	"in any case", "a string, a number or a boolean", "does not start with a digit", "waits for the page",
	"is not the browser's",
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

// realmStepPatterns reads the web realm's step patterns from testdata/scenarios/steps.txt: a byte-for-byte copy of
// midgard-react's devcontainer/checks/scenarios/steps.txt at 233f8791dc76cc173c34a1aa70286b829be1ec70 (CS-T14,
// midgard-react#65). Its own header speaks of the realm's folder, where steps.js sits beside it; here it stands alone.
// A change to the realm's patterns must be copied here, and the prompt's list of steps follows it
// (TestTheScenariosPromptShowsExactlyTheRealmsStepPatterns).
func realmStepPatterns(t *testing.T) []schema.StepPattern {
	t.Helper()
	patterns, err := schema.ParseStepPatterns(string(readFile(t, path.Join("testdata", "scenarios", "steps.txt"))))
	if err != nil {
		t.Fatal(err)
	}
	return patterns
}

// promptStepPatterns returns the patterns the prompt's list of steps shows: each item "- `pattern`: ..." between the
// heading "### The steps" and the paragraph on values.
func promptStepPatterns(prompt string) []string {
	start := strings.Index(prompt, "### The steps\n")
	end := strings.Index(prompt, "The values in a quoted argument")
	if start < 0 || end < start {
		return nil
	}
	var shown []string
	for _, m := range regexp.MustCompile("(?m)^- `([^`]+)`:").FindAllStringSubmatch(prompt[start:end], -1) {
		shown = append(shown, m[1])
	}
	return shown
}

// stepPatternDrift lists how the prompt's patterns differ from the realm's: one the prompt lacks, and one it shows
// that the realm does not have.
func stepPatternDrift(shown []string, realm []schema.StepPattern) []string {
	var want, problems []string
	for _, p := range realm {
		want = append(want, p.String())
		if !slices.Contains(shown, p.String()) {
			problems = append(problems, fmt.Sprintf("the prompt does not show the step pattern `%s`", p))
		}
	}
	for _, p := range shown {
		if !slices.Contains(want, p) {
			problems = append(problems, fmt.Sprintf("the prompt shows the step pattern `%s`, which the realm does not have", p))
		}
	}
	if len(shown) != len(want) && len(problems) == 0 {
		problems = append(problems, fmt.Sprintf("the prompt shows %d patterns, the realm has %d", len(shown), len(want)))
	}
	return problems
}

// TestTheScenariosPromptShowsExactlyTheRealmsStepPatterns: the prompt's list of steps is the realm's patterns, each
// once, no more and no fewer, with what it does.
func TestTheScenariosPromptShowsExactlyTheRealmsStepPatterns(t *testing.T) {
	realm := realmStepPatterns(t)
	shown := promptStepPatterns(promptOf(t, "scenarios"))
	for _, p := range stepPatternDrift(shown, realm) {
		t.Errorf("steps/scenarios/prompt.md: %s", p)
	}
	// The guard works both ways: a pattern too many and a pattern too few are each found.
	if len(stepPatternDrift(append(slices.Clone(shown), "I wait {int} seconds"), realm)) == 0 {
		t.Error("the pattern guard finds no extra pattern in the prompt")
	}
	if len(shown) > 0 && len(stepPatternDrift(shown[1:], realm)) == 0 {
		t.Error("the pattern guard finds no missing pattern in the prompt")
	}
}

// textBlocks returns the text of each fenced text block of a Markdown file.
func textBlocks(md string) []string {
	var blocks []string
	for _, m := range regexp.MustCompile("(?ms)^```text\n(.*?)^```\n").FindAllStringSubmatch(md, -1) {
		blocks = append(blocks, m[1])
	}
	return blocks
}

// TestTheScenariosPromptsSnippetsMatchThePatterns: each step snippet of the prompt (a fenced text block of steps),
// read as the steps of one scenario, is of the subset and matches the realm's patterns. Its operations belong to no
// example contract, so they are not checked.
func TestTheScenariosPromptsSnippetsMatchThePatterns(t *testing.T) {
	blocks := textBlocks(promptOf(t, "scenarios"))
	if len(blocks) == 0 {
		t.Fatal("steps/scenarios/prompt.md holds no text block of steps")
	}
	for i, b := range blocks {
		if err := snippetMatches(b, realmStepPatterns(t)); err != nil {
			t.Errorf("the prompt's step snippet %d is refused: %v\n%s", i+1, err, b)
		}
	}
	if err := snippetMatches(blocks[0]+"    And I wait 5 seconds\n", realmStepPatterns(t)); err == nil {
		t.Error("a snippet with a step no pattern matches is accepted")
	}
}

// snippetMatches reads a snippet of steps as the steps of one @api scenario, with the realm's patterns.
func snippetMatches(snippet string, patterns []schema.StepPattern) error {
	text := "Feature: A snippet\n\n  @api @S01\n  Scenario: The snippet\n" + snippet
	_, err := schema.Scenarios{Files: []schema.FeatureFile{{Name: "snippet.feature", Text: text}}}.Read(patterns)
	return err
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
	for _, p := range reasonDrift(t, scenarios, contracts[0]) {
		t.Error(p)
	}
	// The guard works: a reason code the contract does not give that answer is found.
	wrong := strings.Replace(blocks[0], `400 "invalid_body"`, `400 "no_such_reason"`, 1)
	if wrong == blocks[0] {
		t.Fatal(`the example has no line "the answer is 400 \"invalid_body\""`)
	}
	bad, err := schema.Scenarios{Files: []schema.FeatureFile{{Name: "sign-in.feature", Text: wrong}}}.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(reasonDrift(t, bad, contracts[0])) == 0 {
		t.Error(`the reason guard accepts "the answer is 400 \"no_such_reason\""`)
	}
}

var (
	callStep   = regexp.MustCompile(`^I call "([^"]*)"( with:)?$`)
	reasonStep = regexp.MustCompile(`^the answer is ([0-9]+) "([^"]*)"$`)
)

// reasonDrift lists each step "the answer is N "code"" of the scenarios whose code is not a reason code of the
// answer N of the operation last called before it, in the contract: an enum or const of a string property of the
// answer's body, at its top or one level down.
func reasonDrift(t *testing.T, scenarios []schema.Scenario, contract string) []string {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(contract), &doc); err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, s := range scenarios {
		op := ""
		for _, step := range s.Steps {
			if m := callStep.FindStringSubmatch(step.Text); m != nil {
				op = m[1]
				continue
			}
			m := reasonStep.FindStringSubmatch(step.Text)
			if m == nil {
				continue
			}
			codes := reasonCodes(doc, op, m[1])
			if !slices.Contains(codes, m[2]) {
				problems = append(problems, fmt.Sprintf("%s: %q: the contract's answer %s of %q has the reason codes %v",
					s.ID, step.Text, m[1], op, codes))
			}
		}
	}
	return problems
}

// reasonCodes returns the reason codes of the answer status of the operation id of an OpenAPI document: the values of
// the enum or const of each string property of each media type's schema, at the top or one level down, with local
// $refs followed.
func reasonCodes(doc map[string]any, id, status string) []string {
	var codes []string
	paths, _ := doc["paths"].(map[string]any)
	for _, item := range paths {
		methods, _ := item.(map[string]any)
		for _, o := range methods {
			op, _ := o.(map[string]any)
			if op["operationId"] != id {
				continue
			}
			responses, _ := op["responses"].(map[string]any)
			answer, _ := deref(doc, responses[status]).(map[string]any)
			content, _ := answer["content"].(map[string]any)
			for _, media := range content {
				m, _ := media.(map[string]any)
				codes = append(codes, schemaReasons(doc, m["schema"], 2)...)
			}
		}
	}
	return codes
}

// schemaReasons returns the enum and const values of the string properties of an object schema, depth levels down.
func schemaReasons(doc map[string]any, s any, depth int) []string {
	obj, _ := deref(doc, s).(map[string]any)
	props, _ := obj["properties"].(map[string]any)
	var codes []string
	for _, p := range props {
		prop, _ := deref(doc, p).(map[string]any)
		if prop["type"] == "string" {
			if c, ok := prop["const"].(string); ok {
				codes = append(codes, c)
			}
			enum, _ := prop["enum"].([]any)
			for _, e := range enum {
				if c, ok := e.(string); ok {
					codes = append(codes, c)
				}
			}
		} else if depth > 1 {
			codes = append(codes, schemaReasons(doc, prop, depth-1)...)
		}
	}
	return codes
}

// deref follows a local $ref of an OpenAPI document, once.
func deref(doc map[string]any, v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	ref, ok := m["$ref"].(string)
	if !ok || !strings.HasPrefix(ref, "#/") {
		return v
	}
	var at any = doc
	for _, key := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		node, _ := at.(map[string]any)
		at = node[key]
	}
	return at
}
