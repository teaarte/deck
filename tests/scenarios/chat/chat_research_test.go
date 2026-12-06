package chat

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// named are the names a prompt writes in backticks.
var named = regexp.MustCompile("`([a-z_]+)`")

// TestTheReaderGetsTheSearchItsPromptNames: the master's reader, on the provider its manifest names, is told its web
// as tools of the deck MCP server under the names its list gives, finds them in its list, and its search is answered.
func TestTheReaderGetsTheSearchItsPromptNames(t *testing.T) {
	t.Parallel()
	search := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		harness.JsonReply(w, `{"results": [{"title": "Hit for `+r.URL.Query().Get("q")+`", "url": "https://example.com/a", "content": "a snippet"}]}`)
	})
	var mu sync.Mutex
	var prompt, found string
	var tools []string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "research":
			list, err := c.Session.ListTools(ctx, nil)
			if err != nil {
				c.Fake.Broke("tools of the reader: " + err.Error())
				return provider.Result{Text: "no tools"}
			}
			out, _ := c.Tool(ctx, "web_search", map[string]any{"query": "deck release"})
			mu.Lock()
			prompt, found = c.Req.Prompt, out
			for _, tl := range list.Tools {
				tools = append(tools, tl.Name)
			}
			mu.Unlock()
			return provider.Result{Text: "found"}
		case "reply":
			c.Tool(ctx, "master__research", map[string]any{"question": "what is new in deck"})
			return provider.Result{Text: "done"}
		}
		return provider.Result{Text: "ok"}
	}))
	e.Must("deck.connection_set", map[string]any{"name": "searxng", "api": "raw", "url": search.URL, "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "searxng", "model": "searxng", "name": "searxng", "kind": "search", "free": true}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "search", "models": []string{"searxng"}}, nil)

	e.MasterSaid(e.Say(0, "look it up"), 1)
	e.Until("the reader's turn", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return prompt != ""
	})
	mu.Lock()
	defer mu.Unlock()
	_, body, _ := strings.Cut(prompt, "Command instructions:")
	body, _, _ = strings.Cut(body, "Input (JSON data")
	said := strings.Join(strings.Fields(body), " ")
	if !strings.Contains(said, "web_search tool") || !strings.Contains(said, "deck MCP server") {
		t.Fatalf("the reader is told its search is a tool of the deck MCP server: %q", said)
	}
	for _, m := range named.FindAllStringSubmatch(body, -1) {
		bare := m[1]
		if strings.HasPrefix(bare, "mcp__") || strings.HasPrefix(bare, "deck__") {
			bare = strings.TrimPrefix(strings.TrimPrefix(bare, "mcp__"), "deck__")
		} else if bare == "web_search" || bare == "web_fetch" {
			t.Fatalf("the prompt names a bare tool a model on an ACP agent does not get: %q", m[1])
		} else {
			continue
		}
		if !slices.Contains(tools, bare) {
			t.Fatalf("the reader's list holds the tool its prompt names, %s: %v", m[1], tools)
		}
	}
	if !slices.Contains(tools, "web_search") || !slices.Contains(tools, "web_fetch") || !strings.Contains(found, "Hit for deck release") {
		t.Fatalf("the reader's search is in its list and answered: %v %q", tools, found)
	}
}
