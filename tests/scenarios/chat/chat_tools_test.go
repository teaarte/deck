package chat

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestTheToolsOfTheMastersTurnStayCompact: the tools a reply of the master lists, the shapes of answers in their
// descriptions too, stay within what a provider takes and a budget every turn pays for.
func TestTheToolsOfTheMastersTurnStayCompact(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var tools []*mcp.Tool
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		res, err := c.Session.ListTools(ctx, &mcp.ListToolsParams{})
		if err == nil {
			mu.Lock()
			tools = res.Tools
			mu.Unlock()
		}
		return provider.Result{Text: "ok"}
	}))
	e.MasterSaid(e.Say(0, "hello"), 1)
	mu.Lock()
	defer mu.Unlock()
	raw, _ := json.Marshal(tools)
	desc := 0
	for _, tl := range tools {
		desc += len(tl.Description)
	}
	t.Logf("master's turn: %d tools, %d bytes of tools/list (~%d tokens), %d bytes of descriptions", len(tools), len(raw), len(raw)/4, desc)
	if len(tools) == 0 || len(tools) > 128 || len(raw) > toolsBudget {
		t.Fatalf("the tools of the master's turn: %d tools of at most 128, %d bytes of at most %d", len(tools), len(raw), toolsBudget)
	}
	// A model reads a field by its description; approve is the permission prompt of Claude Code, its schema fixed.
	var bare []string
	for _, tl := range tools {
		if tl.Name == "approve" {
			continue
		}
		var in struct {
			Properties map[string]struct{ Description string }
		}
		b, _ := json.Marshal(tl.InputSchema)
		_ = json.Unmarshal(b, &in)
		for name, p := range in.Properties {
			if p.Description == "" {
				bare = append(bare, tl.Name+"."+name)
			}
		}
	}
	if slices.Sort(bare); len(bare) > 0 {
		t.Fatalf("every field of a tool of the master's turn says what it is: %v", bare)
	}
}

// toolsBudget is the bytes of tools/list of the master's turn without modules: 73 KB when it was set, 82 KB when a
// field's description would not fit; a few more allowed, never a description trimmed to fit.
const toolsBudget = 84 << 10
