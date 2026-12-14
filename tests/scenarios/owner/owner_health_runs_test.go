package owner

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheHealthTabCountsFailedRunsAfterReadAll: a module's Health lists its failed runs from its runs, so Read all,
// which closes the failures, leaves all three on it. spec: SCR-025, DSCR-021
func TestTheHealthTabCountsFailedRunsAfterReadAll(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	var ts []struct {
		ID          int64
		LastProcess int64 `json:"last_process"`
	}
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	failed := map[int64]bool{}
	for range 3 {
		e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, nil)
		e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
		e.WaitState(ts[0].LastProcess, "error")
		failed[ts[0].LastProcess] = true
	}
	if len(failed) != 3 {
		t.Fatalf("three runs failed: %v", failed)
	}
	e.Must("deck.feed_mark_read", map[string]any{"all": true}, nil)
	var open []struct{ ID int64 }
	e.Must("deck.processes_list", map[string]any{"project": "digest", "failed": true}, &open)
	if len(open) != 0 {
		t.Fatalf("Read all closed the module's failures: %+v", open)
	}
	items := e.View("digest", "settings", map[string]any{"tab": "Health"}).Block("Failed runs").Items()
	var listed []string
	for _, it := range items {
		listed = append(listed, fmt.Sprintf("%s %s", it.Title, it.Tone))
	}
	if fmt.Sprint(listed) != "[work error work error work error]" {
		t.Fatalf("the Health tab still lists the three failed runs after Read all: %v", listed)
	}
}

// TestDekisMemoryTabSaysWhatDekiRemembers: Deki's Memory says what Deki remembers, a module's what its agents do.
// spec: SCR-038, SCR-025
func TestDekisMemoryTabSaysWhatDekiRemembers(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))
	for project, want := range map[string]string{"master": "What Deki remembers", "digest": "What its agents remember"} {
		b := e.View(project, "settings", map[string]any{"tab": "Memory"}).Block("Memory")
		if d := fmt.Sprint(b.Fields["description"]); !strings.HasPrefix(d, want) {
			t.Fatalf("the Memory of %s says %q: %q", project, want, d)
		}
	}
}
