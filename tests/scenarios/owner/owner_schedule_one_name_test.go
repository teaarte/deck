package owner

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheScheduleNamesTheModuleAndTheChainsWorst: a row of Next runs names its module and no command; Last is the
// worst end of the chain's last run, and a run of Run now shows in it at once. spec: SCR-024, DSCR-020
func TestTheScheduleNamesTheModuleAndTheChainsWorst(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	var collected atomic.Int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "collect":
			if collected.Add(1) > 1 {
				select {
				case <-release:
				case <-ctx.Done():
				}
			}
		case "summarize":
			c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{{"question": "Send the gist?"}}})
		}
		return harness.Ok(ctx, c)
	}), harness.WithClock())
	t.Cleanup(func() { close(release) })
	e.Project("news", harness.Manifest(`{"title": "Morning news", "icon": "news", "commands": [
    {"name": "collect", "title": "Collect the news", "description": "Reads the feeds.", "input": {"type": "object", "properties": {}}, "executor": {"type": "agent", "prompt": "Collect."}, "result": {"type": "object", "properties": {"n": {"type": "integer"}}}},
    {"name": "summarize", "title": "Sum it up", "description": "Writes the gist.", "input": {"type": "object", "properties": {"process": {"type": "integer"}}}, "executor": {"type": "agent", "prompt": "Sum."}, "result": {"type": "object", "properties": {"n": {"type": "integer"}}}}],
  "triggers": [{"command": "collect", "cron": "0 9 * * *"}, {"command": "summarize", "after": "collect"}]}`))

	e.Clock.Add(time.Hour)
	e.Schedule()
	var sum int64
	e.Until("the step after the schedule asks the owner", func() bool {
		runs := e.RunsOf("news", "summarize")
		if len(runs) == 1 && len(e.Asks()) == 1 {
			sum = runs[0].ID
		}
		return sum != 0
	})
	type row struct {
		ID      any              `json:"id"`
		Cells   []any            `json:"cells"`
		Details []any            `json:"details"`
		Tones   []any            `json:"tones"`
		Icons   []any            `json:"icons"`
		Actions []map[string]any `json:"actions"`
	}
	next := func(project ...string) (map[string]int, row) {
		t.Helper()
		in := map[string]any{"tab": "Schedule"}
		if len(project) > 0 {
			in["params"] = `{"project": "` + project[0] + `"}`
		}
		b := e.View("", "schedule", in).Block("Next runs")
		cols := map[string]int{}
		for i, c := range b.Fields["columns"].([]any) {
			cols[c.(map[string]any)["label"].(string)] = i
		}
		rows := harness.BlockData[[]row](t, b.Data["rows"])
		if len(rows) != 1 {
			t.Fatalf("a chain is one row: %+v", rows)
		}
		return cols, rows[0]
	}
	at := func(xs []any, i int) string {
		if i < len(xs) && xs[i] != nil {
			return fmt.Sprint(xs[i])
		}
		return ""
	}
	cols, r := next()
	module, last := cols["Module"], cols["Last"]
	if r.Cells[cols["What"]] != "Collect the news → Sum it up" || at(r.Cells, module) != "Morning news" || at(r.Icons, module) != "news" {
		t.Fatalf("the row says its chain as a line and its module by title and icon: %+v", r)
	}
	if s := fmt.Sprint(r.Cells, r.Details); strings.Contains(s, "collect") || strings.Contains(s, "summarize") {
		t.Fatalf("no command's name stands in the row, under its details neither: %s", s)
	}
	if w := at(r.Cells, last); !strings.Contains(w, "Sum it up") || !strings.Contains(w, "waits for you") || at(r.Tones, last) != "warn" {
		t.Fatalf("Last is the chain's worst: its step waits for the owner, though its schedule's run is done: %q %+v", w, r.Tones)
	}
	if i := slices.IndexFunc(r.Actions, func(a map[string]any) bool { return a["verb"] == "open" }); i < 0 || fmt.Sprint(r.Actions[i]["record"]) != fmt.Sprint(sum) {
		t.Fatalf("Open goes to the run that waits: %+v", r.Actions)
	}

	e.Clock.Add(time.Minute)
	i := slices.IndexFunc(r.Actions, func(a map[string]any) bool { return a["verb"] == "run_now" })
	if code, out := e.Press(r.Actions[i]); code >= 300 {
		t.Fatalf("Run now: %d %s", code, out)
	}
	e.Until("Run now's run shows in Last at once", func() bool {
		_, r = next()
		return strings.HasPrefix(at(r.Cells, last), "runs on") && at(r.Tones, last) == ""
	})

	// A step whose call waits for the owner, then that the owner refused, is the chain's worst, though no run of it began.
	e.Project("mailer", harness.Manifest(`{"title": "Weekly mailer", "commands": [
    {"name": "gather", "title": "Gather", "description": "Gathers the links.", "input": {"type": "object", "properties": {}}, "executor": {"type": "agent", "prompt": "Gather."}, "result": {"type": "object", "properties": {"n": {"type": "integer"}}}},
    {"name": "mail", "title": "Send", "description": "Mails the links.", "input": {"type": "object", "properties": {"process": {"type": "integer"}}}, "executor": {"type": "agent", "prompt": "Mail."}, "result": {"type": "object", "properties": {"n": {"type": "integer"}}}}],
  "triggers": [{"command": "gather", "cron": "0 9 * * 1"}, {"command": "mail", "after": "gather"}],
  "rights": [{"right": "send", "what": ["mail"], "why": "mails the owner the links"}]}`))
	runNow := func() {
		t.Helper()
		_, r := next("mailer")
		i := slices.IndexFunc(r.Actions, func(a map[string]any) bool { return a["verb"] == "run_now" })
		if code, out := e.Press(r.Actions[i]); code >= 300 {
			t.Fatalf("Run now: %d %s", code, out)
		}
	}
	lastOf := func(want, tone string) string {
		t.Helper()
		var w string
		e.Until("Last says "+want, func() bool {
			_, r := next("mailer")
			w = at(r.Cells, last)
			return strings.HasPrefix(w, want+" · ") && at(r.Tones, last) == tone
		})
		return w
	}
	e.Clock.Add(time.Minute)
	runNow()
	lastOf("Send: waits for you", "warn")
	var call int64
	for _, a := range e.Asks() {
		if a.Module == "mailer" {
			call = a.ID
		}
	}
	e.Must("deck.ask_answer", map[string]any{"ask": call, "answer": "deny"}, nil)
	before := lastOf("Send: you said no", "warn")
	e.Clock.Add(time.Hour)
	runNow()
	if after := lastOf("Send: you said no", "warn"); after == before {
		t.Fatalf("a run of Run now refused as the one before still shows in Last by its time: %q", after)
	}
}

// TestRunsShowThreeFiltersInView: Runs keeps Period, Module and State in view and the rest under More, and no journal of
// calls; the screen is "Schedule" in the menu, with no picture of what starts what. spec: SCR-024, DSCR-020, SCR-034
func TestRunsShowThreeFiltersInView(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithCLI(harness.NewCLI(t)))
	v := e.View("", "schedule", map[string]any{"tab": "Runs"})
	var shown, more []string
	for _, b := range tabOf(t, v, "Runs").Blocks {
		switch {
		case b.Kind != "filter":
		case b.Fields["more"] == true:
			more = append(more, b.Title)
		default:
			shown = append(shown, b.Title)
		}
	}
	if !slices.Equal(shown, []string{"Period", "Module", "State"}) || !slices.Equal(more, []string{"Paid", "Sort", "Command", "Model"}) {
		t.Fatalf("three filters in view, the rest under More: %v %v", shown, more)
	}
	if b := v.Find("What starts what"); b != nil {
		t.Fatalf("Schedule draws no picture of what starts what: %+v", b)
	}
	if b := v.Find("Calls of the gateway"); b != nil {
		t.Fatalf("Runs keeps the calls of a run on its page, not a journal of them all: %+v", b)
	}
	// A filter set from an account's Runs names its model as the owner reads it, not by its id.
	b := e.View("", "schedule", map[string]any{"tab": "Runs", "params": `{"model": "claude-code"}`}).Find("Model")
	fs := harness.BlockData[[]struct {
		Value           string
		Options, Labels []string
	}](t, b.Data["filters"])
	if len(fs) != 1 || fs[0].Value != "claude-code" || !slices.Contains(fs[0].Labels, "Claude Code") {
		t.Fatalf("the Model filter says Claude Code: %+v", fs)
	}
	var m struct {
		Deck struct {
			Screens []struct{ Name, Title string }
		}
	}
	e.Must("deck.menu_get", nil, &m)
	if !slices.ContainsFunc(m.Deck.Screens, func(s struct{ Name, Title string }) bool { return s.Name == "schedule" && s.Title == "Schedule" }) {
		t.Fatalf("the menu names the screen Schedule: %+v", m.Deck.Screens)
	}
}
