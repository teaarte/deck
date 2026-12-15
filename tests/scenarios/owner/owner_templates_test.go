package owner

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// screenTemplate is the shape a screen or settings tab of deck's own takes, or the exemption it stands under (SCR-046).
type screenTemplate string

const (
	tplGrid   screenTemplate = "a grid of cards"
	tplList   screenTemplate = "one list"
	tplForm   screenTemplate = "a settings form"
	tplFrame  screenTemplate = "the frame's own part"
	tplRecord screenTemplate = "a record's page, with the list whose row opens it"
)

// templateRow is a row of the templates' table: a screen file, a tab of it or "", its template and the title of the one
// list of failures a list's screen keeps above its list, if any.
type templateRow struct {
	file, tab string
	is        screenTemplate
	failures  string
}

// templateRows are every shipped screen and every tab of a screen of tabs, with its template; exemptions only SCR-046's.
var templateRows = []templateRow{
	{"chat.json", "", tplFrame, ""},
	{"island.json", "", tplFrame, ""},
	{"cockpit.json", "", tplFrame, ""},
	{"menu.json", "", tplFrame, ""},
	{"process.json", "", tplRecord, ""},
	{"project-document.json", "", tplRecord, ""},
	{"draft.json", "", tplRecord, ""},
	{"share.json", "", tplRecord, ""},
	{"rights-report.json", "", tplRecord, ""},
	{"schedule.json", "Schedule", tplList, "Did not pass"},
	{"schedule.json", "Runs", tplList, ""},
	{"spend.json", "", tplList, ""},
	{"files.json", "Files", tplList, ""},
	{"files.json", "Deki's documents", tplList, ""},
	{"files.json", "Snapshots", tplList, ""},
	{"settings.json", "Models", tplGrid, ""},
	{"settings.json", "Modules", tplGrid, ""},
	{"settings.json", "Rights", tplGrid, ""},
	{"settings.json", "Health", tplGrid, ""},
	{"settings.json", "Memory", tplList, ""},
	{"settings.json", "Devices", tplList, ""},
	{"settings.json", "Look", tplForm, ""},
	{"settings.json", "Advanced", tplForm, ""},
	{"settings.json", "Tokens", tplGrid, ""},
	{"project-settings.json", "Name and look", tplForm, ""},
	{"project-settings.json", "General", tplList, ""},
	{"project-settings.json", "Models", tplGrid, ""},
	{"project-settings.json", "Memory", tplList, ""},
	{"project-settings.json", "Files", tplList, ""},
	{"project-settings.json", "Schedule", tplList, "Did not pass"},
	{"project-settings.json", "Access", tplGrid, ""},
	{"project-settings.json", "Rights", tplList, ""},
	{"project-settings.json", "Health", tplGrid, ""},
}

// TestEachOfDecksScreensIsOneTemplate: spec: SCR-046, DSCR-041. Every shipped screen and tab stands in the table and
// keeps its template; a planted screen of each way a template breaks fails the same check.
func TestEachOfDecksScreensIsOneTemplate(t *testing.T) {
	t.Parallel()
	panels := shippedPanels(t)
	for _, name := range unlistedScreens(slices.Sorted(maps.Keys(panels))) {
		t.Errorf("%s stands in no row of the templates' table", name)
	}
	for _, s := range templateRows {
		name := s.key()
		t.Run(name, func(t *testing.T) {
			blocks, ok := panels[name]
			if !ok {
				t.Fatalf("the table names %s, which deck does not ship", name)
			}
			for _, b := range templateBreaks(blocks, s.is, s.failures) {
				t.Errorf("%s is not %s: %s", name, s.is, b)
			}
		})
	}

	planted := []struct {
		way      string
		is       screenTemplate
		blocks   string
		failures string
	}{
		{"a grid card that opens no dialog", tplGrid, `[{"type": "list", "title": "Accounts", "cards": true,
			"actions": [{"label": "Check", "command": "deck.provider_check"}]}]`, ""},
		{"a grid's stat that opens nothing", tplGrid, `[{"type": "stat", "title": "Revoke?"},
			{"type": "list", "title": "Rights", "cards": true, "actions": [{"verb": "open", "screen": "settings"}]}]`, ""},
		{"a list whose filters are not on top", tplList, `[{"type": "table", "title": "Runs"},
			{"type": "filter", "title": "Period", "param": "period"}]`, ""},
		{"a second list on a list's screen", tplList, `[{"type": "filter", "title": "Period", "param": "period"},
			{"type": "table", "title": "Runs"}, {"type": "list", "title": "Calls"}]`, ""},
		{"a form beside a list", tplList, `[{"type": "table", "title": "Runs"},
			{"type": "form", "command": "deck.setting_set"}]`, ""},
		{"a summary below its list", tplList, `[{"type": "table", "title": "Runs"},
			{"type": "diagram", "title": "What feeds what"}]`, ""},
		{"a list of errors its row does not name", tplList, `[{"type": "list", "title": "Waiting for you", "item": {"tone": "'error'"}},
			{"type": "table", "title": "Runs"}]`, "Failed"},
	}
	for _, p := range planted {
		var blocks []map[string]any
		if err := json.Unmarshal([]byte(p.blocks), &blocks); err != nil {
			t.Fatalf("%s: %v", p.way, err)
		}
		if b := templateBreaks(blocks, p.is, p.failures); len(b) != 1 {
			t.Errorf("the check finds %s as its one break: %q", p.way, b)
		}
	}
	if missed := unlistedScreens([]string{"planted.json"}); len(missed) != 1 {
		t.Errorf("the check passes a screen in no row of the table: %v", missed)
	}
}

func (s templateRow) key() string {
	if s.tab == "" {
		return s.file
	}
	return s.file + " → " + s.tab
}

// unlistedScreens are the names of screens and tabs no row of the table names.
func unlistedScreens(names []string) []string {
	var out []string
	for _, n := range names {
		if !slices.ContainsFunc(templateRows, func(s templateRow) bool { return s.key() == n }) {
			out = append(out, n)
		}
	}
	return out
}

// shippedPanels are the blocks of each shipped screen, a screen of one tabs block by each of its tabs.
func shippedPanels(t *testing.T) map[string][]map[string]any {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(harness.Root, "internal/app/screens/shipped/*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no screens of deck: %v", err)
	}
	out := map[string][]map[string]any{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(f)
		var sc struct {
			Blocks []map[string]any `json:"blocks"`
		}
		if json.Unmarshal(raw, &sc) != nil || len(sc.Blocks) != 1 || sc.Blocks[0]["type"] != "tabs" {
			out[name] = sc.Blocks
			continue
		}
		for _, tab := range blocksOf(sc.Blocks[0]["tabs"]) {
			out[fmt.Sprint(name, " → ", tab["title"])] = blocksOf(tab["blocks"])
		}
	}
	return out
}

// blocksOf are the objects of a JSON array, nil for anything else.
func blocksOf(x any) []map[string]any {
	l, _ := x.([]any)
	var out []map[string]any
	for _, b := range l {
		if m, ok := b.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// templateBreaks are the ways a panel's blocks leave its template, a list above a list's only the one of failures it
// names; none for an exemption. Dialogs are details.
func templateBreaks(blocks []map[string]any, is screenTemplate, failures string) []string {
	if is == tplFrame || is == tplRecord {
		return nil
	}
	var panel []map[string]any
	var flat func(bs []map[string]any)
	flat = func(bs []map[string]any) {
		for _, b := range bs {
			switch b["type"] {
			case "dialog":
			case "columns":
				flat(blocksOf(b["blocks"]))
			default:
				panel = append(panel, b)
			}
		}
	}
	flat(blocks)
	var out []string
	var forms, lists []map[string]any
	at := map[int]int{}
	above := false
	for i, b := range panel {
		switch {
		case b["type"] == "filter" && above:
			out = append(out, fmt.Sprintf("the filter %q stands below another block", b["title"]))
		case b["type"] != "filter":
			above = true
		}
		switch {
		case b["type"] == "form" || isSettingsTable(b):
			forms = append(forms, b)
		case b["type"] == "list" || b["type"] == "table" || b["type"] == "media":
			at[len(lists)] = i
			lists = append(lists, b)
		}
	}
	if is == tplForm {
		if len(forms) == 0 {
			out = append(out, "no form and no table of settings")
		}
		for _, b := range lists {
			if b["collapsed"] != true {
				out = append(out, fmt.Sprintf("the list %q stands beside the form", b["title"]))
			}
		}
		return out
	}
	for _, f := range forms {
		out = append(out, fmt.Sprintf("the form %q stands beside the list", blockName(f)))
	}
	if is == tplGrid {
		for _, b := range panel {
			if b["type"] == "stat" && !opensDetails(blocksOf(b["actions"])) {
				out = append(out, fmt.Sprintf("the stat %q opens no dialog", b["title"]))
			}
		}
		cards := 0
		for _, b := range lists {
			switch {
			case b["cards"] == true || b["entity"] == true:
				cards++
				if !cardsOpen(b) {
					out = append(out, fmt.Sprintf("a card of %q opens no dialog", b["title"]))
				}
			case b["collapsed"] != true:
				out = append(out, fmt.Sprintf("the list %q stands beside the cards", b["title"]))
			}
		}
		if cards == 0 {
			out = append(out, "no grid of cards")
		}
		return out
	}
	// The list is the last one unfolded, one of its title its other case; a list above it is the row's one list of
	// what failed, and below it only folded groups.
	main := -1
	for i, b := range lists {
		if b["collapsed"] != true {
			main = i
		}
	}
	if main < 0 {
		return append(out, "no list")
	}
	for _, b := range lists[:main] {
		switch {
		case b["collapsed"] == true:
			out = append(out, fmt.Sprintf("the folded group %q stands above its list", b["title"]))
		case !(b["title"] == failures && showsFailures(b)) && b["title"] != lists[main]["title"]:
			out = append(out, fmt.Sprintf("a second list %q stands beside %q", b["title"], lists[main]["title"]))
		}
	}
	for _, b := range panel[at[main]+1:] {
		if b["collapsed"] != true && b["type"] != "filter" && b["type"] != "form" && !isSettingsTable(b) {
			out = append(out, fmt.Sprintf("the block %q stands below its list, not folded", b["title"]))
		}
	}
	return out
}

// blockName is a block's title, or the command of a form without one.
func blockName(b map[string]any) string {
	if s, _ := b["title"].(string); s != "" {
		return s
	}
	return fmt.Sprint(b["command"])
}

// isSettingsTable is a table whose rows are settings, each value picked in place: a settings form drawn as rows.
func isSettingsTable(b map[string]any) bool {
	return b["type"] == "table" && slices.ContainsFunc(blocksOf(b["columns"]), func(c map[string]any) bool { return c["pick"] != nil })
}

// cardsOpen says a grid's card opens its details: an entity card its own window, another a dialog or screen by a button.
func cardsOpen(b map[string]any) bool {
	if b["entity"] == true {
		return true
	}
	acts := blocksOf(b["actions"])
	if item, ok := b["item"].(map[string]any); ok {
		acts = append(acts, blocksOf(item["actions"])...)
	}
	return opensDetails(acts)
}

// opensDetails says one of the actions opens a dialog or a screen.
func opensDetails(acts []map[string]any) bool {
	return slices.ContainsFunc(acts, func(a map[string]any) bool {
		params, _ := a["params"].(map[string]any)
		return a["screen"] != nil || params["dialog"] != nil
	})
}

// showsFailures says a list shows what failed: the tone of its items names an error, quoted either way.
func showsFailures(b map[string]any) bool {
	item, _ := b["item"].(map[string]any)
	tone := fmt.Sprint(item["tone"])
	return strings.Contains(tone, "'error'") || strings.Contains(tone, `"error"`)
}
