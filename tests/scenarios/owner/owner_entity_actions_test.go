package owner

import (
	"fmt"
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestEveryKindOfEntityHasTheWholeSetOfActions: spec: SCR-045, DSCR-040. Every kind of entity, read from the screen
// that lists it, is drawn as entity cards, each with its main button and then rename, off and remove in that order.
func TestEveryKindOfEntityHasTheWholeSetOfActions(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithCLI(harness.NewCLI(t)))
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "x"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("notes", harness.FilesManifest())
	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m", "tokens": {"tile-shade": "none", "tile": "#1b1b21"}}`}, nil)
	e.Token("terminal", "deck.projects_list")

	// kinds is the closed list of SCR-045: a kind, the tab of Settings and the block that list it, and the cards it
	// must hold, each by its name and the verb or label of its main button.
	kinds := []struct {
		kind, tab, block string
		cards            [][2]string
	}{
		{"account", "Models", "Models, where they come from", [][2]string{{"claude-code", "sign_in"}, {"router", "Add a model"}, {"openrouter", "check"}}},
		{"token", "Advanced", "Automation tokens", [][2]string{{"terminal", "trust"}}},
		{"module", "Modules", "Modules", [][2]string{{"notes", "open"}}},
		{"theme", "Look", "Theme", [][2]string{{"juce", "wear"}, {"paper", "wear"}}},
	}
	whole := []string{"rename", "off", "remove"}
	for _, k := range kinds {
		b := e.Read("", "settings", map[string]any{"tab": k.tab}).Find(k.block)
		if b == nil {
			t.Fatalf("the %s kind is listed by %s of %s", k.kind, k.block, k.tab)
		}
		if b.Kind != "list" || b.Fields["entity"] != true {
			t.Fatalf("the %s kind is drawn in the entity look, not as a plain %s: %+v", k.kind, b.Kind, b.Fields)
		}
		items := b.Items()
		for _, c := range k.cards {
			name, main := c[0], c[1]
			i := slices.IndexFunc(items, func(it harness.ListItem) bool { return fmt.Sprint(it.ID) == name || it.Title == name })
			if i < 0 {
				t.Fatalf("%s holds the %s %s: %+v", k.block, k.kind, name, items)
			}
			acts := items[i].Actions
			if len(acts) < 1+len(whole) {
				t.Fatalf("the %s %s has its main button and rename, off and remove: %+v", k.kind, name, acts)
			}
			if acts[0]["primary"] != true || acts[0]["verb"] != main && acts[0]["label"] != main {
				t.Fatalf("the main button of the %s %s is %s and comes first: %+v", k.kind, name, main, acts)
			}
			var roles []string
			for _, a := range acts[1 : 1+len(whole)] {
				r, _ := a["role"].(string)
				roles = append(roles, r)
			}
			if !slices.Equal(roles, whole) {
				t.Fatalf("on the %s %s rename, off and remove follow its main button in that order: %v %+v", k.kind, name, roles, acts)
			}
			if name == "juce" && acts[0]["greyed"] != "It is the theme in use" {
				t.Fatalf("the theme in use stands its Wear greyed with why: %+v", acts[0])
			}
			for _, a := range acts {
				if a["label"] == nil || a["label"] == "" {
					t.Fatalf("every button of the %s %s has the label the server gives: %+v", k.kind, name, a)
				}
			}
		}
	}
}
