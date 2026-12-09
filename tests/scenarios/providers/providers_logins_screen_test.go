package providers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"deck2/tests/harness"
)

// TestTheOwnerAddsASecondLoginInSettings: the wizard of an account in Settings → Models adds another login; the new
// login shows it needs a sign-in, and its cards and Waiting for you sign in to it.
func TestTheOwnerAddsASecondLoginInSettings(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	nologin, err := os.ReadFile(harness.Testdata("claude/nologin.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	// A CLI with no sign-in of deck's answers that it needs one.
	if err := os.WriteFile(filepath.Join(c.Dir, "stream.login."), nologin, 0o644); err != nil {
		t.Fatal(err)
	}
	e := harness.New(t, harness.WithCLI(c))
	at, _ := json.Marshal(map[string]any{"adding": "claude-code", "account": "claude-code-2"})
	step := map[string]any{"dialog": "account", "tab": "Models", "params": string(at)}
	add := e.Button("", "settings", step, "deck.connection_set", nil)
	if p := add["params"].(map[string]any); p["api"] != "cli" || p["agent"] != "claude-code" || p["name"] != "claude-code-2" || len(p) != 3 {
		t.Fatalf("the wizard adds a login by its CLI and name alone: %v", add)
	}
	in := add["params"].(map[string]any)
	if code, out := e.Press(add); code != 200 {
		t.Fatalf("Add the account adds the login: %d %s", code, out)
	}
	e.WaitHealth("provider:claude-code-2", "needs_login")
	e.Refused("deck.connection_set", in, 422, "already there")

	e.Project("plain", harness.Declare(harness.PlainManifest, bothLogins))
	e.UseModels("plain.work", "claude-code-2")
	var list struct {
		Waits  []struct{ Kind, Agent string }
		Models []struct{ Name, Login string }
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	for _, m := range list.Models {
		if m.Name == "claude-code-2" && m.Login != "claude-code-2" || m.Name == "claude-code" && m.Login != "claude-code" {
			t.Fatalf("a model on a login names the login its card signs in to: %+v", m)
		}
	}
	waits := false
	for _, w := range list.Waits {
		waits = waits || w.Kind == "sign_in" && w.Agent == "claude-code-2"
	}
	if !waits {
		t.Fatalf("Waiting for you asks to sign in to the login its work goes to: %+v", list.Waits)
	}
	var l harness.SignInRow
	code, out := e.Press(e.Button("", "settings", map[string]any{"tab": "Models", "dialog": "signin", "params": `{"login": "claude-code-2"}`}, "deck.agent_login", map[string]any{"provider": "claude-code-2"}))
	if err := json.Unmarshal(out, &l); code != 200 || err != nil || !l.Paste || l.URL == "" {
		t.Fatalf("Sign in on the login starts the sign-in of the login: %d %s", code, out)
	}
	if code, out := e.Press(e.Button("", "settings", nil, "deck.connection_delete", map[string]any{"name": "claude-code-2"})); code != 200 {
		t.Fatalf("Remove on the card of the login removes it: %d %s", code, out)
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	for _, m := range list.Models {
		if m.Name == "claude-code-2" {
			t.Fatalf("the login is gone: %+v", list.Models)
		}
	}
}
