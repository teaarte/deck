package browser

import (
	"context"
	"slices"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/store"
	"deck2/tests/harness"
)

// TestRealBrowserScheduleInThePickedLook: Schedule is deck's blocks: a Module pick changes Next runs, Runs says when
// and by whom and a Period pick narrows it, "Look into an error" lands on Runs with its filters on top. spec: SCR-024, DSCR-020
func TestRealBrowserScheduleInThePickedLook(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	// A failed watch makes the master look into it, which fails too, so its node of errors links to the failed runs.
	agent := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "watch" {
			return provider.Fail(fault.TaskFailed, "the feed is down")
		}
		return harness.Ok(ctx, c)
	}}
	master := &harness.Fake{ProviderName: "backup", Script: func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the master is down")
	}}
	e := harness.New(t, harness.WithProvider(agent, master))
	e.UseModels("master.on_error", "backup")
	news := e.Project("news", harness.Manifest(`{"title": "Morning news", "commands": [
    {"name": "collect", "title": "Collect the news", "description": "Reads the feeds.", "input": {"type": "object", "properties": {}}, "executor": {"type": "agent", "prompt": "Collect."}, "result": {"type": "object", "properties": {}}},
    {"name": "summarize", "title": "Sum it up", "description": "Writes the gist.", "input": {"type": "object", "properties": {"process": {"type": "integer"}}}, "executor": {"type": "agent", "prompt": "Sum."}, "result": {"type": "object", "properties": {}}}],
  "triggers": [{"command": "collect", "cron": "0 9 * * *"}, {"command": "summarize", "after": "collect"}]}`))
	e.Project("prices", harness.TestManifest([]string{harness.AgentCommand("watch", "")}, []string{`{"command": "watch", "cron": "*/30 * * * *"}`}))
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": false}, nil)
	e.WaitState(e.Start("prices", "watch", map[string]any{}), "error")
	e.Until("the master looked into the failure and failed", func() bool {
		return slices.ContainsFunc(e.RunsOf("master", "on_error"), func(p harness.Proc) bool { return p.State == "error" })
	})
	old := store.Time(time.Now().Add(-240 * time.Hour))
	// A run of ten days ago, which a Period of today leaves out; deck starts no run in the past.
	e.SQL(`INSERT INTO process (project_id, command, kind, state, started_at, finished_at) VALUES (?, 'collect', 'agent', 'done', ?, ?)`, news, old, old)
	history := `[...document.querySelectorAll('[data-table] tbody tr')].filter((x) => x.offsetParent && x.closest('[data-block]')?.innerText.includes('History'))`
	rows := `[...document.querySelectorAll('[data-table] tbody tr')].filter((x) => x.offsetParent && x.closest('[data-block]')?.innerText.includes('Next runs'))`
	module := `[...document.querySelectorAll('[data-top-filter="project"]')].find((x) => x.offsetParent)`
	b := Open(t)
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1440, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.w, "height": size.h})
		b.Open(e, "#/deck/schedule")
		b.until(size.name+": a chain in one row", rows+`.some((x) => x.innerText.includes('Collect the news → Sum it up'))`)
		if got := b.eval(`String(document.querySelectorAll('iframe').length)`); got != "0" {
			t.Fatalf("%s: Schedule draws no frame: %s", size.name, got)
		}
		if size.name == "desktop" {
			b.until(size.name+": how often in words", rows+`.some((x) => x.innerText.includes('Every 30 minutes'))`)
		}
		b.until(size.name+": the Module drop-down on top", module)
		b.until(size.name+": nothing goes past the edge", `document.documentElement.scrollWidth <= window.innerWidth + 1`)
		b.shot("schedule-agenda-" + size.name)
		b.pick(`[data-top-filter="project"]`, "Morning news")
		b.until(size.name+": a module picked leaves its rows", rows+`.length === 1 && !`+rows+`.some((x) => x.innerText.includes('watch'))`)
		b.pick(`[data-top-filter="project"]`, "All")
		b.until(size.name+": all again", rows+`.some((x) => x.innerText.includes('watch'))`)

		b.Open(e, "#/deck/schedule?tab=Runs")
		b.until(size.name+": a run says when it started", `[...document.querySelectorAll('[data-table] th')].some((x) => x.innerText.includes('Started'))
			&& [...document.querySelectorAll('[data-table] tbody tr')].some((x) => x.innerText.includes('watch') && /ago|now/.test(x.innerText))`)
		b.shot("schedule-runs-" + size.name)
		b.until(size.name+": the run of ten days ago is listed", history+`.some((x) => x.innerText.includes('news'))`)
		b.pick(`[data-top-filter="period"]`, "Today")
		b.until(size.name+": a Period of today leaves it out", `location.hash.includes('period=')
			&& !`+history+`.some((x) => x.innerText.includes('news')) && `+history+`.some((x) => x.innerText.includes('watch'))`)
	}

	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/settings?tab=Memory")
	const node = `[data-node="on_error"] [data-item]`
	b.until("the node of the errors", `document.querySelector('`+node+`')`)
	b.eval(`(document.querySelector('` + node + `').click(), '')`)
	b.until("Look into an error lands on Runs", `location.hash.startsWith('#/deck/schedule') && location.hash.includes('tab=Runs')`)
	// A filter in view shows its pick in its drop-down; one under More, set, stands in the row as a chip.
	shown := func(field, want, text string) string {
		return `([...document.querySelectorAll('[data-top-filter="` + field + `"]')].some((x) => x.offsetParent && x.getAttribute('data-value') === '` + want + `')
			|| [...document.querySelectorAll('[data-filter-chip="` + field + `"]')].some((x) => x.offsetParent && x.innerText.includes('` + text + `')))
			&& new URLSearchParams(location.hash.split('?')[1]).get('` + field + `') === '` + want + `'`
	}
	b.until("the command it lands on is shown on top, as a chip of its title", shown("command", "on_error", "Look into an error"))
	b.until("the state it lands on is shown on top", shown("state", "error", "error"))
	if got := b.eval(`String(document.querySelectorAll('[data-filter]').length)`); got != "0" {
		t.Fatalf("Runs has no drop-downs of a block, only those on top: %s", got)
	}
	b.shot("schedule-errors")
}
