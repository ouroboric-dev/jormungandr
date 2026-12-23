package jormungandr

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"strings"
	"testing"
)

// promptHashes pins each step's prompt.md, with the file of voluspa/software/prompts/ it was moved from (spec §3.12).
// Until slice 3 retires the legacy pack the same bytes live twice, and voluspa's prompts_hash_test.go pins the same
// twelve hashes: a change in either repo fails that repo's own CI until the other is changed on purpose.
var promptHashes = []struct{ step, legacy, sha256 string }{
	{"design", "design.md", "a38e7b6197460e46e92ac51bba71c377d95804bdd4f4c489a65149d15a1f6122"},
	{"spec", "spec.md", "f575ebadefa17999a79db4b9bd57234592dd6a3592ad4af46e0c8791ba45ec16"},
	{"conformance", "conformance.md", "e2bd0d7cf85313bb817580cdbdf04f158149e7b233377efff11128d323b917c4"},
	{"plan", "plan.md", "1219adeb500e38629aa898297a070b02945c72ce19fcd82b8a67e39805878180"},
	{"reuse-review", "reuse-review.md", "bc4c236cbc7866171918578b47621f6fc67c63315b9afe3735317b89f296667a"},
	{"ui-outline", "ui-outline.md", "d466bb35439376db33bab3dae6cb1d7c8dbbba3ec516e63ea7e5dc56f231aa12"},
	{"ui-recipes", "ui-recipes.md", "59231c0964b25d158cb9cb0aa0dd9c5875d4422a672bf09df82aeeb73ccc1bee"},
	{"ui-screen", "ui-screen.md", "a71ab9dc4cc5fd604817a40928b27e6d1c00fa2788c7905e3b77261b1207455a"},
	{"retro", "retro.md", "0044fa22a3a5342e5acddd6fb9903ddd14fe462b87640d9802dde49a761b7be9"},
	{"spec-compliance", "reviewer-spec.md", "dd5f85ea8cc25042c2fbd624b85220bb54e06371d1d1d723fe823de814ab7a70"},
	{"simplicity", "reviewer-simplicity.md", "9caf77e32bd68cc3fd29aed8aa031e6b9b736b2a3acc164741557ce38a42d014"},
	{"quality", "reviewer-quality.md", "c8f08b0bb82ccdb8041f722eda31699b0c71179fe9edd4970cb815d5a495d12f"},
}

func TestEachPromptIsTheLegacyPromptByteForByte(t *testing.T) {
	if len(promptHashes) != len(twelveSteps) {
		t.Fatalf("the table holds %d prompts, the library %d steps", len(promptHashes), len(twelveSteps))
	}
	for _, p := range promptHashes {
		file := path.Join("steps", p.step, "prompt.md")
		sum := sha256.Sum256(readFile(t, file))
		if got := hex.EncodeToString(sum[:]); got != p.sha256 {
			t.Errorf("%s changed: sha256 %s, pinned %s. The legacy copy is voluspa/software/prompts/%s (spec §3.12); "+
				"both must change together: change that file the same way and update both repos' hash tables",
				file, got, p.sha256, p.legacy)
		}
	}
}

// TestThePlanPromptNamesTheAPIPathRule: the planner writes every contract path under /api/, the path the API serves
// and the web server forwards unchanged (change 2026-12-10-api-seam, AS-T06; Yggdrasil spec §9.3).
func TestThePlanPromptNamesTheAPIPathRule(t *testing.T) {
	plan := strings.Join(strings.Fields(string(readFile(t, path.Join("steps", "plan", "prompt.md")))), " ")
	want := "Every path of the contract starts with `/api/`, and the API serves it at exactly that path: the web server " +
		"forwards `/api/...` to the API unchanged."
	if !strings.Contains(plan, want) {
		t.Errorf("steps/plan/prompt.md lacks %q", want)
	}
}

// TestTheSpecPromptAllowsAProductWithNoWebApp: the spec prompt offers the Go tool realm, allows an API alone and a tool
// alone, and keeps the two leaves of a product with a web app (change 2026-12-17-go-only-accept, GA-T02). Voluspa's
// legacy copy of the prompt holds the same bytes and the same test.
func TestTheSpecPromptAllowsAProductWithNoWebApp(t *testing.T) {
	spec := strings.Join(strings.Fields(string(readFile(t, path.Join("steps", "spec", "prompt.md")))), " ")
	for _, want := range []string{
		"`nidavellir-go` (a Go command-line or desktop tool)",
		"A product that has no screens has the API leaf alone",
		"Never add a web app only to pass a check",
		"A product with a web app has two leaves",
		"`repos/web` and `repos/api`, and no other",
	} {
		if !strings.Contains(spec, want) {
			t.Errorf("steps/spec/prompt.md lacks %q", want)
		}
	}
	if strings.Contains(spec, "Every product has two leaves") {
		t.Error("steps/spec/prompt.md still says every product has two leaves")
	}
}

var (
	realmVersionAfterName = regexp.MustCompile("(helheim-go|midgard-react|nidavellir-go|niflheim-local)[`\\s:]*v?[0-9]+(\\.[0-9]+)+")
	realmVersionValue     = regexp.MustCompile(`"?realm_version"?\s*:\s*"?v?[0-9]`)
)

// pinnedRealmVersion returns the text of the first realm version written into a prompt, or "" when it holds none.
func pinnedRealmVersion(text string) string {
	if m := realmVersionAfterName.FindString(text); m != "" {
		return m
	}
	return realmVersionValue.FindString(text)
}

// TestTheSpecPromptHoldsNoRealmVersion: the spec prompt names no realm version; the model takes each from realm_rules.
func TestTheSpecPromptHoldsNoRealmVersion(t *testing.T) {
	for _, c := range []struct {
		name, text string
		pinned     bool
	}{
		{"yaml value", "realm_version: 0.1.0", true},
		{"json value", `"realm_version": "0.1.0"`, true},
		{"v value", "realm_version: v0.2.0", true},
		{"name then version", "`helheim-go` 0.1.0 (a Go API)", true},
		{"name, line break, version", "midgard-react\n  0.1.0", true},
		{"name, colon, v version", "nidavellir-go: v0.2.0", true},
		{"plain name", "`niflheim-local` (the only runtime realm)", false},
		{"placeholder", "realm_version: <version from realm_rules>", false},
		{"other version", "Postgres 18", false},
		{"version key", "version: 0.1.0", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := pinnedRealmVersion(c.text) != ""; got != c.pinned {
				t.Errorf("pinnedRealmVersion(%q) matched = %v, want %v", c.text, got, c.pinned)
			}
		})
	}
	spec := string(readFile(t, path.Join("steps", "spec", "prompt.md")))
	if m := pinnedRealmVersion(spec); m != "" {
		t.Errorf("steps/spec/prompt.md pins a realm version: %q", m)
	}
}
