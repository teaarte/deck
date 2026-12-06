package runs

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/tests/harness"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestAnAgentGetsNoToolToMergeRollBackOrPush: an agent's tools are commands of the registry, its module's HTTP tool
// among them, and the gateway's own; no command of deck is a git one. spec: DGATE-015, DGATE-005
func TestAnAgentGetsNoToolToMergeRollBackOrPush(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var tools []string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		res, err := c.Session.ListTools(ctx, &mcp.ListToolsParams{})
		mu.Lock()
		defer mu.Unlock()
		if err == nil {
			for _, tl := range res.Tools {
				tools = append(tools, tl.Name)
			}
		}
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))
	p := e.Project("notes", harness.PostManifest("http://127.0.0.1:1", ""))
	e.WaitState(e.Run(p, "work"), "done")

	var all []struct{ Name, Description string }
	e.Must("deck.commands_list", nil, &all)
	git := regexp.MustCompile(`(?i)git|merge|roll_?back|branch|commit`)
	for _, c := range all {
		if git.MatchString(c.Name) || regexp.MustCompile(`(?i)\bgit\b`).MatchString(c.Description) {
			t.Errorf("deck declares no git command: %s: %s", c.Name, c.Description)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(tools, "notes__post") || !slices.Contains(tools, "records_list") {
		t.Fatalf("the turn has its module's tool and deck's commands: %v", tools)
	}
	for _, tl := range tools {
		if tl == "approve" || tl == "ask" || tl == "result" {
			continue
		}
		c, err := e.App.Registry.Lookup(context.Background(), 1, registry.CommandName(tl))
		if err != nil {
			t.Errorf("a tool of the turn is a command of the registry or the gateway's own: %s: %v", tl, err)
			continue
		}
		if git.MatchString(c.Name) || regexp.MustCompile(`(?i)\bgit\b`).MatchString(c.Description) {
			t.Errorf("no tool of the turn is a git one: %s: %s", c.Name, c.Description)
		}
	}
}
