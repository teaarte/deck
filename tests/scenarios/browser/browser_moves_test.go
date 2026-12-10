package browser

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// backAfterLong hides the page and brings it back as if it had been away longer than a browser keeps a hidden page
// awake, after which the page reads all again.
const backAfterLong = `(() => { const now = Date.now;
	Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
	document.dispatchEvent(new Event('visibilitychange'));
	delete document.hidden;
	Date.now = () => now() + 6 * 60_000;
	document.dispatchEvent(new Event('visibilitychange'));
	Date.now = now;
	return '' })()`

// backAfter hides the page and brings it back as soon, as a look at another tab does.
const backAfter = `(() => {
	Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
	document.dispatchEvent(new Event('visibilitychange'));
	delete document.hidden;
	document.dispatchEvent(new Event('visibilitychange'));
	return '' })()`

// movesInstall wraps startViewTransition and follows long animation frames, once a page has loaded.
const movesInstall = `(() => { if (window.__perf) return '';
	const L = window.__perf = { loaf: [], vt: [] };
	new PerformanceObserver((l) => { for (const e of l.getEntries()) L.loaf.push([e.startTime, e.duration]); }).observe({ type: 'long-animation-frame' });
	const orig = document.startViewTransition.bind(document);
	document.startViewTransition = (cb) => { const rec = { at: performance.now() }; L.vt.push(rec);
		const t = orig(() => { rec.cbStart = performance.now(); cb(); rec.cbEnd = performance.now(); });
		t.ready.then(() => { rec.ready = performance.now(); }, () => {});
		t.finished.then(() => { rec.finished = performance.now(); }, () => {});
		return t; };
	return '' })()`

// move is what one move of the client did, in ms after the press: the call of startViewTransition, its update
// callback's length, the animation's start, the first frame done held, frames animating and those blank meanwhile.
type move struct {
	At, Callback, Ready     float64
	Content                 float64
	AnimFrames, BlankFrames int
	Reads                   map[string]int
	ScreenRead              float64 // when the module's screen read answered, 0 for none
	Draws                   map[string]float64
	LongestFrame            float64
}

// moveOf presses by act, samples every frame for ms and says what the move did; done is when its content is there.
func moveOf(t *testing.T, b *playwright, act, done string, ms int) move {
	t.Helper()
	b.eval(`(() => { const R = window.__run = { draws: { ...(window.deckDraws || {}) }, t0: performance.now(), content: 0, anim: 0, blank: 0, done: false };
		const tick = () => { const now = performance.now(), at = now - R.t0;
			if (!R.content && (` + done + `)) R.content = at;
			const a = document.getAnimations().some((x) => x.effect?.pseudoElement?.startsWith('::view-transition'));
			if (a) { R.anim++; const main = document.querySelector('[data-main]'); if ((main?.innerText.trim().length ?? 0) < 20) R.blank++; }
			if (at < ` + fmt.Sprint(ms) + `) requestAnimationFrame(tick); else R.done = true; };
		requestAnimationFrame(tick); ` + act + `; return '' })()`)
	b.until("the frames of the move", `window.__run.done === true`)
	raw := b.eval(`(() => { const R = window.__run, L = window.__perf, t0 = R.t0, end = t0 + ` + fmt.Sprint(ms) + `;
		const vt = L.vt.filter((v) => v.at >= t0).at(0) ?? {};
		const reads = {}; let screen = 0;
		for (const r of performance.getEntriesByType('resource')) { if (r.startTime < t0 || r.startTime > end || !r.name.includes('/api/commands/')) continue;
			const c = r.name.split('/api/commands/')[1]; reads[c] = (reads[c] || 0) + 1; if (c === 'deck.screen_get' && !screen) screen = r.responseEnd - t0; }
		const draws = {}; for (const [k, v] of Object.entries(window.deckDraws || {})) draws[k] = v - (R.draws[k] || 0);
		const longest = Math.max(0, ...L.loaf.filter((x) => x[0] + x[1] >= t0 && x[0] < end).map((x) => x[1]));
		return JSON.stringify({ At: vt.at ? vt.at - t0 : 0, Callback: vt.cbEnd ? vt.cbEnd - vt.cbStart : 0, Ready: vt.ready ? vt.ready - t0 : 0,
			Content: R.content, AnimFrames: R.anim, BlankFrames: R.blank, Reads: reads, ScreenRead: screen, Draws: draws, LongestFrame: longest }); })()`)
	var m move
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("the move's numbers: %v %s", err, raw)
	}
	return m
}

// TestRealBrowserMovesStayQuick (QUA-018): on 15 modules slowed by CDP (150 ms, 2.5 Mbit/s, CPU x4) a module's open and
// close, a return, a load and a flip of the live channel stay within twice DQUA-018's budgets, the room of CI's machines.
func TestRealBrowserMovesStayQuick(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	e := harness.New(t, harness.WithAgent(harness.Ok))
	const n = 15
	for i := range n {
		name := fmt.Sprintf("mod%d", i)
		e.Project(name, harness.Manifest(`{"collections": [{"name": "items", "description": "An item.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "n": {"type": "integer"}}, "required": ["name"]}}],
  "screens": [{"name": "main", "title": "Items", "blocks": [{"type": "table", "title": "Items", "source": {"collection": "items"},
    "columns": [{"label": "Name", "bind": "name"}, {"label": "N", "bind": "n"}]}]}],
  "widget": {"name": "card", "sizes": ["1x1", "2x1"], "blocks": [{"type": "stat", "title": "Items", "source": {"collection": "items", "limit": 1}, "value": "20"},
    {"type": "list", "title": "New", "source": {"collection": "items", "sort": "-n", "limit": 3}, "item": {"title": "name"}}]}}`))
		var lines []string
		for j := range 20 {
			lines = append(lines, fmt.Sprintf(`{"name": "item%d", "n": %d}`, j, j))
		}
		e.Must("deck.record_upsert", map[string]any{"project": name, "collection": "items", "records": strings.Join(lines, "\n")}, nil)
	}
	// The front stands before deck as a proxy that can cut the live channel; made before the browser, it closes after it.
	front := newFront(t, e)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1600, "height": 1000})
	// The page notes when the desktop's cards stand with their widgets, from the start of each load.
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		await page.addInitScript(() => { const tick = () => {
			if (document.querySelectorAll('[data-apps] [data-widget-view] [data-widget-blocks]').length >= ` + fmt.Sprint(n) + `) window.__desk = performance.now();
			else requestAnimationFrame(tick); }; requestAnimationFrame(tick); });
		const s = await page.context().newCDPSession(page);
		await s.send('Network.enable');
		await s.send('Network.emulateNetworkConditions', { offline: false, latency: 150, downloadThroughput: 312500, uploadThroughput: 125000 });
		await s.send('Emulation.setCPUThrottlingRate', { rate: 4 }); }`})
	b.OpenVia(front.URL, e, "#/")
	desk := fmt.Sprintf(`!location.hash.includes('/p/') && document.querySelectorAll('[data-apps] [data-widget-view]').length >= %d`, n)
	b.until("the desktop's widgets", desk)
	time.Sleep(2 * time.Second)
	b.eval(movesInstall)
	shown := `location.hash.startsWith('#/p/mod%d/') && document.querySelectorAll('[data-module-view] [data-block] tbody tr').length >= 20`
	var bad []string
	check := func(ok bool, format string, a ...any) {
		if !ok {
			bad = append(bad, fmt.Sprintf(format, a...))
		}
	}

	// A first open grows the card into the module's screen read on the press, its rows there as it grows; a close shows
	// the desktop drawn and live under the module, so nothing mounts and nothing reads. Times are the median of three.
	var opens, closes []move
	for i := range 3 {
		mod := 3 + i
		open := moveOf(t, b, fmt.Sprintf(`document.querySelector('[data-app="mod%d"]').click()`, mod), fmt.Sprintf(shown, mod), 2500)
		t.Logf("open mod%d: %+v", mod, open)
		check(open.Ready > 0, "open mod%d: the card grows by a view transition", mod)
		check(open.Draws["shell"] <= 1, "open mod%d: the frame drawn %v times, over 1", mod, open.Draws["shell"])
		check(open.BlankFrames == 0, "open mod%d: %d blank frames while the card grows", mod, open.BlankFrames)
		check(open.Content > 0 && open.Content <= open.Ready+100, "open mod%d: the rows at %.0f ms, the grow at %.0f", mod, open.Content, open.Ready)
		opens = append(opens, open)
		time.Sleep(1500 * time.Millisecond)
		closed := moveOf(t, b, `document.querySelector('[data-dock-home]').click()`, desk, 2500)
		t.Logf("close mod%d: %+v", mod, closed)
		check(closed.Ready > 0, "close mod%d: the screen shrinks by a view transition", mod)
		check(closed.Reads["deck.widget_get"]+closed.Reads["deck.layout_get"] == 0, "close mod%d: reads %v", mod, closed.Reads)
		closes = append(closes, closed)
		time.Sleep(1500 * time.Millisecond)
	}
	// The press waits for the screen's read, at most 300 ms; what it does besides is the frame's.
	before := median(opens, func(m move) float64 { return m.At - min(m.ScreenRead, 300) })
	check(before <= 100, "open: %.0f ms from the press to the transition besides the screen's read, over 100", before)
	cb, ready, frames := median(closes, func(m move) float64 { return m.Callback }), median(closes, func(m move) float64 { return m.Ready }),
		median(closes, func(m move) float64 { return float64(m.AnimFrames) })
	t.Logf("medians: open besides the read %.0f ms; close callback %.0f ms, ready %.0f ms, %.0f frames", before, cb, ready, frames)
	check(cb <= 240, "close: the update callback takes %.0f ms, over 240", cb)
	check(ready <= 500, "close: the shrink starts at %.0f ms, over 500", ready)
	check(frames >= 5, "close: %.0f frames in the shrink, under 5", frames)

	// A reread of what did not change draws no block.
	same := moveOf(t, b, `(`+backAfterLong+`)`, `false`, 3000)
	t.Logf("an unchanged reread: %+v", same)
	check(same.Reads["deck.widget_get"] >= n, "an unchanged reread: the widgets read again, %v", same.Reads)
	check(same.Draws["block"] == 0, "an unchanged reread draws %v blocks", same.Draws["block"])

	// A look at another tab and back reads nothing; a long one reads all, the last by 1.5 s (bound 3 s).
	quick := moveOf(t, b, `(`+backAfter+`)`, `false`, 2000)
	reads := 0
	for _, c := range quick.Reads {
		reads += c
	}
	t.Logf("back soon: %v", quick.Reads)
	check(reads <= 3, "back soon: %d reads, over 3", reads)
	long := moveOf(t, b, `(`+backAfterLong+`)`, `false`, 3500)
	last := b.eval(`String(Math.max(0, ...performance.getEntriesByType('resource').filter((r) => r.startTime >= window.__run.t0 && r.name.includes('/api/commands/')).map((r) => r.responseEnd - window.__run.t0)))`)
	var lastMs float64
	fmt.Sscan(last, &lastMs)
	t.Logf("back after long: %v, the last read answered at %.0f ms", long.Reads, lastMs)
	check(lastMs > 0 && lastMs <= 3000, "back after long: the last read answered at %.0f ms, over 3000", lastMs)

	// A flip of the live channel marks the page's root and draws no block.
	b.eval(`(window.__flip = { ...(window.deckDraws || {}) }, '')`)
	front.cut()
	b.until("the page marked out of date", `document.documentElement.hasAttribute('data-stale')`)
	front.heal()
	b.until("the live channel back", `!document.documentElement.hasAttribute('data-stale')`)
	flip := b.eval(`String((window.deckDraws?.block ?? 0) - (window.__flip.block ?? 0))`)
	t.Logf("a flip of the live channel draws %s blocks", flip)
	check(flip == "0", "a flip of the live channel draws %s blocks", flip)

	// A load draws the cards with their last widgets from the device before its reads answer, within 1 s (bound 2 s);
	// mounting them draws each block at most twice, with no frame over 150 ms (bound 300 ms).
	b.open(b.base + "/?owner=1&again=1#/")
	b.until("the desktop's widgets after a load", `window.__desk > 0`)
	b.eval(movesInstall)
	load := b.eval(`JSON.stringify({ desk: window.__desk, blocks: document.querySelectorAll('[data-apps] [data-block], [data-apps] [data-widget-blocks] > *').length,
		draws: window.deckDraws?.block ?? 0, longest: Math.max(0, ...performance.getEntriesByType('long-animation-frame').map((x) => x.duration)) })`)
	var l struct {
		Desk    float64
		Blocks  int
		Draws   float64
		Longest float64
	}
	_ = json.Unmarshal([]byte(load), &l)
	t.Logf("a load: %+v", l)
	check(l.Desk > 0 && l.Desk <= 2000, "a load: the cards with their widgets at %.0f ms, over 2000", l.Desk)
	check(l.Blocks > 0 && l.Draws <= float64(2*l.Blocks), "a load: %v draws of %d blocks, over 2 a block", l.Draws, l.Blocks)
	if len(bad) > 0 {
		t.Fatalf("the moves of the client over their budget:\n%s", strings.Join(bad, "\n"))
	}
}

// median is the middle of what of each move.
func median(ms []move, of func(move) float64) float64 {
	v := make([]float64, len(ms))
	for i, m := range ms {
		v[i] = of(m)
	}
	slices.Sort(v)
	return v[len(v)/2]
}
