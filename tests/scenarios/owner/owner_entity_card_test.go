package owner

import (
	"fmt"
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestAnEntityRowCarriesItsRoles: spec: SCR-045, DSCR-040. A list of the entity look gives each row its main button
// first, then the roles rename, off and remove in that order, then the rest, every label sent by the server.
func TestAnEntityRowCarriesItsRoles(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithCLI(harness.NewCLI(t)))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	e.Must("deck.account_switch", map[string]any{"name": "router", "off": true}, nil)

	b := e.View("", "settings", map[string]any{"tab": "Models"}).Block("Models, where they come from")
	if b.Fields["entity"] != true {
		t.Fatalf("the accounts are drawn in the entity look: %+v", b.Fields)
	}
	items := harness.BlockData[[]harness.ListItem](t, b.Data["items"])
	for _, name := range []string{"claude-code", "router"} {
		i := slices.IndexFunc(items, func(it harness.ListItem) bool { return fmt.Sprint(it.ID) == name })
		if i < 0 {
			t.Fatalf("the account %s has its card: %+v", name, items)
		}
		acts := items[i].Actions
		var roles []string
		for j, a := range acts {
			if a["label"] == nil || a["label"] == "" {
				t.Fatalf("every button of %s has the label the server gives: %+v", name, a)
			}
			if a["primary"] == true && j > 0 {
				t.Fatalf("the main button of %s comes first: %+v", name, acts)
			}
			if r, _ := a["role"].(string); r == "rename" || r == "off" || r == "remove" {
				roles = append(roles, r)
			}
		}
		if !slices.Equal(roles, []string{"rename", "off", "remove"}) {
			t.Fatalf("the card of %s holds rename, off and remove once each: %v", name, roles)
		}
		first := 0
		if acts[0]["primary"] == true {
			first = 1
		}
		for j, want := range roles {
			if acts[first+j]["role"] != want {
				t.Fatalf("on the card of %s rename, off and remove follow its main button in that order: %+v", name, acts)
			}
		}
	}
	signIn := harness.Verb(t, items[slices.IndexFunc(items, func(it harness.ListItem) bool { return it.ID == "claude-code" })].Actions, "sign_in")
	if signIn["primary"] != true {
		t.Fatalf("a login not signed in has Sign in as its main button: %+v", signIn)
	}
	off := harness.Verb(t, items[slices.IndexFunc(items, func(it harness.ListItem) bool { return it.ID == "router" })].Actions, "turn_on")
	if off["role"] != "off" {
		t.Fatalf("an account turned off is turned on where it was turned off: %+v", off)
	}
}
