package modules

import (
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// widgetMsg is the message widget_get answers: the widget node at the root and the value of each out in its data.
type widgetMsg struct {
	Version string
	Root    string
	Nodes   map[string]struct {
		Kind   string
		Props  struct{ Topics []string }
		Widget struct {
			Sizes   []string
			Out     []struct{ Name, Type, Title string }
			Actions []map[string]any
			Roles   map[string]map[string]string
		}
	}
	Data map[string]struct {
		State string
		Value struct {
			Open   float64
			Newest []string
			Trend  struct {
				Label  string
				Values []float64
			}
		}
	}
}

// TestAWidgetGivesItsTypedOut: a widget gives a number, a list of at most its limit and a series, read again after a
// record; its buttons press as a screen's, and a module with no widget keeps its cover.
func TestAWidgetGivesItsTypedOut(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.Manifest(`{"collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "n": {"type": "integer"}}, "required": ["title"]}}],
  "commands": [{"name": "clear", "title": "Clear", "description": "Clears the tasks.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Clear."}},
    {"name": "other", "title": "Other", "description": "Does another thing.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Other."}}],
  "widget": {"name": "card", "sizes": ["1x1", "2x2"], "out": [
      {"name": "open", "title": "Open", "type": "number", "source": {"collection": "tasks"}},
      {"name": "newest", "title": "Newest", "type": "array", "items": {"type": "string"}, "source": {"collection": "tasks", "sort": "-n", "limit": 2}, "value": "title"},
      {"name": "trend", "title": "Trend", "series": true, "source": {"collection": "tasks", "sort": "n"}, "value": "n"}],
    "actions": [{"label": "Clear", "command": "clear", "confirm": true}, {"label": "open", "command": "other"}]}}`))
	e.Project("plain", harness.Manifest(`{"collections": [{"name": "notes", "description": "A note.", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}]}`))
	put := func(title string, n int) {
		e.Must("deck.record_upsert", map[string]any{"project": "tasks", "collection": "tasks", "records": harness.Jsonl(map[string]any{"title": title, "n": n})}, nil)
	}
	read := func() widgetMsg {
		var m widgetMsg
		e.Must("deck.widget_get", map[string]any{"project": "tasks", "widget": "card"}, &m)
		return m
	}
	put("a", 1)
	put("b", 2)
	put("c", 3)
	m := read()
	root, data := m.Nodes[m.Root], m.Data[m.Root]
	w := root.Widget
	if m.Version != "deck/1" || root.Kind != "widget" || !slices.Equal(w.Sizes, []string{"1x1", "2x2"}) || len(w.Out) != 3 || w.Out[0].Type != "number" || w.Out[0].Title != "Open" || w.Out[1].Type != "array" {
		t.Fatalf("the widget node carries its sizes and typed out: %+v", m)
	}
	v := data.Value
	if data.State != "ready" || v.Open != 3 || !slices.Equal(v.Newest, []string{"c", "b"}) || v.Trend.Label != "Trend" || !slices.Equal(v.Trend.Values, []float64{1, 2, 3}) {
		t.Fatalf("a number, a list of at most its limit and a series from the records: %+v", data)
	}
	r, big := w.Roles["1x1"], w.Roles["2x2"]
	if r["out:open"] != "lead" || r["out:newest"] != "hide" || r["action:0"] != "hide" || r["action:1"] != "hide" || big["out:trend"] != "line" || big["action:0"] != "button" || big["action:1"] != "button" {
		t.Fatalf("roles place each field and button for every size, a button labelled as a field apart from it: %+v", w.Roles)
	}
	if !slices.Contains(root.Props.Topics, "collection") {
		t.Fatalf("the widget is read again after the topics of its sources: %+v", root.Props.Topics)
	}
	put("d", 4)
	if v := read().Data[m.Root].Value; v.Open != 4 || !slices.Equal(v.Newest, []string{"d", "c"}) || len(v.Trend.Values) != 4 {
		t.Fatalf("a record written changes the out: %+v", v)
	}

	if len(w.Actions) != 2 {
		t.Fatalf("the widget's button: %+v", w.Actions)
	}
	clear := w.Actions[0]
	params, _ := clear["params"].(map[string]any)
	if clear["command"] != "tasks.clear" || clear["confirm"] != true || params["allows"] == nil {
		t.Fatalf("a delete asks to confirm and carries the yes of a button deck drew: %+v", clear)
	}
	var run struct{ Process int64 }
	e.Must("tasks.clear", params, &run)
	if run.Process == 0 {
		t.Fatalf("the press runs the button's command")
	}
	if code, out := e.Call("tasks.other", map[string]any{"allows": params["allows"]}); code < 400 || !strings.Contains(string(out), "press it again") {
		t.Fatalf("a call outside the button is refused: %d %s", code, out)
	}

	var menu struct {
		Projects []struct {
			Project string
			Widgets []string
			Draw    map[string]any
		}
	}
	e.Must("deck.menu_get", nil, &menu)
	for _, p := range menu.Projects {
		switch {
		case p.Project == "tasks" && (!slices.Equal(p.Widgets, w.Sizes) || p.Draw["command"] != "deck.chat_send"):
			t.Fatalf("the menu lists the sizes of the socket and the button of its look: %+v", p)
		case p.Project == "plain" && (len(p.Widgets) > 0 || p.Draw != nil):
			t.Fatalf("a module with no widget gets its cover: %+v", p)
		}
	}
	e.Refused("deck.widget_get", map[string]any{"project": "plain"}, 404, "no widget")
	if code, out := e.Call("deck.widget_get", map[string]any{"project": "tasks", "widget": "nope"}); code != 404 {
		t.Fatalf("a widget the module has not: %d %s", code, out)
	}
}
