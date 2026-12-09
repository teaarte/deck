package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// failingDigest is a module whose one scheduled agent command fails each run, run once.
func failingDigest(t *testing.T) (*harness.Env, int64) {
	t.Helper()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	var ts []struct {
		ID          int64
		LastProcess int64 `json:"last_process"`
	}
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, nil)
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.WaitState(ts[0].LastProcess, "error")
	return e, ts[0].LastProcess
}

// TestAModulesSettingsAreTabsByResponsibility: a module's settings are tabs by responsibility, each setting in one, its
// models on Models alone, its Keeping that of Settings, its head how its runs fail. spec: SCR-025, MDL-044, DSCR-021
func TestAModulesSettingsAreTabsByResponsibility(t *testing.T) {
	t.Parallel()
	e, failed := failingDigest(t)
	v := e.View("digest", "settings", nil)
	var tabs []string
	for _, tab := range v.Tabs() {
		tabs = append(tabs, tab.Key)
	}
	if fmt.Sprint(tabs) != "[General Models Runs by itself Access Rights Keeping Health]" {
		t.Fatalf("a module's settings are tabs by responsibility: %v", tabs)
	}
	if n := len(v.Kind("tabs")); n != 1 {
		t.Fatalf("one head and one row of tabs, not tabs inside tabs: %d", n)
	}
	where := map[string][]string{}
	for _, tab := range v.Tabs() {
		var walk func(bs []*harness.Block)
		walk = func(bs []*harness.Block) {
			for _, b := range bs {
				if b.Title != "" {
					where[b.Title] = append(where[b.Title], tab.Key)
				}
				walk(b.Blocks)
			}
		}
		walk(tab.Blocks)
	}
	for title, in := range where {
		if len(in) > 1 {
			t.Fatalf("each setting stands in one tab, %q in %v", title, in)
		}
	}
	for title, tab := range map[string]string{"Module": "General", "Upload a cover": "General", "Covers": "General", "Models": "Models",
		"What runs by itself": "Runs by itself", "Folders": "Access", "Rights": "Rights", "Keeping": "Keeping",
		"Failed runs": "Health"} {
		if fmt.Sprint(where[title]) != "["+tab+"]" {
			t.Fatalf("%q stands in %s: %v", title, tab, where[title])
		}
	}
	if where["Commands"] != nil || where["Advanced"] != nil {
		t.Fatalf("no second list of the commands and no tab of the rest: %v", where)
	}
	for _, c := range v.Block("What runs by itself").Fields["columns"].([]any) {
		if c.(map[string]any)["label"] == "Model" {
			t.Fatal("a work's model is set on Models, not in the schedule's rows")
		}
	}
	module := v.Block("Module").Items()
	if len(module) != 1 || harness.HasVerb(module[0].Actions, "rights") || slices.ContainsFunc(module[0].Actions, func(a map[string]any) bool { return a["label"] == "Rights" }) {
		t.Fatalf("the module's card holds no second way to its rights: %+v", module)
	}

	work := harness.FindItem(t, v.Block("Models").Items(), "work")
	if len(work.Actions) == 0 || work.Actions[0]["verb"] != "fallbacks" || !harness.HasVerb(work.Actions, "model") {
		t.Fatalf("a work's card opens its fallbacks and changes its model: %+v", work.Actions)
	}
	params, _ := json.Marshal(work.Actions[0]["params"])
	runs := e.View("digest", "settings", map[string]any{"tab": "Models", "dialog": "assign", "params": string(params)}).Block("Last runs").Items()
	if len(runs) != 1 || runs[0].Tone != "error" || runs[0].Text == "" {
		t.Fatalf("the fallbacks of a work say where it ran last and why it failed: %+v", runs)
	}

	keep := v.Block("Keeping")
	deck := e.View("", "settings", nil).Block("Keeping")
	if fmt.Sprint(keep.Fields) != fmt.Sprint(deck.Fields) {
		t.Fatalf("a module's Keeping is the block of Settings:\n%v\n%v", keep.Fields, deck.Fields)
	}
	edit := keep.Rows()[0].Actions[0]
	if p := edit["params"].(map[string]any); p["project"] != "digest" {
		t.Fatalf("a term set on a module's Keeping is the module's own: %+v", edit)
	}

	var menu struct {
		Projects []struct {
			Project string
			Fails   *struct {
				Title string
				Times int64
			}
		}
	}
	e.Must("deck.menu_get", nil, &menu)
	i := slices.IndexFunc(menu.Projects, func(p struct {
		Project string
		Fails   *struct {
			Title string
			Times int64
		}
	}) bool {
		return p.Project == "digest"
	})
	if i < 0 || menu.Projects[i].Fails == nil || menu.Projects[i].Fails.Title != "work" || menu.Projects[i].Fails.Times != 1 {
		t.Fatalf("the head of a module says which of its works fails and how often (process %d): %+v", failed, menu.Projects)
	}
}

// TestAFailedRunsCardOpensDecksRunScreen: a failed run on a module's Health opens deck's screen of that run, not a
// screen of the module that does not exist. spec: SCR-031, DSCR-021
func TestAFailedRunsCardOpensDecksRunScreen(t *testing.T) {
	t.Parallel()
	e, failed := failingDigest(t)
	items := e.View("digest", "settings", map[string]any{"tab": "Health"}).Block("Failed runs").Items()
	if len(items) != 1 || items[0].Title != "work" || items[0].Tone != "error" {
		t.Fatalf("a failed run is a red card of its work by its title: %+v", items)
	}
	i := slices.IndexFunc(items[0].Actions, func(a map[string]any) bool { return a["screen"] == "process" })
	if i < 0 {
		t.Fatalf("the card of a failed run opens it: %+v", items[0].Actions)
	}
	open := items[0].Actions[i]
	if open["project"] != nil || open["record"] != float64(failed) {
		t.Fatalf("the card opens deck's own screen of the run: %+v", open)
	}
	in := map[string]any{"screen": open["screen"], "record": failed}
	if code, out := e.Call("deck.screen_get", in); code != 200 || strings.Contains(string(out), "no screen") {
		t.Fatalf("the screen the card opens shows the run: %d %s", code, out)
	}
	if code, _ := e.Call("deck.screen_get", map[string]any{"project": "digest", "screen": "process", "record": failed}); code == 200 {
		t.Fatal("the case would pass with the module's own screen of the run")
	}
}
