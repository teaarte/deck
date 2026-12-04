package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/internal/store"
	"deck2/tests/harness"
)

type recordRow struct {
	ID        int64          `json:"id"`
	Data      map[string]any `json:"data"`
	UpdatedAt string         `json:"updated_at"`
}

type changeLine struct {
	ID      int64  `json:"id"`
	Text    string `json:"text"`
	CanUndo bool   `json:"can_undo"`
}

// TestRecordUpdatePatchesAndBatches (DATA-002): a patch keeps other fields, if_updated_at refuses a changed record, a
// where changes up to max or none, and an agent's batch is one line of made without you whose undo puts it back.
func TestRecordUpdatePatchesAndBatches(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var batch string
	var bad bool
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, b := c.Tool(ctx, "record_update", map[string]any{"collection": "ideas", "where": "topic == 'b'", "patch": `{"score": 0}`, "max": 10})
		mu.Lock()
		batch, bad = out, b
		mu.Unlock()
		return provider.Result{Structured: json.RawMessage(`{"written": 0}`)}
	}))
	p := e.Project("ideas", harness.IdeasManifest)
	list := func(where string) []recordRow {
		var rows []recordRow
		e.Must("deck.records_list", map[string]any{"project": "ideas", "collection": "ideas", "where": where}, &rows)
		return rows
	}

	e.Must("deck.record_upsert", map[string]any{"project": "ideas", "collection": "ideas",
		"records": harness.Jsonl(map[string]any{"title": "one", "score": 1})}, nil)
	read := list(`{"title": "one"}`)[0]
	// Another writer, as a script, sets a field after the read.
	e.Must("deck.record_upsert", map[string]any{"project": "ideas", "collection": "ideas",
		"records": harness.Jsonl(map[string]any{"title": "one", "score": 1, "topic": "theirs"})}, nil)
	var out struct {
		Changed int `json:"changed"`
	}
	e.Must("deck.record_update", map[string]any{"record": read.ID, "patch": `{"score": 7}`}, &out)
	if got := list(`{"title": "one"}`)[0].Data; out.Changed != 1 || got["score"] != float64(7) || got["topic"] != "theirs" {
		t.Fatalf("a patch changes its field and keeps one written meanwhile: %d %v", out.Changed, got)
	}

	cur := list(`{"title": "one"}`)[0]
	at, err := store.ParseTime(cur.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	e.Refused("deck.record_update", map[string]any{"record": cur.ID, "patch": `{"score": 9}`,
		"if_updated_at": store.Time(at.Add(-time.Second))}, 409, "changed")
	e.Refused("deck.record_update", map[string]any{"record": cur.ID, "patch": `{"title": "two"}`}, 422, "key")
	e.Must("deck.record_update", map[string]any{"record": cur.ID, "patch": `{"score": 8}`, "if_updated_at": cur.UpdatedAt}, nil)

	var recs []string
	for i := range 5 {
		recs = append(recs, harness.Jsonl(map[string]any{"title": fmt.Sprintf("b%d", i), "score": i + 1, "topic": "b"}))
	}
	e.Must("deck.record_upsert", map[string]any{"project": "ideas", "collection": "ideas", "records": strings.Join(recs, "\n")}, nil)
	e.Refused("deck.record_update", map[string]any{"project": "ideas", "collection": "ideas", "where": "topic == 'b'",
		"patch": `{"score": 0}`, "max": 3}, 422, "max")
	for _, r := range list("topic == 'b'") {
		if r.Data["score"] == float64(0) {
			t.Fatalf("a where past max changes none: %v", r.Data)
		}
	}
	e.Must("deck.record_update", map[string]any{"project": "ideas", "collection": "ideas", "where": "topic == 'b'",
		"patch": `{"score": 50}`, "max": 10}, &out)
	if out.Changed != 5 || len(list("topic == 'b' && score == 50")) != 5 {
		t.Fatalf("a where within max changes the 5 records and answers 5: %d", out.Changed)
	}
	e.Must("deck.record_update", map[string]any{"project": "ideas", "collection": "ideas", "where": `{"topic": "b"}`,
		"patch": `{"score": 3}`}, nil)
	before := list("topic == 'b'")

	e.WaitState(e.Run(p, "collect"), "done")
	mu.Lock()
	if bad || !strings.Contains(batch, `"changed": 5`) && !strings.Contains(batch, `"changed":5`) {
		mu.Unlock()
		t.Fatalf("the agent's batch changes 5 records: %v %s", bad, batch)
	}
	mu.Unlock()
	if n := len(list("topic == 'b' && score == 0")); n != 5 {
		t.Fatalf("the agent's batch is made: %d", n)
	}
	var feed []changeLine
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) != 1 || !feed[0].CanUndo || !strings.Contains(feed[0].Text, "made without you") || !strings.Contains(feed[0].Text, "5 records") {
		t.Fatalf("the agent's batch is one line of made without you with its undo: %+v", feed)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": feed[0].ID}, nil)
	after := list("topic == 'b'")
	if len(after) != 5 {
		t.Fatalf("the undo keeps the 5 records: %d", len(after))
	}
	for i, r := range after {
		if r.Data["score"] != before[i].Data["score"] {
			t.Fatalf("the undo puts the records back: %v, was %v", r.Data, before[i].Data)
		}
	}
}
