package browser

import (
	"fmt"
	"testing"

	"deck2/tests/harness"
)

// pastCards is "ok" when every part a card draws lies inside the card's box and inside the arc of its rounded
// corners; a layer as large as the card is clipped by it, and a widget's blocks are the widget's own. Else what stands out.
const pastCards = `(() => { const out = [];
  for (const card of document.querySelectorAll('[data-cell] [data-card]')) {
    const c = card.getBoundingClientRect(), r = parseFloat(getComputedStyle(card).borderTopLeftRadius) || 0;
    const name = card.closest('[data-cell]').dataset.cell;
    for (const el of card.querySelectorAll('*')) {
      if (el.closest('[data-widget-view]') || !el.getClientRects().length) continue;
      const b = el.getBoundingClientRect();
      if (b.width < 1 || b.height < 1) continue;
      const what = name + ' ' + (el.dataset.cardMenu !== undefined ? 'menu' : el.closest('[data-widget-draw]') ? 'Deki\'s look' : el.tagName.toLowerCase() + '.' + el.className);
      if (b.left < c.left - 0.5 || b.top < c.top - 0.5 || b.right > c.right + 0.5 || b.bottom > c.bottom + 0.5) {
        out.push(what + ' past the edge: ' + [b.left - c.left, b.top - c.top, c.right - b.right, c.bottom - b.bottom].map(Math.round).join(' ')); continue; }
      if (b.width >= c.width - 1 && b.height >= c.height - 1) continue;
      for (const [x, y] of [[b.left, b.top], [b.right, b.top], [b.left, b.bottom], [b.right, b.bottom]]) {
        const dx = x < c.left + r ? c.left + r - x : x > c.right - r ? x - (c.right - r) : 0;
        const dy = y < c.top + r ? c.top + r - y : y > c.bottom - r ? y - (c.bottom - r) : 0;
        if (dx > 0 && dy > 0 && Math.hypot(dx, dy) > r + 0.5) { out.push(what + ' past the corner of ' + r + 'px'); break; }
      }
    }
  }
  return out.length ? out.join(' | ') : 'ok' })()`

// stillCards stops the cards' jiggle and lift, so a part's box is read unturned.
const stillCards = `(() => { const s = document.createElement('style');
  s.textContent = '[data-app-tile] { animation: none !important; transform: none !important; }'; document.head.appendChild(s); return '' })()`

// longTitle is a module's name longer than any card is wide.
const longTitle = "The news of every distant corner of the world every morning"

// TestRealBrowserNothingStandsPastItsCard: at roundness 0, 1, 2 and a phone's large font every part of a card lies in
// its edges and corners, arranged or not; a long label ends in an ellipsis; a widget's card keeps its shadow. spec: SCR-026
func TestRealBrowserNothingStandsPastItsCard(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("news", harness.ManifestWith(harness.WidgetsManifest, `"title": "`+longTitle+`"`))
	e.Must("deck.record_upsert", map[string]any{"project": "news", "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a", "n": 1})}, nil)
	e.Project("alpha", harness.ManifestWith(harness.PlainManifest, `"title": "`+longTitle+`"`))
	e.Project("gamma", harness.PlainManifest)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/")
	b.until("the cards", `document.querySelector('[data-cols]') && document.querySelector('[data-cell="gamma"]')`)
	place(b, colsOf(b), harness.DeskCard{ID: "news", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "alpha", X: 1, Y: 0, W: 1, H: 1},
		harness.DeskCard{ID: "folder:Personal", X: 2, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "gamma", In: "Personal"})
	cards := `document.querySelector('[data-cell="news"] [data-widget-view] [data-stat]') && document.querySelector('[data-cell="alpha"]') && document.querySelector('[data-folder-opens="Personal"]')`
	check := func(at string) {
		t.Helper()
		b.eval(stillCards)
		b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.mouse.move(1, 1); }`})
		last := ""
		defer func() {
			if last != "ok" {
				t.Logf("%s: %s", at, last)
			}
		}()
		harness.UntilWithin(t, pageWait, at+": nothing past its card", func() bool { last = b.eval(pastCards); return last == "ok" })
	}
	arrange := func(at string) {
		t.Helper()
		b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.locator('[data-cell="alpha"]').boundingBox();
			await page.mouse.move(r.x + r.width / 2, r.y + r.height / 2); await page.mouse.down(); await page.waitForTimeout(800); await page.mouse.up(); }`})
		b.until(at+": the cards arranged, their menus and Deki's look", `document.querySelector('[data-apps][data-placing]') && document.querySelectorAll('[data-cell] [data-card-menu]').length === 3 &&
			document.querySelector('[data-cell="news"] [data-widget-draw]')`)
	}
	for i, round := range []float64{0, 1, 2} {
		name := fmt.Sprintf("round%d", i)
		e.Must("deck.theme_save", map[string]any{"name": name, "text": fmt.Sprintf(`{"version": 1, "title": {"en": %q}, "mood": "m", "roundness": %g}`, name, round)}, nil)
		e.Must("deck.theme_use", map[string]any{"name": name}, nil)
		b.open(b.base + "/?r=" + name + "#/")
		b.until(name+": the cards", `document.documentElement.dataset.deckTheme === '`+name+`' && `+cards)
		b.wears(name+": a card and a widget's card wear level 1", worn{"card", `[data-cell="alpha"] [data-app-tile]`, "sm", "block"},
			worn{"widget card", `[data-cell="news"] [data-app-tile]`, "sm", "block"})
		check(name)
		arrange(name)
		check(name + " arranged")
		b.shot("card-frame-" + name)
	}

	b.keepLook(e, "font", "large")
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/?r=phone#/")
	b.until("the cards on a phone", `document.querySelector('[data-dock][data-phone]') && document.querySelector('[data-cols]') && document.querySelector('[data-cell="alpha"]')`)
	place(b, colsOf(b), harness.DeskCard{ID: "news", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "alpha", X: 1, Y: 0, W: 1, H: 1},
		harness.DeskCard{ID: "folder:Personal", X: 0, Y: 1, W: 1, H: 1}, harness.DeskCard{ID: "gamma", In: "Personal"})
	b.until("the cards placed on the phone", cards)
	check("phone")
	arrange("phone")
	check("phone arranged")
	b.shot("card-frame-phone")
	if got := b.eval(`(() => { const l = document.querySelector('[data-cell="news"] [data-widget-draw] .mantine-Button-label');
		return [l.scrollWidth > l.clientWidth, getComputedStyle(l).textOverflow].join(' ') })()`); got != "true ellipsis" {
		t.Fatalf("Deki's look longer than a phone's card ends in an ellipsis: %s", got)
	}
	if got := b.eval(`(() => { const h = document.querySelector('[data-cell="alpha"] h3'); return [h.scrollHeight > h.clientHeight, getComputedStyle(h).webkitLineClamp].join(' ') })()`); got != "true 2" {
		t.Fatalf("a module's name longer than its card is cut after two lines: %s", got)
	}
}
