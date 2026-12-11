package modules

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// A filter at the top of a screen sets a param of the screen, and every block that reads it in its where is narrowed
// by it, the side panel's too; the filter offers the values its source has, in the owner's words.
func TestAFilterNarrowsTheBlocksOfItsScreen(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("lab", harness.SideManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "lab", "collection": "trades", "records": harness.Jsonl(
		map[string]any{"title": "a", "coin": "COIN", "side": "long"}, map[string]any{"title": "b", "coin": "ETH", "side": "short"},
		map[string]any{"title": "c", "coin": "COIN", "side": "short"})}, nil)

	view := e.View("lab", "lab", map[string]any{"lang": "ru"})
	var ids []string
	for _, b := range view.Side {
		ids = append(ids, b.ID)
	}
	if strings.Join(ids, ",") != "s0,s1" || len(view.Kind("filter")) != 2 {
		t.Fatalf("the screen names the blocks of its side panel, its filters at the top: %v", ids)
	}
	all := view.Data
	type filter struct {
		Field, Label, Value string
		Options, Labels     []string
	}
	coin := harness.BlockData[[]filter](t, all["b0"]["filters"])
	if len(coin) != 1 || coin[0].Field != "coin" || coin[0].Label != "Монета" || strings.Join(coin[0].Options, ",") != "COIN,ETH" || coin[0].Value != "" {
		t.Fatalf("a filter offers the values of its field: %+v", coin)
	}
	side := harness.BlockData[[]filter](t, all["b1"]["filters"])
	if strings.Join(side[0].Options, ",") != "long,short" || strings.Join(side[0].Labels, ",") != "в рост,в падение" {
		t.Fatalf("the options of a filter are said by the i18n of the module: %+v", side)
	}
	if rows := harness.BlockData[[]harness.ScreenRow](t, all["b2"]["rows"]); len(rows) != 3 {
		t.Fatalf("no pick, every row: %+v", rows)
	}

	picked := e.Screen("lab", "lab", map[string]any{"params": `{"coin": "COIN", "side": "short"}`})
	if rows := harness.BlockData[[]harness.ScreenRow](t, picked["b2"]["rows"]); len(rows) != 1 {
		t.Fatalf("the picks narrow the table: %+v", rows)
	}
	if v := string(picked["s0"]["value"]); v != "2" {
		t.Fatalf("a small block of the panel reads the param too: %s", v)
	}
	if coin := harness.BlockData[[]filter](t, picked["b0"]["filters"]); coin[0].Value != "COIN" {
		t.Fatalf("the filter shows its pick: %+v", coin)
	}
}

// The side panel holds only buttons and small blocks; a filter sets a param the screen declares and stands only at the
// top of its screen or tab.
func TestTheSidePanelHoldsButtonsAndSmallBlocks(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	for _, c := range []struct{ from, to, want string }{
		{`{"type": "actions", "actions": [{"label": "All coins", "screen": "lab"}]}]`,
			`{"type": "table", "source": {"collection": "trades"}, "columns": [{"label": "Title", "bind": "title"}]}]`, "the side panel holds actions, stat, list blocks, not table"},
		{`"params": {"coin": "string", "side": "string"}`, `"params": {"coin": "string"}`, `the filter sets param "side"`},
		{`"options": ["long", "short"]}`, `"options": ["long", "short"], "field": "side"}`, "not both"},
		{`"columns": [{"label": "Title", "bind": "title"}]}]`, `"columns": [{"label": "Title", "bind": "title"}]}, {"type": "filter", "param": "coin", "options": ["COIN"]}]`, "a filter stands at the top of its screen or tab"},
		{`"field": "coin"}`, `"field": "price"}`, `"price" is no field of its source`},
		{`"param": "side", "options"`, `"param": "tab", "options"`, "tab is a param only the client reads"},
	} {
		bad := strings.Replace(harness.SideManifest, c.from, c.to, 1)
		if bad == harness.SideManifest {
			t.Fatalf("the case did not apply: %s", c.from)
		}
		e.Refused("deck.project_create", map[string]any{"name": "lab", "manifest": bad}, 422, c.want)
	}
}

// TestAFilterStartsOnTheDefaultOfItsParam: a default of a param narrows the screen while the address does not name it;
// the param named empty is all; a default not of its type is refused on a save.
func TestAFilterStartsOnTheDefaultOfItsParam(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("lab", strings.Replace(harness.SideManifest, `"params": {"coin": "string", "side": "string"}`, `"params": {"coin": {"type": "string", "default": "COIN"}, "side": "string"}`, 1))
	e.Must("deck.record_upsert", map[string]any{"project": "lab", "collection": "trades", "records": harness.Jsonl(
		map[string]any{"title": "a", "coin": "COIN", "side": "long"}, map[string]any{"title": "b", "coin": "ETH", "side": "short"},
		map[string]any{"title": "c", "coin": "COIN", "side": "short"})}, nil)
	type filter struct{ Value string }
	first := e.Screen("lab", "lab", nil)
	if rows := harness.BlockData[[]harness.ScreenRow](t, first["b2"]["rows"]); len(rows) != 2 || harness.BlockData[[]filter](t, first["b0"]["filters"])[0].Value != "COIN" {
		t.Fatalf("the screen starts on the default of its param: %+v", rows)
	}
	all := e.Screen("lab", "lab", map[string]any{"params": `{"coin": ""}`})
	if rows := harness.BlockData[[]harness.ScreenRow](t, all["b2"]["rows"]); len(rows) != 3 || harness.BlockData[[]filter](t, all["b0"]["filters"])[0].Value != "" {
		t.Fatalf("all picked shows every row: %+v", rows)
	}
	var cur struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "lab"}, &cur)
	if !strings.Contains(cur.Manifest, `"default": "COIN"`) || !strings.Contains(cur.Manifest, `"side": "string"`) {
		t.Fatalf("a param keeps its form: %s", cur.Manifest)
	}
	bad := strings.Replace(harness.SideManifest, `"side": "string"}`, `"side": "string", "n": {"type": "integer", "default": "many"}}`, 1)
	e.Refused("deck.manifest_save", map[string]any{"project": "lab", "manifest": bad}, 422, "the default many is no integer")
}
