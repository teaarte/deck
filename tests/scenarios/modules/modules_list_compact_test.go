package modules

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestModulesAreACompactListThatOpensSettings: Settings → Modules is a card a module, its name and state in one phrase,
// no mechanics; the whole card opens its settings, its "…" rename, off and remove. spec: SCR-025, SCR-045
func TestModulesAreACompactListThatOpensSettings(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the service is down")
	}))
	e.Project("notes", harness.FilesManifest())
	e.Must("deck.project_create", map[string]any{"name": "mail", "manifest": harness.PostManifest("https://api.example", "")}, nil)
	e.GiveAtUse("mail")
	e.Project("quiet", harness.FilesManifest())
	e.Must("deck.project_pause", map[string]any{"project": "quiet", "paused": true}, nil)
	_, tok := e.Token("terminal", "deck.*")
	if code, out := e.As(tok).Call("deck.project_create", map[string]any{"name": "sketch", "manifest": harness.DraftManifest}); code != 200 {
		t.Fatalf("project_create: %d %s", code, out)
	}
	e.Project("broken", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))
	e.WaitState(e.Start("broken", "work", nil), "error")

	want := map[string]string{"notes": "works", "mail": "waits for you", "quiet": "paused", "sketch": "waits for you", "broken": "failed"}
	var items []harness.ListItem
	e.Until("each module to say its state", func() bool {
		items = harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Modules", nil)["items"])
		for name, state := range want {
			if harness.FindItem(t, items, name).Meta != state {
				return false
			}
		}
		return true
	})
	raw, _ := json.Marshal(items)
	for _, mechanics := range []string{"enabling grants", "asks you the first time", "folders:", `"marks"`, "Pause", "Export", "Delete"} {
		if strings.Contains(string(raw), mechanics) {
			t.Fatalf("a card of a module says no mechanics: %q in %s", mechanics, raw)
		}
	}
	for name := range want {
		it := harness.FindItem(t, items, name)
		if it.Text != "" {
			t.Fatalf("a line of a module is its name and state alone: %+v", it)
		}
		screen := "settings"
		if name == "sketch" {
			screen = "draft"
		}
		var roles []string
		for _, a := range it.Actions[1:] {
			roles = append(roles, harness.EntitySlot(a["verb"]))
		}
		if it.Actions[0]["role"] != "opens" || it.Actions[0]["primary"] != true || it.Actions[0]["screen"] != screen || strings.Join(roles, " ") != "rename off remove" {
			t.Fatalf("the whole card of %s opens its %s, its other buttons rename, off and remove: %+v", name, screen, it.Actions)
		}
		if screen == "settings" && it.Actions[0]["project"] != name {
			t.Fatalf("the line opens the settings of its own module: %+v", it.Actions)
		}
	}
	// Read all closes the failure; the module still fails, as Health says, until a run of it is done.
	e.Must("deck.feed_mark_read", map[string]any{"all": true}, nil)
	items = harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Modules", nil)["items"])
	if got := harness.FindItem(t, items, "broken").Meta; got != "failed" {
		t.Fatalf("a module whose last run failed says failed once its failure is read: %q", got)
	}
	ru := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Modules", map[string]any{"lang": "ru"})["items"])
	if got := harness.FindItem(t, ru, "notes").Meta; got != words.In("ru")["works"] {
		t.Fatalf("the state is said in the owner's language: %q", got)
	}
}

// TestCreateModuleOpensAChatWithDeki: "Create module" is no form of a manifest: its press opens a new chat topic in
// which Deki asks what the module should do. spec: MOD-010
func TestCreateModuleOpensAChatWithDeki(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithProvider(&harness.Fake{Script: func(context.Context, *harness.Call) provider.Result {
		return provider.Result{Text: "What should the module do?"}
	}}))
	for _, extra := range append([]map[string]any{nil}, e.DialogsOf("", "settings")...) {
		for _, d := range e.Screen("", "settings", extra) {
			if strings.Contains(string(d["value"]), `"name":"deck.project_create"`) {
				t.Fatalf("Settings holds no form of deck.project_create: %s", d["value"])
			}
		}
	}
	var head []map[string]any
	_ = json.Unmarshal(e.SettingsBlock("Modules", nil)["head"], &head)
	var create map[string]any
	for _, a := range head {
		if a["label"] == "Create module" {
			create = a
		}
	}
	if create == nil || create["command"] != "deck.chat_send" || create["chat"] != true || create["primary"] != true {
		t.Fatalf("Create module is the one primary button of Modules, which opens the chat: %+v", head)
	}
	code, out := e.Press(create)
	if code != 200 {
		t.Fatalf("the press: %d %s", code, out)
	}
	var sent struct{ Topic int64 }
	if json.Unmarshal(out, &sent) != nil || sent.Topic == 0 {
		t.Fatalf("the press names the topic the client opens: %s", out)
	}
	msgs := e.ChatMessages(sent.Topic)
	if len(msgs) == 0 || msgs[0].Role != "owner" || !strings.Contains(msgs[0].Text, "new module") {
		t.Fatalf("the topic starts with the owner's wish of a new module: %+v", msgs)
	}
	if said := e.MasterSaid(sent.Topic, 1); said[0].Text != "What should the module do?" {
		t.Fatalf("Deki answers in the topic: %+v", said)
	}
}
