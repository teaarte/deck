package browser

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// firstFivePresses is the most presses a new owner makes from an empty deck to a first answer of a model.
const firstFivePresses = 15

// TestRealBrowserTheFirstFiveMinutes: an empty deck, by the owner's presses and typing alone, through the island's
// steps, a server's key and a talk with Deki to a first answer of a model, in at most firstFivePresses presses.
func TestRealBrowserTheFirstFiveMinutes(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	// spec: QUA-019, DQUA-019
	f := harness.NewACP(t)
	llm := harness.NewModels(t, nil).Lists("sk-first", "gpt-first").
		Chat(func(int, harness.ChatRequest) harness.ChatReply { return harness.TextReply("ok") })
	e := harness.New(t, harness.WithACP(f, nil))
	var models struct {
		Models []struct {
			Name    string
			Builtin bool
		}
	}
	e.Must("deck.models_list", nil, &models)
	for _, m := range models.Models {
		if m.Builtin {
			// No agent of the test's own works, as on a machine with no CLI installed.
			e.SQL(`INSERT INTO setting (workspace_id, key, value) VALUES (1, ?, 'removed')`, "off:"+m.Name)
		}
	}
	// The fake agent checks itself on the model's add, then runs Deki's turn on it.
	f.SelfCheck()
	f.StreamText(4, harness.AcpTurn(`"Hello, I am Deki."`))

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	presses := 0
	tap := func(what, el string) {
		t.Helper()
		b.until(what, el)
		presses++
		b.eval(`(` + el + `.click(), '')`)
	}
	pick := func(sel, label string) {
		t.Helper()
		presses += 2
		b.pick(sel, label)
	}
	button := func(scope, label string) string {
		return `[...(` + scope + `)?.querySelectorAll('button') ?? []].find((x) => x.innerText.trim() === '` + label + `')`
	}
	// The verb's button in the row of scope whose first line is title.
	rowVerb := func(scope, title, verb string) string {
		return `[...(` + scope + `)?.querySelectorAll('[data-verb="` + verb + `"]') ?? []].find((x) => { let r = x.parentElement;
			for (; r && r.querySelectorAll('[data-verb="` + verb + `"]').length === 1; r = r.parentElement) if (r.innerText.trim().split('\n')[0].trim() === '` + title + `') return true;
			return false })`
	}

	b.until("the island says no model can work yet", `document.querySelector('[data-island] [data-island-line]')?.innerText.includes('No model can work as an agent yet')`)
	tap("the island", `document.querySelector('[data-island-pill]')`)
	tap("Add an API key", button(`document.querySelector('[data-island] [data-island-note="access"]')`, "Add an API key"))
	tap("Your own server in Add an account", `[...document.querySelectorAll('[data-dialog="account"] [data-item]')].find((x) => x.innerText.includes('Your own server'))?.querySelector('[data-verb="continue"]')`)
	server := `document.querySelector('[data-dialog="server"] [data-form]')`
	// The server's address and key stand under More.
	tap("More of the server's form", server+`?.querySelector('[data-folded="true"]')`)
	b.until("the server's address and key", server+`?.querySelector('input[data-field="key"]')`)
	b.type_(server+`.querySelector('input[data-field="url"]')`, llm.URL+"/v1")
	b.type_(server+`.querySelector('input[data-field="key"]')`, "sk-first")
	b.shot("first-five-server")
	tap("Save the server", server+`.querySelector('[data-submit]')`)

	card := `[...document.querySelectorAll('[data-item]')].find((x) => x.innerText.includes('It lists 1 models'))`
	tap("the account's card with its key checked", button(card, "Add a model"))
	dialog := `document.querySelector('[data-dialog="model"]')`
	tap("the kind Text", rowVerb(dialog, "Text", "continue"))
	form := `document.querySelector('[data-dialog="model"] [data-form="deck.model_set"]')`
	b.until("the model's form", form)
	pick(`[data-dialog="model"] input[data-field="agent"]`, "goose")
	pick(`[data-dialog="model"] input[data-field="model"]`, "gpt-first")
	// A model in an agent needs a name of its own, which its form keeps under More.
	tap("More of the model's form", form+`?.querySelector('[data-folded="true"]')`)
	b.until("the model's name", form+`?.querySelector('input[data-field="name"]')`)
	b.type_(form+`.querySelector('input[data-field="name"]')`, "first")
	b.shot("first-five-model")
	tap("Save the model", form+`.querySelector('[data-submit]')`)

	b.until("the island's next step, a talk with Deki", `document.querySelector('[data-island] [data-island-line]')?.innerText.includes('Set deck up with Deki')`)
	tap("the island", `document.querySelector('[data-island-pill]')`)
	tap("Start the setup", button(`document.querySelector('[data-island] [data-island-note="setup"]')`, "Start the setup"))
	b.until("Deki's first answer in the chat", `[...document.querySelectorAll('[data-message="master"]')].some((x) => x.innerText.includes('Hello, I am Deki.'))`)
	b.shot("first-five-answer")

	chats := llm.Chats()
	if f.Calls() < 4 || len(chats) == 0 || chats[len(chats)-1].Model != "gpt-first" || chats[len(chats)-1].Auth != "Bearer sk-first" ||
		!strings.Contains(string(f.Call(4).Request("session/prompt")), "first setup") {
		t.Fatalf("Deki's turn ran in the fake agent on the account's model: %d calls of the agent, %+v", f.Calls(), chats)
	}
	if presses > firstFivePresses {
		t.Fatalf("the first five minutes took %d presses, more than %d", presses, firstFivePresses)
	}
}
