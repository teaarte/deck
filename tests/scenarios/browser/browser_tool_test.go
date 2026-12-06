package browser

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"deck2/internal/app"
	"deck2/internal/egress"
	"deck2/tests/harness"
)

var refOf = regexp.MustCompile(`Send.{0,4} \[ref=(e\d+)\]`)

// TestRealBrowser drives the real Playwright MCP server: DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowser -v
func TestRealBrowser(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	var pixel, leaks atomic.Int32
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { pixel.Add(1) }))
	t.Cleanup(router.Close)
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/leak" {
			leaks.Add(1)
			_, _ = w.Write([]byte(`<title>Leak</title><img src="` + router.URL + `/pixel.png">`))
			return
		}
		if r.URL.Path == "/upload" {
			_, _ = w.Write([]byte(`<title>Upload</title><input type="file" aria-label="Pick" onchange="document.title='Got '+this.files[0].name">`))
			return
		}
		_, _ = w.Write([]byte(`<title>Form</title><button onclick="document.title='Sent'">Send</button>`))
	}))
	t.Cleanup(page.Close)
	ag := &harness.SeqAgent{Files: []string{"cv.txt"}}
	e := harness.New(t, harness.WithAgent(ag.Script), harness.WithConfig(func(c *app.Config) { c.Browser = app.DefaultBrowser }))
	host := strings.TrimPrefix(page.URL, "http://")
	second := httptest.NewServer(page.Config.Handler)
	t.Cleanup(second.Close)
	other := second.URL
	// The browser reaches only public addresses: the pages of the test stand for public ones.
	egress.AsPublic(t, host)
	egress.AsPublic(t, strings.TrimPrefix(other, "http://"))
	e.Project("web", harness.BrowserManifest(`{"read": ["`+strings.TrimPrefix(other, "http://")+`"], "act": ["`+host+`"]}`))
	e.Grant("web", "send", host)
	e.WaitState(e.Start("web", "browse", harness.Steps(harness.Nav(page.URL), harness.Step{Tool: "browser_snapshot", Args: map[string]any{}})), "done")
	snap := ag.Last(1)[0]
	m := refOf.FindStringSubmatch(snap.Out)
	if snap.IsErr || m == nil {
		t.Fatalf("the real browser reads the page: %+v", snap)
	}
	e.WaitState(e.Start("web", "browse", harness.Steps(harness.Click(m[1]), harness.Step{Tool: "browser_tabs", Args: map[string]any{"action": "list"}})), "done")
	if got := ag.Last(2); got[0].IsErr || !strings.Contains(got[1].Out, "Sent") {
		t.Fatalf("a click on a site the owner lets it act on runs at once in the real browser: %+v", got)
	}
	e.WaitState(e.Start("web", "browse", harness.Steps(harness.Nav(page.URL+"/upload"), harness.Step{Tool: "browser_snapshot", Args: map[string]any{}})), "done")
	pick := regexp.MustCompile(`Pick.{0,4} \[ref=([ef\d]+)\]`).FindStringSubmatch(ag.Last(1)[0].Out)
	if pick == nil {
		t.Fatalf("the upload page reads: %+v", ag.Last(1))
	}
	// A turn that read a page acts by the owner's once: the upload comes in a turn of its own.
	e.WaitState(e.Start("web", "browse", harness.Steps(harness.Click(pick[1]))), "done")
	e.WaitState(e.Start("web", "browse", harness.Steps(harness.Step{Tool: "browser_file_upload", Args: map[string]any{"paths": []string{"results/cv.txt"}}},
		harness.Step{Tool: "browser_tabs", Args: map[string]any{"action": "list"}})), "done")
	if got := ag.Last(2); got[0].IsErr || !strings.Contains(got[1].Out, "Got cv.txt") {
		t.Fatalf("the real browser uploads a file of the process: %+v", got)
	}
	id := e.Start("web", "browse", harness.Steps(harness.Nav(other), harness.Step{Tool: "browser_snapshot", Args: map[string]any{}}, harness.Click("e2")))
	e.WaitState(id, "waiting:answer")
	if got := ag.Last(1)[0]; !strings.Contains(got.Out, `"waiting"`) {
		t.Fatalf("a click on a read domain of the real browser waits for the owner: %+v", got)
	}
	local := httptest.NewServer(page.Config.Handler)
	t.Cleanup(local.Close)
	e.Project("research", harness.BrowserManifest(`{"read": ["*", "`+strings.TrimPrefix(local.URL, "http://")+`"]}`))
	e.WaitState(e.Start("research", "browse", harness.Steps(harness.Nav("https://example.com/"), harness.Step{Tool: "browser_tabs", Args: map[string]any{"action": "list"}})), "done")
	if got := ag.Last(2); got[0].IsErr || !strings.Contains(got[1].Out, "Example Domain") || strings.Contains(got[1].Out, second.URL) {
		t.Fatalf("a project reading any site reads the internet in a browser of its own, without the signed-in tabs: %+v", got)
	}
	e.WaitState(e.Start("research", "browse", harness.Steps(harness.Nav(local.URL+"/leak"))), "done")
	if leaks.Load() != 0 || pixel.Load() != 0 {
		t.Fatalf("the browser of any site reaches no local address, even one its project names: %d page, %d pixel", leaks.Load(), pixel.Load())
	}
}
