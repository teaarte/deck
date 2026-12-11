package chat

import (
	"fmt"
	"testing"

	"deck2/tests/harness"
)

// TestAnEmptyChatLeadsToAccessWhileNoModelCanAnswer: chat_get of a topic with no message gives the line of access
// and its button while no agent works; a topic with a message, or an agent that works, gives none. spec: DSCR-019
func TestAnEmptyChatLeadsToAccessWhileNoModelCanAnswer(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	type view struct {
		Messages []map[string]any
		Access   *struct {
			Title, Text string
			Actions     []map[string]any
		}
	}
	read := func(in map[string]any) view {
		var v view
		e.Must("deck.chat_get", in, &v)
		return v
	}
	if v := read(map[string]any{"topic": "new"}); v.Access != nil {
		t.Fatalf("with an agent that works an empty chat has no line of access: %+v", v.Access)
	}
	var sent struct{ Topic int64 }
	e.Must("deck.chat_send", map[string]any{"text": "hello"}, &sent)
	var models struct {
		Models []struct{ Name, Agent string }
	}
	e.Must("deck.models_list", nil, &models)
	n := 0
	for _, m := range models.Models {
		if m.Agent == "" {
			continue
		}
		// The self-check of an agent of the test says it is signed out.
		e.SQL(`INSERT INTO health (subject, status, error) VALUES (?, 'needs_login', 'not signed in')`, "provider:"+m.Name)
		n++
	}
	v := read(map[string]any{"topic": "new"})
	if n == 0 || v.Access == nil || v.Access.Title != "No model can work as an agent yet" || v.Access.Text != "Sign in to an agent's CLI or add a key of a model API" ||
		len(v.Access.Actions) == 0 || v.Access.Actions[len(v.Access.Actions)-1]["screen"] != "settings" ||
		v.Access.Actions[len(v.Access.Actions)-1]["label"] != "Add an API key" {
		t.Fatalf("an empty chat leads to an account while no agent of %d works: %+v", n, v.Access)
	}
	if v := read(map[string]any{"topic": fmt.Sprint(sent.Topic)}); len(v.Messages) == 0 || v.Access != nil {
		t.Fatalf("a topic with a message has no line of access: %d messages, %+v", len(v.Messages), v.Access)
	}
}
