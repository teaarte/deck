package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserEditsAConnection: edit on a connection, in the one list of accounts, fills the form with it; a local
// whisper server wears no mark of OpenAI. spec: MDL-045
func TestRealBrowserEditsAConnection(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "whisper", "api": "raw", "url": "http://127.0.0.1:8178/inference", "local": true}, nil)
	b := Open(t)
	b.Open(e, "#/deck/settings?tab=Models")
	row := `[...document.querySelectorAll('[data-entity="whisper"]')].find((x) => x.offsetParent && x.querySelector('[data-more]'))`
	b.until("the connection among the accounts, its edit under its …", row)
	b.until("its card drawn with its marks", row+`.querySelector('[data-logo], [data-logo-letter]')`)
	if got := b.eval(`String(!!` + row + `.querySelector('[data-logo="whisper"], [data-logo="openai"]'))`); got != "false" {
		t.Fatalf("a local whisper server wears no mark of OpenAI: %s", got)
	}
	b.eval(pressIn(row, "edit"))
	b.until("the form filled with the connection", `[...document.querySelectorAll('input')].some((x) => x.offsetParent && x.value === 'http://127.0.0.1:8178/inference')`)
}

// TestRealBrowserTheModelsTabActsFirst: what waits stands above the accounts, whose cards wear marks, an account's models
// titled by it, on a desk and a phone; an account's Used by lists its works, each opening its module's models.
func TestRealBrowserTheModelsTabActsFirst(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "anthropic", "url": "https://api.anthropic.com/v1"}, nil)
	e.Must("deck.account_rename", map[string]any{"name": "anthropic", "title": "Work API"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "anthropic", "model": "claude-haiku-4-5", "kind": "text"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "anthropic", "model": "claude-sonnet-4-5", "kind": "text"}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"anthropic/claude-haiku-4-5"}}, nil)
	e.Project("films", harness.ModelManifest)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "command": "factcheck", "models": []string{"anthropic/claude-haiku-4-5"}}, nil)
	b := Open(t)
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1400, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.w, "height": size.h})
		b.Open(e, "#/deck/settings?tab=Models")
		waits := `[...document.querySelectorAll('[data-item]')].find((x) => x.offsetParent && x.innerText.includes('Add the key of'))`
		b.until(size.name+": the connection without a key waits on top, with its button and mark", waits+` && `+waits+`.querySelector('[data-logo] svg') && `+waits+`.querySelector('button')`)
		card := `[...document.querySelectorAll('[data-item]')].find((x) => x.offsetParent && x.innerText.includes('Work API') && x.querySelector('[data-logos]'))`
		b.until(size.name+": what waits stands above the accounts, a card with the marks of its models", `(() => {
			const t = (s) => [...document.querySelectorAll('[data-block]')].find((x) => x.offsetParent && x.innerText.toUpperCase().includes(s));
			const w = t('WAITING FOR YOU'), a = `+card+`;
			return w && a && w.getBoundingClientRect().top < a.getBoundingClientRect().top;
		})()`)
		b.eval(pressIn(card, "models"))
		b.until(size.name+": the models open titled by their account, with the mark of their maker", `[...document.querySelectorAll('[data-item]')].some((x) => x.offsetParent && x.innerText.includes('Work API · claude-haiku') && x.querySelector('[data-logo] svg'))`)
		b.until(size.name+": nothing goes past the edge", `document.documentElement.scrollWidth <= window.innerWidth + 1`)
		b.shot("models-" + size.name)
	}
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/settings?tab=Models")
	card := `[...document.querySelectorAll('[data-item]')].find((x) => x.offsetParent && x.innerText.includes('Work API') && x.querySelector('[data-logos]'))`
	b.until("the account's card", card)
	b.eval(`(() => { const c = ` + card + `; let u = [...c.querySelectorAll('button')].find((x) => x.innerText.trim() === 'Used by');
		if (!u) { const m = c.querySelector('[data-more]'); m.click(); u = [...document.querySelectorAll('[data-more-menu="' + m.dataset.more + '"] button')].find((x) => x.textContent.trim() === 'Used by'); }
		u.click(); return '' })()`)
	work := `[...document.querySelectorAll('[data-dialog="used"] [data-item]')].find((x) => x.innerText.includes('Fact check'))`
	b.until("Used by lists the work of the module on it", work)
	b.eval(`(` + work + `.click(), '')`)
	b.until("the work opens the models of its module", `location.hash.includes('films') && location.hash.includes('Models')`)
}
