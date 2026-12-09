package modules

import (
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestAWidgetFieldWithoutATitleWarnsAndIsRefusedOnSave: a stat, list or chart of a widget with no title is refused on
// save, warned of on read, and still reads with no label. spec: SCR-026
func TestAWidgetFieldWithoutATitleWarnsAndIsRefusedOnSave(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("shelf", harness.WidgetsManifest)
	titled := `{"type": "list", "title": "Newest", "source": {"collection": "items", "sort": "-n"}, "item": {"title": "name"}}`
	untitled := `{"type": "chart", "source": {"collection": "items", "sort": "n"}, "x": "n", "series": [{"label": "n", "y": "n"}]}`
	bad := strings.Replace(harness.WidgetsManifest, titled, titled+", "+untitled, 1)
	if bad == harness.WidgetsManifest {
		t.Fatal("the case changes nothing")
	}
	e.Refused("deck.manifest_save", map[string]any{"project": "shelf", "manifest": bad}, 422, `widget /blocks/2 chart: needs a title`)

	// A manifest an older deck saved with a block without a title.
	e.PlantRevision("shelf", "manifest.json", bad)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "shelf"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, `widget /blocks/2 chart: needs a title`) }) {
		t.Fatalf("a stored block without a title is a warning on read: %v", read.Warnings)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "shelf", "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a", "n": 1})}, nil)
	var m widgetMsg
	e.Must("deck.widget_get", map[string]any{"project": "shelf"}, &m)
	root := m.Nodes[m.Root]
	if len(root.Children) != 3 || m.Nodes[root.Children[2]].Kind != "chart" || m.Nodes[root.Children[2]].Title != "" || m.Data[root.Children[2]].State != "ready" {
		t.Fatalf("a block without a title still reads, with no label: %+v", m)
	}
	if m.Nodes[root.Children[0]].Title != "Items" {
		t.Fatalf("a titled block keeps its title: %+v", m.Nodes[root.Children[0]])
	}
}
