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

// TestLookUploadsAWallpaperAndOffersDeki: Look opens a dialog that uploads the theme's backdrop, and its chat buttons
// open a new topic with their text waiting, not sent. spec: SCR-028, SCR-007, SCR-038
func TestLookUploadsAWallpaperAndOffersDeki(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	var look *harness.Tab
	for _, tab := range e.Read("", "settings", map[string]any{"tab": "Look"}).Tabs() {
		if tab.Key == "Look" {
			look = tab
		}
	}
	if look == nil || len(look.Blocks) == 0 || look.Blocks[0].Kind != "appearance" {
		t.Fatalf("Look has its appearance: %+v", look)
	}
	acts := look.Blocks[0].Actions()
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
	if up["screen"] != "settings" || params["dialog"] != "wallpaper" {
		t.Fatalf("Upload a wallpaper opens its dialog: %+v", up)
	}
	dialog := e.View("", "settings", map[string]any{"tab": "Look", "dialog": "wallpaper"})
	forms := slices.DeleteFunc(dialog.Kind("form"), func(b *harness.Block) bool { return b.In["dialog"] != "wallpaper" })
	var form struct {
		Commands []struct {
			Name  string
			Order []string
		}
		Fixed map[string]any
	}
	if len(forms) == 1 {
		_ = json.Unmarshal(forms[0].Data["value"], &form)
	}
	if len(form.Commands) != 1 || form.Commands[0].Name != "deck.theme_image_set" || form.Fixed["slot"] != "backdrop" ||
		!slices.Contains(form.Commands[0].Order, "file") || slices.Contains(form.Commands[0].Order, "slot") || form.Fixed["theme"] != nil {
		t.Fatalf("the dialog's form sets the theme's backdrop from a file the owner picks: %+v", form)
	}
	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m", "tokens": {"tile-shade": "none", "tile": "#1b1b21"}}`}, nil)
	// The form uploads the picture to the master, then sends the file with the fixed fields and no theme.
	id := e.Upload("", "wall.png", "image/png", harness.Solid(color.RGBA{30, 40, 60, 255}))
	in := map[string]any{"file": fmt.Sprint(id)}
	for k, v := range form.Fixed {
		in[k] = v
	}
	e.Must(form.Commands[0].Name, in, nil)
	var l, other themeLook
	e.Must("deck.theme_get", nil, &l)
	e.Must("deck.theme_get", map[string]any{"name": "paper"}, &other)
	if back := l.Images["backdrop"]; l.Name == "paper" || !strings.HasPrefix(back.Light, "/api/files/") || other.Images["backdrop"].Light != "" {
		t.Fatalf("the upload with no theme is the backdrop of the theme in use alone: %s %+v, paper %+v", l.Name, l.Images, other.Images)
	}
}
