package modules

import (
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
