package providers

import (
	"testing"

	"deck2/tests/harness"
)

// TestANoOnALoginHoldsOverTheCLIsAlways: spec: MDL-047, GATE-001. A module declares the CLI and its added login; the
// owner's no on the login wins over the CLI's always: no assignment, no start on it; the CLI's own login still runs.
func TestANoOnALoginHoldsOverTheCLIsAlways(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	secondLogin(e, "good-code-2")
	e.Must("deck.project_create", map[string]any{"name": "both", "manifest": harness.Declared(harness.Declare(harness.PlainManifest, bothLogins))}, nil)
	e.Grant("both", "login", "claude-code")
	e.Must("deck.right_set", map[string]any{"project": "both", "right": "login", "subject": "claude-code-2", "answer": "no"}, nil)

	calls := c.Calls()
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "both", "command": "work", "models": []string{"claude-code-2"}}, 422,
		"the owner said no to for module both")
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "both", "models": []string{"claude-code-2"}}, 422,
		"the owner said no to for module both")
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "models": []string{"claude-code-2"}}, nil)
	e.Refused("both.work", map[string]any{}, 403, "claude-code-2")
	if c.Calls() != calls {
		t.Fatalf("the CLI never ran on the login the owner said no to: %d calls, %d before", c.Calls(), calls)
	}

	e.UseModels("both.work", "claude-code")
	if p := e.WaitState(e.Start("both", "work", nil), "waiting:right", "done", "error"); p.State != "done" || p.Provider != "claude-code" {
		t.Fatalf("the CLI's own login, given always, still runs: %+v", p)
	}
}
