package owner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// askingEnv is deck with a module whose run waits on its call for the owner, and the run.
func askingEnv(t *testing.T) (*harness.Env, int64) {
	t.Helper()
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
	return e, run
}

// titles are the titles of the blocks of Today in their order, its dialog left out.
func titles(e *harness.Env) []string {
	e.T.Helper()
	var out []string
	for _, b := range e.Read("", "cockpit", nil).Blocks {
		if b.Kind != "dialog" {
			out = append(out, b.Title)
		}
	}
	return out
}

// TestTodayDrawsNoEmptyBlockAndNoTitle (SCR-023): with nothing in them Decisions, Set aside, For a while, Running and
// What was are not drawn; once asks come, Decisions stands first and Set aside second.
func TestTodayDrawsNoEmptyBlockAndNoTitle(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	for _, b := range []string{"Decisions", "Set aside", "For a while", "Running", "What was"} {
		if slices.Contains(titles(e), b) {
			t.Fatalf("an empty %s is not drawn: %v", b, titles(e))
		}
	}
	if v := e.Read("", "cockpit", nil); v.Shows("All decided") || v.Shows("Nothing new") {
		t.Fatalf("no text stands for an empty block: %v", titles(e))
	}

	e, _ = askingEnv(t)
	_, tok := e.Token("terminal", "notes.*")
	if code, out := e.As(tok).Call("notes.post", map[string]any{"id": "b", "text": "by the token"}); code != 200 {
		t.Fatalf("the token's call waits for the owner: %d %s", code, out)
	}
	e.Until("two asks", func() bool { return len(e.Asks()) == 2 })
	e.Must("deck.ask_later", map[string]any{"ask": e.Asks()[1].ID}, nil)
	e.Must("deck.owner_notify", map[string]any{"project": "notes", "text": "a note"}, nil)
	got := titles(e)
	if len(got) < 3 || got[0] != "Decisions" || got[1] != "Set aside" || !slices.Contains(got, "What was") {
		t.Fatalf("Decisions first, Set aside second, then the rest: %v", got)
	}
}

// TestGotItHidesAPausedModuleUntilItsPauseChanges (SCR-023): Got it hides a paused module until its pause changes, and
// Set aside until another ask is set aside, on every device of the owner.
func TestGotItHidesAPausedModuleUntilItsPauseChanges(t *testing.T) {
	t.Parallel()
	e, _ := askingEnv(t)
	phone := e.Device("phone")
	shows := func(call func(string, any) (int, []byte), block string) bool {
		t.Helper()
		code, out := call("deck.screen_get", map[string]any{"screen": "cockpit"})
		if code != 200 {
			t.Fatalf("Today: %d %s", code, out)
		}
		return bytes.Contains(out, []byte(block))
	}

	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": true}, nil)
	resume := e.Button("", "cockpit", nil, "deck.project_pause", map[string]any{"project": "notes"})
	gotIt := e.Button("", "cockpit", nil, "deck.setting_set", map[string]any{"name": "seen_pauses", "value": "notes@"})
	if resume == nil || gotIt["label"] != "Got it" {
		t.Fatalf("a paused module has Resume and Got it: %+v %+v", resume, gotIt)
	}
	if code, out := e.Press(gotIt); code != 200 {
		t.Fatalf("Got it: %d %s", code, out)
	}
	if shows(e.Call, "Notes paused until") || shows(phone.Call, "Notes paused until") {
		t.Fatal("Got it hides the paused module on every device")
	}
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": false}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": true}, nil)
	if !shows(phone.Call, "Notes paused until") {
		t.Fatal("paused again after a resume, the module shows again")
	}
	if code, out := e.Press(gotIt); code != 200 {
		t.Fatalf("Got it again: %d %s", code, out)
	}
	until := e.Clock.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": true, "until": until}, nil)
	if !shows(phone.Call, "Notes paused until") {
		t.Fatal("a change of its pause shows the module again")
	}
	var pauses []struct{ Project, Seen string }
	e.Must("deck.project_pauses_list", nil, &pauses)
	i := slices.IndexFunc(pauses, func(p struct{ Project, Seen string }) bool { return p.Project == "notes" })
	if i < 0 {
		t.Fatalf("the paused module is listed: %+v", pauses)
	}
	if code, out := e.Press(e.Button("", "cockpit", nil, "deck.setting_set", map[string]any{"name": "seen_pauses", "value": pauses[i].Seen})); code != 200 {
		t.Fatalf("Got it to a pause with a term: %d %s", code, out)
	}
	if shows(phone.Call, "Notes paused until") {
		t.Fatal("Got it hides a pause with a term")
	}
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": false}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": true, "until": until}, nil)
	if !shows(phone.Call, "Notes paused until") {
		t.Fatal("a resume forgets the Got it to a pause with a term: paused again to the same end, the module shows")
	}
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": false}, nil)

	e.Must("deck.ask_later", map[string]any{"ask": e.Asks()[0].ID}, nil)
	aside := e.Button("", "cockpit", nil, "deck.setting_set", map[string]any{"name": "seen_aside"})
	if code, out := e.Press(aside); code != 200 {
		t.Fatalf("Got it of Set aside: %d %s", code, out)
	}
	if shows(e.Call, `"Set aside"`) || shows(phone.Call, `"Set aside"`) {
		t.Fatal("Got it hides Set aside on every device")
	}
	_, tok := e.Token("terminal", "notes.*")
	if code, out := e.As(tok).Call("notes.post", map[string]any{"id": "b", "text": "by the token"}); code != 200 {
		t.Fatalf("the token's call waits for the owner: %d %s", code, out)
	}
	e.Until("the token's ask", func() bool { return len(e.Asks()) == 1 })
	e.Must("deck.ask_later", map[string]any{"ask": e.Asks()[0].ID}, nil)
	if !shows(phone.Call, `"Set aside"`) || len(e.TodayRows("Set aside")) != 2 {
		t.Fatalf("another ask set aside shows Set aside again, with both: %+v", e.TodayRows("Set aside"))
	}
}

// TestEveryRunTheIslandNamesIsInTodayWithStop (SCR-023, SCR-036): a run whose ask is set aside is named by the pill
// by its module and stands in Running with what it waits for, its opener and Stop; Stop ends it and the pill leaves it.
func TestEveryRunTheIslandNamesIsInTodayWithStop(t *testing.T) {
	t.Parallel()
	e, run := askingEnv(t)
	if r := e.CockpitRunning(); len(r) != 0 {
		t.Fatalf("a run under its ask in Decisions is not in Running: %+v", r)
	}
	e.Must("deck.ask_later", map[string]any{"ask": e.Asks()[0].ID}, nil)

	var pill struct {
		State, Line string
		Working     int64
	}
	e.Must("deck.attention_get", nil, &pill)
	if pill.State != "working" || pill.Line != "Notes is working" {
		t.Fatalf("the pill names the run's module and its state: %+v", pill)
	}
	rows := e.CockpitRunning()
	i := slices.IndexFunc(rows, func(r harness.ListItem) bool { return fmt.Sprint(r.ID) == fmt.Sprint(run) })
	if i < 0 || rows[i].Text == "" {
		t.Fatalf("the run the pill names is in Running with what it waits for: %q %+v", pill.Line, rows)
	}
	var open, stop map[string]any
	for _, a := range rows[i].Actions {
		switch {
		case a["screen"] == "process":
			open = a
		case a["command"] == "deck.process_stop":
			stop = a
		}
	}
	if open == nil || stop == nil || fmt.Sprint(stop["params"].(map[string]any)["process"]) != fmt.Sprint(run) {
		t.Fatalf("a Running row opens its run and has Stop: %+v", rows[i].Actions)
	}
	if code, out := e.Press(stop); code != 200 {
		t.Fatalf("Stop: %d %s", code, out)
	}
	e.Until("the pill leaves the run", func() bool {
		e.Must("deck.attention_get", nil, &pill)
		return pill.Working == 0 && pill.State != "working"
	})
	if r := e.CockpitRunning(); len(r) != 0 {
		t.Fatalf("a stopped run leaves Running: %+v", r)
	}
}

// TestTodayShowsAnInstructionForAWhileWithItsTerm (MST-036): an instruction in force stands in Today with its term
// after the decisions, and Cancel ends it.
func TestTodayShowsAnInstructionForAWhileWithItsTerm(t *testing.T) {
	t.Parallel()
	e, _ := askingEnv(t)
	end := harness.T0.Add(24 * time.Hour).Format(time.DateOnly)
	e.Must("deck.document_save", map[string]any{"project": "notes", "name": "memory/weather.md", "kind": "memory",
		"text": "---\nname: weather\ndescription: Watch the weather in Italy\ntype: instruction\nexpires: " + end + "\n---\n\nWatch the weather in Italy\n"}, nil)
	if got := titles(e); slices.Index(got, "For a while") < slices.Index(got, "Decisions") {
		t.Fatalf("the decisions stand before what holds for a while: %v", got)
	}
	items := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "cockpit", "For a while", nil)["items"])
	if len(items) != 1 || items[0].Title != "Watch the weather in Italy" || items[0].Text != "until "+end || items[0].Meta != "notes" {
		t.Fatalf("the instruction shows with its term and module: %+v", items)
	}
	var held []struct{ Document int64 }
	e.Must("deck.memory_instructions_list", map[string]any{}, &held)
	cancel := e.Button("", "cockpit", nil, "deck.document_delete", map[string]any{"document": held[0].Document})
	if cancel["confirm"] != true {
		t.Fatalf("Cancel asks before it ends the instruction: %+v", cancel)
	}
	if code, out := e.Press(cancel); code != 200 {
		t.Fatalf("Cancel: %d %s", code, out)
	}
	if slices.Contains(titles(e), "For a while") {
		t.Fatalf("a cancelled instruction leaves Today, and the empty block with it: %v", titles(e))
	}
}
