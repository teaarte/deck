package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAMarkThatCannotBeReadRefusesTheCall: a marked turn whose row deck cannot read makes neither a way out nor a
// write, which would go unmarked; once the row reads again, the way out is a question of a marked turn.
func TestAMarkThatCannotBeReadRefusesTheCall(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"ok": true}`) })
	var mu sync.Mutex
	var got []string
	refused := false
	done := make(chan struct{})
	var e *harness.Env
	e = harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		var id int64
		// The turn's process, whose id the fake agent is not given.
		e.SQLRow(`SELECT id FROM process WHERE command = 'work' ORDER BY id DESC LIMIT 1`).Scan(&id)
		c.Tool(ctx, "web_fetch", map[string]any{"url": svc.URL + "/page"})
		// A row the reader cannot scan, a state deck reaches no other way.
		e.SQL(`UPDATE process SET not_by_schema = 'unreadable' WHERE id = ?`, id)
		post, postFailed := c.Tool(ctx, "notes__post", map[string]any{"text": "unread"})
		write, writeFailed := c.Tool(ctx, "record_upsert", map[string]any{"collection": "counts", "records": harness.Jsonl(map[string]any{"n": 1, "ok": true})})
		// The row as deck wrote it.
		e.SQL(`UPDATE process SET not_by_schema = 0 WHERE id = ?`, id)
		again, _ := c.Tool(ctx, "notes__post", map[string]any{"text": "read"})
		mu.Lock()
		got = []string{post, write, again}
		refused = postFailed && writeFailed
		mu.Unlock()
		close(done)
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	m := harness.Manifest(fmt.Sprintf(`{
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads its notes"}, {"right": "send", "what": ["post"], "why": "posts a note"}],
  "collections": [{"name": "counts", "description": "Counts", "key": "n",
    "schema": {"type": "object", "properties": {"n": {"type": "integer"}, "ok": {"type": "boolean"}}, "required": ["n"], "additionalProperties": false}}],
  "tools": {"http": [{"name": "post", "description": "Posts a note.", "method": "POST", "url": "%s/notes",
    "input": {"type": "object", "properties": {"text": {"type": "string"}}}, "body": {"text": "{{text}}"}}]},
  "commands": [`+harness.AgentCommand("work", "")+`]}`, svc.URL))
	e.Project("notes", m)
	e.Grant("notes", "send", "post")
	id := e.Start("notes", "work", nil)
	// The row reads again before the test reads it.
	<-done
	e.WaitState(id, "done", "waiting:answer", "failed")
	mu.Lock()
	seen, both := append([]string(nil), got...), refused
	mu.Unlock()
	if len(seen) != 3 {
		t.Fatalf("the agent made its three calls: %v", seen)
	}
	if !both || strings.Contains(seen[0], `"waiting"`) {
		t.Fatalf("a way out and a write of an unread mark are refused: %v", seen[:2])
	}
	if n := len(svc.To("/notes")); n != 0 {
		t.Fatalf("no post went: %d", n)
	}
	var records int
	// The records of the collection, which no screen of this module shows.
	e.SQLRow(`SELECT count(*) FROM record WHERE collection = 'counts'`).Scan(&records)
	if records != 0 {
		t.Fatalf("nothing was written unmarked: %d records", records)
	}
	if !strings.Contains(seen[2], `"waiting"`) {
		t.Fatalf("the restored turn is asked as a marked one: %s", seen[2])
	}
	as := e.Asks()
	if len(as) != 1 || as[0].Always != "" || as[0].Work != "" || !strings.Contains(as[0].Waits, "the module read the internet (") {
		t.Fatalf("one question of once, which says why: %+v", as)
	}
}

// TestAMarkThatCannotReadWhatACallNamesRefusesIt: a marked turn's write naming a process whose row deck cannot read
// is refused, as the module it writes is unknown. spec: GATE-018, DGATE-011
func TestAMarkThatCannotReadWhatACallNamesRefusesIt(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"ok": true}`) })
	var mu sync.Mutex
	var first int64
	var out string
	bad := false
	done := make(chan struct{})
	var e *harness.Env
	e = harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		mu.Lock()
		named := first
		mu.Unlock()
		if named == 0 {
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		}
		c.Tool(ctx, "web_fetch", map[string]any{"url": svc.URL + "/page"})
		// A row the reader cannot scan, a state deck reaches no other way.
		e.SQL(`UPDATE process SET not_by_schema = 'unreadable' WHERE id = ?`, named)
		told, failed := c.Tool(ctx, "process_tell", map[string]any{"process": named, "text": "unread"})
		// The row as deck wrote it.
		e.SQL(`UPDATE process SET not_by_schema = 0 WHERE id = ?`, named)
		mu.Lock()
		out, bad = told, failed
		mu.Unlock()
		close(done)
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	m := harness.Manifest(`{
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads its notes"}],
  "commands": [` + harness.AgentCommand("work", "") + `]}`)
	e.Project("notes", m)
	id := e.Start("notes", "work", nil)
	e.WaitState(id, "done")
	mu.Lock()
	first = id
	mu.Unlock()
	e.Start("notes", "work", nil)
	<-done
	mu.Lock()
	defer mu.Unlock()
	if !bad || !strings.Contains(out, "the mark of its writer could not be read") {
		t.Fatalf("a marked call naming an unread process is refused before it runs: %s", out)
	}
}
