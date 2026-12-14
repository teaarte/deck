package owner

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	deckhome "deck2/internal/home"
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
	// The rights stay; only the name they stand under follows the mascot's.
	_, rightsAfter := e.Call("deck.rights_list", map[string]any{"project": "master"})
	if !bytes.Contains(rightsAfter, []byte(`"module":"Bat"`)) ||
		!bytes.Equal(bytes.ReplaceAll(rightsBefore, []byte(`"module":"Deki"`), []byte(`"module":"Bat"`)), rightsAfter) {
		t.Fatalf("the master's rights stay as they were, under its new name:\n%s\n%s", rightsBefore, rightsAfter)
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

// TestAMascotFrameIsKeptAsItWasChecked: a frame rewritten while mascot_set runs is kept as the bytes it checked, so
// the frame the client reads is always a picture.
func TestAMascotFrameIsKeptAsItWasChecked(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	in := map[string]any{"name": "Bat"}
	for _, st := range []string{"idle", "thinking", "working", "waiting", "done", "error"} {
		in[st] = fmt.Sprint(e.Upload("master", st+".png", "image/png", picture(64, 64)))
	}
	var idle int64
	fmt.Sscan(in["idle"].(string), &idle)
	path := deckhome.Layout(e.App.Cfg.Home).File(idle)
	good, bad := path+".good", path+".bad"
	if err := os.WriteFile(good, []byte(picture(64, 64)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("not a picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stop atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for !stop.Load() {
			for _, from := range []string{good, bad} {
				b, _ := os.ReadFile(from)
				_ = os.WriteFile(path+".next", b, 0o600)
				_ = os.Rename(path+".next", path)
			}
		}
	}()
	defer func() { stop.Store(true); <-done }()
	kept := 0
	for i := 0; i < 200; i++ {
		code, _ := e.Call("deck.mascot_set", in)
		if code != 200 {
			continue
		}
		kept++
		var m mascot
		e.Must("deck.mascot_get", map[string]any{}, &m)
		if code, body := e.Do("GET", m.Frames["idle"], nil); code != 200 || string(body) != picture(64, 64) {
			t.Fatalf("set %d kept a frame it did not check: %d %q", i, code, body)
		}
	}
	if kept == 0 {
		t.Fatalf("no mascot_set of 200 found the frame a picture")
	}
}
