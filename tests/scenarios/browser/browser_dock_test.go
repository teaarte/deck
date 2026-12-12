package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// dockMeets is "true" once the dock's box meets the box of the element of sel.
func dockMeets(sel string) string {
	return `(() => { const d = document.querySelector('[data-dock]')?.getBoundingClientRect(), o = document.querySelector('` + sel + `')?.getBoundingClientRect();
		return String(!!d && !!o && d.left < o.right && o.left < d.right && d.top < o.bottom && o.top < d.bottom) })()`
}

// dockGone is true while the dock takes no room on the page.
const dockGone = `!document.querySelector('[data-dock]')?.getClientRects().length`

// TestRealBrowserTheDock: the dock at the foot holds the desktop, a pinned module, the modules that run, wait or are
// open, folded into "+N" past what fits, Deki and the gear, beside the chat and on a phone: DECK_REAL_BROWSER=1, -run this test.
func TestRealBrowserTheDock(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	var mu sync.Mutex
	gate := make(chan struct{})
	t.Cleanup(func() { mu.Lock(); close(gate); mu.Unlock() })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "score" {
			mu.Lock()
			g := gate
			mu.Unlock()
			select {
			case <-g:
			case <-ctx.Done():
			}
		}
		return harness.WebNotesAgent()(ctx, c)
	}))
	release := func() { mu.Lock(); close(gate); gate = make(chan struct{}); mu.Unlock() }
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("alpha", harness.PlainManifest)
	e.Project("films", harness.PlainManifest)
	for _, name := range []string{"m1", "m2", "m3", "m4", "m5", "m6", "web"} {
		e.Project(name, harness.WebNotes)
	}
	e.Project("zz", harness.ScriptManifest("main", "", ""))
	e.SaveScript("zz", "scripts/main.py", harness.DeckCallScript)
	e.Must("deck.dock_pin", map[string]any{"project": "alpha", "pinned": true}, nil)
	ask := func() {
		e.ScriptCall("zz", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	}
	deki := `document.querySelector('[data-dock-deki] [data-pose]:not([data-leaving])')`

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("the desktop and its dock: the desktop marked, the pinned module before the divider, Deki and the gear", `document.querySelector('[data-apps]')
		&& document.querySelector('[data-dock] [data-dock-home][aria-current=page]') && document.querySelector('[data-dock] [data-dock-deki]') && document.querySelector('[data-dock] [data-dock-gear]')
		&& document.querySelector('[data-dock-pinned="alpha"] + [data-dock-line]')`)
	if got := b.eval(`[document.querySelectorAll('[data-dock]').length, !document.querySelector('[data-dock-active]'), !document.querySelector('nav:not([data-dock]) a[href="#/deck/cockpit"]')].join(' ')`); got != "1 true true" {
		t.Fatalf("one dock, nothing active on a quiet deck, and no other bar of tabs: %s", got)
	}

	work := e.Start("web", "score", map[string]any{"title": "x"})
	b.until("the module with a work running shows with a dot", `document.querySelector('[data-dock-active="web"] [data-running]')`)
	ask()
	b.until("the module that waits shows a badge of 1, Deki waiting", `document.querySelector('[data-dock-active="zz"] [data-asks]')?.innerText === '1' && `+deki+`?.dataset.pose === 'waiting'`)
	b.shot("dock-desktop")
	release()
	e.WaitState(work, "done")
	for _, a := range e.Asks() {
		e.Answer(a.ID, "deny")
	}
	b.until("both leave once done", `!document.querySelector('[data-dock-active="web"]') && !document.querySelector('[data-dock-active="zz"]')`)

	b.eval(`(document.querySelector('[data-app=films]').click(), '')`)
	b.until("the module the owner opened shows while the owner is in it", `location.hash.startsWith('#/p/films/') && document.querySelector('[data-dock-active="films"][aria-current=page]')`)
	b.eval(`(document.querySelector('[data-dock-home]').click(), '')`)
	b.until("it leaves once the owner is back on the desktop", `document.querySelector('[data-apps]') && !document.querySelector('[data-dock-active="films"]') && document.querySelector('[data-dock-home][aria-current=page]')`)
	b.gear()
	b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="settings"]').click(), '')`)
	b.until("the gear's menu opens deck's screens", `location.hash.startsWith('#/deck/settings') && document.querySelector('[data-dock-gear][aria-current=page]')`)

	for _, name := range []string{"m1", "m2", "m3", "m4", "m5", "m6"} {
		e.Start(name, "score", map[string]any{"title": "x"})
	}
	ask()
	b.until("seven modules active", `document.querySelectorAll('[data-dock-active]').length === 7`)
	b.eval(`(localStorage.setItem('deck-chat-width', '900'), localStorage.setItem('deck-chat-full', 'false'), '')`)
	b.open(b.base + "/?wide=1#/")
	b.until("the desktop with seven active", `document.querySelector('[data-apps]') && document.querySelectorAll('[data-dock-active]').length === 7`)
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("Deki opens a wide chat and the modules past what fits fold into +N", `document.querySelector('[data-chat-panel] [data-chat-input]') && document.querySelector('[data-chat-panel]').getBoundingClientRect().width > 800
		&& document.querySelectorAll('[data-dock-active]').length + Number(document.querySelector('[data-dock-more]')?.dataset.dockMore ?? 0) === 7 && document.querySelector('[data-dock-more]')`)
	if got := b.eval(`(() => { const d = document.querySelector('[data-dock]'), m = document.querySelector('[data-main]').getBoundingClientRect(), r = d.getBoundingClientRect();
		return [d.scrollWidth <= d.clientWidth, r.left >= m.left - 1 && r.right <= m.right + 1, !!document.querySelector('[data-dock-deki]') && !!document.querySelector('[data-dock-gear]') && !!document.querySelector('[data-dock-home]')].join(' ') })()`); got != "true true true" {
		t.Fatalf("the dock never scrolls, stays in the screen's column and keeps the desktop, Deki and the gear: %s", got)
	}
	if got := b.eval(dockMeets("[data-chat-panel]")) + " " + b.eval(dockMeets("[data-composer]")); got != "false false" {
		t.Fatalf("the dock covers neither the chat nor its composer: %s", got)
	}
	b.eval(`(document.querySelector('[data-dock-more]').click(), '')`)
	b.until("+N lists the folded modules, the waiting one first", `document.querySelector('[data-dock-more-menu] [data-dock-folded]')?.dataset.dockFolded === 'zz'
		&& document.querySelectorAll('[data-dock-more-menu] [data-dock-folded]').length === Number(document.querySelector('[data-dock-more]').dataset.dockMore)`)
	b.shot("dock-chat")
	b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), document.body.click(), '')`)
	b.eval(`(document.querySelector('[data-chat-full]').click(), '')`)
	b.until("no dock while the chat is at full width", `document.querySelector('[data-chat-panel]') && `+dockGone)
	b.eval(`(document.querySelector('[data-chat-full]').click(), '')`)
	b.until("the dock back beside the chat", `!(`+dockGone+`)`)
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)

	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), mascot: false })), '')`)
	b.open(b.base + "/?still=1#/")
	b.until("Deki's icon without the mascot once its switch is off", `document.querySelector('[data-dock-deki] svg') && !document.querySelector('[data-dock] [data-deki]')`)
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look')), mascot: true })), '')`)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/?phone=1#/")
	b.until("a phone's dock as the computer's", `document.querySelector('[data-dock][data-phone]') && document.querySelector('[data-dock-home]') && document.querySelector('[data-dock-pinned="alpha"]')
		&& document.querySelector('[data-dock-more]') && document.querySelector('[data-dock-deki]') && document.querySelector('[data-dock-gear]')
		&& document.querySelectorAll('[data-dock-active]').length + Number(document.querySelector('[data-dock-more]').dataset.dockMore) === 7`)
	if got := b.eval(`(() => { const d = document.querySelector('[data-dock]'), r = d.getBoundingClientRect();
		return [!document.querySelector('nav:not([data-dock]):not([data-places]) a'), document.documentElement.scrollWidth <= innerWidth + 1, d.scrollWidth <= d.clientWidth, r.left >= 0 && r.right <= innerWidth && r.bottom <= innerHeight].join(' ') })()`); got != "true true true true" {
		t.Fatalf("no tabs on a phone, and its dock fits with no scroll: %s", got)
	}
	b.shot("dock-phone")
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("the chat's sheet", `document.querySelector('[data-chat-phone] [data-chat-input]')`)
	b.eval(`(document.querySelector('[data-chat-phone] [data-chat-input]').focus(), '')`)
	b.until("no dock while the composer has the focus", fmt.Sprintf(`document.activeElement === document.querySelector('[data-chat-phone] [data-chat-input]') && %s`, dockGone))
	b.shot("dock-phone-chat")
}

// TestRealBrowserTheDockStaysStill: the dock keeps its height, its icons' boxes and its centre between the desktop and
// modules, drawn once as the module's icon widens in, a cut with the motion off (SCR-039).
func TestRealBrowserTheDockStaysStill(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tall", harness.TasksManifest)
	e.Project("short", harness.TasksManifest)
	e.Project("boxed", harness.TasksManifest)
	for _, n := range []string{"glass", "pixel", "neon", "paper", "default"} {
		e.Example(n)
	}
	recs := []map[string]any{}
	for i := range 40 {
		recs = append(recs, map[string]any{"title": fmt.Sprintf("Task %d", i)})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "tall", "collection": "tasks", "records": harness.Jsonl(recs...)}, nil)
	// box is the dock's width, left edge and centre, then whether the screen scrolls.
	box := `(() => { const d = document.querySelector('[data-dock]').getBoundingClientRect(), m = document.querySelector('[data-main]');
		return [Math.round(d.width), Math.round(d.left), Math.round(d.left + d.width / 2), m.scrollHeight > m.clientHeight || document.documentElement.scrollHeight > innerHeight].join(' ') })()`
	// fixed is the dock's height and top and the boxes of the desktop's icon, Deki, the gear and the last divider.
	fixed := `(() => { const d = document.querySelector('[data-dock]'), r = (el) => { const x = el.getBoundingClientRect(); return [x.width, x.height, x.top - d.getBoundingClientRect().top].map((v) => v.toFixed(2)).join('x') };
		return ['dock ' + d.getBoundingClientRect().height.toFixed(2) + '@' + d.getBoundingClientRect().top.toFixed(2), 'home ' + r(d.querySelector('[data-dock-home]')),
			'deki ' + r(d.querySelector('[data-dock-deki]')), 'gear ' + r(d.querySelector('[data-dock-gear]')),
			'line ' + [...d.querySelectorAll('[data-dock-line]')].map((l) => { const x = l.getBoundingClientRect(); return [x.width, x.height, x.top - d.getBoundingClientRect().top].map((v) => v.toFixed(2)).join('x') }).at(-1)].join(' ') })()`
	settled := `!document.querySelector('[data-dock-leaving]') && document.querySelector('[data-dock]').getAnimations({ subtree: true }).length === 0`
	b := Open(t)
	// sample presses a card of the desktop and gives the dock's width, centre and widening icons of each frame for 1.5 s.
	sample := func(card string) string {
		b.eval(`(() => { window.samples = []; const t0 = performance.now();
			const snap = () => { const r = document.querySelector('[data-dock]').getBoundingClientRect(); samples.push([r.width, r.left + r.width / 2, document.querySelector('[data-dock]').getAnimations({ subtree: true }).filter((a) => a.effect?.target?.matches('[data-dock-grow], [data-dock] > span[aria-hidden]')).length]); };
			const tick = () => { snap(); if (performance.now() - t0 < 1500) requestAnimationFrame(tick); else window.sampled = true; };
			window.sampled = false; snap(); requestAnimationFrame(tick); document.querySelector('[data-app="` + card + `"]').click(); return '' })()`)
		b.until("the frames of the dock sampled", `window.sampled === true`)
		return b.eval(`JSON.stringify(samples)`)
	}
	// smooth counts the frames whose width lies between the two ends and those with the dock animating, and how far
	// the centre moved.
	smooth := func(raw string) (between, moving int, drift float64, from, to float64) {
		var ss [][3]float64
		if err := json.Unmarshal([]byte(raw), &ss); err != nil || len(ss) < 2 {
			t.Fatalf("samples of the dock: %v %s", err, raw)
		}
		from, to = ss[0][0], ss[len(ss)-1][0]
		for _, x := range ss {
			if x[0] > from+1 && x[0] < to-1 {
				between++
			}
			if x[2] > 0 {
				moving++
			}
			drift = max(drift, math.Abs(x[1]-ss[0][1]))
		}
		return between, moving, drift, from, to
	}
	// pictures paints the dock magenta, presses what press finds and takes pictures of the dock's place as the screens
	// change at a tenth of their speed; it counts the most animations of the change running between pictures.
	pictures := func(press string) ([]string, int) {
		dir := t.TempDir()
		res := b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
			await page.evaluate(() => document.getElementById('dock-marked') || document.head.insertAdjacentHTML('beforeend',
				'<style id="dock-marked">[data-dock] { background: rgb(255, 0, 255) !important; }</style>'));
			const d = await page.locator('[data-dock]').boundingBox(), cx = d.x + d.width / 2, half = Math.min(200, cx, page.viewportSize().width - cx);
			const clip = { x: cx - half, y: d.y - 12, width: half * 2, height: d.height + 24 };
			const cdp = await page.context().newCDPSession(page);
			await cdp.send('Animation.enable');
			await cdp.send('Animation.setPlaybackRate', { playbackRate: 0.1 });
			// The pictures start once the change's transition is ready, so a slow first frame does not outrun them.
			const started = await page.evaluate(() => new Promise((done) => {
				const d = document, own = d.startViewTransition.bind(d);
				d.startViewTransition = (f) => { d.startViewTransition = own; const v = own(f); v.ready.then(() => done('ready'), (e) => done(String(e))); return v; };
				setTimeout(() => { d.startViewTransition = own; done('no transition in 10 s'); }, 10000);
				d.querySelector('` + press + `').click();
			}));
			let changing = 0;
			for (let i = 0; i < 8; i++) {
				await page.screenshot({ path: '` + dir + `/' + i + '.png', clip, animations: 'allow' });
				changing = Math.max(changing, await page.evaluate(() => document.getAnimations().filter((a) => a.effect?.pseudoElement?.startsWith('::view-transition')).length));
			}
			await cdp.send('Animation.setPlaybackRate', { playbackRate: 1 });
			return 'changing=' + changing + ' started=' + started; }`})
		var out []string
		for i := range 8 {
			out = append(out, fmt.Sprintf("%s/%d.png", dir, i))
		}
		changing := 0
		if at := strings.Index(res, "changing="); at >= 0 {
			fmt.Sscan(res[at+len("changing="):], &changing)
		}
		if at := strings.Index(res, "started="); changing == 0 && at >= 0 {
			t.Logf("pressing %s, the transition: %s", press, strings.TrimSpace(strings.SplitN(res[at+len("started="):], "\n", 2)[0]))
		}
		return out, changing
	}
	// whole checks one opaque dock 56 px high about its centre and at its top in every picture of a change that ran.
	whole := func(what string, pics []string, changing int) {
		t.Helper()
		if changing == 0 {
			t.Fatalf("%s: the screens change with a transition", what)
		}
		var said []string
		for i, pic := range pics {
			w, h, cx, top, fill, ok := drawnDock(t, pic)
			said = append(said, fmt.Sprintf("%.0fx%.0f@%+.1f top %+.0f %.2f", w, h, cx, top, fill))
			if !ok || math.Abs(h-56) > 1 || math.Abs(cx) > 1.5 || math.Abs(top) > 1 || w < 150 || fill < 0.6 {
				t.Fatalf("%s, picture %d: the dock drawn whole and opaque, 56 px high about its centre at its top; pictures %s", what, i, strings.Join(said, "; "))
			}
		}
		t.Logf("%s, %d animations of the change: the dock in each picture %s", what, changing, strings.Join(said, "; "))
	}
	for _, size := range [][2]int{{1440, 900}, {390, 844}} {
		b.call("browser_resize", map[string]any{"width": size[0], "height": size[1]})
		b.Open(e, "#/")
		b.until("the desktop", `document.querySelector('[data-apps]') && document.querySelector('[data-cell="tall"]') && document.querySelector('[data-dock]') && `+settled)
		desk := b.eval(box)
		deskFixed := b.eval(fixed)
		between, moving, drift, from, to := smooth(sample("tall"))
		t.Logf("%dx%d entering a module: the dock from %.0f to %.0f wide, %d frames between, %d animating, its centre within %.2f px", size[0], size[1], from, to, between, moving, drift)
		if between < 1 && moving < 1 || to-from < 40 || drift > 1 {
			t.Fatalf("%dx%d the dock widens smoothly about its centre as the module's icon comes: %d frames between %.0f and %.0f, %d animating, centre moved %.2f px", size[0], size[1], between, from, to, moving, drift)
		}
		b.until("the tall screen", `document.querySelectorAll('[data-block] tbody tr').length >= 20 && document.querySelector('[data-dock-active="tall"]') && `+settled)
		tall := b.eval(box)
		// WebKit keeps moving a sticky layer of a scroller by the scroll even while a view transition holds it.
		if got := b.eval(`(() => { const d = document.querySelector('[data-dock]'), m = document.querySelector('[data-main]'), top = d.getBoundingClientRect().top;
			m.scrollTop = m.scrollHeight; const after = d.getBoundingClientRect().top; m.scrollTop = 0;
			return [!d.closest('[data-main]'), getComputedStyle(d).position !== 'sticky', Math.abs(after - top) < 0.5].join(' ') })()`); got != "true true true" {
			t.Fatalf("%dx%d the dock stands outside the screen's scroller and holds its place as the screen scrolls: %s", size[0], size[1], got)
		}
		if got := b.eval(fixed); got != deskFixed {
			t.Fatalf("%dx%d the dock's height and the boxes of its desktop icon, Deki and gear are the same on the desktop and a module's screen:\n%s\n%s", size[0], size[1], deskFixed, got)
		}
		b.eval(`(document.querySelector('[data-dock-home]').click(), '')`)
		b.until("the desktop again, the module's icon gone", `document.querySelector('[data-cell="short"]') && !document.querySelector('[data-dock-active]') && `+settled)
		if again := b.eval(box); again != desk {
			t.Fatalf("%dx%d the desktop's dock as before: %s, then %s", size[0], size[1], desk, again)
		}
		// The screens' change draws one opaque dock, of its own height and centre, in every picture, as a card grows.
		pics, changing := pictures(`[data-app="short"]`)
		whole(fmt.Sprintf("%dx%d a card growing into its module", size[0], size[1]), pics, changing)
		b.until("the short screen", `location.hash.startsWith('#/p/short/') && document.querySelector('[data-block]') && document.querySelector('[data-dock-active="short"]') && `+settled)
		short := b.eval(box)
		b.shot(fmt.Sprintf("still-short-%d", size[0]))
		pics, changing = pictures(`[data-dock-home]`)
		whole(fmt.Sprintf("%dx%d a module shrinking into its card", size[0], size[1]), pics, changing)
		b.until("the desktop after the module", `document.querySelector('[data-apps]') && !document.querySelector('[data-dock-active]') && `+settled)
		b.open(b.base + "/#/p/tall/tasks")
		b.until("the tall screen by its address", `document.querySelectorAll('[data-block] tbody tr').length >= 20 && document.querySelector('[data-dock-active="tall"]') && `+settled)
		other := b.eval(box)
		t.Logf("%dx%d dock width, left, centre, scrolls: desktop %s; tall %s; short %s; %s", size[0], size[1], desk, tall, short, deskFixed)
		if !strings.HasSuffix(tall, " true") || !strings.HasSuffix(short, " false") {
			t.Fatalf("%dx%d one screen scrolls, the other does not: tall %s, short %s", size[0], size[1], tall, short)
		}
		if cut(tall) != cut(short) || cut(tall) != cut(other) {
			t.Fatalf("%dx%d the dock keeps its width and left edge between modules' screens: tall %s, short %s, tall again %s", size[0], size[1], tall, short, other)
		}
		var dc, mc float64
		fmt.Sscan(strings.Fields(desk)[2], &dc)
		fmt.Sscan(strings.Fields(tall)[2], &mc)
		if math.Abs(dc-mc) > 1 {
			t.Fatalf("%dx%d the dock keeps its centre between the desktop and a module: %s, %s", size[0], size[1], desk, tall)
		}

		// A module opened from a folder has no card to grow: the dock stays drawn all the same.
		b.eval(`(document.querySelector('[data-dock-home]').click(), '')`)
		b.until("the desktop for the folder", `document.querySelector('[data-cols]') && document.querySelector('[data-cell="short"]') && `+settled)
		place(b, colsOf(b), harness.DeskCard{ID: "tall", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "short", X: 1, Y: 0, W: 1, H: 1},
			harness.DeskCard{ID: "folder:Box", X: 0, Y: 1, W: 1, H: 1}, harness.DeskCard{ID: "boxed", In: "Box"})
		b.open(b.base + fmt.Sprintf("/?folder=%d#/", size[0]))
		b.until("the folder on the desktop", `document.querySelector('[data-folder-opens="Box"]') && !document.querySelector('[data-cell="boxed"]') && `+settled)
		b.eval(`(document.querySelector('[data-folder-opens="Box"]').click(), '')`)
		b.until("the folder open", `document.querySelector('[data-folder-open="Box"] [data-folder-item="boxed"]')`)
		pics, changing = pictures(`[data-folder-open="Box"] [data-folder-item="boxed"]`)
		whole(fmt.Sprintf("%dx%d a module opened from a folder", size[0], size[1]), pics, changing)
		b.until("the module of the folder", `location.hash.startsWith('#/p/boxed/') && document.querySelector('[data-dock-active="boxed"]') && `+settled)
		pics, changing = pictures(`[data-dock-home]`)
		whole(fmt.Sprintf("%dx%d a module of a folder back to the desktop", size[0], size[1]), pics, changing)
		b.until("the desktop after the folder's module", `document.querySelector('[data-apps]') && !document.querySelector('[data-dock-active]') && `+settled)
	}

	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	for _, theme := range []string{"glass", "pixel", "neon", "paper", "default", "juce"} {
		b.look("theme", theme)
		b.open(b.base + "/?t=" + theme + "#/")
		b.until("the desktop in "+theme, `document.querySelector('[data-cell="short"]') && `+settled)
		desk := b.eval(fixed)
		b.open(b.base + "/?t=" + theme + "#/p/short/tasks")
		b.until("the module in "+theme, `document.querySelector('[data-dock-active="short"]') && document.querySelector('[data-block]') && `+settled)
		if mod := b.eval(fixed); mod != desk {
			t.Fatalf("in %s the dock's height and icons' boxes are the same on the desktop and a module's screen:\n%s\n%s", theme, desk, mod)
		}
	}
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), motion: false })), '')`)
	b.open(b.base + "/?still=1#/")
	b.until("the desktop with the motion off", `document.documentElement.dataset.deckMotion === 'off' && document.querySelector('[data-cell="tall"]') && `+settled)
	if between, moving, _, from, to := smooth(sample("tall")); between != 0 || moving != 0 || to-from < 40 {
		t.Fatalf("with the motion off the module's icon comes in a cut: %d frames between %.0f and %.0f, %d animating", between, from, to, moving)
	}
}

// cut is the dock's width and left edge of a box.
func cut(box string) string { return strings.Join(strings.Fields(box)[:2], " ") }

// drawnDock is the box of the magenta body of the dock in a picture: its width, height, centre from the picture's, top
// from the 12 px above it and how much of the box is that magenta.
func drawnDock(t *testing.T, path string) (w, h, cx, top, fill float64, ok bool) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	minX, minY, maxX, maxY, n := math.MaxInt, math.MaxInt, -1, -1, 0
	r := img.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if c.R >= 240 && c.G <= 30 && c.B >= 240 {
				n++
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
			}
		}
	}
	if maxX < 0 {
		return 0, 0, 0, 0, 0, false
	}
	w, h = float64(maxX-minX+1), float64(maxY-minY+1)
	return w, h, float64(minX+maxX)/2 - float64(r.Min.X+r.Max.X-1)/2, float64(minY - r.Min.Y - 12), float64(n) / (w * h), true
}
