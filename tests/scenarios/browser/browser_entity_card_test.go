package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserAnEntityCardIsOneComponent: spec: SCR-045, DSCR-040. Every account is drawn by the entity card: its
// "…" holds rename, turn off and remove first, in that order, and a press on the card opens its details in a dialog.
func TestRealBrowserAnEntityCardIsOneComponent(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	e.Must("deck.account_rename", map[string]any{"name": "router", "title": "Work router"}, nil)
	b := Open(t)
	b.Open(e, "#/deck/settings?tab=Models")
	card := `document.querySelector('[data-entity="router"]')`
	b.until("the account's card", card+` && `+card+`.offsetParent && `+card+`.innerText.includes('Work router')`)
	if got := b.eval(`(() => { const cards = [...document.querySelectorAll('[data-item]')].filter((x) => x.offsetParent && x.closest('[data-block]')?.innerText.toUpperCase().startsWith('ACCOUNTS'));
		return cards.length > 0 && cards.every((x) => x.dataset.entity && x.querySelector('[data-entity-head]')) ? 'one' : cards.map((x) => x.dataset.entity ?? 'plain').join(',') })()`); got != "one" {
		t.Fatalf("every account is drawn by the entity card: %s", got)
	}
	b.eval(`(` + card + `.querySelector('[data-more]').click(), '')`)
	menu := `document.querySelector('[data-more-menu="' + ` + card + `.querySelector('[data-more]').dataset.more + '"]')`
	b.until("the card's … opens", menu+` && `+menu+`.offsetParent`)
	if got := b.eval(`[...` + menu + `.querySelectorAll('[data-verb]')].slice(0, 3).map((x) => x.dataset.verb).join(',')`); got != "rename,turn_off,remove" {
		t.Fatalf("the … begins with rename, turn off and remove, in that order: %s", got)
	}
	b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
	b.eval(`(` + card + `.querySelector('[data-entity-head]').click(), '')`)
	details := `document.querySelector('[data-entity-details="router"]')`
	b.until("a press on the card opens its details", details+` && `+details+`.innerText.includes('Work router') && `+details+`.querySelector('[data-verb="remove"]')`)
	b.shot("entity-card")
}
