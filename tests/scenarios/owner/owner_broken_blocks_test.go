package owner

import (
	"strings"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// brokenManifest has a screen whose list fails on a record without a note, and one whose table reads a collection
// the module does not have.
var brokenManifest = harness.Manifest(`{
  "collections": [{"name": "tasks", "description": "Tasks.", "key": "title", "schema": {"type": "object",
    "properties": {"title": {"type": "string"}, "note": {"type": "string"}}}}],
  "screens": [
    {"name": "board", "title": "Board", "blocks": [
      {"type": "list", "title": "Tasks", "source": {"collection": "tasks"}, "item": {"title": "title + note"}}]},
    {"name": "other", "title": "Other", "blocks": [
      {"type": "table", "title": "Elsewhere", "source": {"from": "deck.records_list", "input": {"collection": "missing"}},
       "columns": [{"label": "Title", "bind": "title"}]}]}],
  "menu": ["board", "other"]}`)

// TestABrokenBlockSaysWhatToDoAndHealthListsIt: a block whose source fails says in the owner's words what broke and
// what to do by its failure's type, the raw error apart; Health lists its screen until it draws again. spec: SCR-020
func TestABrokenBlockSaysWhatToDoAndHealthListsIt(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("work", brokenManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a"}`}, nil)

	tasks := e.Read("work", "board", map[string]any{"lang": "ru"}).Block("Tasks").Data
	if tasks.String("state") != "error" || tasks.String("hint") != words.In("ru")["The screen has a mistake: ask Deki to fix it"] || tasks.String("hint") == "" ||
		!strings.Contains(tasks.String("error"), "note") {
		t.Fatalf("an expression that fails is the screen's mistake in plain words, its error apart: %s / %s", tasks.String("hint"), tasks.String("error"))
	}
	other := e.Read("work", "other", nil).Block("Elsewhere").Data
	if other.String("state") != "error" || other.String("hint") != "The screen asks for its data in a wrong way: ask Deki to fix the screen" ||
		!strings.Contains(other.String("error"), `unknown collection "missing"`) {
		t.Fatalf("a read deck refused says what to do by its type, the raw error apart: %s / %s", other.String("hint"), other.String("error"))
	}

	broken := func() map[string]string {
		var fails []struct{ Check, Text, Hint, Error string }
		e.Must("deck.feed_list", map[string]any{"kind": "failure"}, &fails)
		out := map[string]string{}
		for _, f := range fails {
			if strings.HasPrefix(f.Check, "screen:") {
				out[f.Check] = f.Text + " | " + f.Hint + " | " + f.Error
			}
		}
		return out
	}
	e.Until("Health to list both screens", func() bool { return len(broken()) == 2 })
	if got := broken()["screen:work.board"]; !strings.HasPrefix(got, "A block of the screen Board is broken | ") ||
		!strings.Contains(got, `"Tasks"`) {
		t.Fatalf("Health names the broken screen by its title and keeps the block's error under details: %q", got)
	}

	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a", "note": "!"}`}, nil)
	if d := e.Read("work", "board", nil).Block("Tasks").Data; d.String("state") != "ready" {
		t.Fatalf("the block draws once its data is whole: %s", d.String("error"))
	}
	got := broken()
	if _, ok := got["screen:work.board"]; ok || len(got) != 1 {
		t.Fatalf("a screen that draws again leaves Health, the other stays: %v", got)
	}
}
