package modules

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"deck2/internal/manifest"
	"deck2/tests/harness"
)

// TestAModuleOfFormat16KeepsWhatTheOwnerGrantedAndItsToolsRunWithoutAsking: what a granted manifest of format 16 let
// run is always in format 17 and runs without asking; an external tool never allowed asks on its first use.
func TestAModuleOfFormat16KeepsWhatTheOwnerGrantedAndItsToolsRunWithoutAsking(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"ok": true}`) })
	host := strings.Split(strings.TrimPrefix(svc.URL, "http://"), ":")[0]
	e := harness.New(t, harness.WithHome(t.TempDir()))
	p := e.Project("kept", harness.PlainManifest)
	tool := func(name, method, class, extra string) string {
		return fmt.Sprintf(`{"name": %q, "description": "d", "method": %q, "url": "%s/items/{id}", "class": %q,
      "headers": {"X-Key": "$secret.svc", "Accept": "application/json"}%s,
      "input": {"type": "object", "properties": {"id": {"type": "string"}, "text": {"type": "string"}}, "required": ["id"]}}`, name, method, svc.URL, class, extra)
	}
	// The manifest of format 16 an older deck kept and the owner granted.
	e.PlantRevision("kept", "manifest.json", manifest.Canonical(fmt.Sprintf(`{"version": 16, "domains": {"read": [%q]},
  "tools": {"http": [%s, %s, %s]}}`, host, tool("post", "POST", "reversible", `, "body": {"text": "{text}", "n": 1}`),
		tool("get", "GET", "internal", ""), tool("put", "PUT", "external", `, "body": {"text": "{text}"}`))))
	e.Secret("kept", "svc", "k")
	// A base an older deck left: the manifests of format 16.
	e.Rewind(81)
	// The owner's grant was the revision of the manifest the module ran on.
	e.SQL(`UPDATE project SET granted_revision = (SELECT d.current FROM "document" d WHERE d.project_id = project.id AND d.kind = 'manifest') WHERE id = ?`, p)

	e = e.Restart()
	rows := rightsOf(e, "kept")
	for _, want := range []struct{ right, subject, answer string }{
		{"network", host, "always"}, {"send", "post", "always"}, {"data", "get", "always"}, {"send", "put", ""},
	} {
		if a, ok := answerOf(rows, want.right, want.subject); !ok || a != want.answer {
			t.Fatalf("%s %s is declared with the answer %q: %+v", want.right, want.subject, want.answer, rows)
		}
	}
	_, tok := e.Token("terminal", "kept.*")
	call := func(name string) int64 {
		code, out := e.As(tok).Call("kept."+name, map[string]any{"id": "a", "text": "hi"})
		var w struct{ Waiting int64 }
		_ = json.Unmarshal(out, &w)
		if code != 200 {
			t.Fatalf("kept.%s: %d %s", name, code, out)
		}
		return w.Waiting
	}
	for i, name := range []string{"post", "get"} {
		if ask := call(name); ask != 0 || len(svc.Requests()) != i+1 {
			t.Fatalf("%s runs without asking, as the owner granted it: ask %d, %d requests", name, ask, len(svc.Requests()))
		}
	}
	if ask := call("put"); ask == 0 || len(svc.Requests()) != 2 {
		t.Fatalf("the external tool the owner never allowed asks on its first use: ask %d, %d requests", ask, len(svc.Requests()))
	}
}

// views17 is a module of format 17 whose card has a view of one cell with a stat and one of two by two with a list and
// a chart, each with a button.
const views17 = `{"version": 17,
  "collections": [{"name": "items", "description": "An item.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "n": {"type": "integer"}, "at": {"type": "string"}}, "required": ["name"]}}],
  "screens": [{"name": "main", "title": "Items", "blocks": [{"type": "table", "source": {"collection": "items"}, "columns": [{"label": "Name", "bind": "name"}]}]},
    {"name": "item", "title": "Item", "record": "items", "blocks": [{"type": "card", "fields": [{"label": "Name", "bind": "name"}]}]}],
  "widgets": [
    {"min": "2x2", "blocks": [
      {"type": "list", "title": "Newest", "source": {"collection": "items", "sort": "-n", "limit": 3}, "item": {"title": "name", "meta": "string(n)"},
        "actions": [{"label": "Open", "screen": "item"}], "head": [{"label": "All", "screen": "main"}]},
      {"type": "chart", "title": "Trend", "source": {"collection": "items"}, "x": "at", "series": [{"label": "Count", "y": "n"}]}]},
    {"min": "1x1", "blocks": [{"type": "stat", "title": "Items", "source": {"collection": "items"}, "value": "len(rows)", "format": "number",
      "actions": [{"label": "All", "screen": "main"}]}]}
  ]}`

// TestAStoredWidgetViewBecomesASocket: the views of a card of format 17 become one widget in every revision, a stat a
// number, a list a list, a chart a series, the smallest view first; an import of format 17 is raised alike.
func TestAStoredWidgetViewBecomesASocket(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithHome(t.TempDir()))
	e.Project("shelf", harness.PlainManifest)
	// Two revisions of the manifest a deck of format 17 kept.
	e.PlantRevision("shelf", "manifest.json", manifest.Canonical(views17))
	// The newer one with another title of its list.
	e.PlantRevision("shelf", "manifest.json", manifest.Canonical(strings.Replace(views17, `"title": "Newest"`, `"title": "Latest"`, 1)))
	revisions := func() (n, raised int) {
		// deck shows no revisions of a manifest and their formats.
		e.SQLRow(`SELECT count(*), coalesce(sum(json_extract(r.text, '$.version') = 18 AND json_type(r.text, '$.widgets') IS NULL), 0)
			FROM document_revision r JOIN "document" d ON d.id = r.document_id JOIN project p ON p.id = d.project_id
			WHERE p.name = 'shelf' AND d.kind = 'manifest'`).Scan(&n, &raised)
		return n, raised
	}
	before, _ := revisions()
	// A base a deck of format 17 left.
	e.Rewind(101)
	e = e.Restart()
	if n, raised := revisions(); n != before || raised != n {
		t.Fatalf("every revision is kept and raised to format 18: %d of %d revisions, %d were there", raised, n, before)
	}
	type socket struct {
		Name    string
		Sizes   []string
		Out     []map[string]any
		Actions []map[string]any
	}
	want := func(list string) socket {
		return socket{Name: "card", Sizes: []string{"1x1", "2x2"}, Out: []map[string]any{
			{"name": "items", "title": "Items", "type": "number", "source": map[string]any{"collection": "items"}, "value": "len(rows)"},
			{"name": strings.ToLower(list), "title": list, "type": "array", "items": map[string]any{"type": "string"},
				"source": map[string]any{"collection": "items", "sort": "-n", "limit": float64(3)}, "value": "name"},
			{"name": "count", "title": "Count", "series": true, "source": map[string]any{"collection": "items"}, "value": "n"},
		}, Actions: []map[string]any{{"label": "All", "screen": "main"}}}
	}
	read := func(project string) (string, socket) {
		var doc struct{ Text string }
		e.Must("deck.document_get", map[string]any{"project": project, "name": "manifest.json"}, &doc)
		var m struct {
			Version int
			Widget  socket
		}
		if err := json.Unmarshal([]byte(doc.Text), &m); err != nil || m.Version != manifest.FormatVersion || strings.Contains(doc.Text, `"widgets"`) {
			t.Fatalf("the manifest of %s is of format %d with no views: %v %s", project, manifest.FormatVersion, err, doc.Text)
		}
		return doc.Text, m.Widget
	}
	text, got := read("shelf")
	if !reflect.DeepEqual(got, want("Latest")) {
		t.Fatalf("the views became one socket, the smallest first, a button to a record page left out:\n got %+v\nwant %+v", got, want("Latest"))
	}
	e.Must("deck.manifest_save", map[string]any{"project": "shelf", "manifest": text}, nil)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(views17), 0o644); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.project_import", map[string]any{"folder": dir, "name": "imported"}, nil)
	if _, got := read("imported"); !reflect.DeepEqual(got, want("Newest")) {
		t.Fatalf("an import of format 17 is raised alike:\n got %+v\nwant %+v", got, want("Newest"))
	}
}
