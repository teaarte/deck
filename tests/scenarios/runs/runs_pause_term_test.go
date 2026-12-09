package runs

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAPauseWithATermLeavesTheModuleAloneUntilItEnds: a paused module runs no trigger, hands over no failure, refuses the
// master's starts and saves but not the owner's start, shows its term on Today and resumes at it. spec: CMD-021, MOD-009
func TestAPauseWithATermLeavesTheModuleAloneUntilItEnds(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	asked := map[string]string{}
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "job":
			return provider.Result{Text: "done"}
		case "bad":
			return provider.Fail(fault.TaskFailed, "the site is down")
		case "reply":
			if !strings.Contains(c.Req.Prompt, "TIDYWORD") {
				break
			}
			mu.Lock()
			defer mu.Unlock()
			for key, call := range map[string]struct {
				tool string
				in   map[string]any
			}{
				"start":    {"work__job", map[string]any{}},
				"document": {"document_save", map[string]any{"project": "work", "name": "notes/plan.md", "kind": "doc", "text": "PLANWORD"}},
				"manifest": {"manifest_save", map[string]any{"project": "work", "manifest": workManifest, "reason": "tidy"}},
			} {
				out, bad := c.Tool(ctx, call.tool, call.in)
				if bad {
					out = "refused: " + out
				}
				asked[key] = out
			}
			return provider.Result{Text: "tidied"}
		}
		return harness.MasterScript(ctx, c)
	}), harness.WithClock())
	e.MasterAwake()
	p := e.Project("work", workManifest)
	until := harness.T0.Add(48 * time.Hour)
	e.Must("deck.project_pause", map[string]any{"project": "work", "paused": true, "until": until.Format(time.RFC3339)}, nil)

	// Two slots of its schedule pass inside the pause.
	e.Clock.Add(26 * time.Hour)
	e.Tick()
	e.Settle()
	if n := len(e.RunsOf("work", "job")); n != 0 {
		t.Fatalf("a paused module's trigger does not run: %d runs", n)
	}

	// The owner's own start passes; its failure stays in the owner's feed and is not handed to the master.
	e.WaitState(e.Run(p, "job"), "done")
	e.WaitState(e.Run(p, "bad"), "error")
	e.Settle()
	if runs := e.RunsOf("master", "on_error"); len(runs) != 0 {
		t.Fatalf("a paused module's failure is not handed to the master: %+v", runs)
	}

	// The master's turn starts no command of it and saves none of its documents or its manifest.
	e.MasterSaid(e.Say(0, "TIDYWORD tidy the module work"), 1)
	mu.Lock()
	if len(asked) != 3 {
		t.Errorf("the master's turn made its three calls: %v", asked)
	}
	for key, out := range asked {
		if !strings.HasPrefix(out, "refused: ") || !strings.Contains(out, "the owner paused module work until") {
			t.Errorf("the master's %s of a paused module is refused with deck's phrase: %s", key, out)
		}
	}
	mu.Unlock()
	if n := len(e.RunsOf("work", "job")); n != 1 {
		t.Fatalf("only the owner's run of the paused module ran: %d", n)
	}

	// Today lists the pause with its term and Resume.
	var paused []struct {
		Project, State, Line string
		Open                 struct{ Command, Verb string }
	}
	e.Must("deck.project_pauses_list", map[string]any{}, &paused)
	found := false
	for _, it := range paused {
		if it.State == "paused" && it.Project == "work" && strings.Contains(it.Line, "work paused until 2026-09-27") &&
			it.Open.Command == "deck.project_pause" && it.Open.Verb == "resume" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Today's paused modules say the module is paused until its term, with Resume: %+v", paused)
	}
	var ts []struct{ Word string }
	e.Must("deck.triggers_list", map[string]any{"project": "work"}, &ts)
	if len(ts) != 1 || !strings.HasPrefix(ts[0].Word, "module paused until 2026-09-27") {
		t.Fatalf("Schedule's row says the pause with its term: %+v", ts)
	}

	// At its term the tick resumes it, and its schedule goes on from the next slot.
	e.Clock.Add(22*time.Hour + 30*time.Minute)
	e.Tick()
	var rows []struct {
		Paused      bool
		PausedUntil string `json:"paused_until"`
	}
	e.Must("deck.projects_list", map[string]any{"project": "work"}, &rows)
	if len(rows) != 1 || rows[0].Paused || rows[0].PausedUntil != "" {
		t.Fatalf("the tick resumes a pause at its term: %+v", rows)
	}
	e.Clock.Add(31 * time.Minute)
	e.Tick()
	e.Until("the schedule to run after the pause", func() bool { return len(e.RunsOf("work", "job")) == 2 })
	e.Must("deck.project_pauses_list", map[string]any{}, &paused)
	if len(paused) != 0 {
		t.Fatalf("a resumed module leaves Today's paused modules: %+v", paused)
	}
}

// workManifest is a module with a daily job and a command that fails.
var workManifest = harness.TestManifest([]string{harness.AgentCommand("job", ""), harness.AgentCommand("bad", "")},
	[]string{`{"command": "job", "cron": "0 9 * * *"}`})

// TestOnlyTheOwnerLiftsAPause: the master's turn neither resumes a paused module or trigger nor moves its term; the
// pause holds until the owner resumes it. spec: CMD-021
func TestOnlyTheOwnerLiftsAPause(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	asked := map[string]string{}
	var trigger int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() != "reply" || !strings.Contains(c.Req.Prompt, "LIFTWORD") {
			return harness.MasterScript(ctx, c)
		}
		mu.Lock()
		defer mu.Unlock()
		for key, call := range map[string]struct {
			tool string
			in   map[string]any
		}{
			"resume":  {"project_pause", map[string]any{"project": "work", "paused": false}},
			"term":    {"project_pause", map[string]any{"project": "work", "paused": true, "until": harness.T0.Add(2 * time.Hour).Format(time.RFC3339)}},
			"trigger": {"trigger_pause", map[string]any{"trigger": trigger, "paused": false}},
		} {
			out, bad := c.Tool(ctx, call.tool, call.in)
			if bad {
				out = "refused: " + out
			}
			asked[key] = out
		}
		return provider.Result{Text: "resumed"}
	}), harness.WithClock())
	e.MasterAwake()
	e.Project("work", workManifest)
	var ts []struct{ ID int64 }
	e.Must("deck.triggers_list", map[string]any{"project": "work"}, &ts)
	if len(ts) != 1 {
		t.Fatalf("the module has its trigger: %+v", ts)
	}
	trigger = ts[0].ID
	until := harness.T0.Add(48 * time.Hour).Format(time.RFC3339)
	e.Must("deck.trigger_pause", map[string]any{"trigger": trigger, "paused": true}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "work", "paused": true, "until": until}, nil)

	e.MasterSaid(e.Say(0, "LIFTWORD resume the module work"), 1)
	mu.Lock()
	if len(asked) != 3 {
		t.Errorf("the master's turn made its three calls: %v", asked)
	}
	for key, out := range asked {
		if !strings.HasPrefix(out, "refused: ") || !strings.Contains(out, "the owner resumes it or changes its term") {
			t.Errorf("the master's %s of a pause is refused: %s", key, out)
		}
	}
	mu.Unlock()
	pause := func() (bool, string, bool) {
		var rows []struct {
			Paused      bool
			PausedUntil string `json:"paused_until"`
		}
		e.Must("deck.projects_list", map[string]any{"project": "work"}, &rows)
		var tr []struct {
			Own bool `json:"own_paused"`
		}
		e.Must("deck.triggers_list", map[string]any{"project": "work"}, &tr)
		return len(rows) == 1 && rows[0].Paused, rows[0].PausedUntil, len(tr) == 1 && tr[0].Own
	}
	if paused, term, own := pause(); !paused || term == "" || !own {
		t.Fatalf("the pauses hold with their term: %v %q %v", paused, term, own)
	}

	// The owner's resume passes.
	e.Must("deck.project_pause", map[string]any{"project": "work", "paused": false}, nil)
	e.Must("deck.trigger_pause", map[string]any{"trigger": trigger, "paused": false}, nil)
	if paused, term, own := pause(); paused || term != "" || own {
		t.Fatalf("the owner resumes the pauses: %v %q %v", paused, term, own)
	}
}
