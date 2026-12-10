package browser

import (
	"fmt"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserACardResizesFromAnySide: while the owner places the cards, a card grows by its left and its bottom
// edge as a window does, the cursor over an edge says it, and no mark is drawn over the card (SCR-026).
func TestRealBrowserACardResizesFromAnySide(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "beta"} {
		e.Project(name, harness.PlainManifest)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "")
	b.until("the cards in cells", `document.querySelector('[data-cell="alpha"]') && document.querySelector('[data-cell="beta"]')`)
	cols := colsOf(b)
	place(b, cols, harness.DeskCard{ID: "alpha", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "beta", X: 2, Y: 0, W: 1, H: 1})
	b.open(b.base + "/?placed=1")
	b.until("beta in its third cell", `(() => { const a = document.querySelector('[data-cell="alpha"]')?.getBoundingClientRect(), c = document.querySelector('[data-cell="beta"]')?.getBoundingClientRect();
		return a && c && c.left > a.right + a.width / 2 })()`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.locator('[data-cell="alpha"]').boundingBox();
		await page.mouse.move(r.x + r.width / 2, r.y + r.height / 2); await page.mouse.down(); await page.waitForTimeout(800); await page.mouse.up(); }`})
	b.until("the placing open by a long press", `document.querySelector('[data-apps][data-placing]') && document.querySelectorAll('[data-cell="beta"] > .react-resizable-handle').length === 8`)
	b.until("no handle draws a mark", `[...document.querySelectorAll('.react-resizable-handle')].every((h) =>
		getComputedStyle(h).backgroundImage === 'none' && ['none', 'normal'].includes(getComputedStyle(h, '::after').content))`)
	b.until("the cursor over an edge is a resize cursor", `(() => { const r = document.querySelector('[data-cell="beta"]').getBoundingClientRect();
		const at = (x, y) => getComputedStyle(document.elementFromPoint(x, y)).cursor;
		return at(r.left + 1, r.top + r.height / 2) === 'ew-resize' && at(r.left + r.width / 2, r.bottom - 1) === 'ns-resize' && at(r.right - 1, r.bottom - 1) === 'se-resize' })()`)
	b.shot("desk-resize-edges")
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.locator('[data-cell="beta"]').boundingBox();
		await page.mouse.move(r.x + 1, r.y + r.height / 2); await page.mouse.down();
		await page.mouse.move(r.x - r.width * 1.1, r.y + r.height / 2, { steps: 10 }); await page.mouse.up(); }`})
	e.Until("the card grown by its left edge", func() bool {
		for _, c := range desk(b, cols).Cards {
			if c.ID == "beta" {
				return c.X == 1 && c.W == 2 && c.Y == 0
			}
		}
		return false
	})
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.locator('[data-cell="beta"]').boundingBox();
		await page.mouse.move(r.x + r.width / 2, r.y + r.height - 1); await page.mouse.down();
		await page.mouse.move(r.x + r.width / 2, r.y + r.height * 2.1, { steps: 10 }); await page.mouse.up(); }`})
	e.Until("the card grown by its bottom edge", func() bool {
		for _, c := range desk(b, cols).Cards {
			if c.ID == "beta" {
				return c.X == 1 && c.W == 2 && c.H >= 2
			}
		}
		return false
	})
	b.shot("desk-resized")
}

// spanOf is the desktop's columns, the right edge of its cards and of its column, and whether the page scrolls.
const spanOf = `(() => { const room = document.querySelector('[data-apps] [data-cols]'), cards = [...(room?.querySelectorAll('[data-cell]') ?? [])];
	const over = (el) => el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1;
	const scrolls = [document.documentElement, ...document.querySelectorAll('*')].some((el) =>
		(el === document.documentElement || ['auto', 'scroll'].includes(getComputedStyle(el).overflowX) || ['auto', 'scroll'].includes(getComputedStyle(el).overflowY)) && over(el));
	return room && cards.length ? [Number(room.dataset.cols), Math.round(Math.max(...cards.map((c) => c.getBoundingClientRect().right))), Math.round(room.getBoundingClientRect().right), scrolls].join(' ') : '' })()`

// TestRealBrowserTheDesktopFollowsTheChat: a wide chat opened, resized and closed, a module left between: after each close
// the cards span the column as before and nothing scrolls. spec: SCR-039, DSCR-033
func TestRealBrowserTheDesktopFollowsTheChat(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "omega"} {
		e.Project(name, harness.PlainManifest)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1600, "height": 1000})
	b.Open(e, "")
	b.eval(`(localStorage.setItem('deck-chat-width', '960'), localStorage.setItem('deck-chat-full', 'false'), '')`)
	b.until("the cards in cells", `document.querySelectorAll('[data-apps] [data-cell]').length === 2`)
	// One card at each end of the row: a desktop laid out for a narrower column leaves the right end empty.
	cols := colsOf(b)
	place(b, cols, harness.DeskCard{ID: "alpha", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "omega", X: int64(cols - 1), Y: 0, W: 1, H: 1})
	b.open(b.base + "/?placed=1#/")
	b.until("the cards at both ends of the row", `document.querySelector('[data-cell="omega"]')?.getBoundingClientRect().left > innerWidth / 2`)
	var right, edge int
	var scrolls bool
	if _, err := fmt.Sscan(b.eval(spanOf), &cols, &right, &edge, &scrolls); err != nil {
		t.Fatalf("the desktop's span: %v", err)
	}
	cell := edge / cols
	if scrolls || right < edge-cell {
		t.Fatalf("before the chat the cards span the column and nothing scrolls: %d columns, cards to %d of %d, scrolls %v", cols, right, edge, scrolls)
	}
	// Slides played at a quarter of their speed end on many frames of one width, as a display of 120 Hz shows them.
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const c = await page.context().newCDPSession(page);
		await c.send('Animation.enable'); await c.send('Animation.setPlaybackRate', { playbackRate: 0.25 }); }`})
	spans := fmt.Sprintf(`(() => { const [c, r, e, s] = %s.split(' '); return Number(c) === %d && Math.abs(Number(r) - %d) <= %d && Number(e) === %d && s === 'false' })()`,
		spanOf, cols, right, cell, edge)
	still := `!document.querySelector('[data-chat-panel]') && [...document.querySelectorAll('aside')].every((a) => a.getAnimations().length === 0)`
	for i := range 5 {
		// The chat narrowed at the second open stays narrow until widened at the fourth.
		wide := 800
		if i == 2 || i == 3 {
			wide = 400
		}
		b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
		b.until(fmt.Sprintf("open %d: the wide chat beside a narrower desktop", i), fmt.Sprintf(`(() => { const p = document.querySelector('[data-chat-panel]');
			return p && p.getAnimations().length === 0 && p.getBoundingClientRect().width > %d && Number(document.querySelector('[data-apps] [data-cols]').dataset.cols) < %d })()`, wide, cols))
		if i == 1 {
			b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.locator('[data-chat-panel] [role=separator]').boundingBox();
				await page.mouse.move(r.x + r.width / 2, r.y + r.height / 2); await page.mouse.down();
				await page.mouse.move(r.x + 300, r.y + r.height / 2, { steps: 10 }); await page.mouse.up(); }`})
			b.until("the chat narrowed by its edge", `document.querySelector('[data-chat-panel]').getBoundingClientRect().width < 760`)
		}
		if i == 3 {
			b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.locator('[data-chat-panel] [role=separator]').boundingBox();
				await page.mouse.move(r.x + r.width / 2, r.y + r.height / 2); await page.mouse.down();
				await page.mouse.move(r.x - 300, r.y + r.height / 2, { steps: 10 }); await page.mouse.up(); }`})
			b.until("the chat widened by its edge", `document.querySelector('[data-chat-panel]').getBoundingClientRect().width > 900`)
		}
		b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
		b.until(fmt.Sprintf("close %d: the cards span the column again and nothing scrolls", i), still+` && `+spans)
		if i%2 == 0 {
			b.eval(`(document.querySelector('[data-app=omega]').click(), '')`)
			b.until(fmt.Sprintf("open %d: the module open", i), `location.hash.startsWith('#/p/omega/')`)
			b.eval(`(document.querySelector('[data-dock-home]').click(), '')`)
			b.until(fmt.Sprintf("open %d: back on the desktop, the cards span its column and nothing scrolls", i), `document.querySelector('[data-apps]') && `+spans)
		}
	}
	b.shot("desk-after-chat")
}
