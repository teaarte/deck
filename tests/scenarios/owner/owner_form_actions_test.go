package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// formActions is the value of a form cut to its commands with the action of each, and its send.
type formActions struct {
	Commands []struct {
		Name   string         `json:"name"`
		Action map[string]any `json:"action"`
	} `json:"commands"`
	Send map[string]any `json:"send"`
}

// TestAFormGivesEachCommandItsAction: every command of a form, of a module, picked from a list, of deck and the edit
// of a record, comes with the action the form presses, which calls that command with the form's fields.
func TestAFormGivesEachCommandItsAction(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	check := harness.NewCatalogCheck(t)
	e.Project("web", strings.Replace(harness.WebNotes, `{"type": "form", "title": "Score a title", "command": "score"},`,
		`{"type": "form", "title": "Score a title", "command": "score"},
      {"type": "form", "title": "Pick", "source": {"from": "deck.commands_list", "where": "project == 'web'"}},`, 1))
	var recs struct{ IDs []int64 }
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "a"})}, &recs)
	check.View(t, e.Read("web", "main", nil))

	forms := map[string]formActions{}
	for _, at := range []struct{ project, screen string }{{"web", "main"}, {"web", "note"}, {"", "settings"}} {
		params := map[string]any{"record": recs.IDs[0]}
		if at.screen == "settings" {
			params = map[string]any{"tab": "Models", "dialog": "server", "params": `{"create":"server","name":"server"}`}
		}
		for id, d := range e.Screen(at.project, at.screen, params) {
			if raw := d["value"]; strings.Contains(string(raw), `"commands"`) {
				var f formActions
				if err := json.Unmarshal(raw, &f); err == nil && len(f.Commands) > 0 {
					forms[at.screen+"/"+id] = f
				}
			}
		}
	}
	names := map[string]bool{}
	var score map[string]any
	for at, f := range forms {
		for _, c := range f.Commands {
			if c.Action["command"] != c.Name || c.Action["params"] != nil || c.Action["input"] != nil {
				t.Fatalf("the form %s gives %s an action that calls it with the form's fields: %+v", at, c.Name, c.Action)
			}
			names[c.Name] = true
			if len(f.Commands) == 1 && c.Name == "web.score" {
				score = c.Action
			}
		}
	}
	for _, want := range []string{"web.score", "web.touch", "web.tell", "deck.record_update", "deck.connection_set"} {
		if !names[want] {
			t.Fatalf("a form of %s has its action: %v", want, names)
		}
	}
	if f := forms["note/b0"]; f.Send["command"] != "deck.record_update" {
		t.Fatalf("the edit of a record still sends its fields as the JSON of one: %+v", f)
	}

	if score == nil {
		t.Fatal("the form of score has its action")
	}
	var started struct{ Process int64 }
	if code, out := e.Call(score["command"].(string), map[string]any{"title": "x"}); code != 200 || json.Unmarshal(out, &started) != nil || started.Process == 0 {
		t.Fatalf("the action of the score form, pressed with its fields, starts the command: %d %s", code, out)
	}
}
