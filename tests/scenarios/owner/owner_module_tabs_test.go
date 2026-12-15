package owner

import (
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
// cover block, the state without the name; Deki's tab wears the mascot. spec: SCR-025, MDL-044, DSCR-021, SCR-046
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
	if fmt.Sprint(shown) != "[Module Covers]" {
		t.Fatalf("General is the module and one block of its covers: %v", shown)
	}
	module := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("digest", "settings", "Module", nil)["items"])
	if len(module) != 1 || strings.Contains(module[0].Meta, "digest") || module[0].Meta == "" {
		t.Fatalf("the module's state is said without its name: %+v", module)
	}

	deki := e.Read("master", "settings", nil)
	keys := tabKeys(deki)
	if len(keys) == 0 || keys[0] != "Deki" || slices.Contains(keys, "Files") || !slices.Contains(keys, "Models") || slices.Contains(keys, "Keeping") {
		t.Fatalf("Deki's settings open on its tab, with its models and no Files: %v", keys)
	}
	if tab := tabOf(t, deki, "Deki"); tab.Icon != "deki" || len(tab.Blocks) == 0 || tab.Blocks[0].Fields["icon"] != "deki" {
		t.Fatalf("Deki's tab wears the mascot: %+v", tab)
	}
}
