package browser

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"deck2/internal/provider"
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
	b.until("the commands of the project, unfolded", unfold("Commands"))
	b.until("the commands as cards", `[...document.querySelectorAll('[data-item]')].some((r) => r.innerText.includes('Collect'))`)
	b.shot("project-settings")
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.textContent.includes('Access')).click(), '')`)
	b.until("the folders and secrets of the project", `[...document.querySelectorAll('button')].some((x) => x.textContent.includes('Add a folder'))`)
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.textContent.includes('Advanced')).click(), '')`)
	b.until("its tools, read when their tab shows", `[...document.querySelectorAll('tr')].some((r) => r.innerText.includes('notes.post'))`)
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.textContent.includes('Module')).click(), '')`)
	b.eval(pressIn(item, "pause"))
	e.Until("the paused project", func() bool {
		var ps []struct {
			Name   string
			Paused bool
		}
		e.ProjectsOf(&ps)
		return len(ps) == 1 && ps[0].Paused
	})
	b.until("the paused project on its settings", itemOf("notes", "enabled, paused"))

	e.Project("plain", harness.PlainManifest)
	b.open(b.base + "/#/p/plain/settings")
	card := `[...document.querySelectorAll('[data-item]')].find((r) => r.innerText.includes('Work') && r.innerText.includes('fake') && r.querySelector('[data-verb="model"]'))`
	b.until("the model of a command on its card, with its change", card)
	b.eval(`(` + card + `.querySelector('[data-verb="model"]').click(), '')`)
	b.until("the picker of the model", `document.querySelector('[data-options]')`)
	b.eval(`(document.querySelector('[data-options]').click(), '')`)
	b.until("the models it may run on", `[...document.querySelectorAll('[role=option]')].some((o) => o.querySelector('[data-option="fake"]'))`)
	b.shot("project-settings-pick")
}

// TestRealBrowserModuleHeadBackAndMenu: a module of one screen shows its name once, a back arrow by it reaches the
// tiles, and its Files and Settings sit in a menu on the right, not among its tabs (SCR-014).
func TestRealBrowserModuleHeadBackAndMenu(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.TasksManifest)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/tasks/tasks")
	b.until("the module's head", `document.querySelector('[data-module-head]') && document.querySelector('[data-module-back]') && document.querySelector('[data-module-more]')`)
	if got := b.eval(`(() => { const places = document.querySelector('[data-places]');
		return [!places, !document.querySelector('a[href="#/p/tasks/settings"]:not([data-module-place])'), !document.querySelector('a[href="#/p/tasks/documents"]:not([data-module-place])')].join(' ') })()`); got != "true true true" {
		t.Fatalf("a module of one screen has no tab of the same name, and Files and Settings are no tabs: %s", got)
	}
	b.eval(`(document.querySelector('[data-module-more]').click(), '')`)
	b.until("Files and Settings in the menu on the right", `document.querySelector('[data-module-more-menu] [data-module-place="documents"]') && document.querySelector('[data-module-more-menu] [data-module-place="settings"]')`)
	if got := b.eval(`(() => { const head = document.querySelector('[data-module-head]').getBoundingClientRect(), more = document.querySelector('[data-module-more]').getBoundingClientRect();
		return String(more.left > head.right && more.right > innerWidth / 2) })()`); got != "true" {
		t.Fatalf("the menu sits on the right of the head: %s", got)
	}
	b.shot("module-head-menu")
	b.eval(`(document.querySelector('[data-module-more-menu] [data-module-place="settings"]').click(), '')`)
	b.until("the module's settings from the menu", `location.hash === '#/p/tasks/settings' && document.querySelector('[data-module-head]')`)
	b.eval(`(document.querySelector('[data-module-back]').click(), '')`)
	b.until("the back arrow reaches the tiles", `document.querySelector('[data-app="tasks"]') && !document.querySelector('[data-module-head]')`)
}

// TestRealBrowserRunsFilterSurvivesReload: a model picked in the filter of the Runs tab goes into the address, the
// History shows only its runs, and a reload keeps both (SCR-024).
func TestRealBrowserRunsFilterSurvivesReload(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	models := []string{"big", "small", "big"}
	var n atomic.Int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		m := models[(n.Add(1)-1)%int64(len(models))]
		c.Req.OnUsage(provider.Usage{RequestModel: m, Model: m, Input: 100, Output: 10})
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))
	p := e.Project("costs", harness.TestManifest([]string{harness.AgentCommand("check", "")}, nil))
	for range models {
		e.WaitState(e.Run(p, "check"), "done")
	}

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	b.Open(e, "#/deck/schedule?tab=Runs")
	history := `[...document.querySelectorAll('[data-block]')].find((x) => x.querySelector('[data-filter="model"]'))`
	rows := history + `?.querySelectorAll('tbody tr:not([data-row-more])').length`
	b.until("every run in the History", rows+` === 3`)
	b.pick(`[data-filter="model"]`, "big")
	b.until("the model in the address and only its runs", `location.hash.includes('model=big') && `+rows+` === 2 && !`+history+`.innerText.includes('small')`)
	b.eval(`(location.reload(), '')`)
	b.until("the filter and its runs after a reload", `location.hash.includes('model=big') && `+rows+` === 2
		&& document.querySelector('[data-filter="model"]')?.value === 'big'`)
	b.shot("runs-filter-reload")
}
