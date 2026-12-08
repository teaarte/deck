package browser

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserTheSidePanelOfAScreen: on a computer the panel stands left of the blocks and a pick narrows them in
// place, kept in the address; on a phone a button in the row of the tabs opens it in a sheet that stays open.
func TestRealBrowserTheSidePanelOfAScreen(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("lab", strings.Replace(harness.SideManifest, `"screens": [`, `"menu": ["lab", "all"], "screens": [{"name": "all", "title": "All",
    "blocks": [{"type": "stat", "title": "All", "source": {"collection": "trades"}}]}, `, 1))
	e.Must("deck.record_upsert", map[string]any{"project": "lab", "collection": "trades", "records": harness.Jsonl(
		map[string]any{"title": "a", "coin": "COIN", "side": "long"}, map[string]any{"title": "b", "coin": "ETH", "side": "short"},
		map[string]any{"title": "c", "coin": "COIN", "side": "short"})}, nil)

	b := Open(t)
	rows := `[...document.querySelectorAll('[data-grid] tbody tr')].filter((x) => x.offsetParent).length`
	pick := func(value string) {
		b.eval(`(document.querySelector('[data-side-filter="coin"]').click(), '')`)
		b.until("the coins offered", `[...document.querySelectorAll('[role=option]')].some((o) => o.innerText.trim() === '`+value+`')`)
		b.eval(`([...document.querySelectorAll('[role=option]')].find((o) => o.innerText.trim() === '` + value + `').click(), '')`)
	}

	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/p/lab/lab")
	b.until("the panel beside the blocks", `(() => { const s = document.querySelector('[data-side]'), g = document.querySelector('[data-with-side] [data-grid]');
		return !!s && !!g && s.offsetParent && s.getBoundingClientRect().right <= g.getBoundingClientRect().left })()`)
	b.until("every trade", rows+` === 3`)
	b.eval(`(document.querySelector('[data-side]').dataset.mark = 'kept', '')`)
	pick("COIN")
	b.until("the pick in the address and the blocks narrowed", `location.hash.includes('coin=COIN') && `+rows+` === 2`)
	if got := b.eval(`String(document.querySelector('[data-side]')?.dataset.mark === 'kept')`); got != "true" {
		t.Fatal("a pick reads the screen again in place, the panel stays")
	}
	b.shot("side")
	b.open(b.base + "/#/p/lab/lab?coin=ETH")
	b.until("a link with a pick opens the screen narrowed", rows+` === 1 && document.querySelector('[data-side-filter="coin"]').value === 'ETH'`)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/#/p/lab/lab")
	b.until("the button of the panel in the row of the tabs", `document.querySelector('[data-side-slot] [data-side-open]') && document.querySelector('[data-side-open]').getBoundingClientRect().right <= innerWidth && !document.querySelector('[data-side]')?.offsetParent`)
	b.until("every trade", rows+` === 3`)
	b.shot("side-phone")
	b.eval(`(document.querySelector('[data-side-open]').click(), '')`)
	b.until("the sheet with the filters", `document.querySelector('[data-side-sheet] [data-side-filter="coin"]')?.offsetParent`)
	pick("ETH")
	b.until("the pick narrows the blocks behind the sheet", `location.hash.includes('coin=ETH') && [...document.querySelectorAll('[data-grid] tbody tr')].length === 1`)
	b.until("the sheet stays open and counts the pick", `document.querySelector('[data-side-sheet] [data-side-filter="coin"]')?.offsetParent && document.querySelector('[data-side-open]').innerText.includes('1')`)
	b.shot("side-phone-sheet")
	if got := b.eval(`String(document.documentElement.scrollWidth <= innerWidth + 1)`); got != "true" {
		t.Fatal("the screen with its panel fits the phone")
	}
}

// TestRealBrowserAFilterStartsOnItsDefault: a filter whose param has a default starts on it; all is a pick of its own
// that the address keeps, so a reload stays on every row.
func TestRealBrowserAFilterStartsOnItsDefault(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("lab", strings.Replace(harness.SideManifest, `"params": {"coin": "string", "side": "string"}`, `"params": {"coin": {"type": "string", "default": "COIN"}, "side": "string"}`, 1))
	e.Must("deck.record_upsert", map[string]any{"project": "lab", "collection": "trades", "records": harness.Jsonl(
		map[string]any{"title": "a", "coin": "COIN", "side": "long"}, map[string]any{"title": "b", "coin": "ETH", "side": "short"},
		map[string]any{"title": "c", "coin": "COIN", "side": "short"})}, nil)
	b := Open(t)
	rows := `[...document.querySelectorAll('[data-grid] tbody tr')].filter((x) => x.offsetParent).length`
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/p/lab/lab")
	b.until("the default picked", rows+` === 2 && document.querySelector('[data-side-filter="coin"]').value === 'COIN'`)
	b.eval(`(document.querySelector('[data-side-filter="coin"]').click(), '')`)
	b.until("all offered first", `[...document.querySelectorAll('[role=option]')][0]?.innerText.trim() === 'All'`)
	b.eval(`([...document.querySelectorAll('[role=option]')][0].click(), '')`)
	b.until("all picked, kept in the address", `/[?&]coin=(&|$)/.test(location.hash) && `+rows+` === 3 && document.querySelector('[data-side-filter="coin"]').value === 'All'`)
	b.shot("side-default-all")
	b.call("browser_navigate", map[string]any{"url": "about:blank"})
	b.open(b.base + "/#/p/lab/lab?coin=")
	b.until("a reload stays on all", rows+` === 3 && document.querySelector('[data-side-filter="coin"]').value === 'All'`)
}

// TestRealBrowserAWorkTellsItsTopic: the line deck writes into a topic when a work started from it ends shows its
// result and opens its process.
func TestRealBrowserAWorkTellsItsTopic(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	var from atomic.Int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "work" {
			return provider.Result{Text: "Counted: **3 records**."}
		}
		return harness.HandOver(ctx, c, &from)
	}))

	topic := e.Say(0, "count the records")
	e.Told(topic, "done", "")

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/deck/cockpit")
	b.until("the cockpit", `document.querySelector('[data-chat-toggle]')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	told := `document.querySelector('[data-chat-panel] [data-told="done"]')`
	b.until("the line of deck with the result", told+`?.innerText.includes('Counted: 3 records')`)
	b.shot("chat-told")
	b.eval(`(` + told + `.querySelector('button').click(), '')`)
	b.until("the process of the work", `location.hash.includes('/deck/process/')`)
}

// TestRealBrowserChatFitsItsContainer: the chat beside the screen takes the height of its panel, so its composer is in
// view on a tall window and on a short one, and a topic with many messages scrolls inside it.
func TestRealBrowserChatFitsItsContainer(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: strings.Repeat("A long line of the reply.\n\n", 30)}
	}))
	topic := e.Say(0, "tell me much")
	e.MasterSaid(topic, 1)

	b := Open(t)
	fits := `(() => { const c = document.querySelector('[data-chat-panel] [data-composer]'), p = document.querySelector('[data-chat-panel]');
		if (!c?.offsetParent) return false;
		const r = c.getBoundingClientRect(), q = p.getBoundingClientRect();
		return r.top >= 0 && r.bottom <= innerHeight && r.bottom <= q.bottom + 1 })()`
	for _, height := range []int{900, 560} {
		b.call("browser_resize", map[string]any{"width": 1280, "height": height})
		b.Open(e, "#/")
		b.until("the toggle of the chat", `document.querySelector('[data-chat-toggle], [data-chat-close]')`)
		b.eval(`(document.querySelector('[data-chat-panel]') || document.querySelector('[data-chat-toggle]').click(), '')`)
		b.until("the reply in the chat", `[...document.querySelectorAll('[data-chat-panel] [data-message="master"]')].length === 1`)
		b.until("the composer in view at the height of the window", fits)
		if got := b.eval(`String(document.querySelector('[data-chat-panel] [data-feed] .mantine-ScrollArea-viewport')?.scrollHeight > document.querySelector('[data-chat-panel] [data-feed]')?.clientHeight)`); got != "true" {
			t.Fatalf("a long topic scrolls inside the chat at height %d: %s", height, got)
		}
		b.shot("chat-fits-" + strconv.Itoa(height))
	}
}

// TestRealBrowserTheChatSlidesIn: Deki's press slides the chat in from the window's right edge, the dock narrowing with
// the column to its centre, and again slides it out before it leaves; reduced motion and the motion off cut.
func TestRealBrowserTheChatSlidesIn(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("Deki in the dock", `document.querySelector('[data-dock-deki]')`)
	b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
	b.until("the chat closed", `!document.querySelector('[data-chat-panel]') && !document.querySelector('aside[data-panel]')?.offsetParent`)

	// press clicks Deki and tells, a frame later, whether the panel moves and where its left edge stands; after the
	// slide it tells the edge, whether the panel is still drawn and the offset of the dock from its column's centre.
	press := `(async () => {
		const frame = () => new Promise((r) => requestAnimationFrame(() => r()));
		document.querySelector('[data-dock-deki]').click();
		await frame();
		const p = document.querySelector('aside[data-panel]'), moves = p?.getAnimations() ?? [];
		const at = { moving: moves.some((a) => a.playState === 'running'), drawn: !!p?.offsetParent, left: Math.round(p?.getBoundingClientRect().left ?? -1) };
		await Promise.all(moves.map((a) => a.finished.catch(() => undefined)));
		await frame(); await frame();
		const d = document.querySelector('[data-dock]').getBoundingClientRect(), m = document.querySelector('[data-main]').getBoundingClientRect();
		return JSON.stringify({ ...at, after: { drawn: !!p?.offsetParent, left: Math.round(p?.getBoundingClientRect().left ?? -1),
			dock: Math.round(Math.abs((d.left + d.right) / 2 - (m.left + m.right) / 2)), beside: d.right <= (p?.offsetParent ? p.getBoundingClientRect().left : innerWidth) }, width: innerWidth });
	})()`
	type edge struct {
		Moving, Drawn bool
		Left          int
		After         struct {
			Drawn, Beside bool
			Left, Dock    int
		}
		Width int
	}
	slide := func() edge {
		var at edge
		if err := json.Unmarshal([]byte(b.eval(press)), &at); err != nil {
			t.Fatalf("the press tells its edge: %v", err)
		}
		return at
	}

	in := slide()
	if !in.Moving || !in.Drawn || in.Left < in.Width-60 || !in.After.Drawn || in.After.Left > in.Width-300 || in.After.Dock > 2 || !in.After.Beside {
		t.Fatalf("the chat slides in from the window's right edge and the dock ends centred beside it: %+v", in)
	}
	b.shot("chat-slid-in")
	out := slide()
	t.Logf("in %+v, out %+v", in, out)
	if !out.Moving || !out.Drawn || out.Left > in.After.Left+60 || out.After.Drawn || out.After.Dock > 2 {
		t.Fatalf("the chat slides out before it leaves, the dock centred again: %+v", out)
	}

	cut := func(how string) {
		t.Helper()
		open := slide()
		if open.Moving || !open.Drawn || open.Left != open.After.Left || !open.After.Drawn {
			t.Fatalf("%s the chat comes at once: %+v", how, open)
		}
		shut := slide()
		if shut.Moving || shut.Drawn || shut.After.Drawn {
			t.Fatalf("%s the chat goes at once: %+v", how, shut)
		}
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }); }`})
	b.until("reduced motion", `matchMedia('(prefers-reduced-motion: reduce)').matches`)
	cut("with reduced motion")
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'no-preference' }); }`})
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), motion: false })), '')`)
	b.open(b.base + "/?still=1#/")
	b.until("the motion off", `document.documentElement.dataset.deckMotion === 'off' && document.querySelector('[data-dock-deki]') && !matchMedia('(prefers-reduced-motion: reduce)').matches`)
	cut("with the motion off")
}

// TestRealBrowserTheGridLaysOutOnce: while the chat slides in and out, the desktop's widgets are laid out once for the
// column's final width, never for a width between.
func TestRealBrowserTheGridLaysOutOnce(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.Project(name, harness.PlainManifest)
	}
	for _, name := range []string{"shelf", "board"} {
		e.Project(name, harness.WidgetsManifest)
		e.Must("deck.record_upsert", map[string]any{"project": name, "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a", "n": 1})}, nil)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("the cards and Deki in the dock", `document.querySelector('[data-dock-deki]') && document.querySelector('[data-cell="board"] [data-widget-view]')`)
	b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
	b.until("the chat closed", `!document.querySelector('[data-chat-panel]') && !document.querySelector('aside[data-panel]')?.offsetParent`)
	wide := colsOf(b)
	place(b, wide, harness.DeskCard{ID: "shelf", W: 2, H: 2}, harness.DeskCard{ID: "board", X: 2, W: 2, H: 1},
		harness.DeskCard{ID: "alpha", X: 4, W: 1, H: 1}, harness.DeskCard{ID: "beta", X: 2, Y: 1, W: 1, H: 1}, harness.DeskCard{ID: "gamma", X: 3, Y: 1, W: 1, H: 1})
	b.open(b.base + "/?placed=1#/")
	b.until("the cards of their sizes", `document.querySelector('[data-cell="board"] [data-widget-view]') && document.querySelector('[data-cell="shelf"]').getBoundingClientRect().height > document.querySelector('[data-cell="board"]').getBoundingClientRect().height`)

	// slide presses a button and counts, frame by frame until the slide has long ended, how often the layout the grid
	// gives its cards changes: their places and widths as the grid sets them, not as a transition draws them.
	slide := func(button string) (n struct {
		Changes, Cols int
		From, To      string
	}) {
		t.Helper()
		out := b.eval(`(async () => {
			const frame = () => new Promise((r) => requestAnimationFrame(() => r()));
			const laid = () => [...document.querySelectorAll('[data-cols] .react-grid-item')].map((c) => c.dataset.cell + ' ' + c.style.transform + ' ' + c.style.width).sort().join('|');
			const from = laid();
			let last = from, changes = 0;
			document.querySelector('` + button + `').click();
			const end = performance.now() + 2000;
			while (performance.now() < end) { await frame(); const now = laid(); if (now !== last) { changes++; last = now; } }
			return JSON.stringify({ changes, cols: Number(document.querySelector('[data-cols]').dataset.cols), from, to: last });
		})()`)
		if err := json.Unmarshal([]byte(out), &n); err != nil {
			t.Fatalf("the slide tells its layouts: %s", out)
		}
		return n
	}
	in := slide("[data-dock-deki]")
	out := slide("[data-chat-close]")
	t.Logf("columns %d, in %+v, out %+v", wide, in, out)
	if in.Cols > wide-2 || out.Cols != wide {
		t.Fatalf("the chat narrows the grid by two columns or more and gives them back: %d, in %+v, out %+v", wide, in, out)
	}
	if in.Changes != 1 || out.Changes != 1 || out.To != in.From {
		t.Fatalf("the grid lays out once as the chat slides in and once as it slides out, back as it was: in %+v, out %+v", in, out)
	}
}
