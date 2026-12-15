package browser

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

var windowManifest = harness.Manifest(`{"title": "Long", "icon": "list",
  "collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title", "schema": {"type": "object", "required": ["title"],
    "properties": {"title": {"type": "string"}, "note": {"type": "string"}}}}],
  "commands": [{"name": "tell", "title": "Tell", "description": "Tells the owner.", "result": {"type": "object"},
    "executor": {"type": "agent", "prompt": "Tell."}}],
  "screens": [
    {"name": "main", "title": "Long", "blocks": [
      {"type": "dialog", "name": "rows", "title": "All notes", "icon": "list", "blocks": [
        {"type": "stat", "title": "Notes", "source": {"collection": "notes"}},
        {"type": "table", "title": "Notes", "source": {"collection": "notes"}, "columns": [{"label": "Title", "bind": "title"}, {"label": "Note", "bind": "note"}]}]},
      {"type": "dialog", "name": "short", "title": "A form", "blocks": [{"type": "form", "title": "Tell", "command": "tell"}]},
      {"type": "actions", "title": "More", "actions": [{"label": "Tell", "command": "tell", "confirm": true}]}]}],
  "menu": ["main"]
}`)

// windowOf is the window around the element sel finds: its width tier, its sizes and those of the page, and the
// scroll and client heights of its content, body, region and table scroller.
func windowOf(sel string) string {
	return `JSON.stringify((() => { const c = document.querySelector('` + sel + `')?.closest('.mantine-Modal-content');
		if (!c) return {};
		const r = c.getBoundingClientRect(), of = (x) => x ? [x.scrollHeight, x.clientHeight] : null, t = c.querySelector('[data-table-scroll]');
		return { width: c.closest('[data-window]')?.dataset.window ?? '', w: r.width, h: r.height, bottom: r.bottom, vw: innerWidth, vh: innerHeight,
			content: of(c), body: of(c.querySelector('.mantine-Modal-body')), region: of(c.querySelector('[data-window-scroll]')), table: of(t),
			rows: c.querySelectorAll('tbody tr').length } })())`
}

type windowShape struct {
	Width                 string
	W, H, Bottom, VW, VH  float64
	Content, Body, Region []float64
	Table                 []float64
	Rows                  int
}

func readWindow(t *testing.T, b *playwright, sel string) windowShape {
	t.Helper()
	var w windowShape
	raw := b.eval(windowOf(sel))
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatalf("the window's numbers: %v %s", err, raw)
	}
	return w
}

// still says whether a pair of scroll and client heights has nothing to scroll.
func still(p []float64) bool { return len(p) == 2 && p[0] <= p[1]+1 }

// TestRealBrowserAWindowNeverScrolls (SCR-044, SCR-017): a dialog with a 200-row table neither scrolls as a whole nor
// as its body, the table scrolls in its place; each of the three widths; full screen on a phone; the island's too.
func TestRealBrowserAWindowNeverScrolls(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("long", windowManifest)
	var rows []map[string]any
	for i := 0; i < 200; i++ {
		rows = append(rows, map[string]any{"title": fmt.Sprintf("Note %03d", i), "note": "a line of the note"})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "long", "collection": "notes", "records": harness.Jsonl(rows...)}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1000, "height": 700})
	b.Open(e, "#/p/long/main")
	b.until("the dialogs' buttons", `document.querySelector('[data-dialog-open="rows"]') && document.querySelector('[data-dialog-open="short"]')`)

	table := func(name string) windowShape {
		t.Helper()
		b.eval(`(document.querySelector('[data-dialog-open="rows"]').click(), '')`)
		b.until(name+": the table in its window", `document.querySelectorAll('[data-dialog="rows"] tbody tr').length >= 20`)
		w := readWindow(t, b, `[data-dialog="rows"] [data-table]`)
		t.Logf("%s: %+v", name, w)
		if !still(w.Content) || !still(w.Body) || !still(w.Region) {
			t.Errorf("%s: the window, its body and its region do not scroll: %+v", name, w)
		}
		if len(w.Table) != 2 || w.Table[0] <= w.Table[1] {
			t.Errorf("%s: the table scrolls in its place: %+v", name, w)
		}
		if got := b.eval(`(() => { const s = document.querySelector('[data-dialog="rows"] [data-table-scroll]'); s.scrollTop = 300; return String(s.scrollTop > 0) })()`); got != "true" {
			t.Errorf("%s: the table's rows scroll: %s", name, got)
		}
		if w.Bottom > w.VH+1 {
			t.Errorf("%s: the window ends inside the page: %+v", name, w)
		}
		b.call("browser_press_key", map[string]any{"key": "Escape"})
		b.until(name+": the window closed", `!document.querySelector('[data-dialog="rows"] .mantine-Modal-content')`)
		return w
	}

	w := table("a table at 1000×700")
	if w.Width != "full" || w.W < 0.85*w.VW || w.W > w.VW {
		t.Errorf("a window with a table is full width: %+v", w)
	}

	b.eval(`(document.querySelector('[data-dialog-open="short"]').click(), '')`)
	b.until("the form in its window", `document.querySelector('[data-dialog="short"] [data-form], [data-dialog="short"] form')`)
	w = readWindow(t, b, `[data-dialog="short"] [data-window-scroll]`)
	if w.Width != "wide" || w.W < 740 || w.W > 780 || !still(w.Content) || !still(w.Body) {
		t.Errorf("a screen's dialog is wide and does not scroll: %+v", w)
	}
	// The scroller keeps room at its edge, so a first glyph and a focus ring there are not cut. spec: SCR-017
	if got := b.eval(firstGlyph); got != "ok" {
		t.Errorf("a dialog's first glyph stands inside what clips it: %s", got)
	}
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the form's window closed", `!document.querySelector('[data-dialog="short"] .mantine-Modal-content')`)

	b.eval(`([...document.querySelectorAll('button')].find((x) => x.innerText.trim() === 'Tell').click(), '')`)
	b.until("the question before the call", `document.querySelector('[data-confirm]')`)
	w = readWindow(t, b, `[data-confirm]`)
	if w.Width != "narrow" || w.W < 460 || w.W > 500 || !still(w.Content) || !still(w.Body) {
		t.Errorf("a question is narrow and does not scroll: %+v", w)
	}
	// The question says what the press does; the command and its parameters wait under the details. spec: SCR-034
	if got := b.eval(`document.querySelector('[data-confirm]').innerText`); strings.Contains(got, "long.tell") || strings.Contains(got, "{") {
		t.Errorf("a question shows no command or parameters before its details open: %q", got)
	}
	b.eval(`(document.querySelector('[data-confirm] [data-details]').click(), '')`)
	b.until("the command under the details", `document.querySelector('[data-confirm]').innerText.includes('long.tell')`)
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the question closed", `!document.querySelector('[data-confirm]')`)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	w = table("a table on a phone")
	if w.W < w.VW-1 || w.H < w.VH-1 {
		t.Errorf("on a phone a window takes the whole screen: %+v", w)
	}

	b.call("browser_resize", map[string]any{"width": 1000, "height": 700})
	b.Open(e, "#/")
	b.until("a calm island", islandEl+`?.dataset.island && `+islandStill)
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the island reaches it: %s", got)
	}
	button := todayPanel + `?.querySelector('[data-dialog-open="changes"]')`
	b.until("Today with its dialog's button", button)
	b.eval(`(` + button + `.click(), '')`)
	b.until("the island's dialog", `document.querySelector('[data-dialog="changes"] [role=tab]')`)
	w = readWindow(t, b, `[data-dialog="changes"] [role=tab]`)
	t.Logf("the island's dialog: %+v", w)
	if w.Width != "full" || w.W < 0.85*w.VW || !still(w.Content) || !still(w.Body) {
		t.Errorf("the island's dialog is one of the windows, full width with its table, and does not scroll: %+v", w)
	}

	// The window of a module's rights, opened by its card on Settings. spec: GATE-019
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example"], "why": "reads the news"}`,
		`{"right": "money", "what": ["@text"], "why": "sums it up"}`))
	b.Open(e, "#/deck/settings?tab=Rights")
	card := `[...document.querySelectorAll('[data-item]')].find((x) => x.innerText.split('\n')[0].trim() === 'reach')`
	b.until("the card of the module's rights", card)
	b.eval(`(` + card + `.click(), '')`)
	b.until("the window of the module's rights", `document.querySelectorAll('[data-dialog="module-rights"] [data-item]').length >= 2`)
	w = readWindow(t, b, `[data-dialog="module-rights"] [data-item]`)
	t.Logf("the rights of a module: %+v", w)
	if !still(w.Content) || !still(w.Body) || w.Bottom > w.VH+1 {
		t.Errorf("the window of a module's rights does not scroll as a whole or as its body: %+v", w)
	}
	b.shot("rights-module-window")
}

var openManifest = harness.Manifest(`{"title": "Notes", "icon": "list",
  "collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title", "schema": {"type": "object", "required": ["title"],
    "properties": {"title": {"type": "string"}, "note": {"type": "string"}}}}],
  "screens": [
    {"name": "main", "title": "Notes", "params": {"pick": "string"}, "blocks": [
      {"type": "dialog", "name": "rows", "title": "All notes", "icon": "list", "blocks": [
        {"type": "stat", "title": "Notes", "source": {"collection": "notes"}},
        {"type": "table", "title": "Every note", "source": {"collection": "notes"}, "columns": [{"label": "Title", "bind": "title"}, {"label": "Note", "bind": "note"}]}]},
      {"type": "dialog", "name": "note", "title": "A note", "button": false, "blocks": [
        {"type": "list", "title": "Picked", "source": {"collection": "notes", "where": "title == param.pick"}, "item": {"title": "title", "text": "note"}}]},
      {"type": "list", "title": "Notes", "span": "full", "source": {"collection": "notes"}, "item": {"title": "title", "text": "note"},
        "actions": [{"label": "Open", "screen": "main", "params": {"dialog": "note", "pick": "=title"}}]}]}],
  "menu": ["main"]
}`)

// opening presses what open finds and samples each frame for 1.5 s: when the window of name is in the page, its
// opacity, height and skeleton, and the reads of the screen a press began, whole or of its blocks.
func opening(name, open string) string {
	return `(() => { const t0 = performance.now(), s = window.__open = { t0, frames: [], done: false };
		const reads = window.__reads; reads.whole = 0; reads.blocks = [];
		` + open + `;
		const tick = () => { const now = performance.now() - t0, c = document.querySelector('[data-dialog="` + name + `"] .mantine-Modal-content');
			s.frames.push(c ? { t: now, o: Number(getComputedStyle(c).opacity), h: c.offsetHeight, p: !!c.querySelector('[data-pending]') } : { t: now });
			if (now < 1500) requestAnimationFrame(tick); else s.done = true; };
		requestAnimationFrame(tick); return '' })()`
}

type openFrame struct {
	T, O float64
	H    *float64
	// P says the window shows the shape of its body while its blocks are read.
	P bool
}

// TestRealBrowserADialogOpensAtOnce (SCR-044, DSCR-039): with deck 300 ms late a press opens the window at once, its
// height changes once, the page is not read again and scrolls as before; button false opens by an address alone.
func TestRealBrowserADialogOpensAtOnce(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", openManifest)
	var rows []map[string]any
	for i := range 40 {
		rows = append(rows, map[string]any{"title": fmt.Sprintf("Note %03d", i), "note": "a line of the note"})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes", "records": harness.Jsonl(rows...)}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1000, "height": 700})
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		await page.addInitScript(() => { const f = window.fetch, r = window.__reads = { whole: 0, blocks: [] };
			window.fetch = (u, o) => { const body = String(o?.body ?? '');
				if (String(u).includes('deck.screen_get') && !body.includes('"topic"')) {
					if (body.includes('"block"')) r.blocks.push({ t: performance.now() - (window.__open?.t0 ?? 0), body }); else r.whole++; }
				return f(u, o) }; });
		const s = await page.context().newCDPSession(page);
		await s.send('Network.enable');
		await s.send('Network.emulateNetworkConditions', { offline: false, latency: 300, downloadThroughput: -1, uploadThroughput: -1 }); }`})
	b.Open(e, "#/p/notes/main")
	b.until("the screen with its dialog's button", `document.querySelector('[data-dialog-open="rows"]') && document.querySelectorAll('[data-item]').length >= 20`)
	if got := b.eval(`String(!!document.querySelector('[data-dialog-open="note"]'))`); got != "false" {
		t.Errorf("a dialog with button false draws no button: %s", got)
	}

	// The page's scroller is the one around the screen's list that has more to show.
	b.eval(`(() => { let x = document.querySelector('[data-item]');
		while (x && x !== document.documentElement && !(x.scrollHeight > x.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(x).overflowY))) x = x.parentElement;
		window.__scroller = x && x !== document.documentElement ? x : document.scrollingElement;
		window.__scroller.scrollTo({ top: 400, behavior: 'instant' }); return '' })()`)
	page := `JSON.stringify({ y: Math.round(window.__scroller.scrollTop), html: getComputedStyle(document.documentElement).overflow, body: getComputedStyle(document.body).overflow })`
	before := b.eval(page)
	if !strings.Contains(before, `"y":400`) {
		t.Fatalf("the page scrolls: %s", before)
	}
	motion := b.eval(`String(parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--deck-motion-base')) || 0)`)
	var base float64
	fmt.Sscan(motion, &base)

	b.eval(opening("rows", `document.querySelector('[data-dialog-open="rows"]').click()`))
	b.until("the frames of the open", `window.__open.done && document.querySelectorAll('[data-dialog="rows"] tbody tr').length >= 20`)
	var frames []openFrame
	if err := json.Unmarshal([]byte(b.eval(`JSON.stringify(window.__open.frames)`)), &frames); err != nil {
		t.Fatal(err)
	}
	shown, full, changes, last := -1.0, -1.0, 0, -1.0
	for _, f := range frames {
		if f.H == nil {
			continue
		}
		if shown < 0 {
			shown = f.T
			if !f.P {
				t.Errorf("the window opens in the shape of its body: %+v", f)
			}
		}
		if full < 0 && f.O >= 0.99 {
			full = f.T
		}
		if last >= 0 && *f.H != last {
			changes++
		}
		last = *f.H
	}
	t.Logf("the window in the page at %.0f ms, whole at %.0f ms (motion-base %.0f ms), its height changed %d times", shown, full, base, changes)
	// A frame and the motion token, with the room of a loaded machine: still far below a window that waits for a read.
	if shown < 0 || shown > 150 {
		t.Errorf("the window is in the page within a frame of the press: %.0f ms", shown)
	}
	if full < 0 || full > shown+2*base {
		t.Errorf("the window is whole within the motion token (%.0f ms) of being in the page: %.0f ms, in at %.0f", base, full, shown)
	}
	if changes > 1 {
		t.Errorf("the window's height changes at most once: %d times", changes)
	}
	var reads struct {
		Whole  int
		Blocks []struct {
			T    float64
			Body string
		}
	}
	readsOf := func() {
		t.Helper()
		if err := json.Unmarshal([]byte(b.eval(`JSON.stringify(window.__reads)`)), &reads); err != nil {
			t.Fatal(err)
		}
	}
	readsOf()
	if reads.Whole != 0 || len(reads.Blocks) != 1 || reads.Blocks[0].T > 20 || !strings.Contains(reads.Blocks[0].Body, `"dialog":"rows"`) {
		t.Errorf("the press reads the dialog's blocks alone, at once: %+v", reads)
	}

	b.eval(`(window.__shut = [], document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })),
		requestAnimationFrame(() => requestAnimationFrame(() => window.__shut.push(` + page + `))), '')`)
	b.until("the window closed", `window.__shut.length && !document.querySelector('[data-dialog="rows"] .mantine-Modal-content')`)
	if got := b.eval(`window.__shut[0]`); got != before {
		t.Errorf("the page scrolls again as the window starts to close: %s, before %s", got, before)
	}
	if got := b.eval(page); got != before {
		t.Errorf("closed, the page is as before: %s, before %s", got, before)
	}
	readsOf()
	if reads.Whole != 0 {
		t.Errorf("the screen is not read again after the window closed: %+v", reads)
	}

	b.eval(`(window.__mark = document.querySelector('[data-item]'), '')`)
	b.eval(opening("note", `[...document.querySelectorAll('button')].find((x) => x.innerText.trim() === 'Open').click()`))
	b.until("the dialog without a button, opened by its address", `window.__open.done && document.querySelectorAll('[data-dialog="note"] [data-item]').length === 1`)
	readsOf()
	if got := b.eval(`String(location.hash.includes('dialog=note') && location.hash.includes('pick=') && document.contains(window.__mark))`); got != "true" || reads.Whole != 0 {
		t.Errorf("the dialog opens by its address with its params, the screen under it drawn and not read again: %s %+v", got, reads)
	}
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the dialog closed", `!document.querySelector('[data-dialog="note"] .mantine-Modal-content')`)
	readsOf()
	if got := b.eval(`String(!location.hash.includes('pick=') && !location.hash.includes('dialog=') && document.contains(window.__mark))`); got != "true" || reads.Whole != 0 {
		t.Errorf("closed, its params leave the address and the screen is not read again: %s %s %+v", got, b.eval(`location.hash`), reads)
	}
}

// firstGlyph measures the ink of the first letter of the open dialog's first line, by the font it is drawn in, against
// the left edge of each box around it that clips: "ok", or where it is cut.
const firstGlyph = `(() => {
	const c = document.querySelector('.mantine-Modal-content [data-window-scroll]');
	if (!c) return 'no dialog';
	const w = document.createTreeWalker(c, NodeFilter.SHOW_TEXT, { acceptNode: (n) => n.textContent.trim() && n.parentElement.offsetParent ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP });
	const n = w.nextNode();
	if (!n) return 'no text';
	const at = n.textContent.search(/\S/), r = document.createRange();
	r.setStart(n, at);
	r.setEnd(n, at + 1);
	const box = r.getBoundingClientRect(), st = getComputedStyle(n.parentElement), ctx = document.createElement('canvas').getContext('2d');
	ctx.font = st.font;
	const m = ctx.measureText(n.textContent[at]), x0 = box.left - Math.max(0, m.actualBoundingBoxLeft);
	const y0 = box.top + (box.height - m.fontBoundingBoxAscent - m.fontBoundingBoxDescent) / 2 + m.fontBoundingBoxAscent - m.actualBoundingBoxAscent;
	const said = n.textContent.trim().slice(0, 20) + ': its ink at ' + x0.toFixed(1) + ',' + y0.toFixed(1);
	for (let x = n.parentElement; x && x !== document.body; x = x.parentElement) {
		const cs = getComputedStyle(x);
		if (cs.overflowX === 'visible' && cs.clipPath === 'none') continue;
		const o = x.getBoundingClientRect(), left = o.left + x.clientLeft, top = o.top + x.clientTop, rad = parseFloat(cs.borderTopLeftRadius) || 0;
		if (x0 < left - 0.25) return said + ' left of ' + x.className + ' at ' + left.toFixed(1);
		// A rounded corner clips what stands in it outside its arc.
		const cx = o.left + rad, cy = o.top + rad;
		if (rad > 0 && x0 < cx && y0 < cy && Math.hypot(cx - x0, cy - y0) > rad + 0.25) return said + ' outside the rounded corner of ' + x.className;
	}
	return 'ok';
})()`

// TestRealBrowserDialogsCutNoFirstGlyph (SCR-017): the first letter of deck's own dialogs stands whole inside what clips it.
func TestRealBrowserDialogsCutNoFirstGlyph(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	for _, at := range []string{"tab=Models&dialog=account", "tab=Models&dialog=assign", "tab=Devices&dialog=pair"} {
		b.Open(e, "#/deck/settings?"+at)
		b.until(at+" open", `document.querySelector('.mantine-Modal-content [data-window-scroll]')?.innerText.trim()`)
		b.shot("first-glyph-" + strings.ReplaceAll(at, "&", "-"))
		if got := b.eval(firstGlyph); got != "ok" {
			t.Errorf("%s: %s", at, got)
		}
	}
}
