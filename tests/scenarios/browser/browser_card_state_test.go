package browser

import (
	"context"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserACardWithNoDataShowsItsState: a module's card whose widget has no data shows the module's name, icon
// and how its runs fail, in place of its empty blocks, never an empty frame. spec: SCR-026, DSCR-022
func TestRealBrowserACardWithNoDataShowsItsState(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the site is down")
	}))
	e.Project("news", harness.Manifest(`{"title": "News fetcher", "icon": "news", "collections": [
    {"name": "items", "description": "An item.", "key": "name", "schema": {"type": "object", "properties": {"name": {"type": "string"}, "n": {"type": "integer"}}, "required": ["name"]}},
    {"name": "news", "description": "A piece of news.", "key": "title", "display": "title", "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "commands": [{"name": "fetch", "title": "Fetch", "description": "Fetches the news.", "input": {"type": "object", "properties": {}},
      "result": {"type": "object"}, "executor": {"type": "agent", "prompt": "Fetch the news."}}],
  "widget": {"name": "card", "sizes": ["2x1"], "blocks": [
      {"type": "list", "title": "Newest", "source": {"collection": "news", "limit": 3}, "item": {"title": "title"}}]}}`))
	for range 3 {
		e.WaitState(e.Start("news", "fetch", nil), "error")
	}
	b := cards(t, e, map[string][2]int64{"news": {2, 1}})
	b.until("the card's state", `document.querySelector('[data-module="news"] [data-widget-empty] [data-card-fails]')`)
	b.shot("card-state")
	got := b.eval(`(() => { const card = document.querySelector('[data-module="news"]'), c = card.getBoundingClientRect();
		const fails = card.querySelector('[data-card-fails]'), f = fails.getBoundingClientRect();
		const blocks = card.querySelector('[data-widget-blocks]');
		const hits = document.createElement('style');
		hits.textContent = '[data-module="news"] * { pointer-events: auto !important }';
		document.head.append(hits);
		const top = fails.contains(document.elementFromPoint(f.left + 4, f.top + f.height / 2));
		hits.remove();
		return [card.innerText.includes('News fetcher'), !!card.querySelector('svg[data-icon="news"]'), fails.innerText.trim(),
			f.top >= c.top && f.bottom <= c.bottom && top, getComputedStyle(blocks).visibility].join('|') })()`)
	if got != "true|true|Fetch failed 3 times|true|hidden" {
		t.Fatalf("the card with no data shows its name, icon and state line in place of its blocks: %s", got)
	}
	// A run failing again while the card stays empty draws its new state line.
	e.WaitState(e.Start("news", "fetch", nil), "error")
	b.until("the card's new state", `document.querySelector('[data-module="news"] [data-widget-empty] [data-card-fails]')?.innerText.trim() === 'Fetch failed 4 times'`)

	e.Must("deck.record_upsert", map[string]any{"project": "news", "collection": "news", "records": harness.Jsonl(map[string]any{"title": "Rain"})}, nil)
	b.until("the card shows its data", `!document.querySelector('[data-module="news"] [data-widget-empty]')
		&& document.querySelector('[data-module="news"] [data-widget-blocks]').innerText.includes('Rain')`)
}

// TestRealBrowserAStatWithNoIconDrawsNoTile: a stat that names no icon draws no tile of a letter beside its value; one
// that names an icon draws it. spec: SCR-014, SCR-026
func TestRealBrowserAStatWithNoIconDrawsNoTile(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("reading", cardOf(`{"type": "stat", "title": "To read", "source": {"collection": "items"}},
      {"type": "stat", "title": "Done", "icon": "check", "source": {"collection": "items"}}`))
	b := cards(t, e, map[string][2]int64{"reading": {2, 2}})
	b.until("two stats", `document.querySelectorAll('[data-module="reading"] [data-stat-block]').length === 2`)
	got := b.eval(`(() => { const of = (t) => document.querySelector('[data-module="reading"] [data-stat-block][data-title="' + t + '"]');
		return [!!of('To read').querySelector('[data-icon-letter], [data-icon]'), !!of('Done').querySelector('svg[data-icon="check"]')].join(' ') })()`)
	if got != "false true" {
		t.Fatalf("a stat without an icon draws no letter tile, one with an icon draws it: %s", got)
	}
}
