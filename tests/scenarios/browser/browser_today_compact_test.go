package browser

import (
	"strconv"
	"testing"

	"deck2/tests/harness"
)

// compactToday measures Today unfolded: a row's text cut, its buttons off its end, unlabelled or under 44 px, gaps over
// 16 px, and Done without you unlabelled or not alone on the panel's first line at its end over the first block.
const compactToday = `(() => {
	const p = ` + todayPanel + `, top = p.getBoundingClientRect().top, bad = [];
	const inside = (a, b) => a.top >= b.top - 0.5 && a.bottom <= b.bottom + 0.5 && a.left >= b.left - 0.5 && a.right <= b.right + 0.5;
	for (const r of p.querySelectorAll('[data-item]')) {
		const o = r.getBoundingClientRect(), name = r.innerText.split('\n')[0];
		for (const x of r.querySelectorAll(':scope > :not(:last-child) p')) {
			if (x.scrollWidth > x.clientWidth + 1 || x.getBoundingClientRect().right > o.right + 0.5) bad.push('text cut: ' + x.innerText);
		}
		const under = r.lastElementChild, head = under.previousElementSibling.getBoundingClientRect();
		for (const x of r.querySelectorAll('[data-actions] button')) {
			const b = x.getBoundingClientRect(), label = x.querySelector('.mantine-Button-label');
			if (!inside(b, o)) bad.push('button out of its row: ' + (x.dataset.verb || x.innerText));
			if (b.left < head.right - 0.5 || b.top > head.bottom) bad.push('button not at the end of ' + name);
			if (label && (label.getBoundingClientRect().width < 8 || !label.innerText.trim())) bad.push('button with no label in ' + name);
			if (b.height < 44) bad.push('button ' + Math.round(b.height) + 'px in ' + name);
		}
	}
	const cells = [...p.querySelectorAll('[data-grid] > *')].filter((c) => c.getBoundingClientRect().height > 0);
	for (let i = 1; i < cells.length; i++) {
		const g = cells[i].getBoundingClientRect().top - cells[i - 1].getBoundingClientRect().bottom;
		if (g > 16) bad.push('gap ' + Math.round(g) + 'px');
	}
	const first = cells[0]?.getBoundingClientRect();
	const hb = p.querySelector('[data-dialog-open="changes"]'), h = hb?.getBoundingClientRect();
	if (!h || h.top - top > 16) bad.push('history button ' + Math.round((h?.top ?? 0) - top) + 'px from the top');
	if (h && first && (first.top - h.bottom > 16 || first.top < h.bottom - 0.5)) bad.push('first block ' + Math.round(first.top - h.bottom) + 'px under the history button');
	if (h && first && Math.abs(h.right - first.right) > 16) bad.push('history button not at the end of its line');
	if (hb && hb.innerText.trim() !== 'Done without you') bad.push('history button labelled ' + JSON.stringify(hb.innerText));
	return bad.join('; ') || 'ok';
})()`

// long is a note longer than a row's line on a phone.
const long = "A note too long for one line on a phone"

// TestRealBrowserTodayIsCompact (SCR-023): on a phone Today's rows keep labelled buttons of 44 px at their end and wrap
// long text rather than cut it; blocks stand close, Done without you, labelled, the first line, the first block under it.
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
	e.Must("deck.owner_notify", map[string]any{"project": "notes", "text": long}, nil)
	b.until("Today with Set aside, Paused modules, Running and the note", todayPanel+`?.querySelector('[data-fold]') && `+todayPanel+`.querySelector('[data-verb="resume"]') && `+
		todayPanel+`.querySelector('[data-verb="stop"]') && `+todayPanel+`.innerText.includes('`+long+`') && `+islandStill)
	b.eval(`(` + todayPanel + `.querySelector('[data-fold="closed"]').click(), '')`)
	b.until("Set aside unfolded", todayPanel+`.querySelectorAll('[data-item]').length >= 4`)
	b.shot("today-compact")
	if got := b.eval(compactToday); got != "ok" {
		t.Fatalf("Today is compact: %s", got)
	}
	lines := `(() => {
		const x = [...` + todayPanel + `.querySelectorAll('[data-item] p')].find((p) => p.innerText === '` + long + `');
		return x ? String(Math.round(x.getBoundingClientRect().height / parseFloat(getComputedStyle(x).lineHeight))) : '0';
	})()`
	if got, _ := strconv.Atoi(b.eval(lines)); got < 2 {
		t.Fatalf("the long note wraps to a second line: %d lines", got)
	}
}
