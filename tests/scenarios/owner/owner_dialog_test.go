package owner

import (
	"encoding/json"
	"testing"

	"deck2/tests/harness"
)

// noButtonManifest has a dialog the owner opens by a list's button, which goes to the screen with the dialog and
// what it shows in the address, and a dialog with its own button beside it.
var noButtonManifest = harness.Manifest(`{"title": "Notes", "icon": "list",
  "collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title", "schema": {"type": "object", "required": ["title"],
    "properties": {"title": {"type": "string"}}}}],
  "screens": [
    {"name": "main", "title": "Notes", "params": {"pick": "string"}, "blocks": [
      {"type": "list", "title": "Notes", "source": {"collection": "notes"}, "item": {"title": "title"},
        "actions": [{"label": "Open", "screen": "main", "params": {"dialog": "note", "pick": "=title"}}]},
      {"type": "dialog", "name": "note", "title": "A note", "button": false, "blocks": [
        {"type": "list", "title": "Picked", "source": {"collection": "notes", "where": "title == param.pick"}, "item": {"title": "title"}}]},
      {"type": "dialog", "name": "all", "title": "All notes", "button": true, "blocks": [
        {"type": "list", "title": "Every note", "source": {"collection": "notes"}, "item": {"title": "title"}}]}]}],
  "menu": ["main"]
}`)

// TestADialogMayHaveNoButton (SCR-044, SCR-001): a dialog with button false says so to the client, which draws no
// button for it, and no when hides one; its address opens it, reading its own blocks with the params it was given.
func TestADialogMayHaveNoButton(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", noButtonManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "a"}, map[string]any{"title": "b"})}, nil)

	v := e.Read("notes", "main", nil)
	dialogs := map[string]*harness.Block{}
	for _, d := range v.Kind("dialog") {
		dialogs[d.Title] = d
	}
	note, all := dialogs["A note"], dialogs["All notes"]
	if note == nil || all == nil {
		t.Fatalf("both dialogs are on the screen: %v", dialogs)
	}
	if b, ok := note.Fields["button"]; !ok || b != false {
		t.Fatalf("a dialog without a button carries button false: %v", note.Fields)
	}
	if _, ok := all.Fields["button"]; ok {
		t.Fatalf("a dialog with its button says nothing of it: %v", all.Fields)
	}
	if _, ok := note.Fields["when"]; ok {
		t.Fatalf("no when hides the dialog: %v", note.Fields)
	}
	if p := v.Block("Picked"); p.Data != nil {
		t.Fatalf("a closed dialog's blocks get no data: %s", p.Data)
	}

	params, _ := json.Marshal(map[string]string{"pick": "b"})
	opened := e.Read("notes", "main", map[string]any{"dialog": "note", "params": string(params)})
	if items := opened.Block("Picked").Items(); len(items) != 1 || items[0].Title != "b" {
		t.Fatalf("the dialog opened by its address reads its blocks with its params: %+v", items)
	}
}
