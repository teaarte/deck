package browser

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// materialOf is the material the element of a selector wears by CSS, null when it wears none: its kind, fill, radius,
// the blur of the page behind it and the picture laid over it.
func materialOf(sel string) string {
	return `(() => { const el = document.querySelector(` + "`" + sel + "`" + `); if (!el || !el.dataset.surface) return null;
		const s = getComputedStyle(el), fill = s.getPropertyValue('--surface-fill').trim(), blur = /blur\(([\d.]+)px\)/.exec(s.backdropFilter);
		if ((!fill || fill === 'none') && s.boxShadow === 'none') return null;
		return { kind: el.dataset.surface, fill, radius: parseFloat(s.borderTopLeftRadius) || 0, blur: blur ? +blur[1] : 0, layer: el.dataset.layer ?? '' } })()`
}

// backdropPictures are the theme's pictures behind the page: wide, tile, or both.
const backdropPictures = `[document.querySelector('[data-backdrop-picture]') && 'wide', document.querySelector('[data-backdrop-pattern]') && 'tile'].filter(Boolean).join(' ')`

// everyWorn is "ok" when each panel, block, card and widget in view that is not part of another or of a dialog wears a
// background of its own, else the surfaces that show the page through.
const everyWorn = `(() => {
  const clear = (s) => s.backgroundImage === 'none' && /^rgba\(.*,\s*0\)$|^transparent$/.test(s.backgroundColor);
  const bad = [...document.querySelectorAll('[data-surface]:not([data-surface=tabs])')].filter((el) => !el.parentElement.closest('[data-surface], [role=dialog]'))
    .filter((el) => { const r = el.getBoundingClientRect(); return r.width >= 1 && r.height >= 1 && r.bottom > 0 && r.top < innerHeight })
    .filter((el) => clear(getComputedStyle(el)))
    .map((el) => el.dataset.surface + ':' + (el.getAttribute('aria-label') ?? el.dataset.title ?? el.dataset.module ?? ''));
  return bad.length ? bad.join(', ') : 'ok';
})()`

// opaqueCard is "ok" when the first card of the tiles wears an opaque fill, read before any pointer reached the page.
const opaqueCard = `(() => { const c = document.querySelector('[data-app-tile][data-surface=card]'); if (!c) return 'no card';
  if (c.matches(':hover')) return 'hovered'; const s = getComputedStyle(c), m = /rgba\(.*,\s*([\d.]+)\)$/.exec(s.backgroundColor);
  return s.backgroundImage.includes('gradient(') || !m || +m[1] === 1 ? 'ok' : s.backgroundColor + ' ' + s.backgroundImage })()`

// allHTML is "ok" when every button and link of the main column and the chat answers a press at its middle, no canvas
// lying over or under them.
const allHTML = `(() => {
  if (document.querySelector('canvas[data-engine]')) return 'a canvas of an engine';
  const bad = [...document.querySelectorAll('[data-main] button, [data-main] a[href], [data-chat-panel] button')].filter((el) => {
    const r = el.getBoundingClientRect();
    if (r.width < 4 || r.height < 4 || r.bottom < 0 || r.top > innerHeight || r.right < 0 || r.left > innerWidth) return false;
    const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
    return !at || at.tagName === 'CANVAS';
  });
  return bad.length ? 'not pressed: ' + bad.map((el) => el.outerHTML.slice(0, 80)).join(' | ') : 'ok';
})()`

// selected selects the text of the first block and says what the selection holds.
const selected = `(() => { const b = document.querySelector('[data-block][data-surface]'); const r = document.createRange(); r.selectNodeContents(b);
  getSelection().removeAllRanges(); getSelection().addRange(r); const s = getSelection().toString(); getSelection().removeAllRanges(); return s })()`

// screenChange is the length in ms of the last screen change, a fade, or 0 for a cut.
const screenChange = `(document.querySelector('[data-main]').dataset.screenChange ?? '')`

func surfacesEnv(t *testing.T) (*harness.Env, *playwright) {
	t.Helper()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.WebNotesMark)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "alpha", "source": "mail"}, map[string]any{"title": "beta", "source": "web"})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	return e, b
}

// TestRealBrowserSurfacesWearTheirMaterials: the tiles, Today, a module's screen and the chat are drawn by CSS: a card
// is opaque before any hover, every surface wears its own background, a screen change fades; text stays selectable.
func TestRealBrowserSurfacesWearTheirMaterials(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := surfacesEnv(t)
	b.Open(e, "#/deck/apps")
	b.until("the cards of the tiles", `document.querySelector('[data-app-tile][data-surface=card]')`)
	if got := b.eval(opaqueCard); got != "ok" {
		t.Fatalf("a card is opaque before any hover: %s", got)
	}
	if got := b.eval(`String(document.querySelectorAll('canvas').length)`); got != "0" {
		t.Fatalf("no canvas draws the frame: %s", got)
	}
	b.shot("surfaces-tiles")

	b.eval(`(location.hash = '#/deck/cockpit', '')`)
	b.until("Today", `document.querySelector('[data-today-panel] [data-block][data-surface]')`)
	for _, check := range []struct{ what, js string }{{"each surface of Today wears its material", everyWorn}, {"Today's buttons press", allHTML}} {
		if got := b.eval(check.js); got != "ok" {
			t.Fatalf("%s: %s", check.what, got)
		}
	}
	b.shot("surfaces-today")

	// Today stands over the desktop, whose card grows into its module's screen; a screen of deck fades into it.
	b.eval(`(location.hash = '#/deck/settings', '')`)
	b.until("the settings", `document.querySelector('[data-dock-gear][aria-current=page]') && document.querySelector('[data-main] [data-block]')`)
	b.eval(`(location.hash = '#/p/web/main', '')`)
	b.until("the notes of the module", `[...document.querySelectorAll('[data-block][data-surface]')].some((x) => x.innerText.includes('alpha'))`)
	if got := b.eval(screenChange); got != "220" {
		t.Fatalf("a screen change fades over the theme's motion-base, 220 ms: %q", got)
	}
	for _, check := range []struct{ what, js string }{{"each surface of the module wears its material", everyWorn}, {"the module's buttons press", allHTML}} {
		if got := b.eval(check.js); got != "ok" {
			t.Fatalf("%s: %s", check.what, got)
		}
	}
	if got := b.eval(selected); !strings.Contains(got, "alpha") || !strings.Contains(got, "beta") {
		t.Fatalf("the text of a block is selected as HTML: %q", got)
	}
	b.shot("surfaces-module")

	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat as a panel", `document.querySelector('[data-chat-panel][data-surface=panel]')`)
	if got := b.eval(`(() => { const m = ` + materialOf("[data-chat-panel]") + `; return m ? m.kind : 'none' })()`); got != "panel" {
		t.Fatalf("the chat wears the panel's material: %s", got)
	}
	for _, check := range []struct{ what, js string }{{"the chat and the blocks wear their materials", everyWorn}, {"the chat's buttons press", allHTML}} {
		if got := b.eval(check.js); got != "ok" {
			t.Fatalf("%s: %s", check.what, got)
		}
	}
	b.shot("surfaces-chat")
}

// TestRealBrowserReducedMotionCutsAScreenChange: under reduced motion a screen change is a cut, with no fade running.
func TestRealBrowserReducedMotionCutsAScreenChange(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := surfacesEnv(t)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }); }`})
	b.Open(e, "#/deck/cockpit")
	b.until("Today", `document.querySelector('[data-today-panel] [data-block][data-surface]')`)
	b.eval(`(location.hash = '#/p/web/main', '')`)
	b.until("the notes of the module", `[...document.querySelectorAll('[data-block][data-surface]')].some((x) => x.innerText.includes('alpha'))`)
	if got := b.eval(screenChange + ` + ' ' + document.querySelector('[data-module-view]').getAnimations().length`); got != "0 0" {
		t.Fatalf("a screen change under reduced motion is a cut: %s", got)
	}
	if got := b.eval(everyWorn); got != "ok" {
		t.Fatalf("each surface wears its material under reduced motion: %s", got)
	}
}
