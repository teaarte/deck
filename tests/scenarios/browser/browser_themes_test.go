package browser

import (
	"fmt"
	"image/color"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserThemePictures: juce wears its clouds behind the page; a theme with a scene of Today and a pattern
// shows the scene on the card of Today and repeats the tile behind the page, in both schemes.
func TestRealBrowserThemePictures(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/")
	b.until("the clouds of juce behind the tiles", `(() => { const p = document.querySelector('[data-backdrop-picture]');
		return !!p && getComputedStyle(p).backgroundImage.startsWith('url("blob:') })()`)
	b.shot("pictures-juce")

	e.Example("paper")
	for _, x := range []struct {
		slot, scheme string
		c            color.RGBA
	}{{"cockpit", "light", color.RGBA{40, 90, 70, 255}}, {"cockpit", "dark", color.RGBA{20, 40, 30, 255}}, {"pattern", "light", color.RGBA{230, 220, 200, 255}}} {
		id := e.Upload("master", x.slot+".png", "image/png", harness.Solid(x.c))
		e.Must("deck.theme_image_set", map[string]any{"theme": "paper", "slot": x.slot, "scheme": x.scheme, "file": fmt.Sprint(id)}, nil)
	}
	e.Must("deck.theme_use", map[string]any{"name": "paper"}, nil)
	for _, scheme := range []string{"light", "dark"} {
		b.open(b.base + "/?theme=paper&scheme=" + scheme + "#/")
		b.until("the scene of Today and the pattern behind in "+scheme, `(() => { const p = document.querySelector('[data-backdrop-pattern]');
			const scene = document.querySelector('[data-app-tile][data-big] [data-cover-img]');
			return !!p && getComputedStyle(p).backgroundRepeat.startsWith('repeat') && !!scene && scene.complete && !document.querySelector('[data-backdrop-picture]') })()`)
		b.shot("pictures-paper-" + scheme)
	}
}

// TestRealBrowserThemeCorners: on Today juce rounds a card of the tiles by its part card (20px) and the island of the
// chat by its part island (24px) (SCR-028).
func TestRealBrowserThemeCorners(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/")
	b.until("the cards of Today and the master's button", `document.querySelector('[data-app-tile]') && document.querySelector('[data-chat-toggle], [data-island]')`)
	b.eval(`(document.querySelector('[data-island]') || document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the island of the chat", `document.querySelector('[data-island]')`)
	corners := `(() => { const r = (s) => getComputedStyle(document.querySelector(s)).borderTopLeftRadius;
		return r('[data-app-tile]') + ' ' + r('[data-island]') })()`
	b.until("a card of 20px and an island of 24px", corners+` === '20px 24px'`)
	b.shot("corners-juce")
}
