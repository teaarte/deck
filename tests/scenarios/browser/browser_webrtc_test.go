package browser

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/internal/app"
	"deck2/internal/egress"
	"deck2/tests/harness"
)

// rtcPage names in its title and in its screen's error what a page of the browser finds of WebRTC.
const rtcPage = `<!doctype html><title>page</title><div data-screen-error></div><script src="/rtc.js"></script>`

const rtcScript = `const rtc = 'rtc:' + typeof window.RTCPeerConnection + ',' + typeof window.webkitRTCPeerConnection;
document.title = rtc;
document.querySelector('[data-screen-error]').textContent = rtc;`

// boxedBrowser gives deck its real browser, the Chromium of PLAYWRIGHT_MCP_EXECUTABLE_PATH when that is set: a host
// without Chrome, whose box reads that Chromium's folder.
func boxedBrowser(c *app.Config) {
	c.Browser = app.DefaultBrowser
	if exe := os.Getenv("PLAYWRIGHT_MCP_EXECUTABLE_PATH"); exe != "" {
		c.Browser = append(slices.Clone(app.DefaultBrowser), "--executable-path", exe)
		c.Sandbox.Also.Read = append(c.Sandbox.Also.Read, filepath.Dir(filepath.Dir(exe)))
	}
}

// TestRealBrowserNoBrowserOfDeckGivesAPageWebRTC: a page opened in the browser with deck's profile, in the one
// without sign-ins and in the browser of shots finds no RTCPeerConnection, as WebRTC would go past the door.
func TestRealBrowserNoBrowserOfDeckGivesAPageWebRTC(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	client := t.TempDir()
	for name, body := range map[string]string{"index.html": rtcPage, "rtc.js": rtcScript} {
		if err := os.WriteFile(filepath.Join(client, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := httptest.NewServer(http.FileServer(http.Dir(client)))
	t.Cleanup(page.Close)
	// Chrome's socket of its profile lives under deck's folder, which a path as long as the test's name would outgrow.
	home, err := os.MkdirTemp("", "rtc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	ag := &harness.SeqAgent{}
	e := harness.New(t, harness.WithHome(home), harness.WithAgent(ag.Script), harness.WithClient(client), harness.WithConfig(boxedBrowser))
	host := strings.TrimPrefix(page.URL, "http://")
	// The page of the test stands for a public one, which both browsers of modules reach.
	egress.AsPublic(t, host)
	const none = "rtc:undefined,undefined"
	e.Project("web", harness.BrowserManifest(`{"read": ["`+host+`"]}`))
	e.Project("research", harness.BrowserManifest(`{"read": ["*"]}`))
	for _, project := range []string{"web", "research"} {
		e.WaitState(e.Start(project, "browse", harness.Steps(harness.Nav(page.URL),
			harness.Step{Tool: "browser_tabs", Args: map[string]any{"action": "list"}})), "done")
		if got := ag.Last(2); got[0].IsErr || !strings.Contains(got[1].Out, none) {
			t.Fatalf("a page of the browser of %s has no WebRTC: %+v", project, got)
		}
	}
	var shot struct{ Error string }
	e.Must("deck.screen_capture", map[string]any{"address": "#/"}, &shot)
	if shot.Error != none {
		t.Fatalf("a page of the browser of shots has no WebRTC: %+v", shot)
	}
}
