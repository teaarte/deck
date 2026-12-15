package browser

import (
	"testing"

	"deck2/tests/harness"
)

// moreManifest has a filter in the row and two under More, one of options and one of the values of a field.
var moreManifest = harness.Manifest(`{"collections": [{"name": "trades", "description": "Trades", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "coin": {"type": "string"}, "side": {"type": "string"},
      "desk": {"type": "string"}}, "required": ["title"]}}],
  "commands": [],
  "screens": [{"name": "lab", "title": "Trades", "params": {"coin": "string", "side": "string", "desk": "string"},
    "blocks": [
      {"type": "filter", "title": "Coin", "param": "coin", "source": {"collection": "trades"}, "field": "coin"},
      {"type": "filter", "title": "Side", "param": "side", "options": ["long", "short"], "more": true},
      {"type": "filter", "title": "Desk", "param": "desk", "source": {"collection": "trades"}, "field": "desk", "more": true},
      {"type": "table", "title": "Trades", "source": {"collection": "trades", "sort": "title",
        "where": "(param.coin == nil || coin == param.coin) && (param.side == nil || side == param.side) && (param.desk == nil || desk == param.desk)"},
      "columns": [{"label": "Title", "bind": "title"}]}]}]}`)

// TestRealBrowserFiltersFoldUnderMore: a filter's label is tied to its drop-down; the filters marked more wait under
// More, and one set, from the address or under More, stands in the row as a chip whose clear drops it (SCR-024).
func TestRealBrowserFiltersFoldUnderMore(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("lab", moreManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "lab", "collection": "trades", "records": harness.Jsonl(
		map[string]any{"title": "a", "coin": "COIN", "side": "long", "desk": "North"},
		map[string]any{"title": "b", "coin": "ETH", "side": "short", "desk": "South"},
		map[string]any{"title": "c", "coin": "COIN", "side": "short", "desk": "North"})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	rows := `[...document.querySelectorAll('[data-grid] tbody tr')].filter((x) => x.offsetParent).length`
	chip := func(f string) string {
		return `document.querySelector('[data-filters] [data-filter-chip="` + f + `"]')`
	}

	b.Open(e, "#/p/lab/lab?side=short")
	b.until("the set filter under More as a chip in the row", rows+` === 2 && `+chip("side")+`?.innerText.trim() === 'Side: short'`)
	if got := b.eval(`document.querySelector('[data-top-filter="coin"]').labels?.[0]?.innerText.trim() ?? ''`); got != "Coin" {
		t.Fatalf("the label of the filter in the row is tied to its drop-down: %q", got)
	}
	if got := b.eval(`String([!!document.querySelector('[data-top-filter="side"]'), !!document.querySelector('[data-top-filter="desk"]'),
		document.querySelector('[data-filters] [data-filters-more]')?.getAttribute('data-filters-more'), !!` + chip("desk") + `])`); got != "false,false,2,false" {
		t.Fatalf("the filters marked more wait under More, the one not set has no chip: %q", got)
	}
	b.eval(`(` + chip("side") + `.querySelector('button').click(), '')`)
	b.until("the chip's clear drops the filter", `!location.hash.includes('side=short') && `+rows+` === 3 && !`+chip("side"))

	b.eval(`(document.querySelector('[data-filters-more]').click(), '')`)
	b.until("the filters under More", `document.querySelector('[data-top-filter="desk"]') && document.querySelector('[data-top-filter="side"]')`)
	if got := b.eval(`document.querySelector('[data-top-filter="desk"]').labels?.[0]?.innerText.trim() ?? ''`); got != "Desk" {
		t.Fatalf("the label of a filter under More is tied to its drop-down: %q", got)
	}
	b.pick(`[data-top-filter="desk"]`, "South")
	b.until("a pick under More narrows the rows and stands in the row as a chip", `location.hash.includes('desk=South') && `+rows+` === 1
		&& `+chip("desk")+`?.innerText.trim() === 'Desk: South'`)
	b.shot("filters-more")
}

// TestRealBrowserAFilterSaysItsValuesAsTheTable: a filter of a field the table shows as tags offers its values as
// those tags read, and the table's columns keep their widths when the filter narrows its rows (SCR-027).
func TestRealBrowserAFilterSaysItsValuesAsTheTable(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("reads", harness.Manifest(`{"collections": [{"name": "articles", "description": "Articles", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "status": {"type": "string"}}, "required": ["title"]}}],
  "commands": [],
  "screens": [{"name": "list", "title": "Reading", "params": {"status": "string"},
    "blocks": [
      {"type": "filter", "title": "Status", "param": "status", "source": {"collection": "articles"}, "field": "status"},
      {"type": "table", "title": "Articles", "source": {"collection": "articles", "sort": "title",
        "where": "param.status == nil || status == param.status"},
      "columns": [{"label": "Title", "bind": "title"}, {"label": "Status", "bind": "status", "format": "tag"}]}]}]}`))
	e.Must("deck.record_upsert", map[string]any{"project": "reads", "collection": "articles", "records": harness.Jsonl(
		map[string]any{"title": "How a small database stays small and fast over many years of use", "status": "inbox"},
		map[string]any{"title": "Notes", "status": "reading"},
		map[string]any{"title": "Less", "status": "done"})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/p/reads/list")
	rows := `[...document.querySelectorAll('[data-grid] tbody tr')].filter((x) => x.offsetParent).length`
	widths := `[...document.querySelectorAll('[data-grid] thead th')].filter((x) => x.offsetParent).map((x) => Math.round(x.getBoundingClientRect().width)).join(',')`
	b.until("every article", rows+` === 3 && document.querySelector('[data-top-filter="status"]')`)
	before := b.eval(widths)
	tags := b.eval(`[...document.querySelectorAll('[data-grid] tbody [data-format="tag"]')].map((x) => x.innerText.trim()).sort().join(',')`)
	if tags != "DONE,INBOX,READING" {
		t.Fatalf("the table shows the statuses as tags: %q", tags)
	}
	b.eval(`(document.querySelector('[data-top-filter="status"]').click(), '')`)
	options := `(() => { const id = document.querySelector('[data-top-filter="status"]').getAttribute('aria-controls');
		return [...(document.getElementById(id)?.querySelectorAll('[role=option]') ?? [])].map((o) => o.innerText.trim()).filter((x) => x !== 'All').sort().join(',') })()`
	b.until("the options of the filter", options+` !== ''`)
	if got := b.eval(options); got != tags {
		t.Fatalf("the filter offers the values as the table's tags read them: %q, the tags %q", got, tags)
	}
	b.eval(`(() => { const id = document.querySelector('[data-top-filter="status"]').getAttribute('aria-controls');
		[...document.getElementById(id).querySelectorAll('[role=option]')].find((o) => o.innerText.trim() === 'DONE').click(); return '' })()`)
	b.until("the table narrowed to the pick", `location.hash.includes('status=done') && `+rows+` === 1`)
	if after := b.eval(widths); after != before {
		t.Fatalf("the table keeps its columns' widths when it filters: %q, before %q", after, before)
	}
	b.shot("filter-tags")
}
