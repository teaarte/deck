package modules

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// pressTools are the extra members of a module whose button lets through calls: peek reads with the module's key,
// notify sends with no key, and its models of text spend money.
func pressTools(url, buttons string) string {
	return harness.ScriptManifest("main", "", `, "tools": {"http": [
    {"name": "peek", "description": "Reads the account", "method": "GET", "url": "`+url+`/peek", "headers": {"X-Key": "$secret.svc"},
     "input": {"type": "object", "properties": {}}},
    {"name": "notify", "description": "Notifies", "method": "POST", "url": "`+url+`/notify", "body": {"to": "{to}"},
     "input": {"type": "object", "properties": {"to": {"type": "string"}}, "required": ["to"]}}]},
  "rights": [{"right": "money", "what": ["@text"], "why": "asks a model"}, {"right": "data", "what": ["peek"], "why": "reads the account"},
    {"right": "send", "what": ["notify"], "why": "notifies"}],
  "screens": [{"name": "main", "title": "Items", "blocks": [{"type": "table", "title": "Items", "source": {"collection": "items"},
    "columns": [{"label": "Name", "bind": "name"}], "actions": [`+buttons+`]}]}], "menu": ["main"]`)
}

// pressOf is a button that runs main to make one call of method with form, letting through allows; kind tells the
// buttons apart.
func pressOf(kind, method, form, allows string) string {
	f, _ := json.Marshal(form)
	return `{"label": "` + kind + `", "command": "main", "params": {"type": "` + kind + `", "method": "` + method + `", "form": ` + string(f) + `},
      "allows": [` + allows + `]}`
}

// pressed presses the button of kind and gives the end of the run it started.
func pressed(t *testing.T, e *harness.Env, kind string) string {
	t.Helper()
	code, out := e.Press(e.RowAction("shop", "main", "shop.main", map[string]any{"type": kind}))
	var run struct{ Process int64 }
	_ = json.Unmarshal(out, &run)
	if code != 200 || run.Process == 0 {
		t.Fatalf("the press of %s starts main: %d %s", kind, code, out)
	}
	return string(e.WaitState(run.Process, "done", "error").Result)
}

// asked is how many asks wait for the owner.
func asked(e *harness.Env) int {
	var asks []harness.Ask
	e.Must("deck.asks_list", nil, &asks)
	return len(asks)
}

// TestAPressDoesNotPayOrReadTheModulesKey: a press stands for no call that spends money or carries the module's key:
// such a call waits for the owner. A button that lets a keyed tool through is refused on save and warned of on read.
func TestAPressDoesNotPayOrReadTheModulesKey(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"ok": true}`) })
	models := harness.NewModels(t, nil).Chat(func(int, harness.ChatRequest) harness.ChatReply { return harness.TextReply("hi") })
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "paid", "api": "openai", "url": models.URL + "/v1", "key": "k"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "paid", "model": "m", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"paid/m"}}, nil)
	pay := pressOf("pay", "deck.model_call", `{"kind": "text", "prompt": "hi"}`, `{"command": "deck.model_call", "params": {"kind": "text", "prompt": "hi"}}`)
	stored := pressTools(svc.URL, pay+", "+pressOf("peek", "shop.peek", `{}`, `{"command": "peek"}`))
	e.Refused("deck.project_create", map[string]any{"name": "shop", "manifest": stored}, 422, "a press never stands for peek")
	var p struct{ ID int64 }
	e.Must("deck.project_create", map[string]any{"name": "shop", "manifest": pressTools(svc.URL, pay)}, &p)
	e.Names[p.ID] = "shop"
	e.Secret("shop", "svc", "k")
	// Enabling gave the module's own service always: the press is the only yes left to it.
	e.Must("deck.right_set", map[string]any{"project": "shop", "right": "data", "subject": "peek", "answer": "revoke"}, nil)
	e.SaveScript("shop", "scripts/main.py", harness.PressScript)
	// A button an older deck saved, before a press stood for no key.
	e.PlantRevision("shop", "manifest.json", stored)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "shop"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "a press never stands for peek") }) {
		t.Fatalf("a stored button that lets a keyed tool through is a warning on read: %v", read.Warnings)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "shop", "collection": "items", "records": `{"name": "a"}`}, nil)

	if out := pressed(t, e, "pay"); !strings.Contains(out, "waiting") || len(models.Chats()) != 0 || asked(e) != 1 {
		t.Fatalf("a press pays nothing: the call waits for the owner: %s, %d model calls, %d asks", out, len(models.Chats()), asked(e))
	}
	if out := pressed(t, e, "peek"); !strings.Contains(out, "waiting") || len(svc.To("/peek")) != 0 || asked(e) != 2 {
		t.Fatalf("a press sends no key of the module: the call waits for the owner: %s, %d requests, %d asks", out, len(svc.To("/peek")), asked(e))
	}
}

// TestAPressDoesNotStandForAKeyedMCPServer: a tool of the module's MCP server that gets a key waits for the owner
// on a press, as a keyed HTTP tool does; a button that lets it through is refused on save and warned of on read.
func TestAPressDoesNotStandForAKeyedMCPServer(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	keyed := func(buttons string) string {
		return harness.ScriptManifest("main", "", fmt.Sprintf(`, "tools": {"mcp": {"servers": {"fake": {"command": %q,
    "env": {"DECK_FAKE_MCP": "project", "TOKEN": "$secret.svc"}, "toolFilter": ["send"]}}}},
  "rights": [{"right": "send", "what": ["fake.send"], "why": "sends messages"}],
  "screens": [{"name": "main", "title": "Items", "blocks": [{"type": "table", "title": "Items", "source": {"collection": "items"},
    "columns": [{"label": "Name", "bind": "name"}], "actions": [%s]}]}], "menu": ["main"]`, harness.Fakes, buttons))
	}
	send := pressOf("send", "shop.fake.send", `{"to": "a"}`, `{"command": "fake.send", "params": {"to": "a"}}`)
	e.Refused("deck.project_create", map[string]any{"name": "shop", "manifest": keyed(send)}, 422, "a press never stands for fake.send")
	var p struct{ ID int64 }
	e.Must("deck.project_create", map[string]any{"name": "shop", "manifest": keyed("")}, &p)
	e.Names[p.ID] = "shop"
	e.Secret("shop", "svc", "k")
	e.SaveScript("shop", "scripts/main.py", harness.PressScript)
	// A button an older deck saved, before a press stood for no keyed MCP server.
	e.PlantRevision("shop", "manifest.json", keyed(send))
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "shop"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "a press never stands for fake.send") }) {
		t.Fatalf("a stored button that lets a keyed MCP tool through is a warning on read: %v", read.Warnings)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "shop", "collection": "items", "records": `{"name": "a"}`}, nil)
	if out := pressed(t, e, "send"); !strings.Contains(out, "waiting") || asked(e) != 1 {
		t.Fatalf("a press sends nothing through a keyed MCP server: the call waits for the owner: %s, %d asks", out, asked(e))
	}
}

// TestAPressWithValuesOfTheRowWaitsForTheAsk: an outward call a button lets through goes at once with the values its
// manifest writes; the same call with a value the row gives waits for the owner's ask.
func TestAPressWithValuesOfTheRowWaitsForTheAsk(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"ok": true}`) })
	e := harness.New(t)
	buttons := pressOf("literal", "shop.notify", `{"to": "a"}`, `{"command": "notify", "params": {"to": "a"}}`) + ", " +
		pressOf("row", "shop.notify", `{"to": "a"}`, `{"command": "notify", "params": {"to": "=name"}}`)
	e.Project("shop", pressTools(svc.URL, buttons))
	e.SaveScript("shop", "scripts/main.py", harness.PressScript)
	e.Must("deck.record_upsert", map[string]any{"project": "shop", "collection": "items", "records": `{"name": "a"}`}, nil)

	if out := pressed(t, e, "literal"); strings.Contains(out, "waiting") || len(svc.To("/notify")) != 1 || asked(e) != 0 {
		t.Fatalf("the values the manifest writes go by the press: %s, %d requests, %d asks", out, len(svc.To("/notify")), asked(e))
	}
	if out := pressed(t, e, "row"); !strings.Contains(out, "waiting") || len(svc.To("/notify")) != 1 || asked(e) != 1 {
		t.Fatalf("a value the row gives waits for the owner's ask: %s, %d requests, %d asks", out, len(svc.To("/notify")), asked(e))
	}
	var asks []harness.Ask
	e.Must("deck.asks_list", nil, &asks)
	e.Must("deck.ask_answer", map[string]any{"ask": asks[0].ID, "answer": "allow"}, nil)
	if n := len(svc.To("/notify")); n != 2 {
		t.Fatalf("the owner's yes makes the call: %d requests", n)
	}
}
