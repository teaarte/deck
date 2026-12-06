package providers

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestClaudeCodeGetsDecksMCPServerAlone: Claude Code starts with --strict-mcp-config and a config of one server,
// deck's gateway, so no server of the owner's settings joins the turn. spec: DGATE-005
func TestClaudeCodeGetsDecksMCPServerAlone(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	p := e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest)))
	if got := e.WaitState(e.Run(p, "work"), "done", "error"); got.State != "done" {
		t.Fatalf("want done, got %+v", got)
	}
	call := c.Call(1)
	if !slices.Contains(call.Args, "--strict-mcp-config") {
		t.Fatalf("the CLI takes no MCP server but deck's config: %v", call.Args)
	}
	var cfg struct {
		MCPServers map[string]struct {
			URL string `json:"url"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(call.Mcp), &cfg); err != nil || len(cfg.MCPServers) != 1 || !strings.Contains(cfg.MCPServers["deck"].URL, "/mcp/") {
		t.Fatalf("the config holds deck's gateway alone: %v %s", err, call.Mcp)
	}
}
