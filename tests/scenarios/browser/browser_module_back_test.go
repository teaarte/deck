package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserAModuleHasItsArrowBack: a module's screen has the arrow back to the desktop at the top, beside the
// module's name, and it leads to the desktop; an open record shows only its own way back (SCR-014).
func TestRealBrowserAModuleHasItsArrowBack(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.TasksManifest)
	e.Project("web", harness.WebNotes)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha"})}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/tasks/tasks")
	b.until("the module's arrow back", `document.querySelector('[data-module-back]') && document.querySelector('[data-module-head]')`)
	if got := b.eval(`(() => { const back = document.querySelector('[data-module-back]').getBoundingClientRect(),
		head = document.querySelector('[data-module-head]').getBoundingClientRect();
		return [back.top < 200, back.right <= head.left, back.bottom > head.top && back.top < head.bottom].join(' ') })()`); got != "true true true" {
		t.Fatalf("the arrow sits at the top, left of the module's name and on its line: %s", got)
	}
	b.shot("module-back")
	b.eval(`(document.querySelector('[data-module-back]').click(), '')`)
	b.until("the arrow leads to the desktop", `location.hash === '#/deck/apps' && document.querySelector('[data-app="tasks"]') && !document.querySelector('[data-module-back]')`)

	b.open(b.base + "/?w=1400#/p/web/main")
	b.until("the notes with a way to open one", `[...document.querySelectorAll('[data-block] tr button')].some((x) => x.innerText.includes('Open')) && document.querySelector('[data-module-back]')`)
	b.eval(`([...document.querySelectorAll('[data-block] tr button')].find((x) => x.innerText.includes('Open')).click(), '')`)
	b.until("an open record shows only its own way back", `/^#\/p\/web\/note\/\d+/.test(location.hash) && document.querySelector('[data-back]') && !document.querySelector('[data-module-back]')`)
}
