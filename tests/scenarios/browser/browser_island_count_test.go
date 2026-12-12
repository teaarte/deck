package browser

import (
	"strconv"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserANewAskOnlyCountsWhileOneWaits: while an ask the owner folded waits, a new one grows nothing and only
// counts; answering one drops the count and its card in the same frame; Allow all allows the stack. spec: SCR-036, SCR-041
func TestRealBrowserANewAskOnlyCountsWhileOneWaits(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post := laterEnv(t)
	count := islandEl + `.querySelector('[data-island-count]')?.innerText`
	a := strconv.FormatInt(post("a"), 10)
	b.until("a new ask grows the island", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask="`+a+`"]') && `+islandStill)
	b.press(`[data-island-pill]`)
	b.until("folded, the ask waits as the count", `!('grown' in `+islandEl+`.dataset) && `+count+` === '1' && `+islandStill)

	post("b")
	b.until("a second ask counts 2", count+` === '2' && `+islandStill)
	if got := b.eval(`new Promise((r) => setTimeout(() => r(String('grown' in ` + islandEl + `.dataset)), 1500))`); got != "false" {
		t.Fatal("a new ask does not grow the island while another waits")
	}
	b.shot("island-count-two")

	b.press(`[data-island-pill]`)
	b.until("the pill opens the stack", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask]') && `+islandStill)
	shown := b.eval(islandEl + `.querySelector('[data-ask]').dataset.ask`)
	// Each frame keeps the count and whether the answered card stands; a frame of one without the other is a lag.
	b.eval(`(window.frames2 = [], (function tick() { window.frames2.push([` + count + ` ?? '', !!` + islandEl + `.querySelector('[data-ask="` + shown + `"]')]);
		if (window.frames2.length < 2000) requestAnimationFrame(tick) })(), '')`)
	b.press(`[data-island] [data-ask="` + shown + `"] [data-verb="allow"]`)
	b.until("the answered ask leaves the count and the stack", count+` === '1' && !`+islandEl+`.querySelector('[data-ask="`+shown+`"]')`)
	if got := b.eval(`String(window.frames2.filter(([n, card]) => n === '1' && card || n === '2' && !card).length)`); got != "0" {
		t.Fatalf("the count and the card change in the same frame: %s frames apart", got)
	}

	post("c")
	b.until("the stack of two with Allow all", count+` === '2' && `+islandEl+`.querySelector('[data-allow-all] button')?.checkVisibility()`)
	// The island's reads are held back: the asks Allow all answered leave the stack by its answer alone.
	b.eval(`(() => { window.held = []; const f = window.unheld = window.fetch;
  window.fetch = (u, o) => String(u).endsWith('/deck.widget_get') && JSON.parse(o?.body ?? '{}').widget === 'island'
    ? new Promise((r) => window.held.push(() => r(f(u, o)))) : f(u, o); return '' })()`)
	b.press(`[data-island] [data-allow-all] button`)
	b.until("Allow all takes the asks it answered out of the stack before the island reads again", `!`+islandEl+`.querySelector('[data-island-count]') &&
		!`+islandEl+`.querySelector('[data-ask]') && !`+islandEl+`.querySelector('[data-allow-all]')`)
	b.eval(`(window.fetch = window.unheld, window.held.forEach((go) => go()), '')`)
	b.until("Allow all allows both, the island calm", `!`+islandEl+`.querySelector('[data-island-count]') && `+islandEl+`.dataset.island !== 'ask' && `+islandStill)
	if as := e.Asks(); len(as) != 0 {
		t.Fatalf("Allow all answers every ask of the stack: %+v", as)
	}
}
