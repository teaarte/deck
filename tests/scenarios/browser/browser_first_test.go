package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserFirstRun: an empty deck says to set deck up with Deki and offers the starter module as a card; it comes
// as a draft whose review names what it needs: DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserFirstRun -v.
func TestRealBrowserFirstRun(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("an empty deck says to set deck up with Deki", `document.querySelector('[data-strip] [data-today-line="setup"]')?.innerText.includes('Set deck up with Deki')`)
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
