package chat

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestADocumentReadsAfterALine: document_get with after gives the text after the first line holding it.
func TestADocumentReadsAfterALine(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.PlainManifest)
	e.Must("deck.document_save", map[string]any{"project": "notes", "name": "changes.md", "kind": "doc",
		"text": "- one\n- two\n- three\n"}, nil)
	type doc struct {
		Text, Warning string
		From          int
	}
	var d doc
	e.Must("deck.document_get", map[string]any{"project": "notes", "name": "changes.md", "after": "- two"}, &d)
	if d.Text != "- three\n" || d.From != 3 || d.Warning != "" {
		t.Fatalf("after the second line: %+v, want the third from line 3", d)
	}
	d = doc{}
	e.Must("deck.document_get", map[string]any{"project": "notes", "name": "changes.md", "after": "- four"}, &d)
	if d.Text != "- one\n- two\n- three\n" || d.From != 0 || !strings.Contains(d.Warning, "no line holds") {
		t.Fatalf("after an unknown line: %+v, want the whole text with a warning", d)
	}
	// A mark several lines hold reads from the first of them, never past what is new, and says how many hold it.
	e.Must("deck.document_save", map[string]any{"project": "notes", "name": "changes.md", "kind": "doc",
		"text": "- one\n  Modules: nothing.\n- two\n  Modules: nothing.\n- three\n  Modules: nothing.\n"}, nil)
	d = doc{}
	e.Must("deck.document_get", map[string]any{"project": "notes", "name": "changes.md", "after": "Modules: nothing."}, &d)
	if d.Text != "- two\n  Modules: nothing.\n- three\n  Modules: nothing.\n" || d.From != 3 || !strings.Contains(d.Warning, "3 lines hold after") {
		t.Fatalf("after a repeated line: %+v, want the text after its first line from line 3 with a warning", d)
	}
}
