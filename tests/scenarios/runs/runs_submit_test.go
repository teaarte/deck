package runs

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAResultHandedInStaysWhenACallComesAndTheProcessIsStopped: the step after a result handed in starts at once, a
// call for its record starts a run of its own, a stop ends the hung process done with the result.
func TestAResultHandedInStaysWhenACallComesAndTheProcessIsStopped(t *testing.T) {
	t.Parallel()
	handed := make(chan struct{}, 1)
	fake := &harness.Fake{Submits: true, Script: func(ctx context.Context, c *harness.Call) provider.Result {
		cut := "v2"
		if strings.Contains(c.Req.Prompt, "the sky") {
			cut = "v3"
		}
		if out, bad := c.Tool(ctx, "result_submit", map[string]any{"result": map[string]any{"cut": cut}}); bad || !strings.Contains(out, "accepted") {
			c.Fake.Broke("result_submit: " + out)
		}
		if cut == "v2" {
			handed <- struct{}{}
			<-ctx.Done()
			return provider.Result{}
		}
		return provider.Result{Text: "Done."}
	}}
	e := harness.New(t, harness.WithProvider(fake))
	e.Project("clips", harness.Many(harness.ClipsModule))
	e.SaveScript("clips", "scripts/render.py", harness.ClipsRender)
	a := e.Clip("a")
	first := e.Start("clips", "revise", map[string]any{"record": a, "note": "the crown"})
	<-handed
	if got := e.Proc(first); got.State != "running" || string(got.Result) != `{"cut":"v2"}` {
		t.Fatalf("the result handed in is kept at once: %+v", got)
	}
	e.Until("the render after the result handed in", func() bool { return len(runsOfCommand(e, "render")) == 1 })

	second := e.Start("clips", "revise", map[string]any{"record": a, "note": "the sky"})
	if second == first {
		t.Fatal("a call for the record after the result was handed in starts a run of its own")
	}
	e.WaitState(second, "done")

	var stop map[string]any
	e.Must("deck.process_stop", map[string]any{"process": first}, &stop)
	if stop["state"] != "done" || !strings.Contains(stop["text"].(string), "result") {
		t.Fatalf("the stop says the result stays: %v", stop)
	}
	if got := e.WaitState(first, "done", "stopped", "error"); got.State != "done" || string(got.Result) != `{"cut":"v2"}` {
		t.Fatalf("a process stopped after it handed in its result is done with it: %+v", got)
	}
	// A render the second revise starts while the first renders the clip joins it and runs once more after it.
	e.Until("every render to end", func() bool {
		rs := runsOfCommand(e, "render")
		for _, r := range rs {
			if r.State != "done" && r.State != "error" {
				return false
			}
		}
		return len(rs) >= 2
	})
	e.Settle()
	of := 0
	for _, r := range runsOfCommand(e, "render") {
		if r.State != "done" || harness.ProcessInput(t, e, r.ID)["record"] != float64(a) {
			t.Fatalf("each render goes on with the clip: %+v", r)
		}
		if r.Parent == first && r.Follows == 0 {
			of++
		}
	}
	if of != 1 {
		t.Fatalf("the step after a result handed in starts once, not again when the process closes: %d", of)
	}
}

// TestDeckHandsTheMasterTheIncidentsAroundAProcess: the incidents around a process go to master.on_error with kind
// incident, once an hour a project and command.
func TestDeckHandsTheMasterTheIncidentsAroundAProcess(t *testing.T) {
	t.Parallel()
	handed := make(chan struct{}, 1)
	fake := &harness.Fake{Submits: true, Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "" || !strings.Contains(c.Req.Prompt, "Edit the clip") {
			return provider.Result{Text: "ok"}
		}
		result := map[string]any{"cut": "v2"}
		if strings.Contains(c.Req.Prompt, "the sky") {
			// A result by its schema that names a file the turn never made.
			result["files"] = []map[string]any{{"path": "cut.mp4"}}
		}
		_, _ = c.Tool(ctx, "result_submit", map[string]any{"result": result})
		if strings.Contains(c.Req.Prompt, "the crown") {
			handed <- struct{}{}
			<-ctx.Done()
		}
		return provider.Result{Text: "Done."}
	}}
	e := harness.New(t, harness.WithProvider(fake), harness.WithClock())
	// A step after revise whose script is missing does not start.
	m := strings.Replace(harness.ClipsModule, `"scripts": [`, `"scripts": [{"name": "label", "file": "scripts/label.py", "runtime": "python"}, `, 1)
	m = strings.Replace(m, `{"after": "revise", "command": "render"}`, `{"after": "revise", "command": "render"}, {"after": "revise", "command": "label"}`, 1)
	m = strings.Replace(m, `"commands": [`, `"commands": [{"name": "label", "title": "Label", "description": "Labels a clip.",
     "input": {"type": "object", "properties": {"record": {"type": "integer"}, "process": {"type": "integer", "format": "process"}}}, "executor": {"type": "script", "script": "label"}},`, 1)
	// Its ceiling outlasts the hour the test waits for.
	m = strings.Replace(m, `{"name": "revise", "title": "Revise",`, `{"name": "revise", "timeout_minutes": 180, "title": "Revise",`, 1)
	e.Project("clips", harness.Many(m))
	e.SaveScript("clips", "scripts/render.py", harness.ClipsRender)
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": false}, nil)
	e.UseModels("master.on_error", "quiet")
	incident := func(typ string, process int64) func() bool {
		return func() bool {
			for _, p := range e.RunsOf("master", "on_error") {
				in := harness.ProcessInput(t, e, p.ID)
				if in["kind"] == "incident" && in["type"] == typ && in["process"] == float64(process) && in["project"] == "clips" && in["command"] == "revise" {
					return true
				}
			}
			return false
		}
	}
	hung := e.Start("clips", "revise", map[string]any{"record": e.Clip("a"), "note": "the crown"})
	<-handed
	e.Until("the incident of the step after that did not start", incident("after_not_started", hung))
	failed := e.Start("clips", "revise", map[string]any{"record": e.Clip("b"), "note": "the sky"})
	e.WaitState(failed, "error")
	// Its incident is told before its failure, which reaches on_error.
	e.Until("on_error of the failed process", func() bool {
		for _, p := range e.RunsOf("master", "on_error") {
			if harness.ProcessInput(t, e, p.ID)["process"] == float64(failed) {
				return true
			}
		}
		return false
	})
	// The master's runs close first: an open one takes a hand-over of its key.
	e.Until("the master's runs to close", func() bool {
		return e.NoRow(`SELECT 1 FROM process p JOIN project j ON j.id = p.project_id WHERE j.name = 'master' AND p.finished_at IS NULL`)
	})
	e.Clock.Add(61 * time.Minute)
	e.Tick()
	e.Until("the incident of the process that still runs, an hour later", incident("result_running", hung))
	e.Must("deck.process_stop", map[string]any{"process": hung}, nil)
	e.WaitState(hung, "done")
	e.Settle()
	n := 0
	for _, p := range e.RunsOf("master", "on_error") {
		if harness.ProcessInput(t, e, p.ID)["kind"] == "incident" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("the incidents of the failed process fall within the first hour, and a stop after a result is none: %d", n)
	}
}

// TestAnIncidentTheMasterDoesNotTakeReachesTheOwner: with the master paused, an incident around a process is a note
// of deck in the owner's feed, once, saying why the master did not take it.
func TestAnIncidentTheMasterDoesNotTakeReachesTheOwner(t *testing.T) {
	t.Parallel()
	fake := &harness.Fake{Submits: true, Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "" || !strings.Contains(c.Req.Prompt, "Edit the clip") {
			return provider.Result{Text: "ok"}
		}
		// A result by its schema that names a file the turn never made.
		_, _ = c.Tool(ctx, "result_submit", map[string]any{"result": map[string]any{"cut": "v2", "files": []map[string]any{{"path": "cut.mp4"}}}})
		return provider.Result{Text: "Done."}
	}}
	e := harness.New(t, harness.WithProvider(fake))
	e.Project("clips", harness.ClipsModule)
	e.SaveScript("clips", "scripts/render.py", harness.ClipsRender)
	failed := e.Start("clips", "revise", map[string]any{"record": e.Clip("b"), "note": "the sky"})
	e.WaitState(failed, "error")
	n := e.WaitNote("the master did not take it: it is paused")
	if !strings.Contains(n.Text, fmt.Sprintf("process #%d of revise handed in its result, then closed as error", failed)) {
		t.Fatalf("the note says what deck noticed: %+v", n)
	}
	e.Settle()
	count := 0
	for _, f := range e.Notes() {
		if strings.Contains(f.Text, "the master did not take it") {
			count++
		}
	}
	var ps []harness.Proc
	if e.Must("deck.processes_list", map[string]any{"project": "master", "command": "on_error"}, &ps); count != 1 || len(ps) != 0 {
		t.Fatalf("one note, and the paused master runs nothing: %d notes, %d runs", count, len(ps))
	}
}

// TestAResultHandedInIsTheResultWhateverTheTurnDoesAfter: its step after starts once, a turn failing after it is done
// with it, and a second result of a session that goes on after a question is refused.
func TestAResultHandedInIsTheResultWhateverTheTurnDoesAfter(t *testing.T) {
	t.Parallel()
	go_on := make(chan struct{})
	var second string
	fake := &harness.Fake{Submits: true, Script: func(ctx context.Context, c *harness.Call) provider.Result {
		cut := "v2"
		if c.Req.Resume {
			cut = "v9"
		}
		out, _ := c.Tool(ctx, "result_submit", map[string]any{"result": map[string]any{"cut": cut}})
		switch {
		case c.Req.Resume:
			second = out
		case strings.Contains(c.Req.Prompt, "the crown"):
			<-go_on
		case strings.Contains(c.Req.Prompt, "the sky"):
			return provider.Fail(fault.TaskFailed, "the model broke after the result")
		case strings.Contains(c.Req.Prompt, "the sea"):
			c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{{"question": "Which shade?"}}})
		}
		return provider.Result{Text: "Done."}
	}}
	e := harness.New(t, harness.WithProvider(fake))
	e.Project("clips", harness.ClipsModule)
	e.SaveScript("clips", "scripts/render.py", harness.ClipsRender)
	renders := func(parent int64) int {
		n := 0
		for _, r := range runsOfCommand(e, "render") {
			if r.Parent == parent {
				n++
			}
		}
		return n
	}

	crown := e.Start("clips", "revise", map[string]any{"record": e.Clip("a"), "note": "the crown"})
	e.Until("the render after the result handed in to end", func() bool {
		for _, r := range runsOfCommand(e, "render") {
			if r.Parent == crown && (r.State == "done" || r.State == "error") {
				return true
			}
		}
		return false
	})
	close(go_on)
	e.WaitState(crown, "done")
	e.Settle()
	if n := renders(crown); n != 1 {
		t.Fatalf("the step after a result handed in starts once, not again when the turn ends: %d", n)
	}

	sky := e.Start("clips", "revise", map[string]any{"record": e.Clip("b"), "note": "the sky"})
	if got := e.WaitState(sky, "done", "error"); got.State != "done" || string(got.Result) != `{"cut":"v2"}` {
		t.Fatalf("a turn that fails after it handed in its result is done with it: %+v", got)
	}

	sea := e.Start("clips", "revise", map[string]any{"record": e.Clip("c"), "note": "the sea"})
	e.WaitState(sea, "waiting:answer")
	e.Answer(e.WaitAsk().ID, "blue")
	if got := e.WaitState(sea, "done", "error"); got.State != "done" || string(got.Result) != `{"cut":"v2"}` || !strings.Contains(second, "already handed in") {
		t.Fatalf("the session that goes on keeps its first result and is refused a second: %+v %q", got, second)
	}
	e.Settle()
	if n := renders(sea); n != 1 {
		t.Fatalf("the step after starts once for the one result: %d", n)
	}
}
