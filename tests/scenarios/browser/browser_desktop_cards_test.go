package browser

import (
	"strings"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestRealBrowserAFolderAndAnEmptyCardShowTheirNames: a folder's tile shows its name and modules through its button; a
// plain card its name, icon and state; while the cards are arranged its menu button shows, named by its module. spec: SCR-026
func TestRealBrowserAFolderAndAnEmptyCardShowTheirNames(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.Project(name, harness.PlainManifest)
	}
	ru := words.In("ru")
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/")
	b.until("the cards", `document.querySelector('[data-cols]') && document.querySelector('[data-cell="gamma"]')`)
	place(b, colsOf(b), harness.DeskCard{ID: "gamma", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "folder:Personal", X: 1, Y: 0, W: 1, H: 1},
		harness.DeskCard{ID: "alpha", In: "Personal"}, harness.DeskCard{ID: "beta", In: "Personal"})
	b.until("the folder on the desktop", `document.querySelector('[data-folder-opens="Personal"]') && !document.querySelector('[data-cell="alpha"]')`)
	// The topmost thing at the folder's name and at each module's row is clear, so what is under it shows.
	got := b.eval(`(() => {
		const tile = document.querySelector('[data-folder="Personal"]');
		const clear = (el) => { const r = el.getBoundingClientRect(); const top = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
			const s = getComputedStyle(top); return s.backgroundColor === 'rgba(0, 0, 0, 0)' && s.backgroundImage === 'none' && el.checkVisibility(); };
		const rows = [...tile.querySelectorAll('[data-folder-module]')];
		return [tile.innerText.includes('Personal'), rows.map((r) => r.dataset.folderModule).join(','), clear(tile.querySelector('p, span')), rows.every(clear)].join(' ');
	})()`)
	if got != "true alpha,beta true true" {
		t.Fatalf("the folder's tile shows its name and its modules through its button: %s", got)
	}
	b.until("an empty card's name, icon and state", `(() => { const c = document.querySelector('[data-cell="gamma"]');
		return c.querySelector('h3')?.innerText.trim() !== '' && c.querySelector('[data-app-tile-icon]')?.checkVisibility()
			&& c.querySelector('[data-card-state]')?.innerText.trim() === '`+ru["Nothing new"]+`'; })()`)
	menu := `(() => { const m = document.querySelector('[data-card-menu="gamma"]'); return m && getComputedStyle(m).opacity === '1' && m.checkVisibility() && m.getAttribute('aria-label'); })()`
	name := b.eval(`document.querySelector('[data-cell="gamma"] h3').innerText.trim()`)
	b.arrange()
	if got := b.eval(menu); got != strings.ReplaceAll(ru["{{name}} menu"], "{{name}}", name) {
		t.Fatalf("a card's menu button shows with no pointer over it, named by its module: %s", got)
	}
	b.shot("desktop-cards")
}

// TestRealBrowserAnEmptyDesktopOffersTheStarters: an empty desktop shows the starter modules as cards under one line
// of what deck is; one added comes as a draft card and the offer goes: DECK_REAL_BROWSER=1. spec: MOD-025
func TestRealBrowserAnEmptyDesktopOffersTheStarters(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/")
	b.until("the starter as a card with its button", `document.querySelector('[data-starters]')?.innerText.includes('deck is your panel of digital workers')
		&& document.querySelector('[data-starter="free-models"] h3')?.innerText.trim() !== ''
		&& document.querySelector('[data-starter-add="free-models"]')?.checkVisibility()`)
	b.shot("desktop-starters")
	b.eval(`(document.querySelector('[data-starter-add="free-models"]').click(), '')`)
	b.until("the draft's card in place of the offer", `document.querySelector('[data-cell="free-models"]') && !document.querySelector('[data-starters]')`)
}

// TestRealBrowserAModuleInAFolderIsPinned: a module in an opened folder has its menu with "Pin to dock", which pins it
// to the dock, only while the cards are arranged: DECK_REAL_BROWSER=1. spec: SCR-039
func TestRealBrowserAModuleInAFolderIsPinned(t *testing.T) {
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
	b.until("the cards", `document.querySelector('[data-cols]') && document.querySelector('[data-cell="beta"]')`)
	place(b, colsOf(b), harness.DeskCard{ID: "folder:Personal", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "alpha", In: "Personal"},
		harness.DeskCard{ID: "beta", In: "Personal"})
	b.until("the folder", `document.querySelector('[data-folder-opens="Personal"]') && !document.querySelector('[data-cell="alpha"]')`)
	unfold := func() {
		b.eval(`(document.querySelector('[data-folder-opens="Personal"]').click(), '')`)
		b.until("the folder opened", `document.querySelector('[data-folder-open="Personal"] [data-folder-item="alpha"]')`)
	}
	fold := func() {
		b.eval(`(document.querySelector('[data-folder-open="Personal"]').closest('.mantine-Modal-content').querySelector('.mantine-Modal-close').click(), '')`)
		b.until("the folder closed", `!document.querySelector('[data-folder-open]')`)
	}
	unfold()
	if got := b.eval(`String(!!document.querySelector('[data-folder-open] [data-card-menu], [data-card-pin]'))`); got != "false" {
		t.Fatalf("a module's menu in a folder before the owner arranges the cards: %s", got)
	}
	fold()
	b.arrange()
	unfold()
	b.until("the module's menu in the opened folder", `document.querySelector('[data-folder-open="Personal"] [data-card-menu="alpha"]')?.checkVisibility()`)
	b.eval(`(document.querySelector('[data-folder-open="Personal"] [data-card-menu="alpha"]').click(), '')`)
	b.until("its pin", `document.querySelector('[data-card-menu-list="alpha"] [data-card-pin="alpha"]')?.innerText.trim() === '`+ru["Pin to dock"]+`'`)
	b.shot("folder-pin")
	b.eval(`(document.querySelector('[data-card-pin="alpha"]').click(), '')`)
	b.until("the module in the dock", `document.querySelector('[data-dock-pinned="alpha"]')`)
	if got := dockOf(b); got != "alpha" {
		t.Fatalf("the dock's pins after the press in the folder: %q", got)
	}
	b.until("the menu closed, the folder still open", `!document.querySelector('[data-card-menu-list]') && document.querySelector('[data-folder-open="Personal"] [data-card-menu="alpha"]')`)
	b.eval(`(document.querySelector('[data-folder-open="Personal"] [data-card-menu="alpha"]').click(), '')`)
	b.until("its menu now unpins", `document.querySelector('[data-card-pin="alpha"][data-pinned]')?.innerText.trim() === '`+ru["Unpin from dock"]+`'`)
	b.eval(`(document.querySelector('[data-card-pin="alpha"]').click(), '')`)
	b.until("unpinned, the menu closed", `!document.querySelector('[data-card-menu-list]') && !document.querySelector('[data-dock-pinned]')`)
	if b.eval(`String(!!document.querySelector('[data-folder-open]'))`) == "true" {
		fold()
	}
	b.eval(`(document.querySelector('[data-placing-done]').click(), '')`)
	b.until("the cards no longer arranged", `!document.querySelector('[data-apps][data-placing]')`)
	unfold()
	if got := b.eval(`String(!!document.querySelector('[data-folder-open] [data-card-menu], [data-card-pin]'))`); got != "false" {
		t.Fatalf("a module's menu in a folder left after Done: %s", got)
	}
}
