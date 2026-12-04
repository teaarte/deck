package owner

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestHealthSaysWhatBrokeAndRunsInPlace: a run failed on its model's limit says what broke and what to do, the raw
// error under details; after Run again its work says it runs in place of the button until it ends. spec: SCR-031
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
	const hint = "The model hit its limit: wait until it resets, or change the model"
	got := broken()
	i := slices.IndexFunc(got, func(it item) bool { return it.Text == hint })
	if len(got) != 2 || i < 0 || !strings.Contains(got[i].Details, "usage limit") || !runAgain(got[i]) || len(got[i].Marks) != 0 {
		t.Fatalf("the failure on the limit says what broke and what to do, its raw error under the details, with Run again: %+v", got)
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
