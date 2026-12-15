package owner

import (
	"encoding/json"
	"testing"

	"deck2/tests/harness"
)

// TestTodayKeepsTheIconOfASignInInEveryLanguage: the row of a sign-in on Today names the key icon in Russian as in
// English; an icon's name is never translated. spec: SCR-023
func TestTodayKeepsTheIconOfASignInInEveryLanguage(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "nologin.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	e.Must("deck.project_create", map[string]any{"name": "other", "manifest": harness.Declared(harness.OnLogin(harness.PlainManifest))}, nil)
	e.Grant("other", "login", "claude-code")
	e.WaitState(e.Start("other", "work", nil), "waiting:sign_in")
	for _, lang := range []string{"en", "ru"} {
		var items []struct{ Title, Icon string }
		_ = json.Unmarshal(e.ScreenBlock("", "cockpit", "Decisions", map[string]any{"lang": lang})["items"], &items)
		if len(items) != 1 || items[0].Icon != "key" {
			t.Errorf("the sign-in row in %s names the key icon: %+v", lang, items)
		}
	}
}
