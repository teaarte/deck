package browser

import (
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// islandRow measures the running row of Today unfolded: its boxes 32 or 24 px, its glyphs 16 or 12 px, 8 px between
// its parts and 2 px between its lines; it says "ok" or what is off.
const islandRow = `(() => {
	const row = [...(` + todayPanel + `?.querySelectorAll('[data-item]') ?? [])].find((r) => r.querySelector('[data-verb="stop"]'));
	if (!row) return 'no running row';
	const bad = [], at = (el) => el.getBoundingClientRect(), near = (a, b) => Math.abs(a - b) < 0.6;
	const box = (what, el, sizes, square) => {
		if (!el) return bad.push('no ' + what);
		const r = at(el);
		if (!sizes.some((s) => near(r.height, s))) bad.push(what + ' ' + r.height + 'px high');
		if (square && !near(r.width, r.height)) bad.push(what + ' ' + r.width + 'px wide');
	};
	const glyph = (el) => el.closest('[data-item]') === row && el.parentElement.children.length === 1 ? el.parentElement : el;
	const icon = row.querySelector('svg[data-icon="activity"]'), chevron = row.querySelector('svg.tabler-icon-chevron-right');
	const title = row.querySelector('p'), pill = row.querySelector('[data-pill]'), stop = row.querySelector('[data-verb="stop"]');
	box('the lead icon', icon && glyph(icon), [32], true);
	box('the chevron', chevron && glyph(chevron), [32], true);
	box('the stop button', stop, [32, 24]);
	box('the mark', pill, [24]);
	for (const g of row.querySelectorAll('svg')) {
		const r = at(g);
		if (![16, 12].some((s) => near(r.width, s) && near(r.height, s))) bad.push('a glyph ' + r.width + 'x' + r.height + ' ' + (g.dataset.icon || g.getAttribute('class')));
	}
	const gap = (what, a, b) => { if (a && b && !near(at(b).left - at(a).right, 8)) bad.push(what + ' ' + (at(b).left - at(a).right) + 'px apart') };
	gap('the lead icon and the title', icon && glyph(icon), title);
	gap('the title and the mark', title, pill);
	gap('the title and the chevron', title?.closest('.deck-grow'), chevron && glyph(chevron));
	const line = title?.parentElement, next = line?.nextElementSibling;
	if (!next) bad.push('no second line');
	else if (!near(at(next).top - at(line).bottom, 2)) bad.push('lines ' + (at(next).top - at(line).bottom) + 'px apart');
	return bad.join('; ') || 'ok';
})()`

// islandLevel is "ok" when the island wears level 3 of the theme's shadows, as a probe of the same variable.
const islandLevel = `(() => {
	const probe = document.createElement('div');
	probe.style.boxShadow = 'var(--mantine-shadow-lg)';
	document.body.append(probe);
	const want = getComputedStyle(probe).boxShadow, got = getComputedStyle(` + islandEl + `).boxShadow;
	probe.remove();
	return want !== 'none' && got === want ? 'ok' : 'island ' + got + ' level 3 ' + want;
})()`

// TestRealBrowserTheIslandRowHasOneSizePerLevel (SCR-036, SCR-028): the row of what runs on Today has boxes of 32 or
// 24 px, glyphs of 16 or 12 px and 8 px between its parts; the island wears level 3.
func TestRealBrowserTheIslandRowHasOneSizePerLevel(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	svc := harness.NewService(t, nil)
	host := strings.TrimPrefix(svc.URL, "http://")
	e := harness.New(t)
	e.Project("slow", harness.ScriptManifest("go", "", fmt.Sprintf(`, "rights": [{"right": "network", "what": [%q], "why": "reads it"}]`, host)))
	e.SaveScript("slow", "scripts/main.py", "import time\ntime.sleep(300)\n")
	e.Start("slow", "go", nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("the island says what runs", islandEl+`?.dataset.island === 'working' && `+islandStill)
	if got := b.eval(islandLevel); got != "ok" {
		t.Fatalf("the island wears level 3: %s", got)
	}
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the island reaches it: %s", got)
	}
	b.until("Today with the running row and its sign of the internet", todayPanel+`?.querySelector('[data-item] [data-verb="stop"]') && `+
		todayPanel+`.querySelector('[data-pill="Goes to the internet"]') && `+islandStill)
	b.shot("island-row")
	if got := b.eval(islandRow); got != "ok" {
		t.Fatalf("the island's row has one size per level: %s", got)
	}
}
