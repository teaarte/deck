package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// paced is a theme as a deck before the motion tokens stored it: its durations, two of them one token now, and its
// CSS reading one.
const paced = `{"version": 1, "title": {"en": "Paced"}, "mood": "m",
  "tokens": {"duration-press": "100ms", "tile-gap": "24px", "duration-hover": "90ms", "duration-island-grow": "600ms"},
  "dark": {"duration-travel": "400ms"},
  "css": ".button { transition-duration: var(--duration-travel); }\n"}`

// TestAStoredThemeReadsItsMotionTokens: a stored theme's durations become the motion tokens, theme_get gives every
// duration and easing as a token, and an old name is worn with a warning and refused on save (SCR-028, QUA-018).
func TestAStoredThemeReadsItsMotionTokens(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))
	// A theme with durations, as a deck before the motion tokens stored it.
	e.PlantRevision("", "themes/paced.json", paced)
	// A base a deck before the motion tokens left.
	e.Rewind(112)
	e = e.Restart()
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "paced"}, &l)
	if len(l.Problems) > 0 {
		t.Fatalf("the raised theme passes today's checks: %v\n%s", l.Problems, l.Text)
	}
	var doc struct {
		Tokens, Dark map[string]string
		CSS          string
	}
	if err := json.Unmarshal([]byte(l.Text), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Tokens["motion-quick"] != "90ms" || doc.Tokens["motion-spring"] != "600ms" || doc.Dark["motion-move"] != "400ms" ||
		doc.Tokens["tile-gap"] != "24px" || strings.Contains(l.Text, "duration-") {
		t.Fatalf("the durations are the motion tokens, the hover's over the press's: %s", l.Text)
	}
	if strings.Index(l.Text, "tile-gap") > strings.Index(l.Text, "motion-quick") {
		t.Fatalf("a token stands in the place of the duration it was: %s", l.Text)
	}
	if !strings.Contains(doc.CSS, "var(--motion-move)") {
		t.Fatalf("the CSS reads the token: %s", doc.CSS)
	}
	for _, want := range []string{"--deck-motion-quick: 90ms;", "--deck-motion-spring: 600ms;", "--deck-motion-move: 400ms;",
		"--deck-motion-move: 320ms;", "--deck-motion-base: 220ms;", "--deck-motion-loop: 1600ms;",
		"--deck-ease-out: cubic-bezier(0.32, 0.72, 0, 1);", "--deck-ease-in: cubic-bezier(0.3, 0, 0.8, 0.15);", "--deck-ease-in-out: ease-in-out;", "--deck-ease-spring: linear(0, ",
		"transition-duration: var(--deck-motion-move)"} {
		if !strings.Contains(l.CSS, want) {
			t.Fatalf("the client wears %s: %s", want, l.CSS)
		}
	}

	// A theme a model wrote with the old names after the update: worn with the motion tokens, and said.
	e.PlantRevision("", "themes/paced.json", `{"version": 1, "title": {"en": "Paced"}, "mood": "m", "tokens": {"duration-grow": "300ms"}}`)
	e.Must("deck.theme_get", map[string]any{"name": "paced"}, &l)
	if len(l.Problems) != 1 || !strings.Contains(l.Problems[0], "duration-grow is the token motion-base now") ||
		!strings.Contains(l.CSS, "--deck-motion-base: 300ms;") {
		t.Fatalf("a theme with an old duration is worn by its token with a warning: %+v", l)
	}
	e.Refused("deck.theme_save", map[string]any{"name": "x", "text": `{"version": 1, "title": {"en": "X"}, "mood": "m",
		"tokens": {"duration-hover": "90ms"}}`}, 422, "duration-hover is the token motion-quick now")
}
