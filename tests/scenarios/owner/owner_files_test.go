package owner

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

func TestUploadedAndRecordFilesReachTheScriptReadOnly(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("docs", harness.FilesManifest())
	e.SaveScript("docs", "scripts/seed.py", harness.SeedScript)
	e.SaveScript("docs", "scripts/read.py", harness.ReadScript)
	seed := e.WaitState(e.Start("docs", "seed", nil), "done", "error")
	var s struct{ Record int64 }
	if json.Unmarshal(seed.Result, &s) != nil || s.Record == 0 {
		t.Fatalf("seed: %+v", seed)
	}
	doc := e.Upload("docs", "note.txt", "text/plain", "uploaded text")
	var photos []struct{ ID int64 }
	e.Must("deck.files_list", map[string]any{"record": s.Record}, &photos)
	if len(photos) != 1 {
		t.Fatalf("the seed record has its photo: %+v", photos)
	}

	p := e.WaitState(e.Start("docs", "read", map[string]any{"doc": fmt.Sprint(doc), "photo": fmt.Sprint(photos[0].ID), "rec": s.Record}), "done", "error")
	var out struct{ Checks map[string]bool }
	_ = json.Unmarshal(p.Result, &out)
	for _, c := range []string{"doc_read", "doc_not_writable", "record_file_read", "record_file_not_writable", "input_folder_not_writable"} {
		if !out.Checks[c] {
			t.Fatalf("the script reads the files of its input and cannot change them: %s failed in %+v", c, p)
		}
	}
	var files []struct {
		ID   int64
		Name string
	}
	e.Must("deck.files_list", map[string]any{"record": s.Record}, &files)
	if len(files) != 2 || files[1].ID != doc {
		t.Fatalf("the uploaded file the result names now belongs to the record: %+v", files)
	}

	other := e.Project("other", harness.FilesManifest())
	_ = other
	code, body := e.Call("docs.read", map[string]any{"doc": fmt.Sprint(e.Upload("other", "x.txt", "text/plain", "x")), "rec": s.Record})
	if code == 200 || !strings.Contains(string(body), "no file") {
		t.Fatalf("a file of another project is not an input: %d %s", code, body)
	}
}

func TestUploadsNeedTheProjectAndGoWhenNoCommandTookThem(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("docs", harness.FilesManifest())
	e.SaveScript("docs", "scripts/read.py", "import sys; print('{}')")
	_, narrow := e.Token("narrow", "docs.read")
	_, wide := e.Token("wide", "docs.*")
	form := func(tok string) int {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		w, _ := mw.CreateFormFile("file", "a.txt")
		_, _ = io.WriteString(w, "a")
		_ = mw.Close()
		req, _ := http.NewRequest("POST", e.URL+"/api/files?project=docs", &buf)
		harness.Bearer(tok)(req)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := form(narrow); code != 403 {
		t.Fatalf("a token that may not call every command of a project does not upload for it: %d", code)
	}
	if code := form(wide); code != 200 {
		t.Fatalf("a token for the whole project uploads: %d", code)
	}
	kept := e.Upload("docs", "kept.txt", "text/plain", "k")
	e.WaitState(e.Start("docs", "read", map[string]any{"doc": fmt.Sprint(kept)}), "done", "error")
	e.App.Tick(context.Background(), e.Clock.Add(25*time.Hour))
	var uploads, all int
	var listed []struct {
		OwnerKind string `json:"owner_kind"`
	}
	e.Must("deck.files_list", nil, &listed)
	for _, f := range listed {
		if f.OwnerKind == "upload" {
			uploads++
		}
	}
	// Every file, also those in the trash and mid-move that no list shows.
	e.SQLRow(`SELECT count(*) FROM file`).Scan(&all)
	if uploads != 0 || all != 1 {
		t.Fatalf("an upload no command took is gone after a day, the one a process took stays: %d uploads, %d files", uploads, all)
	}
}

func TestResultFilesACrashLeftMidMoveAreNeverShownAndGoAfterADay(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("keep", harness.ScriptManifest("take", "", ""))
	e.SaveScript("keep", "scripts/main.py", `import json, os
open(os.path.join(os.environ["DECK_RESULTS"], "a.txt"), "w").write("a")
print(json.dumps({"files": [{"path": "a.txt"}]}))
`)
	id := e.Start("keep", "take", nil)
	e.WaitState(id, "done", "error")
	var kept []struct{ ID int64 }
	e.Must("deck.files_list", map[string]any{"process": id}, &kept)
	if len(kept) != 1 {
		t.Fatalf("a result file is kept: %+v", kept)
	}
	var left int64
	// A file a crash left mid-move into a process.
	e.SQLRow(`INSERT INTO file (project_id, owner_kind, owner_id, name, created_at)
		SELECT project_id, 'keeping', id, 'b.txt', ? FROM process WHERE id = ? RETURNING id`, e.Clock.Now().UTC().Format(time.RFC3339Nano), id).Scan(&left)
	path := filepath.Join(deckhome.Layout(e.App.Cfg.Home).State(), "files", fmt.Sprint(left))
	_ = os.WriteFile(path, []byte("b"), 0o600)
	var shown []struct{ ID int64 }
	e.Must("deck.files_list", map[string]any{"process": id}, &shown)
	if len(shown) != 1 || shown[0].ID != kept[0].ID {
		t.Fatalf("a file still moving belongs to no one: %+v", shown)
	}
	e.App.Tick(context.Background(), e.Clock.Add(25*time.Hour))
	e.Drained()
	var n int
	// The row of a file mid-move, which no list shows.
	e.SQLRow(`SELECT count(*) FROM file WHERE id = ?`, left).Scan(&n)
	if _, err := os.Stat(path); n != 0 || err == nil {
		t.Fatalf("the daily sweep drops what a crash left mid-move: row %d, file %v", n, err)
	}
}

func TestAResultWithAMissingFileHandsOverNoInputFileEither(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("docs", harness.FilesManifest())
	e.SaveScript("docs", "scripts/seed.py", harness.SeedScript)
	e.SaveScript("docs", "scripts/read.py", `import json, os, sys
inp = json.load(sys.stdin)
given = int(os.path.basename(inp["doc"]).split("-")[0])
print(json.dumps({"files": [{"file": given, "record": inp["rec"]}, {"path": "missing.txt", "record": inp["rec"]}]}))
`)
	seed := e.WaitState(e.Start("docs", "seed", nil), "done", "error")
	var s struct{ Record int64 }
	_ = json.Unmarshal(seed.Result, &s)
	doc := e.Upload("docs", "note.txt", "text/plain", "uploaded text")
	id := e.Start("docs", "read", map[string]any{"doc": fmt.Sprint(doc), "rec": s.Record})
	if p := e.WaitState(id, "done", "error"); p.State != "error" || !strings.Contains(p.Error, "missing.txt") {
		t.Fatalf("a result naming a file that is not there fails: %+v", p)
	}
	var onRecord []struct{ ID int64 }
	e.Must("deck.files_list", map[string]any{"record": s.Record}, &onRecord)
	if slices.ContainsFunc(onRecord, func(f struct{ ID int64 }) bool { return f.ID == doc }) {
		t.Fatalf("the input file stays with the process when the result fails: %+v", onRecord)
	}
}

// TestAFileDownloadsAsAnAttachmentForWhoMaySeeItsProject: a file of the journal downloads as an attachment
// that never renders as a page of deck; a token that may not call every command of its project gets nothing.
func TestAFileDownloadsAsAnAttachmentForWhoMaySeeItsProject(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("docs", harness.FilesManifest())
	e.Project("other", harness.FilesManifest())
	id := e.Upload("docs", "отчёт <1>.html", "text/html", "<script>alert(1)</script>")
	_, narrow := e.Token("narrow", "docs.read")
	_, wide := e.Token("wide", "docs.*")
	_, stranger := e.Token("stranger", "other.*")
	get := func(sign func(*http.Request), path string) (*http.Response, string) {
		req, _ := http.NewRequest("GET", e.URL+path, nil)
		sign(req)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	resp, body := get(e.Sign, fmt.Sprintf("/api/files/%d", id))
	_, params, _ := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if resp.StatusCode != 200 || body != "<script>alert(1)</script>" || params["filename"] != "отчёт <1>.html" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || resp.Header.Get("X-Content-Type-Options") != "nosniff" ||
		resp.Header.Get("Content-Security-Policy") != "sandbox" || resp.Header.Get("Content-Type") != "text/html" {
		t.Fatalf("the owner downloads the file as an attachment in a sandbox: %d %q %v", resp.StatusCode, body, resp.Header)
	}
	if resp, _ := get(harness.Bearer(wide), fmt.Sprintf("/api/files/%d", id)); resp.StatusCode != 200 {
		t.Fatalf("a token for the whole project downloads its file: %d", resp.StatusCode)
	}
	for _, c := range []struct {
		sign func(*http.Request)
		path string
		code int
	}{{harness.Bearer(narrow), fmt.Sprintf("/api/files/%d", id), 403}, {harness.Bearer(stranger), fmt.Sprintf("/api/files/%d", id), 403},
		{e.Sign, "/api/files/999", 404}, {e.Sign, "/api/files/x", 400}, {harness.Bearer("deck_nope"), fmt.Sprintf("/api/files/%d", id), 401}} {
		if resp, body := get(c.sign, c.path); resp.StatusCode != c.code || strings.Contains(body, "alert") {
			t.Fatalf("%s with a token of other rights: want %d, got %d %q", c.path, c.code, resp.StatusCode, body)
		}
	}
	files := harness.BlockData[[]map[string]any](t, e.ScreenBlock("", "files", "All files", nil)["files"])
	acts, _ := files[0]["actions"].([]any)
	if len(files) != 1 || files[0]["url"] != fmt.Sprintf("/api/files/%d", id) || len(acts) != 1 {
		t.Fatalf("a file of the files of deck opens from its address and has its delete: %+v", files)
	}
	del := acts[0].(map[string]any)
	var gone map[string]any
	e.Must(del["command"].(string), del["params"].(map[string]any), &gone)
	if left := harness.BlockData[[]map[string]any](t, e.ScreenBlock("", "files", "All files", nil)["files"]); len(left) != 0 {
		t.Fatalf("a deleted file leaves the list: %+v", left)
	}
	e.Must("deck.file_restore", gone, nil)
	if back := harness.BlockData[[]map[string]any](t, e.ScreenBlock("", "files", "All files", nil)["files"]); len(back) != 1 {
		t.Fatalf("file_restore brings the file back: %+v", back)
	}
}

func TestAgentGetsACopyOfItsInputFile(t *testing.T) {
	t.Parallel()
	var same, read bool
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			var in struct{ Doc string }
			_ = json.Unmarshal([]byte(m[1]), &in)
			a, errA := os.Stat(in.Doc)
			b, errB := os.Stat(filepath.Join(c.Req.Cwd, "..", "..", "..", "files", filepath.Base(in.Doc)[:strings.Index(filepath.Base(in.Doc), "-")]))
			same = errA == nil && errB == nil && os.SameFile(a, b)
			body, _ := os.ReadFile(in.Doc)
			read = string(body) == "hello"
		}
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))

	e.Project("docs", harness.Manifest(`{"commands": [{"name": "look", "title": "Look", "description": "Looks at a file.",
	  "input": {"type": "object", "properties": {"doc": {"type": "string", "format": "file"}}}, "result": {"type": "object"},
	  "executor": {"type": "agent", "prompt": "Look."}}]}`))
	doc := e.Upload("docs", "a.txt", "text/plain", "hello")
	e.WaitState(e.Start("docs", "look", map[string]any{"doc": fmt.Sprint(doc)}), "done")
	if !read || same {
		t.Fatalf("an agent reads its input file from a copy, never the stored file itself: read %v, same %v", read, same)
	}
}

// TestTheMasterReadsTheDataFolderOfAProject: a file or a folder of the data folder of a project is read by a command,
// as data, and nothing outside the folder is reached.
func TestTheMasterReadsTheDataFolderOfAProject(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	p := e.Project("notes", harness.PlainManifest)
	data := deckhome.Layout(e.App.Cfg.Home).Data(p)
	_ = os.MkdirAll(filepath.Join(data, "cache"), 0o700)
	_ = os.WriteFile(filepath.Join(data, "state.json"), []byte(`{"last": 7}`), 0o600)
	_ = os.WriteFile(filepath.Join(filepath.Dir(data), "secret.txt"), []byte("outside"), 0o600)
	var dir struct {
		Entries []struct {
			Name string
			Dir  bool
		}
	}
	e.Must("deck.data_read", map[string]any{"project": "notes"}, &dir)
	if len(dir.Entries) != 2 || dir.Entries[0].Name != "cache" || !dir.Entries[0].Dir || dir.Entries[1].Name != "state.json" {
		t.Fatalf("the data folder lists its entries: %+v", dir)
	}
	var file struct{ Text string }
	e.Must("deck.data_read", map[string]any{"project": "notes", "path": "state.json"}, &file)
	if !strings.Contains(file.Text, `{"last": 7}`) {
		t.Fatalf("a file of the data folder is read as text: %+v", file)
	}
	_ = os.WriteFile(filepath.Join(data, "long.txt"), []byte("a"+strings.Repeat("ж", 40000)), 0o600)
	e.Must("deck.data_read", map[string]any{"project": "notes", "path": "long.txt"}, &file)
	if !strings.Contains(file.Text, "жжж") {
		t.Fatalf("a long text cut in the middle of a letter is still text: %d", len(file.Text))
	}
	if code, out := e.Call("deck.data_read", map[string]any{"project": "notes", "path": "../secret.txt"}); code == 200 && strings.Contains(string(out), "outside") {
		t.Fatalf("nothing outside the data folder is read: %d %s", code, out)
	}
}

// TestAFolderOfTheDataFolderShowsItsSteps: the file manager shows the steps of a folder of a data folder from its
// root, each opening its folder, the last being where it is.
func TestAFolderOfTheDataFolderShowsItsSteps(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	p := e.Project("notes", harness.PlainManifest)
	_ = os.MkdirAll(filepath.Join(deckhome.Layout(e.App.Cfg.Home).Data(p), "cache", "pages"), 0o700)
	var crumbs []struct {
		Label  string
		Action map[string]any
	}
	for _, d := range e.Screen("", "files", map[string]any{"params": `{"path": "notes/data/cache/pages"}`, "lang": "ru"}) {
		if raw, ok := d["crumbs"]; ok {
			_ = json.Unmarshal(raw, &crumbs)
		}
	}
	var labels []string
	for _, c := range crumbs {
		labels = append(labels, c.Label)
	}
	if strings.Join(labels, "/") != "Модули/notes/Папка данных/cache/pages" || crumbs[4].Action != nil {
		t.Fatalf("the steps of the folder from the root of the files, named by the read: %+v", crumbs)
	}
	for i, want := range []string{"", "notes", "notes/data", "notes/data/cache"} {
		params, _ := crumbs[i].Action["params"].(map[string]any)
		if crumbs[i].Action["screen"] != "files" || params["path"] != want {
			t.Fatalf("a step opens its folder: %+v", crumbs[i].Action)
		}
	}
}

// TestAModuleHasACoverForEachTheme: a cover is for a theme and scheme or every theme, kept with a light copy and main
// color; the menu gives the theme's, else the other scheme's, else every theme's, else any; remove takes one theme's.
func TestAModuleHasACoverForEachTheme(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.PlainManifest)
	type card struct {
		Project, Cover string
		CoverDark      string `json:"cover_dark"`
		CoverColor     string `json:"cover_color"`
	}
	menu := func() card {
		var m struct{ Projects []card }
		e.Must("deck.menu_get", nil, &m)
		for _, p := range m.Projects {
			if p.Project == "notes" {
				return p
			}
		}
		return card{}
	}
	picture := func(c color.RGBA) string {
		img := image.NewRGBA(image.Rect(0, 0, 1600, 900))
		draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
		var b bytes.Buffer
		_ = png.Encode(&b, img)
		return b.String()
	}
	set := func(name string, c color.RGBA, in map[string]any) int64 {
		id := e.Upload("notes", name, "image/png", picture(c))
		in["project"], in["file"] = "notes", fmt.Sprint(id)
		e.Must("deck.project_cover_set", in, nil)
		return id
	}
	red := set("red.png", color.RGBA{220, 30, 30, 255}, map[string]any{})
	got := menu()
	if got.Cover == "" || got.Cover == fmt.Sprintf("/api/files/%d", red) || got.CoverDark != got.Cover || !strings.HasPrefix(got.CoverColor, "#d") {
		t.Fatalf("a cover for every theme shows its light copy in both schemes, with its main color: %+v", got)
	}
	var width int
	req, _ := http.NewRequest("GET", e.URL+got.Cover, nil)
	e.Sign(req)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	kind := resp.Header.Get("Content-Type")
	if cfg, err := jpeg.DecodeConfig(resp.Body); err == nil {
		width = cfg.Width
	}
	resp.Body.Close()
	if kind != "image/jpeg" || width != 720 || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("the light copy is a JPEG of twice a card the browser keeps: %q %d %q", kind, width, resp.Header.Get("Cache-Control"))
	}

	cur := themeLook{}
	e.Must("deck.theme_get", map[string]any{}, &cur)
	set("blue.png", color.RGBA{30, 30, 220, 255}, map[string]any{"theme": cur.Name, "scheme": "dark"})
	got = menu()
	if got.CoverDark != got.Cover || !strings.HasPrefix(got.CoverColor, "#1") {
		t.Fatalf("the cover of the theme in use goes first, in its scheme and in the other: %+v", got)
	}
	e.Example("pixel")
	e.Must("deck.theme_use", map[string]any{"name": "pixel"}, nil)
	if got = menu(); !strings.HasPrefix(got.CoverColor, "#d") {
		t.Fatalf("another theme shows the cover for every theme: %+v", got)
	}
	e.Refused("deck.project_cover_set", map[string]any{"project": "notes", "file": fmt.Sprint(red), "theme": "nowhere"}, 404, "theme")
	text := e.Upload("notes", "a.txt", "text/plain", "hello")
	e.Refused("deck.project_cover_set", map[string]any{"project": "notes", "file": fmt.Sprint(text)}, 422, "picture")
	e.Refused("deck.project_cover_set", map[string]any{"project": "notes"}, 422, "remove")

	var rows []struct {
		Theme, Scheme string
		Shown         bool
	}
	e.Must("deck.project_covers_list", map[string]any{"project": "notes"}, &rows)
	if len(rows) != 2 || rows[0].Theme != "" || !rows[0].Shown || rows[1].Theme != cur.Name || rows[1].Shown {
		t.Fatalf("the covers of a module by theme, and which the card shows: %+v", rows)
	}
	e.Must("deck.project_cover_set", map[string]any{"project": "notes", "remove": true}, nil)
	if got = menu(); !strings.HasPrefix(got.CoverColor, "#1") {
		t.Fatalf("remove takes off the covers for every theme alone; the card shows any other: %+v", got)
	}
	var files int
	var listed []struct {
		OwnerKind string `json:"owner_kind"`
	}
	e.Must("deck.files_list", map[string]any{"project": "notes"}, &listed)
	for _, f := range listed {
		if f.OwnerKind == "picture" {
			files++
		}
	}
	if files != 2 {
		t.Fatalf("a picture taken off takes its files with it: %d", files)
	}
}

// TestAReplacedCoverStaysTheCoverOfItsTheme: a cover for every theme that a new one replaces becomes the cover of the
// theme in use when it was set; one that has no place left, or a theme's own replaced, waits in the trash.
func TestAReplacedCoverStaysTheCoverOfItsTheme(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.PlainManifest)
	picture := func(c color.RGBA) string {
		img := image.NewRGBA(image.Rect(0, 0, 64, 36))
		draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
		var b bytes.Buffer
		_ = png.Encode(&b, img)
		return b.String()
	}
	type row struct {
		Theme string
		File  int64
	}
	shown := func() []row {
		var rows []row
		e.Must("deck.project_covers_list", map[string]any{"project": "notes"}, &rows)
		return rows
	}
	// set gives the light copy a card shows and the picture itself.
	set := func(name string, c color.RGBA, in map[string]any) (int64, int64) {
		var out struct{ Cover int64 }
		in["project"], in["file"] = "notes", fmt.Sprint(e.Upload("notes", name, "image/png", picture(c)))
		e.Must("deck.project_cover_set", in, &out)
		for _, r := range shown() {
			if r.Theme == fmt.Sprint(cmp.Or(in["theme"], any(""))) {
				return r.File, out.Cover
			}
		}
		return 0, out.Cover
	}
	covers := func() string {
		var out []string
		for _, r := range shown() {
			out = append(out, fmt.Sprintf("%s=%d", r.Theme, r.File))
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	trashed := func() []int64 {
		var ids []int64
		// The files in the trash, which no list shows.
		rows := e.SQLRows(`SELECT id FROM file WHERE owner_kind = 'trash' ORDER BY id`)
		defer rows.Close()
		for rows.Next() {
			var id int64
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		return ids
	}
	first := themeLook{}
	e.Must("deck.theme_get", map[string]any{}, &first)
	red, _ := set("red.png", color.RGBA{220, 30, 30, 255}, map[string]any{})
	e.Example("pixel")
	e.Must("deck.theme_use", map[string]any{"name": "pixel"}, nil)
	green, greenFile := set("green.png", color.RGBA{30, 220, 30, 255}, map[string]any{})
	if got, want := covers(), fmt.Sprintf("=%d %s=%d", green, first.Name, red); got != want {
		t.Fatalf("the cover replaced stays the cover of the theme it was set in: %s, want %s", got, want)
	}
	blue, blueFile := set("blue.png", color.RGBA{30, 30, 220, 255}, map[string]any{})
	if got, want := covers(), fmt.Sprintf("=%d %s=%d pixel=%d", blue, first.Name, red, green); got != want {
		t.Fatalf("each replaced cover keeps to its theme: %s, want %s", got, want)
	}
	gray, _ := set("gray.png", color.RGBA{90, 90, 90, 255}, map[string]any{})
	if got, want := covers(), fmt.Sprintf("=%d %s=%d pixel=%d", gray, first.Name, red, green); got != want || !slices.Equal(trashed(), []int64{blueFile}) {
		t.Fatalf("a replaced cover whose theme has its own waits in the trash: %s, want %s; trash %v", got, want, trashed())
	}
	set("white.png", color.RGBA{250, 250, 250, 255}, map[string]any{"theme": "pixel"})
	if !slices.Equal(trashed(), []int64{min(blueFile, greenFile), max(blueFile, greenFile)}) {
		t.Fatalf("a theme's own cover replaced waits in the trash too: %v", trashed())
	}
	e.Must("deck.file_restore", map[string]any{"file": greenFile, "owner_kind": "upload"}, nil)

	e.Project("old", harness.PlainManifest)
	old := e.Upload("old", "old.png", "image/png", picture(color.RGBA{10, 10, 10, 255}))
	// A cover a deck before covers by theme kept.
	e.SQL(`INSERT INTO picture (project_id, slot, scheme, file_id) SELECT id, 'cover', 'light', ? FROM project WHERE name = 'old'`, old)
	var out struct{ Cover int64 }
	e.Must("deck.project_cover_set", map[string]any{"project": "old", "file": fmt.Sprint(e.Upload("old", "new.png", "image/png", picture(color.RGBA{200, 200, 10, 255})))}, &out)
	var oldCovers []row
	e.Must("deck.project_covers_list", map[string]any{"project": "old"}, &oldCovers)
	if !slices.Contains(oldCovers, row{"pixel", old}) {
		t.Fatalf("a cover kept before deck knew its theme goes to the theme in use: %+v", oldCovers)
	}
}

// TestAPictureWithoutALightCopyGetsOne: a cover deck kept before light copies gets one in the sweep, transparent
// parts on white.
func TestAPictureWithoutALightCopyGetsOne(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.PlainManifest)
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	id := e.Upload("notes", "old.png", "image/png", b.String())
	// A cover a deck before light copies kept.
	e.SQL(`INSERT INTO picture (project_id, slot, scheme, file_id) SELECT id, 'cover', 'light', ? FROM project WHERE name = 'notes'`, id)
	e.App.Tick(context.Background(), time.Now())
	var covers []struct{ File int64 }
	e.Must("deck.project_covers_list", map[string]any{"project": "notes"}, &covers)
	var m struct {
		Projects []struct {
			Project    string
			CoverColor string `json:"cover_color"`
		}
	}
	e.Must("deck.menu_get", nil, &m)
	c := ""
	for _, p := range m.Projects {
		if p.Project == "notes" {
			c = p.CoverColor
		}
	}
	if len(covers) != 1 || covers[0].File == id || covers[0].File == 0 || c != "#ffffff" {
		t.Fatalf("the sweep makes the light copy and the color: %+v %q", covers, c)
	}
}

// TestTheMasterIsAskedForCoversInTheChat: the button of a module's settings that draws its cover asks the master in
// the chat in the owner's words, with the module in the screen of the message; how to draw is the master's skill.
func TestTheMasterIsAskedForCoversInTheChat(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Project("notes", harness.PlainManifest)
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	for _, at := range []struct{ project, screen, label string }{{"notes", "settings", "Нарисовать обложку для этой темы"}} {
		extra := map[string]any{"lang": "ru", "dialog": "cover", "params": `{"name": "notes"}`}
		a := e.Button(at.project, at.screen, extra, "deck.chat_send", map[string]any{"text": "Нарисуй обложку этого модуля для темы, что сейчас надета."})
		if a["label"] != at.label || a["chat"] != true {
			t.Fatalf("the button of %q draws a cover through the chat: %+v", at.project, a)
		}
		code, raw := e.Press(a)
		var sent struct{ Topic int64 }
		if code != 200 || json.Unmarshal(raw, &sent) != nil {
			t.Fatalf("the press sends the message: %d %s", code, raw)
		}
		said := e.ChatMessages(sent.Topic)
		if len(said) == 0 || said[0].Text != "Нарисуй обложку этого модуля для темы, что сейчас надета." || !strings.Contains(string(said[0].Screen), `"project":"notes"`) {
			t.Fatalf("the master is asked for the cover of the module: %+v", said)
		}
	}
}

// TestTheFileManagerHoldsEveryModuleInOnePlace: Files opens the folders of the modules, in each its files, documents
// and data folder, by steps of its own; the master is a folder with what it holds, and a search finds a file by name.
func TestTheFileManagerHoldsEveryModuleInOnePlace(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	p := e.Project("inbox", harness.FilesManifest())
	e.Upload("inbox", "invoice-october.pdf", "application/pdf", "%PDF-1.4")
	e.Upload("inbox", "notes.txt", "text/plain", "hello")
	data := e.App.Home.Data(p)
	if err := errors.Join(os.MkdirAll(filepath.Join(data, "cache", "empty"), 0o700), os.WriteFile(filepath.Join(data, "cache", "seen.json"), []byte("{}"), 0o600)); err != nil {
		t.Fatal(err)
	}
	type line struct {
		ID         any
		Title      string
		Meta, Icon string
		Actions    []map[string]any
	}
	type crumb struct{ Label string }
	at := func(path string) ([]line, []crumb, string) {
		b := e.ScreenBlock("", "files", "Modules", map[string]any{"lang": "ru", "params": fmt.Sprintf(`{"path": %q}`, path)})
		var ls []line
		var cs []crumb
		_ = json.Unmarshal(b["files"], &ls)
		_ = json.Unmarshal(b["crumbs"], &cs)
		var state string
		_ = json.Unmarshal(b["state"], &state)
		return ls, cs, state
	}
	root, _, _ := at("")
	i := slices.IndexFunc(root, func(l line) bool { return l.Title == "inbox" })
	m := slices.IndexFunc(root, func(l line) bool { return l.Title == "Деки" || l.Title == "master" })
	if i < 0 || !strings.Contains(root[i].Meta, "файлов: 2") || m < 0 || !strings.Contains(root[m].Meta, "Темы чата") {
		t.Fatalf("the root holds the folders of the modules, the master's says what it holds: %+v", root)
	}
	inside, crumbs, _ := at("inbox")
	names := []string{}
	for _, l := range inside {
		names = append(names, l.Title)
	}
	if !slices.Equal(names, []string{"Файлы", "Документы", "Папка данных"}) || len(crumbs) != 2 || crumbs[1].Label != "inbox" {
		t.Fatalf("a module holds its files, documents and data folder, its step named as the module: %v %+v", names, crumbs)
	}
	files, crumbs, _ := at("inbox/files")
	if len(files) != 2 || len(crumbs) != 3 || crumbs[2].Label != "Файлы" {
		t.Fatalf("its files, the steps by their names: %+v %+v", files, crumbs)
	}
	docs, _, _ := at("inbox/documents")
	d := slices.IndexFunc(docs, func(l line) bool { return l.Title == "manifest.json" })
	if d < 0 || !slices.ContainsFunc(docs[d].Actions, func(a map[string]any) bool { return a["screen"] == "document" && a["project"] == "inbox" }) {
		t.Fatalf("a document opens on its page in the module: %+v", docs)
	}
	folder, crumbs, _ := at("inbox/data/cache")
	if len(folder) != 2 || len(crumbs) != 4 || crumbs[3].Label != "cache" || slices.ContainsFunc(folder, func(l line) bool { return l.Title == ".." }) {
		t.Fatalf("the data folder by its folders, the way up by its steps alone: %+v %+v", folder, crumbs)
	}
	if _, crumbs, state := at("inbox/data/cache/empty"); state != "empty" || len(crumbs) != 5 {
		t.Fatalf("an empty folder keeps its steps back: %s %+v", state, crumbs)
	}
	id, _ := e.FindBlock("", "files", "All files")
	found := e.Screen("", "files", map[string]any{"filter": `{"` + id + `": {"~": "invoice oct"}}`})[id]
	var hits []line
	_ = json.Unmarshal(found["files"], &hits)
	if len(hits) != 1 || hits[0].Title != "invoice-october.pdf" {
		t.Fatalf("the search finds a file by the words of its name: %+v", hits)
	}
	var all []struct{ Name string }
	e.Must("deck.files_list", map[string]any{"search": "INVOICE pdf"}, &all)
	if len(all) != 1 || all[0].Name != "invoice-october.pdf" {
		t.Fatalf("files_list looks for the words through every file: %+v", all)
	}
	if mod := e.ScreenBlock("inbox", "settings", "Files", map[string]any{"params": `{"path": "files"}`}); !strings.Contains(string(mod["files"]), "invoice-october.pdf") {
		t.Fatalf("the files of a module are the same manager inside it: %s", mod["files"])
	}
	var cache struct {
		Entries []struct {
			Name, Path, Kind string
			Dir              bool
		}
		Names map[string]string
	}
	e.Must("deck.files_folder_list", map[string]any{"project": "inbox", "path": "data/cache", "lang": "ru"}, &cache)
	if len(cache.Entries) != 2 || !slices.ContainsFunc(cache.Entries, func(l struct {
		Name, Path, Kind string
		Dir              bool
	}) bool {
		return l.Path == "data/cache/empty" && l.Dir
	}) || cache.Names["data"] != "Папка данных" {
		t.Fatalf("a folder of a module lists its lines with paths inside the module, the steps named in the language: %+v", cache)
	}
}

// TestFilesAndProjectSettingsShowWhatToDo: Files has a tab of the master's documents; a module's settings hide empty
// Secrets, try no command, run nothing now on Health and upload the cover from the module's card.
func TestFilesAndProjectSettingsShowWhatToDo(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))
	var tabs []string
	for _, tab := range e.Read("", "files", nil).Tabs() {
		tabs = append(tabs, tab.Key)
	}
	if fmt.Sprint(tabs) != "[Files Deki's documents Snapshots]" {
		t.Fatalf("Files has three tabs, the master's documents one of them: %v", tabs)
	}
	type doc struct {
		Title   string
		Actions []map[string]any
	}
	docs := harness.BlockData[[]doc](t, e.ScreenBlock("", "files", "Deki's documents", nil)["files"])
	if len(docs) == 0 || !slices.ContainsFunc(docs, func(d doc) bool { return strings.HasPrefix(d.Title, "skills/") }) ||
		slices.ContainsFunc(docs, func(d doc) bool {
			return !slices.ContainsFunc(d.Actions, func(a map[string]any) bool { return a["screen"] == "document" && a["project"] == "master" })
		}) {
		t.Fatalf("the master's documents are its own tab, each opening on its page: %+v", docs)
	}

	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	if id, _ := e.FindBlock("digest", "settings", "Secrets"); id != "" {
		t.Fatal("a module with no secrets shows no Secrets table")
	}
	dialogs := fmt.Sprint(e.DialogsOf("digest", "settings"))
	if strings.Contains(dialogs, "try-command") || !strings.Contains(dialogs, "cover") {
		t.Fatalf("no dialog to try a command, one to upload a cover: %s", dialogs)
	}
	module := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("digest", "settings", "Module", nil)["items"])
	if len(module) != 1 || !slices.ContainsFunc(module[0].Actions, func(a map[string]any) bool {
		return a["label"] == "Covers" && fmt.Sprint(a["params"]) == "map[dialog:cover name:digest]"
	}) {
		t.Fatalf("the covers open from the module's card: %+v", module)
	}
	var ts []struct {
		ID          int64
		LastProcess int64 `json:"last_process"`
	}
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, nil)
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.WaitState(ts[0].LastProcess, "error")
	failed := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("digest", "settings", "Failed runs", nil)["items"])
	if len(failed) != 1 || harness.HasVerb(failed[0].Actions, "run_now") {
		t.Fatalf("a failed run is on Health with no run now: %+v", failed)
	}
	id, _ := e.FindBlock("digest", "settings", "Failed runs")
	tab := id[:strings.LastIndex(id, "-")+1]
	for block, d := range e.Screen("digest", "settings", map[string]any{"tab": "Health"}) {
		if strings.HasPrefix(block, tab) && strings.Contains(fmt.Sprint(d), "run_now") {
			t.Fatalf("the Health tab of a module runs nothing by hand: %s %s", block, d)
		}
	}
	e.Secret("digest", "svc", "value")
	if id, _ := e.FindBlock("digest", "settings", "Secrets"); id == "" {
		t.Fatal("a module with a secret shows its Secrets table")
	}
}

// TestAModulesFilesOpenWithTheSpaceItTakes: a module's Files open with the space the module and its data take, by
// part, as deck.disk_list reads it for the module. spec: SCR-025, OPS-018
func TestAModulesFilesOpenWithTheSpaceItTakes(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	id := e.Project("notes", harness.FilesManifest())
	dir := filepath.Join(deckhome.Layout(e.App.Cfg.Home).Project(id), "data", "out")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), bytes.Repeat([]byte("x"), 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Upload("notes", "note.txt", "text/plain", "uploaded text")
	e.Tick()

	var rows []struct{ Size, Records, Documents, Files, Folder, Caches int64 }
	e.Must("deck.disk_list", map[string]any{"project": "notes"}, &rows)
	if len(rows) != 1 || rows[0].Folder < 1<<20 || rows[0].Files == 0 || rows[0].Documents == 0 {
		t.Fatalf("the module's row reads its folder and stored files: %+v", rows)
	}
	files := tabOf(t, e.Read("notes", "settings", map[string]any{"tab": "Files"}), "Files")
	space := files.Blocks[0]
	if space.Title != "Space on the disk" || space.Kind != "card" {
		t.Fatalf("the space stands on top of the module's Files: %+v", files.Blocks)
	}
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
		got[f.Label] = f.Value
	}
	want := map[string]any{"Size": float64(rows[0].Size), "Attachments": float64(rows[0].Files), "Folder": float64(rows[0].Folder),
		"Documents": float64(rows[0].Documents)}
	if rows[0].Records > 0 {
		want["Records"] = float64(rows[0].Records)
	}
	if rows[0].Caches > 0 {
		want["Caches"] = float64(rows[0].Caches)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("the space is the module's row of disk_list, by part: %v, want %v", got, want)
	}
	if files := files.Blocks[1]; files.Kind != "media" {
		t.Fatalf("the module's files follow the space: %+v", files)
	}
}

// TestTheHintsOfScreensNameDekiAsTheOwnerDoes: deck's screens and a broken block's hint read the owner's name of
// Deki. spec: SCR-038
func TestTheHintsOfScreensNameDekiAsTheOwnerDoes(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("work", brokenManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a"}`}, nil)
	e.Must("deck.mascot_set", map[string]any{"name": "Bat"}, nil)
	for _, lang := range []string{"en", "ru"} {
		deki := cmp.Or(words.In(lang)["Deki"], "Deki")
		in := map[string]any{"lang": lang}
		hint := e.Read("work", "board", in).Block("Tasks").Data.String("hint")
		other := e.Read("work", "other", in).Block("Elsewhere").Data.String("hint")
		desc, _ := e.Read("", "files", in).Block(cmp.Or(words.In(lang)["Modules"], "Modules")).Fields["description"].(string)
		for _, s := range []string{hint, other, desc} {
			if s == "" || strings.Contains(s, deki) || !strings.Contains(s, "Bat") {
				t.Fatalf("%s: a hint and a description name Bat, not %s: %q", lang, deki, s)
			}
		}
	}
}
