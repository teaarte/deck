package owner

import (
	"strings"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestDekiTakesTheNameTheOwnerGives: once the owner renames Deki, Today's line of the setup, the feed's hints and
// deck's notes, the dock's refusal and the menu read the new name, in English and in Russian, and none says Deki.
func TestDekiTakesTheNameTheOwnerGives(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	ru := e.In("ru")
	deki := []string{"Deki", words.In("ru")["Deki"]}
	named := func(what, text string) {
		t.Helper()
		for _, d := range deki {
			if strings.Contains(text, d) {
				t.Fatalf("%s still says %s: %q", what, d, text)
			}
		}
		if !strings.Contains(text, "Bat") {
			t.Fatalf("%s says the owner's name: %q", what, text)
		}
	}
	type line struct{ Kind, Title, Text string }
	var start []line
	e.Must("deck.today_start_list", nil, &start)
	if len(start) != 1 || start[0].Kind != "setup" || !strings.Contains(start[0].Title, "Deki") {
		t.Fatalf("a fresh deck's Today offers the setup with Deki: %+v", start)
	}

	e.Must("deck.mascot_set", map[string]any{"name": "Bat"}, nil)
	for _, c := range []harness.Client{e.In("en"), ru} {
		var start []line
		c.Must("deck.today_start_list", nil, &start)
		if len(start) != 1 || start[0].Kind != "setup" {
			t.Fatalf("Today still offers the setup: %+v", start)
		}
		named("Today's title", start[0].Title)
		named("Today's text", start[0].Text)
	}
	var menu struct{ Master struct{ Title string } }
	e.Must("deck.menu_get", nil, &menu)
	if menu.Master.Title != "Bat" {
		t.Fatalf("the menu names the master Bat: %+v", menu)
	}
	e.Refused("deck.dock_pin", map[string]any{"project": "master", "pinned": true}, 422, "in the dock as Bat")

	e.Project("broken", harness.ScriptManifest("main", "", ""))
	e.SaveScript("broken", "scripts/main.py", "import sys\nsys.exit(3)\n")
	e.WaitState(e.Start("broken", "main", nil), "error")
	// The note deck writes when the theme it wore is gone at its start.
	e.SQL(`INSERT INTO feed (workspace_id, project_id, kind, author, text, created_at)
		SELECT workspace_id, id, 'note', 'deck', 'The theme bright is gone from deck, so deck wears glass now; ask Deki to make bright again from its example.', '2026-12-11T00:00:00Z'
		FROM project WHERE builtin = 1`)
	type row struct{ Kind, Text, Hint string }
	for _, c := range []harness.Client{e.In("en"), ru} {
		var fails []row
		c.Must("deck.feed_list", map[string]any{"kind": "failure"}, &fails)
		if len(fails) == 0 {
			t.Fatal("the failed run is a line of the feed")
		}
		for _, f := range fails {
			named("the feed's hint", f.Hint)
		}
		var feed []row
		c.Must("deck.feed_list", nil, &feed)
		var notes int
		for _, f := range feed {
			if strings.Contains(f.Text, "bright") {
				notes++
				named("deck's note", f.Text)
			}
		}
		if notes != 1 {
			t.Fatalf("deck's note of the theme is in the feed: %+v", feed)
		}
	}
}
