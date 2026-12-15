package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/provider"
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

// TestTodaysChangeRowSaysNoActor (SCR-034): a change an agent made is a row of What was by its module, with no actor id
// or process number in its line.
func TestTodaysChangeRowSaysNoActor(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Tool(ctx, "record_update", map[string]any{"collection": "ideas", "where": "topic == 'b'", "patch": `{"score": 0}`, "max": 10})
		return provider.Result{Structured: json.RawMessage(`{"written": 0}`)}
	}))
	p := e.Project("ideas", harness.ManifestWith(harness.IdeasManifest, `"title": "Ideas"`))
	for _, title := range []string{"one", "two"} {
		e.Must("deck.record_upsert", map[string]any{"project": "ideas", "collection": "ideas",
			"records": harness.Jsonl(map[string]any{"title": title, "score": 1, "topic": "b"})}, nil)
	}
	run := e.Run(p, "collect")
	e.WaitState(run, "done")
	was := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "cockpit", "What was", nil)["items"])
	var change *harness.ListItem
	for i, it := range was {
		if strings.Contains(it.Title, "made without you") {
			change = &was[i]
		}
	}
	if change == nil {
		t.Fatalf("the agent's change is a row of What was: %+v", was)
	}
	if !strings.HasPrefix(change.Meta, "Ideas") || strings.Contains(change.Meta, "agent") || strings.Contains(change.Meta, fmt.Sprint(run)) {
		t.Fatalf("a change row names its module and no actor or process: %q", change.Meta)
	}
}
