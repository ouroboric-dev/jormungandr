package jormungandr

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ouroboric-dev/gungnir/process"
	"github.com/ouroboric-dev/gungnir/schema"
)

var twelveSteps = []string{
	"design", "spec", "conformance", "plan", "reuse-review", "ui-outline", "ui-recipes", "ui-screen", "retro",
	"spec-compliance", "simplicity", "quality",
}

// boundSteps are the steps of a graph with a binding contract (change 2026-12-12-binding-contract-and-scenarios):
// they have no legacy copy, so the twelve legacy prompts' hash table does not hold them.
var boundSteps = []string{"contract", "plan-bound", "scenarios"}

// everyStep is every step of the library.
// changeSteps are the planners of the change graph (CG-T12, CG-T13); they too have no legacy copy.
var changeSteps = []string{"proposal", "change-spec", "change-plan"}

// redesignSteps are the steps of the redesign graph (change 2026-12-23-redesign-steps); they have no legacy copy.
var redesignSteps = []string{"redesign-spec", "redesign-conformance", "redesign-plan"}

// experimentSteps are the two retrospectives of a loop experiment (LX-T14); no legacy copy either.
var experimentSteps = []string{"experiment-retro-factory", "experiment-retro-method"}

// webSteps is the spec step of a product that is only a web app; it has no legacy copy.
var webSteps = []string{"web-spec"}

var everyStep = slices.Concat(twelveSteps, boundSteps, changeSteps, redesignSteps, experimentSteps, webSteps)

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// everyPart is the library as Odin reads it: the folder of this repo.
func everyPart(t *testing.T) fs.FS { t.Helper(); return os.DirFS(".") }

func TestEveryPartParses(t *testing.T) {
	lib, err := schema.ParseLibrary("library.yaml", readFile(t, "library.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if lib.Name != "jormungandr" || !slices.Equal(lib.Levels, []schema.Level{schema.LevelStep, schema.LevelLoop}) {
		t.Fatalf("library = %+v", lib)
	}
	dirs, err := os.ReadDir("steps")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, d := range dirs {
		found = append(found, d.Name())
	}
	want := slices.Clone(everyStep)
	sort.Strings(want)
	if !slices.Equal(found, want) {
		t.Fatalf("steps = %v, want %v", found, want)
	}
	for _, name := range everyStep {
		file := path.Join("steps", name, "step.yaml")
		s, err := schema.ParseStep(file, readFile(t, file))
		if err != nil {
			t.Fatal(err)
		}
		if s.Name != name {
			t.Errorf("%s: name = %q", file, s.Name)
		}
		if len(readFile(t, path.Join("steps", name, s.Prompt))) == 0 {
			t.Errorf("%s: prompt %s is empty", file, s.Prompt)
		}
	}
	loops, err := os.ReadDir("loops")
	if err != nil {
		t.Fatal(err)
	}
	found = nil
	for _, d := range loops {
		found = append(found, d.Name())
	}
	if !slices.Equal(found, everyLoop) {
		t.Fatalf("loops = %v, want %v", found, everyLoop)
	}
	for _, name := range everyLoop {
		file := path.Join("loops", name, "loop.yaml")
		l, err := schema.ParseLoop(file, readFile(t, file))
		if err != nil {
			t.Fatal(err)
		}
		if l.Name != name {
			t.Errorf("%s: name = %q", file, l.Name)
		}
	}
}

// everyLoop is every loop of the library, in name order: implement, and implement-scenarios, its copy for a graph
// with scenarios (change 2026-12-12-binding-contract-and-scenarios).
var everyLoop = []string{"implement", "implement-scenarios"}

// TestEveryPartResolves proves Odin can read the library: a graph that uses all twelve steps and the loop resolves
// through the library's own folder.
func TestEveryPartResolves(t *testing.T) {
	res, err := resolveGraph(t, allGraph(""))
	if err != nil {
		t.Fatal(err)
	}
	checkResolved(t, res)
}

// allGraph is a graph that uses all twelve steps and the loop; with is the loop use's extra keys.
func allGraph(with string) string {
	return `name: all
version: 1.0.0
schema: 3
serves: [midgard-react]
nodes:
  - { id: design, step: jormungandr/design }
  - { id: spec, step: jormungandr/spec }
  - { id: conformance, step: jormungandr/conformance, reviews: spec }
  - { id: ui-outline, step: jormungandr/ui-outline }
  - { id: ui-recipes, step: jormungandr/ui-recipes }
  - { id: ui-design, kind: fanout, over: ui-outline, assemble: ygg.ui/v1, parallel: 1, nodes: [{ id: ui-screen, step: jormungandr/ui-screen }] }
  - { id: plan, step: jormungandr/plan }
  - { id: reuse-review, step: jormungandr/reuse-review, reviews: plan }
  - { id: tasks, kind: foreach, over: tasks, nodes: [{ id: implement, loop: jormungandr/implement` + with + ` }] }
  - { id: grade, kind: grade }
  - { id: retro, step: jormungandr/retro }
`
}

func checkResolved(t *testing.T, res *process.Resolved) {
	t.Helper()
	impl := nodeByID(t, res.Flat, "implement")
	var ids []string
	for _, r := range impl.Reviewers {
		ids = append(ids, r.ID)
	}
	if want := []string{"spec-compliance", "simplicity", "quality"}; !slices.Equal(ids, want) {
		t.Errorf("implement's reviewers = %v, want %v, in this order", ids, want)
	}
	for _, r := range impl.Reviewers {
		if r.MaxTurns != 30 {
			t.Errorf("reviewer %s: max_turns = %d, want 30", r.ID, r.MaxTurns)
		}
		if r.Timeout != schema.Duration(15*time.Minute) {
			t.Errorf("reviewer %s: timeout = %v, want 15m", r.ID, time.Duration(r.Timeout))
		}
	}
	if impl.MaxTurns != 60 {
		t.Errorf("implement's max_turns = %d, want 60", impl.MaxTurns)
	}
	if impl.Timeout != schema.Duration(30*time.Minute) {
		t.Errorf("implement's timeout = %v, want 30m", time.Duration(impl.Timeout))
	}
	if impl.Attempts != 3 {
		t.Errorf("implement's attempts = %d, want the loop's default 3", impl.Attempts)
	}
	var order []string
	for _, n := range res.Flat.Nodes {
		order = append(order, n.ID)
	}
	want := []string{"design", "spec", "conformance", "ui-outline", "ui-recipes", "ui-design", "plan", "reuse-review", "tasks", "grade", "retro"}
	if !slices.Equal(order, want) {
		t.Errorf("nodes = %v, want %v", order, want)
	}
}

// resolveGraph resolves a voluspa/all graph given as text, against this library read from its own folder.
func resolveGraph(t *testing.T, graph string) (*process.Resolved, error) {
	t.Helper()
	return resolveGraphWith(t, graph, everyPart(t))
}

// resolveGraphWith is resolveGraph with jormungandr read from the given folder.
func resolveGraphWith(t *testing.T, graph string, jormungandr fs.FS) (*process.Resolved, error) {
	t.Helper()
	voluspa := fstest.MapFS{
		"library.yaml":          {Data: []byte("name: voluspa\nlevels: [graphs]\n")},
		"graphs/all/graph.yaml": {Data: []byte(graph)},
	}
	return process.Resolve(process.Request{
		Graph: "voluspa/all",
		Libraries: map[string]process.Library{
			"jormungandr": {Name: "jormungandr", FS: jormungandr, Local: true},
			"voluspa":     {Name: "voluspa", FS: voluspa, Local: true},
		},
		Switches: Switches(),
	})
}

// libraryWith is the library's folder (library.yaml, steps/ and loops/) in memory, with the file at name holding
// data instead of its own bytes.
func libraryWith(t *testing.T, name, data string) fs.FS {
	t.Helper()
	lib := fstest.MapFS{}
	for _, root := range []string{"library.yaml", "steps", "loops"} {
		err := fs.WalkDir(everyPart(t), root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(everyPart(t), p)
			lib[p] = &fstest.MapFile{Data: b}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := lib[name]; !ok {
		t.Fatalf("the library has no %s", name)
	}
	lib[name] = &fstest.MapFile{Data: []byte(data)}
	return lib
}

// nodeByID finds a node of the flat graph, bodies of folds included.
func nodeByID(t *testing.T, g *schema.Graph, id string) schema.Node {
	t.Helper()
	for _, n := range g.All() {
		if n.ID == id {
			return n
		}
	}
	t.Fatalf("no node %q", id)
	return schema.Node{}
}

// TestTheImplementLoopAttemptsStayInOneToTen pins the bounds of the loop's attempts parameter: 1 and 10 resolve, 0
// and 11 are refused naming the parameter.
func TestTheImplementLoopAttemptsStayInOneToTen(t *testing.T) {
	graph := func(n int) string { return allGraph(fmt.Sprintf(", with: { attempts: %d }", n)) }
	for _, n := range []int{1, 10} {
		res, err := resolveGraph(t, graph(n))
		if err != nil {
			t.Fatalf("attempts %d: %v", n, err)
		}
		if got := nodeByID(t, res.Flat, "implement").Attempts; got != n {
			t.Errorf("attempts %d resolved to %d", n, got)
		}
	}
	for _, n := range []int{0, 11} {
		_, err := resolveGraph(t, graph(n))
		if err == nil || !strings.Contains(err.Error(), "attempts") {
			t.Errorf("attempts %d: err = %v, want a refusal naming attempts", n, err)
		}
	}
}

func TestTheImplementLoopExposesTurnsAttemptsAndReviewersOnly(t *testing.T) {
	loop := path.Join("loops", "implement", "loop.yaml")
	l, err := schema.ParseLoop(loop, readFile(t, loop))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range l.Params {
		names = append(names, n)
	}
	sort.Strings(names)
	if !slices.Equal(names, []string{"attempts", "reviewers", "timeout", "turns"}) {
		t.Fatalf("parameters = %v", names)
	}
	if l.Implementer != schema.LoopImplementerLeaf || l.Output != "ygg.implement/v1" {
		t.Errorf("loop = %+v", l)
	}
	if !slices.Contains(l.Input, "api_contract") {
		t.Errorf("input %v lacks api_contract", l.Input)
	}
}

func TestThereAreNoSwitchesYet(t *testing.T) {
	if got := Switches(); len(got) != 0 {
		t.Fatalf("Switches() = %v, want none", got)
	}
}

// turnDefaults are the caps the steps and the loop resolve with when nothing sets `turns` (the change "a step's turn
// cap is a parameter"): the legacy pack's written caps, and 30 for the three reviewers.
var turnDefaults = map[string]int{
	"design": 30, "spec": 40, "conformance": 15, "plan": 40, "reuse-review": 15, "ui-outline": 25, "ui-recipes": 25,
	"ui-screen": 30, "retro": 40, "implement": 60, "spec-compliance": 30, "simplicity": 30, "quality": 30,
}

// TestEveryStepAndTheLoopExposeTurns proves each of the 12 steps and the loop resolve with max_turns equal to their
// turns default, the three reviewers at 30, and that the process record lists each turns parameter from a part.
func TestEveryStepAndTheLoopExposeTurns(t *testing.T) {
	res, err := resolveGraph(t, allGraph(""))
	if err != nil {
		t.Fatal(err)
	}
	impl := nodeByID(t, res.Flat, "implement")
	got := map[string]int{"implement": impl.MaxTurns}
	for _, r := range impl.Reviewers {
		got[r.ID] = r.MaxTurns
	}
	for id := range turnDefaults {
		if id != "implement" && !slices.Contains([]string{"spec-compliance", "simplicity", "quality"}, id) {
			got[id] = nodeByID(t, res.Flat, id).MaxTurns
		}
	}
	for id, want := range turnDefaults {
		if got[id] != want {
			t.Errorf("%s: max_turns = %d, want %d", id, got[id], want)
		}
		var found []schema.ProcessParam
		for _, p := range res.Record.Params {
			if strings.HasSuffix(p.Path, "."+id+".turns") || p.Path == id+".turns" {
				found = append(found, p)
			}
		}
		if len(found) != 1 || found[0].Layer != "part" || fmt.Sprint(found[0].Value) != fmt.Sprint(want) {
			t.Errorf("%s: record params = %+v, want one turns = %d from layer part (all: %+v)", id, found, want, res.Record.Params)
		}
	}
}

// TestEveryTurnsParameterIsACountFromOneTo200 pins the shape of each declared turns parameter.
func TestEveryTurnsParameterIsACountFromOneTo200(t *testing.T) {
	check := func(file string, params map[string]schema.Param) {
		p, ok := params["turns"]
		if !ok || p.Kind != schema.ParamCount || p.Min == nil || *p.Min != 1 || p.Max == nil || *p.Max != 200 || p.Sets != "max_turns" {
			t.Errorf("%s: turns = %+v", file, p)
		}
	}
	for _, name := range everyStep {
		file := path.Join("steps", name, "step.yaml")
		s, err := schema.ParseStep(file, readFile(t, file))
		if err != nil {
			t.Fatal(err)
		}
		check(file, s.Params)
	}
	l, err := schema.ParseLoop(loopFile, readFile(t, loopFile))
	if err != nil {
		t.Fatal(err)
	}
	check(loopFile, l.Params)
}

var loopFile = path.Join("loops", "implement", "loop.yaml")

// timeoutDefaults are the time limits the steps and the loop resolve with when nothing sets `timeout` (the change "each
// step's time limit is a parameter"): the legacy pack's written limits, and 15m for the three reviewers.
var timeoutDefaults = map[string]time.Duration{
	"design": 20 * time.Minute, "spec": 30 * time.Minute, "conformance": 20 * time.Minute, "plan": 30 * time.Minute,
	"reuse-review": 10 * time.Minute, "ui-outline": 15 * time.Minute, "ui-recipes": 15 * time.Minute,
	"ui-screen": 15 * time.Minute, "retro": 30 * time.Minute, "implement": 30 * time.Minute,
	"spec-compliance": 15 * time.Minute, "simplicity": 15 * time.Minute, "quality": 15 * time.Minute,
}

// TestEveryStepAndTheLoopExposeTimeout proves each of the 12 steps and the loop resolve with a Timeout equal to their
// timeout default, and that the process record lists each timeout parameter from a part.
func TestEveryStepAndTheLoopExposeTimeout(t *testing.T) {
	res, err := resolveGraph(t, allGraph(""))
	if err != nil {
		t.Fatal(err)
	}
	impl := nodeByID(t, res.Flat, "implement")
	got := map[string]time.Duration{"implement": time.Duration(impl.Timeout)}
	for _, r := range impl.Reviewers {
		got[r.ID] = time.Duration(r.Timeout)
	}
	for id := range timeoutDefaults {
		if _, ok := got[id]; !ok {
			got[id] = time.Duration(nodeByID(t, res.Flat, id).Timeout)
		}
	}
	for id, want := range timeoutDefaults {
		if got[id] != want {
			t.Errorf("%s: timeout = %v, want %v", id, got[id], want)
		}
		var found []schema.ProcessParam
		for _, p := range res.Record.Params {
			if strings.HasSuffix(p.Path, "."+id+".timeout") || p.Path == id+".timeout" {
				found = append(found, p)
			}
		}
		if len(found) != 1 || found[0].Layer != "part" || fmt.Sprint(found[0].Value) != strings.TrimSuffix(want.String(), "0s") {
			t.Errorf("%s: record params = %+v, want one timeout = %v from layer part (all: %+v)", id, found, want, res.Record.Params)
		}
	}
}

// TestEveryTimeoutParameterIsADuration pins the shape of each declared timeout parameter.
func TestEveryTimeoutParameterIsADuration(t *testing.T) {
	check := func(file string, params map[string]schema.Param) {
		p, ok := params["timeout"]
		if !ok || p.Kind != schema.ParamDuration || p.Sets != "timeout" {
			t.Errorf("%s: timeout = %+v", file, p)
		}
	}
	for _, name := range everyStep {
		file := path.Join("steps", name, "step.yaml")
		s, err := schema.ParseStep(file, readFile(t, file))
		if err != nil {
			t.Fatal(err)
		}
		check(file, s.Params)
	}
	l, err := schema.ParseLoop(loopFile, readFile(t, loopFile))
	if err != nil {
		t.Fatal(err)
	}
	check(loopFile, l.Params)
}
