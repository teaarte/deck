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

// move is what one move did, in ms after the press: startViewTransition's call, its callback, the animation's start,
// frames animating, those with no text and no skeleton, the card's widest picture, transitions started, blocks rising.
type move struct {
	At, Callback, Ready     float64
	Content                 float64
	AnimFrames, BlankFrames int
	Wide                    float64
	Reads                   map[string]int
	ScreenRead              float64 // when the module's screen read answered, 0 for none
	Draws                   map[string]float64
	LongestFrame            float64
	Transitions, Rises      int
	Duration                float64 // the longest view transition's animation seen, ms
}

// moveOf presses by act, samples every frame for ms and says what the move did; done is when its content is there.
func moveOf(t *testing.T, b *playwright, act, done string, ms int) move {
	t.Helper()
	b.eval(`(() => { const R = window.__run = { draws: { ...(window.deckDraws || {}) }, t0: performance.now(), content: 0, anim: 0, blank: 0, rise: 0, done: false };
		const tick = () => { const now = performance.now(), at = now - R.t0;
			if (!R.content && (` + done + `)) R.content = at;
			const all = document.getAnimations(), vts = all.filter((x) => x.effect?.pseudoElement?.startsWith('::view-transition')), a = vts.length > 0;
			for (const x of vts) R.dur = Math.max(R.dur ?? 0, Number(x.effect.getComputedTiming().duration) || 0);
			if (all.some((x) => x.animationName === 'deck-rise' && x.playState === 'running' && x.effect?.target?.closest?.('[data-main]'))) R.rise++;
			if (a) { R.anim++; const main = document.querySelector('[data-main]'); if ((main?.innerText.trim().length ?? 0) < 20 && !main?.querySelector('[data-pending]')) R.blank++;
				const card = getComputedStyle(document.documentElement, '::view-transition-new(module)');
				if (document.documentElement.dataset.move === 'close' && Number(card.opacity) > 0.02) R.card = Math.max(R.card ?? 0, parseFloat(card.width) || 0); }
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
		const tile = document.querySelector('[data-app-tile] > a[data-app="' + window.__tile + '"]')?.parentElement.getBoundingClientRect().width;
		return JSON.stringify({ At: vt.at ? vt.at - t0 : 0, Callback: vt.cbEnd ? vt.cbEnd - vt.cbStart : 0, Ready: vt.ready ? vt.ready - t0 : 0,
			Content: R.content, AnimFrames: R.anim, BlankFrames: R.blank, Reads: reads, ScreenRead: screen, Draws: draws, LongestFrame: longest,
			Transitions: L.vt.filter((v) => v.at >= t0 && v.at < end).length, Rises: R.rise, Duration: R.dur ?? 0,
			Wide: R.card && tile ? R.card / tile : 0 }); })()`)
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

	// An open grows the card at once, its rows streaming in; a close shows the desktop live under the module, reading
	// nothing, the card's picture never stretched over the screen. Times are the median of three.
	var opens, closes []move
	for i := range 3 {
		mod := 3 + i
		open := moveOf(t, b, fmt.Sprintf(`document.querySelector('[data-app="mod%d"]').click()`, mod), fmt.Sprintf(shown, mod), 2500)
		t.Logf("open mod%d: %+v", mod, open)
		check(open.Ready > 0, "open mod%d: the card grows by a view transition", mod)
		check(open.Draws["shell"] == 0 && open.Draws["island"] == 0, "open mod%d: the frame drawn %v times, the island %v", mod, open.Draws["shell"], open.Draws["island"])
		check(open.Draws["main"] <= 1, "open mod%d: the screen's column drawn %v times, over 1", mod, open.Draws["main"])
		check(open.BlankFrames == 0, "open mod%d: %d blank frames while the card grows", mod, open.BlankFrames)
		check(open.Content > 0 && open.Content <= open.ScreenRead+250, "open mod%d: the rows at %.0f ms, the read answered at %.0f", mod, open.Content, open.ScreenRead)
		// The screen takes the read its card began, built by the same input. spec: DQUA-018
		check(open.Reads["deck.screen_get"] == 1, "open mod%d: the screen read %d times, not once", mod, open.Reads["deck.screen_get"])
		opens = append(opens, open)
		time.Sleep(1500 * time.Millisecond)
		closed := moveOf(t, b, fmt.Sprintf(`window.__tile = 'mod%d'; document.querySelector('[data-dock-home]').click()`, mod), desk, 2500)
		t.Logf("close mod%d: %+v", mod, closed)
		check(closed.Ready > 0, "close mod%d: the screen shrinks by a view transition", mod)
		check(closed.Reads["deck.widget_get"]+closed.Reads["deck.layout_get"] == 0, "close mod%d: reads %v", mod, closed.Reads)
		check(closed.Wide > 0 && closed.Wide <= 1.5, "close mod%d: the card's picture %.2f times the card's width, over 1.5 (0: never seen)", mod, closed.Wide)
		closes = append(closes, closed)
		time.Sleep(1500 * time.Millisecond)
	}
	moves := append(slices.Clone(opens), closes...)
	at, cb := median(opens, func(m move) float64 { return m.At }), median(moves, func(m move) float64 { return m.Callback })
	ready, frames := median(closes, func(m move) float64 { return m.Ready }), median(moves, func(m move) float64 { return float64(m.AnimFrames) })
	t.Logf("medians: press to the move %.0f ms; callback %.0f ms; close ready %.0f ms; %.0f frames", at, cb, ready, frames)
	check(at <= 50, "open: %.0f ms from the press to the move, over 50", at)
	// The module's screen and its column still draw in the callback; 60 ms failed solo (76, 68 ms), so 80 stays.
	check(cb <= 80, "the update callback takes %.0f ms, over 80", cb)
	check(ready <= 500, "close: the shrink starts at %.0f ms, over 500", ready)
	// CI's runners draw fewer frames than a desk.
	check(frames >= 8, "%.0f frames in a move, under 8", frames)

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

// TestRealBrowserADialogDrawsNoShell (QUA-018): a dialog opened and closed and a tab switched change only the address's
// parameters; the frame, the screen's column and the island draw nothing, the screen alone draws. spec: DQUA-018
func TestRealBrowserADialogDrawsNoShell(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	head := `{"name": "main", "title": "Web", "params": {"title": "string"}, "blocks": [`
	e.Project("web", strings.Replace(harness.RoutedManifest, head, head+`
      {"type": "tabs", "tabs": [{"title": "Board", "blocks": [{"type": "stat", "title": "Notes", "source": {"collection": "notes"}}]},
        {"title": "Score", "blocks": [{"type": "form", "title": "Score a title", "command": "score"}]}]},`, 1))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/web/main")
	b.until("the dialog's button and the tabs", `document.querySelector('[data-dialog-open="rescore"]') && document.querySelector('[data-tab="Score"]')`)
	time.Sleep(time.Second)
	b.eval(`(window.__d = { ...(window.deckDraws || {}) }, '')`)
	b.eval(`(document.querySelector('[data-dialog-open="rescore"]').click(), '')`)
	b.until("the dialog open", `location.hash.includes('dialog=rescore') && document.querySelector('[data-dialog="rescore"] input[data-field="title"]')`)
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the dialog closed", `!location.hash.includes('dialog=') && !document.querySelector('[data-dialog="rescore"] .mantine-Modal-content')`)
	b.eval(`(document.querySelector('[data-tab="Score"]').click(), '')`)
	b.until("the second tab", `location.hash.includes('tab=Score') && document.querySelector('[data-tab="Score"][aria-selected="true"]')`)
	b.eval(`(document.querySelector('[data-tab="Board"]').click(), '')`)
	b.until("the first tab again", `!location.hash.includes('tab=') && document.querySelector('[data-tab="Board"][aria-selected="true"]')`)
	time.Sleep(500 * time.Millisecond)
	var d map[string]float64
	_ = json.Unmarshal([]byte(b.eval(`(() => { const d = {}; for (const [k, v] of Object.entries(window.deckDraws || {})) d[k] = v - (window.__d[k] || 0); return JSON.stringify(d) })()`)), &d)
	t.Logf("draws across a dialog and two tabs: %v", d)
	if d["screen"] == 0 {
		t.Fatalf("the screen drew nothing, so the draws were not counted: %v", d)
	}
	if d["shell"] != 0 || d["main"] != 0 || d["island"] != 0 {
		t.Errorf("a dialog and a tab drew the frame %v, the column %v and the island %v times", d["shell"], d["main"], d["island"])
	}
}

// TestRealBrowserEveryMoveIsOneTransition (QUA-018): a move by the dock and a step back each run one view transition on
// the motion tokens, no block rising under it, a median of 8 frames or more over three; a phone's desktop has no head.
func TestRealBrowserEveryMoveIsOneTransition(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := surfacesEnv(t)
	b.Open(e, "#/p/web/main")
	module := `location.hash.startsWith('#/p/web/main') && [...document.querySelectorAll('[data-main] [data-block]')].some((x) => x.innerText.includes('alpha'))`
	b.until("the notes of the module", module)
	time.Sleep(time.Second)
	b.eval(movesInstall)
	token := b.eval(`getComputedStyle(document.documentElement).getPropertyValue('--deck-motion-move').trim()`)
	var tokenMs float64
	if _, err := fmt.Sscanf(token, "%fms", &tokenMs); err != nil || tokenMs == 0 {
		t.Fatalf("the theme's motion-move token: %q", token)
	}
	settings := `location.hash.includes('settings') && document.querySelector('[data-dock-gear][aria-current=page]') && document.querySelector('[data-main] [data-block]')`
	steps := []struct{ what, before, act, done, kind string }{
		{"a move by the dock", `document.querySelector('[data-dock-gear]').click()`, `document.querySelector('[data-gear-item="settings"]').click()`, settings, "fade"},
		{"a step back", "", `history.back()`, module, "back"},
	}
	moves := make([][]move, len(steps))
	for range 3 {
		for i, step := range steps {
			if step.before != "" {
				b.eval(`(` + step.before + `, '')`)
				b.until("the dock's menu", `document.querySelector('[data-gear-item="settings"]')`)
			}
			b.eval(`(window.__kinds = [], window.__kindsOf = new MutationObserver(() => { const k = document.documentElement.dataset.move; if (k) window.__kinds.push(k) }),
			window.__kindsOf.observe(document.documentElement, { attributes: true, attributeFilter: ['data-move'] }), '')`)
			m := moveOf(t, b, step.act, step.done, 1500)
			kinds := b.eval(`(window.__kindsOf.disconnect(), window.__kinds.join(' '))`)
			t.Logf("%s (%s): %+v", step.what, kinds, m)
			if m.Content == 0 {
				t.Fatalf("%s: the screen did not come", step.what)
			}
			if m.Transitions != 1 || kinds != step.kind {
				t.Errorf("%s: %d view transitions of kinds %q, want one %q", step.what, m.Transitions, kinds, step.kind)
			}
			if m.Duration != tokenMs {
				t.Errorf("%s: the move lasts %.0f ms, not the theme's motion-move, %s", step.what, m.Duration, token)
			}
			if m.Rises != 0 {
				t.Errorf("%s: a block of the screen rose in %d frames under the move", step.what, m.Rises)
			}
			moves[i] = append(moves[i], m)
			time.Sleep(500 * time.Millisecond)
		}
	}
	for i, step := range steps {
		// CI's runners draw fewer frames than a desk.
		if frames := median(moves[i], func(m move) float64 { return float64(m.AnimFrames) }); frames < 8 {
			t.Errorf("%s: a median of %.0f frames of the move, under 8", step.what, frames)
		}
	}

	// On a phone the module's head names it, and the desktop shows no head at its top.
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.until("the module's name in the phone's head", `document.querySelector('[data-phone-head] [data-phone-title]')`)
	b.eval(`(location.hash = '#/deck/apps', '')`)
	b.until("the desktop on a phone", `document.querySelector('[data-apps] [data-app-tile]')`)
	if got := b.eval(`document.querySelector('[data-phone-head]')?.innerText ?? 'none'`); got != "none" {
		t.Errorf("the desktop on a phone has a head at its top: %q", got)
	}
}

// TestRealBrowserAnOpenHearsAChangeBeforeItsScreen: a change deck tells after a card's open began the screen's read
// and before the screen mounted is read once the screen is drawn. spec: QUA-018, DQUA-018
func TestRealBrowserAnOpenHearsAChangeBeforeItsScreen(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("shelf", harness.Manifest(`{"collections": [{"name": "items", "description": "An item.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}}, "required": ["name"]}}],
  "screens": [{"name": "main", "title": "Items", "blocks": [{"type": "table", "title": "Items", "source": {"collection": "items"},
    "columns": [{"label": "Name", "bind": "name"}]}]}],
  "widget": {"name": "card", "sizes": ["1x1"], "blocks": [{"type": "stat", "title": "Items", "source": {"collection": "items", "limit": 1}, "value": "1"}]}}`))
	e.Must("deck.record_upsert", map[string]any{"project": "shelf", "collection": "items", "records": `{"name": "old"}`}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/")
	b.until("the card on the desktop", `document.querySelector('[data-app="shelf"]') && document.startViewTransition`)
	// The move's update waits for the test, so the screen mounts only after the change.
	b.eval(`(() => { const go = document.startViewTransition.bind(document);
		document.startViewTransition = (f) => go(() => new Promise((done) => { window.held = () => { f(); done(); } }));
		window.pressed = performance.now(); document.querySelector('[data-app="shelf"]').click(); return '' })()`)
	b.until("the screen's read answered, its screen not mounted", `typeof window.held === 'function' && !document.querySelector('[data-module-view] [data-block]') &&
		performance.getEntriesByType('resource').some((r) => r.name.endsWith('/api/commands/deck.screen_get') && r.startTime >= window.pressed)`)
	e.Must("deck.record_upsert", map[string]any{"project": "shelf", "collection": "items", "records": `{"name": "fresh"}`}, nil)
	time.Sleep(time.Second)
	b.eval(`(window.held(), '')`)
	b.until("the screen drawn", `document.querySelectorAll('[data-module-view] [data-block] tbody tr').length >= 1`)
	rows := `[...document.querySelectorAll('[data-module-view] [data-block] tbody tr')].map((r) => r.innerText.trim()).sort().join(',')`
	got := ""
	for start := time.Now(); time.Since(start) < 5*time.Second; time.Sleep(200 * time.Millisecond) {
		if got = b.eval(rows); got == "fresh,old" {
			return
		}
	}
	t.Fatalf("the change told before the screen mounted is read once it is drawn: %q", got)
}
