package modules

import (
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestAWidgetFieldWithoutATitleWarnsAndIsRefusedOnSave: a field of a widget's out with no title is refused on save,
// warned of on read, and its card gets no label of its name, the server's series neither. spec: SCR-026
func TestAWidgetFieldWithoutATitleWarnsAndIsRefusedOnSave(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("shelf", harness.WidgetsManifest)
	titled := `{"name": "newest", "title": "Newest", "type": "array", "items": {"type": "string"}, "source": {"collection": "items", "sort": "-n"}, "value": "name"}`
	untitled := `{"name": "trend", "series": true, "source": {"collection": "items", "sort": "n"}, "value": "n"}`
	bad := strings.Replace(harness.WidgetsManifest, titled, titled+", "+untitled, 1)
	if bad == harness.WidgetsManifest {
		t.Fatal("the case changes nothing")
	}
	e.Refused("deck.manifest_save", map[string]any{"project": "shelf", "manifest": bad}, 422, `widget out "trend": needs a title`)

	// A manifest an older deck saved with a field without a title.
	e.PlantRevision("shelf", "manifest.json", bad)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "shelf"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, `widget out "trend": needs a title`) }) {
		t.Fatalf("a stored field without a title is a warning on read: %v", read.Warnings)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "shelf", "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a", "n": 1})}, nil)
	var m struct {
		Root  string
		Nodes map[string]struct {
			Widget struct {
				Out []struct {
					Name  string
					Title *string
				}
			}
		}
		Data map[string]struct {
			Value struct {
				Trend struct {
					Label  string
					Values []float64
				}
			}
		}
	}
	e.Must("deck.widget_get", map[string]any{"project": "shelf"}, &m)
	out := m.Nodes[m.Root].Widget.Out
	trend := m.Data[m.Root].Value.Trend
	if len(out) != 3 || out[2].Name != "trend" || out[2].Title != nil || trend.Label != "" || !slices.Equal(trend.Values, []float64{1}) {
		t.Fatalf("a field without a title still reads, with no label of its name: %+v %+v", out, trend)
	}
	if out[0].Title == nil || *out[0].Title != "Items" {
		t.Fatalf("a titled field keeps its title: %+v", out)
	}
}
