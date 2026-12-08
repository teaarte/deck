package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"deck2/internal/gateway"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

// reachCall is one tool call a turn of the master makes, and what it got.
type reachCall struct {
	Key  string         `json:"key"`
	Tool string         `json:"tool"`
	In   map[string]any `json:"in"`
	Bad  bool           `json:"bad"`
	Out  string         `json:"out"`
}

// TestTheMasterReachesModulesByItsGrants: the master reads a module's data by its grant data, writes it and changes the
// module by its grant modules, reaches its own without them; deck.right_set stays the owner's. spec: GATE-002, MST-009
func TestTheMasterReachesModulesByItsGrants(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var next []reachCall
	release := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "collect" {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return provider.Result{Structured: json.RawMessage(`{"written": 0}`)}
		}
		mu.Lock()
		calls := next
		next = nil
		mu.Unlock()
		for i, call := range calls {
			calls[i].Out, calls[i].Bad = c.Tool(ctx, call.Tool, call.In)
		}
		out, _ := json.Marshal(calls)
		return provider.Result{Text: string(out)}
	}))
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	e.Project("notes", harness.Declared(harness.IdeasManifest))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "ideas",
		"records": harness.Jsonl(map[string]any{"title": "IDEAWORD", "score": 7})}, nil)
	e.Must("deck.document_save", map[string]any{"project": "master", "name": "memory/likes.md", "kind": "memory",
		"text": harness.Fact("likes", "user", "LIKEWORD the owner likes short notes")}, nil)
	var recs []struct{ ID int64 }
	e.Must("deck.records_list", map[string]any{"project": "notes", "collection": "ideas"}, &recs)
	if len(recs) != 1 {
		t.Fatalf("one idea: %+v", recs)
	}
	e.Must("deck.document_save", map[string]any{"project": "notes", "name": "memory/plan.md", "kind": "memory",
		"text": harness.Fact("plan", "project", "PLANWORD the ideas go out on Fridays")}, nil)
	var plan struct{ ID int64 }
	e.Must("deck.document_get", map[string]any{"project": "notes", "name": "memory/plan.md"}, &plan)
	var scripts [2]struct {
		ID       int64
		Revision int64
	}
	for i, name := range []string{"scripts/keep.py", "scripts/drop.py"} {
		for _, text := range []string{"print(1)\n", "print(2)\n"} {
			e.Must("deck.document_save", map[string]any{"project": "notes", "name": name, "kind": "script", "text": text}, nil)
		}
		e.Must("deck.document_get", map[string]any{"project": "notes", "name": name}, &scripts[i])
	}
	var triggers []struct {
		ID      int64
		Project string
	}
	e.Must("deck.triggers_list", map[string]any{"project": "notes"}, &triggers)
	if len(triggers) != 1 {
		t.Fatalf("one trigger of the module: %+v", triggers)
	}
	var skill struct {
		Text     string
		Revision int64
	}
	e.Must("deck.document_get", map[string]any{"name": "skills/memory/SKILL.md"}, &skill)

	turn := func(calls ...reachCall) map[string]reachCall {
		t.Helper()
		mu.Lock()
		next = calls
		mu.Unlock()
		said := e.MasterSaid(e.Say(0, "reach"), 1)[0].Text
		var got []reachCall
		if err := json.Unmarshal([]byte(said), &got); err != nil || len(got) != len(calls) {
			t.Fatalf("the master's turn made its calls: %v %s", err, said)
		}
		out := map[string]reachCall{}
		for _, g := range got {
			out[g.Key] = g
		}
		return out
	}
	call := func(tool string, in map[string]any) reachCall { return reachCall{Key: tool, Tool: tool, In: in} }
	named := func(key, tool string, in map[string]any) reachCall { return reachCall{Key: key, Tool: tool, In: in} }

	got := turn(
		call("records_list", map[string]any{"project": "notes", "collection": "ideas", "fields": []string{"id", "data"}}),
		call("record_get", map[string]any{"record": recs[0].ID}),
		call("project_create", map[string]any{"name": "sketch", "manifest": harness.PlainManifest}),
		call("notes__collect", map[string]any{}),
		call("owner_notify", map[string]any{"project": "notes", "text": "NOTEWORD the ideas are in"}),
		call("right_set", map[string]any{"project": "master", "right": "data", "subject": "*", "answer": "no"}),
		call("data_read", map[string]any{"project": "notes"}),
		call("document_get", map[string]any{"document": plan.ID}),
		call("memory_search", map[string]any{"query": "PLANWORD"}),
		call("processes_list", map[string]any{"project": "notes", "fields": []string{"id", "command"}}),
		call("record_update", map[string]any{"record": recs[0].ID, "patch": `{"score": 8}`}),
	)
	for _, tool := range []string{"records_list", "record_get", "project_create", "notes__collect", "owner_notify", "data_read", "document_get", "memory_search", "processes_list", "record_update"} {
		if got[tool].Bad {
			t.Fatalf("with its grant the master calls %s: %s", tool, got[tool].Out)
		}
	}
	if !strings.Contains(got["records_list"].Out, "IDEAWORD") || !strings.Contains(got["record_get"].Out, "IDEAWORD") ||
		!strings.Contains(got["document_get"].Out, "PLANWORD") || !strings.Contains(got["memory_search"].Out, "memory/plan.md") ||
		!strings.Contains(got["processes_list"].Out, `"collect"`) {
		t.Fatalf("with its grant the master reads the module's data: %+v", got)
	}
	if !got["right_set"].Bad {
		t.Fatalf("deck.right_set stays the owner's: %s", got["right_set"].Out)
	}
	var started struct{ Process int64 }
	if err := json.Unmarshal([]byte(got["notes__collect"].Out), &started); err != nil || started.Process == 0 {
		t.Fatalf("the master started a command of the module: %v %s", err, got["notes__collect"].Out)
	}

	// A manifest that does not grant it: deck grants it again only at its start.
	e.SQL(`DELETE FROM right_grant WHERE name = 'data' AND project_id = (SELECT id FROM project WHERE builtin = 1)`)
	got = turn(
		call("records_list", map[string]any{"project": "notes", "collection": "ideas"}),
		call("record_get", map[string]any{"record": recs[0].ID}),
		named("own memory", "document_get", map[string]any{"project": "master", "name": "memory/likes.md"}),
		call("data_read", map[string]any{"project": "notes"}),
		call("document_get", map[string]any{"document": plan.ID}),
		call("memory_search", map[string]any{"query": "PLANWORD"}),
		call("processes_list", map[string]any{"project": "notes"}),
		call("document_propose", map[string]any{"name": "skills/memory/SKILL.md", "if_revision": skill.Revision,
			"text": skill.Text + "\n- A lesson that repeats belongs in the skill.\n", "reason": "the lessons say the same"}),
		call("process_get", map[string]any{"process": started.Process}),
		call("process_stop", map[string]any{"process": started.Process}),
		call("spend_list", map[string]any{}),
		call("spend_days_list", map[string]any{}),
		call("manifest_save", map[string]any{"project": "sketch", "manifest": harness.PlainManifest}),
		call("record_upsert", map[string]any{"project": "notes", "collection": "ideas", "records": harness.Jsonl(map[string]any{"title": "NEWWORD", "score": 1})}),
		named("update where", "record_update", map[string]any{"project": "notes", "collection": "ideas", "where": `{"score": 8}`, "patch": `{"score": 2}`}),
		call("record_update", map[string]any{"record": recs[0].ID, "patch": `{"score": 1}`}),
		call("document_save", map[string]any{"project": "notes", "name": "notes/plan.md", "kind": "doc", "text": "SAVEWORD"}),
		named("own save", "document_save", map[string]any{"project": "master", "name": "notes/own.md", "kind": "doc", "text": "OWNWORD"}),
		call("document_revert", map[string]any{"document": scripts[0].ID, "revision": 1}),
		call("document_delete", map[string]any{"document": scripts[1].ID}),
		call("trigger_pause", map[string]any{"trigger": triggers[0].ID, "paused": true}),
		call("project_pause", map[string]any{"project": "notes", "paused": false}),
	)
	// spec: GATE-002, MST-009
	// Its data right only reads: it writes by its right modules.
	for _, tool := range []string{"record_upsert", "update where", "record_update", "document_save", "own save"} {
		if got[tool].Bad {
			t.Fatalf("without the data grant the master's write %s goes by its right modules: %s", tool, got[tool].Out)
		}
	}
	ideas := func() map[string]any {
		t.Helper()
		var left []struct{ Data map[string]any }
		e.Must("deck.records_list", map[string]any{"project": "notes", "collection": "ideas"}, &left)
		out := map[string]any{}
		for _, r := range left {
			out[r.Data["title"].(string)] = r.Data["score"]
		}
		return out
	}
	if left := ideas(); len(left) != 2 || left["IDEAWORD"] != float64(1) || left["NEWWORD"] != float64(1) {
		t.Fatalf("the master's writes by its right modules changed the module's records: %+v", left)
	}
	if !got["records_list"].Bad || !strings.Contains(got["records_list"].Out, "the master holds no right data on notes.ideas") ||
		!got["record_get"].Bad || strings.Contains(got["record_get"].Out, "IDEAWORD") {
		t.Fatalf("without its grant the master's read of the module's data is refused: %+v", got)
	}
	if !got["data_read"].Bad || !got["document_get"].Bad || strings.Contains(got["document_get"].Out, "PLANWORD") ||
		got["memory_search"].Bad || strings.Contains(got["memory_search"].Out, "memory/plan.md") || !got["processes_list"].Bad {
		t.Fatalf("without its grant the master reads no data folder, document, search hit or run of the module: %+v", got)
	}
	if got["own memory"].Bad || !strings.Contains(got["own memory"].Out, "LIKEWORD") {
		t.Fatalf("the master reads its own memory: %s", got["own memory"].Out)
	}
	// The master outside a process of it reads the built-in project's documents as its own too.
	var likes struct{ ID int64 }
	e.Must("deck.document_get", map[string]any{"project": "master", "name": "memory/likes.md"}, &likes)
	for command, in := range map[string]string{"deck.document_get": fmt.Sprintf(`{"document": %d}`, likes.ID), "deck.memory_search": `{"query": "LIKEWORD"}`} {
		r, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: registry.MasterIn(1), Command: command, Input: []byte(in)})
		if out, _ := json.Marshal(r.Data); err != nil || !strings.Contains(string(out), "likes") {
			t.Fatalf("the master outside a process reads its own memory by %s: %v %s", command, err, out)
		}
	}
	for _, tool := range []string{"document_propose", "process_get", "process_stop", "spend_list", "spend_days_list", "manifest_save",
		"document_revert", "document_delete", "trigger_pause", "project_pause"} {
		if got[tool].Bad {
			t.Fatalf("without the data grant the master still calls %s: %s", tool, got[tool].Out)
		}
	}

	// Without the right modules its change of another module is refused; its own project stays its own.
	e.SQL(`DELETE FROM right_grant WHERE name = 'modules' AND project_id = (SELECT id FROM project WHERE builtin = 1)`)
	got = turn(
		call("manifest_save", map[string]any{"project": "sketch", "manifest": harness.PlainManifest, "reason": "again"}),
		call("document_revert", map[string]any{"document": scripts[0].ID, "revision": 2}),
		call("document_delete", map[string]any{"document": scripts[0].ID}),
		named("delete by name", "document_delete", map[string]any{"project": "notes", "name": "scripts/keep.py"}),
		call("process_stop", map[string]any{"process": started.Process}),
		call("record_upsert", map[string]any{"project": "notes", "collection": "ideas", "records": harness.Jsonl(map[string]any{"title": "LASTWORD", "score": 1})}),
		call("record_update", map[string]any{"record": recs[0].ID, "patch": `{"score": 3}`}),
		named("update where", "record_update", map[string]any{"project": "notes", "collection": "ideas", "where": `{"score": 1}`, "patch": `{"score": 3}`}),
		call("record_delete", map[string]any{"record": recs[0].ID}),
		call("collection_delete", map[string]any{"project": "notes", "collection": "ideas"}),
		named("save", "document_save", map[string]any{"project": "notes", "name": "notes/plan.md", "kind": "doc", "text": "SAVEWORD2"}),
		call("process_rework", map[string]any{"process": started.Process, "remark": "REWORKWORD"}),
		call("trigger_run", map[string]any{"trigger": triggers[0].ID}),
		call("trigger_pause", map[string]any{"trigger": triggers[0].ID, "paused": false}),
		call("project_pause", map[string]any{"project": "notes", "paused": true}),
		named("own memory", "document_get", map[string]any{"project": "master", "name": "memory/likes.md"}),
		named("own save", "document_save", map[string]any{"project": "master", "name": "notes/own.md", "kind": "doc", "text": "OWNWORD2"}),
		named("own delete", "document_delete", map[string]any{"project": "master", "name": "notes/own.md"}),
		call("project_create", map[string]any{"name": "sketch2", "manifest": harness.PlainManifest}),
	)
	if !got["manifest_save"].Bad || !strings.Contains(got["manifest_save"].Out, "the master holds no right modules on sketch") {
		t.Fatalf("without its grant the master's save of a module's manifest is refused: %s", got["manifest_save"].Out)
	}
	// spec: GATE-002, DGATE-002
	// A collection_delete may first wait for the owner's yes; it is not made either way (ideas below).
	if c := got["collection_delete"]; !strings.Contains(c.Out, `"waiting"`) && (!c.Bad || !strings.Contains(c.Out, "the master holds no right modules on notes")) {
		t.Fatalf("without its grant modules the master's collection_delete of the module is refused: %s", c.Out)
	}
	for _, tool := range []string{"document_revert", "document_delete", "delete by name", "process_stop", "record_upsert", "record_update",
		"update where", "record_delete", "save", "process_rework", "trigger_run", "trigger_pause", "project_pause"} {
		if !got[tool].Bad || !strings.Contains(got[tool].Out, "the master holds no right modules on notes") {
			t.Fatalf("without its grant modules the master's %s of the module is refused: %s", tool, got[tool].Out)
		}
	}
	for command, in := range map[string]string{"deck.project_cover_set": `{"project": "notes", "file": "cover.png"}`,
		"deck.widget_layer_set": `{"project": "notes", "size": "1x1", "file": "layer.png"}`} {
		_, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: registry.MasterIn(1), Command: command, Input: []byte(in)})
		if err == nil || !strings.Contains(err.Error(), "the master holds no right modules on notes") {
			t.Fatalf("without its grant modules the master's %s of the module is refused: %v", command, err)
		}
	}
	for _, tool := range []string{"own memory", "own save", "own delete", "project_create"} {
		if got[tool].Bad {
			t.Fatalf("without its grant modules the master still reaches its own: %s %s", tool, got[tool].Out)
		}
	}
	var keep struct{ Revision int64 }
	e.Must("deck.document_get", map[string]any{"document": scripts[0].ID}, &keep)
	var paused []struct {
		Own     bool `json:"own_paused"`
		Project bool `json:"project_paused"`
	}
	e.Must("deck.triggers_list", map[string]any{"project": "notes"}, &paused)
	if left := ideas(); keep.Revision != 3 || len(paused) != 1 || !paused[0].Own || paused[0].Project || len(left) != 2 || left["IDEAWORD"] != float64(1) {
		t.Fatalf("the refused changes left the module as the granted ones made it: %+v %+v %+v", keep, paused, left)
	}
	close(release)
	e.WaitState(started.Process, "stopped", "done", "error")
	for _, n := range e.Notes() {
		if strings.Contains(n.Text, "NOTEWORD") {
			return
		}
	}
	t.Fatalf("the master's note is in the feed: %+v", e.Notes())
}
