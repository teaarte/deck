package owner

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// formNow is the value of the form of a tab that calls command: its fields, the values it shows and those it sends.
type formNow struct {
	Commands []struct {
		Name  string `json:"name"`
		Input struct {
			Properties map[string]any `json:"properties"`
		} `json:"input"`
	} `json:"commands"`
	Values map[string]any `json:"values"`
	Fixed  map[string]any `json:"fixed"`
}

// formIn is the form of a tab of a screen that calls command, read as the owner opens the tab or a dialog of it.
func formIn(t *testing.T, e *harness.Env, project, tab, command string, extra map[string]any) formNow {
	t.Helper()
	in := harness.Merge(map[string]any{"tab": tab}, extra)
	for _, d := range e.Screen(project, "settings", in) {
		if strings.Contains(string(d["value"]), `"name":"`+command+`"`) {
			return harness.BlockData[formNow](t, d["value"])
		}
	}
	t.Fatalf("%s has no form of %s", tab, command)
	return formNow{}
}

// TestLookSetsTheRoundnessOfTheThemeInUse: Look itself holds the roundness of the theme in use, read as it is now, and
// saves it as a new revision of that theme; the theme's card has no Corners of its own. spec: SCR-028, DSCR-024
func TestLookSetsTheRoundnessOfTheThemeInUse(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	round := func() formNow { return formIn(t, e, "", "Look", "deck.theme_save", nil) }
	f := round()
	if len(f.Commands) != 1 || fmt.Sprint(f.Values["roundness"]) != "1.3" || f.Fixed["name"] != "juce" {
		t.Fatalf("Look's roundness reads juce's 1.3 and saves juce: %+v", f)
	}
	for _, hidden := range []string{"name", "text", "if_revision", "reason"} {
		if f.Commands[0].Input.Properties[hidden] != nil {
			t.Fatalf("Look shows only the roundness, not %q: %v", hidden, f.Commands[0].Input.Properties)
		}
	}
	e.Must("deck.theme_save", map[string]any{"name": "juce", "roundness": 0.5}, nil)
	if f := round(); fmt.Sprint(f.Values["roundness"]) != "0.5" {
		t.Fatalf("a saved roundness is what Look reads next: %+v", f.Values)
	}
	var themes []struct {
		Name      string
		Roundness float64
		Actions   []map[string]any
	}
	e.Must("deck.themes_list", nil, &themes)
	i := slices.IndexFunc(themes, func(x struct {
		Name      string
		Roundness float64
		Actions   []map[string]any
	}) bool {
		return x.Name == "juce"
	})
	if i < 0 || themes[i].Roundness != 0.5 {
		t.Fatalf("themes_list says the roundness of each theme: %+v", themes)
	}
	if slices.ContainsFunc(themes[i].Actions, func(a map[string]any) bool { return a["label"] == "Corners" }) {
		t.Fatalf("the corners are set on Look, not by a button of the theme's card: %+v", themes[i].Actions)
	}
}

// TestDecksFallbacksAndDevicesSayNoMechanics: the fallbacks of one of deck's works ask no command, and Devices does not
// name the command that pairs a node. spec: SCR-034, MDL-044
func TestDecksFallbacksAndDevicesSayNoMechanics(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	f := formIn(t, e, "", "Models", "deck.assignment_set", map[string]any{"dialog": "assign", "params": `{"role": "search", "models": ""}`})
	if f.Commands[0].Input.Properties["command"] != nil || f.Commands[0].Input.Properties["models"] == nil {
		t.Fatalf("the fallbacks of a work ask its chain, not a command: %v", f.Commands[0].Input.Properties)
	}
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))
	if f := formIn(t, e, "digest", "Models", "deck.assignment_set", map[string]any{"dialog": "assign", "params": `{"role": "agent", "command": "work"}`}); f.Commands[0].Input.Properties["command"] != nil || f.Fixed["command"] != "work" {
		t.Fatalf("a module's fallbacks keep the command they are of out of sight: %+v", f)
	}
	raw, _ := json.Marshal(e.Read("", "settings", map[string]any{"tab": "Devices"}).Blocks)
	if strings.Contains(string(raw), "deck pair") || !strings.Contains(string(raw), "lends deck its models") {
		t.Fatalf("Devices says what a node is without the command that pairs it: %s", raw)
	}
}
