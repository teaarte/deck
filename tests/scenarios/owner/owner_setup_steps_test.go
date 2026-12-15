package owner

import (
	"encoding/json"
	"fmt"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestTheIslandLeadsTheSetupStepByStep: an empty deck's island offers one step at a time: a model, by a subscription or
// a key that each open Add an account; with a model that works, a talk with Deki; after a talk, a first module; then none.
func TestTheIslandLeadsTheSetupStepByStep(t *testing.T) {
	t.Parallel()
	// spec: SCR-036, MST-032, DSCR-032, DMST-027
	e := harness.New(t)
	type step struct {
		Kind, Title string
		Actions     []map[string]any
	}
	steps := func(c harness.Client) []step {
		t.Helper()
		var m map[string]json.RawMessage
		c.Must("deck.widget_get", map[string]any{"widget": "island"}, &m)
		var got []step
		if err := json.Unmarshal(harness.ChatParts(t, m)["today"], &got); err != nil {
			t.Fatalf("the island gives the step of the setup: %v %s", err, m["data"])
		}
		var start []step
		c.Must("deck.today_start_list", nil, &start)
		if len(got) != len(start) || len(got) > 1 || len(got) == 1 && (got[0].Kind != start[0].Kind || got[0].Title != start[0].Title) {
			t.Fatalf("the island's step is the one Today starts with, one at a time: %+v %+v", got, start)
		}
		return got
	}
	var models struct {
		Models []struct{ Name, Agent string }
	}
	e.Must("deck.models_list", nil, &models)
	for _, m := range models.Models {
		if m.Agent != "" {
			// The self-check of each agent of the test says what a CLI signed out says.
			e.SQL(`INSERT INTO health (subject, status, error) VALUES (?, 'needs_login', 'not signed in')`, "provider:"+m.Name)
		}
	}
	s := steps(e.In(""))
	if len(s) != 1 || s[0].Kind != "access" || len(s[0].Actions) != 2 || s[0].Actions[0]["label"] != "Connect a subscription" || s[0].Actions[1]["label"] != "Add an API key" {
		t.Fatalf("an empty deck's first step is a model, by a subscription or a key: %+v", s)
	}
	for _, a := range s[0].Actions {
		if a["screen"] != "settings" || fmt.Sprint(a["params"]) != "map[dialog:account tab:Models]" {
			t.Fatalf("each button of the model's step opens Add an account: %+v", a)
		}
	}
	if ru := steps(e.In("ru")); ru[0].Actions[0]["label"] != words.In("ru")["Connect a subscription"] || ru[0].Actions[0]["label"] == "" {
		t.Fatalf("the step speaks the owner's language: %+v", ru)
	}

	// The self-checks of the agents say they work again.
	e.SQL(`DELETE FROM health WHERE subject LIKE 'provider:%'`)
	s = steps(e.In(""))
	if len(s) != 1 || s[0].Kind != "setup" || len(s[0].Actions) != 1 || s[0].Actions[0]["command"] != "deck.chat_send" || s[0].Actions[0]["chat"] != true {
		t.Fatalf("with a model that works the step is a talk with Deki: %+v", s)
	}
	e.Must("deck.chat_send", s[0].Actions[0]["params"], nil)

	s = steps(e.In(""))
	if len(s) != 1 || s[0].Kind != "module" || s[0].Title != "Set up a first module" || len(s[0].Actions) != 1 || s[0].Actions[0]["screen"] != "cockpit" {
		t.Fatalf("after a talk the step is a first module, opening Today's modules to start with: %+v", s)
	}
	if ru := steps(e.In("ru")); ru[0].Title != words.In("ru")["Set up a first module"] || ru[0].Title == "" {
		t.Fatalf("the step speaks the owner's language: %+v", ru)
	}

	e.Project("notes", harness.ScriptManifest("go", "", ""))
	if s := steps(e.In("")); len(s) != 0 {
		t.Fatalf("a module set up ends the steps: %+v", s)
	}
}
