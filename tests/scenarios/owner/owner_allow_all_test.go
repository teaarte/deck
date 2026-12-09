package owner

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// threePosts is a module whose script posts three notes of three subjects, each waiting for the owner's yes.
func threePosts(t *testing.T, e *harness.Env) {
	t.Helper()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e.Project("notes", harness.Manifest(fmt.Sprintf(`{"commands": [{"name": "run", "title": "Run", "description": "Posts three notes.",
    "result": {"type": "object"}, "executor": {"type": "script", "script": "main"}}],
  "scripts": [{"name": "main", "file": "scripts/main.py", "runtime": "python"}],
  "tools": {"http": [{"name": "post", "description": "Posts a note", "method": "POST", "url": "%s/items/{id}",
    "body": {"text": "{text}"}, "input": {"type": "object", "properties": {"id": {"type": "string"}, "text": {"type": "string"}}, "required": ["id", "text"]}}]},
  "rights": [{"right": "send", "what": ["post"], "why": "posts notes to the service"}]}`, svc.URL)))
	e.SaveScript("notes", "scripts/main.py", harness.PythonLib+`
got = [deck("notes.post", {"id": i, "text": "hi " + i})[0] for i in ["a", "b", "c"]]
print(json.dumps({"got": got}))
`)
	if p := e.WaitState(e.Start("notes", "run", nil), "done", "error"); !strings.Contains(string(p.Result), "[202,202,202]") {
		t.Fatalf("each post waits for the owner: %+v", p)
	}
}

// TestAllowAllAnswersEveryOnePressAskAndLeavesTheRest: Today's Allow all allows each request a press may answer, each
// the owner's consent in the journal; a sign-in and a module to enable, whose yes is more than a press, stay. spec: SCR-041
func TestAllowAllAnswersEveryOnePressAskAndLeavesTheRest(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	threePosts(t, e)
	e.Must("deck.project_import", map[string]any{"starter": "free-models"}, nil)
	// A sign-in to a site, as a module's run that needs one leaves it.
	e.SQL(`INSERT INTO ask (workspace_id, project_id, kind, text, payload) VALUES (1, ?, 'sign_in', 'Sign in to the service', '{"site": "example.org"}')`,
		e.ProjectID("notes"))
	var before []approval
	e.Until("three requests, a draft and a sign-in", func() bool {
		before = approvals(e)
		return len(before) == 5
	})
	kinds := map[string]int{}
	for _, a := range before {
		kinds[a.Kind]++
	}
	if kinds["call"] != 3 || kinds["enable"] != 1 || kinds["sign_in"] != 1 {
		t.Fatalf("three requests, a draft and a sign-in wait: %+v", before)
	}

	head := harness.BlockData[[]map[string]any](t, e.ScreenBlock("", "cockpit", "Decisions", nil)["head"])
	if len(head) != 2 || head[0]["label"] != "Allow all" || head[0]["command"] != "deck.ask_answer" || head[0]["confirm"] != nil ||
		head[0]["primary"] != true || head[1]["command"] != "deck.auto_mode_set" {
		t.Fatalf("Decisions' head has one Allow all in the accent, asking nothing more, then Auto mode: %+v", head)
	}
	params, _ := head[0]["params"].(map[string]any)
	if also, _ := params["also"].([]any); params["answer"] != "allow" || params["all"] != true || len(also) != 4 {
		t.Fatalf("Allow all names every ask the list shows: %+v", params)
	}
	var got struct{ Answered, Skipped []int64 }
	e.Must("deck.ask_answer", params, &got)
	if len(got.Answered) != 3 || len(got.Skipped) != 2 {
		t.Fatalf("one press allows the three requests and skips the rest: %+v", got)
	}

	left := approvals(e)
	if len(left) != 2 || slices.ContainsFunc(left, func(a approval) bool { return a.Kind == "call" }) {
		t.Fatalf("the sign-in and the draft stay: %+v", left)
	}
	for _, id := range got.Answered {
		var answer, state string
		// The answer an ask keeps, which deck shows nowhere.
		e.SQLRow(`SELECT answer, state FROM ask WHERE id = ?`, id).Scan(&answer, &state)
		if answer != "allow" || state != "answered" {
			t.Fatalf("each request is answered by the owner's own yes: %d %s %s", id, answer, state)
		}
	}
	if done := slices.DeleteFunc(e.Journal(), func(r harness.JournalRow) bool { return r.Tool != "notes.post" || r.Outcome != "done" }); len(done) != 3 {
		t.Fatalf("each call allowed goes and is journaled: %+v", e.Journal())
	}
	if code, out := e.Call("deck.ask_answer", map[string]any{"ask": left[0].ID, "also": []int64{left[1].ID}, "answer": "allow", "all": true}); code != 422 {
		t.Fatalf("Allow all with nothing a press may answer is refused: %d %s", code, out)
	}
	if code, out := e.Call("deck.ask_answer", map[string]any{"ask": left[0].ID, "answer": "allow_always", "all": true}); code != 422 {
		t.Fatalf("Allow all only allows once: %d %s", code, out)
	}
	// Allow all keeps no right, which only allow_always with a fresh passkey keeps: the same posts ask again.
	if p := e.WaitState(e.Start("notes", "run", nil), "done", "error"); !strings.Contains(string(p.Result), "[202,202,202]") {
		t.Fatalf("after Allow all each post waits for the owner again: %+v", p)
	}
}

// TestTheIslandsCountIsItsAsks: the island gives no count of the attention, nor a line of auto mode while it is off; the
// pill counts the asks it gives, the same rows as Today's Decisions, after each answer. spec: SCR-036, DSCR-032
func TestTheIslandsCountIsItsAsks(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	threePosts(t, e)
	var m map[string]json.RawMessage
	e.Must("deck.widget_get", map[string]any{"widget": "island"}, &m)
	if parts := harness.ChatParts(t, m); len(parts) != 5 || parts["count"] != nil || parts["attention"] != nil || string(parts["state"]) != `"ask"` || string(parts["auto"]) != `""` {
		t.Fatalf("the island reads the attention's state and line, no count of it: %s", m["data"])
	}
	for n := 3; n >= 0; n-- {
		r := island(e)
		rows := approvals(e)
		if r.Count != int64(n) || len(rows) != n || (n > 0) != (r.State == "ask") {
			t.Fatalf("the pill counts the island's asks, the rows of Decisions: %d %d %+v", n, len(rows), r)
		}
		for i, a := range rows {
			if r.Ask[i].ID != a.ID {
				t.Fatalf("the island's asks are Decisions' rows: %+v %+v", r.Ask, rows)
			}
		}
		if n > 0 {
			e.Answer(rows[0].ID, "allow")
		}
	}
}
