package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestRealBrowserLivingCardsBench logs frame times, renderer, GPU path and WebGL contexts of 20 and 50 living cards on
// one Pixi canvas in headless Chromium, and once on a blur baked once; under reduced motion the cards stand still.
func TestRealBrowserLivingCardsBench(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	out := buildBench(t)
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

// buildBench builds the bench pages by `vite build bench` into a folder of the test.
func buildBench(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(harness.Root, "web")
	out := t.TempDir()
	build := exec.Command(filepath.Join(dir, "node_modules/.bin/vite"), "build", "bench", "--outDir", out, "--emptyOutDir")
	build.Dir = dir
	b, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the bench pages build: %v\n%s", err, b)
	}
	t.Logf("vite build bench:\n%s", b)
	return out
}

// TestRealBrowserShaderSandbox puts skin shaders in sandboxed frames of a second origin without network: long and broken
// sources are refused, N frames meet the WebGL context limit or not, and a looping shader's effect on the page is logged.
func TestRealBrowserShaderSandbox(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	out := buildBench(t)
	page := httptest.NewServer(http.FileServer(http.Dir(out)))
	t.Cleanup(page.Close)
	files := http.FileServer(http.Dir(out))
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The frame's opaque origin loads its module script by CORS; WebKit takes no 'self' for it, so it is named.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src http://"+r.Host+"; style-src 'unsafe-inline'; "+
			"connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors "+page.URL)
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(second.Close)

	p := newPlaywright(t)
	p.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	type frame struct {
		State, Reason, Net, Log                 string
		CompileMs, FirstMs, DroppedAfterMs, Fps float64
		Frames                                  int
	}
	type result struct {
		N, Chars   int
		Skin       string
		Count      map[string]int
		FrameFps   float64
		EngineLost bool
		Host       struct {
			Raf             struct{ Median, P95, Max float64 }
			IntervalLateMax float64
		}
		Frames []frame
	}
	// run opens a fresh host page, puts n frames of one skin on it for ms and logs what happened.
	run := func(n int, skin string, ms int) result {
		t.Helper()
		p.open(page.URL + "/shader.html?side=" + second.URL)
		p.until("the shader host", `document.body.hasAttribute('data-ready')`)
		var r result
		raw := p.eval(fmt.Sprintf(`window.run({n: %d, skin: %q, ms: %d}).then(JSON.stringify)`, n, skin, ms))
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatalf("%s: %v: %.300s", skin, err, raw)
		}
		t.Logf("shader: %d x %s (%d chars): %v, %.1f fps a frame, host rAF median %.1f p95 %.1f max %.0f ms, "+
			"interval late %.0f ms, engine context lost %v", n, skin, r.Chars, r.Count, r.FrameFps, r.Host.Raf.Median,
			r.Host.Raf.P95, r.Host.Raf.Max, r.Host.IntervalLateMax, r.EngineLost)
		for i, f := range r.Frames {
			if i < 2 {
				t.Logf("shader:   frame %d: %+v", i, f)
			}
		}
		return r
	}
	one := func(skin string, ms int) frame {
		t.Helper()
		r := run(1, skin, ms)
		if len(r.Frames) != 1 {
			t.Fatalf("%s: frames %+v", skin, r.Frames)
		}
		return r.Frames[0]
	}
	f := one("glow", 4000)
	t.Logf("shader limits %s, GPU %q", p.eval(`JSON.stringify(window.limits)`), p.eval(`window.gpu`))
	if f.State != "drawing" || f.Net != "blocked" || f.Frames == 0 {
		t.Fatalf("a skin draws in its frame, and its frame has no network: %+v", f)
	}
	if f := one("big", 6000); f.State != "drawing" && f.Reason != "compile too slow" && f.Reason != "compile timeout" {
		t.Fatalf("the longest allowed source draws or meets the compile limit: %+v", f)
	}
	if f := one("long", 2000); f.State != "refused" || f.Reason != "too long" {
		t.Fatalf("a source over the limit is refused: %+v", f)
	}
	if f := one("broken", 3000); f.State != "refused" || f.Reason != "does not compile" {
		t.Fatalf("a broken source is refused: %+v", f)
	}
	for _, n := range []int{4, 8, 16, 20, 24} {
		run(n, "glow", 6000)
	}
	// The looping shader may stall the GPU process the page shares, so the page is asked without waiting on it.
	p.open(page.URL + "/shader.html?side=" + second.URL)
	p.until("the shader host", `document.body.hasAttribute('data-ready')`)
	began := time.Now()
	if _, err := ask(p, "(window.run({n: 1, skin: 'loop', ms: 8000}).then((r) => (window.last = JSON.stringify(r))), 'started')"); err != nil {
		t.Logf("shader: loop: starting it got no answer in %s: %v", time.Since(began).Round(time.Second), err)
	}
	answered := false
	for time.Since(began) < 3*time.Minute {
		raw, err := ask(p, "window.last ?? ''")
		if err != nil {
			t.Logf("shader: loop: no answer from the page at %s: %v", time.Since(began).Round(time.Second), err)
			continue
		}
		if raw == "" {
			time.Sleep(2 * time.Second)
			continue
		}
		answered = true
		var r result
		if err := json.Unmarshal([]byte(raw), &r); err != nil || len(r.Frames) != 1 {
			t.Fatalf("loop: %v: %.300s", err, raw)
		}
		t.Logf("shader: 1 x loop: page answered after %s: %v, host rAF median %.1f p95 %.1f max %.0f ms, interval late %.0f ms, "+
			"engine context lost %v, frame %+v", time.Since(began).Round(time.Second), r.Count, r.Host.Raf.Median, r.Host.Raf.P95,
			r.Host.Raf.Max, r.Host.IntervalLateMax, r.EngineLost, r.Frames[0])
		if r.Frames[0].State == "drawing" {
			t.Fatalf("a looping shader is not left drawing: %+v", r.Frames[0])
		}
		break
	}
	if !answered {
		t.Logf("shader: loop: the page did not answer for %s", time.Since(began).Round(time.Second))
		return
	}
	if f := one("glow", 6000); f.State != "drawing" {
		t.Logf("shader: after the looping shader a skin does not draw: %+v", f)
	}
}

// ask evaluates js on the page in 20 s and gives its string, or the error of a page that does not answer.
func ask(p *playwright, js string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := p.sess.CallTool(ctx, &mcp.CallToolParams{Name: "browser_evaluate", Arguments: map[string]any{"function": "() => " + js}})
	if err != nil {
		return "", err
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	_, after, ok := strings.Cut(text.String(), "### Result")
	if res.IsError || !ok {
		return "", fmt.Errorf("%.200s", text.String())
	}
	line, _, _ := strings.Cut(strings.TrimSpace(after), "\n")
	var out string
	if err := json.Unmarshal([]byte(line), &out); err != nil {
		return "", err
	}
	return out, nil
}
