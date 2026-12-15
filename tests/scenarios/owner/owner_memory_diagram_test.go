package owner

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// diagramNode is a node of a diagram block as the client gets it.
type diagramNode struct {
	ID      any              `json:"id"`
	Title   string           `json:"title"`
	Text    string           `json:"text"`
	Meta    string           `json:"meta"`
	Model   string           `json:"model"`
	Links   []any            `json:"links"`
	Cron    []string         `json:"cron"`
	Actions []map[string]any `json:"actions"`
}

// TestTheMemoryTabIsItsKindsForAWhileAndWhatFeedsWhat: kinds and what feeds what above For a while, a node opening its
// one place or none; sleep's model by a press, lessons behind a button. spec: MST-022, SCR-034, SCR-046, DMST-019
func TestTheMemoryTabIsItsKindsForAWhileAndWhatFeedsWhat(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	check := harness.NewCatalogCheck(t)
	e.Project("shop", harness.TestManifest([]string{harness.AgentCommand("collect", "")}, nil))
	e.Must("deck.document_save", map[string]any{"name": "memory/likes-tea.md", "kind": "memory",
		"text": harness.Fact("likes-tea", "user", "The owner drinks tea")}, nil)
	e.Must("deck.document_save", map[string]any{"name": "memory/MEMORY.md", "kind": "memory", "text": "- [Tea](likes-tea.md) — mornings\n"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/site-waits.md", "kind": "memory",
		"text": "---\nname: site-waits\ndescription: The site answers after a minute\ntype: lesson\nsource: process:1\ncommand: collect\n---\n\nWait a minute.\n"}, nil)

	v := e.Read("", "settings", map[string]any{"tab": "Memory"})
	check.View(t, v)
	var tab *harness.Tab
	for _, tb := range v.Tabs() {
		if tb.Key == "Memory" {
			tab = tb
		}
	}
	if tab == nil {
		t.Fatal("Settings has the tab Memory")
	}
	var kinds []string
	for _, b := range tab.Blocks {
		kinds = append(kinds, b.Kind+":"+b.Title)
		if b.Kind == "custom" {
			t.Fatalf("deck's own Memory draws no custom block: %+v", b)
		}
	}
	// Beside the scheme of kinds and the instructions for a while, the one button is the dialog of lessons; the pick of
	// a module opens by its node.
	if fmt.Sprint(kinds) != "[diagram:Kinds of memory diagram:What feeds what list:For a while dialog:Memory of modules dialog:Lessons]" {
		t.Fatalf("the tab is the kinds and the diagram above what holds for a while, and the button of lessons alone: %v", kinds)
	}
	for _, gone := range []string{"Parts of memory", "Who sleeps and reviews", "Memory of each module"} {
		if v.Shows(gone) {
			t.Fatalf("nothing repeats the diagram: %q is shown", gone)
		}
	}

	nodes := func() map[string]diagramNode {
		var ns []diagramNode
		if err := json.Unmarshal(e.SettingsBlock("What feeds what", map[string]any{"tab": "Memory"})["items"], &ns); err != nil {
			t.Fatal(err)
		}
		out := map[string]diagramNode{}
		for _, n := range ns {
			out[fmt.Sprint(n.ID)] = n
		}
		return out
	}
	ns := nodes()
	opens := func(n diagramNode) []map[string]any {
		var out []map[string]any
		for _, a := range n.Actions {
			if a["role"] == "opens" {
				out = append(out, a)
			}
		}
		return out
	}
	var index struct{ ID int64 }
	e.Must("deck.document_get", map[string]any{"name": "memory/MEMORY.md"}, &index)
	if o := opens(ns["owner"]); len(o) != 1 || o[0]["screen"] != "document" || fmt.Sprint(o[0]["record"]) != fmt.Sprint(index.ID) || len(ns["owner"].Actions) != 1 {
		t.Fatalf("the owner's memory opens its facts and nothing else: %+v", ns["owner"])
	}
	if o := opens(ns["projects"]); len(o) != 1 || o[0]["screen"] != "settings" {
		t.Fatalf("the memory of modules opens the modules with their facts: %+v", ns["projects"])
	}
	for _, id := range []string{"summaries", "skills", "cli"} {
		if len(ns[id].Actions) != 0 {
			t.Fatalf("a node with no one place of its facts is not pressable: %+v", ns[id])
		}
	}
	sleep := ns["sleep"]
	if !slices.Equal(sleep.Cron, []string{"30 3 * * *"}) || strings.Contains(sleep.Meta, "30 3") {
		t.Fatalf("sleep gives its schedule for the client to say in words, not in its meta: %+v", sleep)
	}
	if fmt.Sprint(sleep.Links) != "[owner projects skills]" || fmt.Sprint(ns["summaries"].Links) != "[sleep]" {
		t.Fatalf("the links are the server's: sleep %v, summaries %v", sleep.Links, ns["summaries"].Links)
	}
	if o := opens(sleep); len(o) != 1 || o[0]["screen"] != "schedule" {
		t.Fatalf("sleep opens its runs: %+v", sleep)
	}
	model := harness.Verb(t, sleep.Actions, "model")
	if model["command"] != "deck.assignment_set" || len(sleep.Actions) != 2 {
		t.Fatalf("sleep's one button changes its model: %+v", sleep.Actions)
	}
	options, _ := model["options"].([]any)
	var pick string
	for _, o := range options {
		if v := fmt.Sprint(o); v != sleep.Model && pick == "" {
			pick = v
		}
	}
	if pick == "" {
		t.Fatalf("sleep offers models to pick: %+v", model)
	}
	model["params"].(map[string]any)["model"] = pick
	if code, out := e.Press(model); code >= 300 {
		t.Fatalf("the press on the node sets the model: %d %s", code, out)
	}
	var asks []map[string]any
	e.Must("deck.asks_list", nil, &asks)
	if len(asks) != 0 {
		t.Fatalf("deck's own button asks no yes of a custom block: %+v", asks)
	}
	type work struct {
		Project, Command string
		Models           []string
	}
	var models struct{ Work []work }
	e.Must("deck.models_list", nil, &models)
	if i := slices.IndexFunc(models.Work, func(w work) bool { return w.Project == "master" && w.Command == "sleep" }); i < 0 ||
		len(models.Work[i].Models) == 0 || models.Work[i].Models[0] != pick {
		t.Fatalf("sleep goes to the model picked on its node, %s: %+v", pick, models.Work)
	}

	lessons := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Lessons", map[string]any{"tab": "Memory"})["items"])
	if len(lessons) != 1 || lessons[0].Title != "site-waits" {
		t.Fatalf("the lessons stand behind their button: %+v", lessons)
	}
}

// TestAModuleScreenDrawsNodesAndLinks: a module's diagram passes its check and draws each node's links and schedules.
// spec: MST-022, SCR-001, DSCR-001
func TestAModuleScreenDrawsNodesAndLinks(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	check := harness.NewCatalogCheck(t)
	e.Project("flow", harness.Manifest(`{"collections": [{"name": "steps", "description": "Steps", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "next": {"type": "array", "items": {"type": "integer"}},
      "at": {"type": "string"}}, "required": ["title"]}}],
  "screens": [{"name": "main", "title": "Flow", "blocks": [{"type": "diagram", "title": "Steps", "source": {"collection": "steps"},
    "item": {"title": "title", "links": "next ?? []", "cron": "at ?? nil"}}]}]}`))
	e.Must("deck.record_upsert", map[string]any{"project": "flow", "collection": "steps", "records": harness.Jsonl(map[string]any{"title": "end"})}, nil)
	var recs []struct{ ID int64 }
	e.Must("deck.records_list", map[string]any{"project": "flow", "collection": "steps"}, &recs)
	e.Must("deck.record_upsert", map[string]any{"project": "flow", "collection": "steps",
		"records": harness.Jsonl(map[string]any{"title": "start", "next": []int64{recs[0].ID}, "at": "0 8 * * *"})}, nil)

	v := e.Read("flow", "main", nil)
	check.View(t, v)
	nodes := harness.BlockData[[]diagramNode](t, v.Block("Steps").Data["items"])
	by := map[string]diagramNode{}
	for _, n := range nodes {
		by[n.Title] = n
	}
	if len(nodes) != 2 || fmt.Sprint(by["start"].Links) != fmt.Sprint([]any{float64(recs[0].ID)}) || !slices.Equal(by["start"].Cron, []string{"0 8 * * *"}) ||
		len(by["end"].Links) != 0 {
		t.Fatalf("each node says what it leads to and its schedule: %+v", nodes)
	}

	var format map[string]any
	e.Must("deck.manifest_format_get", nil, &format)
	if raw, _ := json.Marshal(format); !strings.Contains(string(raw), `"diagram"`) {
		t.Fatal("the format a model reads offers the diagram to any module")
	}
	code, out := e.Call("deck.project_create", map[string]any{"name": "bent", "manifest": harness.Manifest(`{"collections": [{"name": "steps",
    "description": "Steps", "key": "title", "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "screens": [{"name": "main", "title": "Flow", "blocks": [{"type": "diagram", "title": "Steps", "source": {"collection": "steps"},
    "item": {"title": "title", "links": "nowhere("}}]}]}`)})
	if code != 422 || !strings.Contains(string(out), "links") {
		t.Fatalf("a broken links of a diagram fails its check: %d %s", code, out)
	}
}
