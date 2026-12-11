package owner

import (
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestACardShowsItsModelMarks: a list's item may name the models of a line as logos, which screen_get passes as a
// list of words; a line naming none has none, and a save compiles the expression.
func TestACardShowsItsModelMarks(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	from := `"item": {"title": "title"}`
	m := strings.Replace(harness.WebNotes, from, `"item": {"title": "title", "logos": "[source, note]"}`, 1)
	if m == harness.WebNotes {
		t.Fatalf("the manifest has no %s", from)
	}
	e.Project("web", harness.Declared(m))
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(
		map[string]any{"title": "served", "source": "openai", "note": "claude-sonnet"}, map[string]any{"title": "none"})}, nil)
	items := harness.BlockData[[]struct {
		Title string
		Logos []string
	}](t, e.ScreenBlock("web", "main", "Work", nil)["items"])
	got := map[string][]string{}
	for _, it := range items {
		got[it.Title] = it.Logos
	}
	if !slices.Equal(got["served"], []string{"openai", "claude-sonnet"}) {
		t.Fatalf("a line passes the words of its models in order: %+v", items)
	}
	if v, ok := got["none"]; !ok || len(v) != 0 {
		t.Fatalf("a line naming no model has no logos: %+v", items)
	}
	bad := strings.Replace(harness.WebNotes, from, `"item": {"title": "title", "logos": "[source +"}`, 1)
	e.Refused("deck.project_create", map[string]any{"name": "bad", "manifest": bad}, 422, "item logos")
}
