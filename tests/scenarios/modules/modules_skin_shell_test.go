package modules

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// shellPhrase is the words of deck's refusal and warning of a skin that sets the card's shell.
const shellPhrase = "the card's shell is the theme's alone"

// TestASkinCannotSetTheCardsShell: a skin with a fill, a border or layers is refused on save with deck's phrase; one
// stored before is read with the warning and without those parts, its glow kept. spec: SCR-026, DSCR-031
func TestASkinCannotSetTheCardsShell(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("tasks", harness.Manifest(`{"collections": [{"name": "tasks", "description": "A task.", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "widget": {"name": "card", "sizes": ["1x1"], "out": [{"name": "open", "title": "Open", "type": "number", "source": {"collection": "tasks"}}]}}`))
	var th struct {
		Name     string
		Revision int64
	}
	e.Must("deck.theme_get", nil, &th)
	save := func(text string) (int, []byte) {
		return e.Call("deck.document_save", map[string]any{"project": "tasks", "name": "skins/card.json", "kind": "doc", "text": text, "reason": "by hand"})
	}
	head := fmt.Sprintf(`"theme": %q, "revision": %d`, th.Name, th.Revision)
	for part, look := range map[string]string{
		"look.fill":          `"look": {"fill": "rgba(40, 90, 200, 0.3)", "glow": 0.4}`,
		"states.late.border": `"look": {"glow": 0.4}, "states": {"late": {"border": "#fff"}}`,
		"layers":             `"look": {"glow": 0.4}, "layers": [{"picture": "a.png"}]`,
		"look.blur":          `"look": {"blur": 0.5}`,
		"look.float":         `"look": {"float": 0.5}`,
		"look.reflection":    `"look": {"reflection": 0.5}`,
	} {
		if code, out := save("{" + head + ", " + look + "}"); code != 422 || !strings.Contains(string(out), shellPhrase) || !strings.Contains(string(out), part) {
			t.Fatalf("a skin that sets %s is refused on save with deck's phrase: %d %s", part, code, out)
		}
	}

	// A skin stored before the rule is worn without its shell, with the warning; what makes it live stays.
	e.Must("deck.document_save", map[string]any{"project": "tasks", "name": "skins/card.json", "kind": "doc", "reason": "by hand",
		"text": "{" + head + `, "look": {"glow": 0.4}, "states": {"late": {"glow": 1}}}`}, nil)
	// Old data: a skin an older deck saved with the card's shell in it.
	e.SQL(`UPDATE document_revision SET text = ? WHERE document_id = (SELECT id FROM document WHERE name = 'skins/card.json')`,
		"{"+head+`, "look": {"fill": "#123", "border": "#fff", "glow": 0.4, "float": 0.5}, "states": {"late": {"fill": "red", "glow": 1}},
		"layers": [{"picture": "a.png"}]}`)
	var m struct {
		Root  string
		Nodes map[string]struct {
			Props  struct{ Warnings []string }
			Widget struct{ Skin json.RawMessage }
		}
	}
	e.Must("deck.widget_get", map[string]any{"project": "tasks"}, &m)
	root := m.Nodes[m.Root]
	if len(root.Props.Warnings) != 1 || !strings.Contains(root.Props.Warnings[0], shellPhrase) ||
		!strings.Contains(root.Props.Warnings[0], "look.fill, look.border, look.float, states.late.fill, layers") {
		t.Fatalf("a stored skin that sets the shell is read with the warning naming its parts: %v", root.Props.Warnings)
	}
	if !harness.SameJSON(root.Widget.Skin, json.RawMessage(`{"look": {"glow": 0.4}, "states": {"late": {"glow": 1}}}`)) {
		t.Fatalf("the skin is worn without the shell's parts, its glow and states kept: %s", root.Widget.Skin)
	}
}
