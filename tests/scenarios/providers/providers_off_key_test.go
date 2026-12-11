package providers

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAKeyAccountTurnedOffTakesNoCall: a key account the owner turns off spends nothing: a call naming its model or
// connection is refused, model_call and a script's call by role go to the next model. spec: MDL-045, DMDL-029
func TestAKeyAccountTurnedOffTakesNoCall(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	e := harness.New(t)
	for _, c := range []string{"first", "second"} {
		e.Must("deck.connection_set", map[string]any{"name": c, "api": "openai", "url": api.URL + "/v1", "key": "k-" + c}, nil)
		e.Must("deck.model_set", map[string]any{"connection": c, "model": "m", "kind": "text", "name": c + "-m"}, nil)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"first-m", "second-m"}}, nil)
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "",
		`, "rights": [{"right": "money", "what": ["first", "second", "@text"], "why": "calls models"}]`)))
	e.SaveScript("films", "scripts/main.py", modelScript)
	e.Must("deck.account_switch", map[string]any{"name": "first", "off": true}, nil)
	spent := func(key string) int {
		n := 0
		for _, c := range api.Calls() {
			if c.Path == "/v1/chat/completions" && strings.Contains(c.Auth, key) {
				n++
			}
		}
		return n
	}
	before := spent("k-first")

	e.Refused("deck.model_call", map[string]any{"kind": "text", "model": "first-m", "prompt": "hi"}, 403, "first-m on connection first is turned off")
	e.Must("deck.model_call", map[string]any{"kind": "text", "prompt": "hi"}, nil)
	script := func(key, body string) map[string]any {
		t.Helper()
		got := e.WaitState(e.Start("films", "media", map[string]any{"key": key, "other": body}), "done", "error")
		var out map[string]any
		if got.State != "done" || json.Unmarshal(got.Result, &out) != nil {
			t.Fatalf("the script ran: %+v %+v", got, e.Fault(got.ID))
		}
		return out
	}
	if out := script("first/chat/completions", `{"model": "m", "messages": []}`); out["status"] == 200.0 ||
		!strings.Contains(out["answer"].(string), "turned off") {
		t.Fatalf("a script's call on the connection turned off is refused: %+v", out)
	}
	if out := script("@/chat/completions", `{"model": "@text", "messages": []}`); out["status"] != 200.0 {
		t.Fatalf("a script's call by role goes to the next model: %+v", out)
	}
	if n := spent("k-first"); n != before || spent("k-second") < 2 {
		t.Fatalf("the account turned off takes no call, the next takes both: first %d (was %d), second %d", n, before, spent("k-second"))
	}
}

// TestAModuleOverItsBudgetOnFreeModelsIsRefusedNotAsked: an agent's call of a free model past its module's daily
// budget is refused for the budget; no ask of money opens. spec: MDL-051, MDL-041
func TestAModuleOverItsBudgetOnFreeModelsIsRefusedNotAsked(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	var mu sync.Mutex
	var answers []string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		for range 2 {
			out, _ := c.Tool(ctx, "model_call", map[string]any{"kind": "text", "prompt": "hi", "why": "a test"})
			mu.Lock()
			answers = append(answers, out)
			mu.Unlock()
		}
		return provider.Result{Text: "done"}
	}))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": api.URL + "/v1", "key": "k-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "f:free", "name": "free", "kind": "text", "free": true}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"free"}}, nil)
	e.Project("writer", harness.Manifest(`{"rights": [{"right": "money", "what": ["@text"], "why": "writes with a model"}],
	  "commands": [{"name": "write", "title": "Write", "description": "Writes.", "executor": {"type": "agent", "prompt": "Write."}}]}`))
	// One answer of the fake API is 220 tokens.
	e.Must("deck.setting_set", map[string]any{"name": "budget_tokens", "value": "100", "project": "writer"}, nil)
	e.Start("writer", "write", map[string]any{})
	e.Until("the turn made its two calls", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(answers) == 2
	})
	mu.Lock()
	first, second := answers[0], answers[1]
	mu.Unlock()
	if strings.Contains(first, "daily budget") || !strings.Contains(second, "writer spent its daily budget") {
		t.Fatalf("the call past the budget is refused for it: %q, %q", first, second)
	}
	if asks := e.Asks(); len(asks) != 0 {
		t.Fatalf("no ask of money opens past the budget: %+v", asks)
	}
}
