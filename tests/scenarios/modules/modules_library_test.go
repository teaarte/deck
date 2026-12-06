package modules

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/egress"
	"deck2/internal/gateway"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

type libraryRow struct {
	Name, Link, Version, SHA256, Author, Refused string
}

// TestTheLibraryIsAnIndex: deck reads the library's index from module_library; an entry without sha256 or a name, or an
// index over the limit, is refused with its reason, and only the owner sets the library. spec: MOD-028
func TestTheLibraryIsAnIndex(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var mu sync.Mutex
	index := ""
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(index))
	}))
	t.Cleanup(srv.Close)
	egress.AsPublic(t, srv.Listener.Addr().String())
	serve := func(s string) {
		mu.Lock()
		index = s
		mu.Unlock()
	}

	e.Refused("deck.library_list", map[string]any{}, 404, "no library of modules is set")

	link := srv.URL + "/index.json"
	e.Refused("deck.setting_set", map[string]any{"name": "module_library", "value": "http://example.com/index.json"}, 422, "https address")
	master := registry.Actor{Kind: registry.Master, Workspace: 1}
	in, _ := json.Marshal(map[string]any{"name": "module_library", "value": link})
	if _, err := e.App.Gateway.Call(t.Context(), gateway.Call{Who: master, Command: "deck.setting_set", Input: in}); err == nil {
		t.Fatal("the master does not set the library")
	}
	_, tok := e.Token("library", "deck.setting_set", "deck.library_list")
	e.As(tok).Refused("deck.setting_set", map[string]any{"name": "module_library", "value": link}, 403, "cannot be called by token")
	e.Refused("deck.library_list", map[string]any{}, 404, "no library of modules is set")

	sum := strings.Repeat("ab", 32)
	serve(`[{"name": "notes", "link": "https://modules.example/notes.zip", "version": "1.2.0", "sha256": "` + sum + `", "author": "someone"},
		{"name": "bare", "link": "https://modules.example/bare.zip", "version": "0.1.0", "author": "someone"},
		{"link": "https://modules.example/nameless.zip", "version": "0.1.0", "sha256": "` + sum + `", "author": "someone"}]`)
	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": link}, nil)
	var rows []libraryRow
	e.Must("deck.library_list", map[string]any{}, &rows)
	want := []libraryRow{{Name: "notes", Link: "https://modules.example/notes.zip", Version: "1.2.0", SHA256: sum, Author: "someone"},
		{Name: "bare", Link: "https://modules.example/bare.zip", Version: "0.1.0", Author: "someone", Refused: "it has no sha256"},
		{Link: "https://modules.example/nameless.zip", Version: "0.1.0", SHA256: sum, Author: "someone", Refused: "it names no module"}}
	if !slices.Equal(rows, want) {
		t.Fatalf("the entries of the index: %+v", rows)
	}
	if _, err := e.App.Gateway.Call(t.Context(), gateway.Call{Who: master, Command: "deck.library_list", Input: json.RawMessage(`{}`)}); err != nil {
		t.Fatalf("the master reads the library: %v", err)
	}

	serve(`[` + strings.Repeat(`{"link": "https://modules.example/a.zip", "version": "1", "sha256": "`+sum+`", "author": "a"},`, 1001) + `{}]`)
	e.Refused("deck.library_list", map[string]any{}, 403, "entries, over 1000")
	serve(`["` + strings.Repeat("x", 1<<20) + `"]`)
	e.Refused("deck.library_list", map[string]any{}, 403, "over 1048576 bytes")
	serve(`{"modules": []}`)
	e.Refused("deck.library_list", map[string]any{}, 403, "not a JSON list")

	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": ""}, nil)
	e.Refused("deck.library_list", map[string]any{}, 404, "no library of modules is set")
}

// moduleZip is a .zip of a module folder with the files given.
func moduleZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, text := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestAModuleInstallsAsADraft: a library module and one by a link land as drafts, the link one marked; a wrong sha256
// or a .zip unpacking over the limit is refused and nothing is saved. spec: MOD-029
func TestAModuleInstallsAsADraft(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	zips := map[string][]byte{
		"/notes.zip": moduleZip(t, map[string]string{"notes/manifest.json": harness.Manifest(`{"title": "Notes"}`), "notes/prompt.md": "Keep notes."}),
		"/other.zip": moduleZip(t, map[string]string{"other/manifest.json": harness.Manifest(`{"title": "Other"}`)}),
		"/bad.zip":   moduleZip(t, map[string]string{"bad/manifest.json": harness.Manifest(`{}`)}),
		"/big.zip":   moduleZip(t, map[string]string{"big/manifest.json": harness.Manifest(`{}`), "big/zeros.md": strings.Repeat("0", 33<<20)}),
	}
	var index string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			_, _ = w.Write([]byte(index))
			return
		}
		b, ok := zips[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	egress.AsPublic(t, srv.Listener.Addr().String())
	sum := func(b []byte) string {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	index = `[{"name": "notes", "link": "` + srv.URL + `/notes.zip", "version": "1.0.0", "sha256": "` + sum(zips["/notes.zip"]) + `", "author": "someone"},
		{"name": "bad", "link": "` + srv.URL + `/bad.zip", "version": "1.0.0", "sha256": "` + strings.Repeat("ab", 32) + `", "author": "someone"}]`
	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": srv.URL + "/index.json"}, nil)

	type card struct {
		Name, Link     string
		Draft          bool
		Rights         string
		NotFromLibrary bool `json:"not_from_library"`
	}
	for _, c := range []struct {
		zip, name string
		outside   bool
	}{{"/notes.zip", "notes", false}, {"/other.zip", "other", true}} {
		var im struct{ Name, Status string }
		e.Must("deck.project_import", map[string]any{"link": srv.URL + c.zip}, &im)
		if im.Name != c.name || im.Status != "draft" {
			t.Fatalf("%s lands as a draft: %+v", c.zip, im)
		}
		var cards []card
		e.Must("deck.project_draft_list", map[string]any{"project": c.name}, &cards)
		if len(cards) != 1 || !cards[0].Draft || cards[0].Link != srv.URL+c.zip || cards[0].NotFromLibrary != c.outside ||
			strings.Contains(cards[0].Rights, "not from the library") != c.outside {
			t.Fatalf("the card of %s: %+v", c.name, cards)
		}
	}

	e.Refused("deck.project_import", map[string]any{"link": srv.URL + "/bad.zip"}, 403, "has sha256 "+sum(zips["/bad.zip"]))
	e.Refused("deck.project_draft_list", map[string]any{"project": "bad"}, 404, `no project "bad"`)
	e.Refused("deck.project_import", map[string]any{"link": srv.URL + "/big.zip"}, 403, "unpacks to over 33554432 bytes")
	e.Refused("deck.project_draft_list", map[string]any{"project": "big"}, 404, `no project "big"`)
	e.Refused("deck.project_import", map[string]any{"link": "http://modules.example/a.zip"}, 422, "not an https address")
	master := registry.Actor{Kind: registry.Master, Workspace: 1}
	in, _ := json.Marshal(map[string]any{"link": srv.URL + "/other.zip", "name": "other2"})
	if _, err := e.App.Gateway.Call(t.Context(), gateway.Call{Who: master, Command: "deck.project_import", Input: in}); err == nil ||
		!strings.Contains(err.Error(), "only the owner installs a module by a link") {
		t.Fatalf("only the owner installs by a link: %v", err)
	}
}

// TestAnUpdateKeepsTheOwnersEdits: a newer version from the module's link comes in with the owner's edits merged in;
// a place both changed is a conflict and nothing changes. spec: MOD-030
func TestAnUpdateKeepsTheOwnersEdits(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var mu sync.Mutex
	var index string
	var zipped []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/index.json" {
			_, _ = w.Write([]byte(index))
			return
		}
		_, _ = w.Write(zipped)
	}))
	t.Cleanup(srv.Close)
	egress.AsPublic(t, srv.Listener.Addr().String())
	link := srv.URL + "/board.zip"
	offer := func(version, m, prompt string) {
		mu.Lock()
		defer mu.Unlock()
		zipped = moduleZip(t, map[string]string{"board/manifest.json": m, "board/prompt.md": prompt, "board/guide.md": "Guide " + version})
		s := sha256.Sum256(zipped)
		index = `[{"name": "board", "link": "` + link + `", "version": "` + version + `", "sha256": "` + hex.EncodeToString(s[:]) + `", "author": "someone"}]`
	}
	offer("1.0.0", harness.BoardManifest, "Keep the board.")
	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": srv.URL + "/index.json"}, nil)
	e.Must("deck.project_import", map[string]any{"link": link}, nil)
	e.Must("deck.manifest_save", map[string]any{"project": "board", "old": []string{`"title": "Board"`}, "new": []string{`"title": "My board"`}}, nil)

	type update struct {
		Version   string
		Changed   []string
		Conflicts []struct{ File, Path, Edit, New string }
		Ungranted []string
	}
	manifestOf := func() string {
		var m struct{ Manifest string }
		e.Must("deck.manifest_get", map[string]any{"project": "board"}, &m)
		return m.Manifest
	}
	textOf := func(name string) string {
		var d struct{ Text string }
		e.Must("deck.document_get", map[string]any{"project": "board", "name": name}, &d)
		return d.Text
	}
	archive := `"commands": [{"name": "archive", "title": "Archive", "description": "Archives tasks.", "executor": {"type": "agent", "prompt": "Archive."}}, `
	v2 := strings.Replace(harness.BoardManifest, `"commands": [`, archive, 1)
	offer("2.0.0", v2, "Keep the board tidy.")
	var up update
	e.Must("deck.project_update", map[string]any{"project": "board"}, &up)
	if up.Version != "2.0.0" || len(up.Conflicts) != 0 || !slices.Contains(up.Changed, "manifest.json") || !slices.Contains(up.Changed, "prompt.md") {
		t.Fatalf("the update to 2.0.0: %+v", up)
	}
	if m := manifestOf(); !strings.Contains(m, `"title": "My board"`) || !strings.Contains(m, `"name": "archive"`) {
		t.Fatalf("the owner's title and the new command are both there:\n%s", m)
	}
	if p := textOf("prompt.md"); p != "Keep the board tidy." {
		t.Fatalf("the prompt no one edited is the new version's: %q", p)
	}
	if g := textOf("guide.md"); g != "Guide 2.0.0" {
		t.Fatalf("the guide is the new version's: %q", g)
	}

	// The reason of an update's revision is deck's own: a save that gives it does not move the base of the next update.
	master := registry.Actor{Kind: registry.Master, Workspace: 1}
	forged, _ := json.Marshal(map[string]any{"project": "board", "old": []string{`"title": "Archive"`}, "new": []string{`"title": "Archive all"`},
		"reason": "the module's version at its link " + link})
	if _, err := e.App.Gateway.Call(t.Context(), gateway.Call{Who: master, Command: "deck.manifest_save", Input: forged}); err == nil ||
		!strings.Contains(err.Error(), "deck's own") {
		t.Fatalf("a save with the reason of an update is refused: %v", err)
	}

	v3 := strings.Replace(strings.Replace(v2, `"title": "Board"`, `"title": "Board 3"`, 1), archive, archive+`{"name": "sort", "title": "Sort", "description": "Sorts tasks.", "executor": {"type": "agent", "prompt": "Sort."}}, `, 1)
	offer("3.0.0", v3, "Keep the board tidy.")
	before := manifestOf()
	e.Must("deck.project_update", map[string]any{"project": "board"}, &up)
	if len(up.Conflicts) != 1 || up.Conflicts[0].Path != "/screens/board/title" || up.Conflicts[0].Edit != `"My board"` || up.Conflicts[0].New != `"Board 3"` {
		t.Fatalf("the conflict of the title: %+v", up)
	}
	if m := manifestOf(); m != before || textOf("guide.md") != "Guide 2.0.0" {
		t.Fatalf("a conflict keeps the owner's manifest and changes nothing:\n%s", m)
	}

	in, _ := json.Marshal(map[string]any{"project": "board"})
	if _, err := e.App.Gateway.Call(t.Context(), gateway.Call{Who: master, Command: "deck.project_update", Input: in}); err == nil {
		t.Fatal("only the owner updates a module from its link")
	}
}

// TestAnUpdateFollowsTheNewestEntryOfItsName: an update takes the newest entry of the name at another link, edits kept,
// no entry of another name; a version failing its sha256 is refused. spec: MOD-028, MOD-030
func TestAnUpdateFollowsTheNewestEntryOfItsName(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var mu sync.Mutex
	index := ""
	zips := map[string][]byte{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/index.json" {
			_, _ = w.Write([]byte(index))
			return
		}
		b, ok := zips[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	egress.AsPublic(t, srv.Listener.Addr().String())
	entry := func(name, file, version, sum string) string {
		return `{"name": "` + name + `", "link": "` + srv.URL + file + `", "version": "` + version + `", "sha256": "` + sum + `", "author": "someone"}`
	}
	sum := func(b []byte) string {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	archive := `"commands": [{"name": "archive", "title": "Archive", "description": "Archives tasks.", "executor": {"type": "agent", "prompt": "Archive."}}, `
	v2 := strings.Replace(harness.BoardManifest, `"commands": [`, archive, 1)
	mu.Lock()
	zips["/board-1.zip"] = moduleZip(t, map[string]string{"board/manifest.json": harness.BoardManifest, "board/prompt.md": "Keep the board."})
	zips["/board-2.zip"] = moduleZip(t, map[string]string{"board/manifest.json": v2, "board/prompt.md": "Keep the board tidy."})
	zips["/board-3.zip"] = moduleZip(t, map[string]string{"board/manifest.json": v2, "board/prompt.md": "Keep the board neat."})
	zips["/other.zip"] = moduleZip(t, map[string]string{"other/manifest.json": harness.Manifest(`{"title": "Other"}`)})
	index = `[` + entry("board", "/board-1.zip", "1.0.0", sum(zips["/board-1.zip"])) + `]`
	mu.Unlock()
	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": srv.URL + "/index.json"}, nil)
	e.Must("deck.project_import", map[string]any{"link": srv.URL + "/board-1.zip"}, nil)
	e.Must("deck.manifest_save", map[string]any{"project": "board", "old": []string{`"title": "Board"`}, "new": []string{`"title": "My board"`}}, nil)

	mu.Lock()
	index = `[` + entry("board", "/board-1.zip", "1.0.0", sum(zips["/board-1.zip"])) + `,` +
		entry("other", "/other.zip", "9.0.0", sum(zips["/other.zip"])) + `,` +
		entry("board", "/board-2.zip", "2.0.0", sum(zips["/board-2.zip"])) + `]`
	mu.Unlock()
	var up struct {
		Version   string
		Conflicts []any
	}
	e.Must("deck.project_update", map[string]any{"project": "board"}, &up)
	if up.Version != "2.0.0" || len(up.Conflicts) != 0 {
		t.Fatalf("the update follows the name to 2.0.0: %+v", up)
	}
	var m struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "board"}, &m)
	if !strings.Contains(m.Manifest, `"title": "My board"`) || !strings.Contains(m.Manifest, `"name": "archive"`) {
		t.Fatalf("the owner's title and version 2's command are both there:\n%s", m.Manifest)
	}
	var cards []struct{ Link string }
	e.Must("deck.project_draft_list", map[string]any{"project": "board"}, &cards)
	if len(cards) != 1 || cards[0].Link != srv.URL+"/board-2.zip" {
		t.Fatalf("the module now follows the link of version 2: %+v", cards)
	}

	mu.Lock()
	index = `[` + entry("board", "/board-2.zip", "2.0.0", sum(zips["/board-2.zip"])) + `,` +
		entry("board", "/board-3.zip", "3.0.0", sum(zips["/board-2.zip"])) + `]`
	mu.Unlock()
	e.Refused("deck.project_update", map[string]any{"project": "board"}, 403, "has sha256 "+sum(zips["/board-3.zip"]))
	var d struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "board", "name": "prompt.md"}, &d)
	if d.Text != "Keep the board tidy." {
		t.Fatalf("a refused version changes nothing: %q", d.Text)
	}
}

// TestALinkInstallsWhenTheLibraryDoesNotRead: with an index that does not read, a link installs as a draft not from
// the library that says why, and an update fails with that reason. spec: MOD-029
func TestALinkInstallsWhenTheLibraryDoesNotRead(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	notes := moduleZip(t, map[string]string{"notes/manifest.json": harness.Manifest(`{"title": "Notes"}`)})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/notes.zip" {
			_, _ = w.Write(notes)
			return
		}
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	egress.AsPublic(t, srv.Listener.Addr().String())
	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": srv.URL + "/index.json"}, nil)

	var im struct {
		Name, Status string
		Warnings     []string
	}
	e.Must("deck.project_import", map[string]any{"link": srv.URL + "/notes.zip"}, &im)
	if im.Name != "notes" || im.Status != "draft" || !slices.ContainsFunc(im.Warnings, func(w string) bool {
		return strings.Contains(w, "the library did not read") && strings.Contains(w, "500")
	}) {
		t.Fatalf("the link lands as a draft that says the library did not read: %+v", im)
	}
	var cards []struct {
		NotFromLibrary bool `json:"not_from_library"`
	}
	e.Must("deck.project_draft_list", map[string]any{"project": "notes"}, &cards)
	if len(cards) != 1 || !cards[0].NotFromLibrary {
		t.Fatalf("the draft is marked not from the library: %+v", cards)
	}
	e.Refused("deck.project_update", map[string]any{"project": "notes"}, 502, "the library did not read")
}
