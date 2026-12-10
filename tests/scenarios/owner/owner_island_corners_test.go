package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestAThemeSetsTheIslandsCorners: the island's corners are one token of the theme; a theme without it keeps the
// pill, half the calm height (SCR-028).
func TestAThemeSetsTheIslandsCorners(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))
	e.Must("deck.theme_save", map[string]any{"name": "plain", "text": `{"version": 1, "title": {"en": "Plain"}, "mood": "m"}`}, nil)

	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "plain"}, &l)
	if len(l.Problems) > 0 || strings.Count(l.CSS, "--deck-island-radius: calc(var(--deck-island-calm) / 2);") != 2 ||
		strings.Contains(l.CSS, "--deck-island-open") || strings.Contains(l.CSS, "--deck-island-calm-radius") {
		t.Fatalf("a stored theme without the token wears the pill in both schemes, one radius: %v\n%s", l.Problems, l.CSS)
	}

	for text, want := range map[string]string{
		`{"version": 1, "title": {"en": "Soft"}, "mood": "m", "tokens": {"island-radius": "10px"}}`: "--deck-island-radius: 10px;",
		`{"version": 1, "title": {"en": "Soft"}, "mood": "m", "tokens": {"island-radius": "xs"}}`:   "--deck-island-radius: var(--mantine-radius-xs);",
		`{"version": 1, "title": {"en": "Soft"}, "mood": "m", "light": {"island-radius": "0"}}`:     "--deck-island-radius: 0;",
	} {
		e.Must("deck.theme_save", map[string]any{"name": "soft", "text": text}, nil)
		e.Must("deck.theme_get", map[string]any{"name": "soft"}, &l)
		if len(l.Problems) > 0 || !strings.Contains(l.CSS, want) {
			t.Fatalf("a theme's island corners reach the client as %s: %v\n%s", want, l.Problems, l.CSS)
		}
	}
	e.Refused("deck.theme_save", map[string]any{"name": "bad", "text": `{"version": 1, "title": {"en": "Bad"}, "mood": "m",
		"tokens": {"island-radius": "url(x)"}}`}, 422, "island-radius")
}

// cornered is a theme as a deck before the island's one radius stored it: its calm and open corners, CSS reading both.
const cornered = `{"version": 1, "title": {"en": "Cornered"}, "mood": "m",
  "tokens": {"island-calm-radius": "12px", "panel-radius": "24px", "island-open": "30px"},
  "dark": {"island-open": "20px"},
  "css": ".button { border-radius: var(--island-calm-radius); outline-offset: var(--island-open); }\n"}`

// TestAStoredThemeReadsTheIslandsOneRadius: a stored theme's calm corners become island-radius and its open ones go,
// its CSS reading them in proportion; an old name is worn with a warning and refused on save (SCR-028, DSCR-024).
func TestAStoredThemeReadsTheIslandsOneRadius(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))
	// A theme with both corners, as a deck before the island's one radius stored it.
	e.PlantRevision("", "themes/cornered.json", cornered)
	// A base a deck before the island's one radius left.
	e.Rewind(114)
	e = e.Restart()
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "cornered"}, &l)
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
	if doc.Tokens["island-radius"] != "12px" || doc.Tokens["panel-radius"] != "24px" || len(doc.Dark) != 0 ||
		strings.Contains(l.Text, "island-open") || strings.Contains(l.Text, "island-calm-radius") {
		t.Fatalf("the calm corners are island-radius and the open ones gone: %s", l.Text)
	}
	if strings.Index(l.Text, "island-radius") > strings.Index(l.Text, "panel-radius") {
		t.Fatalf("the token stands in the place of the one it was: %s", l.Text)
	}
	if !strings.Contains(doc.CSS, "border-radius: var(--island-radius)") || !strings.Contains(doc.CSS, "calc(var(--island-radius) * 26 / 18)") {
		t.Fatalf("the CSS reads the one radius: %s", doc.CSS)
	}
	if !strings.Contains(l.CSS, "--deck-island-radius: 12px;") {
		t.Fatalf("the client wears the raised radius: %s", l.CSS)
	}

	// A theme a model wrote with the old names after the update: worn by island-radius, and said.
	e.PlantRevision("", "themes/cornered.json", `{"version": 1, "title": {"en": "Cornered"}, "mood": "m",
		"tokens": {"island-calm-radius": "8px", "island-open": "9px"}}`)
	e.Must("deck.theme_get", map[string]any{"name": "cornered"}, &l)
	said := strings.Join(l.Problems, " | ")
	if len(l.Problems) != 2 || !strings.Contains(said, "island-calm-radius is the token island-radius now") ||
		!strings.Contains(said, "island-open is no token now") || !strings.Contains(l.CSS, "--deck-island-radius: 8px;") {
		t.Fatalf("a theme with the old corners is worn by island-radius with a warning: %+v", l)
	}
	e.Refused("deck.theme_save", map[string]any{"name": "x", "text": `{"version": 1, "title": {"en": "X"}, "mood": "m",
		"tokens": {"island-open": "26px"}}`}, 422, "island-open is no token now")
}
