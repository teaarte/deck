package browser

import (
	"strconv"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserABrokenShaderFallsBack: a skin's shader draws in a sandboxed frame under the widget's text; a looping
// one and one that does not compile drop within the frame timeout to level 1 of the skin. spec: SCR-035, SCR-008
func TestRealBrowserABrokenShaderFallsBack(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.RoutedManifest)
	at := foreignPage(t, e)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 900, "height": 700})

	b.OpenVia(at, e, "&widget=shader&size=2x2")
	b.until("the shader draws in its frame under backed text", `document.querySelector('[data-widget-view][data-shader="drawing"][data-backed] iframe[data-shader][sandbox="allow-scripts"]')`)
	shown := b.eval(widgetShown)
	b.shot("widget-shader")

	for skin, why := range map[string]string{"loop": "unbounded", "uncompiled": "does not compile"} {
		b.OpenVia(at, e, "&widget="+skin+"&size=2x2")
		b.until("the "+skin+" shader dropped", `document.querySelector('[data-widget-view][data-shader="off"]')`)
		if got := b.eval(`document.querySelector('[data-widget-view]').dataset.shaderWhy`); got != why {
			t.Fatalf("the %s shader is dropped for %q, want %q", skin, got, why)
		}
		ms, err := strconv.Atoi(b.eval(`document.querySelector('[data-widget-view]').dataset.shaderMs ?? ''`))
		if err != nil || ms > 1000 {
			t.Fatalf("the %s shader is dropped %d ms after it was handed over, past the frame timeout of 1000 ms: %v", skin, ms, err)
		}
		b.until("the card of the "+skin+" shader at level 1, drawn by the engine", `!document.querySelector('[data-widget-view] iframe') && `+
			`document.querySelector('[data-widget-view]').dataset.skin === 'own' && `+widgetDrawn)
		if got := b.eval(widgetShown); got != shown {
			t.Fatalf("the card of the %s shader shows other text or buttons:\n%s\nwant\n%s", skin, got, shown)
		}
		if n := b.eval(`document.querySelectorAll('canvas').length + ''`); n != "1" {
			t.Fatalf("the page of the %s shader has %s canvases, want the engine's one", skin, n)
		}
		b.shot("widget-shader-" + skin)
	}
}
