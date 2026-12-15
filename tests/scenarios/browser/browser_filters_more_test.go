package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserFiltersFoldUnderMore (SCR-024, SCR-034): a filter's label is tied to its drop-down; Runs' filters
// marked more wait under More, one set stands in the row as a chip of its title whose clear drops it.
func TestRealBrowserFiltersFoldUnderMore(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	command := func(name, title string) string {
		return `{"name": "` + name + `", "title": "` + title + `", "description": "Does it.", "input": {"type": "object", "properties": {}},
    "executor": {"type": "agent", "prompt": "Do it."}, "result": {"type": "object", "properties": {}}}`
	}
	p := e.Project("reader", harness.Manifest(`{"title": "Reader", "commands": [`+command("gather", "Gather the news")+`, `+command("sort", "Sort the news")+`]}`))
	e.WaitState(e.Run(p, "gather"), "done")
	e.WaitState(e.Run(p, "sort"), "done")
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	history := `[...document.querySelectorAll('[data-block]')].find((x) => x.offsetParent && x.querySelector('[data-table]') && x.innerText.includes('History'))`
	rows := history + `?.querySelectorAll('tbody tr:not([data-row-more])').length`
	chip := func(f string) string {
		return `[...document.querySelectorAll('[data-filters] [data-filter-chip="` + f + `"]')].find((x) => x.offsetParent)`
	}

	b.Open(e, "#/deck/schedule?tab=Runs&command=gather")
	b.until("the set filter under More as a chip of the command's title", rows+` === 1 && `+chip("command")+`?.innerText.trim() === 'Command: Gather the news'`)
	if got := b.eval(`document.querySelector('[data-top-filter="state"]').labels?.[0]?.innerText.trim() ?? ''`); got != "State" {
		t.Fatalf("the label of the filter in the row is tied to its drop-down: %q", got)
	}
	if got := b.eval(`String([!!document.querySelector('[data-top-filter="command"]'), !!document.querySelector('[data-top-filter="model"]'),
		[...document.querySelectorAll('[data-filters] [data-filters-more]')].find((x) => x.offsetParent)?.getAttribute('data-filters-more'), !!` + chip("model") + `])`); got != "false,false,5,false" {
		t.Fatalf("the filters marked more wait under More, the one not set has no chip: %q", got)
	}
	b.eval(`(` + chip("command") + `.querySelector('button').click(), '')`)
	b.until("the chip's clear drops the filter", `!location.hash.includes('command=gather') && `+rows+` === 2 && !`+chip("command"))

	b.eval(`([...document.querySelectorAll('[data-filters-more]')].find((x) => x.offsetParent).click(), '')`)
	b.until("the filters under More", `document.querySelector('[data-top-filter="command"]') && document.querySelector('[data-top-filter="model"]')`)
	if got := b.eval(`document.querySelector('[data-top-filter="command"]').labels?.[0]?.innerText.trim() ?? ''`); got != "Command" {
		t.Fatalf("the label of a filter under More is tied to its drop-down: %q", got)
	}
	b.pick(`[data-top-filter="command"]`, "Sort the news")
	b.until("a pick under More narrows the rows and stands in the row as a chip", `location.hash.includes('command=sort') && `+rows+` === 1
		&& `+chip("command")+`?.innerText.trim() === 'Command: Sort the news'`)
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
