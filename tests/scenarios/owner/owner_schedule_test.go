package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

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
	for _, m := range e.ScreenMessages("", "schedule", map[string]any{"tab": "Runs"}) {
		var uc struct{ Components []map[string]any }
		_ = json.Unmarshal(m["updateComponents"], &uc)
		for _, c := range uc.Components {
			if c["title"] != "History" {
				continue
			}
			cols, _ := c["columns"].([]any)
			for _, col := range cols {
				labels = append(labels, fmt.Sprint(col.(map[string]any)["label"]))
			}
		}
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
	if runs == nil || fmt.Sprint(runs["params"]) != "map[model:fake tab:Runs]" {
		t.Fatalf("a model's card opens Runs filtered by that model: %+v", runs)
	}
	if rows, _ = history(`{"model": "fake"}`); len(rows) != 3 {
		t.Fatalf("Runs by the model of the card list its runs: %+v", rows)
	}
}
