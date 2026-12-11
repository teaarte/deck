package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserScheduleInThePickedLook: on a desk and a phone Schedule is deck's blocks, no frame: a Module
// drop-down on top whose pick changes the rows, Next a row a chain with how often in words; Runs says when and by
// whom; "Look into an error" lands on Runs with its filters shown. spec: SCR-024, DSCR-020
func TestRealBrowserScheduleInThePickedLook(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("news", harness.Manifest(`{"title": "Morning news", "commands": [
    {"name": "collect", "title": "Collect the news", "description": "Reads the feeds.", "input": {"type": "object", "properties": {}}, "executor": {"type": "agent", "prompt": "Collect."}, "result": {"type": "object", "properties": {}}},
    {"name": "summarize", "title": "Sum it up", "description": "Writes the gist.", "input": {"type": "object", "properties": {"process": {"type": "integer"}}}, "executor": {"type": "agent", "prompt": "Sum."}, "result": {"type": "object", "properties": {}}}],
  "triggers": [{"command": "collect", "cron": "0 9 * * *"}, {"command": "summarize", "after": "collect"}]}`))
	e.Project("prices", harness.TestManifest([]string{harness.AgentCommand("watch", "")}, []string{`{"command": "watch", "cron": "*/30 * * * *"}`}))
	e.WaitState(e.Start("prices", "watch", map[string]any{}), "done")
	rows := `[...document.querySelectorAll('[data-table] tbody tr')].filter((x) => x.offsetParent && x.closest('[data-block]')?.innerText.includes('Next runs'))`
	module := `[...document.querySelectorAll('[data-filter="project"]')].find((x) => x.offsetParent)`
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
		b.pick(`[data-filter="project"]`, "news")
		b.until(size.name+": a module picked leaves its rows", rows+`.length === 1 && !`+rows+`.some((x) => x.innerText.includes('watch'))`)
		b.pick(`[data-filter="project"]`, "All")
		b.until(size.name+": all again", rows+`.some((x) => x.innerText.includes('watch'))`)

		b.Open(e, "#/deck/schedule?tab=Runs")
		b.until(size.name+": a run says when it started", `[...document.querySelectorAll('[data-table] th')].some((x) => x.innerText.includes('Started'))
			&& [...document.querySelectorAll('[data-table] tbody tr')].some((x) => x.innerText.includes('watch') && /ago|now/.test(x.innerText))`)
		b.shot("schedule-runs-" + size.name)
	}

	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/settings?tab=Memory")
	const node = `[data-node="on_error"] [data-item]`
	b.until("the node of the errors", `document.querySelector('`+node+`')`)
	b.eval(`(document.querySelector('` + node + `').click(), '')`)
	b.until("Look into an error lands on Runs", `location.hash.startsWith('#/deck/schedule') && location.hash.includes('tab=Runs')`)
	shown := func(field string) string {
		return `[...document.querySelectorAll('[data-filter="` + field + `"]')].some((x) => x.offsetParent && x.getAttribute('data-value') === new URLSearchParams(location.hash.split('?')[1]).get('` + field + `'))`
	}
	b.until("the command it lands on is shown", shown("command"))
	if b.eval(`String(new URLSearchParams(location.hash.split('?')[1]).has('state'))`) == "true" {
		b.until("the state it lands on is shown", shown("state"))
	}
	b.shot("schedule-errors")
}
