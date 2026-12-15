package owner

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// tabKeys are the keys of the tabs of a view, in order.
func tabKeys(v *harness.View) []string {
	var out []string
	for _, tab := range v.Tabs() {
		out = append(out, tab.Key)
	}
	return out
}

// TestAModulesSettingsHoldFilesAndNoKeeping: Files beside Memory, Schedule, no Keeping, no Models without a model, one
// cover button, the state a title; Deki's tab, its name read now, wears the mascot. spec: SCR-025, MDL-044, SCR-046
func TestAModulesSettingsHoldFilesAndNoKeeping(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	e.Project("tasks", harness.TasksManifest)

	if got := fmt.Sprint(tabKeys(e.Read("digest", "settings", nil))); got != "[General Models Memory Files Schedule Access Rights Health]" {
		t.Fatalf("a module's settings have Files beside Memory, the tab Schedule and no Keeping: %s", got)
	}
	if got := tabKeys(e.Read("tasks", "settings", nil)); slices.Contains(got, "Models") || !slices.Contains(got, "Files") {
		t.Fatalf("a module that calls no model shows no Models tab: %v", got)
	}

	files := tabOf(t, e.Read("digest", "settings", map[string]any{"tab": "Files"}), "Files")
	if len(files.Blocks) != 2 || files.Blocks[0].Title != "Space on the disk" || files.Blocks[1].Kind != "media" || files.Blocks[1].Title != "" {
		t.Fatalf("Files opens with the space the module takes, then its files without a heading that repeats the tab: %+v", files.Blocks)
	}
	tiles := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("digest", "settings", "Files", nil)["files"])
	i := slices.IndexFunc(tiles, func(x harness.ListItem) bool { return x.Title == "Documents" })
	if i < 0 {
		t.Fatalf("Files holds the module's documents folder: %+v", tiles)
	}
	open := harness.Verb(t, tiles[i].Actions, "open")
	if params, _ := open["params"].(map[string]any); open["screen"] != "settings" || params["tab"] != "Files" || params["path"] != "documents" {
		t.Fatalf("a folder opens in the tab Files of the settings: %+v", open)
	}
	if docs := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("digest", "settings", "Files", map[string]any{"params": `{"path": "documents"}`})["files"]); !slices.ContainsFunc(docs, func(x harness.ListItem) bool { return x.Title == "manifest.json" }) {
		t.Fatalf("a folder of Files lists what is in it: %+v", docs)
	}

	general := tabOf(t, e.Read("digest", "settings", nil), "General")
	var shown []string
	for _, b := range general.Blocks {
		if b.Kind != "dialog" {
			shown = append(shown, b.Title)
		}
	}
	if fmt.Sprint(shown) != "[Module]" {
		t.Fatalf("General is the module, its covers in the one dialog its button opens: %v", shown)
	}
	module := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("digest", "settings", "Module", nil)["items"])
	if len(module) != 1 || !slices.Contains([]string{"Works", "Paused", "Waiting for you", "Failed"}, module[0].Meta) {
		t.Fatalf("the module's state is said as a title, without its name: %+v", module)
	}
	var covers []string
	for _, a := range module[0].Actions {
		if l, _ := a["label"].(string); strings.Contains(strings.ToLower(l), "cover") {
			covers = append(covers, l)
		}
	}
	if fmt.Sprint(covers) != "[Covers]" {
		t.Fatalf("the module has one button of its covers: %v", covers)
	}
	dialog := e.Read("digest", "settings", map[string]any{"dialog": "cover", "params": `{"name": "digest"}`})
	raw, _ := json.Marshal(dialog.Data)
	for _, want := range []string{`deck.project_cover_set`, `Draw the cover for this theme`, `"screen":{"project":"digest"}`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("the dialog of covers lists them, uploads one and draws one for this module (%s): %s", want, raw)
		}
	}

	deki := e.Read("master", "settings", nil)
	keys := tabKeys(deki)
	if len(keys) == 0 || keys[0] != "Name and look" || slices.Contains(keys, "Files") || !slices.Contains(keys, "Models") || slices.Contains(keys, "Keeping") {
		t.Fatalf("Deki's settings open on its name and look, with its models and no Files: %v", keys)
	}
	if tab := tabOf(t, deki, "Name and look"); tab.Icon != "deki" || len(tab.Blocks) == 0 || tab.Blocks[0].Fields["icon"] != "deki" {
		t.Fatalf("Deki's tab wears the mascot: %+v", tab)
	}
	if f := formIn(t, e, "master", "Name and look", "deck.mascot_set", nil); f.Values["name"] != "Deki" {
		t.Fatalf("the Name field holds Deki's name: %+v", f.Values)
	}
	e.Must("deck.mascot_set", map[string]any{"name": "Bat"}, nil)
	if f := formIn(t, e, "master", "Name and look", "deck.mascot_set", nil); f.Values["name"] != "Bat" {
		t.Fatalf("the Name field holds the name given last: %+v", f.Values)
	}
}
