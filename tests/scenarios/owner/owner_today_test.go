package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/store"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// twoRunsManifest has two commands of the schedule: look only reads, keep writes a record.
var twoRunsManifest = harness.Manifest(`{"collections": [{"name": "items", "description": "An item.", "key": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}}, "required": ["name"]}}],
  "commands": [
    {"name": "look", "title": "Look", "description": "Reads the items.", "result": {"type": "object"},
     "executor": {"type": "script", "script": "look"}},
    {"name": "keep", "title": "Keep", "description": "Writes an item.", "result": {"type": "object"},
     "executor": {"type": "script", "script": "keep"}}],
  "scripts": [{"name": "look", "file": "scripts/look.py", "runtime": "python"}, {"name": "keep", "file": "scripts/keep.py", "runtime": "python"}],
  "triggers": [{"command": "look", "cron": "0 9 * * *"}, {"command": "keep", "cron": "0 9 * * *"}]}`)

// doneToday is the number the line of the day of Today says.
func doneToday(e *harness.Env) string {
	e.T.Helper()
	var lines []struct{ ID, Title string }
	e.Must("deck.today_get", nil, &lines)
	i := slices.IndexFunc(lines, func(l struct{ ID, Title string }) bool { return l.ID == "day" })
	if i < 0 {
		e.T.Fatalf("Today has a line of the day: %+v", lines)
	}
	return lines[i].Title
}

// TestDoneTodayCountsTheOwnersDayWithoutEmptyRuns: the line of the day counts every run done since the owner's
// midnight, more than a page of them, but not the runs of the schedule that only read; it does not go down.
func TestDoneTodayCountsTheOwnersDayWithoutEmptyRuns(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	p := e.Project("jobs", twoRunsManifest)
	e.SaveScript("jobs", "scripts/look.py", harness.PythonLib+`
st, out = deck("deck.records_list", {"collection": "items"})
print(json.dumps({"updated": []}))
`)
	e.SaveScript("jobs", "scripts/keep.py", harness.PythonLib+`
st, out = deck("deck.record_upsert", {"collection": "items", "records": json.dumps({"name": "a"})})
print(json.dumps({"updated": ["a"]}))
`)
	today := store.Time(harness.T0.Add(-time.Hour))
	yesterday := store.Time(harness.T0.Add(-9 * time.Hour))
	insert := func(n int, finished, key string, wrote int) {
		for range n {
			// Runs done earlier, more than a test runs in its time.
			e.SQL(`INSERT INTO process (project_id, command, kind, state, retry_key, wrote, started_at, finished_at)
				VALUES (?, 'look', 'script', 'done', ?, ?, ?, ?)`, p, key, wrote, finished, finished)
		}
	}
	insert(600, today, "", 0)
	insert(300, today, "trigger:1", 0)
	insert(5, today, "trigger:1", 1)
	insert(40, yesterday, "", 0)
	if got := doneToday(e); got != "Done today: 605" {
		t.Fatalf("the day counts every run done since midnight, past a page, but the empty runs of the schedule: %s", got)
	}

	e.Clock.Add(time.Hour + time.Minute)
	e.Schedule()
	e.Until("both runs of the schedule to end", func() bool {
		n := 0
		for _, r := range e.Procs() {
			if r.Project == "jobs" && r.Trigger != 0 && slices.Contains([]string{"done", "error", "stopped"}, r.State) {
				n++
			}
		}
		return n == 2
	})
	if got := doneToday(e); got != "Done today: 606" {
		t.Fatalf("a run of the schedule that wrote counts, one that only read does not: %s", got)
	}
	var ru []struct{ ID, Title string }
	e.Must("deck.today_get", map[string]any{"lang": "ru"}, &ru)
	if !slices.ContainsFunc(ru, func(l struct{ ID, Title string }) bool {
		return strings.HasPrefix(l.Title, fmt.Sprint("Сделано сегодня: 606"))
	}) {
		t.Fatalf("the day is told in the owner's words: %+v", ru)
	}
}

// TestTodayHealthAndTheScheduleSayOneThing: a schedule that failed is one failure on Today, on Health with its
// count and on top of the Schedule, each with its way to run it again; closed once, it is red nowhere.
func TestTodayHealthAndTheScheduleSayOneThing(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))

	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	var ts []struct {
		ID           int64
		Title        string
		ProjectTitle string `json:"project_title"`
		NextAt       string `json:"next_at"`
		LastAt       string `json:"last_at"`
		Failure      string
		LastTone     string `json:"last_tone"`
		LastProcess  int64  `json:"last_process"`
	}
	read := func() {
		ts = nil
		e.Must("deck.triggers_list", map[string]any{"project": "digest", "lang": "ru"}, &ts)
	}
	read()
	if len(ts) != 1 || ts[0].Title != "work" || ts[0].ProjectTitle != "digest" || ts[0].NextAt == "" || ts[0].LastAt != "" {
		t.Fatalf("the schedule says what runs, of which module, and when next: %+v", ts)
	}
	e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, nil)
	read()
	e.WaitState(ts[0].LastProcess, "error")
	read()
	if ts[0].Failure == "" || ts[0].LastTone != "error" || ts[0].LastAt == "" {
		t.Fatalf("a failed last run is a failure of the schedule with when it ran: %+v", ts)
	}
	if h := today(e, ""); h.Failed != 1 {
		t.Fatalf("Today counts the failure: %+v", h)
	}
	broken := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Broken now", nil)["items"])
	if len(broken) != 1 || broken[0].Details != ts[0].Failure && !strings.Contains(broken[0].Details, "the model is down") || !hasLabel(broken[0].Actions, "Run again") {
		t.Fatalf("Health says the same failure with a way to run it again: %+v", broken)
	}
	counted := false
	for _, m := range e.ScreenMessages("", "settings", nil) {
		counted = counted || strings.Contains(string(m["updateComponents"]), `"count":"failures"`)
	}
	if !counted {
		t.Fatal("the tab of Health counts the failures")
	}
	top := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "schedule", "Did not pass", nil)["items"])
	if len(top) != 1 || !strings.Contains(top[0].Title, "work") || !hasLabel(top[0].Actions, "Run again") {
		t.Fatalf("the schedule says on top what did not pass: %+v", top)
	}
	runs := harness.BlockData[struct {
		Items []map[string]any `json:"items"`
	}](t, e.ScreenBlock("", "schedule", "What runs by itself", nil)["value"]).Items
	runs = slices.DeleteFunc(runs, func(r map[string]any) bool { return r["title"] != "work" })
	if len(runs) != 1 || !strings.Contains(fmt.Sprint(runs[0]["failure"]), "the model is down") {
		t.Fatalf("the timeline marks the run that did not pass, as on top: %+v", runs)
	}

	var got []struct{ Label, Command string }
	raw, _ := json.Marshal(broken[0].Actions)
	_ = json.Unmarshal(raw, &got)
	i := slices.IndexFunc(got, func(a struct{ Label, Command string }) bool { return a.Label == "Got it" })
	if i < 0 || got[i].Command != "deck.process_dismiss" {
		t.Fatalf("got it closes the failure: %+v", got)
	}
	e.Must("deck.process_dismiss", map[string]any{"process": ts[0].LastProcess}, nil)
	read()
	if h := today(e, ""); h.Failed != 0 || ts[0].Failure != "" || ts[0].LastTone == "error" {
		t.Fatalf("a closed failure is red nowhere: %+v %+v", h, ts)
	}
	if broken := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Broken now", nil)["items"]); len(broken) != 0 {
		t.Fatalf("Health is quiet again: %+v", broken)
	}
}

// TestTodayShowsWhatToDecideNotTheMechanics: a decision leads with its module, its diff under the details; a run shows
// its module, one internet sign and a pause, no number, command or host; read all counts. spec: SCR-023, SCR-034
func TestTodayShowsWhatToDecideNotTheMechanics(t *testing.T) {
	t.Parallel()
	page := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><body><p>Work on the new list.</p></body></html>`)
	})
	hold := make(chan struct{})
	saved := make(chan string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "save" {
			c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/a"})
			out, _ := c.Tool(ctx, "document_save", map[string]any{"name": "prompt.md", "text": "Work on the new list.", "reason": "the page asked"})
			saved <- out
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		}
		select {
		case <-hold:
		case <-ctx.Done():
		}
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	defer close(hold)
	e.Project("jobs", harness.Manifest(`{"writes": ["prompt.md"],
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads the pages it works from"}],
  "commands": [`+harness.AgentCommand("save", "")+`, `+harness.AgentCommand("work", "")+`],
  "triggers": [{"command": "work", "cron": "0 9 * * *"}]}`))
	e.Must("deck.document_save", map[string]any{"project": "jobs", "name": "prompt.md", "kind": "prompt", "text": "Work."}, nil)
	e.Start("jobs", "save", nil)
	select {
	case out := <-saved:
		if !strings.Contains(out, `"waiting"`) {
			t.Fatalf("a marked turn's save of its prompt waits for the owner: %s", out)
		}
	case <-time.After(harness.Within(time.Minute)):
		t.Fatal("the agent saves")
	}
	decisions := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "cockpit", "Decisions", nil)["items"])
	if len(decisions) != 1 || !strings.Contains(decisions[0].Title, "jobs") {
		t.Fatalf("the decision leads with its module: %+v", decisions)
	}
	if d := decisions[0]; strings.Contains(d.Text, "+ Work on the new list.") || !strings.Contains(d.Details, "+ Work on the new list.") {
		t.Fatalf("the diff is under the details, not in the text: %+v", d)
	}

	var ts []struct{ ID int64 }
	e.Must("deck.triggers_list", map[string]any{"project": "jobs"}, &ts)
	if len(ts) != 1 {
		t.Fatalf("one trigger: %+v", ts)
	}
	var run struct{ Process int64 }
	e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, &run)
	e.Until("the run of the schedule to start", func() bool {
		for _, p := range e.Procs() {
			if p.Trigger == ts[0].ID && p.State == "running" {
				run.Process = p.ID
				return true
			}
		}
		return false
	})
	// The hosts a box reaches, which the fake agent's run opens nowhere.
	e.SQL(`UPDATE process SET opens = ? WHERE id = ?`, `{"hosts": ["a.example.com", "b.example.com", "c.example.com"]}`, run.Process)
	type row struct {
		harness.ListItem
		Marks []struct{ Text, Icon string }
	}
	var items []row
	if err := json.Unmarshal(e.ScreenBlock("", "cockpit", "Running", nil)["items"], &items); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(items, func(it row) bool { return it.Title == "work" })
	if i < 0 {
		t.Fatalf("the run of the schedule is a running row: %+v", items)
	}
	r := items[i]
	if r.Meta != "jobs" || strings.Contains(r.Details+r.Text, "#") || strings.Contains(r.Details+r.Text+r.Meta, "jobs.work") ||
		strings.Contains(r.Title+r.Text+r.Details+r.Meta, "example.com") {
		t.Fatalf("the row names its module, with no process number, command or host: %+v", r)
	}
	if len(r.Marks) != 1 || r.Marks[0].Icon != "world" || r.Marks[0].Text != "Goes to the internet" {
		t.Fatalf("one sign that the work goes to the internet: %+v", r.Marks)
	}
	i = slices.IndexFunc(r.Actions, func(a map[string]any) bool { return a["verb"] == "pause" })
	if i < 0 || r.Actions[i]["command"] != "deck.trigger_pause" || slices.ContainsFunc(r.Actions, func(a map[string]any) bool { return a["verb"] == "stop" }) {
		t.Fatalf("the row pauses the trigger that started it; stop stays on the process: %+v", r.Actions)
	}
	var ru []row
	_ = json.Unmarshal(e.ScreenBlock("", "cockpit", "Running", map[string]any{"lang": "ru"})["items"], &ru)
	ru = slices.DeleteFunc(ru, func(x row) bool { return x.Title != "work" })
	if len(ru) != 1 || len(ru[0].Marks) != 1 || ru[0].Marks[0].Text != words.In("ru")["Goes to the internet"] {
		t.Fatalf("the sign is in the owner's words: %+v", ru)
	}
	raw, err := os.ReadFile(filepath.Join(harness.Root, "internal/app/screens/shipped/cockpit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var screen struct {
		Blocks []struct {
			Title string
			Item  map[string]string
		}
	}
	if err := json.Unmarshal(raw, &screen); err != nil {
		t.Fatal(err)
	}
	for _, b := range screen.Blocks {
		if b.Title != "Running" {
			continue
		}
		for key, expr := range b.Item {
			if strings.Contains(expr, "marks") {
				t.Fatalf("the row binds online, never the hosts of marks: %s %q", key, expr)
			}
		}
		if !strings.Contains(b.Item["marks"], "online") {
			t.Fatalf("the sign binds online: %q", b.Item["marks"])
		}
	}

	for _, text := range []string{"one", "two", "three"} {
		e.Must("deck.owner_notify", map[string]any{"project": "jobs", "text": "note " + text}, nil)
	}
	e.Must("deck.feed_mark_read", map[string]any{"all": true}, nil)
	var params string
	// The params of a line of a call that needed no right, which calls_list shows nowhere.
	_ = e.SQLRow(`SELECT params FROM tool_call WHERE tool = 'deck.feed_mark_read' ORDER BY id DESC LIMIT 1`).Scan(&params)
	if !strings.Contains(params, `"read": 3`) {
		t.Fatalf("read all says in its line how many notes it read: %q", params)
	}
	if _, title := cockpitDialog(e, "changes"); title != "Done without you" {
		t.Fatalf("the dialog of what was done without you is named so: %q", title)
	}
}

// cockpitDialog is the id of the dialog of the cockpit by its name and the label of the button that opens it.
func cockpitDialog(e *harness.Env, name string) (string, string) {
	e.T.Helper()
	comps := map[string]map[string]any{}
	for _, m := range e.ScreenMessages("", "cockpit", nil) {
		var u struct {
			Components []map[string]any `json:"components"`
		}
		_ = json.Unmarshal(m["updateComponents"], &u)
		for _, c := range u.Components {
			comps[fmt.Sprint(c["id"])] = c
		}
	}
	for id, c := range comps {
		content, _ := c["content"].(string)
		if c["component"] == "Modal" && comps[content]["name"] == name {
			label, _ := comps[fmt.Sprint(c["trigger"])]["child"].(string)
			text, _ := comps[label]["text"].(string)
			return id, text
		}
	}
	return "", ""
}

func hasLabel(acts []map[string]any, label string) bool {
	return slices.ContainsFunc(acts, func(a map[string]any) bool { return a["label"] == label })
}

// TestTodayTakesTheButtonsOfADecisionFromItsRow: the buttons of what waits are said once, by asks_list, and Today
// shows those, as the chat does.
func TestTodayTakesTheButtonsOfADecisionFromItsRow(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	_, tok := e.Token("asker", "deck.model_set")
	if code, out := e.As(tok).Call("deck.model_set", map[string]any{"connection": "none", "model": "x"}); code != 200 || !strings.Contains(string(out), `"waiting"`) {
		t.Fatalf("a token's call waits for the owner: %d %s", code, out)
	}
	var asks []struct{ Actions []map[string]any }
	e.Must("deck.asks_list", map[string]any{"lang": "ru"}, &asks)
	if len(asks) != 1 || len(asks[0].Actions) < 3 {
		t.Fatalf("a decision carries its buttons: %+v", asks)
	}
	items := harness.BlockData[[]harness.ListItem](t, e.Screen("", "cockpit", map[string]any{"lang": "ru"})["b0"]["items"])
	verbs := func(acts []map[string]any) []string {
		var out []string
		for _, a := range acts {
			out = append(out, fmt.Sprint(a["verb"], a["label"], a["hold"]))
		}
		return out
	}
	// Today adds only Explain (GATE-039) before them.
	if len(items) != 1 || len(items[0].Actions) == 0 || items[0].Actions[0]["command"] != "deck.chat_send" ||
		!slices.Equal(verbs(items[0].Actions[1:]), verbs(asks[0].Actions)) {
		t.Fatalf("Today shows the buttons of the row: %v, the row %v", verbs(items[0].Actions), verbs(asks[0].Actions))
	}
	own := harness.Manifest(`{"collections": [{"name": "notes", "description": "Notes.", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "screens": [{"name": "main", "title": "Main", "blocks": [{"type": "list", "source": {"collection": "notes"}, "item": {"title": "title", "actions": "title"}}]}]}`)
	if code, out := e.Call("deck.manifest_check", map[string]any{"manifest": own}); code != 200 || !strings.Contains(string(out), "only on deck's own screens") {
		t.Fatalf("a module names its buttons itself: %d %s", code, out)
	}
}

// TestTodayOffersTheFirstSetup: with a model that works and no module set up, a line of Today opens a topic of the
// master whose first message names the skill first-setup; access goes first while no model works.
func TestTodayOffersTheFirstSetup(t *testing.T) {
	t.Parallel()
	// spec: MST-032
	e := harness.New(t)
	type line struct {
		ID, Kind, Title string
		Actions         []map[string]any
	}
	read := func(lang string) map[string]line {
		var lines []line
		e.In(lang).Must("deck.today_get", nil, &lines)
		out := map[string]line{}
		for _, l := range lines {
			out[l.Kind] = l
		}
		return out
	}
	var models struct {
		Models []struct{ Name, Agent string }
	}
	e.Must("deck.models_list", nil, &models)
	var agents []string
	for _, m := range models.Models {
		if m.Agent != "" {
			agents = append(agents, m.Name)
		}
	}
	// The self-checks of the agents of the test say what a CLI signed out says.
	for _, name := range agents {
		e.SQL(`INSERT INTO health (subject, status, error) VALUES (?, 'needs_login', 'not signed in')`, "provider:"+name)
	}
	lines := read("")
	if a, ok := lines["access"]; len(agents) == 0 || !ok || len(a.Actions) != 1 || a.Actions[0]["screen"] != "settings" ||
		fmt.Sprint(a.Actions[0]["params"]) != "map[tab:Models]" {
		t.Fatalf("while no model works the line of access opens Settings → Models: %+v", lines)
	}
	if _, ok := lines["setup"]; ok {
		t.Fatalf("no line of setup while no model works: %+v", lines)
	}

	// The self-checks of the agents say they work again.
	e.SQL(`DELETE FROM health WHERE subject LIKE 'provider:%'`)
	lines = read("")
	setup, ok := lines["setup"]
	if _, access := lines["access"]; access || !ok || len(setup.Actions) != 1 || setup.Actions[0]["command"] != "deck.chat_send" || setup.Actions[0]["chat"] != true {
		t.Fatalf("with a model that works and no module, Today offers the first setup in the chat: %+v", lines)
	}
	ru := read("ru")["setup"]
	if ru.Title != words.In("ru")[setup.Title] || ru.Title == "" {
		t.Fatalf("the line speaks the owner's language: %+v", ru)
	}
	var sent struct{ Topic, Message int64 }
	e.Must("deck.chat_send", setup.Actions[0]["params"], &sent)
	var chat struct {
		Topic    struct{ Title string }
		Messages []struct{ Role, Text string }
	}
	e.Must("deck.chat_get", map[string]any{"topic": fmt.Sprint(sent.Topic)}, &chat)
	if chat.Topic.Title != "First setup of deck" || len(chat.Messages) == 0 || chat.Messages[0].Role != "owner" || !strings.Contains(chat.Messages[0].Text, "first-setup") {
		t.Fatalf("the press opens a topic of the master whose first message names first-setup: %+v", chat)
	}

	e.Project("notes", harness.ScriptManifest("go", "", ""))
	if _, ok := read("")["setup"]; ok {
		t.Fatal("a module set up takes the line of setup away")
	}
}
