package browser

import (
	"testing"

	"deck2/tests/harness"
)

// cellBoxes are the boxes of the cards' cells, unturned by the jiggle, one line.
const cellBoxes = `[...document.querySelectorAll('[data-cell]')].map((c) => { const r = c.getBoundingClientRect();
  return c.dataset.cell + ' ' + [r.left, r.top, r.width, r.height].map(Math.round).join(',') }).sort().join(' | ')`

// waitMoves waits for the cards' moves, on the theme's clock, to end.
const waitMoves = `async (page) => { await page.waitForTimeout(800); }`

// TestRealBrowserArrangingMovesNoCard: arranging lays its hint and Done above the grid, where no card stands, and no
// card's box moves as it opens or closes; Deki's look is in a card's menu, not on the card. spec: SCR-040, SCR-026
func TestRealBrowserArrangingMovesNoCard(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "beta"} {
		e.Project(name, harness.PlainManifest)
	}
	e.Project("shelf", harness.WidgetsManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "shelf", "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a", "n": 1})}, nil)
	b := Open(t)
	b.Open(e, "#/")
	for _, size := range []struct {
		name          string
		width, height int
	}{{"computer", 1440, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.width, "height": size.height})
		b.open(b.base + "/?r=" + size.name + "#/")
		b.until(size.name+": the cards", `document.querySelector('[data-cols]') && document.querySelector('[data-cell="shelf"] [data-widget-view] [data-stat]') && document.querySelector('[data-cell="beta"]')`)
		b.call("browser_run_code_unsafe", map[string]any{"code": waitMoves})
		before := b.eval(cellBoxes)
		b.arrange()
		b.until(size.name+": the hint and Done", `document.querySelector('[data-placing-bar] [data-placing-done]')`)
		b.call("browser_run_code_unsafe", map[string]any{"code": waitMoves})
		if got := b.eval(cellBoxes); got != before {
			t.Fatalf("%s: a card moved as the arranging opened:\nbefore %s\nafter  %s", size.name, before, got)
		}
		if got := b.eval(`(() => { const bar = document.querySelector('[data-placing-bar]').getBoundingClientRect();
			const done = document.querySelector('[data-placing-done]').getBoundingClientRect();
			const top = Math.min(...[...document.querySelectorAll('[data-cell]')].map((c) => c.getBoundingClientRect().top));
			const island = document.querySelector('[data-island]').getBoundingClientRect();
			const clear = (r) => !r.width || r.right <= island.left || r.left >= island.right || r.bottom <= island.top || r.top >= island.bottom;
			const hint = document.querySelector('[data-placing-bar] p').getBoundingClientRect();
			return [bar.bottom <= top + 0.5, done.top >= 0, done.right <= innerWidth, clear(hint), clear(done)].join(' ') })()`); got != "true true true true true" {
			t.Fatalf("%s: the hint and Done lie above the grid beside the island, Done on the screen: %s", size.name, got)
		}
		if got := b.eval(`document.querySelector('[data-cell] [data-widget-draw]') ? 'on the card' : 'not on the card'`); got != "not on the card" {
			t.Fatalf("%s: Deki's look stands on the card: %s", size.name, got)
		}
		b.shot("arrange-still-" + size.name)
		b.eval(`(document.querySelector('[data-placing-done]').click(), '')`)
		b.until(size.name+": the arranging closed", `!document.querySelector('[data-apps][data-placing]')`)
		b.call("browser_run_code_unsafe", map[string]any{"code": waitMoves})
		if got := b.eval(cellBoxes); got != before {
			t.Fatalf("%s: a card moved as the arranging closed:\nbefore %s\nafter  %s", size.name, before, got)
		}
	}
}

// TestRealBrowserAFolderNamesItselfAfterItsFirstModule: a new folder takes the name of the module whose cell it takes; taking
// out and pinning are only in a module's menu, its state shown outside arranging. spec: SCR-026, SCR-039
func TestRealBrowserAFolderNamesItselfAfterItsFirstModule(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("alpha", harness.PlainManifest)
	e.Project("beta", harness.ManifestWith(harness.PlainManifest, `"title": "Reading list"`))
	e.Project("gamma", harness.PlainManifest)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1600, "height": 1000})
	b.Open(e, "#/")
	b.until("the cards", `document.querySelector('[data-cell="gamma"]') && document.querySelector('[data-cols]')`)
	cols := colsOf(b)
	place(b, cols, harness.DeskCard{ID: "alpha", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "beta", X: 1, Y: 0, W: 1, H: 1},
		harness.DeskCard{ID: "gamma", X: 2, Y: 0, W: 1, H: 1})
	b.open(b.base + "/?reload=named#/")
	b.until("the cards where they were put", `document.querySelector('[data-cell="gamma"]') &&
		document.querySelector('[data-cell="alpha"]').getBoundingClientRect().x < document.querySelector('[data-cell="beta"]').getBoundingClientRect().x`)
	b.arrange()
	b.eval(`(document.querySelector('[data-card-menu="gamma"]').click(), '')`)
	b.until("the card's menu", `document.querySelector('[data-card-menu-list="gamma"] [data-hide]')`)
	if got := b.eval(`document.querySelector('[data-card-menu-list="gamma"] [data-hide]').innerText.trim()`); got != "Remove from the desktop" {
		t.Fatalf("the card's menu takes it off the desktop by: %q", got)
	}
	b.eval(`(document.querySelector('[data-card-menu="gamma"]').click(), '')`)
	b.until("the menu closed", `!document.querySelector('[data-card-menu-list="gamma"]')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		const box = (sel) => page.locator(sel).boundingBox();
		const a = await box('[data-cell="alpha"]'), o = await box('[data-cell="beta"]');
		await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2); await page.mouse.down();
		await page.mouse.move(o.x + o.width / 2, o.y + o.height / 2, { steps: 12 });
		await page.waitForTimeout(200);
		await page.mouse.up();
	}`})
	b.until("a folder named after the module whose cell it took", `document.querySelector('[data-folder="Reading list"] [data-folder-module="alpha"]') &&
		document.querySelector('[data-folder="Reading list"] [data-folder-module="beta"]')`)
	e.Until("the folder kept by its name", func() bool {
		for _, c := range desk(b, cols).Cards {
			if c.ID == "alpha" && c.In == "Reading list" {
				return true
			}
		}
		return false
	})
	b.eval(`(document.querySelector('[data-folder-opens="Reading list"]').click(), '')`)
	b.until("the opened folder while arranging", `document.querySelector('[data-folder-open="Reading list"][data-placing] [data-folder-item="alpha"] [data-card-menu="alpha"]')`)
	if got := b.eval(`document.querySelectorAll('[data-folder-open] [data-folder-item] button').length + ' ' + document.querySelectorAll('[data-folder-open] [data-card-menu]').length`); got != "2 2" {
		t.Fatalf("a module in the opened folder has one button, its menu: %s", got)
	}
	if got := b.eval(`[...document.querySelectorAll('[data-folder-open] [data-folder-item]')].map((x) => {
		const m = x.querySelector('[data-card-menu]').getBoundingClientRect(), i = x.firstElementChild.getBoundingClientRect();
		return m.right <= i.left || m.left >= i.right || m.bottom <= i.top || m.top >= i.bottom ? '' : x.dataset.folderItem + ' menu over its icon';
	}).filter(Boolean).join('; ') || 'ok'`); got != "ok" {
		t.Errorf("an opened folder's menus stand clear of the icons: %s", got)
	}
	b.shot("folder-named-open")
	b.eval(`(document.querySelector('[data-folder-open] [data-card-menu="alpha"]').click(), '')`)
	b.until("the module's menu: take out and pin", `document.querySelector('[data-card-menu-list="alpha"] [data-out="alpha"]') && document.querySelector('[data-card-menu-list="alpha"] [data-card-pin="alpha"]')`)
	b.eval(`(document.querySelector('[data-card-menu-list="alpha"] [data-out="alpha"]').click(), '')`)
	b.until("alpha back on the desktop, beta left in the folder", `document.querySelector('[data-cell="alpha"]') && document.querySelector('[data-folder="Reading list"] [data-folder-module="beta"]') &&
		!document.querySelector('[data-folder="Reading list"] [data-folder-module="alpha"]')`)
	b.until("still arranging after taking out", `document.querySelector('[data-apps][data-placing]')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.keyboard.press('Escape'); await page.waitForTimeout(400); }`})
	b.until("the folder closed, the desktop still arranged", `!document.querySelector('[data-folder-open]') && document.querySelector('[data-apps][data-placing]')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		const box = (sel) => page.locator(sel).boundingBox();
		const a = await box('[data-cell="gamma"]'), o = await box('[data-cell="folder:Reading list"]');
		await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2); await page.mouse.down();
		await page.mouse.move(o.x + o.width / 2, o.y + o.height / 2, { steps: 12 });
		await page.waitForTimeout(200);
		await page.mouse.up();
	}`})
	b.until("a folder again", `document.querySelector('[data-folder="Reading list"] [data-folder-module="gamma"]')`)
	b.eval(`(document.querySelector('[data-placing-done]').click(), '')`)
	b.until("the arranging closed", `!document.querySelector('[data-apps][data-placing]')`)
	b.eval(`(document.querySelector('[data-folder-opens="Reading list"]').click(), '')`)
	b.until("outside arranging the modules show their state and no menu", `document.querySelector('[data-folder-open="Reading list"] [data-folder-item="gamma"] [data-card-state]') &&
		document.querySelector('[data-folder-open="Reading list"] [data-folder-item="beta"] [data-card-state]') && !document.querySelector('[data-folder-open] [data-card-menu]')`)
	b.shot("folder-named-state")
}
