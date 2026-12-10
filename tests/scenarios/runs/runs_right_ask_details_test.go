package runs

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// rightAsk is a request of asks_list with its buttons and how many of them stand in view.
type rightAsk struct {
	ID       int64
	Kind     string
	Headline string
	InView   int `json:"in_view"`
	Actions  []struct {
		Verb    string
		Screen  string
		Project string
		Params  map[string]any
	}
}

// waitRight waits for the open request of a call whose payload or text holds key.
func waitRight(e *harness.Env, key string) rightAsk {
	e.T.Helper()
	var got rightAsk
	e.Until("the request of "+key, func() bool {
		var rows []struct {
			rightAsk
			Payload json.RawMessage
			Text    string
		}
		e.Must("deck.asks_list", nil, &rows)
		for _, r := range rows {
			if r.Kind == "call" && strings.Contains(string(r.Payload)+r.Text, key) {
				got = r.rightAsk
				return true
			}
		}
		return false
	})
	return got
}

// TestARightsAskShowsAlwaysAndDetails: a request of network or money has Allow, No and Always in view and a Details
// press that opens the module's Rights at the dialog of its declared right; a save keeps two. spec: GATE-042, SCR-041
func TestARightsAskShowsAlwaysAndDetails(t *testing.T) {
	t.Parallel()
	agent := strings.Replace(harness.AgentCommand("scout", ""), `"prompt": "Do scout."`,
		`"prompt": "Do scout.", "calls": ["deck.web_fetch", "deck.model_call"]`, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Tool(ctx, "web_fetch", map[string]any{"url": "https://example.com/page"})
		c.Tool(ctx, "model_call", map[string]any{"kind": "text", "prompt": "sum it up"})
		return provider.Result{Text: "done"}
	}))
	e.Must("deck.connection_set", map[string]any{"name": "cloud", "api": "openai", "url": "https://api.example.com/v1", "key": "sk-cloud"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "cloud", "model": "writer-1", "kind": "text", "name": "writer"}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"writer"}}, nil)
	// Created bare: the owner has answered none of its rights yet.
	e.Must("deck.project_create", map[string]any{"name": "scout", "manifest": harness.Manifest(`{"rights": [
    {"right": "network", "who": "agent", "what": ["*"], "why": "browses"},
    {"right": "network", "what": ["*"], "why": "reads pages"},
    {"right": "money", "what": ["@text"], "why": "sums pages up"}],
  "commands": [` + agent + `]}`)}, nil)
	e.Start("scout", "scout", nil)

	weighed := func(r rightAsk, right, subject string) {
		t.Helper()
		if r.InView != 3 || len(r.Actions) < 4 || r.Actions[0].Verb != "allow" || !strings.HasPrefix(r.Actions[1].Verb, "deny") ||
			r.Actions[2].Verb != "allow_always" {
			t.Fatalf("a request of %s has Allow, No and Always in view: %+v", right, r)
		}
		d := r.Actions[3]
		if d.Verb != "details" || d.Screen != "settings" || d.Project != "scout" || d.Params["tab"] != "Rights" ||
			d.Params["dialog"] != "right_details" || d.Params["right"] != right || d.Params["subject"] != subject {
			t.Fatalf("Details of %s opens the module's Rights at the dialog of its right: %+v", right, d)
		}
		for _, a := range r.Actions {
			if a.Verb == "rights" {
				t.Fatalf("Details stands for the press to Rights: %+v", r.Actions)
			}
		}
	}
	begin := waitRight(e, "scout.scout wants to start")
	weighed(begin, "network", "*")
	if !strings.Contains(begin.Headline, "any site") || strings.Contains(begin.Headline, "*") {
		t.Fatalf("the headline says * as any site: %q", begin.Headline)
	}
	e.Answer(begin.ID, "allow")

	page := waitRight(e, "example.com/page")
	weighed(page, "network", "*")
	e.Answer(page.ID, "deny")

	money := waitRight(e, "sum it up")
	weighed(money, "money", "@text")
	e.Answer(money.ID, "deny")

	saves := markedWork(t, func(ctx context.Context, c *harness.Call) {
		savePrompt(ctx, c, "pages", "a.md", "New a.md")
	})
	saves.Say(0, "rewrite pages")
	save := waitRight(saves, "a.md")
	if save.InView != 2 {
		t.Fatalf("a save of a document keeps two buttons in view: %+v", save)
	}
	for _, a := range save.Actions {
		if a.Verb == "details" {
			t.Fatalf("only a right of network, money or data has Details: %+v", save.Actions)
		}
	}
}
