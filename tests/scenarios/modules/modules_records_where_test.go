package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/tests/harness"
)

// TestAnEditByFilterHoldsNoWriteWhileItSearches (DATA-002): record_update with where searches and checks max while
// another holds the writer, and patches only records as it found them.
func TestAnEditByFilterHoldsNoWriteWhileItSearches(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	// A call that waited for the held writer would answer only after the test's wait.
	e.App.Store.Wait = time.Hour
	p := e.Project("ideas", harness.IdeasManifest)
	var recs []string
	for i := range 4 {
		recs = append(recs, harness.Jsonl(map[string]any{"title": fmt.Sprintf("b%d", i), "score": i + 1, "topic": "b"}))
	}
	e.Must("deck.record_upsert", map[string]any{"project": "ideas", "collection": "ideas", "records": strings.Join(recs, "\n")}, nil)
	var rows []recordRow
	e.Must("deck.records_list", map[string]any{"project": "ideas", "collection": "ideas", "where": "topic == 'b'"}, &rows)

	hold, held := make(chan struct{}), make(chan struct{})
	free := make(chan error, 1)
	go func() {
		// The store itself: another write that holds deck's one writer and changes a record the search will find.
		free <- e.App.Store.Tx(context.Background(), func(ctx context.Context, q *db.Queries) error {
			r := rows[0]
			r.Data["score"] = 99
			b, _ := json.Marshal(r.Data)
			_, err := q.UpdateRecordData(ctx, db.UpdateRecordDataParams{Data: string(b), Now: store.Time(e.App.Store.Now().Add(time.Hour)),
				ID: r.ID, ProjectID: p, Collection: "ideas", Key: r.Data["title"].(string)})
			close(held)
			<-hold
			return err
		})
	}()
	<-held
	released := false
	release := func() {
		if !released {
			released = true
			close(hold)
			if err := harness.Receive(t, "the held transaction to commit", free); err != nil {
				t.Fatal(err)
			}
		}
	}
	defer release()

	refused := make(chan string, 1)
	go func() {
		code, body := e.Call("deck.record_update", map[string]any{"project": "ideas", "collection": "ideas", "where": "topic == 'b'",
			"patch": `{"score": 0}`, "max": 3})
		refused <- fmt.Sprintf("%d %s", code, body)
	}()
	if got := harness.Receive(t, "a where past max refused while the writer is held", refused); !strings.HasPrefix(got, "422") || !strings.Contains(got, "max") {
		t.Fatalf("a where past max is refused before it waits for the writer: %s", got)
	}

	answer := make(chan string, 1)
	go func() {
		code, body := e.Call("deck.record_update", map[string]any{"project": "ideas", "collection": "ideas", "where": "topic == 'b'",
			"patch": `{"score": 0}`, "max": 10})
		answer <- fmt.Sprintf("%d %s", code, body)
	}()
	e.Until("the edit by filter to search, then wait for the writer", func() bool {
		buf := make([]byte, 1<<20)
		s := string(buf[:runtime.Stack(buf, true)])
		for g := range strings.SplitSeq(s, "\n\n") {
			if strings.Contains(g, "records.(*Service).updateWhere") && strings.Contains(g, "store.(*Store).writer") {
				return true
			}
		}
		return false
	})
	release()
	if got := harness.Receive(t, "the edit by filter after the writer is free", answer); !strings.HasPrefix(got, "409") || !strings.Contains(got, "changed while where searched") {
		t.Fatalf("a record changed between the search and the write refuses the edit: %s", got)
	}
	e.Must("deck.records_list", map[string]any{"project": "ideas", "collection": "ideas", "where": "score == 0"}, &rows)
	if len(rows) != 0 {
		t.Fatalf("a refused edit by filter changes none: %d", len(rows))
	}

	var out struct {
		Changed int `json:"changed"`
	}
	e.Must("deck.record_update", map[string]any{"project": "ideas", "collection": "ideas", "where": "topic == 'b'", "patch": `{"score": 0}`, "max": 10}, &out)
	e.Must("deck.records_list", map[string]any{"project": "ideas", "collection": "ideas", "where": "score == 0"}, &rows)
	if out.Changed != 4 || len(rows) != 4 {
		t.Fatalf("the edit called again changes the 4 records: %d %d", out.Changed, len(rows))
	}
}
