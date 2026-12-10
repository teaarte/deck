package providers

import (
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestAWorkNamesTheAccountsOfItsChain: each work of models_list names the accounts of its chain in its order, an
// account once however many of its models the chain holds, so an account and a model show what uses them.
func TestAWorkNamesTheAccountsOfItsChain(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	e := harness.New(t, harness.WithCLI(c))
	secondLogin(e, "good-code-2")
	e.Project("chain", harness.Declare(harness.PlainManifest, bothLogins))
	e.UseModels("chain.work", "claude-code-2", "claude-code")
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "ollama", "api": "openai", "url": api.URL + "/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "x", "name": "openrouter/x", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "y", "name": "openrouter/y", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "ollama", "model": "qwen", "name": "ollama/qwen", "kind": "text", "free": true}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"openrouter/x", "ollama/qwen", "openrouter/y"}}, nil)

	var list struct {
		Work []struct {
			Kind, Project, Command, Role string
			Models, Accounts             []string
		}
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	var agent, text bool
	for _, w := range list.Work {
		switch {
		case w.Kind == "command" && w.Project == "chain" && w.Command == "work":
			agent = true
			if !slices.Equal(w.Accounts, []string{"claude-code-2", "claude-code"}) {
				t.Fatalf("an agent work names the logins of its chain in its order: %+v", w)
			}
		case w.Kind == "default" && w.Role == "text":
			text = true
			if !slices.Equal(w.Accounts, []string{"openrouter", "ollama"}) {
				t.Fatalf("a work names each connection of its chain once, in its order: %+v", w)
			}
		}
	}
	if !agent || !text {
		t.Fatalf("models_list has the agent work of chain and the text default: %+v", list.Work)
	}
}
