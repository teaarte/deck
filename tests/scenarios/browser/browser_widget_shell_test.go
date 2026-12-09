package browser

import (
	"encoding/json"
	"fmt"
	"testing"

	"deck2/tests/harness"
)

// shellOf is the shell a card's widget wears: its background color, border, radius and shadow.
const shellOf = `JSON.stringify([...document.querySelectorAll('[data-cell] [data-widget-view]')].map((w) => {
  const s = getComputedStyle(w);
  return { cell: w.closest('[data-cell]').dataset.cell, skin: w.dataset.skin, background: s.backgroundColor, fill: s.getPropertyValue('--surface-fill').trim(),
    border: [s.borderTopWidth, s.borderTopStyle, s.borderTopColor].join(' '), radius: s.borderTopLeftRadius, shadow: s.boxShadow };
}))`

// TestRealBrowserEveryCardWearsOneShell: two cards whose stored skins differ, one stored with a fill and a border of
// its own, and a card with no skin wear the same background, border, radius and shadow, the theme's. spec: SCR-026, DSCR-031
func TestRealBrowserEveryCardWearsOneShell(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	var th struct {
		Name     string
		Revision int64
	}
	e.Must("deck.theme_get", nil, &th)
	head := fmt.Sprintf(`"theme": %q, "revision": %d`, th.Name, th.Revision)
	for i, look := range []string{`"look": {"glow": 0.9}, "states": {"busy": {"glow": 1}}`, `"look": {"particles": 0.5}`, ""} {
		name := fmt.Sprintf("lab%d", i)
		e.Project(name, harness.WidgetsOfWork)
		e.Must("deck.record_upsert", map[string]any{"project": name, "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a", "n": 1})}, nil)
		if look != "" {
			e.Must("deck.document_save", map[string]any{"project": name, "name": "skins/card.json", "kind": "doc", "reason": "by hand",
				"text": "{" + head + ", " + look + "}"}, nil)
		}
	}
	// A skin stored before deck refused the shell, with a dark fill and a light border of its own.
	e.SQL(`UPDATE document_revision SET text = ? WHERE document_id = (SELECT d.id FROM document d JOIN project p ON p.id = d.project_id
		WHERE p.name = 'lab1' AND d.name = 'skins/card.json')`,
		"{"+head+`, "look": {"fill": "rgba(10, 20, 90, 0.9)", "border": "#ffcc00", "float": 1, "blur": 1, "particles": 0.5}}`)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "")
	b.until("the three cards, two in their skins", `document.querySelectorAll('[data-cell] [data-widget-view]').length === 3 &&
		document.querySelectorAll('[data-cell] [data-widget-view][data-skin="own"]').length === 2`)
	b.shot("widget-one-shell")
	var cards []map[string]string
	if err := json.Unmarshal([]byte(b.eval(shellOf)), &cards); err != nil {
		t.Fatal(err)
	}
	for _, c := range cards[1:] {
		for _, k := range []string{"background", "fill", "border", "radius", "shadow"} {
			if c[k] != cards[0][k] {
				t.Fatalf("every card wears one %s, the theme's: %v", k, cards)
			}
		}
	}
}
