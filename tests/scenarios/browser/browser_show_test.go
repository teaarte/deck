package browser

import (
	"context"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserTheMasterShowsAScreen: the owner asks in the chat on Today to be shown a module's tab, and the page
// moves there without a press (MST-035): DECK_REAL_BROWSER=1, -run this test.
func TestRealBrowserTheMasterShowsAScreen(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if !strings.Contains(c.Req.Prompt, "show me the best notes") {
			return provider.Result{Text: "ok"}
		}
		if out, bad := c.Tool(ctx, "screen_show", map[string]any{"project": "notes", "screen": "main", "tab": "Top"}); bad {
			return provider.Result{Text: "refused: " + out}
		}
		return provider.Result{Text: "Opened the best notes."}
	}))
	e.Project("notes", harness.WebManifest("http://notes.example"))

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("Today with the dock", `location.hash === '#/deck/cockpit' && document.querySelector('[data-dock-deki]')`)
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("the chat beside Today", `document.querySelector('[data-chat-panel] [data-chat-input]')`)
	b.type_(`document.querySelector('[data-chat-input]')`, "show me the best notes")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the module's tab open without a press", `location.hash === '#/p/notes/main?tab=Top' &&
		document.querySelector('[data-module-view] [data-tab="Top"][aria-selected="true"]')`)
	b.until("the master's reply", `[...document.querySelectorAll('[data-message="master"]')].some((m) => m.innerText.includes('Opened'))`)
	b.shot("show-tab")
}
