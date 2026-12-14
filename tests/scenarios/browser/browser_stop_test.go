package browser

import (
	"context"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserStoppedRunsLeaveTheIsland: the island says a run works while it runs; once the owner stops both
// runs, it is calm again with no line.
func TestRealBrowserStoppedRunsLeaveTheIsland(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		<-ctx.Done()
		return provider.Result{Text: "cut"}
	}))
	cut := harness.Manifest(`{"commands": [{"name": "cut", "title": "Cut", "description": "Cuts a clip.",
      "executor": {"type": "agent", "prompt": "Cut the clip."}}]}`)
	e.Project("clips", cut)
	e.Project("reels", cut)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("a calm island", islandEl+`?.dataset.island === 'idle'`)
	a, r := e.Start("clips", "cut", nil), e.Start("reels", "cut", nil)
	e.WaitState(a, "running")
	e.WaitState(r, "running")
	// The line names the run's module and its state, not the command.
	b.until("the island says a run works", islandEl+`?.dataset.island === 'working' && ['clips is working', 'reels is working'].includes(`+
		islandEl+`.querySelector('[data-island-line]')?.innerText)`)
	e.Must("deck.process_stop", map[string]any{"process": a}, nil)
	e.Must("deck.process_stop", map[string]any{"process": r}, nil)
	e.WaitState(a, "stopped")
	e.WaitState(r, "stopped")
	b.until("the island is calm again with no line", islandEl+`?.dataset.island === 'idle' && !`+islandEl+`.querySelector('[data-island-line]')`)
}
