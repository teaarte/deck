package browser

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserSignInHappensWhereItIsPressed: spec: MDL-045, DMDL-029. A card's Sign in opens a dialog with the link
// and the code field; a form marks an empty required field before it sends, its unneeded fields folded.
func TestRealBrowserSignInHappensWhereItIsPressed(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithCLI(harness.NewCLI(t)))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.Open(e, "#/deck/settings?tab=Models")
	card := itemOf("claude-code", "")
	b.until("the card of the subscription with its sign-in", card+`?.querySelector('[data-verb="sign_in"]')`)
	b.eval(pressIn(card, "sign_in"))
	signin := `document.querySelector('[data-dialog="signin"]')`
	b.until("the sign-in opens where it was pressed", signin+`?.innerText.includes('claude-code') && `+signin+`.querySelector('[data-verb="sign_in"]')`)
	b.eval(`(` + signin + `.querySelector('[data-verb="sign_in"]').click(), '')`)
	b.until("the link and the field of the code in the dialog", signin+`?.querySelector('a[href*="claude.com"]') && `+signin+`.innerText.includes('Enter the code')`)
	b.shot("models-sign-in")

	b.Open(e, "#/deck/settings?tab=Models&dialog=model&connection=router&kind=text")
	form := `document.querySelector('[data-form="deck.model_set"]')`
	b.until("the form of a model, the fields its step does not need folded", form+` && `+form+`.querySelector('[data-folded="true"]') && `+form+`.querySelector('[data-field="model"]')`)
	b.eval(`(` + form + `.querySelector('[data-submit]').click(), '')`)
	b.until("the empty required field marked", form+`.querySelector('[data-field="model"][data-wrong]')`)
	b.shot("models-required")
	var m harness.ModelsOut
	e.Must("deck.models_list", nil, &m)
	for _, x := range m.Models {
		if strings.HasPrefix(x.Name, "router/") {
			t.Fatalf("a form with an empty required field sends nothing: %+v", x)
		}
	}
}
