package owner

import (
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestAModuleMemoryIsApartFromItsFiles: a module's Files list its documents but not its memory, which the memory
// read lists and the memory map counts on a row with the module's title and icon.
func TestAModuleMemoryIsApartFromItsFiles(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("shop", harness.ManifestWith(harness.TestManifest([]string{harness.AgentCommand("collect", "")}, nil),
		`"title": "Shop", "icon": "shopping-cart"`))
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/site-waits.md", "kind": "memory",
		"text": harness.Fact("site-waits", "project", "The site answers after a minute")}, nil)
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/MEMORY.md", "kind": "memory",
		"text": "- [Site](site-waits.md) — waits\n"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "notes.md", "kind": "doc", "text": "A note."}, nil)

	var folder struct {
		Entries []struct {
			Name    string
			DocKind string `json:"doc_kind"`
		}
	}
	e.Must("deck.files_folder_list", map[string]any{"path": "shop/documents"}, &folder)
	var names []string
	for _, d := range folder.Entries {
		if d.DocKind == "memory" {
			t.Fatalf("a module's Files list no memory document: %+v", folder.Entries)
		}
		names = append(names, d.Name)
	}
	if !slices.Contains(names, "notes.md") {
		t.Fatalf("a module's Files still list its other documents: %v", names)
	}

	var mem []struct{ Name string }
	e.Must("deck.documents_list", map[string]any{"project": "shop", "kind": "memory"}, &mem)
	if len(mem) != 2 {
		t.Fatalf("the memory read lists the module's memory: %+v", mem)
	}

	var m struct {
		Projects []struct {
			Project, Title, Icon string
			Facts                int
			IndexLines           int `json:"index_lines"`
		}
	}
	e.Must("deck.memory_map", map[string]any{}, &m)
	i := slices.IndexFunc(m.Projects, func(r struct {
		Project, Title, Icon string
		Facts                int
		IndexLines           int `json:"index_lines"`
	}) bool {
		return r.Project == "shop"
	})
	if i < 0 || m.Projects[i].Title != "Shop" || m.Projects[i].Icon != "shopping-cart" || m.Projects[i].Facts != 1 || m.Projects[i].IndexLines != 1 {
		t.Fatalf("the memory map has a row of the module with its title, icon and counts: %+v", m.Projects)
	}
}
