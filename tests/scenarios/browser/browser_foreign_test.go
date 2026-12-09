package browser

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserAScreenFromTheProtocolAlone draws screens of deck with the protocol's adapter and deck's registry alone,
// none of deck's host: a dialog reads its blocks, tabs show, a press goes through the port.
func TestRealBrowserAScreenFromTheProtocolAlone(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.RoutedManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha"})}, nil)
	at := foreignPage(t, e)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.OpenVia(at, e, "&project=web&screen=main")
	b.until("the screen drawn by the adapter", `document.querySelector('[data-foreign] [data-screen]') && !document.body.hasAttribute('data-foreign-error') && document.body.innerText.includes('alpha')`)
	b.until("the dialog as a button of the adapter", `[...document.querySelectorAll('[data-foreign] [data-dialog-open]')].some((x) => x.innerText === 'Score again')`)
	b.shot("foreign-screen")
	b.eval(`([...document.querySelectorAll('[data-dialog-open]')].find((x) => x.innerText === 'Score again').click(), '')`)
	b.until("the open dialog reads its form by a read of its block", `document.querySelector('[data-dialog] [data-form="web.score"]') && JSON.parse(document.querySelector('[data-foreign-heard]').innerText).some((x) => x.read === 'dialog')`)
	b.shot("foreign-dialog")
	b.eval(`(history.back(), '')`)
	b.until("the dialog closed", `!document.querySelector('[data-dialog] [data-form]')`)
	b.eval(`([...document.querySelectorAll('[data-foreign] button')].find((x) => x.innerText === 'Tell').click(), '')`)
	b.until("a press through the port with the button's command",
		`JSON.parse(document.querySelector('[data-foreign-heard]').innerText).some((x) => x.press && x.press.command === 'web.tell')`)

	b.OpenVia(at, e, "&screen=settings")
	b.until("deck's tabs drawn by the adapter", `[...document.querySelectorAll('[data-foreign] [data-node="tabs"] [data-tab]')].filter((x) => x.closest('[data-node="tabs"]') === document.querySelector('[data-foreign] [data-node="tabs"]')).length === 8 && !document.body.hasAttribute('data-foreign-error')`)
	b.eval(`(document.querySelector('[data-node="tabs"] [data-tab="Health"]').click(), '')`)
	b.until("the tab of Health read and shown with its stats", `document.querySelector('[data-stat-block]') && JSON.parse(document.querySelector('[data-foreign-heard]').innerText).some((x) => x.read === 'tab')`)
	b.shot("foreign-tabs")
}

// foreignPage builds the foreign page by deck's vite config, icons included, and serves it with deck's API on an
// origin deck lets in; it gives its address.
func foreignPage(t *testing.T, e *harness.Env) string {
	t.Helper()
	dir := filepath.Join(harness.Root, "web")
	out := t.TempDir()
	build := exec.Command(filepath.Join(dir, "node_modules/.bin/vite"), "build", "foreign", "--config", "vite.config.ts", "--outDir", out, "--emptyOutDir")
	build.Dir = dir
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the foreign page builds: %v\n%s", err, b)
	}
	deck, _ := url.Parse(e.URL)
	api, files := httputil.NewSingleHostReverseProxy(deck), http.FileServer(http.Dir(out))
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/shader" {
			api.ServeHTTP(w, r)
			return
		}
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(page.Close)
	at := strings.Replace(page.URL, "127.0.0.1", "deck.localhost", 1)
	// The page's second origin is a name of its own, so the frames it holds know the page as their parent.
	e.App.Auth.Origins().Add(at, strings.Replace(e.Side, "127.0.0.1", "foreign.localhost", 1))
	return at
}
