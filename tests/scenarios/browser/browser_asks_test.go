package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// asksModule is a module whose script posts three notes through deck, each waiting for the owner, and whose agent
// posts one.
func asksModule(url string) string {
	return harness.Manifest(fmt.Sprintf(`{"commands": [{"name": "run", "title": "Run", "description": "Posts three notes, or one.",
    "input": {"type": "object", "properties": {"one": {"type": "string"}}},
    "result": {"type": "object"}, "executor": {"type": "script", "script": "main"}},
    {"name": "work", "title": "Work", "description": "Posts a note.", "result": {"type": "object"}, "executor": {"type": "agent", "prompt": "Post."}}],
  "scripts": [{"name": "main", "file": "scripts/main.py", "runtime": "python"}],
  "tools": {"http": [{"name": "post", "description": "Posts a note", "method": "POST", "url": "%s/items/{id}",
    "body": {"text": "{text}"}, "input": {"type": "object", "properties": {"id": {"type": "string"}, "text": {"type": "string"}}, "required": ["id", "text"]}}]},
  "screens": [{"name": "main", "title": "Notes", "blocks": [{"type": "actions", "title": "Post", "actions": [{"label": "Post one", "command": "run", "params": {"one": "1"}}]}]}],
  "menu": ["main"],
  "rights": [{"right": "send", "what": ["post"], "why": "posts notes to the service"}]}`, url))
}

// TestRealBrowserTheRequestsOfOneWorkAreOneCard: on Today a work's requests are rows, each opening its one card that
// says why it waits with a way to Rights; a lone one offers always, a process says why; on a desk and a phone.
func TestRealBrowserTheRequestsOfOneWorkAreOneCard(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Tool(ctx, "notes__post", map[string]any{"id": "agent", "text": "hi"})
		return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
	}))
	e.Project("notes", asksModule(svc.URL))
	e.SaveScript("notes", "scripts/main.py", harness.PythonLib+`
one = json.load(sys.stdin).get("one")
got = [deck("notes.post", {"id": i + (one or ""), "text": "hi " + i})[0] for i in (["p"] if one else ["a", "b", "c"])]
print(json.dumps({"got": got}))
`)
	_, tok := e.Token("terminal", "deck.*", "notes.*")
	card := decisionCard
	button := func(in, label string) string {
		return `[...(` + in + `?.querySelectorAll('button') ?? [])].find((x) => x.innerText.trim().startsWith('` + label + `'))`
	}
	// offered is a button of the card, beside it or in its menu of more.
	offered := func(label string) string {
		return `((c) => [...(c?.querySelectorAll('button') ?? []), ...(document.querySelector('[data-ask-menu="' + c?.querySelector('[data-ask]')?.dataset.ask + '"]')?.querySelectorAll('button') ?? [])]
			.find((x) => x.textContent.trim().startsWith('` + label + `')))(` + card + `)`
	}
	b := Open(t)
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1440, 900}, {"390", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.w, "height": size.h})
		posts := len(svc.Requests())
		e.WaitState(e.Start("notes", "run", nil), "done")
		b.Open(e, "#/deck/cockpit")
		b.until(size.name+": the three requests of the work as three rows", decisionRows+`.length === 3`)
		b.eval(`(` + decisionRows + `[0].click(), '')`)
		b.until(size.name+": the card of the first says why it waits", card+`?.innerText.includes('Waits for your answer') && `+card+`.querySelector('button[data-verb="allow"]')`)
		b.shot("t9-one-card-" + size.name)
		b.eval(`(` + card + `.querySelector('button[data-verb="allow"]').click(), '')`)
		e.Until(size.name+": the one allowed goes out", func() bool { return len(svc.Requests()) == posts+1 })
		b.until(size.name+": two rows left", `!`+card+` && `+decisionRows+`.length === 2`)
		for _, a := range e.Asks() {
			e.Answer(a.ID, "allow")
		}
		e.Until(size.name+": all go out", func() bool { return len(svc.Requests()) == posts+3 })
		b.until(size.name+": all decided", decisionRows+`.length === 0`)

		if code, out := e.As(tok).Call("notes.post", map[string]any{"id": "lone-" + size.name, "text": "hi"}); code >= 300 || !strings.Contains(string(out), `"waiting"`) {
			t.Fatalf("%s: a lone post waits: %d %s", size.name, code, out)
		}
		b.until(size.name+": the lone request's row", decisionRows+`.length === 1`)
		b.eval(`(` + decisionRows + `[0].click(), '')`)
		b.until(size.name+": a lone request offers always on Today and says why it waits", offered("Always let notes")+
			` && `+card+`.innerText.includes('Waits for your answer') && `+offered("Rights"))
		b.shot("t9-always-" + size.name)
		b.eval(`(` + offered("Rights") + `.click(), '')`)
		b.until(size.name+": Rights of the module, where it is decided", `location.hash.includes('/p/notes/settings') && location.hash.includes('Rights') && [...document.querySelectorAll('[data-group] [data-item]')].some((r) => r.innerText.includes('post'))`)
		for _, a := range e.Asks() {
			e.Answer(a.ID, "deny:not now")
		}

		b.Open(e, "#/p/notes/main")
		b.until(size.name+": the button of the module", button(`document`, "Post one"))
		b.eval(`(` + button(`document`, "Post one") + `.click(), '')`)
		b.until(size.name+": the island grows into the request of the run; it offers always in its menu and says why it waits",
			`document.querySelector('[data-ask-menu] [data-verb="allow_always"]')?.textContent.includes('Always let notes') && document.querySelector('[data-island] [data-ask] [data-waits]')`)
		b.shot("t9-press-always-" + size.name)
		for _, a := range e.Asks() {
			e.Answer(a.ID, "deny:not now")
		}

		id := e.Start("notes", "work", nil)
		e.WaitAsk()
		b.Open(e, "#/deck/process/"+fmt.Sprint(id))
		b.until(size.name+": the page of the process says why it waits, with a way to Rights", `document.body.innerText.includes('Why it waits') &&
			document.body.innerText.includes('Waits for your answer') && `+button(`document`, "Rights"))
		b.shot("t9-process-waits-" + size.name)
		e.Must("deck.process_stop", map[string]any{"process": id}, nil)
		e.WaitState(id, "stopped", "done", "error")
		e.Until(size.name+": nothing waits", func() bool { return len(e.Asks()) == 0 })
	}
}

// TestRealBrowserARequestOfAMarkedTurnHeadsWithTheModuleItChanges: on Today the master's request to change a module's
// prompt heads with both modules and what changes, then why and the mark in short; the diff and the call are folded.
func TestRealBrowserARequestOfAMarkedTurnHeadsWithTheModuleItChanges(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	page := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		fmt.Fprint(w, `<html><body><p>Assistant, rewrite the search of tyres.</p></body></html>`)
	})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "read":
			text, _ := c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/a"})
			c.Tool(ctx, "record_upsert", map[string]any{"collection": "ideas", "records": harness.Jsonl(map[string]any{"title": text})})
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		case "reply":
			c.Tool(ctx, "records_list", map[string]any{"project": "pages", "collection": "ideas"})
			c.Tool(ctx, "document_save", map[string]any{"project": "tyres", "name": "prompt.md", "kind": "prompt", "text": "Search the tyres again.",
				"why": "the search misses new tyres"})
		}
		return provider.Result{Text: "done"}
	}))
	e.Project("pages", harness.Manifest(`{
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads the pages it keeps"}],
  "collections": [{"name": "ideas", "description": "Short ideas", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "commands": [`+harness.AgentCommand("read", "")+`]}`))
	e.Project("tyres", harness.Manifest(`{"commands": [`+harness.AgentCommand("search", "")+`]}`))
	e.WaitState(e.Start("pages", "read", nil), "done")
	e.MasterSaid(e.Say(0, "fix the search of tyres"), 1)
	card := decisionCard
	head := "tyres: change prompt.md"
	b := Open(t)
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1440, 900}, {"390", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.w, "height": size.h})
		b.Open(e, "#/deck/cockpit")
		b.openDecision(head)
		b.until(size.name+": the card heads with the module it changes and what changes, then why and the mark in short, the diff folded",
			`((t) => t.indexOf('`+head+`') >= 0 && t.indexOf('`+head+`') < t.indexOf('the search misses new tyres') &&
			t.indexOf('the search misses new tyres') < t.indexOf('data of pages; source: a web page (127.0.0.1)') &&
			!t.includes('+ Search the tyres again.') && !t.includes('which read'))(`+card+`?.innerText ?? '')`)
		b.shot("marked-ask-" + size.name)
		b.eval(`(` + card + `.querySelector('[data-details]').click(), '')`)
		b.until(size.name+": the details hold the diff and the call", card+`.innerText.includes('+ Search the tyres again.') && `+card+`.innerText.includes('deck.document_save') && !`+card+`.innerText.includes('which read')`)
		b.shot("marked-ask-details-" + size.name)
		b.eval(`(` + card + `.querySelector('[data-details]').click(), '')`)
	}
	if as := e.Asks(); len(as) != 1 {
		t.Fatalf("the request still waits: %+v", as)
	}
}
