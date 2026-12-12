package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// juce18 is the owner's own juce as a deck of format 18 stored it: the Today card's token, a retired token and the
// two CSS lines of colour of the dock.
const juce18 = `{"version": 1, "title": {"en": "Juce"}, "mood": "m", "accent": "coral",
  "tokens": {"cockpit": "linear-gradient(135deg, #d85a30, #993c1d)", "widget-row-gap": "2px", "panel-radius": "24px"},
  "light": {"text-2": "#374151"},
  "css": ".nav .asks { color: var(--color-coral-8); background: var(--color-coral-1); }\n.nav .running { background: #2e9e6b; }\n.today[data-cover] .h2 { color: var(--tile-text) }\n.tile:not([data-big]) .tile-icon { color: var(--accent) }\n.h2, .turn-step { font-weight: 600; }\n.toast .button { color: red; }\n"}`

// TestEveryAttentionColourSizeAndDurationIsAThemeToken: attention and durations are tokens a theme sets, sizes deck's
// from its scales; a stored theme of format 18 is raised; radius 0 squares round parts; no Today card (SCR-028).
func TestEveryAttentionColourSizeAndDurationIsAThemeToken(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))
	// The owner's own juce, as a deck of format 18 stored it.
	e.PlantRevision("", "themes/juce.json", juce18)
	// A base a deck of format 18 left, before the design system's tokens.
	e.Rewind(105)
	e = e.Restart()
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "juce"}, &l)
	if len(l.Problems) > 0 {
		t.Fatalf("the raised theme passes today's checks: %v\n%s", l.Problems, l.Text)
	}
	var doc struct {
		Tokens, Light map[string]string
		CSS           string
	}
	if err := json.Unmarshal([]byte(l.Text), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Tokens["attention-done"] != "#2e9e6b" || doc.Tokens["cockpit"] != "" || doc.Tokens["widget-row-gap"] != "" ||
		doc.Tokens["panel-radius"] != "" || doc.Light["text-2"] != "#374151" {
		t.Fatalf("the running dot's colour is the token attention-done, the gone tokens are dropped: %s", l.Text)
	}
	for _, gone := range []string{"asks", "running", "today", "data-big", "turn-step", "toast", "coral"} {
		if strings.Contains(doc.CSS, gone) {
			t.Fatalf("no %s in the CSS of the raised theme: %s", gone, doc.CSS)
		}
	}
	if !strings.Contains(doc.CSS, ".h2 {\n  font-weight: 600;\n}") || !strings.Contains(l.CSS, "--deck-attention-done: #2e9e6b;") {
		t.Fatalf("the rest of the CSS stays and the client wears the dot: %q\n%s", doc.CSS, l.CSS)
	}

	e.Must("deck.theme_save", map[string]any{"name": "big", "text": `{"version": 1, "title": {"en": "Big"}, "mood": "m",
		"tokens": {"attention-ask": "#5b62f9", "motion-quick": "90ms"}}`}, nil)
	e.Must("deck.theme_get", map[string]any{"name": "big"}, &l)
	for _, want := range []string{"--deck-size-island-calm: calc(2.25rem * var(--mantine-scale));", "--deck-attention-ask: #5b62f9;",
		"--deck-size-dock: calc(3.5rem * var(--mantine-scale));", "--deck-motion-quick: 90ms;", "--deck-size-chip: calc(1.5rem * var(--mantine-scale));",
		"--deck-size-island-grown: calc(26.25rem * var(--mantine-scale));", "--deck-motion-spring: 520ms;",
		"--deck-attention-error: var(--mantine-color-red-6);", "--deck-corner-pill: 9999px;", "--deck-corner-block: calc(0.875rem * var(--mantine-scale));",
		"--deck-corner-panel: calc(1.25rem * var(--mantine-scale));", "--deck-host-border-radius-lg: var(--deck-corner-block);",
		"--deck-host-color-text-success: var(--mantine-color-green-8);", "--deck-host-font-text-md-size: var(--mantine-font-size-md, 1rem);",
		"--deck-host-font-heading-xl-size: var(--mantine-h1-font-size, 2.125rem);"} {
		if !strings.Contains(l.CSS, want) {
			t.Fatalf("the client wears %s: %s", want, l.CSS)
		}
	}
	if l.Tokens["light"]["--font-text-md-size"] != "1rem" || l.Tokens["dark"]["--font-heading-xl-size"] != "2.125rem" {
		t.Fatalf("a reader of theme_get gets the sizes as values: %v", l.Tokens)
	}
	if strings.Count(l.CSS, "--deck-attention-ask: var(--mantine-primary-color-filled);") != 0 {
		t.Fatalf("a theme's attention-ask replaces the accent: %s", l.CSS)
	}
	e.Must("deck.theme_get", map[string]any{}, &l)
	if !strings.Contains(l.CSS, "--deck-attention-ask: var(--mantine-primary-color-filled);") {
		t.Fatalf("what waits wears the device's accent in juce: %s", l.CSS)
	}

	e.Must("deck.theme_save", map[string]any{"name": "square", "text": `{"version": 1, "title": {"en": "Square"}, "mood": "m", "roundness": 0}`}, nil)
	e.Must("deck.theme_get", map[string]any{"name": "square"}, &l)
	for _, want := range []string{"--deck-corner-pill: 0px;", "--deck-corner-block: 0px;", "--deck-corner-panel: 0px;"} {
		if strings.Count(l.CSS, want) != 1 {
			t.Fatalf("a radius of 0 squares round parts, blocks and panels in both schemes (%s): %s", want, l.CSS)
		}
	}

	var check struct{ Problems []string }
	e.Must("deck.theme_check", map[string]any{"text": `{"version": 1, "title": {"en": "X"}, "mood": "m", "light": {"attention-done": "#0dd766"}}`}, &check)
	if len(check.Problems) != 1 || !strings.Contains(check.Problems[0], "light: attention-done on body reads 1.9:1; a dot needs 3.0:1") {
		t.Fatalf("a running dot that does not read 3:1 on body is refused: %v", check.Problems)
	}
	for want, text := range map[string]string{
		"cockpit is no token now":    `{"version": 1, "title": {"en": "X"}, "mood": "m", "tokens": {"cockpit": "#ffffff"}}`,
		"widget-row-gap is no token": `{"version": 1, "title": {"en": "X"}, "mood": "m", "tokens": {"widget-row-gap": "2px"}}`,
		"today":                      `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".today .h2 { color: red }"}`,
		"data-big":                   `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".tile[data-big] .h2 { color: red }"}`,
		"turn-step":                  `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".turn-step { color: red }"}`,
		"toast":                      `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".toast .button { color: red }"}`,
	} {
		e.Refused("deck.theme_save", map[string]any{"name": "x", "text": text}, 422, want)
	}

	var format map[string]any
	e.Must("deck.theme_format_get", map[string]any{}, &format)
	catalog, _ := json.Marshal(format["catalog"])
	for _, gone := range []string{"cockpit", `"today"`, "[data-big]", "widget-row-gap", "left-out", "hero", "turn-step", `"toast"`, "data-toast"} {
		if strings.Contains(string(catalog), gone) {
			t.Fatalf("no %s in the catalog of themes: %s", gone, catalog)
		}
	}
}
