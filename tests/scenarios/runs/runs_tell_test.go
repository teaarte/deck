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
	done, listening := make(chan struct{}), make(chan struct{}, 1)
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
			listening <- struct{}{}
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
	<-listening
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
	sent := false
	for _, line := range strings.Split(e.Calls(lead), "\n") {
		params, ok := strings.CutPrefix(line, "deck.process_tell done  ")
		sent = sent || ok && harness.SameJSON(strings.TrimSpace(params), map[string]any{"from": lead, "process": w, "text": "use the blue folder"})
	}
	if calls := e.Calls(lead); !sent {
		t.Fatalf("the lead's journal line names the lead as sender, the worker and the text: %s", calls)
	}

	t.Run("after the turn", func(t *testing.T) {
		t.Parallel()
		release, worker, began := make(chan struct{}), make(chan int64, 1), make(chan struct{}, 1)
		told := make(chan string, 1)
		e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
			switch {
			case c.Req.Resume:
				return provider.Result{Text: "then: " + strings.Split(c.Req.Prompt, "Continue the task.")[0]}
			case c.Command() == "lead":
				out, _ := c.Tool(ctx, "tell__worker", map[string]any{})
				w := startedID(t, out)
				worker <- w
				// A message told before the worker's first turn rides in its prompt, not in a resume.
				<-began
				out, _ = c.Tool(ctx, "process_tell", map[string]any{"process": w, "text": "use the blue folder"})
				told <- out
				<-release
			case c.Command() == "worker":
				began <- struct{}{}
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

// TestALaterReplyOfTheMasterTellsAWorkAnEarlierOneStarted: a later reply tells the work an earlier one started; the
// master is refused a module's process none of its replies started. spec: PROC-030
func TestALaterReplyOfTheMasterTellsAWorkAnEarlierOneStarted(t *testing.T) {
	t.Parallel()
	works, told, module := make(chan int64, 1), make(chan string, 2), make(chan int64, 1)
	done := make(chan struct{})
	defer close(done)
	fake := &harness.Fake{Live: true, Script: func(ctx context.Context, c *harness.Call) provider.Result {
		switch {
		case c.Command() == "work":
			return provider.Result{Text: harness.Heard(ctx, c)}
		case c.Command() == "stranger":
			select {
			case <-done:
			case <-ctx.Done():
			}
			return provider.Result{Text: "ok"}
		case strings.Contains(c.Req.Prompt, "START"):
			var in struct{ Topic int64 }
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
				_ = json.Unmarshal([]byte(m[1]), &in)
			}
			out, _ := c.Tool(ctx, "master__work", map[string]any{"task": "count the records", "topic": in.Topic})
			works <- startedID(t, out)
		case strings.Contains(c.Req.Prompt, "TELLWORK"):
			w := <-works
			works <- w
			out, _ := c.Tool(ctx, "process_tell", map[string]any{"process": w, "text": "count only the new ones"})
			told <- out
		case strings.Contains(c.Req.Prompt, "TELLMODULE"):
			out, _ := c.Tool(ctx, "process_tell", map[string]any{"process": <-module, "text": "stop"})
			told <- out
		}
		return provider.Result{Text: "ok"}
	}}
	e := harness.New(t, harness.WithProvider(fake))
	e.Must("deck.setting_set", map[string]any{"name": "agent_limit", "value": "4"}, nil)
	e.Project("tell", tellManifest)
	topic := e.Say(0, "START a work")
	e.MasterSaid(topic, 1)
	w := <-works
	works <- w
	e.WaitState(w, "running")
	e.MasterSaid(e.Say(topic, "TELLWORK it"), 2)
	if out := <-told; !strings.Contains(out, `"delivered":"now"`) {
		t.Fatalf("a later reply of the master tells the work an earlier reply started: %s", out)
	}
	if got := e.WaitState(w, "done", "error"); !strings.Contains(string(got.Result), "count only the new ones") {
		t.Fatalf("the work hears the later reply's message: %+v", got)
	}
	stranger := e.Start("tell", "stranger", nil)
	e.WaitState(stranger, "running")
	module <- stranger
	e.MasterSaid(e.Say(topic, "TELLMODULE now"), 3)
	if out := <-told; !strings.Contains(out, fmt.Sprintf("process %d was not started by your process", stranger)) {
		t.Fatalf("the master is refused a module's process none of its replies started: %s", out)
	}
}

// TestAnAgentsTellToAProcessThatWaitsForTheOwnerWaitsWithIt: a helper parked on its question to the owner stays
// parked when the lead tells it; the lead's message, named by the lead, comes with the owner's answer. spec: PROC-030
func TestAnAgentsTellToAProcessThatWaitsForTheOwnerWaitsWithIt(t *testing.T) {
	t.Parallel()
	worker, parked, told, resumed := make(chan int64, 1), make(chan struct{}), make(chan string, 1), make(chan string, 2)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch {
		case c.Req.Resume:
			resumed <- c.Req.Prompt
		case c.Command() == "lead":
			out, _ := c.Tool(ctx, "tell__worker", map[string]any{})
			worker <- startedID(t, out)
			<-parked
			out, _ = c.Tool(ctx, "process_tell", map[string]any{"process": <-worker, "text": "use the blue folder"})
			told <- out
		case c.Command() == "worker":
			askQuestion(ctx, c, "Which branch?")
			return provider.Result{Text: "stopped"}
		}
		return provider.Result{Text: "ok"}
	}))
	e.Project("tell", tellManifest)
	lead := e.Start("tell", "lead", nil)
	w := <-worker
	worker <- w
	e.WaitState(w, "waiting:answer")
	a := e.WaitAsk()
	close(parked)
	if out := <-told; !strings.Contains(out, `"delivered":"when the owner answers what it waits for"`) {
		t.Fatalf("the lead's message waits for the owner's answer: %s", out)
	}
	e.Tick()
	if got := e.WaitState(w, "waiting:answer", "running", "done", "error"); got.State != "waiting:answer" || len(resumed) != 0 {
		t.Fatalf("an agent's message does not take the owner's place: %+v, %d resumes", got, len(resumed))
	}
	e.Answer(a.ID, `{"Which branch?":"main"}`)
	e.WaitState(w, "done", "error")
	prompt := <-resumed
	if !strings.Contains(prompt, "use the blue folder") || !strings.Contains(prompt, fmt.Sprintf("process %d (lead)", lead)) ||
		!strings.Contains(prompt, "main") {
		t.Fatalf("the worker hears the owner's answer and the lead's message, named by the lead: %q", prompt)
	}
	e.WaitState(lead, "done", "error")
}

// TestAMarkedSenderMarksWhatItTells: a lead that read a page from outside marks the worker it tells, live or with
// its next turn, by its remark. spec: PROC-030
func TestAMarkedSenderMarksWhatItTells(t *testing.T) {
	t.Parallel()
	page := injected(t, "https://example.com")
	m := harness.Manifest(`{"rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads pages"}],
  "commands": [
    {"name": "lead", "title": "Lead", "description": "Leads.", "executor": {"type": "agent", "prompt": "Lead."}},
    {"name": "worker", "title": "Worker", "description": "Works.", "executor": {"type": "agent", "prompt": "Work."}}]}`)
	for _, live := range []bool{true, false} {
		t.Run(map[bool]string{true: "live", false: "after the turn"}[live], func(t *testing.T) {
			t.Parallel()
			worker, listening, told, release := make(chan int64, 1), make(chan struct{}, 1), make(chan string, 1), make(chan struct{})
			script := func(ctx context.Context, c *harness.Call) provider.Result {
				switch {
				case c.Req.Resume:
				case c.Command() == "lead":
					out, _ := c.Tool(ctx, "tell__worker", map[string]any{})
					w := startedID(t, out)
					worker <- w
					c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/a"})
					if live {
						<-listening
					}
					out, _ = c.Tool(ctx, "process_tell", map[string]any{"process": w, "text": "use the blue folder"})
					told <- out
				case c.Command() == "worker" && live:
					// The turn's live input is open once the provider runs; a tell before it comes after the turn.
					listening <- struct{}{}
					return provider.Result{Text: harness.Heard(ctx, c)}
				case c.Command() == "worker":
					<-release
				}
				return provider.Result{Text: "ok"}
			}
			opt := harness.WithAgent(script)
			if live {
				opt = harness.WithProvider(&harness.Fake{Live: true, Script: script})
			}
			e := harness.New(t, opt)
			e.Must("deck.setting_set", map[string]any{"name": "agent_limit", "value": "4"}, nil)
			e.Project("tell", m)
			lead := e.Start("tell", "lead", nil)
			w := <-worker
			want := map[bool]string{true: `"delivered":"now"`, false: `"delivered":"after the turn"`}[live]
			if out := <-told; !strings.Contains(out, want) {
				t.Fatalf("the lead's message goes %s: %s", want, out)
			}
			close(release)
			e.WaitState(w, "done", "error")
			var p struct{ Read string }
			e.Must("deck.process_get", map[string]any{"process": w}, &p)
			if !strings.Contains(p.Read, fmt.Sprintf("a remark of process %d", lead)) {
				t.Fatalf("the worker a marked lead told is marked by its remark: %q", p.Read)
			}
			e.WaitState(lead, "done", "error")
		})
	}
}
