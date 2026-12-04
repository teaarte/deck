package chat

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAWorkAsksInItsTopic: a work shows a choice in its reply's topic and waits till its term; the answer resumes its
// session with no reply of the master, and past the term the wait ends by its silence. spec: MST-031
func TestAWorkAsksInItsTopic(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var resumed []provider.Request
	sessions := map[string]bool{}
	var replies atomic.Int32
	var from atomic.Int64
	e := harness.New(t, harness.WithConfig(harness.WithTTL), harness.WithClock(), harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		// Only the works resume here; a resumed turn names no command.
		if c.Req.Resume {
			mu.Lock()
			defer mu.Unlock()
			resumed = append(resumed, c.Req)
			return provider.Result{Text: "Counted the picked collection."}
		}
		if c.Command() != "work" {
			replies.Add(1)
			return harness.HandOver(ctx, c, &from)
		}
		mu.Lock()
		sessions[c.Req.SessionID] = true
		mu.Unlock()
		out, bad := c.Tool(ctx, "chat_block_show", map[string]any{"block": `{"type": "choice", "title": "Collection",
  "options": [{"label": "tasks"}, {"label": "notes"}]}`})
		if bad || !strings.Contains(out, "deck resumes this session") {
			return provider.Result{Text: "refused: " + out}
		}
		return provider.Result{Text: "Asked which collection."}
	}))

	topic := e.Say(0, "count the records")
	a := e.WaitAsk()
	if a.Kind != "question" || a.Process == 0 {
		t.Fatalf("the choice of a work is a question of its process: %+v", a)
	}
	work := a.Process
	e.WaitState(work, "waiting:answer")
	var expires string
	// The term of the ask, which deck shows only in its own words.
	_ = e.SQLRow(`SELECT expires_at FROM ask WHERE id = ?`, a.ID).Scan(&expires)
	w := e.Proc(work).Wait
	if w == nil || w.Reason != "answer" || w.On != fmt.Sprint(a.ID) || w.Until != expires ||
		expires < e.Clock.Now().Add(23*time.Hour).UTC().Format("2006-01-02T15:04:05.000Z") {
		t.Fatalf("the work waits for the answer till the term of confirm_hours: %+v, ask expires %q", w, expires)
	}
	var block *shownMessage
	for _, m := range shownIn(e, topic) {
		if m.Block != nil && m.Block.Type == "choice" {
			block = &m
		}
	}
	if block == nil || !strings.Contains(string(block.Block.Data), `ask_answer"`) {
		t.Fatalf("the topic holds the choice of the work with its buttons: %+v", shownIn(e, topic))
	}

	e.Must("deck.ask_answer", map[string]any{"ask": a.ID, "answer": "tasks"}, nil)
	e.WaitState(work, "done")
	mu.Lock()
	if len(resumed) != 1 || !sessions[resumed[0].SessionID] || !strings.Contains(resumed[0].Prompt, "tasks") {
		mu.Unlock()
		t.Fatalf("the answer resumes the same session of the work with the answer: %+v", resumed)
	}
	mu.Unlock()
	e.Told(topic, "done", "en")
	if n := replies.Load(); n != 1 {
		t.Fatalf("the answer to a work starts no reply of the master: %d replies", n)
	}
	for _, m := range shownIn(e, topic) {
		if m.Role == "owner" && m.Text != "count the records" {
			t.Fatalf("the answer to a work is no message of the owner in the topic: %+v", m)
		}
		if m.Block != nil && m.Block.Type == "choice" && (m.Block.Answered == nil || m.Block.Answered.Choice != "tasks") {
			t.Fatalf("the block keeps the owner's answer: %+v", m.Block)
		}
	}

	e.Say(0, "count again")
	var second harness.Ask
	e.Until("the second work asks", func() bool {
		for _, q := range e.Asks() {
			if q.Kind == "question" && q.Process != 0 && q.Process != work {
				second = q
				return true
			}
		}
		return false
	})
	e.WaitState(second.Process, "waiting:answer")
	e.Clock.Add(25 * time.Hour)
	e.Tick()
	e.WaitState(second.Process, "done")
	mu.Lock()
	defer mu.Unlock()
	if e.AskState(second.ID) != "expired" || len(resumed) != 2 || !strings.Contains(resumed[1].Prompt, process.NoAnswer) {
		t.Fatalf("past its term the wait ends by its silence and the work goes on without the answer: ask %s, %+v", e.AskState(second.ID), resumed)
	}
}
