package runs

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

const refusedScript = harness.PythonLib + `
st, out = deck("notes.post", {"id": "a", "text": "hi"})
print(json.dumps({"status": st, "text": out if isinstance(out, str) else json.dumps(out)}))
`

// TestARefusalReadsTheSameThroughTheAPIAScriptAndAnAgentsTool: one refusal of the gateway reaches a token's call, a
// script's call at its door and an agent's tool call with the same text. spec: DGATE-004
func TestARefusalReadsTheSameThroughTheAPIAScriptAndAnAgentsTool(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	var mu sync.Mutex
	var tool string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, _ := c.Tool(ctx, "notes__post", map[string]any{"id": "a", "text": "hi"})
		mu.Lock()
		tool = out
		mu.Unlock()
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))
	m := strings.NewReplacer(`"commands": [`, `"commands": [{"name": "probe", "title": "Probe", "description": "Posts from a script.",
    "result": {"type": "object"}, "executor": {"type": "script", "script": "probe"}}, `,
		`"tools": {`, `"scripts": [{"name": "probe", "file": "scripts/probe.py", "runtime": "python"}], "tools": {`).Replace(harness.PostManifest(svc.URL, ""))
	p := e.Project("notes", m)
	e.Secret("notes", "svc", "k")
	e.SaveScript("notes", "scripts/probe.py", refusedScript)
	e.Must("deck.right_set", map[string]any{"project": "notes", "right": "send", "subject": "post", "answer": "no"}, nil)

	_, tok := e.Token("terminal", "notes.*")
	code, out := e.As(tok).Call("notes.post", map[string]any{"id": "a", "text": "hi"})
	api := strings.TrimSpace(string(out))
	if code != 403 || !strings.HasPrefix(api, "deck: ") || !strings.Contains(api, "the owner said no") {
		t.Fatalf("the API gives the refusal: %d %s", code, out)
	}
	s := e.WaitState(e.Start("notes", "probe", nil), "done", "error")
	var script struct {
		Status int
		Text   string
	}
	if json.Unmarshal(s.Result, &script) != nil || script.Status != 403 || strings.TrimSpace(script.Text) != api {
		t.Fatalf("a script reads the refusal unchanged: %s, want %q", s.Result, api)
	}
	e.WaitState(e.Run(p, "work"), "done", "error")
	mu.Lock()
	defer mu.Unlock()
	if strings.TrimSpace(tool) != api {
		t.Fatalf("an agent's tool reads the refusal unchanged: %q, want %q", tool, api)
	}
	if len(svc.Requests()) != 0 {
		t.Fatalf("nothing was sent: %d requests", len(svc.Requests()))
	}
}
