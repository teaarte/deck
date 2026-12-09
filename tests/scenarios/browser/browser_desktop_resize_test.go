package browser

import (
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
