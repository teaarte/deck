package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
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
		var filters []map[string]any
		_ = json.Unmarshal(d["filters"], &filters)
		return harness.BlockData[[]harness.ScreenRow](t, d["rows"]), filters
	}
	rows, filters := history(`{"model": "big"}`)
	if len(rows) != 2 || slices.ContainsFunc(rows, func(r harness.ScreenRow) bool { return r.Cells[model] != "big" || r.Cells[paid] != 0.5 }) {
		t.Fatalf("the model in the address leaves only its runs, with the model and what each paid: %+v", rows)
	}
	if len(filters) != 0 {
		t.Fatalf("History has no drop-downs of its own: %+v", filters)
	}
	var list struct{ Accounts []struct{ Name string } }
	e.Must("deck.models_list", map[string]any{}, &list)
	top := runsFilters(t, e, `{"model": "big"}`)
	if f := top["model"]; f == nil || f["value"] != "big" || len(list.Accounts) == 0 || slices.ContainsFunc(list.Accounts, func(a struct{ Name string }) bool {
		return !slices.Contains(f["options"].([]any), any(a.Name))
	}) {
		t.Fatalf("the model drop-down at the top of Runs is the param of the address, picked, offering the accounts too: %+v", top)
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

// TestTheScheduleSaysWhatATriggerDoes: a trigger's row gives what its command does and its module, no command's name;
// on top the name shows only under details, Runs' Command filter names it by its title. spec: SCR-024, SCR-034
func TestTheScheduleSaysWhatATriggerDoes(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the feed is down")
	}))
	e.Project("reader", harness.Manifest(`{"title": "Morning reader", "commands": [{"name": "gather_feeds", "title": "Gather the news",
    "description": "Reads the feeds and keeps what is new.", "input": {"type": "object", "properties": {}},
    "executor": {"type": "agent", "prompt": "Gather."}, "result": {"type": "object", "properties": {}}}],
  "triggers": [{"command": "gather_feeds", "cron": "0 9 * * *"}]}`))
	next := e.View("", "schedule", nil).Block("Next runs")
	rows := next.Rows()
	if len(rows) != 1 || rows[0].Cells[1] != "Gather the news" || rows[0].Cells[2] != "Morning reader" || len(rows[0].Details) < 2 ||
		fmt.Sprint(rows[0].Details[1]) != "Reads the feeds and keeps what is new." || strings.Contains(fmt.Sprint(rows[0].Cells, rows[0].Details), "gather_feeds") {
		t.Fatalf("Next says what the trigger does and its module, no command's name: %+v", rows)
	}
	var it map[string]any
	for _, a := range rows[0].Actions {
		if a["verb"] == "run_now" {
			it = map[string]any{"id": a["params"].(map[string]any)["trigger"]}
		}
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
	if top[0].Title != "Gather the news" || !strings.Contains(top[0].Meta, "Morning reader") || top[0].Details != "gather_feeds" || strings.Contains(top[0].Title+top[0].Text, "gather_feeds") {
		t.Fatalf("the row on top says what did not pass and its module, the command's name only under details: %+v", top[0])
	}
	for _, params := range []string{`{}`, `{"command": "gather_feeds"}`} {
		f := runsFilters(t, e, params)["command"]
		if f == nil || fmt.Sprint(f["labels"]) != "[Gather the news]" {
			t.Fatalf("Runs' Command offers and shows a command by its title, no command's name (%s): %+v", params, f)
		}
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
	var top []string
	for _, b := range e.Read("", "schedule", map[string]any{"tab": "Runs"}).Kind("filter") {
		top = append(top, b.Title)
	}
	if !slices.Contains(top, "Sort") {
		t.Fatalf("the owner picks the sort at the top of the runs: %v", top)
	}
}

// runsFilters are the drop-downs at the top of the tab Runs, by the param each picks, read with params as the address.
func runsFilters(t *testing.T, e *harness.Env, params string) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, b := range tabOf(t, e.View("", "schedule", map[string]any{"tab": "Runs", "params": params}), "Runs").Blocks {
		if b.Kind != "filter" {
			continue
		}
		for _, f := range harness.BlockData[[]map[string]any](t, b.Data["filters"]) {
			out[fmt.Sprint(f["field"])] = f
		}
	}
	return out
}

// TestTheErrorLinksLandOnTheFailedRunsOfTheirCommand: History filters by the command and the state of the address, its
// drop-downs show both, so a link to the errors of a command lists only its failed runs. spec: SCR-024, DSCR-020
func TestTheErrorLinksLandOnTheFailedRunsOfTheirCommand(t *testing.T) {
	t.Parallel()
	var fail atomic.Bool
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if fail.Load() {
			return provider.Fail(fault.TaskFailed, "the feed is down")
		}
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))
	p := e.Project("reader", harness.TestManifest([]string{harness.AgentCommand("gather", ""), harness.AgentCommand("sort", "")}, nil))
	for i, command := range []string{"gather", "gather", "sort", "sort"} {
		fail.Store(i%2 == 0)
		e.WaitState(e.Run(p, command), "done", "error")
	}
	history := func(params string) ([]harness.ScreenRow, []map[string]any) {
		d := e.ScreenBlock("", "schedule", "History", map[string]any{"tab": "Runs", "params": params})
		var filters []map[string]any
		_ = json.Unmarshal(d["filters"], &filters)
		return harness.BlockData[[]harness.ScreenRow](t, d["rows"]), filters
	}
	rows, filters := history(`{"project": "reader", "command": "gather", "state": "error"}`)
	if len(rows) != 1 {
		t.Fatalf("the errors of a command list only its failed runs: %+v", rows)
	}
	top := runsFilters(t, e, `{"project": "reader", "command": "gather", "state": "error"}`)
	for field, want := range map[string]string{"project": "reader", "command": "gather", "state": "error"} {
		if f := top[field]; len(filters) != 0 || f == nil || f["value"] != want {
			t.Fatalf("the drop-downs at the top of Runs show the %s it is filtered by, the param of the address: %+v %+v", field, top, filters)
		}
	}
	if rows, _ = history(`{"project": "reader", "command": "gather"}`); len(rows) != 2 {
		t.Fatalf("without the state every run of the command: %+v", rows)
	}
}
