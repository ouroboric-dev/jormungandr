package jormungandr

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

func TestTheWebSpecStepParses(t *testing.T) {
	s := parseStepFile(t, "web-spec")
	if s.Name != "web-spec" || s.Version != "1.0.0" || s.Role != "planner" || s.Prompt != "prompt.md" || !s.Scratch {
		t.Errorf("web-spec = %+v", s)
	}
	if want := parseStepFile(t, "spec").Input; !slices.Equal(s.Input, want) {
		t.Errorf("web-spec's input = %v, want %v", s.Input, want)
	}
	if s.Output != "ygg.spec/v1" {
		t.Errorf("web-spec's output = %q", s.Output)
	}
	turns, ok := s.Params["turns"]
	if !ok || turns.Kind != schema.ParamCount || turns.Default != 40 || turns.Min == nil || *turns.Min != 1 || turns.Max == nil || *turns.Max != 200 || turns.Sets != "max_turns" {
		t.Errorf("web-spec's turns = %+v", turns)
	}
	timeout, ok := s.Params["timeout"]
	if !ok || timeout.Kind != schema.ParamDuration || timeout.Default != "30m" || timeout.Sets != "timeout" {
		t.Errorf("web-spec's timeout = %+v", timeout)
	}
}

func TestTheWebSpecPromptNamesOneWebLeaf(t *testing.T) {
	raw := promptOf(t, "web-spec")
	if strings.TrimSpace(raw) == "" {
		t.Fatal("steps/web-spec/prompt.md is empty")
	}
	p := strings.Join(strings.Fields(raw), " ")
	for _, w := range []string{
		"repos/web", "midgard-react", "consumes", "runtime", "### Realm <name> <version>", "realm_rules", "blocked",
		"start.sh", "HTML", "build time", "scripts", "/about",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/web-spec/prompt.md lacks %q", w)
		}
	}
	for _, w := range []string{"repos/api", "helheim-go"} {
		if strings.Contains(p, w) {
			t.Errorf("steps/web-spec/prompt.md says %q", w)
		}
	}
	if got := pinnedRealmVersion(raw); got != "" {
		t.Errorf("steps/web-spec/prompt.md pins a realm version: %q", got)
	}
}

func TestTheWebSpecPromptSaysWhenToBlockAndHowToReadAnOutsideAPI(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "web-spec")), " ")
	for _, w := range []string{
		"forms that send data", "accounts", "uploads", "payments", "data of the product's own",
		"needs a key or a session", "/posts/{id}", "as given", "/api/", "when a page is opened",
		"not at build time", "API_URL", "does not answer", "does not invent", "rewrite, rename or prefix",
		"**Data model**", "no data of its own", "no model, field or storage",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/web-spec/prompt.md lacks %q", w)
		}
	}
}

// Odin gives a session that runs before the leaves exist the rules of both shapes of midgard-react, each under a
// heading that ends with the shape (odin, internal/engine/realmrules.go).
func TestTheWebSpecPromptSaysWhichShapeOfRulesBinds(t *testing.T) {
	p := strings.Join(strings.Fields(promptOf(t, "web-spec")), " ")
	for _, w := range []string{
		"two parts", "a standalone leaf, one that consumes no leaf", "a leaf that consumes a leaf",
		"does not bind this product",
	} {
		if !strings.Contains(p, w) {
			t.Errorf("steps/web-spec/prompt.md lacks %q", w)
		}
	}
}

func TestTheArchitectureNamesTheWebSpecStep(t *testing.T) {
	b, err := os.ReadFile("docs/architecture.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	if strings.Contains(doc, "software-web") {
		t.Error("docs/architecture.md names software-web")
	}
	_, rest, ok := strings.Cut(doc, "## Steps and loops")
	if !ok {
		t.Fatal("docs/architecture.md has no section Steps and loops")
	}
	section := rest
	for i, line := range strings.Split(rest, "\n") {
		if i > 0 && strings.HasPrefix(line, "## ") {
			section = rest[:strings.Index(rest, "\n"+line)]
			break
		}
	}
	sec := strings.Join(strings.Fields(section), " ")
	for _, w := range []string{"`web-spec`", "`ygg.spec/v1`", "`repos/web`", "`midgard-react`"} {
		if !strings.Contains(sec, w) {
			t.Errorf("Steps and loops lacks %s", w)
		}
	}
}
