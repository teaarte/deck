package browser

import (
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserSignInHappensWhereItIsPressed: spec: MDL-045, DMDL-029. Signed in, Sign in again is under "…"; the
// dialog's link has a copy button, its code field is as wide as the window and its send shows that it works.
func TestRealBrowserSignInHappensWhereItIsPressed(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.Open(e, "#/deck/settings?tab=Models")
	card := itemOf("claude-code", "")
	b.until("the card of the subscription with its sign-in", card+`?.querySelector('[data-verb="sign_in"]')`)
	b.eval(pressIn(card, "sign_in"))
	signin := `document.querySelector('[data-dialog="signin"]')`
	button := func(in, text string) string {
		return `[...` + in + `.querySelectorAll('button')].find((x) => x.offsetParent && x.innerText.trim() === '` + text + `')`
	}
	b.until("the sign-in opens where it was pressed", signin+`?.innerText.includes('claude-code') && `+button(signin, "Get the link"))
	b.eval(`(` + button(signin, "Get the link") + `.click(), '')`)
	link := `[...` + signin + `.querySelectorAll('tr')].find((r) => r.innerText.includes('claude.com'))`
	b.until("step 1: the link with a copy button in its row", link+`?.querySelector('[data-format="copy"] button')`)
	code := signin + `.querySelector('[data-form="deck.agent_login_finish"] input[data-field="code"], [data-form="deck.agent_login_finish"] [data-field="code"] input')`
	b.until("step 2: the field of the code", code)
	if wide := b.eval(`(() => { const i = ` + code + `, w = ` + signin + `.querySelector('[data-window-scroll]');
		return String(Math.abs(w.getBoundingClientRect().width - i.getBoundingClientRect().width)) })()`); !near(wide, 80) {
		t.Fatalf("the code field is as wide as the window's body: %s px apart", wide)
	}
	b.shot("models-sign-in")
	b.type_(code, "good-code")
	b.eval(`(() => { window.__sent = false; const f = ` + signin + `.querySelector('[data-form="deck.agent_login_finish"]');
		new MutationObserver(() => { if (f.querySelector('[data-submit][data-loading]')) window.__sent = true }).observe(f, { subtree: true, attributes: true });
		f.querySelector('[data-submit]').click(); return '' })()`)
	b.until("the send shows that it works", `window.__sent === true`)
	b.until("then the account reads Signed in, with no sign-in of its own", signin+`?.innerText.includes('Signed in') && !`+button(signin, "Get the link")+` && `+button(signin, "Sign in again"))
	b.shot("models-signed-in")
	b.Open(e, "#/deck/settings?tab=Models")
	card = itemOf("claude-code", "Signed in")
	b.until("the card of a signed-in account says so, with no sign-in of its own", card+` && !`+card+`.querySelector('[data-verb="sign_in"]')`)
	b.eval(`(` + card + `.querySelector('[data-more]').click(), '')`)
	b.until("Sign in again under the card's …", `[...document.querySelectorAll('[data-more-menu] button')].some((x) => x.offsetParent && x.innerText.trim() === 'Sign in again')`)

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

// near says a number the page gave is at most most.
func near(v string, most float64) bool {
	var d float64
	_, err := fmt.Sscan(strings.Trim(v, `"`), &d)
	return err == nil && d <= most
}
