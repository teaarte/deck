package modules

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/internal/protocol"
	"deck2/tests/harness"
)

// TestAScreenAnswersInDecksProtocol: a whole read is one screen of deck's protocol whose containers are deck's own
// kinds, a topic read is a patch of the block it changes, its data whole, and a block keeps its kind and id for any adapter.
func TestAScreenAnswersInDecksProtocol(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebAgent()))
	check := harness.NewCatalogCheck(t)
	e.Project("notes", strings.Replace(harness.WebManifest("http://127.0.0.1:1"), `{"type": "actions", "title": "Run"`,
		`{"type": "dialog", "name": "more", "title": "More", "primary": true, "blocks": [{"type": "stat", "title": "In the dialog", "source": {"collection": "notes"}}]},
      {"type": "actions", "title": "Run"`, 1))
	read := func(in map[string]any) ([]json.RawMessage, *harness.View) {
		t.Helper()
		var raw []json.RawMessage
		e.Must("deck.screen_get", in, &raw)
		b, _ := json.Marshal(raw)
		v := e.ViewOf(b)
		check.View(t, v)
		return raw, v
	}

	raw, whole := read(map[string]any{"project": "notes", "screen": "main"})
	var sc protocol.Screen
	if len(raw) != 1 || json.Unmarshal(raw[0], &sc) != nil || sc.Version != protocol.Current || sc.Root == "" {
		t.Fatalf("a whole read is one screen message of version %s: %s", protocol.Current, raw)
	}
	kinds := map[string]string{}
	for id, n := range sc.Nodes {
		if n.ID != id {
			t.Fatalf("a node is under its own id: %s %+v", id, n)
		}
		kinds[n.Kind] = id
	}
	for _, k := range []string{"columns", "tabs", "dialog", "stat", "table", "list", "actions"} {
		if kinds[k] == "" {
			t.Fatalf("the screen holds a %s node of deck's own kind: %v", k, kinds)
		}
	}
	for _, k := range []string{"Row", "Column", "Modal", "Button", "Text"} {
		if kinds[k] != "" {
			t.Fatalf("no node is of A2UI's kind %s: %v", k, kinds)
		}
	}
	tabs, dialog := sc.Nodes[kinds["tabs"]], sc.Nodes[kinds["dialog"]]
	if tabs.Title == nil || *tabs.Title != "Views" || len(tabs.Children) != 2 || sc.Nodes[tabs.Children[0]].Props["key"] != "All" {
		t.Fatalf("tabs keep their title and hold a node a tab with its key: %+v", tabs)
	}
	if dialog.Title == nil || *dialog.Title != "More" || dialog.Props["name"] != "more" || dialog.Props["primary"] != true || len(dialog.Children) != 1 {
		t.Fatalf("a dialog is one node with its title, name and the blocks of its window: %+v", dialog)
	}
	if _, read := sc.Data[dialog.Children[0]]; read {
		t.Fatalf("the blocks of a closed dialog get no data: %v", sc.Data[dialog.Children[0]])
	}

	list := whole.Block("Waiting here")
	raw, v := read(map[string]any{"project": "notes", "screen": "main", "topic": "asks"})
	var p protocol.Patch
	if len(raw) != 1 || json.Unmarshal(raw[0], &p) != nil || p.Version != protocol.Current || p.Block != list.ID || len(p.Ops) == 0 {
		t.Fatalf("a topic read of one block is only its patch: %s", raw)
	}
	if len(p.Ops) != 1 || p.Ops[0].Op != protocol.PatchOpOpAdd || p.Ops[0].Path != "" || p.Ops[0].Value == nil {
		t.Fatalf("a patch is one add at the path \"\" that gives the block's data whole: %+v", p.Ops)
	}
	if v.Whole || v.Data[list.ID].String("state") == "" {
		t.Fatalf("the patch gives the block its data and draws nothing else: %v", v.Paths())
	}

	run := e.Start("notes", "work", nil)
	raw, _ = read(map[string]any{"screen": "process", "record": run})
	var page protocol.Screen
	_ = json.Unmarshal(raw[0], &page)
	found := false
	for id, n := range page.Nodes {
		found = found || n.Kind == "log" && n.ID == id
	}
	if !found {
		t.Fatalf("a block only deck's own client draws keeps its kind and id, so another adapter opens it in the web: %s", raw)
	}
}
