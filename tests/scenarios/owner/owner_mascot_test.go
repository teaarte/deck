package owner

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// picture is a PNG of a width and height.
func picture(w, h int) string {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return b.String()
}

type mascot struct {
	Name   string
	Frames map[string]string
}

// TestTheMascotIsASettingOfItsOwn: the mascot is Deki with no frames until the owner names it and gives six square
// frames of one type and size; the rename names the master in the menu, its project and rights as they were.
func TestTheMascotIsASettingOfItsOwn(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	var m mascot
	e.Must("deck.mascot_get", map[string]any{}, &m)
	if m.Name != "Deki" || m.Frames != nil {
		t.Fatalf("a fresh deck's mascot is Deki with no frames: %+v", m)
	}
	_, rightsBefore := e.Call("deck.rights_list", map[string]any{"project": "master"})
	states := []string{"idle", "thinking", "working", "waiting", "done", "error"}
	frames := map[string]any{}
	for _, st := range states {
		frames[st] = fmt.Sprint(e.Upload("master", st+".png", "image/png", picture(64, 64)))
	}
	with := func(name string, change map[string]any) map[string]any {
		in := map[string]any{"name": name}
		for k, v := range frames {
			in[k] = v
		}
		for k, v := range change {
			if v == nil {
				delete(in, k)
			} else {
				in[k] = v
			}
		}
		return in
	}
	e.Refused("deck.mascot_set", with("Bat", map[string]any{"error": nil}), 422, "missing: error")
	e.Refused("deck.mascot_set", with("Bat", map[string]any{"done": fmt.Sprint(e.Upload("master", "big.png", "image/png", picture(80, 80)))}),
		422, "all six are one picture type of one size")
	e.Refused("deck.mascot_set", with("Bat", map[string]any{"waiting": fmt.Sprint(e.Upload("master", "note.png", "image/png", "not a picture"))}),
		422, "is not a picture")
	e.Refused("deck.mascot_set", with("Bat", map[string]any{"idle": fmt.Sprint(e.Upload("master", "wide.png", "image/png", picture(64, 48)))}),
		422, "not a square")
	e.Must("deck.mascot_get", map[string]any{}, &m)
	if m.Name != "Deki" || m.Frames != nil {
		t.Fatalf("a refused mascot_set changes nothing: %+v", m)
	}

	e.Must("deck.mascot_set", with("Bat", nil), nil)
	m = mascot{}
	e.Must("deck.mascot_get", map[string]any{}, &m)
	if m.Name != "Bat" || len(m.Frames) != 6 {
		t.Fatalf("the mascot reads back its name and six frames: %+v", m)
	}
	for _, st := range states {
		if !strings.HasPrefix(m.Frames[st], "/api/files/") {
			t.Fatalf("the frame of %s: %+v", st, m.Frames)
		}
		if code, body := e.Do("GET", m.Frames[st], nil); code != 200 || string(body) != picture(64, 64) {
			t.Fatalf("the client reads the frame of %s: %d", st, code)
		}
	}
	var menu struct {
		Master struct{ Project, Title string }
	}
	e.Must("deck.menu_get", map[string]any{}, &menu)
	if menu.Master.Title != "Bat" || menu.Master.Project != "master" {
		t.Fatalf("the rename names the master in the menu, its project as it was: %+v", menu.Master)
	}
	if _, rightsAfter := e.Call("deck.rights_list", map[string]any{"project": "master"}); !bytes.Equal(rightsBefore, rightsAfter) {
		t.Fatalf("the master's rights stay as they were:\n%s\n%s", rightsBefore, rightsAfter)
	}

	e.Refused("deck.mascot_set", map[string]any{"reset": true, "name": "Owl"}, 422, "reset goes alone")
	m = mascot{}
	e.Must("deck.mascot_set", map[string]any{"reset": true}, &m)
	if m.Name != "Deki" || m.Frames != nil {
		t.Fatalf("reset makes the mascot today's Deki again: %+v", m)
	}
	e.Must("deck.menu_get", map[string]any{}, &menu)
	if menu.Master.Title != "Deki" {
		t.Fatalf("after reset the menu names the master Deki: %+v", menu.Master)
	}
}
