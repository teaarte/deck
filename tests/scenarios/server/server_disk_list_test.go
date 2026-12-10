package server

import (
	"testing"

	deckhome "deck2/internal/home"
	"deck2/tests/harness"
)

type diskRow struct {
	Part    string `json:"part"`
	Title   string `json:"title"`
	Size    int64  `json:"size"`
	Project string `json:"project"`
	Files   int64  `json:"files"`
	Folder  int64  `json:"folder"`
	Caches  int64  `json:"caches"`
}

// TestTheSpaceOfDeckAndEachModuleReads: deck.disk_list reads the base, the free space and each module's folder as the
// tick's walk measured it; a file written after the walk waits for the next one.
func TestTheSpaceOfDeckAndEachModuleReads(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	id := e.Project("notes", harness.PlainManifest)
	h := deckhome.Layout(e.App.Cfg.Home)
	now := e.Clock.Now()
	put(t, h.Project(id), now, "data/out/a.bin")
	e.Tick()

	var rows []diskRow
	e.Must("deck.disk_list", map[string]any{}, &rows)
	parts := map[string]diskRow{}
	for _, r := range rows {
		parts[r.Part+"/"+r.Project] = r
	}
	if parts["base/"].Size <= 0 || parts["free/"].Size <= 0 || rows[len(rows)-1].Part != "module" {
		t.Fatalf("the base and the free space read, the modules after deck's parts: %+v", rows)
	}
	for _, p := range []string{"snapshots/", "files/", "modules/", "runs/"} {
		if _, ok := parts[p]; !ok {
			t.Fatalf("deck's part %s reads: %+v", p, rows)
		}
	}
	notes := parts["module/notes"]
	if notes.Folder < 1<<20 || notes.Size < notes.Folder || notes.Title == "" {
		t.Fatalf("a module whose data folder holds a file of 1 MB reads at least that: %+v", notes)
	}

	put(t, h.Project(id), now, "data/out/b.bin")
	var one []diskRow
	e.Must("deck.disk_list", map[string]any{"project": "notes"}, &one)
	if len(one) != 1 || one[0].Part != "module" || one[0].Folder != notes.Folder {
		t.Fatalf("a module's own read is its row as of the last walk, no second walk: %+v", one)
	}
}
