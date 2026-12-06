package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

type topicWork struct {
	ID    int64
	Busy  bool
	Waits bool
	Since string
}

type runningWork struct {
	ID        int64
	Project   string
	Command   string
	Word      string
	Tone      string
	Waits     bool
	Model     string
	Logo      string
	StartedAt string `json:"started_at"`
	Open      struct {
		Screen string
		Record int64
	}
}

// TestTheChatShowsTheWorkOfATopicAndWhichTopicsWork: the turn part gives the work of a topic that goes on or waits,
// then what ended; the topics say which work and wait, both read again on processes and asks.
func TestTheChatShowsTheWorkOfATopicAndWhichTopicsWork(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch {
		case c.Command() == "work" && strings.Contains(c.Req.Prompt, "TASKHOLD"):
			select {
			case <-hold:
			case <-ctx.Done():
			}
			return provider.Result{Text: "held"}
		case c.Command() == "work":
			c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{
				{"question": "Which collection?", "options": []map[string]any{{"label": "tasks"}, {"label": "notes"}}}}})
			return provider.Result{Text: "asked"}
		default:
			var in struct{ Topic int64 }
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
				_ = json.Unmarshal([]byte(m[1]), &in)
			}
			for _, task := range []string{"TASKHOLD", "TASKASK"} {
				if strings.Contains(c.Req.Prompt, strings.ToLower(task)) {
					if out, bad := c.Tool(ctx, "master__work", map[string]any{"task": task, "topic": in.Topic}); bad {
						return provider.Result{Text: "refused: " + out}
					}
				}
			}
		}
		return provider.Result{Text: "ok"}
	}))
	defer func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
	}()

	idle := e.Say(0, "hello")
	e.MasterSaid(idle, 1)
	held := e.Say(0, "do taskhold")
	e.MasterSaid(held, 1)
	asked := e.Say(0, "do taskask")
	e.MasterSaid(asked, 1)
	e.WaitAsk()

	work := func(topic int64) (running, recent []runningWork) {
		var v struct{ Running, Recent []runningWork }
		e.Must("deck.chat_turn_get", map[string]any{"topic": fmt.Sprint(topic)}, &v)
		return v.Running, v.Recent
	}
	topics := func() map[int64]topicWork {
		var list []topicWork
		e.ChatTopics(false, &list)
		out := map[int64]topicWork{}
		for _, x := range list {
			out[x.ID] = x
		}
		return out
	}
	var running []runningWork
	e.Until("the work of the topic runs", func() bool {
		running, _ = work(held)
		return len(running) == 1 && strings.HasPrefix(running[0].Word, "runs on")
	})
	r := running[0]
	if r.Project != "master" || r.Command != "work" || r.Waits || r.Model == "" || r.Logo == "" ||
		!strings.HasPrefix(r.StartedAt, "20") || r.Open.Screen != "process" || r.Open.Record != r.ID {
		t.Fatalf("a work that goes on says its command, model and mark, when it started and opens its process: %+v", r)
	}
	running, _ = work(asked)
	if len(running) != 1 || !running[0].Waits || running[0].Tone != "warn" || running[0].Word != "waits for you" {
		t.Fatalf("a work with an open ask waits for the owner: %+v", running)
	}
	if running, recent := work(idle); len(running) != 0 || len(recent) != 0 {
		t.Fatalf("a topic that started nothing has no work: %+v %+v", running, recent)
	}
	got := topics()
	if !got[held].Busy || got[held].Waits || !strings.HasPrefix(got[held].Since, "20") ||
		!got[asked].Busy || !got[asked].Waits || got[idle].Busy {
		t.Fatalf("the topics say which work and which wait for the owner: %+v", got)
	}

	chat := e.Read("", "chat", nil).Kind("chat")[0]
	for _, topic := range []string{"processes", "asks"} {
		read := e.Read("", "chat", map[string]any{"topic": topic}).ReadOf(chat)
		if !slices.Contains(read, "topics") || !slices.Contains(read, "turn") {
			t.Fatalf("%s reads the topics and the work again: %v", topic, read)
		}
	}

	close(hold)
	var recent []runningWork
	e.Until("the work ended goes to the recent", func() bool {
		running, recent = work(held)
		return len(running) == 0 && len(recent) == 1
	})
	if recent[0].ID != r.ID || recent[0].Tone != "ok" || recent[0].Word != "done" {
		t.Fatalf("a work that ended says how: %+v", recent)
	}
	if got := topics(); got[held].Busy || !got[asked].Busy {
		t.Fatalf("a topic whose work ended works no more: %+v", got)
	}
}

// TestAWorkWaitsForTheResearchesItStarted: a work whose turn ends while the two researches it started run goes on in
// its session once, told to wait, and ends done after them; one that ends so a second time fails agent.left.
func TestAWorkWaitsForTheResearchesItStarted(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	var mu sync.Mutex
	// current is the task the test runs; the two run one after the other, as a resume names no task.
	current := "TASKWAITS"
	resumed := map[string]provider.Request{}
	var e *harness.Env
	e = harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		mu.Lock()
		task := current
		mu.Unlock()
		switch {
		case c.Req.Resume:
			// Only the work's turn goes on in its session here; a resume names no command.
			mu.Lock()
			resumed[task] = c.Req
			mu.Unlock()
			if task == "TASKLEAVES" {
				return provider.Result{Text: "Still waiting for the researches…"}
			}
			close(release)
			for _, id := range processesOn(e, "research", "TASKWAITS") {
				c.Tool(ctx, "process_get", map[string]any{"process": id, "wait": 60})
			}
			return provider.Result{Text: "both researches read"}
		case c.Command() == "research":
			if task == "TASKLEAVES" {
				<-ctx.Done()
				return provider.Result{}
			}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return provider.Result{Text: "found"}
		case c.Command() == "work":
			for i := range 2 {
				c.Tool(ctx, "master__research", map[string]any{"question": fmt.Sprintf("%s question %d", task, i)})
			}
			return provider.Result{Text: "Started two researches, waiting for them…"}
		default:
			var in struct{ Topic int64 }
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
				_ = json.Unmarshal([]byte(m[1]), &in)
			}
			for _, task := range []string{"TASKLEAVES", "TASKWAITS"} {
				if strings.Contains(c.Req.Prompt, strings.ToLower(task)) {
					c.Tool(ctx, "master__work", map[string]any{"task": task, "topic": in.Topic})
				}
			}
		}
		return provider.Result{Text: "ok"}
	}))
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	e.MasterSaid(e.Say(0, "do taskwaits"), 1)
	waits := workOn(e, "TASKWAITS")
	e.WaitState(waits, "done", "error")
	mu.Lock()
	req, ok := resumed["TASKWAITS"]
	mu.Unlock()
	if got := e.Proc(waits); got.State != "done" || !ok || req.SessionID == "" ||
		!strings.Contains(req.Prompt, "process_get with wait") || !strings.Contains(req.Prompt, "research") {
		t.Fatalf("a work whose turn ended while its researches ran goes on in its session, told to wait: %+v %v %+v", got, ok, req)
	}
	if ids := processesOn(e, "research", "TASKWAITS"); len(ids) != 2 {
		t.Fatalf("the work started two researches: %v", ids)
	}
	for _, id := range processesOn(e, "research", "TASKWAITS") {
		if got := e.Proc(id); got.State != "done" {
			t.Fatalf("the work ended after the researches it started: %+v", got)
		}
	}

	mu.Lock()
	current = "TASKLEAVES"
	mu.Unlock()
	e.MasterSaid(e.Say(0, "do taskleaves"), 1)
	leaves := workOn(e, "TASKLEAVES")
	got := e.WaitState(leaves, "done", "error")
	mu.Lock()
	_, ok = resumed["TASKLEAVES"]
	mu.Unlock()
	if f := e.Fault(leaves); got.State != "error" || f.ErrorType != "agent.left" || !ok {
		t.Fatalf("a turn that ends a second time with its researches running fails agent.left: %+v %+v %v", got, f, ok)
	}
}

// processesOn are the ids of the processes of command whose input names task, oldest first.
func processesOn(e *harness.Env, command, task string) []int64 {
	// The processes the master started, which the test does not name.
	rows := e.SQLRows(`SELECT id FROM process WHERE command = ? AND input LIKE ? ORDER BY id`, command, "%"+task+"%")
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids
}

// workOn is the id of the master's work on task, once it started.
func workOn(e *harness.Env, task string) int64 {
	var ids []int64
	e.Until("the work "+task+" starts", func() bool {
		ids = processesOn(e, "work", task)
		return len(ids) == 1
	})
	return ids[0]
}
