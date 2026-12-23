package jormungandr

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The steps of a graph with a binding contract (change 2026-12-12-binding-contract-and-scenarios, CS-T03): contract
// writes the API's whole contract before any code, and plan-bound, a copy of plan, plans tasks that build it.

func parseStepFile(t *testing.T, name string) *schema.Step {
	t.Helper()
	file := path.Join("steps", name, "step.yaml")
	s, err := schema.ParseStep(file, readFile(t, file))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func promptOf(t *testing.T, name string) string {
	t.Helper()
	return string(readFile(t, path.Join("steps", name, "prompt.md")))
}

// TestTheContractStepsManifestParses: contract is a scratch planner that reads the approved spec and design and the
// realms' rules, and answers the contract ygg.contract/v1.
func TestTheContractStepsManifestParses(t *testing.T) {
	s := parseStepFile(t, "contract")
	if s.Name != "contract" || s.Role != "planner" || !s.Scratch || s.Prompt != "prompt.md" {
		t.Errorf("contract = %+v", s)
	}
	if s.Output != string(schema.ContractAPI) {
		t.Errorf("contract's output = %q, want %q", s.Output, schema.ContractAPI)
	}
	want := []string{"spec", "design", "decisions", "realm_rules", "rejection", "refusal", "date", "resources"}
	if !slices.Equal(s.Input, want) {
		t.Errorf("contract's input = %v, want %v", s.Input, want)
	}
}

// TestThePlanBoundStepsManifestParses: plan-bound answers a plan, and reads the binding contract as its input
// contract, the id of the contract step's node in a graph, and the scenarios as its input feature-scenarios, which a
// graph binds to its scenarios node (CS-T12b). It is not named scenarios: that is the loop's built-in source.
func TestThePlanBoundStepsManifestParses(t *testing.T) {
	s := parseStepFile(t, "plan-bound")
	if s.Name != "plan-bound" || s.Output != string(schema.ContractPlan) {
		t.Errorf("plan-bound = %+v", s)
	}
	for _, in := range []string{"contract", "feature-scenarios"} {
		if !slices.Contains(s.Input, in) {
			t.Errorf("plan-bound's input %v lacks %s", s.Input, in)
		}
	}
	if slices.Contains(s.Input, schema.SourceScenarios) {
		t.Errorf("plan-bound's input %v holds %s, the loop's built-in source", s.Input, schema.SourceScenarios)
	}
}

// TestEachBoundStepsPromptNamesItsInputs: each input the manifest declares is named in the prompt, as `name`, so
// the session knows what it reads.
func TestEachBoundStepsPromptNamesItsInputs(t *testing.T) {
	for _, name := range boundSteps {
		prompt := promptOf(t, name)
		for _, in := range parseStepFile(t, name).Input {
			// The section Odin writes names the resource files, and a run without resource files has no such
			// section, so no prompt names `resources`.
			if in == "resources" {
				continue
			}
			if !strings.Contains(prompt, "input `"+in+"`") {
				t.Errorf("steps/%s/prompt.md does not name its input `%s`", name, in)
			}
		}
	}
}

// boundGraph is a graph that uses contract and plan-bound as software-scenarios will: the contract step's node is
// contract, and plan-bound's node is plan, the input of reuse-review and of the tasks. It has no scenarios node, so
// it leaves plan-bound's input feature-scenarios unbound on purpose.
const boundGraph = `name: all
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
  - { id: plan, step: jormungandr/plan-bound, bind: { feature-scenarios: null } }
  - { id: reuse-review, step: jormungandr/reuse-review, reviews: plan }
  - { id: tasks, kind: foreach, over: tasks, nodes: [{ id: implement, loop: jormungandr/implement }] }
  - { id: grade, kind: grade }
  - { id: retro, step: jormungandr/retro }
`

// TestABoundGraphResolves: a graph with both steps resolves through the library's own folder; their joins type-check,
// and each step resolves with its turns and timeout defaults, plan's own for plan-bound.
func TestABoundGraphResolves(t *testing.T) {
	res, err := resolveGraph(t, boundGraph)
	if err != nil {
		t.Fatal(err)
	}
	contract := nodeByID(t, res.Flat, "contract")
	if contract.Output != string(schema.ContractAPI) || contract.MaxTurns != 40 || contract.Timeout != schema.Duration(30*time.Minute) {
		t.Errorf("contract resolved to output %s, max_turns %d, timeout %v; want %s, 40, 30m",
			contract.Output, contract.MaxTurns, time.Duration(contract.Timeout), schema.ContractAPI)
	}
	plan := nodeByID(t, res.Flat, "plan")
	if !slices.Contains(plan.Input, "contract") || plan.MaxTurns != 40 || plan.Timeout != schema.Duration(30*time.Minute) {
		t.Errorf("plan-bound resolved to input %v, max_turns %d, timeout %v; want contract among them, 40, 30m",
			plan.Input, plan.MaxTurns, time.Duration(plan.Timeout))
	}
	if !slices.Equal(plan.Unbound, []string{"feature-scenarios"}) {
		t.Errorf("plan-bound resolved to unbound %v, want [feature-scenarios]", plan.Unbound)
	}
}

// TestABoundGraphMustBindTheScenarios: a graph that uses plan-bound with no scenarios node and no bind of
// feature-scenarios does not resolve, and the error names the input, so the graph writes
// bind: { feature-scenarios: null }.
func TestABoundGraphMustBindTheScenarios(t *testing.T) {
	bind := ", bind: { feature-scenarios: null }"
	if !strings.Contains(boundGraph, bind) {
		t.Fatalf("the bound graph has no %q", bind)
	}
	_, err := resolveGraph(t, strings.Replace(boundGraph, bind, "", 1))
	if err == nil || !strings.Contains(err.Error(), "feature-scenarios") {
		t.Errorf("a graph that leaves feature-scenarios out resolved with error %v; want one that names it", err)
	}
}

// contractRules are words of the rules of ygg.contract/v1 (gungnir schema/api_contract.go) that the contract step's
// prompt must teach, since its check refuses a document that breaks one.
var contractRules = []string{
	"OpenAPI 3.1", "`openapi: 3.1.0`", "`info`", "`/api/`", "`GET /api/healthz`", "`getHealth`", "`operationId`",
	"200 characters", "reason code", "`required`", "`enum`", "`const`", "`oneOf`", "`anyOf`", "`default`",
	"`#/components/", "1 MiB", "`check`", "`submit`", "`blocked`", "example",
	"each media type of the answer",
	// helheim-go's authorisation rung reads the contract too (devcontainer/checks/lib/authz/main.go): it refuses an
	// operationId that is not letters and digits, and a path item that is a $ref.
	"letters and digits only, starting with a letter", "no `$ref` for a path item",
	// the draft is wrapped by a program, never retyped
	wrapCommand, "never retype the document",
}

// contractRealmRules are the rules that gungnir#85 and #88 add to the contract's check, which the realms' checks read
// by: helheim-go's authorisation rung names one test after an operationId whatever the case of its first letter, and
// midgard-react's probe reads only an operation's responses and the upper-case range keys.
var contractRealmRules = []string{
	"declares a non-empty `responses`",
	"`4XX`", "`5XX`", "never `4xx`",
	"no YAML merge key (`<<`)", "write each mapping in place",
	"differ only in the case of their first letter", "`getGallery` and `GetGallery`",
}

// TestTheContractPromptTeachesTheRealmsRules: the prompt names each rule that the realms' checks need of a contract.
func TestTheContractPromptTeachesTheRealmsRules(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "contract")), " ")
	for _, want := range contractRealmRules {
		if !strings.Contains(prompt, want) {
			t.Errorf("steps/contract/prompt.md does not say %q", want)
		}
	}
}

// wrapCommand turns the drafted document into the answer's JSON file. The work image carries node at /opt/ygg/bin.
const wrapCommand = "/opt/ygg/bin/node -e 'const fs=require(\"fs\");fs.writeFileSync(\"out/contract.json\"," +
	"JSON.stringify({openapi:fs.readFileSync(\"out/openapi.yaml\",\"utf8\")}))'"

// TestTheContractPromptTeachesTheContractsRules: the prompt names every rule the step's check applies.
func TestTheContractPromptTeachesTheContractsRules(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "contract")), " ")
	for _, want := range contractRules {
		if !strings.Contains(prompt, want) {
			t.Errorf("steps/contract/prompt.md does not say %q", want)
		}
	}
}

// yamlBlocks returns the text of each fenced yaml block of a Markdown file.
func yamlBlocks(md string) []string {
	var blocks []string
	for _, m := range regexp.MustCompile("(?ms)^```yaml\n(.*?)^```\n").FindAllStringSubmatch(md, -1) {
		blocks = append(blocks, m[1])
	}
	return blocks
}

// TestTheContractPromptsExamplePassesTheCheck: the prompt's example contract is one the step's check accepts, with
// the template's health route and the content smoke's GET /api/version.
func TestTheContractPromptsExamplePassesTheCheck(t *testing.T) {
	blocks := yamlBlocks(promptOf(t, "contract"))
	if len(blocks) != 1 {
		t.Fatalf("steps/contract/prompt.md holds %d yaml blocks, want 1, the example contract", len(blocks))
	}
	ops, err := schema.APIContract{OpenAPI: blocks[0]}.Operations()
	if err != nil {
		t.Fatalf("the example contract is refused: %v", err)
	}
	// The answer as the prompt's command writes it: the document, whole, as the string openapi of one JSON object.
	wrapped, err := json.Marshal(map[string]string{"openapi": blocks[0]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Decode[schema.APIContract](schema.ContractAPI, wrapped); err != nil {
		t.Errorf("the example contract, wrapped as the answer, is refused by %s: %v", schema.ContractAPI, err)
	}
	opName := regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
	firsts := map[string]string{}
	for _, op := range ops {
		if !opName.MatchString(op.ID) {
			t.Errorf("the example's operationId %q is not letters and digits, starting with a letter", op.ID)
		}
		folded := strings.ToLower(op.ID[:1]) + op.ID[1:]
		if other, ok := firsts[folded]; ok {
			t.Errorf("the example's operationIds %s and %s differ only in the case of their first letter", other, op.ID)
		}
		firsts[folded] = op.ID
	}
	if strings.Contains(blocks[0], "<<") || regexp.MustCompile(`"[45]xx"`).MatchString(blocks[0]) {
		t.Error("the example contract holds a YAML merge key or a lower-case range key")
	}
	for _, want := range []schema.APIOperation{
		{ID: "getHealth", Method: "GET", Path: schema.HealthPath},
		{ID: "getVersion", Method: "GET", Path: "/api/version"},
	} {
		if !slices.Contains(ops, want) {
			t.Errorf("the example contract's operations %v lack %v", ops, want)
		}
	}
	if !strings.Contains(blocks[0], "Example Studio") {
		t.Error("the example contract is not Example Studio's")
	}
}

// TestThePlanStepIsUnchanged: plan keeps its prompt, so software's fingerprint stays (process library spec §3.8).
func TestThePlanStepIsUnchanged(t *testing.T) {
	i := slices.IndexFunc(promptHashes, func(p struct{ step, legacy, sha256 string }) bool { return p.step == "plan" })
	if i < 0 {
		t.Fatal("the prompts' hash table has no plan")
	}
	if got := sha256Hex(promptOf(t, "plan")); got != promptHashes[i].sha256 {
		t.Errorf("steps/plan/prompt.md changed: sha256 %s, pinned %s", got, promptHashes[i].sha256)
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// TestThePlanBoundPromptNamesOperationsAndAsksNoContractText: an API task lists the operations it builds, and no task
// carries contract text: the binding contract is the one text, in both leaves.
func TestThePlanBoundPromptNamesOperationsAndAsksNoContractText(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "plan-bound")), " ")
	for _, want := range []string{
		"`operations`",
		"Leave `contract` out of every task.",
		// the readiness rules of a binding contract (gungnir schema/ready.go)
		"each operation of the binding contract, but for the health route, is built by exactly one task",
		"The health route is the operation `GET /api/healthz`",
		"Only a task of the leaf that owns the contract lists `operations`",
		"An id the contract lacks is refused",
		"health route",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("steps/plan-bound/prompt.md does not say %q", want)
		}
	}
	for _, never := range []string{
		"contract text", "OpenAPI text", "OpenAPI addition", "also has `contract`", "copy the contract exactly",
		"as the contract's field says",
	} {
		if strings.Contains(prompt, never) {
			t.Errorf("steps/plan-bound/prompt.md asks for contract text: it says %q", never)
		}
	}
	var api []string
	for _, b := range regexp.MustCompile("(?s)```json\n(.*?)```").FindAllStringSubmatch(promptOf(t, "plan-bound"), -1) {
		api = append(api, b[1])
	}
	if len(api) != 1 || !strings.Contains(api[0], `"operations"`) || strings.Contains(api[0], `"contract"`) {
		t.Errorf("the example task of plan-bound must list operations and no contract: %q", api)
	}
}

// TestThePlanBoundPromptTeachesTheScenariosField: each task names in its field scenarios the scenarios it unblocks,
// by the rules of the plan check (gungnir schema/ready_scenarios.go, CS-T10), which Odin runs on the plan (CS-T16):
// every scenario is named, only known ids are named, a web task names each @browser scenario, and a scenario's last
// naming task comes after each task that builds an operation it calls, since the scenario runs from that task's loop
// on (CS-T12b).
func TestThePlanBoundPromptTeachesTheScenariosField(t *testing.T) {
	prompt := strings.Join(strings.Fields(promptOf(t, "plan-bound")), " ")
	for _, want := range []string{
		"input `feature-scenarios`", "`\"scenarios\"`", "It may be None",
		"Every scenario of your input `feature-scenarios` is named by at least one task",
		"A task names only the ids of your input",
		"A `@browser` scenario is named by a task of the web leaf",
		// the check refuses only a builder after the last naming task, so the builder itself may be that task
		"its last naming task is, or comes after, each task that builds an operation it calls",
		// the schema's minItems 1: an empty list is refused, as for operations
		"A task that unblocks no scenario leaves the field out: an empty list is refused",
		// Gungnir reads a scenario's steps as Gherkin compiles them, the Background's first
		"and those of its file's Background, which runs before each scenario of the file",
		"A scenario first runs in the loop of its last naming task",
		"Example Studio", "`getVersion`", `"scenarios": ["S01", "S02"]`, `"scenarios": ["S02"]`,
		"S02 (`@browser`: it calls `getVersion`",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("steps/plan-bound/prompt.md does not say %q", want)
		}
	}
	for _, never := range []string{"comes after every task that builds", "`[]`"} {
		if strings.Contains(prompt, never) {
			t.Errorf("steps/plan-bound/prompt.md says %q", never)
		}
	}
}

// TestThePlanBoundPromptNamesOnlyItsInputs: the task field scenarios has the name of the loop's built-in source, so
// the prompt writes it as the JSON key `"scenarios"`. Written bare in backticks, it names that source, which plan-bound
// does not declare, and Gungnir's CheckPrompts, which the resolver runs, refuses the graph. Both graphs that use
// plan-bound resolve with the prompt as it is, and neither does with the bare form.
func TestThePlanBoundPromptNamesOnlyItsInputs(t *testing.T) {
	file := path.Join("steps", "plan-bound", "prompt.md")
	prompt, keyed := promptOf(t, "plan-bound"), "`\"scenarios\"`"
	if !strings.Contains(prompt, keyed) {
		t.Fatalf("%s does not say %q", file, keyed)
	}
	bare := libraryWith(t, file, strings.Replace(prompt, keyed, "`scenarios`", 1))
	for name, graph := range map[string]string{"bound": boundGraph, "scenarios": scenariosGraph} {
		if _, err := resolveGraph(t, graph); err != nil {
			t.Errorf("the %s graph does not resolve: %v", name, err)
		}
		_, err := resolveGraphWith(t, graph, bare)
		if err == nil || !strings.Contains(err.Error(), "names the input `scenarios`, which the session does not declare") {
			t.Errorf("the %s graph, with the field written bare, resolved with error %v; want CheckPrompts' refusal of "+
				"`scenarios`", name, err)
		}
	}
}

// planBoundSections are the sections of steps/plan-bound/prompt.md that differ from steps/plan/prompt.md, in their
// order, each with the sha256 of the text of plan's prompt that it stands in place of. A change to plan inside such a
// text fails the drift test until the section takes the change in and its pin moves.
var planBoundSections = []section{
	{"reads the contract", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	{"the example task", "87bfdeb026767020da4154fc53d9c42ea7d3fc0a5583eadb0d7e7c8c76df92e4"},
	{"operations and no contract field", "54301de2cda0a7d1d156468252b8f03ebd11a2482dfb5e5b61769473f7db71e8"},
	{"each task builds the binding contract", "5e97d3a9ff94307fbb6208ec93c77473ea65f329272626f466cadf1b5abd18eb"},
	// CS-T12b: an insertion, so it stands in place of no text of plan's (the sha256 of nothing).
	{"each task names the scenarios it unblocks", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	{"the views and their examples", "141fdce333e0d63dae75d6dd2c1986397bffe8b23218eb0d9224d7b12d58220e"},
	{"a task agrees with its leaf's rules", "1974632bfa5596de789c358ef21061d470e40df6659ffa9afb22f641999bb32b"},
}

// section is a section of plan-bound's prompt that differs from plan's: its name, and the sha256 of the text of
// plan's prompt it replaces.
type section struct{ name, replaces string }

var sectionEnd = "<!-- plan-bound end -->\n"

// sectionStartOf matches the line that starts a section of a copy of plan, such as <!-- plan-bound: name -->.
func sectionStartOf(copy string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^<!-- ` + regexp.QuoteMeta(copy) + `: ([a-z][a-z' -]*[a-z]) -->\n`)
}

// splitSections cuts plan-bound's prompt at its marked sections: the texts outside them (one more than the
// sections) and the sections' names, in order. A section starts at a line <!-- plan-bound: name --> and ends after
// a line <!-- plan-bound end -->.
func splitSections(prompt string) (outside, names []string, err error) {
	return splitSectionsOf("plan-bound", prompt)
}

// splitSectionsOf is splitSections for the copy of plan with the given name: change-plan marks its sections the same
// way, <!-- change-plan: name --> and <!-- change-plan end -->.
func splitSectionsOf(copy, prompt string) (outside, names []string, err error) {
	rest, marker, endLine := prompt, "<!-- "+copy, "<!-- "+copy+" end -->\n"
	for {
		loc := sectionStartOf(copy).FindStringSubmatchIndex(rest)
		if loc == nil {
			if strings.Contains(rest, endLine) || strings.Contains(rest, marker) {
				return nil, nil, fmt.Errorf("a marker of %s outside a section: %q", copy, rest)
			}
			return append(outside, rest), names, nil
		}
		before := rest[:loc[0]]
		if strings.Contains(before, marker) {
			return nil, nil, fmt.Errorf("a marker of %s outside a section: %q", copy, before)
		}
		name := rest[loc[2]:loc[3]]
		body := rest[loc[1]:]
		end := strings.Index(body, endLine)
		if end < 0 || end > 0 && body[end-1] != '\n' {
			return nil, nil, fmt.Errorf("the section %q has no end line %q", name, strings.TrimSpace(endLine))
		}
		if strings.Contains(body[:end], marker) {
			return nil, nil, fmt.Errorf("the section %q holds another marker", name)
		}
		outside, names = append(outside, before), append(names, name)
		rest = body[end+len(endLine):]
	}
}

// planBoundDrift lists how plan-bound's prompt differs from plan's outside its sections: plan's prompt must be the
// texts outside the sections, in order, with between each two the text its section's pin names.
func planBoundDrift(plan, bound string, pins []section) []string {
	return copyDrift("plan-bound", plan, bound, pins)
}

// copyDrift is planBoundDrift for the copy of plan with the given name, plan-bound or change-plan.
func copyDrift(copy, plan, bound string, pins []section) []string {
	outside, names, err := splitSectionsOf(copy, bound)
	if err != nil {
		return []string{err.Error()}
	}
	var want []string
	for _, p := range pins {
		want = append(want, p.name)
	}
	if !slices.Equal(names, want) {
		return []string{fmt.Sprintf("%s's sections are %q, want %q", copy, names, want)}
	}
	var problems []string
	if !strings.HasPrefix(plan, outside[0]) {
		return []string{copy + "'s prompt differs from plan's before its first section, " + pins[0].name}
	}
	rest := plan[len(outside[0]):]
	for i, p := range pins {
		next, replaced := outside[i+1], ""
		if i == len(pins)-1 {
			if !strings.HasSuffix(rest, next) {
				return append(problems, copy+"'s prompt differs from plan's after its last section, "+p.name)
			}
			replaced = rest[:len(rest)-len(next)]
		} else {
			if next == "" {
				return append(problems, fmt.Sprintf("the sections %s and %s touch: make them one", p.name, pins[i+1].name))
			}
			j := strings.Index(rest, next)
			if j < 0 {
				return append(problems, fmt.Sprintf("%s's prompt differs from plan's between its sections %s and %s",
					copy, p.name, pins[i+1].name))
			}
			replaced, rest = rest[:j], rest[j+len(next):]
		}
		if got := sha256Hex(replaced); got != p.replaces {
			problems = append(problems, fmt.Sprintf("plan's text in place of %s's section %q is not the one pinned "+
				"(sha256 %s, pinned %s): carry plan's change into the section, then pin the new hash. The text:\n%s",
				copy, p.name, got, p.replaces, replaced))
		}
	}
	return problems
}

// TestPlanBoundsPromptIsACopyOfPlans: plan-bound's prompt is plan's, byte for byte, outside its marked sections, and
// each section stands in place of the text of plan's prompt it was written against. A change to plan that is not
// carried into plan-bound, or one made in plan-bound alone, fails this test.
func TestPlanBoundsPromptIsACopyOfPlans(t *testing.T) {
	for _, p := range planBoundDrift(promptOf(t, "plan"), promptOf(t, "plan-bound"), planBoundSections) {
		t.Error(p)
	}
}

// TestThePlanBoundDriftTestFailsOnDrift proves the drift test: a change to plan outside the sections, one to
// plan-bound outside them, and one to plan inside a section's text are each found.
func TestThePlanBoundDriftTestFailsOnDrift(t *testing.T) {
	plan, bound := promptOf(t, "plan"), promptOf(t, "plan-bound")
	for _, c := range []struct{ name, which, old, new string }{
		{"plan changes outside the sections", "plan", "Prefer S.", "Prefer M."},
		{"plan-bound changes outside the sections", "plan-bound", "Prefer S.", "Prefer M."},
		{"plan changes its first line", "plan", "# Plan:", "# The plan:"},
		{"plan changes its last lines", "plan", "and what is built\nfirst.", "and what is built first."},
		{"plan changes inside a section's text", "plan", "A task that adds or calls a route also has `contract`",
			"A task that adds a route also has `contract`"},
		{"plan-bound loses a section's end", "plan-bound", sectionEnd, ""},
		{"plan-bound gains a section no pin names", "plan-bound", "- **Tests belong to tasks.**",
			"<!-- plan-bound: one more -->\n- More.\n" + sectionEnd + "- **Tests belong to tasks.**"},
		{"plan-bound changes the text beside its scenarios section", "plan-bound", "Later\n  tasks add to it.",
			"Later\n  tasks add more."},
	} {
		p, b := plan, bound
		target := &p
		if c.which == "plan-bound" {
			target = &b
		}
		if !strings.Contains(*target, c.old) {
			t.Fatalf("%s: the text %q is not in %s's prompt", c.name, c.old, c.which)
		}
		*target = strings.Replace(*target, c.old, c.new, 1)
		if got := planBoundDrift(p, b, planBoundSections); len(got) == 0 {
			t.Errorf("%s: the drift test finds nothing", c.name)
		}
	}
}

// TestPlanBoundsManifestIsACopyOfPlans: plan-bound's step.yaml is plan's, but for its header, its name and the inputs
// contract and feature-scenarios. Its header says where it came from, at which commit, and why.
func TestPlanBoundsManifestIsACopyOfPlans(t *testing.T) {
	head, body := yamlHeader(string(readFile(t, path.Join("steps", "plan-bound", "step.yaml"))))
	planHead, planBody := yamlHeader(string(readFile(t, path.Join("steps", "plan", "step.yaml"))))
	if planHead != "" {
		t.Fatalf("steps/plan/step.yaml has a header now; carry it into plan-bound's:\n%s", planHead)
	}
	for _, want := range []string{"steps/plan", "B-336", "2026-12-12-binding-contract-and-scenarios", "bound_test.go"} {
		if !strings.Contains(head, want) {
			t.Errorf("plan-bound's header does not name %q:\n%s", want, head)
		}
	}
	if !regexp.MustCompile(`\b[0-9a-f]{40}\b`).MatchString(head) {
		t.Errorf("plan-bound's header names no Jormungandr commit (40 hex):\n%s", head)
	}
	if got := planBoundManifestAsPlan(body); got != planBody {
		t.Errorf("steps/plan-bound/step.yaml differs from steps/plan/step.yaml in more than its header, its name and "+
			"the inputs contract and feature-scenarios: copy the change to plan here, or make it a section of its own"+
			"\n--- plan-bound as plan:\n%s--- plan:\n%s", got, planBody)
	}
	for _, c := range []struct{ name, old, new string }{
		{"a changed version", "version: 1.0.0", "version: 1.1.0"},
		{"one more input", ", date, resources]", ", date, resources, brief]"},
		{"no feature-scenarios", ", feature-scenarios, ", ", "},
		{"feature-scenarios renamed scenarios", ", feature-scenarios, ", ", scenarios, "},
	} {
		if !strings.Contains(body, c.old) {
			t.Fatalf("%s: plan-bound's manifest has no %q", c.name, c.old)
		}
		if got := planBoundManifestAsPlan(strings.Replace(body, c.old, c.new, 1)); got == planBody {
			t.Errorf("the manifest's drift test finds no drift in %s", c.name)
		}
	}
}

// planBoundManifestAsPlan undoes plan-bound's changes to plan's manifest: its name and the inputs contract and
// feature-scenarios.
func planBoundManifestAsPlan(body string) string {
	body = strings.Replace(body, "name: plan-bound\n", "name: plan\n", 1)
	return strings.Replace(body, ", realm_rules, contract, feature-scenarios, ", ", realm_rules, ", 1)
}

// yamlHeader splits a YAML file into its header, the comment lines before the first line that is not one, and the
// rest.
func yamlHeader(data string) (head, rest string) {
	i := 0
	for i < len(data) && data[i] == '#' {
		end := strings.IndexByte(data[i:], '\n')
		if end < 0 {
			return data, ""
		}
		i += end + 1
	}
	return data[:i], data[i:]
}
