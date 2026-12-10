package owner

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestModelsSettingsAreAccountsAndModels: spec: MDL-045, SCR-031, DMDL-029, DSCR-027. Models is two tabs: Accounts by
// kind, each signing in in its dialog, and All models naming their account; a known provider's key is the key alone.
func TestModelsSettingsAreAccountsAndModels(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	e := harness.New(t, harness.WithCLI(c))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "box", "api": "openai", "url": "http://127.0.0.1:11434/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "some/model", "kind": "text"}, nil)

	v := e.View("", "settings", map[string]any{"tab": "Models"})
	if v.Find("Sign in to agents") != nil || v.Find("Who does what") != nil {
		t.Fatal("Models has no table of sign-ins and no list of every module's work")
	}
	var inner []string
	for _, tab := range v.Tabs() {
		if tab.Key != "Models" {
			continue
		}
		for _, b := range tab.Blocks {
			for _, sub := range b.Tabs {
				inner = append(inner, sub.Key)
			}
		}
	}
	if !slices.Equal(inner, []string{"Accounts", "All models"}) {
		t.Fatalf("Models is two tabs, Accounts and All models: %v", inner)
	}

	accounts := map[string]harness.ListItem{}
	for _, it := range harness.BlockData[[]harness.ListItem](t, e.View("", "settings", map[string]any{"tab": "Models", "sub": "Accounts"}).Block("Accounts").Data["items"]) {
		accounts[it.Title] = it
	}
	for title, group := range map[string]string{"claude-code": "Claude Code", "router": "Model APIs", "box": "Model APIs"} {
		if accounts[title].Group != group {
			t.Fatalf("the card of %s stands under %q: %+v", title, group, accounts)
		}
	}
	signIn := harness.Verb(t, accounts["claude-code"].Actions, "sign_in")
	if params, _ := signIn["params"].(map[string]any); signIn["screen"] != "settings" || params["dialog"] != "signin" || params["login"] != "claude-code" {
		t.Fatalf("Sign in on a subscription's card opens its sign-in there: %+v", signIn)
	}

	at, _ := json.Marshal(map[string]any{"login": "claude-code"})
	dialog := map[string]any{"tab": "Models", "sub": "Accounts", "dialog": "signin", "params": string(at)}
	one := harness.BlockData[[]harness.ListItem](t, e.Read("", "settings", dialog).Block("The account").Data["items"])
	if len(one) != 1 || one[0].Title != "claude-code" {
		t.Fatalf("the sign-in dialog holds its one account: %+v", one)
	}
	e.Press(e.Button("", "settings", dialog, "deck.agent_login", map[string]any{"provider": "claude-code"}))
	e.Until("the link of the sign-in in its dialog", func() bool {
		rows := harness.BlockData[[]harness.ScreenRow](t, e.Read("", "settings", dialog).Block("The link and the code").Data["rows"])
		return len(rows) == 1 && strings.HasPrefix(fmt.Sprint(rows[0].Cells[0]), "http")
	})

	models := harness.BlockData[[]harness.ListItem](t, e.View("", "settings", map[string]any{"tab": "Models", "sub": "All models"}).Block("Models").Data["items"])
	if it := harness.FindItem(t, models, "router/some/model"); !strings.HasPrefix(it.Text, "router") {
		t.Fatalf("a model's card names the account it works through: %+v", it)
	}

	var list struct {
		Adds []struct{ Name, URL, API string }
	}
	e.Must("deck.models_list", nil, &list)
	var router map[string]any
	for _, a := range list.Adds {
		if a.URL == "https://openrouter.ai/api/v1" {
			router = map[string]any{"create": "key", "name": a.Name, "url": a.URL, "api": a.API}
		}
	}
	if router == nil || router["name"] != "openrouter" {
		t.Fatalf("Add an account offers the providers of keys deck knows, each with its next name: %+v", list.Adds)
	}
	p, _ := json.Marshal(router)
	var form harness.FormV
	for _, d := range e.Screen("", "settings", map[string]any{"tab": "Models", "dialog": "key", "params": string(p)}) {
		if strings.Contains(string(d["value"]), `"name":"deck.connection_set"`) {
			form = harness.BlockData[harness.FormV](t, d["value"])
		}
	}
	if len(form.Commands) != 1 || len(form.Commands[0].Input.Properties) != 2 || form.Commands[0].Input.Properties["key"] == nil ||
		form.Commands[0].Input.Properties["title"] == nil {
		t.Fatalf("a key of a known provider asks the key and the name the owner gives it: %+v", form.Commands)
	}
}
