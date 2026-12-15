package owner

import (
	"path/filepath"
	"strings"
	"testing"

	"deck2/internal/app"
	"deck2/tests/harness"
)

// TestModelsAreGroupedByMaker: spec: MDL-045, DMDL-029. Settings → Models is one list of accounts under the maker of
// their models, an aggregator under its name and a server on a node under Local; what runs the work is in details.
func TestModelsAreGroupedByMaker(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	e := harness.New(t, harness.WithCLI(harness.NewCLI(t)), harness.WithCodex(harness.NewCodex(t)), harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))
	e.PairNode("Mac")
	e.Must("deck.connection_set", map[string]any{"name": "anthropic", "api": "anthropic", "url": "https://api.anthropic.com/v1", "key": "sk-a"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "openai", "api": "openai", "url": "https://api.openai.com/v1", "key": "sk-o"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "sk-r"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "lan", "api": "openai", "url": "http://127.0.0.1:11434/v1", "local": true, "node": "Mac"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "some/model", "name": "coder", "agent": "goose"}, nil)

	got := map[string]harness.ListItem{}
	var order []string
	for _, it := range harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Models, where they come from", nil)["items"]) {
		got[it.Title] = it
		if len(order) == 0 || order[len(order)-1] != it.Group {
			order = append(order, it.Group)
		}
	}
	for title, group := range map[string]string{"Claude Code": "Claude", "anthropic": "Claude", "Codex": "OpenAI", "openai": "OpenAI",
		"openrouter": "OpenRouter", "lan": "Local"} {
		if it, ok := got[title]; !ok || it.Group != group {
			t.Fatalf("the account %s stands under %s: %+v", title, group, got)
		}
	}
	if strings.Join(order, ",") != "Claude,OpenAI,OpenRouter,Local,Services" {
		t.Fatalf("the makers come first, then the aggregators, Local and the services: %v", order)
	}
	if !strings.Contains(got["Claude Code"].Details, "Runs in Claude Code") || !strings.Contains(got["Codex"].Details, "Runs in Codex") {
		t.Fatalf("a login's details say the CLI that runs its work: %+v %+v", got["Claude Code"], got["Codex"])
	}
	if _, ok := got["goose"]; ok || !strings.Contains(got["openrouter"].Details, "Runs in goose") {
		t.Fatalf("an agent is said in the details of the account whose model it runs, not as a card: %+v", got)
	}
}
