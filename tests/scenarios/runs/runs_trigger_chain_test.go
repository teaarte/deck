package runs

import (
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestAChainReadsAsOneLine: the head of a chain reads the titles of the commands that run after it, in order; a
// command after another reads none.
func TestAChainReadsAsOneLine(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("chain", harness.TestManifest(
		[]string{harness.AgentCommand("collect", ""), harness.AgentCommand("sum", harness.ProcessField), harness.AgentCommand("publish", harness.ProcessField)},
		[]string{`{"command": "publish", "after": "sum"}`, `{"command": "collect", "cron": "0 9 * * *"}`, `{"command": "sum", "after": "collect"}`}))
	var ts []struct {
		Command string
		Step    int
		Then    []string
	}
	e.Must("deck.triggers_list", map[string]any{"project": "chain"}, &ts)
	if len(ts) != 3 {
		t.Fatalf("three triggers: %+v", ts)
	}
	for _, tr := range ts {
		switch {
		case tr.Command == "collect" && !slices.Equal(tr.Then, []string{"sum", "publish"}):
			t.Fatalf("the head reads what runs after it in order: %+v", ts)
		case tr.Command != "collect" && (tr.Step == 0 || len(tr.Then) > 0):
			t.Fatalf("a command after another is a step of the chain with no then: %+v", ts)
		}
	}
}
