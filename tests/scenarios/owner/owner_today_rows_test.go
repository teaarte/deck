package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTodayListsWhatWaitsAsRowsWithItsProcessesUnder (SCR-023): what waits is rows, each opening its ask card, a
// process that waits under its ask, not in Running; an ask set aside is a row of the folded Set aside.
func TestTodayListsWhatWaitsAsRowsWithItsProcessesUnder(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	var n atomic.Int64
	e := harness.New(t, harness.WithClock(), harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, _ := c.Tool(ctx, "notes__post", map[string]any{"id": fmt.Sprint(n.Add(1)), "text": "hi", "why": "the owner asked to post it"})
		return provider.Result{Text: out, Structured: json.RawMessage(`{}`)}
	}))
	e.Project("notes", harness.ManifestWith(harness.PostManifest(svc.URL, ""), `"title": "Notes"`))
	e.Secret("notes", "svc", "k")
	run := e.Start("notes", "work", nil)
	e.Until("the run's ask", func() bool { return len(e.Asks()) == 1 })
	_, tok := e.Token("terminal", "notes.*")
	if code, out := e.As(tok).Call("notes.post", map[string]any{"id": "b", "text": "by the token"}); code != 200 {
		t.Fatalf("the token's call waits for the owner: %d %s", code, out)
	}
	e.Until("two asks", func() bool { return len(e.Asks()) == 2 })

	rows := rowsOf(e, "Decisions")
	if len(rows) != 2 {
		t.Fatalf("two asks are two rows: %+v", rows)
	}
	if !slices.ContainsFunc(rows, func(r harness.ListItem) bool { return strings.Contains(r.Meta, "Work") }) {
		t.Fatalf("the process that waits stands under its ask: %+v", rows)
	}
	for _, r := range rows {
		if r.Title == "" || r.Text != "" || r.Details != "" || !strings.Contains(r.Meta, "notes") || len(r.Actions) != 1 {
			t.Fatalf("a row is one line: the module and its opener: %+v", r)
		}
		a := r.Actions[0]
		if a["role"] != "opens" || a["screen"] != "cockpit" || fmt.Sprint(a["params"].(map[string]any)["focus"]) != fmt.Sprint(r.ID) {
			t.Fatalf("a row opens its ask card on Today: %+v", a)
		}
	}
	for _, r := range e.CockpitRunning() {
		if fmt.Sprint(r.ID) == fmt.Sprint(run) {
			t.Fatalf("a process that waits for the owner is not in Running: %+v", r)
		}
	}

	e.Must("deck.ask_later", map[string]any{"ask": rows[0].ID}, nil)
	left := rowsOf(e, "Decisions")
	if len(left) != 1 || fmt.Sprint(left[0].ID) == fmt.Sprint(rows[0].ID) {
		t.Fatalf("the ask set aside leaves the rows: %+v", left)
	}
	aside := rowsOf(e, "Set aside")
	if len(aside) != 1 || fmt.Sprint(aside[0].ID) != fmt.Sprint(rows[0].ID) || aside[0].Title != rows[0].Title || len(aside[0].Actions) != 1 {
		t.Fatalf("the ask set aside is a row of Set aside: %+v", aside)
	}
	for _, r := range []harness.ListItem{left[0], aside[0]} {
		e.Must("deck.ask_answer", map[string]any{"ask": r.ID, "answer": "deny"}, nil)
	}
	e.Until("nothing waits", func() bool { return len(e.Asks()) == 0 })
	if d := e.ScreenBlock("", "cockpit", "Decisions", nil); string(d["state"]) != `"empty"` || string(d["empty"]) != `"All decided"` {
		t.Fatalf("all decided while nothing waits: %s %s", d["state"], d["empty"])
	}
}

// rowsOf are the rows of a list of Today by its title.
func rowsOf(e *harness.Env, block string) []harness.ListItem {
	e.T.Helper()
	return harness.BlockData[[]harness.ListItem](e.T, e.ScreenBlock("", "cockpit", block, nil)["items"])
}

// TestReadAllClearsWhatWasWithoutAConfirm (SCR-023): Read all asks nothing; a failure's row is its run's title and a
// short reason, its stderr under details; one word dismisses a row; Read all clears the failures too.
func TestReadAllClearsWhatWasWithoutAConfirm(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("tools", harness.ManifestWith(harness.ScriptManifest("run", "", ""), `"title": "Tools"`))
	e.SaveScript("tools", "scripts/main.py", "raise KeyError('source')\n")
	e.WaitState(e.Start("tools", "run", nil), "error")
	e.Must("deck.owner_notify", map[string]any{"project": "tools", "text": "a note"}, nil)

	was := e.ScreenBlock("", "cockpit", "What was", nil)
	head := harness.BlockData[[]map[string]any](t, was["head"])
	if len(head) != 1 || head[0]["verb"] != "read_all" || head[0]["confirm"] != nil {
		t.Fatalf("Read all asks nothing before it reads: %+v", head)
	}
	items := harness.BlockData[[]harness.ListItem](t, was["items"])
	i := slices.IndexFunc(items, func(it harness.ListItem) bool { return it.Tone == "error" })
	if len(items) != 2 || i < 0 {
		t.Fatalf("a note and a failure: %+v", items)
	}
	f := items[i]
	if f.Title != "Run" || f.Text == "" || strings.Contains(f.Text+f.Meta+f.Title, "KeyError") || !strings.Contains(f.Details, "KeyError") ||
		!strings.Contains(f.Meta, "Tools") {
		t.Fatalf("a failure is its run's title, a short reason and its module, the stderr under details: %+v", f)
	}
	for _, it := range items {
		for _, a := range it.Actions {
			switch a["command"] {
			case "deck.process_dismiss", "deck.feed_mark_read", "deck.health_mark_seen":
				if a["verb"] != "mark_read" {
					t.Fatalf("one word dismisses a row: %+v", a)
				}
			}
		}
	}
	e.Must("deck.feed_mark_read", map[string]any{"all": true}, nil)
	if left := rowsOf(e, "What was"); len(left) != 0 {
		t.Fatalf("Read all clears the notes and the failures: %+v", left)
	}
}

// TestAnOutwardCallByAnAlwaysAnswerIsDoneWithoutYou (GATE-017): a call in the owner's name allowed always is a line of
// Done without you by the module's title, made by its agent's tool, its script through its door or its schedule.
func TestAnOutwardCallByAnAlwaysAnswerIsDoneWithoutYou(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "g1"}`) })
	clock := &harness.Clock{At: harness.T0}
	e := harness.New(t, harness.WithClock(clock), harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, _ := c.Tool(ctx, "posts__post", map[string]any{"text": "by the agent"})
		return provider.Result{Text: out, Structured: json.RawMessage(`{}`)}
	}))
	e.Project("posts", harness.Manifest(`{"title": "Posts", "commands": [
    {"name": "main", "title": "Digest", "description": "Runs the script.",
     "input": {"type": "object", "properties": {"method": {"type": "string"}, "form": {"type": "string"}}},
     "result": {"type": "object"}, "executor": {"type": "script", "script": "main"}},
    {"name": "tell", "title": "Tell", "description": "Posts by the agent.", "result": {"type": "object"}, "executor": {"type": "agent", "prompt": "Post."}},
    {"name": "daily", "title": "Daily", "description": "Posts the day.", "input": {"type": "object", "properties": {"text": {"type": "string"}}},
     "executor": {"type": "tool", "tool": "post"}}],
  "scripts": [{"name": "main", "file": "scripts/main.py", "runtime": "python"}],
  "triggers": [{"command": "daily", "cron": "0 9 * * *", "params": {"text": "by the schedule"}}],
  "tools": {"http": [{"name": "post", "description": "Posts a note", "method": "POST", "url": "`+svc.URL+`/items",
    "input": {"type": "object", "properties": {"text": {"type": "string"}}}}]},
  "rights": [{"right": "send", "what": ["post", "daily"], "why": "posts notes in the owner's name"}]}`))
	e.SaveScript("posts", "scripts/main.py", harness.DeckCallScript)
	e.Grant("posts", "send", "post", "daily")

	e.WaitState(e.Start("posts", "tell", nil), "done")
	if got := e.ScriptCall("posts", "posts.post", map[string]any{"text": "by the script"}); got.Status != 200 {
		t.Fatalf("the script posts: %+v", got)
	}
	for range 2 {
		clock.Add(26 * time.Hour)
		e.Schedule()
	}
	e.Until("the schedule posted", func() bool {
		var ps []struct{ Command, State string }
		e.Must("deck.processes_list", map[string]any{"project": "posts", "command": "daily"}, &ps)
		return len(ps) > 0 && ps[0].State == "done"
	})

	var feed []struct{ Text, Author, Module string }
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	authors := map[string]bool{}
	for _, f := range feed {
		if strings.Contains(f.Text, "made without you") && f.Module == "Posts" {
			authors[strings.Split(f.Author, ":")[0]] = true
		}
	}
	if !authors["agent"] || !authors["script"] || !authors["trigger"] {
		t.Fatalf("each call in the owner's name by always is a line of Done without you: %+v", feed)
	}
	rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("", "cockpit", "Done without you", map[string]any{"dialog": "changes"})["rows"])
	if len(rows) != len(feed) || !slices.ContainsFunc(rows, func(r harness.ScreenRow) bool { return slices.Contains(r.Cells, any("Posts")) }) {
		t.Fatalf("Done without you lists them by the module's title: %+v", rows)
	}
}
