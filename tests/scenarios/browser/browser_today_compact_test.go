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

// failureRow measures the row of a failure on Today: its text at least 40% of the row, its buttons at its end, its
// Details on a line of its own under the text, at least 44 px tall on a phone.
const failureRow = `((phone) => {
	const r = [...` + todayPanel + `.querySelectorAll('[data-item][data-tone="error"]')].find((x) => x.querySelector('[data-details]'));
	if (!r) return 'no failure row';
	const o = r.getBoundingClientRect(), head = r.firstElementChild.getBoundingClientRect(), bad = [];
	const d = r.querySelector('[data-details]').getBoundingClientRect(), a = r.querySelector('[data-actions]').getBoundingClientRect();
	if (head.width < o.width * 0.4) bad.push('text ' + Math.round(head.width) + ' of ' + Math.round(o.width) + 'px');
	if (d.top < head.bottom - 0.5 || d.top < a.bottom - 0.5) bad.push('Details beside the text, not under it');
	if (a.right < o.right - 1) bad.push('buttons ' + Math.round(o.right - a.right) + 'px off the end');
	if (phone && d.height < 44) bad.push('Details ' + Math.round(d.height) + 'px tall');
	return bad.join('; ') || 'ok';
})`

// clipped are the texts of an open dialog cut by its edges or by their own box.
const clipped = `(() => {
	const c = document.querySelector('.mantine-Modal-content'), o = c.getBoundingClientRect(), bad = [];
	for (const x of c.querySelectorAll('h1, h2, h3, h4, p, button, td, th, [data-empty]')) {
		const b = x.getBoundingClientRect();
		if (!b.width || !x.offsetParent) continue;
		if (b.left < o.left - 0.5 || b.right > o.right + 0.5 || b.bottom > o.bottom + 0.5) bad.push('out: ' + x.tagName + ' ' + x.innerText.slice(0, 30) + ' ' + JSON.stringify([b.left, b.right, b.bottom, o.right, o.bottom].map(Math.round)));
		else if (x.scrollWidth > x.clientWidth + 1 && getComputedStyle(x).overflowX !== 'visible') bad.push('cut: ' + x.tagName + ' ' + x.innerText.slice(0, 30));
	}
	return bad.join('; ') || 'ok';
})()`

// TestRealBrowserTodayFailureRowReads (SCR-023): a failure row on a computer and a phone keeps its text readable, its
// buttons at its end and its Details under the text; the dialog Done without you cuts no text.
func TestRealBrowserTodayFailureRowReads(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("broken", harness.ScriptManifest("fetch", "", ""))
	e.SaveScript("broken", "scripts/main.py", "import sys\nprint('the site answered 503 Service Unavailable at every one of three tries', file=sys.stderr)\nsys.exit(3)\n")
	e.WaitState(e.Start("broken", "fetch", nil), "error")
	b := Open(t)
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		b.call("browser_resize", map[string]any{"width": size[0], "height": size[1]})
		b.Open(e, "#/deck/cockpit")
		b.until("the failure on Today", todayPanel+`?.querySelector('[data-item][data-tone="error"] [data-details]')`)
		b.shot("today-failure-" + strconv.Itoa(size[0]))
		if got := b.eval(failureRow + `(` + strconv.FormatBool(size[0] < 500) + `)`); got != "ok" {
			t.Errorf("the failure row at %d px: %s", size[0], got)
		}
		b.eval(`(` + todayPanel + `.querySelector('[data-dialog-open="changes"]').click(), '')`)
		b.until("Done without you open", `document.querySelector('.mantine-Modal-content [data-empty]')`)
		b.shot("done-without-you-" + strconv.Itoa(size[0]))
		if got := b.eval(clipped); got != "ok" {
			t.Errorf("Done without you at %d px: %s", size[0], got)
		}
		if got := b.eval(`String([...document.querySelectorAll('.mantine-Modal-body :is(h2, h3)')].filter((x) => x.offsetParent && x.innerText.trim() === 'Changes').length)`); got != "0" {
			t.Errorf("Done without you at %d px says Changes again under its tab: %s", size[0], got)
		}
	}

	// Read all says on the island what it read and closed, though its block is gone with its rows. spec: SCR-023
	e.Must("deck.owner_notify", map[string]any{"project": "broken", "text": "a note"}, nil)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("Read all", todayPanel+`?.querySelector('[data-verb="read_all"]') && `+todayPanel+`.innerText.includes('a note')`)
	b.eval(`(` + todayPanel + `.querySelector('[data-verb="read_all"]').click(), '')`)
	b.until("the line of what Read all read and closed", `document.querySelector('[data-island-answered]')?.innerText.includes('Notes and changes read: 1; failures closed: 1')`)
}
