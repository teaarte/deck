package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// liveManifest is a module of tasks whose widget counts them all.
func liveManifest(widget string) string {
	return harness.Manifest(`{"collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "status": {"type": "string"}}, "required": ["title"]}}],
  "widget": ` + widget + `}`)
}

const countWidget = `{"name": "card", "sizes": ["2x2"], "blocks": [{"type": "stat", "title": "All", "source": {"collection": "tasks"}}]}`

// liveSkin is a skin of how a widget lives in a theme, no shell.
func liveSkin(theme string, revision int64, glow float64) string {
	return fmt.Sprintf(`{"theme": %q, "revision": %d, "look": {"glow": %g}}`, theme, revision, glow)
}

// TestRefreshAllCardsIsOneRunOfOneStyle (SCR-026): "Refresh all cards" is one run of the master's skin with every module
// with data, a widget yet or not, its skill keeping the shell the theme's; a module with nothing live keeps its skin.
func TestRefreshAllCardsIsOneRunOfOneStyle(t *testing.T) {
	t.Parallel()
	var said sync.Map
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() != "skin" {
			return harness.Ok(ctx, c)
		}
		said.Store("skill", c.Req.Skills["widgets/SKILL.md"])
		said.Store("prompt", c.Req.Prompt)
		var in struct {
			Projects []string
			Theme    string
		}
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			_ = json.Unmarshal([]byte(m[1]), &in)
		}
		said.Store("projects", in.Projects)
		said.Store("theme", in.Theme)
		var th struct {
			Name     string
			Revision int64
		}
		out, _ := c.Tool(ctx, "theme_get", map[string]any{})
		_ = json.Unmarshal([]byte(out), &th)
		for _, p := range in.Projects {
			if out, bad := c.Tool(ctx, "document_save", map[string]any{"project": p, "name": "skins/card.json", "kind": "doc",
				"text": liveSkin(th.Name, th.Revision, 0.5), "reason": "one set"}); bad {
				return provider.Result{Text: "refused: " + out}
			}
		}
		return provider.Result{Text: "The cards are one set now."}
	}))
	e.MasterAwake()
	type layout struct{ Refresh map[string]any }
	var l layout
	e.Project("quiet", harness.Manifest(`{"widget": {"name": "card", "sizes": ["2x2"], "blocks": []}}`))
	e.Must("deck.layout_get", map[string]any{"columns": 4}, &l)
	if l.Refresh != nil {
		t.Fatalf("no module with data, no refresh: %v", l.Refresh)
	}
	e.Project("bare", harness.Manifest(`{"collections": [{"name": "notes", "description": "A note.", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}]}`))
	e.Project("tasks", liveManifest(countWidget))
	e.Project("notes", liveManifest(countWidget))
	var th struct {
		Name     string
		Revision int64
	}
	e.Must("deck.theme_get", nil, &th)
	quiet := liveSkin(th.Name, th.Revision, 0.1)
	e.Must("deck.document_save", map[string]any{"project": "quiet", "name": "skins/card.json", "kind": "doc", "text": quiet, "reason": "before"}, nil)

	e.Must("deck.layout_get", map[string]any{"columns": 4}, &l)
	if l.Refresh == nil || l.Refresh["label"] != "Refresh all cards" || l.Refresh["command"] != "master.skin" {
		t.Fatalf("the desktop gets Refresh all cards, the master's skin: %v", l.Refresh)
	}
	if code, out := e.Press(l.Refresh); code != 200 {
		t.Fatalf("the press starts the run: %d %s", code, out)
	}
	e.Until("the run of the cards", func() bool { return len(e.RunsOf("master", "skin")) == 1 })
	e.WaitState(e.RunsOf("master", "skin")[0].ID, "done")
	e.Settle()
	if runs := e.RunsOf("master", "skin"); len(runs) != 1 {
		t.Fatalf("all cards are one run: %+v", runs)
	}
	if v, _ := said.Load("projects"); !slices.Equal(slices.Sorted(slices.Values(v.([]string))), []string{"bare", "notes", "tasks"}) {
		t.Fatalf("the run takes every module with data, one with no widget yet too, no other: %v", v)
	}
	skill, _ := said.Load("skill")
	for _, w := range []string{"deck.manifest_format_get", "deck.manifest_save", "The card's shell is the theme's alone",
		"Never `fill`, `border`, `blur`", "one style across the set", "stays as it is"} {
		if !strings.Contains(fmt.Sprint(skill), w) {
			t.Fatalf("the turn's skill names the widget's format and keeps the shell the theme's (%q): %v", w, skill)
		}
	}
	if v, _ := said.Load("theme"); v != "" {
		t.Fatalf("the owner's refresh names no theme, so its run may make the widgets: %v", v)
	}
	if v, _ := said.Load("prompt"); !strings.Contains(fmt.Sprint(v), "one set in one style") {
		t.Fatalf("the run's prompt makes the cards one set: %v", v)
	}
	skinOf := func(p string) string {
		var d struct{ Text string }
		e.Must("deck.document_get", map[string]any{"project": p, "name": "skins/card.json"}, &d)
		return d.Text
	}
	if a, b := skinOf("tasks"), skinOf("notes"); a != b || !strings.Contains(a, `"glow": 0.5`) {
		t.Fatalf("the cards of the run wear one style: %s %s", a, b)
	}
	if got := skinOf("quiet"); got != quiet {
		t.Fatalf("a module with nothing live keeps its skin: %s", got)
	}
}

// TestMakingTheLookGivesALiveWidget (SCR-026): the card's button asks the master to make the widget live; its turn
// saves the module's widget with a block bound to the module's data, which the card then reads.
func TestMakingTheLookGivesALiveWidget(t *testing.T) {
	t.Parallel()
	var said sync.Map
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() != "reply" {
			return harness.Ok(ctx, c)
		}
		got, _ := c.Tool(ctx, "manifest_get", map[string]any{"project": "tasks"})
		var cur struct{ Manifest string }
		_ = json.Unmarshal([]byte(got), &cur)
		var m map[string]any
		_ = json.Unmarshal([]byte(cur.Manifest), &m)
		m["widget"] = map[string]any{"name": "card", "sizes": []string{"2x2"}, "blocks": []any{
			map[string]any{"type": "stat", "title": "Open", "source": map[string]any{"collection": "tasks", "where": "status == 'open'"}},
			map[string]any{"type": "list", "title": "Open tasks", "source": map[string]any{"collection": "tasks", "where": "status == 'open'"},
				"item": map[string]any{"title": "title"}}}}
		next, _ := json.Marshal(m)
		out, bad := c.Tool(ctx, "manifest_save", map[string]any{"project": "tasks", "manifest": string(next), "reason": "a live card"})
		said.Store("save", fmt.Sprint(bad, " ", out))
		return provider.Result{Text: "The card shows what is open."}
	}))
	e.MasterAwake()
	e.Project("tasks", liveManifest(countWidget))
	for _, r := range []map[string]any{{"title": "a", "status": "open"}, {"title": "b", "status": "done"}, {"title": "c", "status": "open"}} {
		e.Must("deck.record_upsert", map[string]any{"project": "tasks", "collection": "tasks", "records": harness.Jsonl(r)}, nil)
	}
	var menu struct {
		Projects []struct {
			Project string
			Draw    map[string]any
		}
	}
	e.Must("deck.menu_get", nil, &menu)
	i := slices.IndexFunc(menu.Projects, func(p struct {
		Project string
		Draw    map[string]any
	}) bool {
		return p.Project == "tasks"
	})
	if i < 0 || menu.Projects[i].Draw == nil {
		t.Fatalf("a card with a widget has the look button: %+v", menu.Projects)
	}
	draw := menu.Projects[i].Draw
	params := draw["params"].(map[string]any)
	if !strings.Contains(fmt.Sprint(params["text"]), "live from its data") {
		t.Fatalf("the button asks for a live widget: %v", params)
	}
	params["screen"] = `{"screen": "apps", "project": "tasks", "size": "2x2"}`
	if code, out := e.Press(draw); code != 200 {
		t.Fatalf("the press asks the master: %d %s", code, out)
	}
	type widget struct {
		Root  string
		Nodes map[string]struct {
			Kind     string
			Children []string
		}
		Data map[string]struct{ Items []map[string]any }
	}
	read := func() widget {
		var w widget
		e.Must("deck.widget_get", map[string]any{"project": "tasks"}, &w)
		return w
	}
	e.Until("the live widget", func() bool { return len(read().Nodes[read().Root].Children) == 2 })
	if v, _ := said.Load("save"); !strings.HasPrefix(fmt.Sprint(v), "false") {
		t.Fatalf("the master saves the widget: %v", v)
	}
	w := read()
	var items []map[string]any
	for _, id := range w.Nodes[w.Root].Children {
		if w.Nodes[id].Kind == "list" {
			items = w.Data[id].Items
		}
	}
	if len(items) != 2 || !strings.Contains(fmt.Sprint(items), "a") || strings.Contains(fmt.Sprint(items), ":b") {
		t.Fatalf("the widget's list is bound to the module's open tasks: %+v", w.Data)
	}
}
