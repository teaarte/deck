package modules

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/schemas"
	"deck2/tests/harness"
)

// skinOf is the skin of a widget: its theme and revision, and a glow.
func skinOf(theme string, revision int64, glow float64) string {
	return fmt.Sprintf(`{"theme": %q, "revision": %d, "look": {"glow": %g}}`, theme, revision, glow)
}

// skinnedMsg is what widget_get gives that a skin may touch: the node of the widget and the data of its root.
type skinnedMsg struct {
	Root  string
	Nodes map[string]struct {
		Kind     string
		Children []string
		Props    struct{ Topics []string }
		Widget   struct {
			Sizes []string
			Skin  *struct {
				Look struct{ Glow float64 }
			}
		}
	}
	Data map[string]struct {
		State string
		Value any
	}
}

// TestASkinIsMadeOnTheOwnersWordAndOncePerThemeRevision: the master writes a skin on the owner's word that widget_get
// carries with the same blocks; reads start no work; a revision of the worn theme starts one run of the master.
func TestASkinIsMadeOnTheOwnersWordAndOncePerThemeRevision(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var layerRefused, told []string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "reply":
			var th struct {
				Name     string
				Revision int64
			}
			out, _ := c.Tool(ctx, "theme_get", map[string]any{})
			_ = json.Unmarshal([]byte(out), &th)
			if out, bad := c.Tool(ctx, "document_save", map[string]any{"project": "tasks", "name": "skins/card.json", "kind": "doc",
				"text": skinOf(th.Name, th.Revision, 0.4), "reason": "the look of the card"}); bad {
				return provider.Result{Text: "refused: " + out}
			}
			return provider.Result{Text: "The card glows softly now."}
		case "skin":
			var in struct {
				Projects []string
				Theme    string
				Revision int64
			}
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
				_ = json.Unmarshal([]byte(m[1]), &in)
			}
			mu.Lock()
			told = append(told, fmt.Sprintf("%s|%s", in.Theme, c.Req.Prompt+c.Req.Skills["widgets/SKILL.md"]))
			mu.Unlock()
			if in.Revision > 1 || len(in.Projects) != 1 {
				return provider.Result{Text: "not yet"}
			}
			// A run of skin draws the layer of a size with deck's image model and sets it, as the widgets skill says.
			pic, bad := c.Tool(ctx, "model_call", map[string]any{"kind": "image", "prompt": "calm water at dusk, no text"})
			var drawn struct{ File string }
			if !bad {
				_ = json.Unmarshal([]byte(pic), &drawn)
				pic, bad = c.Tool(ctx, "widget_layer_set", map[string]any{"project": in.Projects[0], "size": "2x2", "file": "results/" + drawn.File})
			}
			if bad {
				mu.Lock()
				layerRefused = append(layerRefused, pic)
				mu.Unlock()
			}
			if out, bad := c.Tool(ctx, "document_save", map[string]any{"project": in.Projects[0], "name": "skins/card.json", "kind": "doc",
				"text": skinOf(in.Theme, in.Revision, 0.8), "reason": "the theme changed"}); bad {
				return provider.Result{Text: "refused: " + out}
			}
			return provider.Result{Text: "The card glows brighter."}
		}
		return harness.Ok(ctx, c)
	}))
	painter := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/images/generations": func(int, map[string]any) (int, string, string) {
			pic := base64.StdEncoding.EncodeToString([]byte(harness.Solid(color.RGBA{R: 40, G: 90, B: 200, A: 255})))
			return 200, "application/json", `{"data": [{"b64_json": "` + pic + `"}]}`
		},
	})
	e.Must("deck.connection_set", map[string]any{"name": "painter", "api": "openai", "url": painter.URL + "/v1", "key": "k1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "painter", "model": "i1", "name": "painter-image", "kind": "image", "free": true}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "image", "models": []string{"painter-image"}}, nil)
	e.MasterAwake()
	e.Project("tasks", harness.Manifest(`{"collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "commands": [{"name": "clear", "title": "Clear", "description": "Clears the tasks.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Clear."}}],
  "widget": {"name": "card", "sizes": ["1x1", "2x2"], "blocks": [{"type": "stat", "title": "Open", "source": {"collection": "tasks"}},
    {"type": "actions", "actions": [{"label": "Clear", "command": "clear"}]}]}}`))
	put := func(title string) {
		e.Must("deck.record_upsert", map[string]any{"project": "tasks", "collection": "tasks", "records": harness.Jsonl(map[string]any{"title": title})}, nil)
	}
	read := func() skinnedMsg {
		var m skinnedMsg
		e.Must("deck.widget_get", map[string]any{"project": "tasks"}, &m)
		return m
	}
	same := func(a, b skinnedMsg) bool {
		for _, m := range []skinnedMsg{a, b} {
			for _, d := range m.Data {
				acts, _ := d.Value.([]any)
				for _, act := range acts {
					delete(act.(map[string]any)["params"].(map[string]any), "allows")
				}
			}
		}
		return harness.SameJSON(a.Nodes[a.Root].Children, b.Nodes[b.Root].Children) && harness.SameJSON(a.Data, b.Data)
	}
	var th struct {
		Name, Text string
		Revision   int64
	}
	e.Must("deck.theme_get", nil, &th)
	put("a")
	plain := read()
	if plain.Nodes[plain.Root].Widget.Skin != nil {
		t.Fatalf("a widget with no skin wears the theme's plain one: %+v", plain.Nodes[plain.Root].Widget.Skin)
	}

	// A skin with an unknown key, or a parameter out of range, is refused on save with the reason.
	save := func(text string) (int, []byte) {
		return e.Call("deck.document_save", map[string]any{"project": "tasks", "name": "skins/card.json", "kind": "doc", "text": text, "reason": "by hand"})
	}
	if code, out := save(`{"theme": "` + th.Name + `", "revision": 0, "look": {"sparkle": 1}}`); code != 422 || !strings.Contains(string(out), "sparkle") {
		t.Fatalf("a skin with an unknown key is refused with the reason: %d %s", code, out)
	}
	if code, out := save(`{"theme": "` + th.Name + `", "revision": 0, "look": {"glow": 2}}`); code != 422 || !strings.Contains(string(out), "/look/glow") {
		t.Fatalf("a parameter out of range is refused with the reason: %d %s", code, out)
	}

	// The format a model reads is whole: it takes the skin a save takes and refuses what a save refuses.
	var format json.RawMessage
	e.Must("deck.skin_format_get", nil, &format)
	sch, err := schemas.Compile(format, "skin.json")
	if err != nil {
		t.Fatalf("the skin format compiles alone: %v\n%s", err, format)
	}
	var good, unknown, over any
	for raw, v := range map[string]*any{skinOf(th.Name, 0, 0.4): &good, `{"theme": "x", "revision": 0, "look": {"sparkle": 1}}`: &unknown,
		`{"theme": "x", "revision": 0, "look": {"glow": 2}}`: &over} {
		if err := json.Unmarshal([]byte(raw), v); err != nil {
			t.Fatal(err)
		}
	}
	if sch.Validate(good) != nil || sch.Validate(unknown) == nil || sch.Validate(over) == nil {
		t.Fatalf("the skin format takes a skin and refuses an unknown key and a glow of 2: %v %v %v", sch.Validate(good), sch.Validate(unknown), sch.Validate(over))
	}

	// On the owner's word the master writes a skin that widget_get carries, with the same out and actions.
	e.Say(0, "Make the widget of this module live from its data.", map[string]any{"screen": `{"project":"tasks"}`})
	e.Until("the skin of the owner's word", func() bool { return read().Nodes["root"].Widget.Skin != nil })
	skinned := read()
	if sk := skinned.Nodes[skinned.Root].Widget.Skin; sk.Look.Glow != 0.4 || !same(plain, skinned) {
		t.Fatalf("the skin is worn and changes no out, role or action: %+v\n%+v", skinned, plain)
	}
	topics := skinned.Nodes[skinned.Root].Props.Topics
	if !strings.Contains(strings.Join(topics, ","), "documents") {
		t.Fatalf("a skin saved reads the widget again: %v", topics)
	}

	// Twenty reads start no work, and a record written changes the blocks with the same skin.
	e.Settle()
	before := len(e.Procs())
	for range 20 {
		read()
	}
	put("b")
	after := read()
	if n := len(e.Procs()); n != before {
		t.Fatalf("reads and a record start no work: %d processes, %d before", n, before)
	}
	if open := after.Nodes[after.Root].Children[0]; after.Data[open].Value != 2.0 || after.Nodes[after.Root].Widget.Skin.Look.Glow != 0.4 {
		t.Fatalf("a record changes the blocks, not the skin: %+v", after)
	}

	// A skin of another theme is not worn.
	if code, out := save(skinOf("another", 0, 0.9)); code != 200 {
		t.Fatalf("a skin of another theme saves: %d %s", code, out)
	}
	if sk := read().Nodes["root"].Widget.Skin; sk != nil {
		t.Fatalf("a skin of another theme is not worn: %+v", sk)
	}
	e.Must("deck.document_save", map[string]any{"project": "tasks", "name": "skins/card.json", "kind": "doc", "text": skinOf(th.Name, th.Revision, 0.4), "reason": "back"}, nil)

	// One revision of the worn theme starts exactly one run of the master's skin for the widget.
	var text map[string]any
	if err := json.Unmarshal([]byte(th.Text), &text); err != nil {
		t.Fatal(err)
	}
	revise := func(mood string) int64 {
		text["mood"] = mood
		raw, _ := json.Marshal(text)
		var out struct{ Revision int64 }
		e.Must("deck.theme_save", map[string]any{"name": th.Name, "text": string(raw)}, &out)
		return out.Revision
	}
	first := revise("Calm water at dusk.")
	e.Until("the master's skin of the revision", func() bool { return len(e.RunsOf("master", "skin")) == 1 })
	e.WaitState(e.RunsOf("master", "skin")[0].ID, "done")
	if again := revise("Calm water at dusk."); again != first {
		t.Fatalf("the same text is no new revision: %d %d", again, first)
	}
	e.Settle()
	if runs := e.RunsOf("master", "skin"); len(runs) != 1 {
		t.Fatalf("one revision starts one run: %+v", runs)
	}
	if sk := read().Nodes["root"].Widget.Skin; sk == nil || sk.Look.Glow != 0.8 {
		t.Fatalf("the skin of the revision is worn: %+v", sk)
	}
	mu.Lock()
	run := strings.Join(told, "")
	mu.Unlock()
	// The run of a revision, no press of the owner, is told to keep what every widget shows.
	for _, w := range []string{th.Name + "|", "An input with a theme is a new revision of the theme: make only the skins",
		"keep every widget's blocks and save no manifest", "save no manifest", "not in a run of a new revision of the theme"} {
		if !strings.Contains(run, w) {
			t.Fatalf("a revision's run makes only the skin and keeps the widget (%q): %s", w, run)
		}
	}
	var layered struct {
		Root  string
		Nodes map[string]struct {
			Widget struct {
				Skin *struct{ Layers []map[string]string }
			}
		}
	}
	e.Must("deck.widget_get", map[string]any{"project": "tasks"}, &layered)
	mu.Lock()
	refused := layerRefused
	mu.Unlock()
	if sk := layered.Nodes[layered.Root].Widget.Skin; len(refused) > 0 || sk == nil || len(sk.Layers) != 1 || sk.Layers[0]["size"] != "2x2" {
		t.Fatalf("a run of skin draws a layer with deck's image model and sets it: refused %v, skin %+v", refused, sk)
	}

	// A skin of the revision before is worn until a new one is saved.
	revise("Bright noon.")
	e.Until("the master's skin of the next revision", func() bool { return len(e.RunsOf("master", "skin")) == 2 })
	e.WaitState(e.RunsOf("master", "skin")[1].ID, "done")
	if sk := read().Nodes["root"].Widget.Skin; sk == nil || sk.Look.Glow != 0.8 {
		t.Fatalf("the skin of the revision before is still worn: %+v", sk)
	}
}

// TestAWidgetLayerIsKeptByThemeAndSize: a picture layer set for a theme and a size of the card is given at that size
// in that theme only, set again it replaces the one before, and a file that is not a picture is refused.
func TestAWidgetLayerIsKeptByThemeAndSize(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("tasks", harness.Manifest(`{"collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "widget": {"name": "card", "sizes": ["1x1", "2x2"], "blocks": [{"type": "stat", "title": "Open", "source": {"collection": "tasks"}}]}}`))
	var a struct{ Name string }
	e.Must("deck.theme_get", nil, &a)
	layers := func() []map[string]string {
		var m struct {
			Root  string
			Nodes map[string]struct {
				Widget struct {
					Skin *struct{ Layers []map[string]string }
				}
			}
		}
		e.Must("deck.widget_get", map[string]any{"project": "tasks"}, &m)
		if sk := m.Nodes[m.Root].Widget.Skin; sk != nil {
			return sk.Layers
		}
		return nil
	}
	set := func(size string) int64 {
		id := e.Upload("tasks", "layer.png", "image/png", harness.Solid(color.RGBA{R: 40, G: 90, B: 200, A: 255}))
		var out struct{ File int64 }
		e.Must("deck.widget_layer_set", map[string]any{"project": "tasks", "size": size, "file": fmt.Sprint(id)}, &out)
		return out.File
	}

	first := set("2x2")
	if got := layers(); len(got) != 1 || got[0]["size"] != "2x2" || got[0]["picture"] != fmt.Sprintf("/api/files/%d", first) {
		t.Fatalf("the layer of theme %s is given at 2x2 and not at 1x1: %+v", a.Name, got)
	}
	second := set("2x2")
	if got := layers(); len(got) != 1 || got[0]["picture"] != fmt.Sprintf("/api/files/%d", second) || second == first {
		t.Fatalf("a layer set twice keeps one picture, the second: %+v (first %d, second %d)", got, first, second)
	}

	text := e.Upload("tasks", "notes.txt", "text/plain", "not a picture")
	e.Refused("deck.widget_layer_set", map[string]any{"project": "tasks", "size": "1x1", "file": fmt.Sprint(text)}, 422, "not a picture")
	e.Refused("deck.widget_layer_set", map[string]any{"project": "tasks", "size": "3x3", "file": fmt.Sprint(second)}, 422, "3x3")
	if got := layers(); len(got) != 1 || got[0]["size"] != "2x2" {
		t.Fatalf("a refused layer changes nothing: %+v", got)
	}

	e.Must("deck.theme_save", map[string]any{"name": "paper", "text": `{"version": 1, "title": {"en": "Paper"}, "mood": "m"}`}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "paper"}, nil)
	if got := layers(); len(got) != 0 {
		t.Fatalf("a layer of theme %s is not given under paper: %+v", a.Name, got)
	}
}
