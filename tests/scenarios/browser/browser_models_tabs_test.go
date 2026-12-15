package browser

import (
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserSignInHappensWhereItIsPressed: spec: MDL-045, DMDL-029. In the one place of models, signed in, Sign in
// again is under "…"; the link has a copy button, the code field is as wide as the window and its send shows it works.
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
	card := itemOf("Claude Code", "")
	b.until("the card of the subscription with its sign-in", card+`?.querySelector('[data-verb="sign_in"]')`)
	b.until("one place: the account under its maker, no tabs inside Models", card+`.closest('[data-group]')?.dataset.group === 'Claude' &&
		![...document.querySelectorAll('[role=tab]')].some((x) => x.offsetParent && ['Accounts', 'All models'].includes(x.innerText.trim()))`)
	b.eval(pressIn(card, "sign_in"))
	signin := `document.querySelector('[data-dialog="signin"]')`
	button := func(in, text string) string {
		return `[...` + in + `.querySelectorAll('button')].find((x) => x.offsetParent && x.innerText.trim() === '` + text + `')`
	}
	b.until("the sign-in opens where it was pressed", signin+`?.innerText.includes('Claude Code') && `+button(signin, "Get the link"))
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
	card = itemOf("Claude Code", "Signed in")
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

// TestRealBrowserAnAccountRenamesInPlace: spec: MDL-045, SCR-045. Rename in an account's "…" starts from its name and
// renames it there; remove asks "Remove <name>?" by the name, not the id.
func TestRealBrowserAnAccountRenamesInPlace(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.Open(e, "#/deck/settings?tab=Models")
	card := itemOf("router", "")
	b.until("the card of the key's account", card)
	b.eval(pressIn(card, "rename"))
	field := `document.querySelector('[data-more-menu] [data-action-text]')`
	b.until("rename starts from the current name", field+`?.value === 'router'`)
	b.type_(field, "Work router")
	b.eval(`(` + field + `.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })), '')`)
	b.until("the card renamed in place", itemOf("Work router", ""))
	var m struct {
		Accounts []struct{ Name, Title string }
	}
	e.Must("deck.models_list", nil, &m)
	for _, a := range m.Accounts {
		if a.Name == "router" && a.Title != "Work router" {
			t.Fatalf("rename changes the title alone: %+v", a)
		}
	}
	b.eval(`(document.body.click(), '')`)
	b.eval(pressIn(itemOf("Work router", ""), "remove"))
	ask := `document.querySelector('[data-confirm]')?.closest('[role=dialog]')`
	b.until("remove asks by the name", ask+`?.innerText.includes('Remove Work router?') && !`+ask+`.querySelector('[data-confirm-values]')`)
	b.shot("models-remove-asks")
}

// near says a number the page gave is at most most.
func near(v string, most float64) bool {
	var d float64
	_, err := fmt.Sscan(strings.Trim(v, `"`), &d)
	return err == nil && d <= most
}
