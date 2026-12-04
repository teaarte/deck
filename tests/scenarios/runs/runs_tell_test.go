package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// tellManifest has a lead that starts a helper, a helper that starts a worker, and a stranger beside them.
var tellManifest = harness.Manifest(`{"commands": [
    {"name": "lead", "title": "Lead", "description": "Leads.", "executor": {"type": "agent", "prompt": "Lead."}},
    {"name": "helper", "title": "Helper", "description": "Helps.", "executor": {"type": "agent", "prompt": "Help."}},
    {"name": "worker", "title": "Worker", "description": "Works.", "executor": {"type": "agent", "prompt": "Work."}},
    {"name": "stranger", "title": "Stranger", "description": "Stands by.", "executor": {"type": "agent", "prompt": "Stand by."}}]}`)

func startedID(t *testing.T, out string) int64 {
	t.Helper()
	var s struct{ Process int64 }
	if json.Unmarshal([]byte(out), &s) != nil || s.Process == 0 {
		t.Errorf("a call starts a process: %s", out)
	}
	return s.Process
}

// TestAnAgentTellsItsDescendant: the lead tells the worker its helper started, heard once and named by the lead, live
// or with the next turn; a stranger is refused; the owner still tells it. spec: PROC-030
func TestAnAgentTellsItsDescendant(t *testing.T) {
	t.Parallel()
	worker, tell, told, strangerSaid := make(chan int64, 1), make(chan struct{}), make(chan string, 1), make(chan string, 1)
	done := make(chan struct{})
	defer close(done)
	fake := &harness.Fake{Live: true, Script: func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "lead":
			out, _ := c.Tool(ctx, "tell__helper", map[string]any{})
			startedID(t, out)
			w := <-worker
			worker <- w
			<-tell
			out, bad := c.Tool(ctx, "process_tell", map[string]any{"process": w, "text": "use the blue folder"})
			if bad {
				out = "refused: " + out
			}
			told <- out
		case "helper":
			out, _ := c.Tool(ctx, "tell__worker", map[string]any{})
			worker <- startedID(t, out)
		case "worker":
			heard := harness.Heard(ctx, c) + "\n" + harness.Heard(ctx, c)
			return provider.Result{Text: heard}
		case "stranger":
			w := <-worker
			worker <- w
			out, _ := c.Tool(ctx, "process_tell", map[string]any{"process": w, "text": "use the red folder"})
			strangerSaid <- out
		}
		select {
		case <-done:
		case <-ctx.Done():
		}
		return provider.Result{Text: "ok"}
	}}
	e := harness.New(t, harness.WithProvider(fake))
	e.Must("deck.setting_set", map[string]any{"name": "agent_limit", "value": "4"}, nil)
	e.Project("tell", tellManifest)
	lead := e.Start("tell", "lead", nil)
	w := <-worker
	worker <- w
	e.WaitState(w, "running")
	e.Start("tell", "stranger", nil)
	if out := <-strangerSaid; !strings.Contains(out, fmt.Sprintf("process %d was not started by your process", w)) {
		t.Fatalf("an agent of an unrelated process is refused telling the worker: %s", out)
	}
	close(tell)
	if out := <-told; !strings.Contains(out, `"delivered":"now"`) {
		t.Fatalf("the lead's message goes into the worker's running turn: %s", out)
	}
	var out struct{ Delivered string }
	e.Must("deck.process_tell", map[string]any{"process": w, "text": "and the owner says hi"}, &out)
	got := e.WaitState(w, "done", "error")
	heard := string(got.Result)
	from := fmt.Sprintf("process %d (lead)", lead)
	if out.Delivered != "now" || strings.Count(heard, "use the blue folder") != 1 || !strings.Contains(heard, from) ||
		!strings.Contains(heard, "the owner wrote while you work:\\nand the owner says hi") || strings.Contains(heard, "red folder") {
		t.Fatalf("the worker's turn hears the lead's message once, named by the lead, and the owner's: %s %+v", out.Delivered, got)
	}
	if calls := e.Calls(lead); !strings.Contains(calls, fmt.Sprintf(`deck.process_tell done  {"from":%d,"process":%d,"text":"use the blue folder"}`, lead, w)) {
		t.Fatalf("the lead's journal line names the lead as sender, the worker and the text: %s", calls)
	}

	t.Run("after the turn", func(t *testing.T) {
		t.Parallel()
		release, worker := make(chan struct{}), make(chan int64, 1)
		told := make(chan string, 1)
		e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
			switch {
			case c.Req.Resume:
				return provider.Result{Text: "then: " + strings.Split(c.Req.Prompt, "Continue the task.")[0]}
			case c.Command() == "lead":
				out, _ := c.Tool(ctx, "tell__worker", map[string]any{})
				w := startedID(t, out)
				worker <- w
				out, _ = c.Tool(ctx, "process_tell", map[string]any{"process": w, "text": "use the blue folder"})
				told <- out
				<-release
			case c.Command() == "worker":
				<-release
			}
			return provider.Result{Text: "first done"}
		}))
		e.Project("tell", tellManifest)
		lead := e.Start("tell", "lead", nil)
		w := <-worker
		if out := <-told; !strings.Contains(out, `"delivered":"after the turn"`) {
			t.Fatalf("a provider without live input gets the message after the turn: %s", out)
		}
		close(release)
		got := e.WaitState(w, "done", "error")
		heard := string(got.Result)
		if strings.Count(heard, "use the blue folder") != 1 || !strings.Contains(heard, fmt.Sprintf("process %d (lead)", lead)) ||
			strings.Contains(heard, "The owner wrote") {
			t.Fatalf("the worker's next turn gets the lead's message once, named by the lead: %+v", got)
		}
		e.WaitState(lead, "done", "error")
	})
}
