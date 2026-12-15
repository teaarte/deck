package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserTheIslandOpensAddAnAccount: the island's model step, pressed, opens Add an account in Settings → Models:
// DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserTheIslandOpensAddAnAccount -v.
func TestRealBrowserTheIslandOpensAddAnAccount(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	// spec: SCR-036, MST-032
	e := harness.New(t, harness.WithCLI(harness.NewCLI(t)))
	var models struct {
		Models []struct{ Name, Agent string }
	}
	e.Must("deck.models_list", nil, &models)
	for _, m := range models.Models {
		if m.Agent != "" {
			// The self-check of each agent of the test says what a CLI signed out says.
			e.SQL(`INSERT INTO health (subject, status, error) VALUES (?, 'needs_login', 'not signed in')`, "provider:"+m.Name)
		}
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("the folded island says no model can work yet", `document.querySelector('[data-island] [data-island-line]')?.innerText.includes('No model can work as an agent yet') &&
		!('grown' in document.querySelector('[data-island]').dataset)`)
	b.press(`[data-island-pill]`)
	b.until("a press grows it into the model's step and its two buttons", `(() => { const n = document.querySelector('[data-island] [data-island-note="access"]');
  const l = n ? [...n.querySelectorAll('button')].map((x) => x.innerText.trim()) : [];
  return l.length === 2 && l[0] === 'Connect a subscription' && l[1] === 'Add an API key' })()`)
	b.shot("setup-steps-model")
	b.eval(`([...document.querySelectorAll('[data-island] [data-island-note="access"] button')].find((x) => x.innerText.trim() === 'Connect a subscription').click(), '')`)
	b.until("it opens Add an account in Settings → Models and folds", `location.hash.startsWith('#/deck/settings') && document.querySelector('[data-dialog="account"]')?.innerText.includes('What to add') &&
		!document.querySelector('[data-island-note]')`)
	b.shot("setup-steps-account")
}
