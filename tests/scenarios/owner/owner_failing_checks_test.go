package owner

import (
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestAFailingCheckStaysAfterReadAll: Read all marks a failing check read, yet the module's card, its state and
// deck's Health still say it fails, as the check still fails. spec: SCR-023, SCR-025
func TestAFailingCheckStaysAfterReadAll(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	share := strings.Replace(harness.AgentCommand("share", ""), `"executor":`, `"requires": ["no_cloud"], "executor":`, 1)
	e.Project("reading", harness.TestManifest([]string{share}, nil))
	e.WaitHealth("command:reading.share", "error")
	fails := func(when string) {
		t.Helper()
		var ps []struct{ Name, State string }
		e.Must("deck.projects_list", map[string]any{"project": "reading"}, &ps)
		failing := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Modules failing now", nil)["items"])
		if m := menuEntry(e, "reading"); m.Errors != 1 || len(ps) != 1 || ps[0].State != "failed" || len(failing) != 1 {
			t.Fatalf("%s, a check that fails is on the card, in the module's state and in Health: %+v %+v %+v", when, m, ps, failing)
		}
	}
	fails("before Read all")
	e.Must("deck.feed_mark_read", map[string]any{"all": true}, nil)
	if seen, failing := e.HealthSeen("reading", "command:reading.share"); !seen || !failing {
		t.Fatalf("Read all marks the failing check read: %v %v", seen, failing)
	}
	fails("after Read all")
}

// TestAModuleHealthSaysAFailingCheckInTheOwnersWords: a module's Health says what fails and what to do, as Today
// does; the failure itself is under the details. spec: SCR-025, SCR-034
func TestAModuleHealthSaysAFailingCheckInTheOwnersWords(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	share := strings.Replace(harness.AgentCommand("share", ""), `"executor":`, `"requires": ["no_cloud"], "executor":`, 1)
	e.Project("reading", harness.TestManifest([]string{share}, nil))
	e.WaitHealth("command:reading.share", "error")
	checks := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("reading", "settings", "Checks", map[string]any{"tab": "Health"})["items"])
	if !slices.ContainsFunc(checks, func(it harness.ListItem) bool {
		return it.Title == "share cannot run" && it.Text == "See the details, or ask Deki" && strings.Contains(it.Details, "no provider fits reading.share")
	}) {
		t.Fatalf("the check says what fails and what to do, its failure under the details: %+v", checks)
	}

}
