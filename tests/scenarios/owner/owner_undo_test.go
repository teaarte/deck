package owner

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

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
	harness.Use(term, "manifest_save", map[string]any{"project": "notes", "manifest": m.Manifest})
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
