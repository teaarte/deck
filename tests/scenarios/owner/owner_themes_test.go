package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"deck2/schemas"
	"deck2/tests/harness"
)

// A theme has its pictures apart from its text: the pattern and the backdrop by scheme, which the client gets with the
// theme; there is no scene of Today, and a deleted theme takes its pictures along.
func TestAThemeHasItsPictures(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m", "tokens": {"tile-shade": "none", "tile": "#1b1b21"}}`}, nil)
	put := func(slot, scheme string, c color.RGBA) {
		id := e.Upload("master", slot+".png", "image/png", harness.Solid(c))
		e.Must("deck.theme_image_set", map[string]any{"theme": "paper", "slot": slot, "scheme": scheme, "file": fmt.Sprint(id)}, nil)
	}
	put("pattern", "light", color.RGBA{250, 250, 245, 255})
	put("backdrop", "dark", color.RGBA{20, 22, 30, 255})
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "paper"}, &l)
	tile, back := l.Images["pattern"], l.Images["backdrop"]
	if !strings.HasPrefix(tile.Light, "/api/files/") || tile.Dark != tile.Light || !strings.HasPrefix(tile.Color, "#f") || back.Light != back.Dark || back.Light == "" {
		t.Fatalf("the pictures of the theme by slot, a scheme without its own taking the other: %+v", l.Images)
	}
	if code, _ := e.Do("GET", back.Light, nil); code != 200 {
		t.Fatalf("the client reads the backdrop: %d", code)
	}
	id := e.Upload("master", "today.png", "image/png", harness.Solid(color.RGBA{250, 250, 245, 255}))
	e.Refused("deck.theme_image_set", map[string]any{"theme": "paper", "slot": "cockpit", "file": fmt.Sprint(id)}, 422, "slot: value must be one of 'backdrop', 'pattern'")
	e.Refused("deck.theme_image_set", map[string]any{"theme": "nope", "slot": "pattern", "remove": true}, 404, `no theme "nope"`)
	e.Must("deck.theme_image_set", map[string]any{"theme": "paper", "slot": "pattern", "remove": true}, nil)
	l = themeLook{}
	e.Must("deck.theme_get", map[string]any{"name": "paper"}, &l)
	if _, ok := l.Images["pattern"]; ok {
		t.Fatalf("a picture taken off is gone: %+v", l.Images)
	}
	e.Must("deck.theme_delete", map[string]any{"name": "paper"}, nil)
	var left int
	// The pictures of a deleted theme, which no read shows.
	e.SQLRow(`SELECT count(*) FROM picture WHERE theme = 'paper'`).Scan(&left)
	if left != 0 {
		t.Fatalf("a deleted theme takes its pictures along: %d left", left)
	}
}

// A workspace whose theme deck no longer ships wears juce and is told so once.
func TestAGoneThemeGivesWayToJuceAndSaysSo(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	// The theme glass an older deck shipped and the owner wore.
	e.SQL(`INSERT INTO setting (workspace_id, key, value) VALUES (1, 'theme', 'glass')
		ON CONFLICT (workspace_id, key) DO UPDATE SET value = excluded.value`)
	e.App.Themes.Settle(context.Background())
	e.App.Themes.Settle(context.Background())
	var l themeLook
	e.Must("deck.theme_get", map[string]any{}, &l)
	said := 0
	for _, n := range e.Notes() {
		if strings.Contains(n.Text, "glass") && strings.Contains(n.Text, "juce") {
			said++
		}
	}
	if l.Name != "juce" || said != 1 {
		t.Fatalf("juce is worn and the owner told once: %s, %d notes", l.Name, said)
	}
}

type themeLook struct {
	Name, Title, Mood, Accent, Radius, Density, CSS, Text string
	Schemes                                               []string
	Problems                                              []string
	Current                                               bool
	Images                                                map[string]struct{ Light, Dark, Color string }
	Tokens                                                map[string]map[string]string
}

func themes(e *harness.Env) map[string]harness.ThemeRow {
	e.T.Helper()
	var rows []harness.ThemeRow
	e.Must("deck.themes_list", map[string]any{"lang": "ru"}, &rows)
	out := map[string]harness.ThemeRow{}
	for _, r := range rows {
		out[r.Name] = r
	}
	return out
}

const nightTheme = `{"version": 1, "title": {"en": "Night", "ru": "Ночь"}, "mood": "Deep blue night, stars, soft glow.",
  "schemes": ["dark"], "roundness": 1.5,
  "dark": {"canvas": "#05070d", "body": "#0d1220", "text": "#e8ecf8", "dimmed": "#a3acc4"},
  "parts": {"button": {"transform": "uppercase", "radius": "xl"}},
  "css": ".nav .asks { color: var(--accent-3); }\n.dark .tab[data-active]:hover { color: var(--text); }"}`

// TestThemesAreCheckedDocuments: shipped themes pass the checks, a refused one is not saved, the owner's is a document
// over a shipped one worn by the whole deck, and a stored one a later check refuses is worn without what it refuses.
func TestThemesAreCheckedDocuments(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))

	all := themes(e)
	if r := all["juce"]; len(all) != 1 || !r.Builtin || r.Own || len(r.Problems) > 0 || !r.Current {
		t.Fatalf("deck ships juce alone and wears it first: %+v", all)
	}
	for _, n := range []string{"default", "glass", "pixel", "neon", "paper"} {
		e.Example(n)
	}
	all = themes(e)
	for _, n := range []string{"default", "glass", "pixel", "neon", "paper"} {
		if r := all[n]; !r.Own || r.Builtin || len(r.Problems) > 0 {
			t.Fatalf("the example %s of the skill is a theme of the owner that passes the checks: %+v", n, r)
		}
	}
	if all["paper"].Title != "Бумага" {
		t.Fatalf("titles translate: %+v", all["paper"])
	}
	var l themeLook
	e.Must("deck.theme_get", map[string]any{}, &l)
	clouds := l.Images["backdrop"]
	if code, body := e.Do("GET", clouds.Light, nil); code != 200 || len(body) < 1000 || clouds.Dark != "/api/files/theme/juce/backdrop-dark.webp" {
		t.Fatalf("the clouds of juce are its pictures, shipped with deck: %+v %d", l.Images, code)
	}
	if l.Name != "juce" || l.Accent != "coral" || !strings.Contains(l.CSS, "--deck-canvas: linear-gradient(180deg, #cfe6fa") ||
		!strings.Contains(l.CSS, "--deck-corner-panel: calc(1.625rem * var(--mantine-scale))") || strings.Contains(l.CSS, "[data-dock] [data-asks]") || l.Mood == "" {
		t.Fatalf("juce as the client wears it: %+v", l)
	}

	var format struct {
		Title      string
		Properties map[string]json.RawMessage
	}
	e.Must("deck.theme_format_get", nil, &format)
	if format.Title != "deck theme" || format.Properties["light"] == nil || format.Properties["dark"] == nil || format.Properties["colour"] != nil {
		t.Fatalf("the format of a theme is the schema its check holds a theme to: %+v", format)
	}
	bad := map[string]string{
		"does not match its schema":     `{"version": 1, "title": {"en": "X"}, "mood": "m", "colour": "red"}`,
		"dimmed on panel reads":         `{"version": 1, "title": {"en": "X"}, "mood": "m", "light": {"dimmed": "#cccccc"}}`,
		"text on block reads":           `{"version": 1, "title": {"en": "X"}, "mood": "m", "dark": {"block": "#ffffff"}}`,
		"no url() in a theme":           `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".button { background: url(https://x.example/a.png) }"}`,
		"no @import in a theme":         `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": "@import url(x.css); .nav { color: red }"}`,
		"no class .evil in the catalog": `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".evil { display: none }"}`,
		"has no place in a selector":    `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": "body { display: none }"}`,
		"of letters, digits, - and _":   `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".button[data-variant=\"x']{} body{display:none} .tab[data-active='\"] { color: red }"}`,
		"url ( is no function":          `{"version": 1, "title": {"en": "X"}, "mood": "m", "tokens": {"sky": "url/**/(https://x.example/a.png)"}}`,
		"--text of the page is a token": `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".nav, .root { --text: #ffffff }"}`,
		"no variable --mantine-x":       `{"version": 1, "title": {"en": "X"}, "mood": "m", "tokens": {"fill": "var(--mantine-x)"}}`,
	}
	for want, text := range bad {
		var c struct {
			OK       bool
			Problems []string
		}
		e.Must("deck.theme_check", map[string]any{"text": text}, &c)
		if c.OK || !strings.Contains(strings.Join(c.Problems, "\n"), want) {
			t.Fatalf("check of %s: want %q, got %+v", text, want, c)
		}
		e.Refused("deck.theme_save", map[string]any{"name": "bad", "text": text}, 422, want)
	}
	e.Refused("deck.document_save", map[string]any{"name": "themes/x.json", "kind": "theme", "text": nightTheme}, 422, "deck.theme_save")

	var saved struct {
		Revision int64
		Preview  []string
	}
	e.Must("deck.theme_save", map[string]any{"name": "night", "text": nightTheme, "reason": "a dark one"}, &saved)
	if saved.Revision != 1 || len(saved.Preview) != 2 || saved.Preview[1] != "/?theme=night&scheme=dark" {
		t.Fatalf("saved: %+v", saved)
	}
	e.Must("deck.theme_use", map[string]any{"name": "night"}, nil)
	e.Must("deck.theme_get", map[string]any{"lang": "ru"}, &l)
	if l.Name != "night" || !l.Current || l.Title != "Ночь" || len(l.Schemes) != 1 || l.Radius != "md" ||
		!strings.Contains(l.CSS, "text-transform: uppercase") || !strings.Contains(l.CSS, "border-radius: var(--mantine-radius-xl)") ||
		!strings.Contains(l.CSS, "[data-mantine-color-scheme='dark'] .mantine-Tabs-tab[data-active]:hover") ||
		strings.Contains(l.CSS, "data-mantine-color-scheme='light'] {") {
		t.Fatalf("night as the client wears it: %+v", l)
	}

	juce := strings.Replace(nightTheme, `"Night"`, `"My juce"`, 1)
	e.Must("deck.theme_save", map[string]any{"name": "juce", "text": juce}, nil)
	if r := themes(e)["juce"]; !r.Own || !r.Builtin || r.Title != "Ночь" {
		t.Fatalf("the owner's juce over the shipped one: %+v", r)
	}
	e.Must("deck.theme_delete", map[string]any{"name": "juce"}, nil)
	if r := themes(e)["juce"]; r.Own || r.Title != "Juce" {
		t.Fatalf("the shipped juce is back: %+v", r)
	}
	e.Refused("deck.theme_delete", map[string]any{"name": "juce"}, 422, "deck ships the theme juce")

	// A theme stored before a check of today: worn, without what the check refuses.
	old := strings.Replace(nightTheme, `.nav .asks { color: var(--accent-3); }`, `.nav .asks { color: var(--accent-3); background: url(x.png); } .gone { color: red }`, 1)
	// A theme a deck before today's check stored.
	e.PlantRevision("", "themes/night.json", old)
	e.Must("deck.theme_get", map[string]any{}, &l)
	if l.Name != "night" || len(l.Problems) != 2 || strings.Contains(l.CSS, "url(") || !strings.Contains(l.CSS, "[data-dock] [data-asks]") {
		t.Fatalf("an old theme is worn without what a check refuses: %+v", l)
	}
	var c struct{ OK bool }
	e.Must("deck.theme_check", map[string]any{"name": "night"}, &c)
	if c.OK {
		t.Fatal("the check names the problems of a stored theme")
	}

	e.Must("deck.theme_delete", map[string]any{"name": "night"}, nil)
	e.Must("deck.theme_get", map[string]any{}, &l)
	if l.Name != "juce" || !l.Current {
		t.Fatalf("a deleted theme in use gives way to juce: %+v", l)
	}
}

// TestThemesStyleTheCardsOfModules: a card of a module takes a color of its name until a theme gives its own, a theme
// styles the cards of modules, their grid, a card's buttons and the parts of deck by the catalog, and faint text on a card is refused.
func TestThemesStyleTheCardsOfModules(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	var l themeLook
	e.Must("deck.theme_get", map[string]any{}, &l)
	if strings.Contains(l.CSS, "--deck-tile:") || !strings.Contains(l.CSS, "--deck-tile-gap: var(--mantine-spacing-xl)") || len(l.Problems) > 0 {
		t.Fatalf("the cards of juce: each by its name: %+v", l)
	}

	cards := `{"version": 1, "title": {"en": "Cards"}, "mood": "m", "schemes": ["light"],
  "tokens": {"tile": "#ffffff", "tile-text": "#0e1116", "tile-shade": "none",
    "tile-icon": "var(--accent-light)", "tile-lift": "translateY(-2px)",
    "meadow": "radial-gradient(70% 100% at 22% 100%, #b7d79a 0%, transparent 75%)",
    "edge": "0 0 0 1px #e7e9ee"},
  "parts": {"notification": {"radius": "14px"}, "tabs": {"weight": "600"}, "bubble": {"radius": "18px"}, "menu": {"radius": "12px"}},
  "css": ".tile[data-cover] .h2 { color: var(--tile-text) }\n.tile:not([data-cover]) .tile-icon { color: var(--accent) }\n.board-card { border-radius: 8px }\n.board-card .button { font-weight: 600 }\n.place[data-active] { font-weight: 700 }\n.widget-row { border-radius: 4px }"}`
	var c struct {
		OK       bool
		Problems []string
	}
	e.Must("deck.theme_check", map[string]any{"text": cards}, &c)
	if !c.OK {
		t.Fatalf("a theme of white cards with dark text passes: %+v", c)
	}
	e.Must("deck.theme_save", map[string]any{"name": "cards", "text": cards}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "cards"}, nil)
	e.Must("deck.theme_get", map[string]any{}, &l)
	for _, want := range []string{"--deck-tile: #ffffff", "--deck-size-tile-min: calc(13rem * var(--mantine-scale));",
		"--deck-meadow: radial-gradient", "--deck-ring: 0 0 0 1px #e7e9ee;", "--mantine-shadow-sm: ",
		".mantine-Notification-root { border-radius: 14px; }", ":is(.mantine-Tabs-tab, [data-places] > a) { font-weight: 600; }",
		"[data-app-tile][data-cover] h2", "[data-app-tile]:not([data-cover]) [data-app-tile-icon]", "[data-places] > a[data-active]", "[data-lane] [data-card]", "[data-lane] [data-card] .mantine-Button-root",
		"[data-widget] [data-item]"} {
		if !strings.Contains(l.CSS, want) {
			t.Fatalf("the cards theme as the client wears it has %q: %s", want, l.CSS)
		}
	}

	faint := map[string]string{
		"tile-text on tile reads":   `{"version": 1, "title": {"en": "X"}, "mood": "m", "tokens": {"tile": "#ffffff", "tile-shade": "none"}}`,
		"toast is no token now":     `{"version": 1, "title": {"en": "X"}, "mood": "m", "light": {"toast": "#f1f3f5"}}`,
		"tile-veil is no token now": `{"version": 1, "title": {"en": "X"}, "mood": "m", "tokens": {"tile-veil": "rgb(0 0 0 / 0.2)"}}`,
		"a theme reads the states":  `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".tile[data-app] { color: red }"}`,
	}
	for want, text := range faint {
		e.Must("deck.theme_check", map[string]any{"text": text}, &c)
		if c.OK || !strings.Contains(strings.Join(c.Problems, "\n"), want) {
			t.Fatalf("check of %s: want %q, got %+v", text, want, c)
		}
	}
	// A save refuses the toast tokens.
	toast := `{"version": 1, "title": {"en": "Ink"}, "mood": "m", "tokens": {"toast": "#1b1b21", "toast-text": "#ffffff"}}`
	e.Refused("deck.theme_save", map[string]any{"name": "ink", "text": toast}, 422, "toast is no token now")
	// A theme a model wrote with the toast tokens before they went: worn without them, and said.
	e.PlantRevision("", "themes/ink.json", toast)
	e.Must("deck.theme_get", map[string]any{"name": "ink"}, &l)
	if len(l.Problems) != 2 || !strings.Contains(l.Problems[0], "toast is no token now") || strings.Contains(l.CSS, "--deck-toast") {
		t.Fatalf("a theme with the toast tokens is read with a warning and worn without them: %+v", l)
	}
}

// TestJuceWearsTheCornersOfItsCardsAndPanels: juce's rounder corners are its roundness, which scales the corners of
// its blocks and panels in the tokens and the CSS the client wears in both schemes (SCR-028).
func TestJuceWearsTheCornersOfItsCardsAndPanels(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "juce"}, &l)
	if !l.Current || len(l.Problems) > 0 || l.Radius != "md" {
		t.Fatalf("juce is worn whole, controls on the radius md: %+v", l)
	}
	var doc struct {
		Roundness float64
		Tokens    map[string]string
	}
	if err := json.Unmarshal([]byte(l.Text), &doc); err != nil || doc.Roundness != 1.3 || doc.Tokens["block-radius"] != "" {
		t.Fatalf("juce's corners are its roundness: %s %v", l.Text, err)
	}
	for _, scheme := range []string{"light", "dark"} {
		if lg, xl := l.Tokens[scheme]["--border-radius-lg"], l.Tokens[scheme]["--border-radius-xl"]; lg != "18.2px" || xl != "26px" {
			t.Fatalf("%s: a block of juce has 18.2px corners and a panel 26px: %s %s", scheme, lg, xl)
		}
	}
	if strings.Count(l.CSS, "--deck-corner-block: calc(1.1375rem * var(--mantine-scale));") != 1 ||
		strings.Count(l.CSS, "--deck-corner-panel: calc(1.625rem * var(--mantine-scale));") != 1 || strings.Contains(l.CSS, "--deck-block-radius") {
		t.Fatalf("the CSS of juce gives the client the corners once for both schemes, by role: %s", l.CSS)
	}
}

// TestAThemeGivesItsTokensAsValues: theme_get gives a theme's tokens by scheme under MCP Apps' names, the accent, radii,
// colors and type scale resolved to the values its CSS sets; a token the theme does not set has the catalog's default.
func TestAThemeGivesItsTokensAsValues(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	var pal struct{ Colors map[string][]string }
	if err := json.Unmarshal(schemas.Palette, &pal); err != nil {
		t.Fatal(err)
	}
	type want struct{ scheme, token, value string }
	check := func(l themeLook, wants []want) {
		t.Helper()
		if len(l.Tokens["light"]) < 70 || len(l.Tokens["dark"]) != len(l.Tokens["light"]) {
			t.Fatalf("%s gives every standard token in both schemes: %v", l.Name, l.Tokens)
		}
		for _, w := range wants {
			if got := l.Tokens[w.scheme][w.token]; got != w.value {
				t.Errorf("%s: %s %s is %q, not %q", l.Name, w.scheme, w.token, got, w.value)
			}
		}
	}

	var juce themeLook
	e.Must("deck.theme_get", map[string]any{"name": "juce"}, &juce)
	for _, css := range []string{"--mantine-color-text: #0e1116;", "--mantine-color-dimmed: #5b6470;", "--deck-corner-block: calc(1.1375rem * var(--mantine-scale));",
		"--deck-corner-panel: calc(1.625rem * var(--mantine-scale));", "--deck-ring: 0 0 0 1px rgb(20 40 70 / 0.05);"} {
		if !strings.Contains(juce.CSS, css) {
			t.Fatalf("the CSS of juce sets %q: %s", css, juce.CSS)
		}
	}
	check(juce, []want{
		{"light", "--color-text-primary", "#0e1116"},
		{"light", "--color-text-secondary", "#5b6470"},
		{"light", "--color-border-primary", "#e7e9ee"},
		{"dark", "--color-background-ghost", "#ffffff0f"},
		{"dark", "--shadow-md", "0 10px 40px -20px rgb(0 0 0 / 0.8)"},
		{"light", "--color-ring-primary", pal.Colors["coral"][6]},
		{"dark", "--color-ring-primary", pal.Colors["coral"][6]},
		{"light", "--border-radius-md", "10.4px"},
		{"light", "--border-radius-lg", "18.2px"},
		{"dark", "--border-radius-xl", "26px"},
		{"light", "--font-sans", `"Helvetica Neue", Helvetica, Arial, system-ui, -apple-system, sans-serif`},
		// The sizes of text and headings are the catalog's scales.
		{"light", "--font-text-sm-size", "0.875rem"},
		{"light", "--font-heading-md-size", "1.25rem"},
		{"dark", "--font-heading-lg-size", "1.5rem"},
		{"light", "--font-heading-xl-size", "2rem"},
		// juce sets no body: the catalog's default, light and dark.
		{"light", "--color-background-primary", "#ffffff"},
		{"dark", "--color-background-primary", pal.Colors["dark"][7]},
	})

	e.Must("deck.theme_save", map[string]any{"name": "slate", "text": `{"version": 1, "title": {"en": "Slate"}, "mood": "m",
		"accent": "blue", "roundness": 0.5, "font": {"text": "Georgia, serif"}, "light": {"text": "#111111", "dimmed": "#555555", "body": "var(--color-gray-0)"}}`}, nil)
	var slate themeLook
	e.Must("deck.theme_get", map[string]any{"name": "slate"}, &slate)
	if len(slate.Problems) > 0 || !strings.Contains(slate.CSS, "--mantine-color-body: var(--mantine-color-gray-0);") {
		t.Fatalf("slate is worn whole: %+v", slate)
	}
	check(slate, []want{
		{"light", "--color-text-primary", "#111111"},
		{"light", "--color-text-secondary", "#555555"},
		{"light", "--color-background-primary", pal.Colors["gray"][0]},
		{"light", "--color-text-inverse", pal.Colors["gray"][0]},
		{"light", "--color-ring-primary", pal.Colors["blue"][6]},
		{"light", "--color-background-info", pal.Colors["blue"][6] + "1a"},
		{"dark", "--color-text-info", pal.Colors["blue"][4]},
		{"light", "--border-radius-xs", "1px"},
		{"light", "--border-radius-md", "4px"},
		{"light", "--border-radius-lg", "7px"},
		{"dark", "--border-radius-xl", "10px"},
		{"light", "--font-sans", "Georgia, serif"},
		// slate sets no dark scheme of its own and no mono font: the catalog's defaults.
		{"dark", "--color-text-primary", pal.Colors["dark"][0]},
		{"dark", "--font-mono", `ui-monospace, "SF Mono", Menlo, Consolas, monospace`},
	})
}

// frostBefore is a theme a deck before format 18 stored: glass CSS on the dialog and the tabs, and an island.
const frostBefore = `{"version": 1, "title": {"en": "Frost"}, "mood": "m",
  "light": {"island": "#ffffff", "dimmed": "#4b5563"},
  "parts": {"island": {"radius": "18px"}, "button": {"radius": "xl"}},
  "css": ".root { --theme-bg: rgb(255 255 255 / 0.8); --theme-sheen: linear-gradient(160deg, white, transparent); }\n.dark { --theme-bg: rgb(30 30 36 / 0.9); }\n.dialog, .tabs { background: var(--theme-sheen), var(--theme-bg); -webkit-backdrop-filter: blur(20px) saturate(180%); backdrop-filter: blur(20px) saturate(180%); box-shadow: 0 0 0 1px rgb(0 0 0 / 0.1); border-radius: 16px; }\n.tab[data-active] { color: var(--accent); }"}`

// TestAStoredThemeBecomesMaterials: a stored theme of before format 18 reads back with its surfaces as materials
// of its tokens and island as panel; surface CSS or island is refused on save with the reason (SCR-028, ADR-031).
func TestAStoredThemeBecomesMaterials(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithHome(t.TempDir()))
	// A theme of glass a deck before format 18 stored.
	e.PlantRevision("", "themes/frost.json", frostBefore)
	// A base a deck before format 18 left.
	e.Rewind(101)
	e = e.Restart()
	var l themeLook
	e.Must("deck.theme_get", map[string]any{"name": "frost"}, &l)
	var doc struct {
		Tokens, Light, Dark map[string]string
		Parts               map[string]map[string]string
		CSS                 string
	}
	if err := json.Unmarshal([]byte(l.Text), &doc); err != nil {
		t.Fatal(err)
	}
	if len(l.Problems) > 0 {
		t.Fatalf("the raised theme passes today's checks: %v\n%s", l.Problems, l.Text)
	}
	// The shadows and corners of the surfaces are the recipe and the roundness since the levels.
	want := map[string]string{"tabs-blur": "20px", "shadow-color": "rgb(0 0 0 / 0.1)", "shadow-spread": "0.25px"}
	for k, v := range want {
		if doc.Tokens[k] != v {
			t.Fatalf("tokens.%s is %q, not %q: %s", k, doc.Tokens[k], v, l.Text)
		}
	}
	if doc.Light["panel"] != "#ffffff" || doc.Light["island"] != "" || doc.Light["dialog"] != "rgb(255 255 255 / 0.8)" ||
		doc.Dark["dialog"] != "rgb(30 30 36 / 0.9)" || doc.Dark["tabs"] != "rgb(30 30 36 / 0.9)" {
		t.Fatalf("the fills by scheme and panel for island: %v %v", doc.Light, doc.Dark)
	}
	if doc.Parts["island"] != nil || doc.Parts["button"]["radius"] != "xl" {
		t.Fatalf("the part island is gone, a control keeps its part: %v", doc.Parts)
	}
	for _, gone := range []string{"background", "backdrop-filter", "box-shadow", "border-radius", "gradient", "blur", "island"} {
		if strings.Contains(doc.CSS, gone) {
			t.Fatalf("no %s in the CSS of the raised theme: %s", gone, doc.CSS)
		}
	}
	if !strings.Contains(doc.CSS, ".tab[data-active]") || !strings.Contains(l.CSS, "--deck-tabs-blur: 20px;") || strings.Contains(l.Text, "dialog-blur") || !strings.Contains(l.CSS, "--deck-corner-panel: calc(1.25rem * var(--mantine-scale));") {
		t.Fatalf("the text of the theme stays and the client gets the materials: %s\n%s", doc.CSS, l.CSS)
	}

	refused := map[string]string{
		"no backdrop-filter in a theme":   `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".popover { backdrop-filter: saturate(2) }"}`,
		"no blur() in the CSS":            `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".button { filter: blur(2px) }"}`,
		"no linear-gradient() in the CSS": `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".h2 { color: red; background-image: linear-gradient(red, blue) }"}`,
		"no background on .dialog":        `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".dark .dialog { background: #000000 }"}`,
		"no border-radius on .panel":      `{"version": 1, "title": {"en": "X"}, "mood": "m", "css": ".panel { border-radius: 4px }"}`,
		"island is the token panel now":   `{"version": 1, "title": {"en": "X"}, "mood": "m", "light": {"island": "#ffffff"}}`,
		"deck draws the island black":     `{"version": 1, "title": {"en": "X"}, "mood": "m", "parts": {"island": {"radius": "8px"}}}`,
		"tabs.background is the material": `{"version": 1, "title": {"en": "X"}, "mood": "m", "parts": {"tabs": {"background": "#ffffff"}}}`,
	}
	for want, text := range refused {
		e.Refused("deck.theme_save", map[string]any{"name": "x", "text": text}, 422, want)
	}
	// The lines of parts that are surfaces now point at the fills, never at a token the catalog took out.
	var c struct{ Problems []string }
	e.Must("deck.theme_check", map[string]any{"text": `{"version": 1, "title": {"en": "X"}, "mood": "m",
		"parts": {"card": {"radius": "8px"}, "tile": {"shadow": "none"}, "dialog": {"radius": "8px"}, "tabs": {"radius": "8px", "shadow": "none"}}}`}, &c)
	said := strings.Join(c.Problems, " | ")
	if len(c.Problems) != 5 || !strings.Contains(said, "set its fill in tokens (block)") || !strings.Contains(said, "set the fill in tokens (tabs)") {
		t.Fatalf("the parts of surfaces are said with their fills: %v", c.Problems)
	}
	for _, gone := range []string{"block-radius", "block-shadow", "tile-radius", "tile-shadow", "dialog-radius", "dialog-shadow", "tabs-radius", "tabs-shadow"} {
		if strings.Contains(said, gone) {
			t.Fatalf("a line names %s, a token taken out: %s", gone, said)
		}
	}
	// A theme a model wrote with island before the update: worn without it, and said.
	e.PlantRevision("", "themes/frost.json", `{"version": 1, "title": {"en": "Frost"}, "mood": "m", "light": {"island": "#ffffff"}}`)
	e.Must("deck.theme_get", map[string]any{"name": "frost"}, &l)
	if len(l.Problems) != 1 || !strings.Contains(l.Problems[0], "island is the token panel now") || strings.Contains(l.CSS, "--deck-island:") {
		t.Fatalf("a theme with island is read with a warning and worn without it: %+v", l)
	}
}

// TestRemovingTheOwnersCopyOfAShippedThemeBringsItBack: a shipped theme the owner changed, not in use, can be removed,
// which brings back the one deck ships; the shipped one alone stands its Remove greyed. spec: SCR-045, SCR-028, DSCR-024
func TestRemovingTheOwnersCopyOfAShippedThemeBringsItBack(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m", "tokens": {"tile-shade": "none", "tile": "#1b1b21"}}`}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "paper"}, nil)
	remove := func() (own bool, greyed string) {
		var list []struct {
			Name    string
			Own     bool
			Actions []map[string]any
		}
		e.Must("deck.themes_list", map[string]any{}, &list)
		for _, th := range list {
			if th.Name == "juce" {
				for _, a := range th.Actions {
					if a["verb"] == "remove" {
						g, _ := a["greyed"].(string)
						return th.Own, g
					}
				}
			}
		}
		t.Fatalf("juce has a Remove: %+v", list)
		return false, ""
	}
	if own, g := remove(); own || g != "deck ships this theme" {
		t.Fatalf("the shipped juce stands its Remove greyed with why: own %v, %q", own, g)
	}
	e.Must("deck.theme_save", map[string]any{"name": "juce", "roundness": 0}, nil)
	if own, g := remove(); !own || g != "" {
		t.Fatalf("the owner's juce, not in use, can be removed: own %v, greyed %q", own, g)
	}
	var out struct{ Note string }
	e.Must("deck.theme_delete", map[string]any{"name": "juce"}, &out)
	var juce struct{ Text string }
	e.Must("deck.theme_get", map[string]any{"name": "juce"}, &juce)
	if out.Note != "the shipped juce is back" || !strings.Contains(juce.Text, `"roundness": 1.3`) {
		t.Fatalf("removing it brings the shipped juce back: %+v %s", out, juce.Text)
	}
}
