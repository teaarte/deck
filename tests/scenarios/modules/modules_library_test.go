package modules

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"deck2/internal/egress"
	"deck2/internal/gateway"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

type libraryRow struct {
	Link, Version, SHA256, Author, Refused string
}

// TestTheLibraryIsAnIndex: deck reads the library's index from module_library; an entry without sha256 or an index
// over the limit is refused with its reason, and only the owner sets the library. spec: MOD-028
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
	egress.AsPublic(srv.Listener.Addr().String())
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
	serve(`[{"link": "https://modules.example/notes.zip", "version": "1.2.0", "sha256": "` + sum + `", "author": "someone"},
		{"link": "https://modules.example/bare.zip", "version": "0.1.0", "author": "someone"}]`)
	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": link}, nil)
	var rows []libraryRow
	e.Must("deck.library_list", map[string]any{}, &rows)
	want := []libraryRow{{Link: "https://modules.example/notes.zip", Version: "1.2.0", SHA256: sum, Author: "someone"},
		{Link: "https://modules.example/bare.zip", Version: "0.1.0", Author: "someone", Refused: "it has no sha256"}}
	if len(rows) != 2 || rows[0] != want[0] || rows[1] != want[1] {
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
	egress.AsPublic(srv.Listener.Addr().String())
	sum := func(b []byte) string {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	index = `[{"link": "` + srv.URL + `/notes.zip", "version": "1.0.0", "sha256": "` + sum(zips["/notes.zip"]) + `", "author": "someone"},
		{"link": "` + srv.URL + `/bad.zip", "version": "1.0.0", "sha256": "` + strings.Repeat("ab", 32) + `", "author": "someone"}]`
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
