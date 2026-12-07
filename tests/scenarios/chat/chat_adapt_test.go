package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// adaptManifest is a module of one screen with two tabs.
var adaptManifest = harness.Manifest(`{"commands": [{"name": "work", "title": "Work", "description": "Does work",
    "executor": {"type": "agent", "prompt": "Do the work."}}],
  "screens": [{"name": "main", "title": "Main", "blocks": [{"type": "tabs", "title": "Views", "tabs": [
    {"title": "All", "blocks": [{"type": "actions", "title": "Run", "actions": [{"label": "Work", "command": "work"}]}]},
    {"title": "Old", "blocks": [{"type": "actions", "title": "Again", "actions": [{"label": "Work", "command": "work"}]}]}]}]}],
  "menu": ["main"]}`)

// mainTabs gives the titles of the tabs of the screen main of a manifest.
func mainTabs(t *testing.T, text string) []string {
	t.Helper()
	var m struct {
		Screens []struct {
			Name   string
			Blocks []struct{ Tabs []struct{ Title string } }
		}
	}
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range m.Screens {
		for _, b := range s.Blocks {
			for _, tab := range b.Tabs {
				if s.Name == "main" {
					out = append(out, tab.Title)
				}
			}
		}
	}
	return out
}

// skillCommand is a command a skill names in backticks.
var skillCommand = regexp.MustCompile("`([a-z]+(?:_[a-z]+)*_(?:list|get|save|notify|search|set|delete|undo|upsert))`")

// TestTheReviewAdaptsAModule (MST-034, GATE-008): the daily review, given the adapt-modules skill, reads the module's
// use, hides a tab unused for 9 weeks by one manifest save and that is one line of the changes with its undo.
func TestTheReviewAdaptsAModule(t *testing.T) {
	t.Parallel()
	clock := &harness.Clock{At: harness.T0}
	var said sync.Map
	e := harness.New(t, harness.WithClock(clock), harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() != "review" {
			return provider.Result{Text: "ok"}
		}
		said.Store("skill", c.Req.Skills["adapt-modules/SKILL.md"])
		said.Store("prompt", c.Req.Prompt)
		out, bad := c.Tool(ctx, "module_use_list", map[string]any{"project": "notes", "fields": []string{"since", "tabs"}})
		var use struct {
			Tabs []struct {
				Screen, Name string
				Last         string `json:"last_used"`
			}
		}
		if bad || json.Unmarshal([]byte(out), &use) != nil {
			said.Store("use", out)
			return provider.Result{Text: "no use"}
		}
		said.Store("use", use.Tabs)
		hist, _ := c.Tool(ctx, "document_get", map[string]any{"project": "notes", "name": "manifest.json", "history": true})
		said.Store("history", hist)
		eight := clock.Now().AddDate(0, 0, -8*7).UTC().Format(time.DateOnly)
		var stale []string
		for _, tab := range use.Tabs {
			if tab.Screen == "main" && tab.Last != "" && tab.Last < eight {
				stale = append(stale, tab.Name)
			}
		}
		if len(stale) != 1 {
			return provider.Result{Text: fmt.Sprint("unused: ", stale)}
		}
		got, _ := c.Tool(ctx, "manifest_get", map[string]any{"project": "notes"})
		var cur struct{ Manifest string }
		_ = json.Unmarshal([]byte(got), &cur)
		var m map[string]any
		_ = json.Unmarshal([]byte(cur.Manifest), &m)
		b := m["screens"].([]any)[0].(map[string]any)["blocks"].([]any)[0].(map[string]any)
		b["tabs"] = slices.DeleteFunc(b["tabs"].([]any), func(x any) bool { return x.(map[string]any)["title"] == stale[0] })
		next, _ := json.Marshal(m)
		saved, bad := c.Tool(ctx, "manifest_save", map[string]any{"project": "notes", "manifest": string(next),
			"reason": fmt.Sprintf("Hidden tab %s: not used for 9 weeks", stale[0])})
		said.Store("save", fmt.Sprint(bad, " ", saved))
		return provider.Result{Text: "0 findings, 1 module changed"}
	}))
	e.Project("notes", harness.Declared(adaptManifest))
	current := func() string {
		var cur struct{ Manifest string }
		e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
		return cur.Manifest
	}

	// The owner opens the tab Old once, then for nine weeks only the screen.
	tabs := e.Read("notes", "main", nil).Tabs()
	if len(tabs) != 2 {
		t.Fatalf("main shows two tabs: %+v", tabs)
	}
	e.Read("notes", "main", map[string]any{"block": tabs[1].ID, "tab": tabs[1].Key})
	e.Tick()
	clock.Add(9 * 7 * 24 * time.Hour)
	e.Read("notes", "main", nil)
	e.Tick()

	var r struct{ Process int64 }
	e.Must("master.review", map[string]any{}, &r)
	e.WaitState(r.Process, "done")
	if v, _ := said.Load("skill"); !strings.Contains(fmt.Sprint(v), "name: adapt-modules") {
		t.Fatalf("the review's turn is given the adapt-modules skill: %q", v)
	}
	if v, _ := said.Load("prompt"); !strings.Contains(fmt.Sprint(v), "adapt-modules skill") {
		t.Fatalf("the review's prompt sends it to the skill: %q", v)
	}
	if v, _ := said.Load("history"); !strings.Contains(fmt.Sprint(v), `"created_at"`) {
		t.Fatalf("the review reads the age of the module from its manifest's history: %v", v)
	}
	if v, _ := said.Load("save"); !strings.HasPrefix(fmt.Sprint(v), "false ") {
		use, _ := said.Load("use")
		t.Fatalf("the review saves the manifest: %v (use %+v)", v, use)
	}
	if got := mainTabs(t, current()); !slices.Equal(got, []string{"All"}) {
		t.Fatalf("the tab unused for 9 weeks is hidden: %v", got)
	}

	type line struct {
		ID      int64
		Text    string
		CanUndo bool `json:"can_undo"`
	}
	var changes, notes []line
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &changes)
	e.Must("deck.feed_list", map[string]any{"kind": "note"}, &notes)
	if len(changes) != 1 || !changes[0].CanUndo || !strings.Contains(changes[0].Text, "Hidden tab Old: not used for 9 weeks") {
		t.Fatalf("the hiding is one line of the changes with what went, why and its undo: %+v", changes)
	}
	if len(notes) != 0 {
		t.Fatalf("the change is not told twice: %+v", notes)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": changes[0].ID}, nil)
	if got := mainTabs(t, current()); !slices.Equal(got, []string{"All", "Old"}) {
		t.Fatalf("the owner's undo gives the tab back: %v", got)
	}

	// The skill is shipped, and each command it names is deck's and one the review may call.
	var skill struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "master", "name": "skills/adapt-modules/SKILL.md"}, &skill)
	var cmds []struct{ Name string }
	e.Must("deck.commands_list", map[string]any{"fields": []string{"name"}}, &cmds)
	var master struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "master"}, &master)
	var mm struct {
		Commands []struct {
			Name     string
			Executor struct{ Calls []string }
		}
	}
	if err := json.Unmarshal([]byte(master.Manifest), &mm); err != nil {
		t.Fatal(err)
	}
	var calls []string
	for _, c := range mm.Commands {
		if c.Name == "review" {
			calls = c.Executor.Calls
		}
	}
	named := skillCommand.FindAllStringSubmatch(skill.Text, -1)
	if len(named) < 5 {
		t.Fatalf("the skill is shipped and names the commands it uses: %d %q", len(named), skill.Text)
	}
	for _, n := range named {
		if !slices.ContainsFunc(cmds, func(c struct{ Name string }) bool { return c.Name == "deck."+n[1] }) {
			t.Errorf("the skill names %s, which commands_list does not give", n[1])
		}
		if !slices.Contains(calls, "deck."+n[1]) {
			t.Errorf("the skill names %s, which the review may not call: %v", n[1], calls)
		}
	}
}
