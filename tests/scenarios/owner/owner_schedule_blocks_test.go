package owner

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// TestScheduleIsDecksBlocksAndPausesWithoutAFrameAsk: Schedule is deck's agenda, chains and chips, no custom block;
// run now and a pause with its term press as every button, with no ask. spec: SCR-024, SCR-034
func TestScheduleIsDecksBlocksAndPausesWithoutAFrameAsk(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("news", harness.Manifest(`{"title": "Morning news", "commands": [
    {"name": "collect", "title": "Collect the news", "description": "Reads the feeds.", "input": {"type": "object", "properties": {}}, "executor": {"type": "agent", "prompt": "Collect."}, "result": {"type": "object", "properties": {}}},
    {"name": "summarize", "title": "Sum it up", "description": "Writes the gist.", "input": {"type": "object", "properties": {"process": {"type": "integer"}}}, "executor": {"type": "agent", "prompt": "Sum."}, "result": {"type": "object", "properties": {}}}],
  "triggers": [{"command": "collect", "cron": "0 9 * * *"}, {"command": "summarize", "after": "collect"}]}`))
	e.Project("prices", harness.TestManifest([]string{harness.AgentCommand("watch", "")}, []string{`{"command": "watch", "cron": "*/30 * * * *"}`}))

	type line struct {
		harness.ListItem
		Cron []string `json:"cron"`
	}
	agenda := func() (*harness.View, []line) {
		v := e.View("", "schedule", map[string]any{"tab": "Schedule"})
		var items []line
		if err := json.Unmarshal(v.Block("What runs by itself").Data["items"], &items); err != nil {
			t.Fatal(err)
		}
		return v, items
	}
	find := func(items []line, title string) line {
		t.Helper()
		i := slices.IndexFunc(items, func(it line) bool { return strings.HasSuffix(it.Title, title) })
		if i < 0 {
			t.Fatalf("the agenda has %q: %+v", title, items)
		}
		return items[i]
	}
	v, items := agenda()
	if c := v.Kind("custom"); len(c) > 0 {
		t.Fatalf("Schedule holds no custom block: %+v", c[0].Title)
	}
	if b := v.Block("What runs by itself"); b.Kind != "list" {
		t.Fatalf("what runs by itself is deck's list: %s", b.Kind)
	}
	collect, sum, watch := find(items, "Collect the news"), find(items, "Sum it up"), find(items, "watch")
	if collect.Group != "Today" || collect.Text != "Morning news" || !slices.Equal(collect.Cron, []string{"0 9 * * *"}) || collect.Since == "" {
		t.Fatalf("a schedule's line says its module, how often and when next, under the day of its next run: %+v", collect)
	}
	if !strings.HasPrefix(sum.Title, "↳ ") || sum.Group != collect.Group || !strings.Contains(sum.Meta, "after Collect the news") || len(sum.Cron) != 0 {
		t.Fatalf("a command after another stands under it and says after what in words: %+v", sum)
	}
	for command, it := range map[string]line{"collect": collect, "summarize": sum} {
		if strings.Contains(it.Title+it.Text+it.Meta, command) || !strings.Contains(it.Details, command) {
			t.Fatalf("the command's name shows only under details: %+v", it)
		}
	}
	if i, j := slices.IndexFunc(items, func(it line) bool { return it.ID == watch.ID }), slices.IndexFunc(items, func(it line) bool { return it.ID == collect.ID }); i > j {
		t.Fatalf("the agenda goes by the next run: the half-hourly one at 08:30 before 09:00: %+v", items)
	}
	var filters []struct{ Field string }
	_ = json.Unmarshal(v.Block("What runs by itself").Data["filters"], &filters)
	if len(filters) != 2 || filters[0].Field != "project_title" || filters[1].Field != "word" {
		t.Fatalf("the agenda filters by module and state: %+v", filters)
	}
	var nodes []struct {
		ID    any   `json:"id"`
		Links []any `json:"links"`
	}
	_ = json.Unmarshal(v.Block("What starts what").Data["items"], &nodes)
	if len(nodes) != 2 || fmt.Sprint(nodes[0].Links) != fmt.Sprint([]any{sum.ID}) {
		t.Fatalf("what starts what links a schedule to the command after it: %+v", nodes)
	}

	button := func(it line, verb string) map[string]any {
		t.Helper()
		for _, a := range it.Actions {
			if a["verb"] == verb {
				return a
			}
		}
		t.Fatalf("%q has no %s: %+v", it.Title, verb, it.Actions)
		return nil
	}
	press := func(a map[string]any) {
		t.Helper()
		if code, out := e.Press(a); code >= 300 {
			t.Fatalf("the owner's press of %s: %d %s", a["command"], code, out)
		}
		if as := e.Asks(); len(as) > 0 {
			t.Fatalf("a press on deck's own screen asks nothing: %+v", as)
		}
	}
	press(button(collect, "run_now"))
	e.Until("the run the owner pressed", func() bool { return e.CountOf("collect") == 1 })

	pause := button(collect, "pause")
	params, _ := pause["params"].(map[string]any)
	if pause["screen"] != "schedule" || params["dialog"] != "pause" {
		t.Fatalf("pause opens the dialog of its term: %+v", pause)
	}
	address, _ := json.Marshal(map[string]any{"trigger": params["trigger"]})
	dialog := e.View("", "schedule", map[string]any{"tab": "Schedule", "dialog": "pause", "params": string(address)})
	forms := dialog.Kind("form")
	var form struct {
		Commands []struct {
			Name  string
			Order []string
		}
		Fixed map[string]any
	}
	if len(forms) == 1 {
		_ = json.Unmarshal(forms[0].Data["value"], &form)
	}
	if len(form.Commands) != 1 || form.Commands[0].Name != "deck.trigger_pause" || !slices.Equal(form.Commands[0].Order, []string{"until"}) ||
		fmt.Sprint(form.Fixed["trigger"]) != fmt.Sprint(collect.ID) || form.Fixed["paused"] != true {
		t.Fatalf("the dialog's form pauses this trigger, the owner gives only its term: %+v", form)
	}
	// The form sends its fixed fields with the term the owner gave.
	form.Fixed["until"] = e.Clock.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339)
	press(map[string]any{"command": "deck.trigger_pause", "params": form.Fixed})
	_, items = agenda()
	collect = find(items, "Collect the news")
	resume := button(collect, "resume")
	if collect.Group != "Paused or a draft" || collect.Tone != "muted" || collect.Since != "" || resume["until"] == nil || resume["until"] == "" {
		t.Fatalf("a paused schedule stands apart, its resume until the term of its pause: %+v %+v", collect, resume)
	}
	press(resume)
	if _, items = agenda(); find(items, "Collect the news").Group != "Today" {
		t.Fatalf("resumed, it is back on its day: %+v", items)
	}
}
