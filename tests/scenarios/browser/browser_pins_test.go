package browser

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// dockOf is what menu_get gives the page as the pins of the dock.
func dockOf(b *playwright) string {
	b.t.Helper()
	var v struct{ Dock []string }
	out := pageCall(b, "deck.menu_get", map[string]any{})
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		b.t.Fatalf("the menu: %s", out)
	}
	return strings.Join(v.Dock, ",")
}

// TestRealBrowserAModuleIsPinnedFromItsCard: the card's menu, by its button or a long touch, pins a module to the dock
// and unpins it, kept after a reload and on a second page; a drag onto the dock pins nothing: DECK_REAL_BROWSER=1.
func TestRealBrowserAModuleIsPinnedFromItsCard(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	for _, name := range []string{"alpha", "beta"} {
		e.Project(name, harness.PlainManifest)
	}
	ru := words.In("ru")
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/")
	b.until("the cards and the dock with no pins", `document.querySelector('[data-cell="beta"]') && document.querySelector('[data-dock] [data-dock-deki]') && !document.querySelector('[data-dock-pinned]')`)
	menuBtn := `getComputedStyle(document.querySelector('[data-card-menu="alpha"]')).opacity`
	if got := b.eval(menuBtn); got != "0" {
		t.Fatalf("a card's menu stays hidden until the pointer is on its card: %s", got)
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.hover('[data-cell="alpha"] [data-app]'); }`})
	b.until("the card's menu under the pointer", menuBtn+` === '1'`)
	b.eval(`(document.querySelector('[data-card-menu="alpha"]').click(), '')`)
	b.until("the card's menu offers the pin outside the placing", `document.querySelector('[data-card-menu-list="alpha"] [data-card-pin="alpha"]')?.innerText.trim() === '`+ru["Pin to dock"]+`'
		&& !document.querySelector('[data-apps][data-placing]') && !document.querySelector('[data-card-menu-list="alpha"] [data-size]')`)
	b.shot("pins-menu")
	b.eval(`(document.querySelector('[data-card-pin="alpha"]').click(), '')`)
	b.until("the module in the dock's pinned part", `document.querySelector('[data-dock-pinned="alpha"] + [data-dock-line]') && !document.querySelector('[data-card-menu-list]')`)
	if got := dockOf(b); got != "alpha" {
		t.Fatalf("the dock's pins after the press: %q", got)
	}
	b.shot("pins-pinned")

	b.open(b.base + "/?reload=pins#/")
	b.until("the pin kept after a reload", `document.querySelector('[data-cell="alpha"]') && document.querySelector('[data-dock-pinned="alpha"]')`)
	other := Open(t)
	other.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	other.Open(e, "#/")
	other.until("the pin on a second page", `document.querySelector('[data-dock-pinned="alpha"]')`)

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.hover('[data-cell="alpha"] [data-app]'); }`})
	b.until("the card's menu under the pointer again", menuBtn+` === '1'`)
	b.eval(`(document.querySelector('[data-card-menu="alpha"]').click(), '')`)
	b.until("the menu of a pinned module offers its unpin", `document.querySelector('[data-card-pin="alpha"][data-pinned]')?.innerText.trim() === '`+ru["Unpin from dock"]+`'`)
	b.eval(`(document.querySelector('[data-card-pin="alpha"]').click(), '')`)
	b.until("the module out of the dock", `document.querySelector('[data-dock]') && !document.querySelector('[data-dock-pinned]')`)
	other.until("and out of the second page's dock", `document.querySelector('[data-dock]') && !document.querySelector('[data-dock-pinned]')`)
	if got := dockOf(b); got != "" {
		t.Fatalf("the dock's pins after the unpin: %q", got)
	}

	// A touch held on a card opens the placing with the card's menu, its pin first.
	b.eval(`(() => { const r = document.querySelector('[data-cell="beta"] [data-app]').getBoundingClientRect();
		document.querySelector('[data-cell="beta"] [data-app]').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, pointerType: 'touch', isPrimary: true, clientX: r.x + r.width / 2, clientY: r.y + r.height / 2 }));
		return '' })()`)
	b.until("a long touch opens the card's menu", `document.querySelector('[data-apps][data-placing]') && document.querySelector('[data-card-menu-list="beta"] [data-card-pin="beta"]')?.innerText.trim() === '`+ru["Pin to dock"]+`'
		&& document.querySelector('[data-card-menu-list="beta"] [data-size]')`)
	b.eval(`(document.querySelector('[data-apps]').dispatchEvent(new PointerEvent('pointerup', { bubbles: true, pointerType: 'touch' })), '')`)
	b.shot("pins-touch")
	b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
	b.until("the menu closed", `!document.querySelector('[data-card-menu-list]')`)
	b.eval(`(document.querySelector('[data-apps][data-placing]') || document.querySelector('[data-placing-toggle]').click(), '')`)
	b.until("the placing open for a drag", `document.querySelector('[data-apps][data-placing]')`)

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		const r = await page.locator('[data-cell="beta"]').boundingBox(), d = await page.locator('[data-dock]').boundingBox();
		await page.mouse.move(r.x + r.width / 2, r.y + r.height / 2); await page.mouse.down();
		await page.mouse.move(d.x + d.width / 2, d.y + d.height / 2, { steps: 12 }); await page.waitForTimeout(300);
		await page.mouse.up(); await page.waitForTimeout(1000); }`})
	b.until("the drop settled", `!document.querySelector('.react-draggable-dragging')`)
	if got := b.eval(`String(!!document.querySelector('[data-dock-pinned]'))`) + " " + dockOf(b); got != "false " {
		t.Fatalf("a card dragged onto the dock pins nothing: %q", got)
	}
}
