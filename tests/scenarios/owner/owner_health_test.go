package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestHealthSaysWhatBrokeAndRunsInPlace: a work failed on two models is one card of what broke last and what to do,
// the raw error under details; after Run again it says it runs in place of the button until it ends. spec: SCR-031
func TestHealthSaysWhatBrokeAndRunsInPlace(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{})
	main := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		return harness.Limited(harness.T0.Add(time.Hour))
	}}
	backup := &harness.Fake{ProviderName: "backup", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if c.N > 1 {
			select {
			case <-hold:
			case <-ctx.Done():
			}
		}
		return provider.Fail(fault.TaskFailed, "the voice server is down")
	}}
	e := harness.New(t, harness.WithProvider(main, backup))
	e.Project("films", jobsModule)
	e.UseModels("films.voice", "fake", "backup")
	limited := e.Start("films", "voice", nil)
	e.WaitState(limited, "error", "done")
	e.WaitState(e.Following(limited), "error", "done")

	type item struct {
		harness.ListItem
		Marks []struct{ Text, Icon string }
	}
	broken := func() []item {
		var items []item
		raw := e.ScreenBlock("", "settings", "Broken now", map[string]any{"tab": "Health"})["items"]
		if err := json.Unmarshal(raw, &items); err != nil {
			t.Fatal(err)
		}
		return items
	}
	runAgain := func(it item) bool {
		return slices.ContainsFunc(it.Actions, func(a map[string]any) bool { return a["label"] == "Run again" })
	}
	const hint = "The work could not be done, see why: run it again or ask Deki"
	got := broken()
	if len(got) != 1 || got[0].Text != hint || !strings.Contains(got[0].Details, "voice server") || !strings.Contains(got[0].Meta, "×2") ||
		!runAgain(got[0]) || len(got[0].Marks) != 0 {
		t.Fatalf("the two failures of the work are one card that says what broke last and what to do, its raw error under the details, with Run again: %+v", got)
	}
	if slices.ContainsFunc(got, func(it item) bool {
		return strings.Contains(it.Text, "usage limit") || strings.Contains(it.Text, "voice server")
	}) {
		t.Fatalf("no raw error is the text of a failure: %+v", got)
	}

	var again struct{ Process int64 }
	e.Must("deck.process_retry", map[string]any{"process": limited}, &again)
	e.Until("the run again to reach the next model", func() bool { return len(backup.Calls()) == 2 })
	got = broken()
	if len(got) == 0 || slices.ContainsFunc(got, runAgain) || slices.ContainsFunc(got, func(it item) bool { return len(it.Marks) != 1 || it.Marks[0].Text != "Runs…" }) {
		t.Fatalf("while the run again runs, its work says so in place of Run again: %+v", got)
	}
	var feed []struct{ Running bool }
	if e.Must("deck.feed_list", map[string]any{"kind": "failure"}, &feed); len(feed) == 0 || slices.ContainsFunc(feed, func(f struct{ Running bool }) bool { return !f.Running }) {
		t.Fatalf("the failure rows of the work that runs are running: %+v", feed)
	}

	close(hold)
	for _, p := range e.Procs() {
		e.WaitState(p.ID, "error", "done")
	}
	e.Until("Run again to come back once the run ended", func() bool {
		got = broken()
		return len(got) > 0 && slices.ContainsFunc(got, runAgain) && !slices.ContainsFunc(got, func(it item) bool { return len(it.Marks) != 0 })
	})
}

// newsModule has a work with a title of its own on a schedule, and a model work no model takes.
var newsModule = harness.Manifest(`{"commands": [
    {"name": "fetch", "title": "Fetch new articles", "description": "Fetches the new articles.", "input": {"type": "object", "properties": {}},
     "executor": {"type": "agent", "prompt": "Fetch the new articles."}},
    {"name": "sum", "title": "Sum up a day", "description": "Sums up a day.", "input": {"type": "object", "properties": {}},
     "executor": {"type": "model", "kind": "text", "prompt": "Sum up the day."}}],
  "triggers": [{"command": "fetch", "cron": "0 9 * * *"}],
  "rights": [{"right": "money", "what": ["@text"], "why": "it sums up by a model"}]}`)

// TestHealthSaysWhoIsOnAFailureTruthfully: Deki is on a failure only while the master's run on it works, else it waits
// for a sign-in, offered; a broken block and a module's check are named by titles. spec: SCR-031, SCR-020
func TestHealthSaysWhoIsOnAFailureTruthfully(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{})
	module := &harness.Fake{Script: func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the site is down")
	}}
	master := &harness.Fake{ProviderName: "backup", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		select {
		case <-hold:
		case <-ctx.Done():
		}
		return provider.Fail(fault.ModelLogin, "Not logged in")
	}}
	e := harness.New(t, harness.WithProvider(module, master))
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": false}, nil)
	e.UseModels("master.on_error", "backup")
	e.Project("news", newsModule)
	e.Project("work", brokenManifest)
	var ts []struct{ ID int64 }
	e.Must("deck.triggers_list", map[string]any{"project": "news"}, &ts)
	for range 3 {
		var run struct{ Process int64 }
		e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, &run)
		e.WaitState(run.Process, "error")
	}

	card := func() harness.ListItem {
		var items []harness.ListItem
		if err := json.Unmarshal(e.ScreenBlock("", "settings", "Broken now", map[string]any{"tab": "Health"})["items"], &items); err != nil {
			t.Fatal(err)
		}
		items = slices.DeleteFunc(items, func(it harness.ListItem) bool { return !strings.HasPrefix(it.Title, "Fetch new articles") })
		if len(items) != 1 {
			t.Fatalf("the failures of one work are one card: %+v", items)
		}
		return items[0]
	}
	signIn := func(it harness.ListItem) bool {
		return slices.ContainsFunc(it.Actions, func(a map[string]any) bool { return a["label"] == "Sign in" && a["screen"] == "settings" })
	}
	e.Until("the master's run to take the failure", func() bool {
		return slices.ContainsFunc(e.Procs(), func(p harness.Proc) bool { return p.Command == "on_error" && p.State == "running" })
	})
	if got := card(); got.Text != "Deki is on it" || !strings.Contains(got.Meta, "×3") || signIn(got) {
		t.Fatalf("while the master's run works, the one card of 3 says Deki is on it: %+v", got)
	}

	close(hold)
	e.Until("the master's run to wait for a sign-in", func() bool {
		return slices.ContainsFunc(e.Procs(), func(p harness.Proc) bool { return p.Command == "on_error" && p.State == "waiting:sign_in" })
	})
	if got := card(); got.Text != "Deki would look at it, but waits for a sign-in" || !signIn(got) {
		t.Fatalf("a master that waits for a sign-in is not on it, and the card offers the sign-in: %+v", got)
	}

	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a"}`}, nil)
	e.Read("work", "board", nil)
	e.Until("Health to list the broken block by its screen's title", func() bool {
		var items []harness.ListItem
		_ = json.Unmarshal(e.ScreenBlock("", "settings", "Broken now", map[string]any{"tab": "Health"})["items"], &items)
		return slices.ContainsFunc(items, func(it harness.ListItem) bool {
			return it.Title == "A block of the screen Board is broken" && strings.Contains(it.Details, `"Tasks"`)
		})
	})

	e.Until("the module's check of a work no model takes", func() bool {
		var rows []struct{ Subject, Title string }
		e.Must("deck.health_list", map[string]any{"project": "news", "problems": true}, &rows)
		return slices.Contains(rows, struct{ Subject, Title string }{"command:news.sum", "Sum up a day"})
	})
	var checks []harness.ListItem
	if err := json.Unmarshal(e.ScreenBlock("news", "settings", "Checks", map[string]any{"tab": "Health"})["items"], &checks); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(checks, func(it harness.ListItem) bool { return it.Title == "Sum up a day cannot run" }) ||
		slices.ContainsFunc(checks, func(it harness.ListItem) bool { return strings.Contains(it.Title, "news.") }) {
		t.Fatalf("a module's Health names a failing check by its work's title, not its subject: %+v", checks)
	}
}

// TestRunAgainOpensTheNewRun: a failed run's page starts with what started it and its error line, the rest under
// Details; Run again is one button that opens the run it starts, and each page links the other. spec: SCR-031
func TestRunAgainOpensTheNewRun(t *testing.T) {
	t.Parallel()
	module := &harness.Fake{Script: func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "KeyError: 'source'")
	}}
	e := harness.New(t, harness.WithProvider(module))
	e.Project("news", newsModule)
	var ts []struct{ ID int64 }
	e.Must("deck.triggers_list", map[string]any{"project": "news"}, &ts)
	var run struct{ Process int64 }
	e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, &run)
	failed := e.WaitState(run.Process, "error").ID

	type card struct {
		Fields []struct {
			Label string
			Value any
		}
		Actions []map[string]any
	}
	page := func(id int64) (*harness.View, card, card) {
		v := e.Read("", "process", map[string]any{"record": id, "open": `["b1"]`})
		var top, more card
		cards := v.Kind("card")
		if len(cards) < 2 || json.Unmarshal(cards[0].Data["value"], &top) != nil || json.Unmarshal(cards[1].Data["value"], &more) != nil {
			t.Fatalf("a run's page has its card and its details: %+v", cards)
		}
		return v, top, more
	}
	labels := func(c card) []string {
		var out []string
		for _, f := range c.Fields {
			out = append(out, f.Label)
		}
		return out
	}
	value := func(c card, label string) string {
		for _, f := range c.Fields {
			if f.Label == label {
				s, _ := f.Value.(string)
				return s
			}
		}
		return ""
	}
	button := func(c card, label string) map[string]any {
		for _, a := range c.Actions {
			if a["label"] == label {
				return a
			}
		}
		return nil
	}

	v, top, more := page(failed)
	if v.Title != "Process: Fetch new articles" {
		t.Fatalf("the page of a run is named by its work: %q", v.Title)
	}
	if got := labels(top); len(got) < 2 || got[0] != "Started by" || got[1] != "Error" || value(top, "Started by") != "Its schedule" ||
		!strings.Contains(value(top, "Error"), "KeyError: 'source'") || slices.Contains(got, "Failure type") {
		t.Fatalf("the page starts with what started it and the error line, the type apart: %v %+v", got, top.Fields)
	}
	if open := button(top, "Open what started it"); open == nil || open["screen"] != "schedule" {
		t.Fatalf("what started it opens: %+v", top.Actions)
	}
	if value(more, "Number") != "#"+strconv.FormatInt(failed, 10) || value(more, "Failure type") == "" ||
		!strings.Contains(value(more, "The whole error"), "KeyError: 'source'") {
		t.Fatalf("its number, type and whole error are under Details: %+v", more.Fields)
	}
	again := button(top, "Run again")
	if again == nil || again["role"] != "follows" || button(top, "Retry") != nil {
		t.Fatalf("Run again is the button that opens the run it starts: %+v", top.Actions)
	}
	var cockpit []harness.ListItem
	_ = json.Unmarshal(e.Screen("", "cockpit", nil)["b4"]["items"], &cockpit)
	for _, it := range cockpit {
		if slices.ContainsFunc(it.Actions, func(a map[string]any) bool { return a["label"] == "Retry" }) {
			t.Fatalf("Today says Run again, not Retry: %+v", it)
		}
	}

	var out struct{ Process int64 }
	e.Must("deck.process_retry", map[string]any{"process": failed}, &out)
	if out.Process == 0 || out.Process == failed {
		t.Fatalf("Run again names the run it started, which the client opens: %+v", out)
	}
	e.WaitState(out.Process, "error")
	_, top, _ = page(failed)
	if open := button(top, "Open the new run"); open == nil || fmt.Sprint(open["record"]) != strconv.FormatInt(out.Process, 10) {
		t.Fatalf("the old run links the new one: %+v", top.Actions)
	}
	_, top, _ = page(out.Process)
	if value(top, "Started by") != "In place of an earlier run that did not work" ||
		fmt.Sprint(button(top, "Open what started it")["record"]) != strconv.FormatInt(failed, 10) {
		t.Fatalf("the new run says it stands in for the old one and links it: %+v %+v", top.Fields, top.Actions)
	}
}

// TestHealthAndRightsNameACommandAlike: a command's title is said in the owner's words, by the module's own else by
// deck's, the same in Health and in the right that sends by it. spec: SCR-031, GATE-019
func TestHealthAndRightsNameACommandAlike(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("brief", harness.Manifest(`{"commands": [
    {"name": "sum", "title": "Search the web", "description": "Sums up a day.", "input": {"type": "object", "properties": {}},
     "executor": {"type": "model", "kind": "text", "prompt": "Sum up the day."}}],
  "rights": [{"right": "money", "what": ["@text"], "why": "it sums up by a model"},
    {"right": "send", "what": ["sum"], "why": "it posts the sum"}]}`))
	ru := e.In("ru")
	want := words.In("ru")["Search the web"]
	e.Until("Health to name the work no model takes", func() bool {
		var rows []struct{ Subject, Title string }
		ru.Must("deck.health_list", map[string]any{"project": "brief", "problems": true}, &rows)
		return slices.Contains(rows, struct{ Subject, Title string }{"command:brief.sum", want})
	})
	var rights []struct{ Right, Says string }
	ru.Must("deck.rights_list", map[string]any{"project": "brief"}, &rights)
	if i := slices.IndexFunc(rights, func(r struct{ Right, Says string }) bool { return r.Right == "send" }); want == "" || i < 0 || !strings.Contains(rights[i].Says, want) {
		t.Fatalf("Rights names the command as Health does, %q: %+v", want, rights)
	}
}
