package owner

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestAThemeSetsTheIslandsCorners: the calm island's corners are a token of the theme; a theme without it keeps the
// pill, half the calm height (SCR-028).
func TestAThemeSetsTheIslandsCorners(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))
	e.Must("deck.theme_save", map[string]any{"name": "plain", "text": `{"version": 1, "title": {"en": "Plain"}, "mood": "m"}`}, nil)

	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "plain"}, &l)
	if len(l.Problems) > 0 || strings.Count(l.CSS, "--deck-island-calm-radius: calc(var(--deck-island-calm) / 2);") != 2 {
		t.Fatalf("a stored theme without the token wears the pill in both schemes: %v\n%s", l.Problems, l.CSS)
	}

	for text, want := range map[string]string{
		`{"version": 1, "title": {"en": "Soft"}, "mood": "m", "tokens": {"island-calm-radius": "10px"}}`: "--deck-island-calm-radius: 10px;",
		`{"version": 1, "title": {"en": "Soft"}, "mood": "m", "tokens": {"island-calm-radius": "xs"}}`:   "--deck-island-calm-radius: var(--mantine-radius-xs);",
		`{"version": 1, "title": {"en": "Soft"}, "mood": "m", "light": {"island-calm-radius": "0"}}`:     "--deck-island-calm-radius: 0;",
	} {
		e.Must("deck.theme_save", map[string]any{"name": "soft", "text": text}, nil)
		e.Must("deck.theme_get", map[string]any{"name": "soft"}, &l)
		if len(l.Problems) > 0 || !strings.Contains(l.CSS, want) {
			t.Fatalf("a theme's island corners reach the client as %s: %v\n%s", want, l.Problems, l.CSS)
		}
	}
	e.Refused("deck.theme_save", map[string]any{"name": "bad", "text": `{"version": 1, "title": {"en": "Bad"}, "mood": "m",
		"tokens": {"island-calm-radius": "url(x)"}}`}, 422, "island-calm-radius")
}
