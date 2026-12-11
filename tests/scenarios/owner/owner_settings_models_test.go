package owner

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/store"
	"deck2/internal/upgrade"
	"deck2/tests/harness"
)

// card is an item of a list as screen_get gives it, with the marks of its models.
type card struct {
	harness.ListItem
	Logos []string `json:"logos"`
}

// TestEveryAccountCardHasTheSameButtons: spec: MDL-045, DMDL-029, SCR-003. Every card has the same buttons; Used by lists
// works opening their modules; a press on the marks lists the models; provider_switch is read as account_switch.
func TestEveryAccountCardHasTheSameButtons(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithCLI(harness.NewCLI(t)))
	e.Must("deck.connection_set", map[string]any{"name": "claude-code-2", "api": "cli", "agent": "claude-code"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "x", "name": "router/x", "kind": "text"}, nil)
	e.Project("chain", harness.Declare(harness.PlainManifest, `{"right": "login", "what": ["claude-code-2"], "why": "its agents work on the second login"}`))
	e.UseModels("chain.work", "claude-code-2")
	e.Project("films", harness.ModelManifest)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "command": "factcheck", "models": []string{"router/x"}}, nil)

	cards := map[string]card{}
	for _, it := range harness.BlockData[[]card](t, e.View("", "settings", map[string]any{"tab": "Models", "sub": "Accounts"}).Block("Accounts").Data["items"]) {
		cards[it.Title] = it
	}
	for _, name := range []string{"claude-code", "claude-code-2", "router"} {
		it, ok := cards[name]
		if !ok {
			t.Fatalf("the account %s has its card: %+v", name, cards)
		}
		var has []string
		for _, a := range it.Actions {
			has = append(has, fmt.Sprint(a["verb"], a["label"]))
		}
		for _, want := range []string{"Used by", "Runs", "check", "Rename", "turn_off", "remove"} {
			if !slices.ContainsFunc(has, func(h string) bool { return strings.Contains(h, want) }) {
				t.Fatalf("the card of %s has %s as every account's: %v", name, want, has)
			}
		}
		off, remove := harness.Verb(t, it.Actions, "turn_off"), harness.Verb(t, it.Actions, "remove")
		if off["command"] != "deck.account_switch" || remove["command"] != "deck.account_delete" || remove["confirm"] != true {
			t.Fatalf("every account turns off and is removed by the same commands: %+v", it.Actions)
		}
	}
	if len(cards["router"].Logos) == 0 {
		t.Fatalf("a key's card shows the marks of its models: %+v", cards["router"])
	}

	// works are the items of Used by of an account or a model, by their titles.
	works := func(of string) map[string]harness.ListItem {
		at, _ := json.Marshal(map[string]any{"used": of})
		out := map[string]harness.ListItem{}
		v := e.View("", "settings", map[string]any{"tab": "Models", "sub": "Accounts", "dialog": "used", "params": string(at)})
		for _, it := range harness.BlockData[[]harness.ListItem](t, v.Block("The works on it").Data["items"]) {
			out[it.Title] = it
		}
		return out
	}
	for of, want := range map[string][2]string{"claude-code-2": {"Work", "chain"}, "router": {"Fact check", "films"}, "router/x": {"Fact check", "films"}} {
		it, ok := works(of)[want[0]]
		if !ok {
			t.Fatalf("Used by of %s lists %s: %+v", of, want[0], works(of))
		}
		open := harness.Verb(t, it.Actions, "open")
		if params, _ := open["params"].(map[string]any); open["screen"] != "settings" || open["project"] != want[1] || params["tab"] != "Models" {
			t.Fatalf("a work of Used by of %s opens the models of its module %s: %+v", of, want[1], open)
		}
	}
	if w := works("claude-code"); len(w) == 0 || slices.ContainsFunc(slices.Collect(maps.Keys(w)), func(k string) bool { return k == "Work" || k == "Fact check" }) {
		t.Fatalf("Used by of an account lists the works on it alone, the master's on the CLI's own login: %+v", w)
	}

	var marks map[string]any
	for _, a := range cards["router"].Actions {
		if a["verb"] == "open" && a["screen"] == "settings" {
			marks = a
		}
	}
	params, _ := marks["params"].(map[string]any)
	if params["sub"] != "All models" || params["of"] != "router" {
		t.Fatalf("a press on the card's marks opens the models of the account: %+v", cards["router"].Actions)
	}
	at, _ := json.Marshal(map[string]any{"of": params["of"]})
	models := harness.BlockData[[]harness.ListItem](t, e.View("", "settings", map[string]any{"tab": "Models", "sub": "All models", "params": string(at)}).Block("Models").Data["items"])
	if len(models) != 1 || models[0].Title != "router/x" || models[0].Group != "router" {
		t.Fatalf("the models of an account are its own, under its name: %+v", models)
	}
	for _, m := range e.AllModels(map[string]any{"tab": "Models", "sub": "All models"}) {
		if m.Title == "claude-code" || m.Title == "claude-code-2" {
			t.Fatalf("a login of a CLI is its account's card, no card of a model: %+v", m)
		}
	}

	dir := t.TempDir()
	// A press of Rest stands for the owner's yes to the call its run makes.
	old := strings.Replace(harness.PlainManifest, `"screens": []`, `"screens": [{"name": "main", "title": "Main", "blocks": [{"type": "actions", "actions": [
    {"label": "Rest", "command": "work", "allows": [{"command": "deck.provider_switch", "params": {"provider": "claude-code", "off": "true"}}]}]}]}], "menu": ["main"]`, 1)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.project_import", map[string]any{"folder": dir, "name": "rest"}, nil)
	var got struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "rest"}, &got)
	if strings.Contains(got.Manifest, "provider_switch") || !strings.Contains(got.Manifest, `"command": "deck.account_switch"`) ||
		!strings.Contains(got.Manifest, `"name": "claude-code"`) {
		t.Fatalf("a manifest that calls provider_switch is read calling account_switch by the name: %s", got.Manifest)
	}
}

// TestAStoredCallOfAnOldCommandMovesToItsNewName: spec: MDL-045. The update rewrites a stored manifest that calls
// provider_switch to call account_switch, its provider as the name.
func TestAStoredCallOfAnOldCommandMovesToItsNewName(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "deck.db")
	st, err := store.Open(path, time.Now, upgrade.Migrations, store.SyncOff)
	if err != nil {
		t.Fatal(err)
	}
	old := `{"commands": [], "screens": [{"name": "main", "blocks": [{"type": "actions", "actions": [{"label": "Rest", "command": "deck.provider_switch", "params": {"provider": "codex", "off": "true"}}]}]}]}`
	for _, q := range []string{`INSERT INTO project (workspace_id, name) VALUES (1, 'rest')`,
		`INSERT INTO "document" (workspace_id, project_id, kind, name) SELECT 1, id, 'manifest', 'manifest.json' FROM project WHERE name = 'rest'`,
		`INSERT INTO document_revision (document_id, n, text, author) SELECT id, 1, '` + old + `', 'owner' FROM "document" WHERE name = 'manifest.json'`,
		`DELETE FROM goose_db_version WHERE version_id >= 116`} {
		if _, err := st.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	st.Close()
	if st, err = store.Open(path, time.Now, upgrade.Migrations, store.SyncOff); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var text string
	if err := st.DB.QueryRow(`SELECT text FROM document_revision`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "provider_switch") || !strings.Contains(text, `"command": "deck.account_switch"`) || !strings.Contains(text, `"name": "codex"`) {
		t.Fatalf("the stored manifest calls account_switch by the name: %s", text)
	}
}
