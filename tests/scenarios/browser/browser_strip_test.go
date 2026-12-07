package browser

import (
	"testing"

	"deck2/tests/harness"
)

// atTheFoot is "true" once Deki's strip is one line at the foot of the window, over the phone's tabs when there are.
const atTheFoot = `(() => { const s = document.querySelector('[data-strip]'); if (!s || !s.querySelector('[data-today-line]')) return false;
	const r = s.getBoundingClientRect(), tabs = document.querySelector('[data-phone-tabs]')?.getBoundingClientRect();
	return r.height <= 56 && r.top >= 0 && r.bottom <= innerHeight && innerHeight - r.bottom < (tabs ? innerHeight - tabs.top + 40 : 40)
		&& (!tabs || r.bottom <= tabs.top) })()`

// TestRealBrowserDekiStripFollowsIntoAModule: the strip stands at the foot of Today and a module, counts a decision and
// opens the chat beside; on a phone one line over the tabs, keyboard open too: DECK_REAL_BROWSER=1, -run this test.
func TestRealBrowserDekiStripFollowsIntoAModule(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := dekiDeck(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("the strip at the foot of Today, no button of the master at the top", atTheFoot+` && !document.querySelector('[data-toolbar] [data-chat-toggle]')`)
	b.open(b.base + "/#/p/picker/main")
	b.until("the strip at the foot of the module's screen", `location.hash.startsWith('#/p/picker/') && document.querySelector('[data-module-view] [data-block]') && `+atTheFoot)

	e.ScriptCall("picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	b.until("the strip says the decision, counted, Deki waiting", `document.querySelector('[data-strip="ask"] [data-today-line="asks"]') &&
		document.querySelector('[data-strip-count]')?.innerText === '1' && document.querySelector('[data-strip] [data-pose]:not([data-leaving])')?.dataset.pose === 'waiting'`)
	b.shot("strip-module")
	b.eval(`(document.querySelector('[data-strip]').click(), '')`)
	b.until("the chat beside the module's screen, the strip under the screen", `(() => { const p = document.querySelector('[data-chat-panel]')?.getBoundingClientRect(),
		v = document.querySelector('[data-module-view]')?.getBoundingClientRect(), s = document.querySelector('[data-strip]')?.getBoundingClientRect();
		return !!p && !!v && !!s && p.width > 0 && v.width > 0 && v.right <= p.left + 1 && s.right <= p.left + 1 })()`)
	b.shot("strip-chat")
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/?phone=1#/p/picker/main")
	b.until("one line over the phone's tabs, no tab of Deki", `document.querySelector('[data-phone-tabs]') && !document.querySelector('[data-tab="deki"]') && `+atTheFoot)
	b.shot("strip-phone")
	// The keyboard takes the lower half of the phone: the window the page has is that much shorter.
	b.call("browser_resize", map[string]any{"width": 390, "height": 420})
	b.until("still one line in sight with the keyboard open", atTheFoot)
	b.shot("strip-phone-keyboard")
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.eval(`(document.querySelector('[data-strip]').click(), '')`)
	b.until("the chat's sheet on a phone", `document.querySelector('[data-chat-phone] [data-chat-input]')`)
}
