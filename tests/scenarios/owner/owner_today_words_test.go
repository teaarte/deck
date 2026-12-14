package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestReadAllSaysWhatItReadAndClosed (SCR-023): Read all answers one line of how many notes it read and failures it
// closed, and a failed run it closed is still a failed run.
func TestReadAllSaysWhatItReadAndClosed(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("tools", harness.ManifestWith(harness.ScriptManifest("run", "", ""), `"title": "Tools"`))
	e.SaveScript("tools", "scripts/main.py", "raise KeyError('source')\n")
	run := e.Start("tools", "run", nil)
	e.WaitState(run, "error")
	e.Must("deck.owner_notify", map[string]any{"project": "tools", "text": "a first note"}, nil)
	e.Must("deck.owner_notify", map[string]any{"project": "tools", "text": "a second note"}, nil)

	code, out := e.Press(e.Button("", "cockpit", nil, "deck.feed_mark_read", map[string]any{"all": "true"}))
	if code != 200 {
		t.Fatalf("Read all: %d %s", code, out)
	}
	var said struct {
		Line         string
		Read, Closed int64
	}
	if err := json.Unmarshal(out, &said); err != nil {
		t.Fatal(err)
	}
	if said.Read != 2 || said.Closed != 1 || said.Line != "Notes and changes read: 2; failures closed: 1" {
		t.Fatalf("Read all says in one line what it read and closed: %s", out)
	}
	if p := e.Proc(run); p.State != "error" {
		t.Fatalf("a failure Read all closed is still a failed run: %+v", p)
	}
}

// TestTodaySaysDekiAndOneDismissWord (SCR-023, SCR-034): Today names the master Deki and a module by its title, and
// every row of What was is dismissed by Got it, never Mark read.
func TestTodaySaysDekiAndOneDismissWord(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("tools", harness.ManifestWith(harness.ScriptManifest("run", "", ""), `"title": "Tools"`))
	e.SaveScript("tools", "scripts/main.py", "raise KeyError('source')\n")
	e.WaitState(e.Start("tools", "run", nil), "error")
	e.Must("deck.owner_notify", map[string]any{"project": "tools", "text": "a note"}, nil)
	e.Must("deck.owner_notify", map[string]any{"project": "master", "text": "a note of the master"}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": true}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "tools", "paused": true}, nil)

	paused := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "cockpit", "Paused modules", nil)["items"])
	var lines []string
	for _, it := range paused {
		lines = append(lines, it.Title)
		resume := false
		for _, a := range it.Actions {
			resume = resume || a["command"] == "deck.project_pause" && a["label"] == "Resume"
		}
		if !resume {
			t.Fatalf("a paused row resumes by Resume: %+v", it)
		}
	}
	if all := strings.Join(lines, "\n"); len(paused) != 2 || !strings.Contains(all, "Deki paused until you resume it") ||
		!strings.Contains(all, "Tools paused until you resume it") || strings.Contains(all, "master") || strings.Contains(all, "tools") {
		t.Fatalf("a paused row says Deki and the module's title: %q", lines)
	}

	var feed []struct {
		Project, Module string
		Kind            string
	}
	e.Must("deck.feed_list", map[string]any{"failures": true, "unread": true}, &feed)
	modules := map[string]string{}
	for _, f := range feed {
		modules[f.Project] = f.Module
	}
	if len(feed) != 3 || modules["master"] != "Deki" || modules["tools"] != "Tools" {
		t.Fatalf("the feed's lines name the module's title, Deki for the master: %+v", feed)
	}

	was := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "cockpit", "What was", nil)["items"])
	dismiss := 0
	for _, it := range was {
		for _, a := range it.Actions {
			switch a["command"] {
			case "deck.process_dismiss", "deck.feed_mark_read", "deck.health_mark_seen":
				if a["label"] != "Got it" {
					t.Fatalf("one word, Got it, dismisses a row of What was: %+v", a)
				}
				dismiss++
			}
		}
	}
	if dismiss != 3 {
		t.Fatalf("each of the three rows has its Got it: %+v", was)
	}
}
