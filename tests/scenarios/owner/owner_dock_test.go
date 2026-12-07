package owner

import (
	"context"
	"encoding/json"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheDockReadsWhoWorksAndWaits: the dock reads menu_get, whose entries say which module runs a work and which waits
// for the owner, and nothing once both are done; deck has no strip widget any more.
func TestTheDockReadsWhoWorksAndWaits(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return provider.Result{Structured: json.RawMessage(`[]`)}
	}))
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("web", harness.Declared(harness.WebNotes))
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)

	work := e.Start("web", "score", map[string]any{"title": "x"})
	e.Until("the work of web in the menu", func() bool { return menuEntry(e, "web").Running == 1 })
	asks := pressAsks(e, pressRun(e, "picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}))
	if len(asks) != 1 {
		t.Fatalf("the run of picker waits for one call: %+v", asks)
	}
	web, picker, films := menuEntry(e, "web"), menuEntry(e, "picker"), menuEntry(e, "films")
	if web.Running != 1 || web.Asks != 0 || picker.Asks != 1 || films.Running+films.Asks+films.Errors != 0 {
		t.Fatalf("web runs one work, picker waits for one answer, films is quiet: %+v %+v %+v", web, picker, films)
	}

	close(release)
	e.WaitState(work, "done")
	if code, out := e.Press(asks[0].Button("allow")); code != 200 {
		t.Fatalf("the owner answers the ask: %d %s", code, out)
	}
	e.Until("both leave the dock", func() bool {
		web, picker := menuEntry(e, "web"), menuEntry(e, "picker")
		return web.Running+web.Asks == 0 && picker.Running+picker.Asks == 0
	})

	e.Refused("deck.widget_get", map[string]any{"widget": "strip"}, 404, "strip")
}
