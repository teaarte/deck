package owner

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestModulesThemesAndTokensAreEntityCards: spec: SCR-045, DSCR-040, SCR-025, SCR-028. Modules, themes and tokens
// rename, turn off and remove from their cards; what one cannot do stands greyed with why.
func TestModulesThemesAndTokensAreEntityCards(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.FilesManifest())
	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m", "tokens": {"tile-shade": "none", "tile": "#1b1b21"}}`}, nil)
	id, raw := e.Token("terminal", "deck.projects_list")

	// cards are the items of a block of a tab of Settings, which is drawn in the entity look.
	cards := func(tab, block string) []harness.ListItem {
		t.Helper()
		b := e.Read("", "settings", settingsAt(tab)).Find(block)
		if b == nil {
			return nil
		}
		if b.Fields["entity"] != true {
			t.Fatalf("%s of %s is drawn in the entity look: %+v", block, tab, b.Fields)
		}
		return b.Items()
	}
	card := func(tab, block, title string) harness.ListItem {
		t.Helper()
		items := cards(tab, block)
		i := slices.IndexFunc(items, func(it harness.ListItem) bool { return it.Title == title })
		if i < 0 {
			t.Fatalf("%s holds the card %s: %+v", block, title, items)
		}
		return items[i]
	}
	// roles are the slots of a card's buttons past its main one, which comes first.
	roles := func(it harness.ListItem) []string {
		t.Helper()
		var out []string
		for j, a := range it.Actions {
			if a["primary"] == true && j > 0 {
				t.Fatalf("the main button of %s comes first: %+v", it.Title, it.Actions)
			}
			if r := harness.EntitySlot(a["verb"]); r != "" {
				out = append(out, r)
			}
		}
		return out
	}
	press := func(it harness.ListItem, verb string, typed any) {
		t.Helper()
		a := harness.Verb(t, it.Actions, verb)
		if a["greyed"] != nil {
			t.Fatalf("%s of %s can be pressed: %+v", verb, it.Title, a)
		}
		if in, _ := a["input"].(string); in != "" {
			ps, _ := a["params"].(map[string]any)
			ps = maps.Clone(ps)
			ps[in] = typed
			a = maps.Clone(a)
			a["params"] = ps
		}
		if code, out := e.Press(a); code != 200 {
			t.Fatalf("%s of %s goes through: %d %s", verb, it.Title, code, out)
		}
	}
	whole := []string{"rename", "off", "remove"}
	e.Refused("deck.project_rename", map[string]any{"project": "notes", "title": " "}, 422, "needs a name")
	e.Refused("deck.theme_rename", map[string]any{"name": "paper", "title": ""}, 422, "needs a name")
	e.Refused("deck.token_rename", map[string]any{"token": id, "name": ""}, 422, "needs a name")
	e.Refused("deck.token_switch", map[string]any{"token": id + 1, "off": true}, 404, "no active token")

	// A module: renamed, turned off and on, removed from its card.
	m := cards("Modules", "Modules")[0]
	if m.Actions[0]["verb"] != "open" || !slices.Equal(roles(m), whole) {
		t.Fatalf("a module's card opens its settings and holds rename, off and remove: %+v", m.Actions)
	}
	press(m, "rename", "My notes")
	var ps []struct {
		Name, Title string
		Paused      bool
	}
	e.Must("deck.projects_list", map[string]any{"project": "notes"}, &ps)
	if len(ps) != 1 || ps[0].Name != "notes" || ps[0].Title != "My notes" {
		t.Fatalf("a module renamed keeps its name: %+v", ps)
	}
	press(card("Modules", "Modules", "My notes"), "turn_off", nil)
	e.Must("deck.projects_list", map[string]any{"project": "notes"}, &ps)
	if !ps[0].Paused {
		t.Fatalf("a module turned off from its card is off: %+v", ps)
	}
	m = card("Modules", "Modules", "My notes")
	if harness.Verb(t, m.Actions, "turn_on") == nil || !slices.Equal(roles(m), whole) {
		t.Fatalf("a module turned off is turned on where it was turned off: %+v", m.Actions)
	}
	press(m, "turn_on", nil)
	e.Must("deck.projects_list", map[string]any{"project": "notes"}, &ps)
	if ps[0].Paused {
		t.Fatalf("a module turned on runs again: %+v", ps)
	}
	press(card("Modules", "Modules", "My notes"), "remove", nil)
	if left := cards("Modules", "Modules"); len(left) != 0 {
		t.Fatalf("a module removed from its card is gone: %+v", left)
	}

	// Themes: the one in use and the shipped one cannot be turned off or removed, and say why.
	greyed := func(it harness.ListItem, verb, why string) {
		t.Helper()
		if g, _ := harness.Verb(t, it.Actions, verb)["greyed"].(string); !strings.Contains(g, why) {
			t.Fatalf("%s of %s stands greyed with why: %+v", verb, it.Title, it.Actions)
		}
	}
	juce, paper := card("Look/themes", "Theme", "Juce"), card("Look/themes", "Theme", "Paper")
	greyed(juce, "turn_off", "in use")
	greyed(juce, "remove", "in use")
	if !slices.Equal(roles(juce), whole) || !slices.Equal(roles(paper), whole) || paper.Actions[0]["primary"] != true || paper.Actions[0]["verb"] != "wear" {
		t.Fatalf("a theme's card is worn by its main button and holds rename, off and remove: %+v %+v", juce.Actions, paper.Actions)
	}
	press(paper, "rename", "Sheet")
	var themes []struct{ Name, Title string }
	e.Must("deck.themes_list", nil, &themes)
	if i := slices.IndexFunc(themes, func(x struct{ Name, Title string }) bool { return x.Name == "paper" }); i < 0 || themes[i].Title != "Sheet" {
		t.Fatalf("a theme renamed keeps its name: %+v", themes)
	}
	press(card("Look/themes", "Theme", "Sheet"), "turn_off", nil)
	if slices.ContainsFunc(cards("Look/themes", "Theme"), func(it harness.ListItem) bool { return it.Title == "Sheet" }) {
		t.Fatal("a theme turned off leaves Look's themes to wear")
	}
	e.Refused("deck.theme_use", map[string]any{"name": "paper"}, 409, "turned the theme paper off")
	press(card("Look/themes", "Themes turned off", "Sheet"), "turn_on", nil)
	e.Must("deck.theme_use", map[string]any{"name": "paper"}, nil)
	greyed(card("Look/themes", "Theme", "Juce"), "turn_off", "deck ships")
	greyed(card("Look/themes", "Theme", "Sheet"), "remove", "in use")
	e.Refused("deck.theme_switch", map[string]any{"name": "juce", "off": true}, 409, "deck ships the theme juce")
	e.Refused("deck.theme_switch", map[string]any{"name": "paper", "off": true}, 409, "the theme paper is in use")
	e.Must("deck.theme_use", map[string]any{"name": "juce"}, nil)
	press(card("Look/themes", "Theme", "Sheet"), "remove", nil)
	if slices.ContainsFunc(cards("Look/themes", "Theme"), func(it harness.ListItem) bool { return it.Title == "Sheet" }) {
		t.Fatal("a theme removed from its card is gone")
	}

	// A token: renamed, turned off so its calls are refused until it is turned on.
	tok := card("Tokens", "Automation tokens", "terminal")
	if tok.Actions[0]["verb"] != "trust" || tok.Actions[0]["primary"] != true || !slices.Equal(roles(tok), whole) {
		t.Fatalf("a token's card is trusted by its main button and holds rename, off and remove: %+v", tok.Actions)
	}
	press(tok, "rename", "Shortcuts")
	press(card("Tokens", "Automation tokens", "Shortcuts"), "turn_off", nil)
	if code, out := e.As(raw).Call("deck.projects_list", nil); code != 401 {
		t.Fatalf("a token turned off is refused as a revoked one is: %d %s", code, out)
	}
	press(card("Tokens", "Automation tokens", "Shortcuts"), "turn_on", nil)
	if code, out := e.As(raw).Call("deck.projects_list", nil); code != 200 {
		t.Fatalf("a token turned on calls again: %d %s", code, out)
	}
	var list []struct {
		ID   int64
		Name string
	}
	e.Must("deck.tokens_list", nil, &list)
	if len(list) != 1 || list[0].ID != id || list[0].Name != "Shortcuts" {
		t.Fatalf("a token renamed is the same token: %+v", list)
	}
	press(card("Tokens", "Automation tokens", "Shortcuts"), "revoke", nil)
	if code, _ := e.As(raw).Call("deck.projects_list", nil); code != 401 {
		t.Fatalf("a token removed from its card calls no more: %d", code)
	}
}

// settingsAt is the place of Settings a tab names, or a tab and its dialog as "tab/dialog".
func settingsAt(place string) map[string]any {
	tab, dialog, ok := strings.Cut(place, "/")
	if !ok {
		return map[string]any{"tab": tab}
	}
	return map[string]any{"tab": tab, "dialog": dialog}
}

// TestAModuleThatNeedsAnUpdateSaysSoOnRename: a module whose manifest reads with a warning is not renamed, and the
// refusal says why in the owner's words, the warning under it. spec: SCR-045
func TestAModuleThatNeedsAnUpdateSaysSoOnRename(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("work", harness.BoardManifest)
	face := strings.Replace(harness.BoardManifest, `{"type": "list", "title": "Tasks",`, `{"type": "list", "title": "Tasks", "icon": "deki",`, 1)
	if face == harness.BoardManifest {
		t.Fatal("the fixture lost its place")
	}
	// A manifest an older deck saved before the icon deki was deck's own.
	e.PlantRevision("work", "manifest.json", face)
	code, out := e.Call("deck.project_rename", map[string]any{"project": "work", "title": "Tasks"})
	text := string(out)
	if code != 422 || !strings.Contains(text, "needs an update by its author before it can be renamed") || !strings.Contains(text, "only on deck's own screens") ||
		strings.Index(text, "needs an update") > strings.Index(text, "only on deck's own screens") {
		t.Fatalf("the rename says the module needs its update first, the warning after: %d %s", code, out)
	}
}
