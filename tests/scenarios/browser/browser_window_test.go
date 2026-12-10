package browser

import (
	"encoding/json"
	"fmt"
	"testing"

	"deck2/tests/harness"
)

var windowManifest = harness.Manifest(`{"title": "Long", "icon": "list",
  "collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title", "schema": {"type": "object", "required": ["title"],
    "properties": {"title": {"type": "string"}, "note": {"type": "string"}}}}],
  "commands": [{"name": "tell", "title": "Tell", "description": "Tells the owner.", "result": {"type": "object"},
    "executor": {"type": "agent", "prompt": "Tell."}}],
  "screens": [
    {"name": "main", "title": "Long", "blocks": [
      {"type": "dialog", "name": "rows", "title": "All notes", "icon": "list", "blocks": [
        {"type": "stat", "title": "Notes", "source": {"collection": "notes"}},
        {"type": "table", "title": "Notes", "source": {"collection": "notes"}, "columns": [{"label": "Title", "bind": "title"}, {"label": "Note", "bind": "note"}]}]},
      {"type": "dialog", "name": "short", "title": "A form", "blocks": [{"type": "form", "title": "Tell", "command": "tell"}]},
      {"type": "actions", "title": "More", "actions": [{"label": "Tell", "command": "tell", "confirm": true}]}]}],
  "menu": ["main"]
}`)

// windowOf is the window around the element sel finds: its width tier, its sizes and those of the page, and the
// scroll and client heights of its content, body, region and table scroller.
func windowOf(sel string) string {
	return `JSON.stringify((() => { const c = document.querySelector('` + sel + `')?.closest('.mantine-Modal-content');
		if (!c) return {};
		const r = c.getBoundingClientRect(), of = (x) => x ? [x.scrollHeight, x.clientHeight] : null, t = c.querySelector('[data-table-scroll]');
		return { width: c.closest('[data-window]')?.dataset.window ?? '', w: r.width, h: r.height, bottom: r.bottom, vw: innerWidth, vh: innerHeight,
			content: of(c), body: of(c.querySelector('.mantine-Modal-body')), region: of(c.querySelector('[data-window-scroll]')), table: of(t),
			rows: c.querySelectorAll('tbody tr').length } })())`
}

type windowShape struct {
	Width                 string
	W, H, Bottom, VW, VH  float64
	Content, Body, Region []float64
	Table                 []float64
	Rows                  int
}

func readWindow(t *testing.T, b *playwright, sel string) windowShape {
	t.Helper()
	var w windowShape
	raw := b.eval(windowOf(sel))
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatalf("the window's numbers: %v %s", err, raw)
	}
	return w
}

// still says whether a pair of scroll and client heights has nothing to scroll.
func still(p []float64) bool { return len(p) == 2 && p[0] <= p[1]+1 }

// TestRealBrowserAWindowNeverScrolls (SCR-044): a dialog with a 200-row table neither scrolls as a whole nor as its
// body, the table scrolls in its place; each of the three widths; full screen on a phone; the island's dialog too.
func TestRealBrowserAWindowNeverScrolls(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("long", windowManifest)
	var rows []map[string]any
	for i := 0; i < 200; i++ {
		rows = append(rows, map[string]any{"title": fmt.Sprintf("Note %03d", i), "note": "a line of the note"})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "long", "collection": "notes", "records": harness.Jsonl(rows...)}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1000, "height": 700})
	b.Open(e, "#/p/long/main")
	b.until("the dialogs' buttons", `document.querySelector('[data-dialog-open="rows"]') && document.querySelector('[data-dialog-open="short"]')`)

	table := func(name string) windowShape {
		t.Helper()
		b.eval(`(document.querySelector('[data-dialog-open="rows"]').click(), '')`)
		b.until(name+": the table in its window", `document.querySelectorAll('[data-dialog="rows"] tbody tr').length >= 20`)
		w := readWindow(t, b, `[data-dialog="rows"] [data-table]`)
		t.Logf("%s: %+v", name, w)
		if !still(w.Content) || !still(w.Body) || !still(w.Region) {
			t.Errorf("%s: the window, its body and its region do not scroll: %+v", name, w)
		}
		if len(w.Table) != 2 || w.Table[0] <= w.Table[1] {
			t.Errorf("%s: the table scrolls in its place: %+v", name, w)
		}
		if got := b.eval(`(() => { const s = document.querySelector('[data-dialog="rows"] [data-table-scroll]'); s.scrollTop = 300; return String(s.scrollTop > 0) })()`); got != "true" {
			t.Errorf("%s: the table's rows scroll: %s", name, got)
		}
		if w.Bottom > w.VH+1 {
			t.Errorf("%s: the window ends inside the page: %+v", name, w)
		}
		b.call("browser_press_key", map[string]any{"key": "Escape"})
		b.until(name+": the window closed", `!document.querySelector('[data-dialog="rows"] .mantine-Modal-content')`)
		return w
	}

	w := table("a table at 1000×700")
	if w.Width != "full" || w.W < 0.85*w.VW || w.W > w.VW {
		t.Errorf("a window with a table is full width: %+v", w)
	}

	b.eval(`(document.querySelector('[data-dialog-open="short"]').click(), '')`)
	b.until("the form in its window", `document.querySelector('[data-dialog="short"] [data-form], [data-dialog="short"] form')`)
	w = readWindow(t, b, `[data-dialog="short"] [data-window-scroll]`)
	if w.Width != "wide" || w.W < 740 || w.W > 780 || !still(w.Content) || !still(w.Body) {
		t.Errorf("a screen's dialog is wide and does not scroll: %+v", w)
	}
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the form's window closed", `!document.querySelector('[data-dialog="short"] .mantine-Modal-content')`)

	b.eval(`([...document.querySelectorAll('button')].find((x) => x.innerText.trim() === 'Tell').click(), '')`)
	b.until("the question before the call", `document.querySelector('[data-confirm]')`)
	w = readWindow(t, b, `[data-confirm]`)
	if w.Width != "narrow" || w.W < 460 || w.W > 500 || !still(w.Content) || !still(w.Body) {
		t.Errorf("a question is narrow and does not scroll: %+v", w)
	}
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the question closed", `!document.querySelector('[data-confirm]')`)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	w = table("a table on a phone")
	if w.W < w.VW-1 || w.H < w.VH-1 {
		t.Errorf("on a phone a window takes the whole screen: %+v", w)
	}

	b.call("browser_resize", map[string]any{"width": 1000, "height": 700})
	b.Open(e, "#/")
	b.until("a calm island", islandEl+`?.dataset.island && `+islandStill)
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the island reaches it: %s", got)
	}
	button := todayPanel + `?.querySelector('[data-dialog-open="changes"]')`
	b.until("Today with its dialog's button", button)
	b.eval(`(` + button + `.click(), '')`)
	b.until("the island's dialog", `document.querySelector('[data-dialog="changes"] [role=tab]')`)
	w = readWindow(t, b, `[data-dialog="changes"] [role=tab]`)
	t.Logf("the island's dialog: %+v", w)
	if w.Width != "full" || w.W < 0.85*w.VW || !still(w.Content) || !still(w.Body) {
		t.Errorf("the island's dialog is one of the windows, full width with its table, and does not scroll: %+v", w)
	}
}
