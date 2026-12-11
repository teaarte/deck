package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserAFilterAnswersAtOnce: a pick of a filter at the top shows in the next frame, and reads again only the
// blocks after it and those of the side.
func TestRealBrowserAFilterAnswersAtOnce(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("lab", harness.SideManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "lab", "collection": "trades", "records": harness.Jsonl(
		map[string]any{"title": "a", "coin": "COIN", "side": "long"}, map[string]any{"title": "b", "coin": "ETH", "side": "short"},
		map[string]any{"title": "c", "coin": "COIN", "side": "short"})}, nil)
	b := Open(t)
	rows := `[...document.querySelectorAll('[data-grid] tbody tr')].filter((x) => x.offsetParent).length`
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/p/lab/lab")
	open := `document.querySelector('[data-title="Open"] [data-stat]')?.innerText.trim()`
	b.until("every trade", rows+` === 3 && document.querySelector('[data-top-filter="coin"]') && `+open+` === '3'`)
	// Each read of the screen from now on is kept with the block it asked for, none for the whole screen.
	b.eval(`(window.reads = [], window.fetch = ((f) => (u, init) => {
		if (String(u).includes('deck.screen_get')) window.reads.push(JSON.parse(init.body).block ?? 'whole');
		return f(u, init) })(window.fetch), '')`)
	b.eval(`(document.querySelector('[data-top-filter="coin"]').click(), '')`)
	option := `(() => { const id = document.querySelector('[data-top-filter="coin"]').getAttribute('aria-controls');
		return [...(document.getElementById(id)?.querySelectorAll('[role=option]') ?? [])].find((o) => o.innerText.trim() === 'ETH') })()`
	b.until("the option ETH", option)
	if got := b.eval(`(async () => { ` + option + `.click(); await new Promise((r) => requestAnimationFrame(() => r()));
		return document.querySelector('[data-top-filter="coin"]').value })()`); got != "ETH" {
		t.Fatalf("the pick shows in the next frame: %q", got)
	}
	b.until("the blocks after the filter and the side narrowed", `location.hash.includes('coin=ETH') && `+rows+` === 1 && `+open+` === '1'`)
	if got := b.eval(`window.reads.slice().sort().join(',')`); got != "b2,s0,s1" {
		t.Fatalf("only the table after the filters and the side are read again: %q", got)
	}
	b.shot("filter-picked")
}
