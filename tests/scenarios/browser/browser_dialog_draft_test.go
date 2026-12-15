package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserADialogKeepsItsDraftButNoSecret (SCR-044): Set a secret closed by Escape shows its name again on
// reopening and its value empty; sent, it opens empty.
func TestRealBrowserADialogKeepsItsDraftButNoSecret(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("notes", harness.NotesManifest)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/p/notes/settings?tab=Access")
	const form = `document.querySelector('[data-dialog="secret"] [data-form="deck.secret_set"]')`
	const name, value = form + `?.querySelector('input[data-field="name"]')`, form + `?.querySelector('input[data-field="value"]')`
	open := func(what string) {
		b.t.Helper()
		b.until("the button of Set a secret", `document.querySelector('[data-dialog-open="secret"]')`)
		b.eval(`(document.querySelector('[data-dialog-open="secret"]').click(), '')`)
		b.until(what, `location.hash.includes('dialog=secret') && `+name+` && `+value)
	}
	closed := `!location.hash.includes('dialog=') && !document.querySelector('[data-dialog="secret"] .mantine-Modal-content')`

	open("the dialog")
	b.type_(name, "API_TOKEN")
	b.type_(value, "s3cret")
	b.until("what was typed", name+`.value === 'API_TOKEN' && `+value+`.value === 's3cret'`)
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the dialog closed by Escape", closed)

	open("the dialog again")
	b.until("the name kept and the secret's value not", name+`.value === 'API_TOKEN' && `+value+`.value === ''`)
	b.type_(value, "s3cret")
	b.eval(`(` + form + `.querySelector('[data-submit]').click(), '')`)
	b.until("the dialog closed once sent", closed)
	e.Until("the secret set", func() bool {
		var got []struct {
			Name string
			Set  bool
		}
		e.Must("deck.secrets_list", map[string]any{"project": "notes"}, &got)
		for _, s := range got {
			if s.Name == "API_TOKEN" && s.Set {
				return true
			}
		}
		return false
	})

	open("the dialog after it was sent")
	b.until("an empty form", name+`.value === '' && `+value+`.value === ''`)
}
