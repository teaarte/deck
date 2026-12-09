package modules

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// weekly is a module of sales by week whose stats compare this week with the last, by zero and not at all.
var weekly = harness.Manifest(`{"collections": [{"name": "sales", "description": "Sales", "key": "id", "display": "id",
    "schema": {"type": "object", "properties": {"id": {"type": "string"}, "week": {"type": "string"}, "amount": {"type": "number"}}, "required": ["id"]}}],
  "screens": [{"name": "main", "title": "Sales", "blocks": [
    {"type": "stat", "title": "This week", "source": {"collection": "sales"}, "value": "sum(filter(rows, .week == 'this'), .amount)",
      "format": "money", "currency": "USD", "tone": "'ok'",
      "compare": {"previous": "sum(filter(rows, .week == 'last'), .amount)", "label": "for the week"}},
    {"type": "stat", "title": "New", "source": {"collection": "sales"}, "value": "len(rows)", "compare": {"previous": "0"}},
    {"type": "stat", "title": "All", "source": {"collection": "sales"}}]}]}`)

// TestAStatComparesWithThePreviousPeriod: a stat that compares gives the value, the previous one and the change from
// it with the words of its period; by a previous of zero no change, and a stat that does not compare gives neither.
func TestAStatComparesWithThePreviousPeriod(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	check := harness.NewCatalogCheck(t)
	e.Project("shop", weekly)
	e.Must("deck.record_upsert", map[string]any{"project": "shop", "collection": "sales", "records": harness.Jsonl(
		map[string]any{"id": "a", "week": "this", "amount": 70}, map[string]any{"id": "b", "week": "this", "amount": 42},
		map[string]any{"id": "c", "week": "last", "amount": 100})}, nil)

	view := e.View("shop", "main", nil)
	check.View(t, view)
	week := view.ByID("b0")
	if week == nil || week.Fields["period"] != "for the week" || week.Fields["compare"] != nil {
		t.Fatalf("a stat that compares says its period, not its expression: %+v", week)
	}
	d := week.Data
	if string(d["value"]) != "112" || string(d["previous"]) != "100" || string(d["change"]) != "0.12" || string(d["tone"]) != `"ok"` {
		t.Fatalf("a stat gives its value, the previous one and the change: %v", d)
	}
	if d := view.ByID("b1").Data; string(d["value"]) != "3" || string(d["previous"]) != "0" || d["change"] != nil {
		t.Fatalf("a previous of zero gives no change: %v", d)
	}
	if b := view.ByID("b2"); b.Data["previous"] != nil || b.Data["change"] != nil || b.Fields["period"] != nil {
		t.Fatalf("a stat that does not compare gives no previous value: %+v %v", b.Fields, b.Data)
	}

	var cur struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "shop"}, &cur)
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "shop", "manifest": strings.Replace(cur.Manifest,
		"filter(rows, .week == 'last')", "filter(rowz, .week == 'last')", 1)}); code != 422 || !strings.Contains(string(out), "compare previous") {
		t.Fatalf("the previous of a stat is an expression over rows: %d %s", code, out)
	}
}
