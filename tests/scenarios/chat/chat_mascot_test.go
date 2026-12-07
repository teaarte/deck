package chat

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// square is a PNG of one color, side pixels square.
func square(side int, c color.RGBA) string {
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.String()
}

// skillCall is a command of deck a skill names as `deck.<name>`.
var skillCall = regexp.MustCompile("`deck\\.([a-z]+(?:_[a-z]+)*)`")

// TestAMascotIsMadeFromOnePicture: a turn of the master draws one base picture with deck's image model, edits it into
// the six frames by the same model, and sets them with the new name; the skill it follows names only deck's commands.
func TestAMascotIsMadeFromOnePicture(t *testing.T) {
	t.Parallel()
	states := []string{"idle", "thinking", "working", "waiting", "done", "error"}
	base := square(64, color.RGBA{R: 30, G: 30, B: 40, A: 255})
	frame := square(64, color.RGBA{R: 200, G: 60, B: 60, A: 255})
	var mu sync.Mutex
	var generated int
	var edited []string
	painter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pic := ""
		switch r.URL.Path {
		case "/v1/images/generations":
			mu.Lock()
			generated++
			mu.Unlock()
			pic = base
		case "/v1/images/edits":
			got := ""
			if r.ParseMultipartForm(1<<20) == nil {
				if f, _, err := r.FormFile("image"); err == nil {
					b, _ := io.ReadAll(f)
					got = string(b)
				}
			}
			mu.Lock()
			edited = append(edited, got)
			mu.Unlock()
			pic = frame
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data": [{"b64_json": "`+base64.StdEncoding.EncodeToString([]byte(pic))+`"}]}`)
	}))
	t.Cleanup(painter.Close)

	var turn []string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() != "reply" {
			return harness.Ok(ctx, c)
		}
		say := func(s string) provider.Result {
			mu.Lock()
			turn = append(turn, s)
			mu.Unlock()
			return provider.Result{Text: s}
		}
		out, bad := c.Tool(ctx, "model_call", map[string]any{"kind": "image", "prompt": "a small bat, whole, square, plain background"})
		var drawn struct{ File, Model string }
		if bad || json.Unmarshal([]byte(out), &drawn) != nil || drawn.File == "" {
			return say("base refused: " + out)
		}
		set := map[string]any{"name": "Bat"}
		for _, st := range states {
			out, bad := c.Tool(ctx, "model_call", map[string]any{"kind": "image", "model": drawn.Model, "file": "results/" + drawn.File,
				"prompt": "the same bat, " + st})
			var f struct{ File string }
			if bad || json.Unmarshal([]byte(out), &f) != nil || f.File == "" {
				return say("edit refused: " + out)
			}
			set[st] = "results/" + f.File
		}
		if out, bad := c.Tool(ctx, "mascot_set", set); bad {
			return say("set refused: " + out)
		}
		return say("The bat is your mascot now.")
	}))
	e.Must("deck.connection_set", map[string]any{"name": "painter", "api": "openai", "url": painter.URL + "/v1", "key": "k1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "painter", "model": "i1", "name": "painter-image", "kind": "image", "free": true}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "image", "models": []string{"painter-image"}}, nil)

	e.MasterSaid(e.Say(0, "Make my mascot a bat named Bat"), 1)
	mu.Lock()
	if !slices.Equal(turn, []string{"The bat is your mascot now."}) {
		t.Fatalf("the master's turn draws, edits and sets the mascot: %q", turn)
	}
	if generated != 1 || len(edited) != len(states) {
		t.Fatalf("one base picture and an edit of it for each state: %d drawn, %d edited", generated, len(edited))
	}
	for i, got := range edited {
		if got != base {
			t.Fatalf("edit %d gets the base picture as its input: %d bytes, the base is %d", i, len(got), len(base))
		}
	}
	mu.Unlock()
	var m struct {
		Name   string
		Frames map[string]string
	}
	e.Must("deck.mascot_get", nil, &m)
	if m.Name != "Bat" || len(m.Frames) != len(states) {
		t.Fatalf("the setting holds the new name and six frames: %+v", m)
	}
	for _, st := range states {
		if m.Frames[st] == "" {
			t.Fatalf("the frame of %s is set: %+v", st, m.Frames)
		}
	}

	// The skill is shipped, names commands of deck and the master's turn of a reply follows it.
	var skill struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "master", "name": "skills/mascot/SKILL.md"}, &skill)
	var cmds []struct{ Name string }
	e.Must("deck.commands_list", map[string]any{"fields": []string{"name"}}, &cmds)
	named := skillCall.FindAllStringSubmatch(skill.Text, -1)
	for _, want := range []string{"mascot_get", "mascot_set", "model_call", "models_list"} {
		if !slices.ContainsFunc(named, func(n []string) bool { return n[1] == want }) {
			t.Errorf("the skill names deck.%s: %q", want, skill.Text)
		}
	}
	for _, n := range named {
		if !slices.ContainsFunc(cmds, func(c struct{ Name string }) bool { return c.Name == "deck."+n[1] }) {
			t.Errorf("the skill names %s, which commands_list does not give", n[1])
		}
	}
	var master struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "master"}, &master)
	var mm struct {
		Commands []struct {
			Name     string
			Executor struct{ Skills []string }
		}
	}
	if err := json.Unmarshal([]byte(master.Manifest), &mm); err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(mm.Commands, func(c struct {
		Name     string
		Executor struct{ Skills []string }
	}) bool {
		return c.Name == "reply"
	}); i < 0 || !slices.Contains(mm.Commands[i].Executor.Skills, "mascot") {
		t.Fatalf("the master's reply has the skill mascot: %+v", mm.Commands)
	}
}
