package modules

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// widgetMsg is the message widget_get answers: the widget node at the root with its blocks as children, and the data
// of each block by its id.
type widgetMsg struct {
	Version string
	Root    string
	Nodes   map[string]struct {
		Kind     string
		Title    string
		Children []string
		Props    struct{ Topics []string }
		Widget   struct{ Sizes []string }
	}
	Data map[string]struct {
		State string
		Value json.RawMessage
		Items []struct{ Title string }
	}
}

// chartValue is the data of a chart block: its points along x and each series.
type chartValue struct {
	Series []struct {
		Label  string
		Values []float64
	}
}

// customValue is the data of a custom block: its HTML.
type customValue struct {
	HTML string `json:"html"`
}

const tasksWidget = `{"collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "n": {"type": "integer"}}, "required": ["title"]}}],
  "commands": [{"name": "clear", "title": "Clear", "description": "Clears the tasks.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Clear."}},
    {"name": "other", "title": "Other", "description": "Does another thing.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Other."}}],
  "widget": {"name": "card", "sizes": ["1x1", "2x2"], "blocks": [
      {"type": "stat", "title": "Open", "source": {"collection": "tasks"}},
      {"type": "list", "title": "Newest", "source": {"collection": "tasks", "sort": "-n", "limit": 2}, "item": {"title": "title"}},
      {"type": "chart", "title": "Trend", "source": {"collection": "tasks", "sort": "n"}, "x": "n", "series": [{"label": "Trend", "y": "n"}]},
      {"type": "custom", "title": "Board", "document": "custom/board.html"},
      {"type": "actions", "actions": [{"label": "Clear", "command": "clear", "confirm": true}]}]}}`

// TestAWidgetIsBlocksSizedToItsCard: a widget of a stat, list, chart, custom block and button reads live as a screen's
// blocks; no block is the cover; a widget of out migrates to blocks of the same values. spec: SCR-042, DSCR-037
func TestAWidgetIsBlocksSizedToItsCard(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.Manifest(tasksWidget))
	e.Must("deck.document_save", map[string]any{"project": "tasks", "name": "custom/board.html", "kind": "custom", "text": "<p>board</p>"}, nil)
	e.Project("plain", harness.Manifest(`{"collections": [{"name": "notes", "description": "A note.", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}]}`))
	e.Project("bare", harness.Manifest(`{"widget": {"name": "card", "sizes": ["1x1"], "blocks": []}}`))
	put := func(title string, n int) {
		e.Must("deck.record_upsert", map[string]any{"project": "tasks", "collection": "tasks", "records": harness.Jsonl(map[string]any{"title": title, "n": n})}, nil)
	}
	read := func(project string) widgetMsg {
		var m widgetMsg
		e.Must("deck.widget_get", map[string]any{"project": project, "widget": "card"}, &m)
		return m
	}
	put("a", 1)
	put("b", 2)
	put("c", 3)
	m := read("tasks")
	root := m.Nodes[m.Root]
	if m.Version != "deck/1" || root.Kind != "widget" || !slices.Equal(root.Widget.Sizes, []string{"1x1", "2x2"}) || len(root.Children) != 5 {
		t.Fatalf("the widget node carries its sizes and its blocks as children: %+v", m)
	}
	kinds := []string{}
	for _, id := range root.Children {
		kinds = append(kinds, m.Nodes[id].Kind+" "+m.Nodes[id].Title)
	}
	if !slices.Equal(kinds, []string{"stat Open", "list Newest", "chart Trend", "custom Board", "actions "}) {
		t.Fatalf("the blocks in their order: %v", kinds)
	}
	stat, list, chart, custom := m.Data[root.Children[0]], m.Data[root.Children[1]], m.Data[root.Children[2]], m.Data[root.Children[3]]
	var trend chartValue
	_ = json.Unmarshal(chart.Value, &trend)
	if string(stat.Value) != "3" || len(list.Items) != 2 || list.Items[0].Title != "c" || len(trend.Series) != 1 || !slices.Equal(trend.Series[0].Values, []float64{1, 2, 3}) {
		t.Fatalf("a stat, a list of at most its limit and a chart read live from the records: %s %+v %s", stat.Value, list.Items, chart.Value)
	}
	if !slices.Contains(root.Props.Topics, "collection") {
		t.Fatalf("the widget is read again after the topics of its blocks: %+v", root.Props.Topics)
	}
	put("d", 4)
	if m := read("tasks"); string(m.Data[root.Children[0]].Value) != "4" || m.Data[root.Children[1]].Items[0].Title != "d" {
		t.Fatalf("a record written changes the blocks: %+v", m.Data)
	}

	var board customValue
	_ = json.Unmarshal(custom.Value, &board)
	if board.HTML != "<p>board</p>" {
		t.Fatalf("a custom block of a widget gets its HTML: %s", custom.Value)
	}
	var buttons []map[string]any
	_ = json.Unmarshal(m.Data[root.Children[4]].Value, &buttons)
	if len(buttons) != 1 {
		t.Fatalf("the widget's button: %+v", buttons)
	}
	clear := buttons[0]
	params, _ := clear["params"].(map[string]any)
	if clear["command"] != "tasks.clear" || clear["confirm"] != true || params["allows"] == nil {
		t.Fatalf("a button asks to confirm and carries the yes of a button deck drew: %+v", clear)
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
		case p.Project == "tasks" && (!slices.Equal(p.Widgets, root.Widget.Sizes) || p.Draw["command"] != "deck.chat_send"):
			t.Fatalf("the menu lists the sizes of the widget and the button of its look: %+v", p)
		case (p.Project == "plain" || p.Project == "bare") && (len(p.Widgets) > 0 || p.Draw != nil):
			t.Fatalf("a module with no widget, or with no block in it, gets its cover: %+v", p)
		}
	}
	e.Refused("deck.widget_get", map[string]any{"project": "plain"}, 404, "no widget")
	e.Refused("deck.widget_get", map[string]any{"project": "tasks", "in": `{"topic": 2}`}, 422, "takes no in")
	if code, out := e.Call("deck.widget_get", map[string]any{"project": "tasks", "widget": "nope"}); code != 404 {
		t.Fatalf("a widget the module has not: %d %s", code, out)
	}

	// A widget of format 18 an older deck stored: its out and buttons become blocks of the same values.
	e.PlantRevision("tasks", "manifest.json", `{"version": 18, "collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "n": {"type": "integer"}}, "required": ["title"]}}],
  "commands": [{"name": "clear", "title": "Clear", "description": "Clears the tasks.", "result": {"type": "object"},
      "executor": {"type": "agent", "prompt": "Clear."}}],
  "widget": {"name": "card", "sizes": ["1x1", "2x2"], "out": [
      {"name": "open", "title": "Open", "type": "number", "source": {"collection": "tasks"}},
      {"name": "newest", "title": "Newest", "type": "array", "items": {"type": "string"}, "source": {"collection": "tasks", "sort": "-n", "limit": 2}, "value": "title"},
      {"name": "trend", "title": "Trend", "series": true, "source": {"collection": "tasks", "sort": "n"}, "value": "n"}],
    "actions": [{"label": "Clear", "command": "clear", "confirm": true}]}}`)
	e.Rewind(111)
	e = e.Restart()
	m = read("tasks")
	root = m.Nodes[m.Root]
	kinds = []string{}
	for _, id := range root.Children {
		kinds = append(kinds, m.Nodes[id].Kind+" "+m.Nodes[id].Title)
	}
	if !slices.Equal(kinds, []string{"stat Open", "list Newest", "chart Trend", "actions "}) {
		t.Fatalf("each field a block, the buttons an actions block: %v", kinds)
	}
	stat, list, chart = m.Data[root.Children[0]], m.Data[root.Children[1]], m.Data[root.Children[2]]
	trend = chartValue{}
	_ = json.Unmarshal(chart.Value, &trend)
	if string(stat.Value) != "4" || len(list.Items) != 2 || list.Items[0].Title != "d" || len(trend.Series) != 1 || trend.Series[0].Label != "Trend" ||
		!slices.Equal(trend.Series[0].Values, []float64{1, 2, 3, 4}) {
		t.Fatalf("the migrated blocks give the values the out gave: %s %+v %s", stat.Value, list.Items, chart.Value)
	}
}
