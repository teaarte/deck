package modules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestAFilterStandsAtTheTop: a filter first in a screen's or tab's blocks narrows those after it; one in side warns on
// read and is refused on save, an older deck's moves to the top on upgrade; deck's screens keep none in side.
func TestAFilterStandsAtTheTop(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	coin := `{"type": "filter", "title": "Coin", "param": "coin", "source": {"collection": "trades"}, "field": "coin"},`
	tabbed := strings.Replace(harness.SideManifest, `"blocks": [`, `"blocks": [{"type": "tabs", "tabs": [{"title": "Trades", "blocks": [`, 1)
	tabbed = strings.Replace(tabbed, `"bind": "title"}]}]}]}`, `"bind": "title"}]}]}]}]}]}`, 1)
	e.Project("tabbed", tabbed)
	after := strings.Replace(tabbed, `"bind": "title"}]}]}]}]}]}`, `"bind": "title"}]}, `+strings.TrimSuffix(coin, ",")+`]}]}]}]}`, 1)
	e.Refused("deck.manifest_save", map[string]any{"project": "tabbed", "manifest": after}, 422, "a filter stands at the top of its screen or tab")

	e.Project("lab", harness.SideManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "lab", "collection": "trades", "records": harness.Jsonl(
		map[string]any{"title": "a", "coin": "COIN", "side": "long"}, map[string]any{"title": "b", "coin": "ETH", "side": "short"})}, nil)
	picked := e.Screen("lab", "lab", map[string]any{"params": `{"coin": "ETH"}`})
	if rows := harness.BlockData[[]harness.ScreenRow](t, picked["b2"]["rows"]); len(rows) != 1 || rows[0].Cells[0] != "b" {
		t.Fatalf("the pick narrows the blocks after the filter: %+v", rows)
	}

	sided := strings.Replace(strings.Replace(harness.SideManifest, coin, "", 1), `"side": [`, `"side": [`+coin, 1)
	if !strings.Contains(sided, `"side": [{"type": "filter"`) {
		t.Fatal("the fixture lost its filter")
	}
	e.Refused("deck.manifest_save", map[string]any{"project": "lab", "manifest": sided}, 422, "not in side")
	// A side filter an older deck saved before filters stood at the top.
	e.PlantRevision("lab", "manifest.json", sided)
	var read struct {
		Manifest string
		Warnings []string
	}
	e.Must("deck.manifest_get", map[string]any{"project": "lab"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "not in side") }) {
		t.Fatalf("a filter in the side is a warning on read: %v", read.Warnings)
	}

	e.Rewind(115)
	e = e.Restart()
	read.Warnings = nil
	e.Must("deck.manifest_get", map[string]any{"project": "lab"}, &read)
	var m struct {
		Screens []struct {
			Side, Blocks []struct{ Type, Param string }
		}
	}
	if err := json.Unmarshal([]byte(read.Manifest), &m); err != nil || len(m.Screens) != 1 {
		t.Fatalf("the manifest after the upgrade: %v %s", err, read.Manifest)
	}
	s := m.Screens[0]
	if len(read.Warnings) > 0 || len(s.Side) != 2 || slices.ContainsFunc(s.Side, func(b struct{ Type, Param string }) bool { return b.Type == "filter" }) ||
		s.Blocks[0].Param != "coin" || s.Blocks[1].Param != "side" {
		t.Fatalf("the side's filter stands at the top after the upgrade: %v %+v", read.Warnings, s)
	}
	if rows := harness.BlockData[[]harness.ScreenRow](t, e.Screen("lab", "lab", map[string]any{"params": `{"coin": "COIN"}`})["b2"]["rows"]); len(rows) != 1 {
		t.Fatalf("the moved filter narrows its screen: %+v", rows)
	}

	shipped, _ := filepath.Glob(filepath.Join(harness.Root, "internal", "app", "screens", "shipped", "*.json"))
	if len(shipped) == 0 {
		t.Fatal("no screen of deck found")
	}
	for _, f := range shipped {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// A file of deck's screens that is not one screen, such as the menu, has no side.
		var sc struct{ Side []struct{ Type string } }
		_ = json.Unmarshal(raw, &sc)
		if slices.ContainsFunc(sc.Side, func(b struct{ Type string }) bool { return b.Type == "filter" }) {
			t.Fatalf("a screen of deck keeps a filter in its side: %s", f)
		}
	}
}
