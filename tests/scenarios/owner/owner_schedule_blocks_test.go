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

// TestScheduleIsDecksBlocksAndPausesWithoutAFrameAsk: Schedule is deck's blocks, no custom block and no side: a
// Module drop-down on top, Next a row a chain with what it runs then, paused and drafts and what starts what folded;
// run now and a pause with its term press as every button, with no ask. spec: SCR-024, DSCR-020, SCR-034
func TestScheduleIsDecksBlocksAndPausesWithoutAFrameAsk(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("news", harness.Manifest(`{"title": "Morning news", "commands": [
    {"name": "collect", "title": "Collect the news", "description": "Reads the feeds.", "input": {"type": "object", "properties": {}}, "executor": {"type": "agent", "prompt": "Collect."}, "result": {"type": "object", "properties": {}}},
    {"name": "summarize", "title": "Sum it up", "description": "Writes the gist.", "input": {"type": "object", "properties": {"process": {"type": "integer"}}}, "executor": {"type": "agent", "prompt": "Sum."}, "result": {"type": "object", "properties": {}}}],
  "triggers": [{"command": "collect", "cron": "0 9 * * *"}, {"command": "summarize", "after": "collect"}]}`))
	e.Project("prices", harness.TestManifest([]string{harness.AgentCommand("watch", "")}, []string{`{"command": "watch", "cron": "*/30 * * * *"}`}))

	type line = harness.ScreenRow
	col := func(v *harness.View, label string) int {
		t.Helper()
		cols, _ := v.Block("Next runs").Fields["columns"].([]any)
		for i, c := range cols {
			if c.(map[string]any)["label"] == label {
				return i
			}
		}
		t.Fatalf("Next runs has no column %q: %v", label, cols)
		return -1
	}
	agenda := func(params string) (*harness.View, []line) {
		v := e.View("", "schedule", map[string]any{"tab": "Schedule", "params": params})
		return v, v.Block("Next runs").Rows()
	}
	v, items := agenda(`{}`)
	what, when, often := col(v, "What"), col(v, "When"), col(v, "How often")
	find := func(items []line, title string) line {
		t.Helper()
		i := slices.IndexFunc(items, func(it line) bool { return strings.HasPrefix(fmt.Sprint(it.Cells[what]), title) })
		if i < 0 {
			t.Fatalf("Next runs has %q: %+v", title, items)
		}
		return items[i]
	}
	if c := v.Kind("custom"); len(c) > 0 {
		t.Fatalf("Schedule holds no custom block: %+v", c[0].Title)
	}
	if len(v.Side) != 0 {
		t.Fatalf("Schedule has no side: %+v", v.Side)
	}
	for _, tab := range v.Tabs() {
		if len(tab.Blocks) == 0 || tab.Blocks[0].Kind != "filter" {
			t.Fatalf("each tab of Schedule starts with its drop-downs: %s", tab.Key)
		}
	}
	if b := v.Block("Next runs"); b.Kind != "table" {
		t.Fatalf("Next is deck's table: %s", b.Kind)
	}
	for _, title := range []string{"Paused and drafts", "What starts what"} {
		if b := v.Find(title); b != nil && b.Fields["collapsed"] != true {
			t.Fatalf("%s stands folded: %+v", title, b.Fields)
		}
	}
	collect, watch := find(items, "Collect the news"), find(items, "watch")
	if collect.Cells[what] != "Collect the news → Sum it up" || collect.Cells[often] != "0 9 * * *" || collect.Cells[when] == nil {
		t.Fatalf("a chain is one row: what it runs then, how often and when next: %+v", collect)
	}
	if slices.ContainsFunc(items, func(it line) bool { return strings.HasPrefix(fmt.Sprint(it.Cells[what]), "Sum it up") }) {
		t.Fatalf("a command after another stands in its chain's row, not its own: %+v", items)
	}
	detail := func(it line, i int) string {
		if i < len(it.Details) && it.Details[i] != nil {
			return fmt.Sprint(it.Details[i])
		}
		return ""
	}
	for i, c := range collect.Cells {
		if strings.Contains(fmt.Sprint(c), "collect") || i != what && strings.Contains(detail(collect, i), "collect") {
			t.Fatalf("the command's name shows only under the details of What: %+v", collect)
		}
	}
	if !strings.Contains(detail(collect, what), "collect") || !strings.Contains(detail(collect, what), "Morning news") {
		t.Fatalf("the command's name is under the details of What: %+v", collect.Details)
	}
	if i, j := slices.IndexFunc(items, func(it line) bool { return it.ID == watch.ID }), slices.IndexFunc(items, func(it line) bool { return it.ID == collect.ID }); i > j {
		t.Fatalf("Next goes by the next run: the half-hourly one at 08:30 before 09:00: %+v", items)
	}
	var filters []struct{ Field, Value string }
	_ = json.Unmarshal(v.Tabs()[0].Blocks[0].Data["filters"], &filters)
	if len(filters) != 1 || filters[0].Field != "project" {
		t.Fatalf("Schedule filters by module on top: %+v", filters)
	}
	if _, picked := agenda(`{"project": "news"}`); len(picked) != 1 || picked[0].ID != collect.ID {
		t.Fatalf("a module picked leaves its chains only: %+v", picked)
	}
	var nodes []struct {
		ID    any   `json:"id"`
		Links []any `json:"links"`
	}
	_ = json.Unmarshal(v.Block("What starts what").Data["items"], &nodes)
	if len(nodes) != 2 || len(nodes[0].Links) != 1 {
		t.Fatalf("what starts what links a schedule to the command after it: %+v", nodes)
	}

	button := func(it line, verb string) map[string]any {
		t.Helper()
		for _, a := range it.Actions {
			if a["verb"] == verb {
				return a
			}
		}
		t.Fatalf("%v has no %s: %+v", it.Cells, verb, it.Actions)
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
	v, items = agenda(`{}`)
	if slices.ContainsFunc(items, func(it line) bool { return it.ID == collect.ID }) {
		t.Fatalf("a paused chain leaves Next: %+v", items)
	}
	paused := v.Block("Paused and drafts").Items()
	i := slices.IndexFunc(paused, func(it harness.ListItem) bool { return fmt.Sprint(it.ID) == fmt.Sprint(collect.ID) })
	if i < 0 || paused[i].Tone != "muted" {
		t.Fatalf("a paused chain stands in Paused and drafts: %+v", paused)
	}
	var resume map[string]any
	for _, a := range paused[i].Actions {
		if a["verb"] == "resume" {
			resume = a
		}
	}
	if resume == nil || resume["until"] == nil || resume["until"] == "" {
		t.Fatalf("its resume says until the term of its pause: %+v", paused[i].Actions)
	}
	press(resume)
	if _, items = agenda(`{}`); !slices.ContainsFunc(items, func(it line) bool { return it.ID == collect.ID }) {
		t.Fatalf("resumed, it is back in Next: %+v", items)
	}
}
