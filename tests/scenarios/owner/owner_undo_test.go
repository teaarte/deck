package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// undoManifest posts a note to a service and takes it back by a delete.
func undoManifest(url string) string {
	return harness.Manifest(fmt.Sprintf(`{"commands": [{"name": "work", "title": "Work", "description": "Works with the service.",
    "result": {"type": "object"}, "executor": {"type": "agent", "prompt": "Post the note."}}],
  "tools": {"http": [{"name": "post", "description": "Posts a note", "method": "POST", "url": "%[1]s/items/{id}", "undo": "unpost",
    "body": {"text": "{text}"}, "input": {"type": "object", "properties": {"id": {"type": "string"}, "text": {"type": "string"}},
      "required": ["id", "text"]}},
    {"name": "unpost", "description": "Deletes a note", "method": "DELETE", "url": "%[1]s/items/{id}",
    "input": {"type": "object", "properties": {"id": {"type": "string"}, "text": {"type": "string"}}, "required": ["id"]}}]},
  "rights": [{"right": "send", "what": ["post", "unpost"], "why": "posts notes to the service"}]}`, url))
}

// TestAFailedUndoTellsTheOwner (GATE-017): an undo whose call fails writes a deck note and the module's health row
// of undo; a later undo that succeeds clears the row; an undo refused as changed since writes neither.
func TestAFailedUndoTellsTheOwner(t *testing.T) {
	t.Parallel()
	var broken atomic.Bool
	broken.Store(true)
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Method == http.MethodDelete && broken.Load() {
			http.Error(w, "the service is down", http.StatusInternalServerError)
			return
		}
		harness.JsonReply(w, `{"ok": true}`)
	})
	e := harness.New(t)
	e.Project("notes", undoManifest(svc.URL))
	e.Grant("notes", "send", "post", "unpost")
	_, tok := e.Token("terminal", "deck.*", "notes.*")
	changes := func() []feedChange {
		var feed []feedChange
		e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
		return feed
	}
	notes := func() []feedChange {
		var feed []feedChange
		e.Must("deck.feed_list", map[string]any{"kind": "note"}, &feed)
		return feed
	}
	undoRow := func() *harness.HealthRow {
		for _, h := range e.Health("notes") {
			if h.Subject == "undo:notes" {
				return &h
			}
		}
		return nil
	}

	if code, out := e.As(tok).Call("notes.post", map[string]any{"id": "a", "text": "hi"}); code != 200 {
		t.Fatalf("the token posts: %d %s", code, out)
	}
	feed := changes()
	if len(feed) != 1 || !feed[0].CanUndo || !strings.Contains(feed[0].Text, "made without you") {
		t.Fatalf("the post is a line of made without you with its undo: %+v", feed)
	}
	if code, out := e.Call("deck.feed_undo", map[string]any{"entry": feed[0].ID}); code == 200 {
		t.Fatalf("the undo the service fails fails the press: %s", out)
	}
	ns := notes()
	if len(ns) != 1 || ns[0].Author != "deck" || !strings.Contains(ns[0].Text, "The undo of notes.unpost failed") ||
		!strings.Contains(ns[0].Text, "500") {
		t.Fatalf("the failed undo is a note of deck in the feed: %+v", ns)
	}
	if h := undoRow(); h == nil || h.Status != "error" || !strings.Contains(h.Error, "500") {
		t.Fatalf("the failed undo is an error row of the module's health: %+v", h)
	}
	if feed := changes(); !feed[0].CanUndo {
		t.Fatalf("a failed undo leaves the change to undo: %+v", feed)
	}

	broken.Store(false)
	e.Must("deck.feed_undo", map[string]any{"entry": feed[0].ID}, nil)
	if h := undoRow(); h != nil {
		t.Fatalf("an undo of the module that succeeds clears the row: %+v", h)
	}

	// A refusal of the press as changed since is no failed undo.
	_, s := e.Token("editor", "deck.*")
	term, err := e.Terminal(s)
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &m)
	harness.Use(term, "manifest_save", map[string]any{"project": "notes", "manifest": strings.Replace(m.Manifest, `"Work"`, `"Work hard"`, 1)})
	harness.Use(term, "manifest_save", map[string]any{"project": "notes", "manifest": strings.Replace(m.Manifest, `"Work"`, `"Work harder"`, 1)})
	feed = changes()
	var older int64
	for _, c := range feed {
		if strings.Contains(c.Text, "manifest") && c.CanUndo {
			older = c.ID
		}
	}
	if older == 0 {
		t.Fatalf("the edits are lines with an undo: %+v", feed)
	}
	if code, out := e.Call("deck.feed_undo", map[string]any{"entry": older}); code != 409 || !strings.Contains(string(out), "changed after") {
		t.Fatalf("the undo of a change the document moved on from is refused: %d %s", code, out)
	}
	if ns := notes(); len(ns) != 1 {
		t.Fatalf("a refused press writes no note: %+v", ns)
	}
	if h := undoRow(); h != nil {
		t.Fatalf("a refused press writes no row: %+v", h)
	}
}

// tabsManifest has two screens, each a block of two tabs.
var tabsManifest = harness.Manifest(`{"commands": [{"name": "work", "title": "Work", "description": "Does work",
    "executor": {"type": "agent", "prompt": "Do the work."}}],
  "screens": [
    {"name": "main", "title": "Main", "blocks": [{"type": "tabs", "title": "Views", "tabs": [
      {"title": "All", "blocks": [{"type": "actions", "title": "Run", "actions": [{"label": "Work", "command": "work"}]}]},
      {"title": "Old", "blocks": [{"type": "actions", "title": "Again", "actions": [{"label": "Work", "command": "work"}]}]}]}]},
    {"name": "more", "title": "More", "blocks": [{"type": "tabs", "title": "Periods", "tabs": [
      {"title": "Week", "blocks": [{"type": "actions", "title": "Weekly", "actions": [{"label": "Work", "command": "work"}]}]},
      {"title": "Month", "blocks": [{"type": "actions", "title": "Monthly", "actions": [{"label": "Work", "command": "work"}]}]}]}]}],
  "menu": ["main", "more"]}`)

// tabsOf gives the titles of the tabs of each screen of a manifest.
func tabsOf(t *testing.T, text string) map[string][]string {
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
	out := map[string][]string{}
	for _, s := range m.Screens {
		for _, b := range s.Blocks {
			for _, tab := range b.Tabs {
				out[s.Name] = append(out[s.Name], tab.Title)
			}
		}
	}
	return out
}

// withTabs is a manifest with the tabs of the block of a screen changed by edit.
func withTabs(t *testing.T, text, screen string, edit func(tabs []any) []any) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		t.Fatal(err)
	}
	for _, s := range m["screens"].([]any) {
		if s := s.(map[string]any); s["name"] == screen {
			b := s["blocks"].([]any)[0].(map[string]any)
			b["tabs"] = edit(b["tabs"].([]any))
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestAManifestEditOfTheMasterUndoes (GATE-008): the master's hiding of a tab is undone alone, the owner's later rename
// kept; an undo over a part the owner changed since is refused.
func TestAManifestEditOfTheMasterUndoes(t *testing.T) {
	t.Parallel()
	hide := make(chan string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		var tab string
		select {
		case tab = <-hide:
		default:
			return provider.Result{Text: "ok"}
		}
		got, _ := c.Tool(ctx, "manifest_get", map[string]any{"project": "notes"})
		var cur struct{ Manifest string }
		_ = json.Unmarshal([]byte(got), &cur)
		next := withTabs(t, cur.Manifest, "main", func(tabs []any) []any {
			return slices.DeleteFunc(tabs, func(x any) bool { return x.(map[string]any)["title"] == tab })
		})
		c.Tool(ctx, "manifest_save", map[string]any{"project": "notes", "manifest": next, "reason": "the tab was not used for 9 weeks"})
		return provider.Result{Text: "Hidden."}
	}))
	e.Project("notes", harness.Declared(tabsManifest))
	current := func() string {
		var cur struct{ Manifest string }
		e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
		return cur.Manifest
	}
	changes := func() []feedChange {
		var feed []feedChange
		e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
		return feed
	}
	rename := func(screen, from, to string) {
		e.Must("deck.manifest_save", map[string]any{"project": "notes", "manifest": withTabs(t, current(), screen, func(tabs []any) []any {
			for _, x := range tabs {
				if x := x.(map[string]any); x["title"] == from {
					x["title"] = to
				}
			}
			return tabs
		})}, nil)
	}

	hide <- "Old"
	e.MasterSaid(e.Say(0, "tidy the notes module"), 1)
	if got := tabsOf(t, current()); !slices.Equal(got["main"], []string{"All"}) {
		t.Fatalf("the master's save hides the tab: %v", got)
	}
	feed := changes()
	if len(feed) != 1 || !feed[0].CanUndo || !strings.Contains(feed[0].Text, "changed the manifest of notes") ||
		!strings.Contains(feed[0].Text, "not used for 9 weeks") {
		t.Fatalf("the save is a line of the changes with its undo and why: %+v", feed)
	}

	rename("more", "Week", "This week")
	e.Must("deck.feed_undo", map[string]any{"entry": feed[0].ID}, nil)
	got := tabsOf(t, current())
	if !slices.Equal(got["main"], []string{"All", "Old"}) || !slices.Equal(got["more"], []string{"This week", "Month"}) {
		t.Fatalf("the undo gives back the hidden tab and keeps the owner's rename: %v", got)
	}
	if feed := changes(); feed[0].CanUndo {
		t.Fatalf("an undone change has no undo left: %+v", feed)
	}

	// The owner renames a tab of the very block the master changed: the undo would go over it.
	hide <- "Old"
	e.MasterSaid(e.Say(0, "tidy the notes module again"), 1)
	rename("main", "All", "Everything")
	before := current()
	feed = changes()
	e.Refused("deck.feed_undo", map[string]any{"entry": feed[0].ID}, 409, "changed after")
	if current() != before {
		t.Fatal("a refused undo changes nothing")
	}
}
