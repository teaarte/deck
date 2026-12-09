package server

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestATokenReadsWorkspaceDocumentsOnlyWithEveryModule: a token reads the workspace's documents only by data or modules
// *, changes them only by modules *; the table of tokens says what each reaches under the details of its name.
func TestATokenReadsWorkspaceDocumentsOnlyWithEveryModule(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", itemsManifest)
	const skill = "skills/module-builder/SKILL.md"
	var d struct{ ID int64 }
	e.Must("deck.document_get", map[string]any{"name": skill}, &d)
	e.Must("deck.document_save", map[string]any{"project": "notes", "name": "notes/plan.md", "kind": "doc", "text": "a plan"}, nil)
	e.Must("deck.document_save", map[string]any{"name": "skills/zephyrine/SKILL.md", "kind": "skill", "text": "---\nname: zephyrine\ndescription: Zephyrine steps.\n---\nzephyrine steps"}, nil)
	deck := []string{"deck.document_get", "deck.documents_list", "deck.document_save", "deck.memory_search", "deck.themes_list", "deck.theme_get"}
	found := func(tok string) bool {
		t.Helper()
		var hits []struct{ Name string }
		e.As(tok).Must("deck.memory_search", map[string]any{"query": "zephyrine"}, &hits)
		return len(hits) > 0
	}
	themes := func(tok string, want int) {
		t.Helper()
		for _, c := range []string{"deck.themes_list", "deck.theme_get"} {
			if code, out := e.As(tok).Call(c, map[string]any{}); code != want {
				t.Fatalf("%s answers %d, not %d: %s", c, code, want, out)
			}
		}
	}
	refused := func(tok string, in map[string]any, want string) {
		t.Helper()
		if code, out := e.As(tok).Call("deck.document_get", in); code != 403 || !strings.Contains(string(out), want) {
			t.Fatalf("document_get %v is refused with %q: %d %s", in, want, code, out)
		}
	}
	reads := func(tok string, in map[string]any) {
		t.Helper()
		if code, out := e.As(tok).Call("deck.document_get", in); code != 200 {
			t.Fatalf("document_get %v reads: %d %s", in, code, out)
		}
	}

	_, reader := e.TokenWith(map[string]any{"name": "reader", "commands": deck, "data": []string{"notes"}})
	refused(reader, map[string]any{"name": skill}, "only when its data right is *")
	refused(reader, map[string]any{"document": d.ID}, "only when its data right is *")
	if code, out := e.As(reader).Call("deck.documents_list", map[string]any{}); code != 403 {
		t.Fatalf("a token whose data names one module lists no document of the workspace: %d %s", code, out)
	}
	reads(reader, map[string]any{"project": "notes", "name": "notes/plan.md"})
	if found(reader) {
		t.Fatal("a token whose data names one module finds no skill of the workspace by memory_search")
	}
	themes(reader, 403)

	_, all := e.TokenWith(map[string]any{"name": "all", "commands": deck, "data": []string{"*"}})
	reads(all, map[string]any{"name": skill})
	reads(all, map[string]any{"document": d.ID})
	e.As(all).Must("deck.documents_list", map[string]any{}, nil)
	if !found(all) {
		t.Fatal("a token of data * finds a skill of the workspace by memory_search")
	}
	themes(all, 200)
	if code, out := e.As(all).Call("deck.document_save", map[string]any{"name": "notes/mine.md", "kind": "doc", "text": "x"}); code != 403 ||
		!strings.Contains(string(out), "only when its modules right is *") {
		t.Fatalf("data * reads the workspace's documents and changes none: %d %s", code, out)
	}

	_, acts := e.TokenWith(map[string]any{"name": "acts", "commands": deck, "modules": []string{"*"}})
	reads(acts, map[string]any{"name": skill})
	e.As(acts).Must("deck.document_save", map[string]any{"name": "notes/mine.md", "kind": "doc", "text": "x"}, nil)

	reaches := map[string]string{}
	for _, r := range harness.BlockData[[]harness.ScreenRow](t, e.SettingsBlock("Automation tokens", nil)["rows"]) {
		reaches[r.Cells[0].(string)], _ = r.Details[0].(string)
	}
	if r := reaches["reader"]; !strings.Contains(r, "reads the data of: notes") || strings.Contains(r, "skills, themes and notes") {
		t.Fatalf("the reader's details say it reads notes and no document of the workspace: %q", r)
	}
	if r := reaches["all"]; !strings.Contains(r, "deck.document_get") || !strings.Contains(r, "reads the skills, themes and notes of deck") {
		t.Fatalf("the details of a token of data * name its commands and the workspace's documents: %q", r)
	}
}
