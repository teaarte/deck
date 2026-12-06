package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestProcessPageSendsAFinishedAgentBackForReworkWithARemark: under an agent's log the owner writes a message with files
// while it works, a rework with a remark and files once it ended, which resumes the session; a script has no box.
func TestProcessPageSendsAFinishedAgentBackForReworkWithARemark(t *testing.T) {
	t.Parallel()
	release := make(chan struct{}, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "hold" {
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))

	p := e.Project("jobs", harness.TestManifest([]string{harness.AgentCommand("job", ""), harness.AgentCommand("hold", "")}, nil))
	type box struct {
		Say    map[string]any
		Attach string
	}
	say := func(id int64) box {
		t.Helper()
		d := e.Screen("", "process", map[string]any{"record": id})["b2"]
		var b box
		_ = json.Unmarshal(d["say"], &b.Say)
		_ = json.Unmarshal(d["attach"], &b.Attach)
		return b
	}
	held := e.Run(p, "hold")
	e.Until("the held process to run", func() bool { return e.Proc(held).State == "running" })
	if b := say(held); b.Say["command"] != "deck.process_tell" || b.Attach != "jobs" {
		t.Fatalf("an agent at work takes a message with files of its project: %+v", b)
	}
	note := e.Upload("jobs", "note.txt", "text/plain", "keep it short")
	e.Must("deck.process_tell", map[string]any{"process": held, "text": "one more thing", "files": []string{fmt.Sprint(note)}}, nil)
	e.Must("deck.process_tell", map[string]any{"process": held, "text": "", "files": []string{fmt.Sprint(note)}}, nil)
	release <- struct{}{}
	e.WaitState(held, "done")

	job := e.Run(p, "job")
	e.WaitState(job, "done")
	b := say(job)
	if b.Say["input"] != "remark" || b.Say["command"] != "deck.process_rework" {
		t.Fatalf("a finished agent takes a rework with the remark: %+v", b)
	}
	params := b.Say["params"].(map[string]any)
	params["remark"], params["files"] = "shorter, please", []string{fmt.Sprint(note)}
	e.Must(b.Say["command"].(string), params, nil)
	e.Until("the turn of the rework", func() bool { return e.Proc(job).State == "done" && len(e.Fake.Calls()) >= 3 })
	e.WaitState(job, "done")
	calls := e.Fake.Calls()
	last := calls[len(calls)-1]
	if !last.Resume || !strings.Contains(last.Prompt, "shorter, please") || !strings.Contains(last.Prompt, "note.txt") {
		t.Fatalf("rework resumes the session with the remark and the file given: %+v", last)
	}

	e.Project("tools", harness.ScriptManifest("take", "", ""))
	e.SaveScript("tools", "scripts/main.py", "import json\nprint(json.dumps({}))\n")
	s := e.Start("tools", "take", nil)
	e.WaitState(s, "done")
	if b := say(s); b.Say != nil {
		t.Fatalf("a script has no session to write to: %+v", b)
	}
}

// TestAReworkRightAfterAStopRunsAlone: a work stopped and at once sent back runs alone, its topic told the stop once;
// a rework whose turn cannot prepare ends failed. spec: PROC-002
func TestAReworkRightAfterAStopRunsAlone(t *testing.T) {
	t.Parallel()
	var topic atomic.Int64
	started := make(chan int64, 1)
	resumed := make(chan string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		rework := strings.Contains(c.Req.Prompt, "do it again")
		if rework || c.Command() == "work" {
			if rework {
				resumed <- c.Req.SessionID
			}
			<-ctx.Done()
			return provider.Result{Text: "Stopped."}
		}
		task := ""
		switch {
		case strings.Contains(c.Req.Prompt, "add more to it"):
			task = "more"
		case strings.Contains(c.Req.Prompt, "start the work"):
			var in struct{ Topic int64 }
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil && json.Unmarshal([]byte(m[1]), &in) == nil {
				topic.Store(in.Topic)
			}
			task = "first"
		default:
			return provider.Result{Text: "ok"}
		}
		out, bad := c.Tool(ctx, "master__work", map[string]any{"task": task, "topic": topic.Load()})
		if task == "first" {
			if bad {
				started <- 0
			} else {
				started <- startedOf(t, out).Process
			}
		}
		return provider.Result{Text: "Handed it over."}
	}))

	for i := range 20 {
		e.Say(0, "start the work")
		var id int64
		select {
		case id = <-started:
		case <-time.After(2 * time.Minute):
		}
		if id == 0 {
			t.Fatalf("round %d: the work starts", i)
		}
		e.Until("the work to run", func() bool { return e.Proc(id).State == "running" })
		e.Say(topic.Load(), "add more to it")
		e.Until("the call that came to be kept for after", func() bool {
			var again string
			// The call kept for after the work: deck shows it nowhere.
			e.SQLRow(`SELECT again FROM process WHERE id = ?`, id).Scan(&again)
			return again != ""
		})
		broken := i%2 == 1
		if broken {
			// A provider gone since the work started, which deck's commands do not leave behind.
			e.SQL(`UPDATE process SET provider = 'gone' WHERE id = ?`, id)
		}
		e.Must("deck.process_stop", map[string]any{"process": id}, nil)
		e.Must("deck.process_rework", map[string]any{"process": id, "remark": "do it again"}, nil)
		if broken {
			if p := e.WaitState(id, "error"); p.State != "error" {
				t.Fatalf("round %d: a rework that cannot prepare ends failed: %+v", i, p)
			}
		} else {
			var session string
			// The session of a process: deck shows it nowhere.
			e.SQLRow(`SELECT session_id FROM process WHERE id = ?`, id).Scan(&session)
			got := ""
			select {
			case got = <-resumed:
			case <-time.After(2 * time.Minute):
			}
			if got != session {
				t.Fatalf("round %d: the rework resumes the session %q of the work, not %q", i, session, got)
			}
		}
		var running, followers, cards int
		var told string
		// The runs of every module, the followers and the rows of a card: no one read of deck shows them.
		e.SQLRow(`SELECT COUNT(*) FROM process WHERE command = 'work' AND state = 'running'`).Scan(&running)
		// The followers of the process, as above.
		e.SQLRow(`SELECT COUNT(*) FROM process WHERE follows_id = ?`, id).Scan(&followers)
		// The rows of the card, as above.
		e.SQLRow(`SELECT COUNT(*), COALESCE(MAX(context), '') FROM chat_message WHERE role = 'deck' AND process_id = ?`, id).Scan(&cards, &told)
		if !broken && (followers != 0 || running != 1) {
			t.Fatalf("round %d: one process runs and none follows the stopped one: %d running, %d followers", i, running, followers)
		}
		if broken {
			// The failed rework runs the call that came, after it and not beside it.
			e.Until("the close of the failed rework to be heard", func() bool {
				var open int
				// The outbox of closed processes: deck shows it nowhere.
				e.SQLRow(`SELECT COUNT(*) FROM outbox WHERE kind = 'closed' AND ref = ?`, id).Scan(&open)
				return open == 0
			})
			var after int64
			// The follower of the failed rework: deck shows it nowhere.
			e.SQLRow(`SELECT COALESCE(MAX(id), 0) FROM process WHERE follows_id = ?`, id).Scan(&after)
			if after != 0 {
				e.Must("deck.process_stop", map[string]any{"process": after}, nil)
				e.WaitState(after, "stopped", "done", "error")
			}
		}
		if !broken && (cards != 1 || !strings.Contains(told, `"state":"stopped"`)) {
			t.Fatalf("round %d: the topic tells the stop once: %d cards, %s", i, cards, told)
		}
		if !broken {
			e.Must("deck.process_stop", map[string]any{"process": id}, nil)
			e.WaitState(id, "stopped")
		}
	}
}

func TestWorkFolderOfAFinishedAgentGoesAfterAWeek(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	p := e.Project("plain", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))
	id := e.Run(p, "work")
	e.WaitState(id, "done")
	work := filepath.Join(deckhome.Layout(e.App.Cfg.Home).Work(), "runs", fmt.Sprint(id))
	e.Clock.Add(6 * 24 * time.Hour)
	e.Tick()
	if _, err := os.Stat(work); err != nil {
		t.Fatalf("the work folder stays for rework during the week: %v", err)
	}
	e.Clock.Add(2 * 24 * time.Hour)
	e.Tick()
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Fatalf("after a week the work folder goes: %v", err)
	}
}
