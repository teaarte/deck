package owner

import (
	"encoding/json"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestLookUploadsAWallpaperAndOffersDeki: Look uploads the theme's backdrop by the browser's picker, and its chat
// buttons open a new topic with their text waiting, not sent. spec: SCR-028, SCR-007, SCR-038
func TestLookUploadsAWallpaperAndOffersDeki(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	var look *harness.Tab
	for _, tab := range e.Read("", "settings", map[string]any{"tab": "Look"}).Tabs() {
		if tab.Key == "Look" {
			look = tab
		}
	}
	if look == nil {
		t.Fatal("Settings has the tab Look")
	}
	var acts []map[string]any
	for _, b := range look.Blocks {
		var some []map[string]any
		if b.Kind == "actions" && json.Unmarshal(b.Data["value"], &some) == nil {
			acts = append(acts, some...)
		}
	}
	by := func(label string) map[string]any {
		i := slices.IndexFunc(acts, func(a map[string]any) bool { return a["label"] == label })
		if i < 0 {
			t.Fatalf("Look has the button %q: %+v", label, acts)
		}
		return acts[i]
	}
	for label, draft := range map[string]string{
		"Edit the mascot":                        "Change your look, the mascot of deck, in all six states: ",
		"Create a new theme":                     "Create a new theme of deck: ",
		"Draw a wallpaper":                       "Draw a wallpaper for the theme in use: ",
		"Draw the missing covers for this theme": "Draw the covers the modules lack in the theme in use.",
	} {
		if a := by(label); a["chat"] != true || a["command"] != nil || a["draft"] != draft {
			t.Fatalf("%q opens the chat with its text waiting, not sent: %+v", label, a)
		}
	}
	up := by("Upload a wallpaper")
	params, _ := up["params"].(map[string]any)
	if up["command"] != "deck.theme_image_set" || up["browser"] != "picture" || up["screen"] != nil || len(params) != 1 || params["slot"] != "backdrop" {
		t.Fatalf("Upload a wallpaper sets the backdrop from the browser's picker, with no form: %+v", up)
	}
	for _, f := range e.View("", "settings", map[string]any{"tab": "Look", "dialog": "wallpaper"}).Kind("form") {
		if f.In["dialog"] == "wallpaper" || strings.Contains(string(f.Data["value"]), "theme_image_set") {
			t.Fatalf("Look has no form of a wallpaper: %v", f.In)
		}
	}
	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m", "tokens": {"tile-shade": "none", "tile": "#1b1b21"}}`}, nil)
	light := e.Upload("", "light.png", "image/png", harness.Solid(color.RGBA{230, 220, 200, 255}))
	e.Must("deck.theme_image_set", map[string]any{"slot": "backdrop", "scheme": "light", "file": fmt.Sprint(light)}, nil)
	// The browser's step uploads the picture to the master, then calls the button with its file and the device's scheme.
	id := e.Upload("", "wall.png", "image/png", harness.Solid(color.RGBA{30, 40, 60, 255}))
	in := map[string]any{"file": fmt.Sprint(id), "scheme": "dark"}
	for k, v := range params {
		in[k] = v
	}
	e.Must(up["command"].(string), in, nil)
	var l, other themeLook
	e.Must("deck.theme_get", nil, &l)
	e.Must("deck.theme_get", map[string]any{"name": "paper"}, &other)
	if back := l.Images["backdrop"]; l.Name == "paper" || !strings.HasPrefix(back.Dark, "/api/files/") || back.Light == back.Dark || other.Images["backdrop"].Dark != "" {
		t.Fatalf("the upload is the backdrop of the theme in use alone, for the device's scheme: %s %+v, paper %+v", l.Name, l.Images, other.Images)
	}
}

// TestTheLookIsDecksScreen: Look is deck's screen of pickers, themes and pushes with the browser's step named; the
// look is kept for each device, so one device's change leaves another's. spec: SCR-028, DSCR-024, DWEB-004
func TestTheLookIsDecksScreen(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m", "accent": "grape", "tokens": {"tile-shade": "none", "tile": "#1b1b21"}}`}, nil)
	view := e.Read("", "settings", map[string]any{"tab": "Look"})
	look, themes := view.Find("Look"), e.Read("", "settings", map[string]any{"tab": "Look", "dialog": "themes"}).Find("Theme")
	if look == nil || themes == nil {
		t.Fatalf("Look has the table of the look and the dialog of themes: %v", view.Paths())
	}
	var names []string
	for _, r := range look.Rows() {
		params, _ := r.Actions[0]["params"].(map[string]any)
		name := fmt.Sprint(params["name"])
		names = append(names, name)
		want := "deck.look_set"
		if name == "language" {
			want = "deck.setting_set"
		}
		if len(r.Actions) != 1 || r.Actions[0]["command"] != want || r.Actions[0]["input"] != "value" || r.Actions[0]["options"] == nil {
			t.Fatalf("each part of the look is picked by one button of deck: %s %+v", name, r.Actions)
		}
	}
	if strings.Join(names, " ") != "language scheme accent density font mascot motion" {
		t.Fatalf("the table holds the language and the six parts of the device's look: %v", names)
	}
	uses := map[string]int{}
	for _, it := range themes.Items() {
		for _, a := range it.Actions {
			if a["command"] == "deck.theme_use" && a["greyed"] == nil {
				uses[it.Title]++
			}
		}
	}
	if len(themes.Items()) != 2 || uses["Paper"] != 1 || uses["Juce"] != 0 {
		t.Fatalf("each theme is listed, the one not in use with its button: %+v %v", themes.Items(), uses)
	}
	devices := e.Read("", "settings", map[string]any{"tab": "Devices"}).Find("Devices")
	if devices == nil || len(devices.Rows()) != 1 {
		t.Fatalf("the devices list this device: %+v", devices)
	}
	on := devices.Rows()[0].Actions
	if len(on) == 0 || on[0]["command"] != "deck.push_subscribe" || on[0]["browser"] != "push_on" || on[0]["primary"] != true {
		t.Fatalf("this device gets pushes by its row's main button with the browser's step: %+v", on)
	}

	part := func(c interface{ Must(string, any, any) }, name string) lookPart {
		var parts []lookPart
		c.Must("deck.look_list", nil, &parts)
		i := slices.IndexFunc(parts, func(p lookPart) bool { return p.Name == name })
		if i < 0 {
			t.Fatalf("no part %s of the look: %+v", name, parts)
		}
		return parts[i]
	}
	owner, phone := e, e.Device("phone")
	owner.Must("deck.look_set", map[string]any{"name": "accent", "value": "teal"}, nil)
	phone.Must("deck.look_set", map[string]any{"name": "density", "value": "compact"}, nil)
	if a, d := part(owner, "accent"), part(owner, "density"); a.Value != "teal" || !a.Own || d.Value != "default" || d.Own {
		t.Fatalf("the owner's browser keeps its own accent and not the phone's density: %+v %+v", a, d)
	}
	if a, d := part(phone, "accent"), part(phone, "density"); a.Value != "coral" || a.Own || d.Value != "compact" || !d.Own {
		t.Fatalf("the phone keeps its own density and not the browser's accent: %+v %+v", a, d)
	}
	phone.Must("deck.theme_use", map[string]any{"name": "paper"}, nil)
	if a, b := part(phone, "accent"), part(owner, "accent"); a.Value != "grape" || b.Value != "teal" {
		t.Fatalf("a theme put on from the phone gives the phone its accent, not the browser: %+v %+v", a, b)
	}
	var got struct {
		Name string
		Use  *struct {
			Command string
			Params  map[string]any
		}
	}
	owner.Must("deck.theme_get", map[string]any{"scheme": "dark"}, &got)
	if got.Name != "paper" || got.Use == nil || got.Use.Command != "deck.theme_use" || got.Use.Params["scheme"] != "dark" {
		t.Fatalf("a theme previewed in a scheme has its button Use with that scheme, the theme in use too: %+v %+v", got, got.Use)
	}
	owner.Refused("deck.theme_get", map[string]any{"scheme": "sepia"}, 422, "scheme")
	owner.Must("deck.theme_use", map[string]any{"name": "paper", "scheme": "dark"}, nil)
	if sc, a, p := part(owner, "scheme"), part(owner, "accent"), part(phone, "scheme"); sc.Value != "dark" || !sc.Own || a.Value != "teal" || p.Own {
		t.Fatalf("Use with a scheme keeps it on the calling device alone, a theme already in use leaves its accent: %+v %+v %+v", sc, a, p)
	}
	owner.Refused("deck.look_set", map[string]any{"name": "font", "value": "huge"}, 422, "font is one of small, default, large")
}

// lookPart is a part of the look as deck.look_list gives it.
type lookPart struct {
	Name, Value string
	Own         bool
}
