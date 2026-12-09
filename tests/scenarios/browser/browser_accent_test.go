package browser

import (
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// filledShown counts the filled buttons a person sees in the window, those of the island's ask card apart.
const filledShown = `String([...document.querySelectorAll('.mantine-Button-root[data-variant="filled"]')].filter((x) => { const r = x.getBoundingClientRect();
	if (x.closest('[data-island]') && !x.closest('[data-today-panel]')) return false;
	return x.checkVisibility() && r.width > 0 && r.bottom > 0 && r.top < innerHeight }).length)`

// filledNames are the labels of the filled buttons in the window, for a failure to name them.
const filledNames = `[...document.querySelectorAll('.mantine-Button-root[data-variant="filled"]')].filter((x) => x.checkVisibility()).map((x) => x.innerText).join(', ')`

// TestRealBrowserOneAccent: one filled button at most on Today and the chat, Deki in the dock waits for decisions,
// clouds only in moments: DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserOneAccent -v.
func TestRealBrowserOneAccent(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("web", harness.WebNotes)
	for _, name := range []string{"first", "second"} {
		_, tok := e.Token("ask-"+name, "deck.model_set")
		if code, out := e.As(tok).Call("deck.model_set", map[string]any{"connection": "none", "model": name}); code != 200 || !strings.Contains(string(out), `"waiting"`) {
			t.Fatalf("a token's model waits for the owner: %d %s", code, out)
		}
	}
	b := Open(t)
	for _, size := range []struct {
		name          string
		width, height int
	}{{"desktop", 1400, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.width, "height": size.height})
		b.Open(e, fmt.Sprintf("&theme=juce&scheme=light#/deck/cockpit?focus=%d", e.Asks()[0].ID))
		b.until("two decisions on Today, the card of the first open", decisionRows+`.length === 2 && `+decisionCard)
		if got := b.eval(filledShown); got != "1" {
			t.Fatalf("the cockpit fills its first decision alone on a %s: %s (%s)", size.name, got, b.eval(filledNames))
		}
		b.until("the clouds of juce on the cockpit", backdropPictures+` === 'wide'`)
		b.shot("accent-cockpit-" + size.name)
		b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
		b.until("the chat open", `document.querySelector('[data-chat-input]')?.checkVisibility()`)
		if got := b.eval(filledShown); got != "0" && got != "1" {
			t.Fatalf("the open chat leaves one filled button at most on a %s: %s", size.name, got)
		}
		b.shot("accent-chat-" + size.name)
		b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
		b.until("the chat closed", `!document.querySelector('[data-chat-input]')?.checkVisibility()`)

		b.open(b.base + "/?theme=juce&scheme=light#/p/web/main")
		b.until("the screen of the module", `location.hash.startsWith('#/p/web/main') && document.querySelector('[data-block]')`)
	}
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.open(b.base + "/?theme=juce&scheme=light#/deck/apps")
	b.until("Deki in the dock waits for the decisions", `document.querySelector('[data-dock-deki] [data-pose]:not([data-leaving])')?.dataset.pose === 'waiting'`)
	b.shot("accent-cards")
	b.open(b.base + "/?theme=juce&scheme=light#/p/web/main")
	b.until("Deki in the dock", `document.querySelector('[data-dock-deki]')`)
	if got := b.eval(filledShown); got != "0" && got != "1" {
		t.Fatalf("a module's screen fills one button at most: %s", got)
	}
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("the clouds with the chat open", `document.querySelector('[data-chat-input]') && `+backdropPictures+` === 'wide'`)
}
