package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRunsNameTheModuleAndWhoStartedIt: a run's page, Runs' Module filter and its rows name a module by its title, the
// Module column stands among the first four, deck's own runs say Deki, and Schedule's paused row of Deki says Resume.
func TestRunsNameTheModuleAndWhoStartedIt(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))
	p := e.Project("news", harness.ManifestWith(harness.TestManifest([]string{harness.AgentCommand("fetch", "")}, nil), `"title": "News fetcher"`))
	run := e.Run(p, "fetch")
	e.WaitState(run, "done")
	e.WaitState(e.Start("master", "review", nil), "done")

	if page := e.View("", "process", map[string]any{"record": run}); !page.Shows("News fetcher") {
		t.Fatalf("the page of a run names its module by its title")
	}

	runs := e.View("", "schedule", map[string]any{"tab": "Runs"})
	var labels []string
	cols, _ := runs.Block("History").Fields["columns"].([]any)
	for _, col := range cols {
		labels = append(labels, fmt.Sprint(col.(map[string]any)["label"]))
	}
	module, by := slices.Index(labels, "Module"), slices.Index(labels, "By")
	if module < 0 || module > 3 || by < 0 {
		t.Fatalf("Runs shows whose run it is among its first columns, and who started it: %v", labels)
	}
	cells := map[string]string{}
	for _, r := range runs.Block("History").Rows() {
		cells[fmt.Sprint(r.Cells[module])] = fmt.Sprint(r.Cells[by])
	}
	if cells["News fetcher"] != "by a button" || cells["Deki"] != "Deki" || len(cells) != 2 {
		t.Fatalf("Runs' rows name the module by its title, and deck's own by Deki: %v", cells)
	}

	var filter []struct {
		Options []string `json:"options"`
		Labels  []string `json:"labels"`
	}
	for _, tab := range runs.Tabs() {
		for _, b := range tab.Blocks {
			if tab.Key == "Runs" && b.Kind == "filter" && b.Title == "Module" {
				_ = json.Unmarshal(b.Data["filters"], &filter)
			}
		}
	}
	if len(filter) != 1 || !slices.Equal(filter[0].Options, []string{"master", "news"}) || !slices.Equal(filter[0].Labels, []string{"Deki", "News fetcher"}) {
		t.Fatalf("the Module filter offers each module by its title and sets its name: %+v", filter)
	}

	var ts []struct {
		ID      int64
		Command string
	}
	e.Must("deck.triggers_list", map[string]any{"project": "master"}, &ts)
	i := slices.IndexFunc(ts, func(x struct {
		ID      int64
		Command string
	}) bool {
		return x.Command == "review"
	})
	if i < 0 {
		t.Fatalf("Deki has a review on its schedule: %+v", ts)
	}
	e.Must("deck.trigger_pause", map[string]any{"trigger": ts[i].ID, "paused": true}, nil)
	paused := e.View("", "schedule", nil).Block("Paused and drafts").Items()
	j := slices.IndexFunc(paused, func(it harness.ListItem) bool { return fmt.Sprint(it.ID) == fmt.Sprint(ts[i].ID) })
	if j < 0 || paused[j].Text != "Deki" || len(paused[j].Actions) != 1 || paused[j].Actions[0]["verb"] != "resume" || paused[j].Actions[0]["label"] != "Resume" {
		t.Fatalf("Schedule's paused row of Deki says Deki and Resume: %+v", paused)
	}
}
