package jormungandr_test

import (
	"os"
	"strings"
	"testing"
)

// B-517: a task whose only work is a test of behaviour that already works can never pass the tdd check, which wants a
// test that fails before the task is built. The change graphs' planner is told so. plan and plan-bound keep their pinned bytes.
func TestTheChangePlannerIsToldThatATaskChangesBehaviour(t *testing.T) {
	const rule = "**Every task changes what the product does.**"
	text := strings.Join(strings.Fields(string(promptBytes(t))), " ")
	for _, want := range []string{rule, "its named test fails before the task is built", "never a task of its own"} {
		if !strings.Contains(text, want) {
			t.Errorf("steps/change-plan/prompt.md does not say %q", want)
		}
	}
}

func promptBytes(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("steps/change-plan/prompt.md")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
