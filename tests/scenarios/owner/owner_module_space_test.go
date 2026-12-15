package owner

import (
	"cmp"
	"encoding/json"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestAModulesRoomCountsItsRecordsAndDocuments: a module of records and a manifest takes room in the base, which its
// row of the disk and its Files' card count by part, one word a part. spec: SCR-025, OPS-018, DSCR-021
func TestAModulesRoomCountsItsRecordsAndDocuments(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.FilesManifest())
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "items", "records": `{"name": "a book"}`}, nil)

	type row struct{ Size, Records, Documents, Files, Folder, Caches int64 }
	for _, p := range []string{"notes", "master"} {
		var rows []row
		e.Must("deck.disk_list", map[string]any{"project": p}, &rows)
		if len(rows) != 1 || rows[0].Documents == 0 || rows[0].Size != rows[0].Records+rows[0].Documents+rows[0].Files+rows[0].Folder {
			t.Fatalf("%s's room counts its documents, and its size is the sum of its parts: %+v", p, rows)
		}
	}
	var rows []row
	e.Must("deck.disk_list", map[string]any{"project": "notes"}, &rows)
	if rows[0].Records == 0 {
		t.Fatalf("the module's room counts its records: %+v", rows)
	}

	for _, lang := range []string{"en", "ru"} {
		tr := func(s string) string { return cmp.Or(words.In(lang)[s], s) }
		c := struct{ lang, records, documents, files string }{lang, tr("Records"), tr("Documents"), tr("Files")}
		space := tabOf(t, e.Read("notes", "settings", map[string]any{"lang": c.lang, "tab": "Files"}), "Files").Blocks[0]
		var card struct {
			Fields []struct {
				Label string
				Value any
			}
		}
		if err := json.Unmarshal(space.Data["value"], &card); err != nil {
			t.Fatalf("the card reads: %v %s", err, space.Data["value"])
		}
		got := map[string]any{}
		for _, f := range card.Fields {
			if _, twice := got[f.Label]; twice {
				t.Fatalf("one word a part, %q twice: %+v", f.Label, card.Fields)
			}
			got[f.Label] = f.Value
		}
		if got[c.records] != float64(rows[0].Records) || got[c.documents] != float64(rows[0].Documents) {
			t.Fatalf("%s: the card shows the records and documents by part: %v, want %+v", c.lang, got, rows[0])
		}
		if _, ok := got[c.files]; ok {
			t.Fatalf("%s: no part of the card is called as the tab of the files below it: %v", c.lang, got)
		}
	}
}
