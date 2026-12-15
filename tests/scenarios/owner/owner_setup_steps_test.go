package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestTheIslandLeadsTheSetupStepByStep: an empty deck's island offers one step at a time: a model (a CLI's subscription
// or a key, each opening Add an account), a talk with Deki that a failed turn keeps, a first module, then none.
func TestTheIslandLeadsTheSetupStepByStep(t *testing.T) {
	t.Parallel()
	// spec: SCR-036, MST-032, DSCR-032, DMST-027
	var broken atomic.Bool
	broken.Store(true)
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result {
		if broken.Load() {
			return provider.Fail(fault.TaskFailed, "the model is down")
		}
		return provider.Result{Text: "Hello, I am Deki."}
	}), harness.WithCLI(harness.NewCLI(t)))
	// Deki talks on the test's agent, not on the CLI that stands for one deck finds.
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "master", "command": "reply", "models": []string{"fake"}}, nil)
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
	var sent struct{ Topic int64 }
	e.Must("deck.chat_send", s[0].Actions[0]["params"], &sent)
	e.Until("Deki's turn to fail", func() bool {
		for _, m := range e.ChatMessages(sent.Topic) {
			if m.Reply != nil && m.Reply.Cut != nil {
				return true
			}
		}
		return false
	})
	if s := steps(e.In("")); len(s) != 1 || s[0].Kind != "setup" {
		t.Fatalf("a talk whose turn failed keeps the step: %+v", s)
	}

	broken.Store(false)
	e.Say(sent.Topic, "Again, please")
	e.Until("the step after Deki answered", func() bool {
		var start []step
		e.Must("deck.today_start_list", nil, &start)
		return len(start) == 1 && start[0].Kind == "module"
	})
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
