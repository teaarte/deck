package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestTheMemoryTabMapsMemoryWithButtons: Settings → Memory counts the parts of memory on the nodes of its diagram,
// and its lessons open and delete.
func TestTheMemoryTabMapsMemoryWithButtons(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithCLI(harness.NewCLI(t)), harness.WithCodex(harness.NewCodex(t)))
	e.Project("shop", harness.TestManifest([]string{harness.AgentCommand("collect", "")}, nil))
	e.Must("deck.document_save", map[string]any{"name": "memory/likes-tea.md", "kind": "memory",
		"text": harness.Fact("likes-tea", "user", "The owner drinks tea")}, nil)
	e.Must("deck.document_save", map[string]any{"name": "memory/MEMORY.md", "kind": "memory", "text": "- [Tea](likes-tea.md) — mornings\n"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/site-waits.md", "kind": "memory",
		"text": "---\nname: site-waits\ndescription: The site answers after a minute\ntype: lesson\nsource: process:1\ncommand: collect\n---\n\nWait a minute.\n"}, nil)

	type line struct {
		Title, Text, Meta, Details string
		Actions                    []struct{ Label, Command string }
	}
	lines := func(title string) []line {
		var ls []line
		if err := json.Unmarshal(e.SettingsBlock(title, map[string]any{"tab": "Memory"})["items"], &ls); err != nil {
			t.Fatalf("%s: %v", title, err)
		}
		return ls
	}
	labels := func(l line) string {
		var out []string
		for _, a := range l.Actions {
			out = append(out, a.Label)
		}
		return strings.Join(out, ",")
	}

	parts := map[string]line{}
	for _, l := range lines("What feeds what") {
		parts[l.Title] = l
	}
	if p := parts["The owner's memory"]; p.Text != "1 facts, 0 lessons" || p.Meta != "1 of 150 index lines" {
		t.Fatalf("the owner's memory is counted: %+v", parts)
	}
	if p := parts["Sleep"]; !strings.Contains(p.Meta, "0 runs lately") {
		t.Fatalf("sleep counts its runs: %+v", p)
	}
	if p := parts["Own memory of the agents"]; p.Text != "Off: Claude Code, Codex, Goose keep no memory of their own; deck keeps the one" ||
		!strings.Contains(p.Details, "Codex: features.memories=false") || !strings.Contains(p.Details, "Goose: EXTENSIONS=") {
		t.Fatalf("the agents keep no memory of their own: %+v", p)
	}

	e.Must("deck.document_save", map[string]any{"name": "memory/likes-coffee.md", "kind": "memory",
		"text": harness.Fact("likes-coffee", "user", "The owner drinks coffee after lunch")}, nil)
	var skill struct{ Text string }
	e.Must("deck.document_get", map[string]any{"name": "skills/memory/SKILL.md"}, &skill)
	e.Must("deck.document_save", map[string]any{"name": "skills/memory/SKILL.md", "text": skill.Text + "\nThe owner's own line.\n"}, nil)
	// A revision of deck after the owner's, as Ship leaves one when it merges what it ships.
	e.PlantRevision("", "skills/memory/SKILL.md", skill.Text+"\nThe owner's own line.\nDeck's new line.\n")
	for _, l := range lines("What feeds what") {
		if l.Title == "Skills" && !strings.HasSuffix(l.Text, "1 changed by you") {
			t.Fatalf("a skill the owner edited counts while deck wrote after them: %+v", l)
		}
	}

	ls := lines("Lessons")
	if len(ls) != 1 || ls[0].Title != "site-waits" || labels(ls[0]) != "Open,Delete" || ls[0].Meta != "shop · confirmed 1, read 0" || !strings.HasPrefix(ls[0].Details, "collect") {
		t.Fatalf("a lesson opens and deletes, its command under details: %+v", ls)
	}

	var r struct{ Process int64 }
	e.Must("master.sleep", map[string]any{}, &r)
	e.WaitState(r.Process, "done")
	for _, l := range lines("What feeds what") {
		if l.Title == "Sleep" && !strings.Contains(l.Meta, "1 runs lately") {
			t.Fatalf("sleep counts its run: %+v", l)
		}
	}
}
