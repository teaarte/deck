package browser

import (
	"testing"

	"deck2/tests/harness"
)

// compactToday measures Today unfolded: the rows too tall or with a button outside their line, the gaps between blocks
// over 16 px, the first block's distance from the panel's top and whether the history button stands on its title's line.
const compactToday = `(() => {
	const p = ` + todayPanel + `, top = p.getBoundingClientRect().top, bad = [];
	const inside = (a, b) => a.top >= b.top - 0.5 && a.bottom <= b.bottom + 0.5 && a.left >= b.left - 0.5 && a.right <= b.right + 0.5;
	for (const r of p.querySelectorAll('[data-item]')) {
		const o = r.getBoundingClientRect();
		if (o.height > 56) bad.push('row ' + Math.round(o.height) + 'px: ' + r.innerText.split('\n')[0]);
		for (const x of r.querySelectorAll('button[data-verb], [data-actions] button')) if (!inside(x.getBoundingClientRect(), o)) bad.push('button out of its row: ' + (x.dataset.verb || x.innerText));
	}
	const cells = [...p.querySelectorAll('[data-grid] > *')].filter((c) => c.getBoundingClientRect().height > 0);
	for (let i = 1; i < cells.length; i++) {
		const g = cells[i].getBoundingClientRect().top - cells[i - 1].getBoundingClientRect().bottom;
		if (g > 16) bad.push('gap ' + Math.round(g) + 'px');
	}
	const first = cells[0]?.getBoundingClientRect(), title = cells[0]?.querySelector('h3')?.getBoundingClientRect();
	const h = p.querySelector('[data-dialog-open="changes"]')?.getBoundingClientRect();
	if (!first || first.top - top > 16) bad.push('first block ' + Math.round((first?.top ?? 0) - top) + 'px from the top');
	if (!h || !title || Math.abs(h.top + h.height / 2 - (title.top + title.height / 2)) > 8) bad.push('history button off the first line');
	if (h && title && h.left < title.right) bad.push('history button over the title');
	return bad.join('; ') || 'ok';
})()`

// TestRealBrowserTodayIsCompact (SCR-023): on a phone Today's rows are one line each with their buttons at the end,
// its blocks stand close, and Done without you sits on the first block's line with nothing empty above it.
func TestRealBrowserTodayIsCompact(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, _ := islandEnv(t, 390, 844)
	post("a")
	b.until("the island grown into the ask", `'grown' in `+islandEl+`.dataset && `+islandStill)
	e.Must("deck.ask_later", map[string]any{"ask": e.Asks()[0].ID}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": true}, nil)
	e.Project("slow", harness.ScriptManifest("go", "", ""))
	e.SaveScript("slow", "scripts/main.py", "import time\ntime.sleep(300)\n")
	e.Start("slow", "go", nil)
	b.until("the island says what runs", islandEl+`?.dataset.island === 'working' && !('grown' in `+islandEl+`.dataset) && `+islandStill)
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the island reaches it: %s", got)
	}
	b.until("Today with Set aside, Paused modules and Running", todayPanel+`?.querySelector('[data-fold]') && `+todayPanel+`.querySelector('[data-verb="resume"]') && `+
		todayPanel+`.querySelector('[data-verb="stop"]') && `+islandStill)
	b.eval(`(` + todayPanel + `.querySelector('[data-fold="closed"]').click(), '')`)
	b.until("Set aside unfolded", todayPanel+`.querySelectorAll('[data-item]').length >= 3`)
	b.shot("today-compact")
	if got := b.eval(compactToday); got != "ok" {
		t.Fatalf("Today is compact: %s", got)
	}
}
