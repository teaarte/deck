package owner

import (
	"context"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// newsCard is a module whose widget lists the news it fetched, by a command that may fail.
const newsCard = `{"collections": [{"name": "news", "description": "A piece of news.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "commands": [{"name": "fetch", "title": "Fetch", "description": "Fetches the news.", "input": {"type": "object", "properties": {}},
      "result": {"type": "object"}, "executor": {"type": "agent", "prompt": "Fetch the news."}}],
  "widget": {"name": "card", "sizes": ["1x1"], "blocks": [
      {"type": "list", "title": "Newest", "source": {"collection": "news", "limit": 3}, "item": {"title": "title"}}]}}`

// TestACardWithNoDataGivesItsStateLine: a widget none of whose blocks has data is empty at its root, and its module's
// card has the line of how its runs fail; a widget with data is ready. spec: SCR-026, DSCR-022
func TestACardWithNoDataGivesItsStateLine(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the site is down")
	}))
	e.Project("news", harness.Manifest(newsCard))
	for range 3 {
		e.WaitState(e.Start("news", "fetch", nil), "error")
	}
	root := func() string {
		var m struct {
			Root string
			Data map[string]struct{ State string }
		}
		e.Must("deck.widget_get", map[string]any{"project": "news"}, &m)
		return m.Data[m.Root].State
	}
	if s := root(); s != "empty" {
		t.Fatalf("a widget with no data is empty at its root: %q", s)
	}
	type card struct {
		Project string
		Widgets []string
		Fails   *struct {
			Title string
			Times int64
		}
	}
	menu := func() (card, int64) {
		var m struct {
			Projects []card
			Pulse    struct{ Failed int64 }
		}
		e.Must("deck.menu_get", nil, &m)
		for _, p := range m.Projects {
			if p.Project == "news" {
				return p, m.Pulse.Failed
			}
		}
		return card{}, m.Pulse.Failed
	}
	news, _ := menu()
	if len(news.Widgets) == 0 || news.Fails == nil || news.Fails.Times != 3 || news.Fails.Title != "Fetch" {
		t.Fatalf("the card of a widget has the line of its failed runs: %+v", news)
	}
	// Read all closes the failures, not the count of the runs that failed. spec: SCR-023, SCR-025
	e.Must("deck.feed_mark_read", map[string]any{"all": true}, nil)
	news, failed := menu()
	if news.Fails == nil || news.Fails.Times != 3 || news.Fails.Title != "Fetch" || failed != 1 || root() != "empty" {
		t.Fatalf("after Read all the card still says how its runs fail, and Health's tab counts it: %+v, %d", news, failed)
	}
	// One more failure after Read all counts with the three before it, as the runs do.
	e.WaitState(e.Start("news", "fetch", nil), "error")
	if news, _ = menu(); news.Fails == nil || news.Fails.Times != 4 {
		t.Fatalf("a failure after Read all adds to the runs that failed in a row: %+v", news.Fails)
	}

	e.Must("deck.record_upsert", map[string]any{"project": "news", "collection": "news", "records": harness.Jsonl(map[string]any{"title": "Rain"})}, nil)
	if s := root(); s != "ready" {
		t.Fatalf("a widget with data is ready: %q", s)
	}
}
