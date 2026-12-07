package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// skinOf is the skin of a widget: its theme and revision, and a glow.
func skinOf(theme string, revision int64, glow float64) string {
	return fmt.Sprintf(`{"theme": %q, "revision": %d, "look": {"fill": "rgba(40, 90, 200, 0.3)", "glow": %g}, "states": {"late": {"glow": 1}}}`, theme, revision, glow)
}

// skinnedMsg is what widget_get gives that a skin may touch: the node of the widget and the data of its root.
type skinnedMsg struct {
	Root  string
	Nodes map[string]struct {
		Props  struct{ Topics []string }
		Widget struct {
			Out     json.RawMessage
			Roles   json.RawMessage
			Actions []map[string]any
			Skin    *struct {
				Look struct{ Glow float64 }
			}
		}
	}
	Data map[string]struct {
		State string
		Value map[string]any
	}
}

// TestASkinIsMadeOnTheOwnersWordAndOncePerThemeRevision: the master writes a skin on the owner's word that widget_get
// carries with the same out and actions; reads start no work; a revision of the worn theme starts one run of the master.
func TestASkinIsMadeOnTheOwnersWordAndOncePerThemeRevision(t *testing.T) {
	t.Parallel()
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
				Project, Widget, Theme string
				Revision               int64
			}
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
				_ = json.Unmarshal([]byte(m[1]), &in)
			}
			if in.Revision > 1 {
				return provider.Result{Text: "not yet"}
			}
			if out, bad := c.Tool(ctx, "document_save", map[string]any{"project": in.Project, "name": "skins/" + in.Widget + ".json", "kind": "doc",
				"text": skinOf(in.Theme, in.Revision, 0.8), "reason": "the theme changed"}); bad {
				return provider.Result{Text: "refused: " + out}
			}
			return provider.Result{Text: "The card glows brighter."}
		}
		return harness.Ok(ctx, c)
	}))
	e.MasterAwake()
	e.Project("tasks", harness.Manifest(`{"collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "commands": [{"name": "clear", "title": "Clear", "description": "Clears the tasks.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Clear."}}],
  "widget": {"name": "card", "sizes": ["1x1", "2x2"], "out": [{"name": "open", "title": "Open", "type": "number", "source": {"collection": "tasks"}}],
    "actions": [{"label": "Clear", "command": "clear"}]}}`))
	put := func(title string) {
		e.Must("deck.record_upsert", map[string]any{"project": "tasks", "collection": "tasks", "records": harness.Jsonl(map[string]any{"title": title})}, nil)
	}
	read := func() skinnedMsg {
		var m skinnedMsg
		e.Must("deck.widget_get", map[string]any{"project": "tasks"}, &m)
		return m
	}
	same := func(a, b skinnedMsg) bool {
		wa, wb := a.Nodes[a.Root].Widget, b.Nodes[b.Root].Widget
		for _, acts := range [][]map[string]any{wa.Actions, wb.Actions} {
			for _, act := range acts {
				delete(act["params"].(map[string]any), "allows")
			}
		}
		return harness.SameJSON(wa.Out, wb.Out) && harness.SameJSON(wa.Roles, wb.Roles) && harness.SameJSON(wa.Actions, wb.Actions) &&
			harness.SameJSON(a.Data, b.Data)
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

	// On the owner's word the master writes a skin that widget_get carries, with the same out and actions.
	e.Say(0, "Make the look of the widget of this module, a skin in the theme deck wears.", map[string]any{"screen": `{"project":"tasks"}`})
	e.Until("the skin of the owner's word", func() bool { return read().Nodes["root"].Widget.Skin != nil })
	skinned := read()
	if sk := skinned.Nodes[skinned.Root].Widget.Skin; sk.Look.Glow != 0.4 || !same(plain, skinned) {
		t.Fatalf("the skin is worn and changes no out, role or action: %+v\n%+v", skinned, plain)
	}
	topics := skinned.Nodes[skinned.Root].Props.Topics
	if !strings.Contains(strings.Join(topics, ","), "documents") {
		t.Fatalf("a skin saved reads the widget again: %v", topics)
	}

	// Twenty reads start no work, and a record written changes the out with the same skin.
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
	if after.Data[after.Root].Value["open"] != 2.0 || after.Nodes[after.Root].Widget.Skin.Look.Glow != 0.4 {
		t.Fatalf("a record changes the out, not the skin: %+v", after)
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

	// A skin of the revision before is worn until a new one is saved.
	revise("Bright noon.")
	e.Until("the master's skin of the next revision", func() bool { return len(e.RunsOf("master", "skin")) == 2 })
	e.WaitState(e.RunsOf("master", "skin")[1].ID, "done")
	if sk := read().Nodes["root"].Widget.Skin; sk == nil || sk.Look.Glow != 0.8 {
		t.Fatalf("the skin of the revision before is still worn: %+v", sk)
	}
}
