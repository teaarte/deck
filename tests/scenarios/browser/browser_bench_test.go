package browser

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserLivingCardsBench logs frame times, renderer, GPU path and WebGL contexts of 20 and 50 living cards on
// one Pixi canvas in headless Chromium, and once on a blur baked once; under reduced motion the cards stand still.
func TestRealBrowserLivingCardsBench(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	dir := filepath.Join(harness.Root, "web")
	out := t.TempDir()
	build := exec.Command(filepath.Join(dir, "node_modules/.bin/vite"), "build", "bench", "--outDir", out, "--emptyOutDir")
	build.Dir = dir
	b, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the bench page builds: %v\n%s", err, b)
	}
	t.Logf("vite build bench:\n%s", b)
	page := httptest.NewServer(http.FileServer(http.Dir(out)))
	t.Cleanup(page.Close)

	p := newPlaywright(t)
	p.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	// run draws n cards, measures their frames for ms and says whether the cards moved meanwhile.
	run := func(n, ms int, how, query string) bool {
		t.Helper()
		p.open(fmt.Sprintf("%s/?n=%d%s", page.URL, n, query))
		p.until(fmt.Sprintf("%d cards", n), `document.body.hasAttribute('data-ready') || document.body.hasAttribute('data-error')`)
		if e := p.eval(`document.body.dataset.error ?? ''`); e != "" {
			t.Fatalf("%d cards: %s", n, e)
		}
		var shown struct{ Renderer, GPU string }
		if err := json.Unmarshal([]byte(p.eval(`JSON.stringify(window.shown)`)), &shown); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains([]string{"WebGPU", "WebGL2", "WebGL1"}, shown.Renderer) {
			t.Fatalf("Pixi chose a renderer: %q", shown.Renderer)
		}
		before := p.eval(`window.still()`)
		var m struct {
			Frames           int
			Median, P95, FPS float64
		}
		if err := json.Unmarshal([]byte(p.eval(fmt.Sprintf(`window.measure(%d).then(JSON.stringify)`, ms))), &m); err != nil {
			t.Fatal(err)
		}
		if m.Frames == 0 {
			t.Fatalf("%d cards drew no frame in %d ms", n, ms)
		}
		t.Logf("bench: %d cards%s, renderer %s, GPU %q: median %.2f ms, p95 %.2f ms, %.1f fps, %d frames",
			n, how, shown.Renderer, shown.GPU, m.Median, m.P95, m.FPS, m.Frames)
		moved := p.eval(`window.still()`) != before
		// A screenshot of a page busy on a software GPU may outlast the tool's 5 s; the picture is only a record.
		if out, failed := p.try("browser_take_screenshot", map[string]any{"filename": fmt.Sprintf("web-bench-%d%s.png", n, strings.NewReplacer(", ", "-", " ", "-").Replace(how))}); failed {
			t.Logf("no screenshot of %d cards%s: %.200s", n, how, out)
		}
		return moved
	}

	p.open(page.URL + "/?n=1")
	p.until("the bench page", `document.body.hasAttribute('data-ready') || document.body.hasAttribute('data-error')`)
	t.Logf("WebGL contexts: %s", p.eval(`window.contexts(40).then(JSON.stringify)`))

	for _, n := range []int{20, 50} {
		if !run(n, 10000, "", "") {
			t.Fatalf("%d living cards move", n)
		}
	}
	if !run(50, 10000, ", blur baked once", "&blur=baked") {
		t.Fatal("50 living cards on a baked blur move")
	}
	p.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }) }`})
	if run(50, 3000, ", reduced motion", "") {
		t.Fatal("under reduced motion the cards stand still")
	}
}
