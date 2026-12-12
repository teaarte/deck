package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserFirstRun: an empty deck grows the island into the first setup with Deki and offers the starter module;
// it comes as a draft whose review names what it needs: DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserFirstRun -v.
func TestRealBrowserFirstRun(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("an empty deck has Deki in the dock", `document.querySelector('[data-dock] [data-dock-deki]')`)
	// spec: MST-032, SCR-036
	b.until("an empty deck says in the folded island to set deck up with Deki", `document.querySelector('[data-island] [data-island-line]')?.innerText.includes('Set deck up with Deki') &&
		!('grown' in document.querySelector('[data-island]').dataset)`)
	b.shot("first-run-island")
	b.press(`[data-island-pill]`)
	b.until("a press grows it into the setup", `document.querySelector('[data-island] [data-island-note="setup"] button')`)
	b.eval(`(document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true })), '')`)
	b.until("a press outside folds it", `!('grown' in document.querySelector('[data-island]').dataset) && !document.querySelector('[data-island-note]')`)
	b.eval(`(location.reload(), '')`)
	b.until("the setup still in the folded line after a reload", `document.querySelector('[data-island] [data-island-line]')?.innerText.includes('Set deck up with Deki') &&
		!('grown' in document.querySelector('[data-island]').dataset)`)
	b.press(`[data-island-pill]`)
	b.until("a press grows it into the setup again", `document.querySelector('[data-island] [data-island-note="setup"] button')`)
	// The line's button presses through the press path: its call carries the key of the press.
	b.eval(`(() => { window.setupKeys = []; const f = window.fetch;
  window.fetch = (u, o) => { if (String(u).endsWith('/deck.chat_send')) window.setupKeys.push(new Headers(o?.headers).get('Deck-Key') ?? ''); return f(u, o); }; return '' })()`)
	b.press(`[data-island] [data-island-note="setup"] button`)
	b.until("the setup's call carries the key of its press", `window.setupKeys.length === 1 && window.setupKeys[0].length === 32`)
	b.until("its button opens the chat with Deki on the first setup", `document.querySelector('[data-chat-input]')?.checkVisibility() &&
		document.body.innerText.includes('First setup of deck') && !document.querySelector('[data-island-note]')`)
	b.Open(e, "#/deck/cockpit")
	b.until("the starter module as a card", `[...document.querySelectorAll('[data-block]')].some((x) => x.innerText.includes('Start with a module') && x.innerText.includes('Free models'))`)
	b.shot("first-run")
	b.eval(`([...document.querySelectorAll('button')].find((x) => x.innerText.trim() === 'Add as a draft').click(), '')`)
	b.until("its review offered", `[...document.querySelectorAll('button')].some((x) => x.innerText.trim() === 'What it can do')`)
	b.eval(`([...document.querySelectorAll('button')].find((x) => x.innerText.trim() === 'What it can do').click(), '')`)
	b.until("the card of the draft says what it may do, and what it needs stands folded", `location.hash.startsWith('#/deck/draft') && document.body.innerText.includes('What it may do once enabled') && [...document.querySelectorAll('[data-fold=closed]')].some((x) => x.innerText.includes('What it needs to work'))`)
	b.eval(`([...document.querySelectorAll('[data-fold=closed]')].find((x) => x.innerText.includes('What it needs to work')).click(), '')`)
	b.until("what it needs, opened", `document.body.innerText.includes('Optional: add the connection nvidia')`)
	b.shot("first-run-draft")
}
