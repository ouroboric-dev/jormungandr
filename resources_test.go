package jormungandr

import (
	"os"
	"path"
	"slices"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// TestEveryProductStepAndLoopDeclaresResources: every product step and implement loop reads the input resources.
func TestEveryProductStepAndLoopDeclaresResources(t *testing.T) {
	steps, err := os.ReadDir("steps")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range steps {
		name := e.Name()
		// The experiment-retro steps keep the input [brief, project] on purpose.
		if !e.IsDir() || name == "experiment-retro-factory" || name == "experiment-retro-method" {
			continue
		}
		if !slices.Contains(parseStepFile(t, name).Input, "resources") {
			t.Errorf("steps/%s/step.yaml does not declare the input resources", name)
		}
	}
	loops, err := os.ReadDir("loops")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range loops {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		file := path.Join("loops", name, "loop.yaml")
		l, err := schema.ParseLoop(file, readFile(t, file))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(l.Input, "resources") {
			t.Errorf("loops/%s/loop.yaml does not declare the input resources", name)
		}
	}
}
