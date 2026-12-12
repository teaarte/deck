package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// hard is a theme of one hard shadow recipe, a pixel's, and no roundness.
const hard = `{"version": 1, "title": {"en": "Hard"}, "mood": "m", "roundness": 0,
  "tokens": {"shadow-color": "#000000", "shadow-offset": "4px 4px", "shadow-blur": "0", "shadow-spread": "0", "edge": "0 0 0 2px var(--text)"},
  "css": ".button { box-shadow: var(--shadow-2); border-radius: var(--corner-block); }\n"}`

// TestAThemeSetsItsShadowsAndRoundnessOnce: a theme sets one shadow recipe and its edge per scheme and deck draws the
// three levels from it; one roundness factor scales every corner, 0 squares them all (SCR-028).
func TestAThemeSetsItsShadowsAndRoundnessOnce(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))

	var check struct {
		OK       bool
		Problems []string
	}
	e.Must("deck.theme_check", map[string]any{"text": hard}, &check)
	if !check.OK || len(check.Problems) > 0 {
		t.Fatalf("a hard recipe and roundness 0 pass the check: %v", check.Problems)
	}
	e.Must("deck.theme_save", map[string]any{"name": "hard", "text": hard}, nil)
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "hard"}, &l)
	at := func(n float64) string {
		return map[float64]string{1: "calc(0.25rem * var(--mantine-scale))", 2: "calc(0.5rem * var(--mantine-scale))", 4: "calc(1rem * var(--mantine-scale))"}[n]
	}
	for _, want := range []string{
		"--mantine-shadow-xs: " + at(1) + " " + at(1) + " 0 0 #000000;", "--mantine-shadow-sm: " + at(1) + " " + at(1) + " 0 0 #000000;",
		"--mantine-shadow-md: " + at(2) + " " + at(2) + " 0 0 #000000;",
		"--mantine-shadow-lg: " + at(4) + " " + at(4) + " 0 0 #000000;", "--mantine-shadow-xl: " + at(4) + " " + at(4) + " 0 0 #000000;",
		"--deck-ring: 0 0 0 2px var(--mantine-color-text);",
	} {
		if strings.Count(l.CSS, want) != 2 {
			t.Fatalf("the hard theme wears %q in both schemes: %s", want, l.CSS)
		}
	}
	for _, want := range []string{"--deck-corner-control: 0px;", "--deck-corner-inner: 0px;", "--deck-corner-block: 0px;", "--deck-corner-panel: 0px;",
		"--deck-corner-dialog: 0px;", "--deck-corner-pill: 0px;", "--mantine-radius-xs: 0;", "--mantine-radius-xl: 0;",
		"--mantine-radius-default: var(--deck-corner-control);", "box-shadow: var(--mantine-shadow-md);", "border-radius: var(--deck-corner-block);"} {
		if !strings.Contains(l.CSS, want) {
			t.Fatalf("roundness 0 squares every corner (%s): %s", want, l.CSS)
		}
	}
	if l.Radius != "0" || strings.Contains(l.CSS, "--deck-edge") || strings.Contains(l.CSS, "--deck-shadow-color") {
		t.Fatalf("a square theme tells the client radius 0, and the recipe is no variable: %q %s", l.Radius, l.CSS)
	}
	for k, want := range map[string]string{"--shadow-sm": "4px 4px 0 0 #000000", "--shadow-md": "8px 8px 0 0 #000000",
		"--shadow-lg": "16px 16px 0 0 #000000", "--border-radius-md": "0", "--border-radius-full": "0"} {
		if got := l.Tokens["dark"][k]; got != want {
			t.Fatalf("a custom block reads %s as %q, not %q", k, got, want)
		}
	}

	// A theme of nothing wears the catalog's recipe, its corners round and the scales on the grid.
	e.Must("deck.theme_save", map[string]any{"name": "plain", "text": `{"version": 1, "title": {"en": "Plain"}, "mood": "m", "roundness": 0.5}`}, nil)
	l = themeLook{}
	e.Must("deck.theme_get", map[string]any{"name": "plain"}, &l)
	for _, want := range []string{"--mantine-shadow-md: 0 calc(0.25rem * var(--mantine-scale)) calc(0.75rem * var(--mantine-scale)) calc(-0.25rem * var(--mantine-scale)) rgb(16 24 40 / 0.14);",
		"--deck-corner-panel: calc(0.625rem * var(--mantine-scale));", "--deck-corner-pill: 9999px;", "--mantine-radius-md: calc(0.25rem * var(--mantine-scale));",
		"--deck-control-sm: calc(2rem * var(--mantine-scale));", "--deck-icon-md: calc(1.25rem * var(--mantine-scale));", "--deck-icon-stroke: 1.75;",
		"--deck-size-dock: calc(3.5rem * var(--mantine-scale));", "--deck-size-island-calm: calc(2.25rem * var(--mantine-scale));"} {
		if !strings.Contains(l.CSS, want) {
			t.Fatalf("a theme of nothing wears %q: %s", want, l.CSS)
		}
	}
	if l.Radius == "0" || l.Tokens["light"]["--border-radius-full"] != "9999px" || l.Tokens["light"]["--border-radius-md"] != "4px" {
		t.Fatalf("half the roundness halves the corners and keeps round parts round: %q %v", l.Radius, l.Tokens["light"])
	}
	// A custom block's weights and line heights are the catalog's scales, the medium one 600.
	for k, want := range map[string]string{"--font-weight-normal": "400", "--font-weight-medium": "600", "--font-weight-bold": "700",
		"--font-text-sm-line-height": "1.45", "--font-heading-xl-line-height": "1.25"} {
		if got := l.Tokens["light"][k]; got != want {
			t.Fatalf("a custom block reads %s as %q, not the scale's %q", k, got, want)
		}
	}
	if !strings.Contains(l.CSS, "--deck-host-font-weight-medium: var(--mantine-font-weight-medium);") {
		t.Fatalf("the page gives a custom block the scale's weight: %s", l.CSS)
	}

	e.Refused("deck.theme_save", map[string]any{"name": "bad", "text": `{"version": 1, "title": {"en": "Bad"}, "mood": "m", "dark": {"shadow-offset": "4px"}}`}, 422, "shadow-offset")
	e.Refused("deck.theme_save", map[string]any{"name": "bad", "text": `{"version": 1, "title": {"en": "Bad"}, "mood": "m", "css": ".button { box-shadow: var(--edge); }"}`}, 422, "recipe of deck's shadows")
}

// leveled is a theme as v0.4.2 stored it: a shadow and an edge per scheme, corners of surfaces, sizes of parts.
const leveled = `{"version": 1, "title": {"en": "Leveled"}, "mood": "m",
  "tokens": {"ring": "0 0 0 1px rgb(20 40 70 / 0.05)", "shadow": "0 10px 40px -20px rgb(20 40 70 / 0.4)", "panel-radius": "24px",
    "block-radius": "20px", "tile-radius": "24px", "tabs-shadow": "none", "dock": "64px", "chip": "22px", "tile-min": "240px", "tile-gap": "24px"},
  "dark": {"shadow": "0 10px 40px -20px rgb(0 0 0 / 0.8)", "tile-shadow": "0 1px 2px #000", "side-width": "260px"},
  "css": ".button { box-shadow: var(--tile-shadow); border-radius: var(--block-radius); outline-offset: var(--chip); }\n"}`

// small is a theme of a small radius and no roundness, as v0.4.2 stored it.
const small = `{"version": 1, "title": {"en": "Small"}, "mood": "m", "radius": "sm"}`

// TestAStoredThemeTakesTheLevels: a theme stored with the shadows, corners, radius and sizes of surfaces and parts reads
// after the update as the recipe, the edge and the roundness, is worn alike and saves with no warning (SCR-028, DSCR-024).
func TestAStoredThemeTakesTheLevels(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))
	// A theme as v0.4.2 stored it.
	e.PlantRevision("", "themes/leveled.json", leveled)
	// A theme of a radius as v0.4.2 stored it.
	e.PlantRevision("", "themes/small.json", small)
	// A base v0.4.2 left.
	e.Rewind(116)
	e = e.Restart()
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "leveled"}, &l)
	if len(l.Problems) > 0 {
		t.Fatalf("the raised theme passes today's checks: %v\n%s", l.Problems, l.Text)
	}
	var doc struct {
		Roundness    float64
		Tokens, Dark map[string]string
		CSS          string
	}
	if err := json.Unmarshal([]byte(l.Text), &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"edge": "0 0 0 1px rgb(20 40 70 / 0.05)", "shadow-color": "rgb(20 40 70 / 0.4)", "shadow-offset": "0 5px",
		"shadow-blur": "20px", "shadow-spread": "-10px", "tile-gap": "24px"}
	if len(doc.Tokens) != len(want) || doc.Roundness != 1.3 || doc.Dark["shadow-color"] != "rgb(0 0 0 / 0.8)" || len(doc.Dark) != 4 {
		t.Fatalf("the shadow is the recipe at level 1, the ring the edge, the corners one roundness, the sizes gone: %s", l.Text)
	}
	for k, v := range want {
		if doc.Tokens[k] != v {
			t.Fatalf("%s is %q, not %q: %s", k, doc.Tokens[k], v, l.Text)
		}
	}
	if doc.CSS != ".button { box-shadow: var(--shadow-1); border-radius: var(--corner-block); outline-offset: var(--size-chip); }\n" {
		t.Fatalf("the CSS reads the level and the corner role: %q", doc.CSS)
	}
	// Level 2 of the recipe is the shadow the theme had: what custom blocks read stays.
	for scheme, color := range map[string]string{"light": "rgb(20 40 70 / 0.4)", "dark": "rgb(0 0 0 / 0.8)"} {
		if got := l.Tokens[scheme]["--shadow-md"]; got != "0 10px 40px -20px "+color {
			t.Fatalf("%s: level 2 is the old shadow, not %q", scheme, got)
		}
		if lg, xl := l.Tokens[scheme]["--border-radius-lg"], l.Tokens[scheme]["--border-radius-xl"]; lg != "18.2px" || xl != "26px" {
			t.Fatalf("%s: the corners of a block and a panel follow the roundness: %s %s", scheme, lg, xl)
		}
	}
	for _, w := range []string{"--deck-corner-block: calc(1.1375rem * var(--mantine-scale));", "--deck-ring: 0 0 0 1px rgb(20 40 70 / 0.05);",
		"box-shadow: var(--mantine-shadow-sm);", "border-radius: var(--deck-corner-block);", "outline-offset: var(--deck-size-chip);"} {
		if !strings.Contains(l.CSS, w) {
			t.Fatalf("the raised theme wears %q: %s", w, l.CSS)
		}
	}
	e.Must("deck.theme_save", map[string]any{"name": "leveled", "text": l.Text}, nil)
	// A theme of a small radius keeps the corners of its blocks near 8 px, by a roundness instead of the radius.
	l = themeLook{}
	e.Must("deck.theme_get", map[string]any{"name": "small"}, &l)
	if len(l.Problems) > 0 || strings.Contains(l.Text, `"radius"`) || !strings.Contains(l.Text, `"roundness":0.6`) && !strings.Contains(l.Text, `"roundness": 0.6`) ||
		!strings.Contains(l.CSS, "--deck-corner-block: calc(0.525rem * var(--mantine-scale));") {
		t.Fatalf("a radius sm is the roundness 0.6 after the update: %v\n%s\n%s", l.Problems, l.Text, l.CSS)
	}

	// The same theme written with the old names after the update: worn raised, said, and refused on save.
	e.PlantRevision("", "themes/leveled.json", leveled)
	l = themeLook{}
	e.Must("deck.theme_get", map[string]any{"name": "leveled"}, &l)
	said := strings.Join(l.Problems, " | ")
	for _, w := range []string{"tokens: ring is the token edge now", "tokens: shadow is the shadow recipe now", "tokens: block-radius is the roundness now",
		"tokens: tile-radius is no token now", "tokens: tabs-shadow is no token now", "tokens: dock is no token now", "dark: tile-shadow is no token now",
		"dark: side-width is no token now"} {
		if !strings.Contains(said, w) {
			t.Fatalf("an old name is said (%s): %s", w, said)
		}
	}
	if !strings.Contains(l.CSS, "--deck-corner-block: calc(1.1375rem * var(--mantine-scale));") || strings.Contains(l.CSS, "--deck-dock: 64px") {
		t.Fatalf("a theme with the old names is worn raised: %s", l.CSS)
	}
	e.Refused("deck.theme_save", map[string]any{"name": "x", "text": leveled}, 422, "ring is the token edge now")
	// The old names in the CSS alone, or a radius alone, are said too.
	for text, want := range map[string]string{
		`{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".button { box-shadow: var(--panel-shadow); height: var(--dock); }"}`: "css: var(--panel-shadow) is var(--ring), var(--shadow-2) now",
		small: "radius is the roundness now"} {
		var c struct {
			OK       bool
			Problems []string
		}
		e.Must("deck.theme_check", map[string]any{"text": text}, &c)
		if c.OK || !strings.Contains(strings.Join(c.Problems, " | "), want) {
			t.Fatalf("%s warns %q: %v", text, want, c.Problems)
		}
		e.Refused("deck.theme_save", map[string]any{"name": "x", "text": text}, 422, want)
	}
	for name, want := range map[string]string{"panel-shadow": "panel-shadow is no token now", "dock": "dock is no token now"} {
		text := `{"version": 1, "title": {"en": "X"}, "mood": "m", "tokens": {"` + name + `": "4px"}}`
		var c struct {
			OK       bool
			Problems []string
		}
		e.Must("deck.theme_check", map[string]any{"text": text}, &c)
		if c.OK || len(c.Problems) != 1 || !strings.Contains(c.Problems[0], want) {
			t.Fatalf("a theme setting %s warns: %v", name, c.Problems)
		}
		e.Refused("deck.theme_save", map[string]any{"name": "x", "text": text}, 422, want)
	}
}
