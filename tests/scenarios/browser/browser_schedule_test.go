package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserScheduleInThePickedLook: on a desk and a phone Schedule is an agenda of deck's blocks, no frame: the
// lines under their day, how often in words, chips that narrow it, what starts what; Runs says when and by whom.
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
	lines := `[...document.querySelectorAll('[data-item]')].filter((x) => x.offsetParent && x.closest('[data-block]')?.innerText.includes('What runs by itself'))`
	b := Open(t)
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1440, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.w, "height": size.h})
		b.Open(e, "#/deck/schedule")
		b.until(size.name+": the agenda under its days", `document.querySelector('[data-group-head]') && `+lines+`.some((x) => x.innerText.includes('Collect the news'))`)
		if got := b.eval(`String(document.querySelectorAll('iframe').length)`); got != "0" {
			t.Fatalf("%s: Schedule draws no frame: %s", size.name, got)
		}
		b.until(size.name+": how often in words", lines+`.some((x) => x.innerText.includes('Every 30 minutes'))`)
		b.until(size.name+": a command after another says after what", lines+`.some((x) => x.innerText.includes('Sum it up') && x.innerText.includes('Collect the news'))`)
		b.until(size.name+": what starts what", `[...document.querySelectorAll('[data-diagram] [data-node]')].length === 2`)
		b.until(size.name+": nothing goes past the edge", `document.documentElement.scrollWidth <= window.innerWidth + 1`)
		b.shot("schedule-agenda-" + size.name)
		b.pick(`[data-filter="project_title"]`, "Morning news")
		b.until(size.name+": a chip narrows the agenda", lines+`.length === 2 && !`+lines+`.some((x) => x.innerText.includes('watch'))`)
		b.pick(`[data-filter="project_title"]`, "All")
		b.until(size.name+": all again", lines+`.some((x) => x.innerText.includes('watch'))`)

		b.Open(e, "#/deck/schedule?tab=Runs")
		b.until(size.name+": a run says when it started", `[...document.querySelectorAll('[data-table] th')].some((x) => x.innerText.includes('Started'))
			&& [...document.querySelectorAll('[data-table] tbody tr')].some((x) => x.innerText.includes('watch') && /ago|now/.test(x.innerText))`)
		b.shot("schedule-runs-" + size.name)
	}
}
