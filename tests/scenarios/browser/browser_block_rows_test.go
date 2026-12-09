package browser

import (
	"testing"

	"deck2/tests/harness"
)

const longNet = "down 215 KB/s · up 176 KB/s · peak 912 KB/s at noon · 14 hosts seen in the last hour of the night"

var rowsManifest = harness.Manifest(`{"title": "Rows", "icon": "list",
  "collections": [{"name": "meters", "description": "Meters", "key": "name", "display": "name", "schema": {"type": "object", "required": ["name"],
    "properties": {"name": {"type": "string"}, "text": {"type": "string"}, "status": {"type": "string"}}}}],
  "screens": [
    {"name": "rows", "title": "Rows", "blocks": [
      {"type": "stat", "title": "Processor", "icon": "cpu", "source": {"collection": "meters"}},
      {"type": "stat", "title": "Network", "icon": "wifi", "source": {"collection": "meters", "where": "name == 'net'"}, "value": "rows[0].text"},
      {"type": "stat", "title": "Memory", "icon": "database", "source": {"collection": "meters"}},
      {"type": "columns", "blocks": [
        {"type": "stat", "title": "Processor", "icon": "cpu", "source": {"collection": "meters"}},
        {"type": "stat", "title": "Network", "icon": "wifi", "source": {"collection": "meters", "where": "name == 'net'"}, "value": "rows[0].text"},
        {"type": "stat", "title": "Memory", "icon": "database", "source": {"collection": "meters"}}]}]},
    {"name": "quiet", "title": "Quiet", "blocks": [
      {"type": "list", "title": "Waiting", "source": {"collection": "meters", "where": "status == 'waiting'"}, "item": {"title": "name"}},
      {"type": "columns", "blocks": [
        {"type": "list", "title": "Late", "source": {"collection": "meters", "where": "status == 'late'"}, "item": {"title": "name"}},
        {"type": "list", "title": "Open", "source": {"collection": "meters", "where": "status == 'open'"}, "item": {"title": "name"}}]}]},
    {"name": "said", "title": "Said", "blocks": [
      {"type": "list", "title": "Waiting", "source": {"collection": "meters", "where": "status == 'waiting'"}, "item": {"title": "name"}, "empty": "Nothing waits"}]}],
  "menu": ["rows", "quiet", "said"]
}`)

func rowsDeck(t *testing.T) (*harness.Env, *playwright) {
	e := harness.New(t)
	e.Project("rows", rowsManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "rows", "collection": "meters", "records": harness.Jsonl(
		map[string]any{"name": "net", "text": longNet, "status": "open"}, map[string]any{"name": "cpu", "status": "open"})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	return e, b
}

// TestRealBrowserCardsInARowShareOneHeight (WEB-002): three numbers in a row, one wrapping to several lines, stand
// one height, in a screen's grid and in a columns node.
func TestRealBrowserCardsInARowShareOneHeight(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := rowsDeck(t)
	b.Open(e, "#/p/rows/rows")
	b.until("six numbers, the network one long", `document.querySelectorAll('[data-stat-block]').length === 6 && document.body.innerText.includes('peak 912')`)
	for _, place := range []struct{ name, cards string }{
		{"the screen's grid", `[...document.querySelectorAll('[data-grid] > [class] > [data-stat-block]')]`},
		{"a columns node", `[...document.querySelectorAll('[data-columns] [data-stat-block]')]`},
	} {
		got := b.eval(`(() => { const cards = ` + place.cards + `, c = cards.map((x) => x.getBoundingClientRect());
			if (c.length !== 3) return 'cards ' + c.length;
			if (c.some((r) => Math.abs(r.top - c[0].top) > 1)) return 'not one row';
			const v = cards.find((x) => x.dataset.title === 'Network').querySelector('[data-stat]');
			if (v.getBoundingClientRect().height < 2.5 * parseFloat(getComputedStyle(v).lineHeight)) return 'the long value does not wrap';
			return c.every((r) => Math.abs(r.height - c[0].height) < 1) ? 'one height' : c.map((r) => r.height).join(',') })()`)
		if got != "one height" {
			t.Fatalf("%s: the cards of a row are one height: %s", place.name, got)
		}
	}
	b.shot("rows-one-height")
}

// TestRealBrowserAnEmptyBlockIsNotDrawn (SCR-020): a list with no rows and no empty text of its own draws nothing and
// leaves no room, first on a screen or in a columns node; one with its own empty text says it.
func TestRealBrowserAnEmptyBlockIsNotDrawn(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := rowsDeck(t)
	b.Open(e, "#/p/rows/quiet")
	b.until("the open list with its rows", `document.querySelectorAll('[data-item]').length === 2`)
	got := b.eval(`(() => { const titles = [...document.querySelectorAll('[data-block]')].map((x) => x.innerText.split('\n')[0]);
		const cols = document.querySelector('[data-columns]').getBoundingClientRect().width;
		const open = document.querySelector('[data-columns] [data-block]').getBoundingClientRect().width;
		return [titles.join(','), document.querySelectorAll('[data-empty]').length, document.body.innerText.includes('Nothing here'), open > cols * 0.95].join('|') })()`)
	if got != "Open|0|false|true" {
		t.Fatalf("only the list with rows is drawn, across its row: %s", got)
	}
	b.Open(e, "#/p/rows/said")
	b.until("the list says its own empty text", `document.querySelector('[data-empty]')?.innerText === 'Nothing waits'`)
}
