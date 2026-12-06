package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	gopng "image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// pagedNotes is webNotes whose main screen has a dialog with a table of the notes two at a time.
var pagedNotes = strings.Replace(harness.WebNotes, `{"name": "main", "title": "Web", "blocks": [`, `{"name": "main", "title": "Web", "blocks": [
      {"type": "dialog", "name": "all", "title": "All notes", "blocks": [
        {"type": "table", "title": "All", "source": {"collection": "notes", "sort": "title", "limit": 2}, "columns": [{"label": "Title", "bind": "title"}]},
        {"type": "table", "title": "Broken", "source": {"collection": "notes"}, "columns": [{"label": "Score", "bind": "score > 0 ? score : nil"}]}]},`, 1)

// TestADialogReadsItsBlocksWhenItOpensAPageAtATime: a closed dialog of any screen sends no data of its blocks, an
// open one does, read alone too; a table shows its limit a page at a time; a save still checks the dialogs.
func TestADialogReadsItsBlocksWhenItOpensAPageAtATime(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("web", pagedNotes)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "a", "score": 1}, map[string]any{"title": "b", "score": 1}, map[string]any{"title": "c", "score": 1},
			map[string]any{"title": "d", "score": 1}, map[string]any{"title": "e", "score": 1})}, nil)

	open := e.Read("web", "main", map[string]any{"dialog": "all"})
	all := open.Block("All")
	if closed := e.Read("web", "main", nil); closed.Block("All").Data != nil || len(closed.Data) == 0 {
		t.Fatalf("a closed dialog sends no data of its blocks, the rest of the screen does: %v", closed.Paths())
	}
	if rows := all.Rows(); len(rows) != 2 || string(all.Data["more"]) != "3" {
		t.Fatalf("an open dialog reads its table, its limit a page: %d rows, %s more", len(rows), all.Data["more"])
	}

	read := e.Read("web", "main", map[string]any{"dialog": "all", "block": open.Dialogs()[0].ID, "pages": string(harness.MustJSON(map[string]int{all.ID: 2}))})
	alone := read.Data
	var rows []harness.ScreenRow
	_ = json.Unmarshal(alone[all.ID]["rows"], &rows)
	if len(alone) != 2 || len(rows) != 4 || string(alone[all.ID]["more"]) != "1" {
		t.Fatalf("a read of the dialog alone gives only its data, its table two pages: %v %d rows", read.Paths(), len(rows))
	}
	if read.Whole || read.Title != "" || len(read.Blocks) != 0 {
		t.Fatalf("a read of one block gives only data: %+v", read)
	}

	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "f"})}, nil)
	var saved struct{ Screens []string }
	e.Must("deck.manifest_save", map[string]any{"project": "web", "manifest": pagedNotes}, &saved)
	if len(saved.Screens) == 0 || !strings.Contains(strings.Join(saved.Screens, "\n"), `table block "Broken"`) {
		t.Fatalf("the check of a saved manifest reads the blocks of its dialogs too: %q", saved.Screens)
	}
}

// TestASpanOfAContainerInsideColumnsIsItsWeight: a container with a span is as wide on screen as before: a span of
// the screen's grid, or inside columns the standard weight of the child.
func TestASpanOfAContainerInsideColumnsIsItsWeight(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("web", strings.Replace(harness.WebNotes, `{"name": "main", "title": "Web", "blocks": [`, `{"name": "main", "title": "Web", "blocks": [
      {"type": "columns", "span": 2, "blocks": [{"type": "document", "document": "a.md"},
        {"type": "tabs", "span": 2, "tabs": [{"title": "One", "blocks": [{"type": "document", "document": "a.md"}]}]}]},`, 1))
	v := e.Read("web", "main", nil)
	var cols, tabs *harness.Block
	if c := v.Kind("columns"); len(c) > 0 && len(c[0].Blocks) > 1 {
		cols, tabs = c[0], c[0].Blocks[1]
	}
	if cols == nil || tabs == nil || cols.Kind != "columns" || cols.Fields["span"] != float64(2) || tabs.Kind != "tabs" || tabs.Fields["weight"] != float64(2) {
		t.Fatalf("the span of columns is the screen's, that of tabs inside them their weight: %+v %+v", cols, tabs)
	}
}

// TestATabNotShownIsReadWhenShown: a screen reads the blocks of the tab shown only, the one its address names or the
// first; a read of the block of another tab gives its blocks, as the client does when the owner shows it.
func TestATabNotShownIsReadWhenShown(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.WebManifest("http://127.0.0.1:1"))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha", "score": 7})}, nil)
	read := func(extra map[string]any) []string {
		return e.Read("notes", "main", extra).Paths()
	}
	views := e.Read("notes", "main", nil).Block("Views")
	first, top := views.Tabs[0].Blocks[0].ID, views.Tabs[1].Blocks[0].ID
	if got := read(nil); !slices.Contains(got, first) || slices.Contains(got, top) {
		t.Fatalf("the first tab is read, the other waits: %v", got)
	}
	if got := read(map[string]any{"tab": "Top"}); slices.Contains(got, first) || !slices.Contains(got, top) {
		t.Fatalf("the tab the address names is read instead: %v", got)
	}
	if got := read(map[string]any{"block": views.Tabs[1].ID}); !slices.Equal(got, []string{top}) {
		t.Fatalf("a read of the block of a tab gives its blocks: %v", got)
	}
	var tabs int
	settings := e.Read("", "settings", nil)
	all := settings.Data
	whole := e.Screen("", "settings", nil)
	for _, tab := range settings.Tabs() {
		for _, b := range tab.Blocks {
			if whole[b.ID] != nil {
				tabs++
			}
		}
	}
	if len(whole)-len(all) < 3 || tabs == 0 {
		t.Fatalf("Settings reads the tab shown, not the other tabs: %d of %d", len(all), len(whole))
	}
}

// TestABlockWithoutALimitShowsAPage: a table or list without a limit shows a page and more by pages, details that
// repeat the cell are left out, a save names such a block on a collection past a page.
func TestABlockWithoutALimitShowsAPage(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	m := strings.Replace(harness.WebNotes, `"columns": [{"label": "Title", "bind": "title"}]`,
		`"columns": [{"label": "Title", "bind": "title", "details": "title"}, {"label": "Note", "bind": "source", "details": "note"}]`, 1)
	e.Project("web", m)
	var recs []map[string]any
	for i := range 60 {
		recs = append(recs, map[string]any{"title": fmt.Sprintf("note %02d", i), "source": "web", "note": "longer"})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(recs...)}, nil)
	data := e.Read("web", "main", nil).Data
	rows := harness.BlockData[[]harness.ScreenRow](t, data["b3"]["rows"])
	if len(rows) != 50 || string(data["b3"]["more"]) != "10" || len(harness.BlockData[[]map[string]any](t, data["b0"]["items"])) != 50 {
		t.Fatalf("a table and a list without a limit show a page and say how many more: %d rows, more %s", len(rows), data["b3"]["more"])
	}
	if d := rows[0].Details; len(d) != 2 || d[0] != nil || d[1] != "longer" {
		t.Fatalf("details that say what the cell says are left out: %v", d)
	}
	more := e.Read("web", "main", map[string]any{"pages": `{"b3": 2}`}).Data
	if n := len(harness.BlockData[[]harness.ScreenRow](t, more["b3"]["rows"])); n != 60 {
		t.Fatalf("the next page shows the rest: %d", n)
	}
	var saved struct{ Warnings []string }
	e.Must("deck.manifest_save", map[string]any{"project": "web", "manifest": m}, &saved)
	unpaged := slices.DeleteFunc(saved.Warnings, func(w string) bool { return !strings.Contains(w, "has no limit") })
	if len(unpaged) != 2 || !strings.Contains(unpaged[0], `screen main block "Notes" has no limit and notes holds 60 records`) {
		t.Fatalf("a save names the blocks without a limit on a collection past a page: %v", saved.Warnings)
	}
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), "Chart") {
		t.Fatalf("a custom block keeps every row: %s", raw)
	}
}

// TestAPictureShowsSmallByItsLightCopy: a stored picture gets a light copy with the size and main color of the
// picture, a small one is its own; a picture of a data folder has one made when asked; the copies are no files.
func TestAPictureShowsSmallByItsLightCopy(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	p := e.Project("films", harness.VideosManifest)
	png := func(w, h int) string {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{20, 120, 220, 255}}, image.Point{}, draw.Src)
		for i := range img.Pix {
			img.Pix[i] ^= byte(i * 7)
		}
		var b bytes.Buffer
		_ = gopng.Encode(&b, img)
		return b.String()
	}
	big := e.Upload("films", "big.png", "image/png", png(1600, 900))
	small := e.Upload("films", "small.png", "image/png", png(64, 36))
	if err := errors.Join(os.MkdirAll(e.App.Home.Data(p), 0o700), os.WriteFile(filepath.Join(e.App.Home.Data(p), "wide.png"), []byte(png(1500, 500)), 0o600)); err != nil {
		t.Fatal(err)
	}
	e.App.Files.Thumbs(context.Background())
	var list []struct {
		ID            int64
		Thumb, Color  string
		Width, Height int
	}
	e.Must("deck.files_list", map[string]any{"project": "films"}, &list)
	seen := map[int64]string{}
	for _, f := range list {
		seen[f.ID] = fmt.Sprintf("%s %dx%d %t", f.Thumb, f.Width, f.Height, f.Color != "")
	}
	if len(list) != 2 || seen[small] != fmt.Sprintf("/api/files/%d 64x36 true", small) || !strings.HasSuffix(seen[big], " 1600x900 true") ||
		strings.Contains(seen[big], fmt.Sprintf("/api/files/%d ", big)) {
		t.Fatalf("a picture has its light copy with its size, a small one is its own, and the copies are no files: %v", seen)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "films", "collection": "videos", "records": harness.Jsonl(
		map[string]any{"slug": "a", "file": fmt.Sprint(big)}, map[string]any{"slug": "b", "file": "wide.png"})}, nil)
	var files []struct {
		URL, Thumb    string
		Width, Height int
	}
	_ = json.Unmarshal(e.Screen("films", "watch", nil)["b0"]["files"], &files)
	if len(files) != 2 || files[0].Thumb == "" || files[0].Thumb == files[0].URL || files[1].Thumb != files[1].URL+"?thumb=1" || files[1].Width != 1500 {
		t.Fatalf("a media block gives the light copy and the size of each picture: %+v", files)
	}
	req, _ := http.NewRequest("GET", e.URL+files[1].Thumb, nil)
	e.Sign(req)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if cfg, err := jpeg.DecodeConfig(resp.Body); err != nil || cfg.Width != 720 {
		t.Fatalf("the light copy of a picture of a data folder is a JPEG as wide as a light copy: %+v %v", cfg, err)
	}
}

// TestAChatReadsItsPartsByTheirOwnTopics: a chat block reads the topic picked with its messages, the topics and the
// turn apart; a line of a log reads the turn alone, and only a line of the master's.
func TestAChatReadsItsPartsByTheirOwnTopics(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	chat := e.Read("", "chat", nil).Kind("chat")[0]
	for _, c := range []struct {
		in   map[string]any
		want []string
	}{
		{nil, []string{"", "topics", "turn"}},
		{map[string]any{"topic": "log", "changed": "master"}, []string{"turn"}},
		{map[string]any{"topic": "log", "changed": "notes"}, nil},
		{map[string]any{"topic": "chat"}, []string{"", "topics"}},
		{map[string]any{"topic": "asks"}, []string{"topics", "turn"}},
		{map[string]any{"topic": "assignments"}, []string{"topics"}},
	} {
		v := e.Read("", "chat", c.in)
		if got := v.ReadOf(chat); !slices.Equal(got, c.want) || len(v.Data) != len(got) {
			t.Errorf("%v reads %v of the chat (%v), want %v", c.in, got, v.Paths(), c.want)
		}
	}
}
