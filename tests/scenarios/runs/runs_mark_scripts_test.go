package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"deck2/internal/registry"
	"deck2/tests/harness"
)

// numbersManifest is a module whose script with the network writes records of a collection of numbers and a field
// trend of the schema given, and gives a result of the schema given.
func numbersManifest(result, trend string) string {
	return harness.Manifest(fmt.Sprintf(`{
  "rights": [{"right": "network", "what": ["example.com"], "why": "reads the prices it counts"}],
  "writes": ["report.md"],
  "collections": [{"name": "counts", "description": "A count of a day", "key": "day",
    "schema": {"type": "object", "properties": {"day": {"type": "integer"}, "n": {"type": "number"},
      "trend": %s}, "required": ["day", "n"], "additionalProperties": false}}],
  "commands": [{"name": "count", "title": "Count", "description": "Counts the prices of a day.",
    "input": {"type": "object", "properties": {"save": {"type": "boolean"}}},
    "result": %s, "executor": {"type": "script", "script": "main"}}],
  "scripts": [{"name": "main", "file": "scripts/main.py", "runtime": "python"}]
}`, trend, result))
}

const countScript = harness.PythonLib + `
inp = json.load(sys.stdin)
st, out = deck("deck.record_upsert", {"collection": "counts", "records": json.dumps({"day": 1, "n": 3.5, "trend": "up"})})
if st != 200 or out.get("written") != 1:
    print(json.dumps({"error": "the record was not written: %s %s" % (st, out)}))
    sys.exit(1)
if inp.get("save"):
    st, out = deck("deck.document_save", {"name": "report.md", "kind": "doc", "text": "a page said so"})
    if st != 200:
        print(json.dumps({"error": "the report was not saved: %s %s" % (st, out)}))
        sys.exit(1)
print(json.dumps({"n": 3.5, "trend": "up"}))
`

// TestAScriptOfNumbersBringsNoMark: a script with the network whose result and records hold no free text stays unmarked
// with its module; a free-text field of its result or collection, or a document it saves, marks it. spec: GATE-018
func TestAScriptOfNumbersBringsNoMark(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	numbers := `{"type": "object", "properties": {"n": {"type": "number"}, "trend": {"type": "string", "enum": ["up", "down"]}}, "additionalProperties": false}`
	text := `{"type": "object", "properties": {"n": {"type": "number"}, "trend": {"type": "string"}}, "additionalProperties": false}`
	enum, free := `{"type": "string", "enum": ["up", "down"]}`, `{"type": "string"}`
	e.Project("prices", numbersManifest(numbers, enum))
	e.Project("quotes", numbersManifest(text, enum))
	e.Project("reports", numbersManifest(numbers, enum))
	e.Project("notes", numbersManifest(numbers, free))
	for _, m := range []string{"prices", "quotes", "reports", "notes"} {
		e.SaveScript(m, "scripts/main.py", countScript)
	}
	read := func(process int64) string {
		var p struct{ Read string }
		e.Must("deck.process_get", map[string]any{"process": process}, &p)
		return p.Read
	}
	module := func(name string) string {
		var mods []struct{ Untrusted string }
		e.Must("deck.projects_list", map[string]any{"project": name}, &mods)
		if len(mods) != 1 {
			t.Fatalf("one module %s: %+v", name, mods)
		}
		return mods[0].Untrusted
	}

	p := e.Start("prices", "count", nil)
	if got := e.WaitState(p, "done", "error"); got.State != "done" {
		t.Fatalf("the script of numbers ends done: %+v", got)
	}
	if r, m := read(p), module("prices"); r != "" || m != "" {
		t.Fatalf("a script of numbers with the network leaves its process and module unmarked: %q %q", r, m)
	}

	q := e.Start("quotes", "count", nil)
	if got := e.WaitState(q, "done", "error"); got.State != "done" {
		t.Fatalf("the script of free text ends done: %+v", got)
	}
	if r, m := read(q), module("quotes"); !strings.Contains(r, "the network of its box: example.com") || !strings.Contains(m, "deck.record_upsert") {
		t.Fatalf("a free-text field of its result marks the script and the module it writes: %q %q", r, m)
	}

	f := e.Start("notes", "count", nil)
	if got := e.WaitState(f, "done", "error"); got.State != "done" {
		t.Fatalf("the script that writes a free-text collection ends done: %+v", got)
	}
	if r, m := read(f), module("notes"); !strings.Contains(r, "the network of its box: example.com") || !strings.Contains(m, "deck.record_upsert") {
		t.Fatalf("a script of numbers writing a collection with a free-text field marks itself and its module: %q %q", r, m)
	}

	d := e.Start("reports", "count", map[string]any{"save": true})
	if got := e.WaitState(d, "done", "error"); got.State != "done" {
		t.Fatalf("the script that saves a report ends done: %+v", got)
	}
	if r := read(d); !strings.Contains(r, "the network of its box: example.com") {
		t.Fatalf("a script of numbers that saves a document is marked: %q", r)
	}
	var marked int
	// The mark of a revision, which deck shows nowhere.
	e.SQLRow(`SELECT count(*) FROM document_revision r JOIN document d ON d.id = r.document_id
		WHERE d.name = 'report.md' AND r.untrusted != ''`).Scan(&marked)
	if marked != 1 {
		t.Fatalf("the report it saved carries its mark: %d", marked)
	}
}

// retryScript writes a record of numbers and calls again once when deck answers that the state changed.
const retryScript = harness.PythonLib + `
for _ in range(2):
    st, out = deck("deck.record_upsert", {"collection": "counts", "records": json.dumps({"day": 1, "n": 3.5, "trend": "up"})})
    if st != 409:
        break
if st != 200 or out.get("written") != 1:
    print(json.dumps({"error": "the record was not written: %s %s" % (st, out)}))
    sys.exit(1)
print(json.dumps({"n": 3.5, "trend": "up"}))
`

// TestAManifestSavedMidWriteDoesNotLetFreeTextIn: a veiled script's write after its collection got a free-text field,
// saved between the gateway's read of the schema and the write, is refused, and its retry marks the module. spec: GATE-018
func TestAManifestSavedMidWriteDoesNotLetFreeTextIn(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	numbers := `{"type": "object", "properties": {"n": {"type": "number"}, "trend": {"type": "string", "enum": ["up", "down"]}}, "additionalProperties": false}`
	e.Project("prices", numbersManifest(numbers, `{"type": "string", "enum": ["up", "down"]}`))
	e.SaveScript("prices", "scripts/main.py", retryScript)
	c, err := e.App.Registry.Lookup(context.Background(), 1, "deck.record_upsert")
	if err != nil {
		t.Fatal(err)
	}
	checked, once, saved := c.Gate.Numbers, sync.Once{}, make(chan int, 1)
	c.Gate.Numbers = func(ctx context.Context, a registry.Actor, input json.RawMessage) bool {
		ok := checked(ctx, a, input)
		once.Do(func() {
			st, _ := e.Call("deck.manifest_save", map[string]any{"project": "prices", "manifest": numbersManifest(numbers, `{"type": "string"}`)})
			saved <- st
		})
		return ok
	}

	p := e.Start("prices", "count", nil)
	if got := e.WaitState(p, "done", "error"); got.State != "done" {
		t.Fatalf("the script that calls again ends done: %+v", got)
	}
	if st := <-saved; st != 200 {
		t.Fatalf("the owner saves the manifest between the read and the write: %d", st)
	}
	var got struct{ Read string }
	e.Must("deck.process_get", map[string]any{"process": p}, &got)
	var mods []struct{ Untrusted string }
	e.Must("deck.projects_list", map[string]any{"project": "prices"}, &mods)
	if len(mods) != 1 || !strings.Contains(got.Read, "the network of its box: example.com") || !strings.Contains(mods[0].Untrusted, "deck.record_upsert") {
		t.Fatalf("the refused write's retry marks the script and its module: %q %+v", got.Read, mods)
	}
	var recs []struct{ Key string }
	e.Must("deck.records_list", map[string]any{"project": "prices", "collection": "counts"}, &recs)
	if len(recs) != 1 {
		t.Fatalf("the retry alone wrote its record: %+v", recs)
	}
}
