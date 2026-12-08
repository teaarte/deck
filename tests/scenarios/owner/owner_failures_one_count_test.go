package owner

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestOneFailureCountsTheSameEverywhere: three failed runs of one command count 3 in Today, Health and Schedule; a
// master's run on it waiting for a sign-in says so; memory has no failures. spec: SCR-031, SCR-024, MST-022
func TestOneFailureCountsTheSameEverywhere(t *testing.T) {
	t.Parallel()
	module := &harness.Fake{Script: func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the site is down")
	}}
	master := &harness.Fake{ProviderName: "backup", Script: func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.ModelLogin, "Not logged in")
	}}
	e := harness.New(t, harness.WithProvider(module, master))
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": false}, nil)
	e.UseModels("master.on_error", "backup")
	e.Project("news", harness.TestManifest([]string{harness.AgentCommand("fetch", "")}, []string{`{"command": "fetch", "cron": "0 9 * * *"}`}))
	var ts []struct{ ID int64 }
	e.Must("deck.triggers_list", map[string]any{"project": "news"}, &ts)
	for range 3 {
		var run struct{ Process int64 }
		e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, &run)
		e.WaitState(run.Process, "error")
	}
	e.Until("the master's run on the failure waits for a sign-in", func() bool {
		return slices.ContainsFunc(e.Procs(), func(p harness.Proc) bool {
			return p.Command == "on_error" && p.State == "waiting:sign_in"
		})
	})

	var fails []struct {
		Process int64
		Repeats int64
		Hint    string
		OnIt    bool `json:"on_it"`
		SignIn  bool `json:"sign_in"`
	}
	e.Must("deck.feed_list", map[string]any{"kind": "failure"}, &fails)
	const waits = "Deki would look at it, but waits for a sign-in"
	if len(fails) != 1 || fails[0].Repeats != 3 || fails[0].OnIt || !fails[0].SignIn || fails[0].Hint != waits {
		t.Fatalf("three failures of one command are one row of 3, and the master that waits for a sign-in is not on it: %+v", fails)
	}

	var today []struct{ Kind, Title, Text string }
	e.Must("deck.today_get", nil, &today)
	if i := slices.IndexFunc(today, func(l struct{ Kind, Title, Text string }) bool { return l.Kind == "failures" }); i < 0 ||
		today[i].Title != "One failure" || !strings.Contains(today[i].Text, "×3") {
		t.Fatalf("Today has one failure counted 3: %+v", today)
	}

	var broken []harness.ListItem
	if err := json.Unmarshal(e.ScreenBlock("", "settings", "Broken now", map[string]any{"tab": "Health"})["items"], &broken); err != nil {
		t.Fatal(err)
	}
	if len(broken) != 1 || !strings.Contains(broken[0].Meta, "×3") || broken[0].Text != waits {
		t.Fatalf("Health has one card counted 3 that says the master waits for a sign-in: %+v", broken)
	}

	var sched []struct {
		Failure  string
		Failures int64
	}
	e.Must("deck.triggers_list", map[string]any{"project": "news"}, &sched)
	if len(sched) != 1 || sched[0].Failure == "" || sched[0].Failures != 3 {
		t.Fatalf("the schedule's trigger failed, counted 3: %+v", sched)
	}
	var did []harness.ListItem
	if err := json.Unmarshal(e.ScreenBlock("", "schedule", "Did not pass", nil)["items"], &did); err != nil {
		t.Fatal(err)
	}
	if len(did) != 1 || !strings.Contains(did[0].Meta, "×3") {
		t.Fatalf("Schedule shows one failure counted 3: %+v", did)
	}

	var memory map[string]json.RawMessage
	e.Must("deck.memory_map", nil, &memory)
	if _, ok := memory["repeats"]; ok || strings.Contains(string(memory["nodes"]), `"repeats"`) {
		t.Fatalf("failures are not memory: %s", memory["nodes"])
	}
}
