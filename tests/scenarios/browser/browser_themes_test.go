package browser

import (
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserThemePictures: juce wears its clouds behind the page; a theme with a pattern repeats the tile behind
// the page, in both schemes.
func TestRealBrowserThemePictures(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/")
	b.until("the clouds of juce drawn behind the tiles", backdropPictures+` === 'wide'`)
	b.shot("pictures-juce")

	e.Example("paper")
	for _, x := range []struct {
		slot, scheme string
		c            color.RGBA
	}{{"pattern", "light", color.RGBA{230, 220, 200, 255}}} {
		id := e.Upload("master", x.slot+".png", "image/png", harness.Solid(x.c))
		e.Must("deck.theme_image_set", map[string]any{"theme": "paper", "slot": x.slot, "scheme": x.scheme, "file": fmt.Sprint(id)}, nil)
	}
	e.Must("deck.theme_use", map[string]any{"name": "paper"}, nil)
	for _, scheme := range []string{"light", "dark"} {
		b.open(b.base + "/?theme=paper&scheme=" + scheme + "#/")
		b.until("the pattern drawn behind in "+scheme, backdropPictures+` === 'tile'`)
		b.shot("pictures-paper-" + scheme)
	}
}

// TestRealBrowserThemeCorners: on the tiles CSS rounds a module's card and the panel of the chat by juce's roundness
// 1.3, a block's 14px to 18.2px and a panel's 20px to 26px (SCR-028).
func TestRealBrowserThemeCorners(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Project("alpha", harness.PlainManifest)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/")
	b.until("the card of a module and Deki's strip", `document.querySelector('[data-app-tile]') && document.querySelector('[data-chat-toggle], [data-panel]')`)
	b.eval(`(document.querySelector('[data-panel]') || document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the panel of the chat", `document.querySelector('[data-panel]')`)
	corners := `(() => { const card = ` + materialOf("[data-app-tile]") + `, panel = ` + materialOf("[data-panel]") + `;
		return card && panel ? card.radius + ' ' + panel.radius : '' })()`
	b.until("a card of 18.2px and a panel of 26px", corners+` === '18.2 26'`)
	b.shot("corners-juce")
}

// radiusProbe is a custom block that reports the corners and the success text its host gives it.
const radiusProbe = `<!doctype html><html><body><p>radius</p><script type="module">
import { App } from "/ext-apps.js";
const app = new App({ name: "radius", version: "1" });
const report = () => { const v = app.getHostContext()?.styles?.variables ?? {};
  return app.callServerTool({ name: "web.mark", arguments: { text: JSON.stringify({ lg: v["--border-radius-lg"] ?? "",
    xl: v["--border-radius-xl"] ?? "", full: v["--border-radius-full"] ?? "", success: v["--color-text-success"] ?? "",
    text: v["--font-text-md-size"] ?? "", heading: v["--font-heading-xl-size"] ?? "" }) } }); };
app.onhostcontextchanged = () => void report();
await app.connect();
await report();
</script></body></html>`

// TestRealBrowserACustomBlockWearsTheThemesRadius: a custom block reads the theme through the catalog's one mapping:
// its corners are juce's of a block and a panel, its text sizes and corners this device's large font (SCR-028, DSCR-024).
func TestRealBrowserACustomBlockWearsTheThemesRadius(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.WebNotesMark)
	e.Must("deck.document_save", map[string]any{"project": "web", "name": "custom/chart.html", "kind": "custom", "text": radiusProbe}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.Open(e, "#/p/web/main")
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ font: 'large' })), '')`)
	b.open(b.base + "/#/p/web/main")
	b.until("the custom block", `document.querySelector('[data-custom]')`)
	root := func(v string) string {
		return b.eval(`getComputedStyle(document.documentElement).getPropertyValue('` + v + `').trim()`)
	}
	type corners struct{ Lg, Xl, Full, Success, Text, Heading string }
	want := corners{root("--deck-host-border-radius-lg"), root("--deck-host-border-radius-xl"), "9999px", root("--mantine-color-green-8"),
		root("--mantine-font-size-md"), root("--mantine-h1-font-size")}
	if !strings.Contains(want.Text, "1.15") || want.Lg != "calc(1.1375rem * 1.15)" || want.Xl != "calc(1.625rem * 1.15)" {
		t.Fatalf("the device's large font scales the text and juce's corners of roundness 1.3: %+v", want)
	}
	e.Until(fmt.Sprintf("the custom block to report %+v", want), func() bool {
		for _, x := range e.Procs() {
			var res struct{ Seen string }
			var got corners
			if x.Command == "mark" && json.Unmarshal(e.WaitState(x.ID, "done").Result, &res) == nil &&
				json.Unmarshal([]byte(res.Seen), &got) == nil && got == want {
				return true
			}
		}
		return false
	})
}
