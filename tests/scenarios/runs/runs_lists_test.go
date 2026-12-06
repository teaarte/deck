package runs

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// listsScript calls deck.records_list of the module itself and prints its rows with the header of what it left out.
const listsScript = `import json, os, sys, urllib.request
req = urllib.request.Request(os.environ["DECK_URL"] + "/commands/deck.records_list", data=b'{"collection": "items"}',
    headers={"Authorization": "Bearer " + os.environ["DECK_TOKEN"], "Content-Type": "application/json"})
with urllib.request.urlopen(req, timeout=30) as r:
    print(json.dumps({"rows": json.loads(r.read().decode()), "left": r.headers.get("Deck-Left-Out", "")}))
`

// TestAListAnAgentCallsIsShort: a list a process calls gives each row its id, title and state with one line of the
// fields it left out, and the fields it asks for; the owner's calls and screens get the rows whole.
func TestAListAnAgentCallsIsShort(t *testing.T) {
	// spec: CMD-033, DCMD-001
	t.Parallel()
	var mu sync.Mutex
	said := map[string][]string{}
	live := harness.WithConfig(func(c *app.Config) { c.QuestionWait = 5 * time.Minute })
	e := harness.New(t, live, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "collect" {
			d := c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{
				{"question": "Which topic?", "header": "Topic", "options": []map[string]any{{"label": "go"}, {"label": "rust"}}}}})
			if d == nil {
				return provider.Fail(fault.TaskFailed, "no answer")
			}
			return provider.Result{Structured: json.RawMessage(`{"written": 0}`)}
		}
		calls := map[string]map[string]any{
			"processes_list": {}, "records_list": {"project": "ideas", "collection": "ideas"}, "asks_list": {},
			"processes_list fields": {"fields": []string{"id", "command"}},
			"records_list fields":   {"project": "ideas", "collection": "ideas", "fields": []string{"id", "data.score"}},
		}
		for name, in := range calls {
			tool, _, _ := strings.Cut(name, " ")
			out, _ := c.Said(ctx, tool, in)
			mu.Lock()
			said[name] = out
			mu.Unlock()
		}
		return provider.Result{Text: "read"}
	}))
	ideas := e.Project("ideas", harness.IdeasManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "ideas", "collection": "ideas", "records": harness.Jsonl(
		map[string]any{"title": "alpha", "score": 7, "topic": "go"})}, nil)
	e.Run(ideas, "collect")
	e.WaitAsk()
	e.MasterAwake()
	e.UseModels("master.review")
	var r struct{ Process int64 }
	e.Must("master.review", map[string]any{}, &r)
	e.WaitState(r.Process, "done")

	short := map[string][]string{"processes_list": {"id", "title", "state"}, "records_list": {"id", "key", "title"},
		"asks_list": {"id", "headline", "kind"}}
	for name, brief := range short {
		out := said[name]
		var rows []map[string]any
		if len(out) != 2 || json.Unmarshal([]byte(out[0]), &rows) != nil || len(rows) == 0 {
			t.Fatalf("%s gives the master rows and one line: %q", name, out)
		}
		for _, row := range rows {
			if keys := slices.Collect(maps.Keys(row)); slices.ContainsFunc(keys, func(k string) bool { return !slices.Contains(brief, k) }) {
				t.Fatalf("%s gives a process only %v of a row: %v", name, brief, keys)
			}
		}
		if !strings.Contains(out[1], name+" gave only "+strings.Join(brief, ", ")) || !strings.Contains(out[1], "left out") ||
			!strings.Contains(out[1], "fields") {
			t.Fatalf("%s says which fields it left out: %q", name, out[1])
		}
	}
	if !strings.Contains(said["processes_list"][1], "command") || !strings.Contains(said["records_list"][1], "data") {
		t.Fatalf("the line names the fields left out: %q", said)
	}
	var procs []struct {
		ID      int64
		Command string
		Title   string
	}
	if out := said["processes_list fields"]; len(out) != 1 || json.Unmarshal([]byte(out[0]), &procs) != nil || len(procs) == 0 || procs[0].Command == "" {
		t.Fatalf("a process gets the fields it asks for, with no line: %q", out)
	}
	var recs []struct {
		ID   int64
		Data struct{ Score int }
	}
	if out := said["records_list fields"]; len(out) != 1 || json.Unmarshal([]byte(out[0]), &recs) != nil || len(recs) != 1 || recs[0].Data.Score != 7 {
		t.Fatalf("a record's field comes when asked: %q", out)
	}

	var owner []map[string]any
	e.Must("deck.processes_list", nil, &owner)
	if len(owner) == 0 || owner[0]["command"] == nil || owner[0]["started_at"] == nil {
		t.Fatalf("the owner's call gets the rows whole: %v", owner)
	}
	owner = nil
	e.Must("deck.records_list", map[string]any{"project": "ideas", "collection": "ideas"}, &owner)
	if len(owner) != 1 || owner[0]["data"] == nil {
		t.Fatalf("the owner's records come whole: %v", owner)
	}
	owner = nil
	e.Must("deck.asks_list", nil, &owner)
	if len(owner) == 0 || owner[0]["text"] == nil {
		t.Fatalf("the owner's asks come whole: %v", owner)
	}
	if v := e.Read("ideas", "main", nil); !v.Shows("alpha") {
		t.Fatalf("the owner's screen reads its rows whole: %v", v.Data)
	}

	e.Project("tools", harness.ScriptManifest("collect", "", ""))
	e.Must("deck.record_upsert", map[string]any{"project": "tools", "collection": "items", "records": harness.Jsonl(
		map[string]any{"name": "one", "size": 2})}, nil)
	e.SaveScript("tools", "scripts/main.py", listsScript)
	p := e.WaitState(e.Start("tools", "collect", nil), "done", "error")
	var got struct {
		Rows []map[string]any
		Left string
	}
	if json.Unmarshal(p.Result, &got) != nil || len(got.Rows) != 1 || got.Rows[0]["data"] != nil || got.Rows[0]["key"] != "one" ||
		!strings.Contains(got.Left, "left out") || !strings.Contains(got.Left, "data") {
		t.Fatalf("a script's list is short too, its line in the header Deck-Left-Out: %+v %s", p, p.Result)
	}
}
