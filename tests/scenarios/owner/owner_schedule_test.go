package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/master"
	"deck2/tests/harness"
)

// TestRunsFilterByTheAddress: Runs with a model in the address lists its runs with model and paid, unknown not 0; a
// model's card opens Runs filtered by it. spec: SCR-024, MDL-049
func TestRunsFilterByTheAddress(t *testing.T) {
	t.Parallel()
	half := 0.5
	turns := []struct {
		model string
		cost  *float64
	}{{"big", &half}, {"big", &half}, {"small", nil}}
	var n atomic.Int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		u := turns[(n.Add(1)-1)%int64(len(turns))]
		c.Req.OnUsage(provider.Usage{RequestModel: u.model, Model: u.model, Input: 100, Output: 10, CostUSD: u.cost})
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))
	p := e.Project("costs", harness.TestManifest([]string{harness.AgentCommand("check", "")}, nil))
	for range turns {
		e.WaitState(e.Run(p, "check"), "done")
	}

	var labels []string
	cols, _ := e.Read("", "schedule", map[string]any{"tab": "Runs"}).Block("History").Fields["columns"].([]any)
	for _, col := range cols {
		labels = append(labels, fmt.Sprint(col.(map[string]any)["label"]))
	}
	model, paid := slices.Index(labels, "Model"), slices.Index(labels, "Paid")
	if model < 0 || paid < 0 {
		t.Fatalf("the History has a Model and a Paid column: %v", labels)
	}
	history := func(params string) ([]harness.ScreenRow, []map[string]any) {
		d := e.ScreenBlock("", "schedule", "History", map[string]any{"tab": "Runs", "params": params})
		return harness.BlockData[[]harness.ScreenRow](t, d["rows"]), harness.BlockData[[]map[string]any](t, d["filters"])
	}
	rows, filters := history(`{"model": "big"}`)
	if len(rows) != 2 || slices.ContainsFunc(rows, func(r harness.ScreenRow) bool { return r.Cells[model] != "big" || r.Cells[paid] != 0.5 }) {
		t.Fatalf("the model in the address leaves only its runs, with the model and what each paid: %+v", rows)
	}
	i := slices.IndexFunc(filters, func(f map[string]any) bool { return f["field"] == "model" })
	if i < 0 || filters[i]["param"] != true || filters[i]["value"] != "big" || !slices.Contains(filters[i]["options"].([]any), any("small")) {
		t.Fatalf("the model filter is the param of the address, picked, offering the other models too: %+v", filters)
	}
	rows, _ = history(`{"model": "small"}`)
	if len(rows) != 1 || rows[0].Cells[model] != "small" || rows[0].Cells[paid] != "unknown" {
		t.Fatalf("a run of a price deck does not know paid unknown, not 0: %+v", rows)
	}
	if rows, _ = history(`{}`); len(rows) != 3 {
		t.Fatalf("without a model in the address every run: %+v", rows)
	}
	if rows, _ = history(`{"period": "Today", "paid": "from $0.10"}`); len(rows) != 2 {
		t.Fatalf("the period and the least paid of the side narrow the History: %+v", rows)
	}

	var runs map[string]any
	for _, it := range e.AllModels(nil) {
		for _, a := range it.Actions {
			if it.Title == "fake" && a["screen"] == "schedule" {
				runs = a
			}
		}
	}
	if runs == nil || fmt.Sprint(runs["params"]) != "map[model:fake period:7 days tab:Runs]" {
		t.Fatalf("a model's card opens Runs filtered by that model: %+v", runs)
	}
	if rows, _ = history(`{"model": "fake"}`); len(rows) != 3 {
		t.Fatalf("Runs by the model of the card list its runs: %+v", rows)
	}
}

// TestScheduleIsATimeline: Schedule draws the triggers in the master's custom block, no table of them left; its
// buttons run, pause and resume a trigger or a module, each only on the owner's press. spec: SCR-024, DSCR-020
func TestScheduleIsATimeline(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("alpha", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	shipped, err := fs.ReadFile(master.FS, "custom/schedule.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range e.Read("", "schedule", map[string]any{"tab": "Schedule"}).Kind("table") {
		if b.Title != "History" && b.Title != "Calls of the gateway" {
			t.Fatalf("no table of triggers is left on the Schedule tab: %+v", b)
		}
	}

	v := harness.BlockData[struct {
		HTML    string           `json:"html"`
		Items   []map[string]any `json:"items"`
		Actions []map[string]any `json:"actions"`
	}](t, e.ScreenBlock("", "schedule", "What runs by itself", map[string]any{"tab": "Schedule"})["value"])
	if v.HTML != string(shipped) {
		t.Fatalf("the block is the HTML the master ships: %.80q", v.HTML)
	}
	var job map[string]any
	for _, it := range v.Items {
		if it["project"] == "alpha" {
			job = it
		}
		if it["params"] != nil || it["spec"] != nil {
			t.Fatalf("the block gets only the fields it draws: %+v", it)
		}
	}
	if job == nil || job["title"] != "job" || job["next_at"] == "" || job["kind"] != "cron" {
		t.Fatalf("the block has every trigger with its next run: %+v", v.Items)
	}
	commands := map[string]bool{}
	button := func(command, paused string) map[string]any {
		for _, a := range v.Actions {
			p, _ := a["params"].(map[string]any)
			if a["command"] == command && (paused == "" || fmt.Sprint(p["paused"]) == paused) {
				return a
			}
		}
		t.Fatalf("no button %s %s: %+v", command, paused, v.Actions)
		return nil
	}
	for _, a := range v.Actions {
		commands[a["command"].(string)] = true
		if p, _ := a["params"].(map[string]any); a["stays"] != nil || p["allows"] != nil {
			t.Fatalf("a button of deck's own custom block waits for the owner as any custom block's: %+v", a)
		}
	}
	for _, c := range []string{"deck.trigger_run", "deck.trigger_pause", "deck.project_pause"} {
		if !commands[c] {
			t.Fatalf("the block runs now, pauses a trigger and a module: %+v", v.Actions)
		}
	}
	state := func() (own, project bool) {
		var ts []struct {
			Own     bool `json:"own_paused"`
			Project bool `json:"project_paused"`
		}
		e.Must("deck.triggers_list", map[string]any{"project": "alpha"}, &ts)
		return ts[0].Own, ts[0].Project
	}
	if own, _ := state(); own {
		t.Fatal("the block's trigger_pause without the owner's press is not done")
	}
	press := func(a map[string]any, fill map[string]any) {
		t.Helper()
		params := map[string]any{}
		for k, val := range a["params"].(map[string]any) {
			params[k] = val
		}
		for _, k := range a["from_block"].([]any) {
			params[k.(string)] = fill[k.(string)]
		}
		if code, out := e.Press(map[string]any{"command": a["command"], "params": params}); code >= 300 {
			t.Fatalf("the owner's press of %s: %d %s", a["command"], code, out)
		}
	}
	trigger := map[string]any{"trigger": job["id"]}
	press(button("deck.trigger_pause", "true"), trigger)
	if own, _ := state(); !own {
		t.Fatal("the pause the owner pressed is done")
	}
	press(button("deck.trigger_pause", "false"), trigger)
	press(button("deck.project_pause", "true"), map[string]any{"project": "alpha"})
	if own, project := state(); own || !project {
		t.Fatalf("the owner resumes the trigger and pauses its whole module from the schedule: %v %v", own, project)
	}
	press(button("deck.project_pause", "false"), map[string]any{"project": "alpha"})
	press(button("deck.trigger_run", ""), trigger)
	e.Until("the run the owner pressed", func() bool { return e.CountOf("job") == 1 })
}

// TestTheScheduleSaysWhatATriggerDoes: a trigger's row gives what its command does and its module; the command's name
// shows only under details. spec: SCR-024, SCR-034
func TestTheScheduleSaysWhatATriggerDoes(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the feed is down")
	}))
	e.Project("reader", harness.Manifest(`{"title": "Morning reader", "commands": [{"name": "gather_feeds", "title": "Gather the news",
    "description": "Reads the feeds and keeps what is new.", "input": {"type": "object", "properties": {}},
    "executor": {"type": "agent", "prompt": "Gather."}, "result": {"type": "object", "properties": {}}}],
  "triggers": [{"command": "gather_feeds", "cron": "0 9 * * *"}]}`))
	timeline := func() map[string]any {
		items := harness.BlockData[struct {
			Items []map[string]any `json:"items"`
		}](t, e.ScreenBlock("", "schedule", "What runs by itself", nil)["value"]).Items
		i := slices.IndexFunc(items, func(it map[string]any) bool { return it["project"] == "reader" })
		if i < 0 {
			t.Fatalf("the timeline has the trigger: %+v", items)
		}
		return items[i]
	}
	it := timeline()
	if it["title"] != "Gather the news" || it["project_title"] != "Morning reader" || it["description"] != "Reads the feeds and keeps what is new." {
		t.Fatalf("the timeline says what the trigger does and its module: %+v", it)
	}
	shipped, err := fs.ReadFile(master.FS, "custom/schedule.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(shipped)
	if strings.Count(html, "t.command") != 2 || !strings.Contains(html, `<details class="more"><summary>⋯</summary><code>${esc(t.command)}</code></details>`) {
		t.Fatal("the timeline draws the command's name only under details; it passes it to a button else")
	}

	e.Must("deck.trigger_run", map[string]any{"trigger": it["id"]}, nil)
	var top []harness.ListItem
	e.Until("the run that did not pass on top", func() bool {
		if id, _ := e.FindBlock("", "schedule", "Did not pass"); id == "" {
			return false
		}
		top = harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "schedule", "Did not pass", nil)["items"])
		return len(top) == 1
	})
	if top[0].Title != "Gather the news · Morning reader" || top[0].Details != "gather_feeds" || strings.Contains(top[0].Title+top[0].Text, "gather_feeds") {
		t.Fatalf("the row on top says what did not pass and its module, the command's name only under details: %+v", top[0])
	}
}

// TestRunsSortByWhatTheOwnerPicks: the History sorts by the model, the module, what ran, when and what it paid, as the
// owner picks on the side; the newest first by default. spec: SCR-024, DSCR-020
func TestRunsSortByWhatTheOwnerPicks(t *testing.T) {
	t.Parallel()
	one, half, tenth := 1.0, 0.5, 0.1
	turns := []struct {
		model string
		cost  *float64
	}{{"big", &half}, {"small", &tenth}, {"small", nil}, {"big", &one}}
	var n atomic.Int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		u := turns[(n.Add(1)-1)%int64(len(turns))]
		c.Req.OnUsage(provider.Usage{RequestModel: u.model, Model: u.model, Input: 100, Output: 10, CostUSD: u.cost})
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))
	m := harness.TestManifest([]string{harness.AgentCommand("one", ""), harness.AgentCommand("two", "")}, nil)
	alpha, beta := e.Project("alpha", m), e.Project("beta", m)
	for _, r := range []struct {
		p       int64
		command string
	}{{alpha, "one"}, {beta, "two"}, {alpha, "two"}, {beta, "one"}} {
		e.WaitState(e.Run(r.p, r.command), "done")
	}

	var labels []string
	cols, _ := e.Read("", "schedule", map[string]any{"tab": "Runs"}).Block("History").Fields["columns"].([]any)
	for _, col := range cols {
		labels = append(labels, fmt.Sprint(col.(map[string]any)["label"]))
	}
	what, module := slices.Index(labels, "What"), slices.Index(labels, "Module")
	if what < 0 || module < 0 {
		t.Fatalf("the History has a What and a Module column: %v", labels)
	}
	sorted := func(params string) []string {
		d := e.ScreenBlock("", "schedule", "History", map[string]any{"tab": "Runs", "params": params})
		var got []string
		for _, r := range harness.BlockData[[]harness.ScreenRow](t, d["rows"]) {
			got = append(got, fmt.Sprint(r.Cells[module], ".", r.Cells[what]))
		}
		return got
	}
	for _, c := range []struct {
		sort string
		want []string
	}{
		{"", []string{"beta.one", "alpha.two", "beta.two", "alpha.one"}},
		{"Newest", []string{"beta.one", "alpha.two", "beta.two", "alpha.one"}},
		{"Oldest", []string{"alpha.one", "beta.two", "alpha.two", "beta.one"}},
		{"Model", []string{"beta.one", "alpha.one", "alpha.two", "beta.two"}},
		{"Module", []string{"alpha.two", "alpha.one", "beta.one", "beta.two"}},
		{"What", []string{"beta.one", "alpha.one", "alpha.two", "beta.two"}},
		{"Most paid", []string{"beta.one", "alpha.one", "beta.two", "alpha.two"}},
	} {
		if got := sorted(fmt.Sprintf(`{"sort": %q}`, c.sort)); !slices.Equal(got, c.want) {
			t.Errorf("sorted by %q the runs come %v, not %v", c.sort, got, c.want)
		}
	}
	var side []string
	for _, b := range e.Read("", "schedule", map[string]any{"tab": "Runs"}).Side {
		side = append(side, b.Title)
	}
	if !slices.Contains(side, "Sort") {
		t.Fatalf("the owner picks the sort on the side: %v", side)
	}
}
