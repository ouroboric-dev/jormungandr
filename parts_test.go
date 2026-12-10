package jormungandr

import (
	"io/fs"
	"os"
	"path"
	"slices"
	"sort"
	"testing"
	"testing/fstest"

	"github.com/ouroboric-dev/gungnir/process"
	"github.com/ouroboric-dev/gungnir/schema"
)

var twelveSteps = []string{
	"design", "spec", "conformance", "plan", "reuse-review", "ui-outline", "ui-recipes", "ui-screen", "retro",
	"spec-compliance", "simplicity", "quality",
}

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
	want := slices.Clone(twelveSteps)
	sort.Strings(want)
	if !slices.Equal(found, want) {
		t.Fatalf("steps = %v, want %v", found, want)
	}
	for _, name := range twelveSteps {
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
	loop := path.Join("loops", "implement", "loop.yaml")
	if _, err := schema.ParseLoop(loop, readFile(t, loop)); err != nil {
		t.Fatal(err)
	}
}

// TestEveryPartResolves proves Odin can read the library: a graph that uses all twelve steps and the loop resolves
// through the library's own folder.
func TestEveryPartResolves(t *testing.T) {
	graph := `name: all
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
  - { id: tasks, kind: foreach, over: tasks, nodes: [{ id: implement, loop: jormungandr/implement }] }
  - { id: grade, kind: grade }
  - { id: retro, step: jormungandr/retro }
`
	voluspa := fstest.MapFS{
		"library.yaml":          {Data: []byte("name: voluspa\nlevels: [graphs]\n")},
		"graphs/all/graph.yaml": {Data: []byte(graph)},
	}
	_, err := process.Resolve(process.Request{
		Graph: "voluspa/all",
		Libraries: map[string]process.Library{
			"jormungandr": {Name: "jormungandr", FS: everyPart(t), Local: true},
			"voluspa":     {Name: "voluspa", FS: voluspa, Local: true},
		},
		Switches: Switches(),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheImplementLoopExposesAttemptsAndReviewersOnly(t *testing.T) {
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
	if !slices.Equal(names, []string{"attempts", "reviewers"}) {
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
