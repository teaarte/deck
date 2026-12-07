package browser

import (
	"fmt"
	"image/color"
	"testing"

	"deck2/tests/harness"
)

// materialOf is the material the engine drew for the element of a selector last, null when it drew none for it.
func materialOf(sel string) string {
	return `(() => { const el = document.querySelector(` + "`" + sel + "`" + `), c = ` + engineCanvas + `;
		if (!el || !c || !c.drawn) return null; const b = el.getBoundingClientRect();
		return c.drawn.find((d) => Math.abs(d.x - b.left) < 1 && Math.abs(d.y - b.top) < 1 && Math.abs(d.w - b.width) < 1) ?? null })()`
}

// TestRealBrowserThemePictures: juce wears its clouds behind the page; a theme with a pattern repeats the tile behind
// the page, in both schemes.
func TestRealBrowserThemePictures(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/")
	b.until("the clouds of juce drawn behind the tiles", engineCanvas+`?.dataset.pictures === 'wide'`)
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
		b.until("the pattern drawn behind in "+scheme, engineCanvas+`?.dataset.pictures === 'tile'`)
		b.shot("pictures-paper-" + scheme)
	}
}

// TestRealBrowserThemeCorners: on the tiles the engine rounds a module's card by juce's block-radius (20px) and the
// panel of the chat by its panel-radius (24px) (SCR-028).
func TestRealBrowserThemeCorners(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Project("alpha", harness.PlainManifest)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/")
	b.until("the card of a module and Deki's strip", `document.querySelector('[data-app-tile][data-surface="card"]') && document.querySelector('[data-chat-toggle], [data-panel]')`)
	b.eval(`(document.querySelector('[data-panel]') || document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the panel of the chat", `document.querySelector('[data-panel]') && `+engineSettled)
	corners := `(() => { const card = ` + materialOf(`[data-app-tile][data-surface="card"]`) + `, panel = ` + materialOf("[data-panel]") + `;
		return card && panel ? card.radius + ' ' + panel.radius : '' })()`
	b.until("the engine draws a card of 20px and a panel of 24px", corners+` === '20 24'`)
	b.shot("corners-juce")
}
