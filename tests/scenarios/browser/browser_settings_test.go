package browser

import (
	"fmt"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserProjectSettings opens the settings of a project from the Projects tab in the real browser: its
// commands with a picker of their model, its tools beside its folders, and its pause button pauses it.
func TestRealBrowserProjectSettings(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("notes", harness.NotesManifest)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/deck/settings?tab=Modules")
	item := itemOf("notes", "")
	b.until("the project in the Projects tab", item)
	b.eval(pressIn(item, "settings"))
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.textContent.includes('Models')).click(), '')`)
	b.until("the works of the project as cards", `[...document.querySelectorAll('[data-item]')].some((r) => r.innerText.includes('Collect'))`)
	b.shot("project-settings")
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.textContent.includes('Access')).click(), '')`)
	b.until("the folders and secrets of the project", `[...document.querySelectorAll('button')].some((x) => x.textContent.includes('Add a folder'))`)
	b.unfold("Tools")
	b.until("its tools, read when their tab shows", `[...document.querySelectorAll('tr')].some((r) => r.innerText.includes('notes.post'))`)
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.textContent.includes('General')).click(), '')`)
	b.eval(pressIn(item, "pause"))
	b.until("the pause asks for its term", `document.querySelector('[data-form="deck.project_pause"] [data-submit]')`)
	b.eval(`(document.querySelector('[data-form="deck.project_pause"] [data-submit]').click(), '')`)
	e.Until("the paused project", func() bool {
		var ps []struct {
			Name   string
			Paused bool
		}
		e.ProjectsOf(&ps)
		return len(ps) == 1 && ps[0].Paused
	})
	b.until("the paused project on its settings, its state a title", itemOf("notes", "Paused"))

	e.Project("plain", harness.PlainManifest)
	b.open(b.base + "/#/p/plain/settings?tab=Models")
	card := `[...document.querySelectorAll('[data-item]')].find((r) => r.innerText.includes('Work') && r.innerText.includes('fake') && r.querySelector('[data-verb="model"]'))`
	b.until("the model of a command on its card, with its change", card)
	b.eval(`(` + card + `.querySelector('[data-verb="model"]').click(), '')`)
	b.until("the picker of the model", `document.querySelector('[data-options]')`)
	b.eval(`(document.querySelector('[data-options]').click(), '')`)
	b.until("the models it may run on", `[...document.querySelectorAll('[role=option]')].some((o) => o.querySelector('[data-option="fake"]'))`)
	b.shot("project-settings-pick")
}

// TestRealBrowserModuleHeadBackAndMenu: a module of one screen shows its name once; its Settings sit in a menu on the
// right, with no Files and no menu on the settings; an open record leads back (SCR-014).
func TestRealBrowserModuleHeadBackAndMenu(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.TasksManifest)
	e.Project("web", harness.WebNotes)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha"})}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/tasks/tasks")
	b.until("the module's head", `document.querySelector('[data-module-head]') && document.querySelector('[data-module-more]') && document.querySelector('[data-dock-home]')`)
	if got := b.eval(`(() => { const places = document.querySelector('[data-places]');
		return [!places, !document.querySelector('a[href="#/p/tasks/settings"]:not([data-module-place])'), !document.querySelector('a[href="#/p/tasks/documents"]:not([data-module-place])'),
			[...document.querySelectorAll('[data-main] *')].filter((x) => x.childElementCount === 0 && x.offsetParent && x.textContent.trim() === 'tasks').length].join(' ') })()`); got != "true true true 1" {
		t.Fatalf("a module of one screen has no tab of the same name, its name once, and Files and Settings are no tabs: %s", got)
	}
	b.eval(`(document.querySelector('[data-module-more]').click(), '')`)
	b.until("Settings in the menu on the right", `document.querySelector('[data-module-more-menu] [data-module-place="settings"]')`)
	if got := b.eval(`String(!document.querySelector('[data-module-more-menu] [data-module-place="documents"]'))`); got != "true" {
		t.Fatal("Files is a tab of the settings, not in the menu")
	}
	if got := b.eval(`(() => { const head = document.querySelector('[data-module-head]').getBoundingClientRect(), more = document.querySelector('[data-module-more]').getBoundingClientRect();
		return String(more.left > head.right && more.right > innerWidth / 2) })()`); got != "true" {
		t.Fatalf("the menu sits on the right of the head: %s", got)
	}
	b.shot("module-head-menu")
	b.eval(`(document.querySelector('[data-module-more-menu] [data-module-place="settings"]').click(), '')`)
	b.until("the module's settings from the menu", `location.hash === '#/p/tasks/settings' && document.querySelector('[data-module-head]')`)
	if got := b.eval(`String(!document.querySelector('[data-module-more]'))`); got != "true" {
		t.Fatal("the settings screen offers no Settings in its menu, so no menu")
	}
	b.eval(`(document.querySelector('[data-dock-home]').click(), '')`)
	b.until("the dock's desktop icon reaches the tiles", `document.querySelector('[data-app="tasks"]') && !document.querySelector('[data-module-head]')`)

	for _, size := range [][2]int{{1400, 900}, {390, 844}} {
		b.call("browser_resize", map[string]any{"width": size[0], "height": size[1]})
		b.open(b.base + fmt.Sprintf("/?w=%d#/p/web/main", size[0]))
		b.until("the notes with a way to open one", `[...document.querySelectorAll('[data-block] tr button')].some((x) => x.innerText.includes('Open')) && document.querySelector('[data-dock]')`)
		if got := b.eval(`String(!document.querySelector('[data-back]'))`); got != "true" {
			t.Fatalf("%dx%d no record's way back on a module's screen", size[0], size[1])
		}
		b.shot(fmt.Sprintf("module-head-%d", size[0]))
		b.eval(`([...document.querySelectorAll('[data-block] tr button')].find((x) => x.innerText.includes('Open')).click(), '')`)
		b.until("an open record has its way back", `/^#\/p\/web\/note\/\d+/.test(location.hash) && document.querySelector('[data-back]')`)
		b.eval(`(document.querySelector('[data-back]').click(), '')`)
		b.until("the record's way back leads to the module's screen", `location.hash === '#/p/web/main' && document.querySelector('[data-block] table')`)
	}
}

// TestRealBrowserRunsFilterSurvivesReload: an account picked in the Model filter of the Runs tab goes into the address,
// the History shows only the runs it answered, and a reload keeps both (SCR-024).
func TestRealBrowserRunsFilterSurvivesReload(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	// The second run hands in its result with no call of a model, so no account answered it.
	f := harness.NewACP(t)
	f.StreamText(4, harness.AcpTurn(`{"n": 1}`))
	f.StreamText(5, harness.AcpStream(harness.AcpInit, `{"reply": "session/new", "result": {"sessionId": "s-2"}}`, `{"reply": "session/prompt"}`,
		`{"mcp": {"tool": "result_submit", "arguments": {"result": {"n": 2}}}}`, `{"end": "end_turn"}`))
	f.StreamText(6, harness.AcpTurn(`{"n": 3}`))
	e := harness.New(t, harness.WithACP(f, harness.AcpLLM(t)))
	p := e.AcpProject("costs", harness.TestManifest([]string{harness.AgentCommand("check", "")}, nil))
	for range 3 {
		e.WaitState(e.Run(p, "check"), "done")
	}

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/deck/schedule?tab=Runs")
	history := `[...document.querySelectorAll('[data-block]')].find((x) => x.offsetParent && x.querySelector('[data-table]') && x.innerText.includes('History'))`
	rows := history + `?.querySelectorAll('tbody tr:not([data-row-more])').length`
	// Model waits under More; set, it stands in the row as a chip.
	chip := `[...document.querySelectorAll('[data-filter-chip="model"]')].find((x) => x.offsetParent)`
	b.until("every run in the History", rows+` === 3`)
	b.eval(`([...document.querySelectorAll('[data-filters-more]')].find((x) => x.offsetParent).click(), '')`)
	b.until("the filters under More", `document.querySelector('[data-top-filter="model"]')`)
	b.pick(`[data-top-filter="model"]`, "acp")
	b.until("the account in the address and only its runs", `location.hash.includes('model=acp') && `+rows+` === 2`)
	b.eval(`(location.reload(), '')`)
	b.until("the filter and its runs after a reload", `location.hash.includes('model=acp') && `+rows+` === 2
		&& `+chip+`?.innerText.includes('acp')`)
	b.shot("runs-filter-reload")
}
