package browser

import (
	"context"
	"slices"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserBackReturnsWhereTheOwnerCameFrom: Back from a module's Settings returns to its screen, opened first too,
// and from Runs opened by an account to the account, over tabs and filters picked between (SCR-014).
func TestRealBrowserBackReturnsWhereTheOwnerCameFrom(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.TasksManifest)
	e.Must("deck.connection_set", map[string]any{"name": "anthropic", "url": "https://api.anthropic.com/v1"}, nil)
	e.Must("deck.account_rename", map[string]any{"name": "anthropic", "title": "Work API"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "anthropic", "model": "claude-haiku-4-5", "kind": "text"}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/tasks/tasks")
	b.until("the module's head", `document.querySelector('[data-module-more]') && document.querySelector('[data-module-back]')`)
	b.eval(`(document.querySelector('[data-module-more]').click(), '')`)
	b.until("Settings in the menu", `document.querySelector('[data-module-more-menu] [data-module-place="settings"]')`)
	b.eval(`(document.querySelector('[data-module-more-menu] [data-module-place="settings"]').click(), '')`)
	b.until("the module's settings", `location.hash === '#/p/tasks/settings' && document.querySelector('[role=tab]')`)
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.offsetParent && x.innerText.trim() === 'Memory').click(), '')`)
	b.until("a tab of the settings picked", `location.hash.includes('tab=Memory') && document.querySelector('[data-module-back]')`)
	b.eval(`(document.querySelector('[data-module-back]').click(), '')`)
	b.until("Back returns to the module's screen", `location.hash === '#/p/tasks/tasks' && document.querySelector('[data-module-task]') && !document.querySelector('[role=tab]')`)

	b.Open(e, "#/p/tasks/settings")
	b.until("the settings opened first", `document.querySelector('[role=tab]') && document.querySelector('[data-module-back]')`)
	b.eval(`(document.querySelector('[data-module-back]').click(), '')`)
	b.until("Back leads to the module's screen, not the desktop", `location.hash === '#/p/tasks/tasks' && document.querySelector('[data-module-task]') && !document.querySelector('[role=tab]')`)

	b.Open(e, "#/deck/settings?tab=Models")
	card := `[...document.querySelectorAll('[data-item]')].find((x) => x.offsetParent && x.innerText.includes('Work API') && x.querySelector('[data-logos]'))`
	b.until("the account's card", card)
	if got := b.eval(`String(!document.querySelector('[data-back]'))`); got != "true" {
		t.Fatalf("a screen opened first has no way back: %s", got)
	}
	b.eval(`(() => { const c = ` + card + `; let u = [...c.querySelectorAll('button')].find((x) => x.innerText.trim() === 'Runs');
		if (!u) { const m = c.querySelector('[data-more]'); m.click(); u = [...document.querySelectorAll('[data-more-menu="' + m.dataset.more + '"] button')].find((x) => x.textContent.trim() === 'Runs'); }
		u.click(); return '' })()`)
	b.until("Runs of the account with its way back", `location.hash.startsWith('#/deck/schedule') && location.hash.includes('model=anthropic') && document.querySelector('[data-back]')`)
	b.pick(`[data-top-filter="period"]`, "Today")
	b.until("a filter picked keeps the way back", `location.hash.includes('period=') && document.querySelector('[data-back]')`)
	b.shot("back-from-runs")
	b.eval(`(document.querySelector('[data-back]').click(), '')`)
	b.until("Back returns to the account", `location.hash.startsWith('#/deck/settings') && location.hash.includes('tab=Models') && `+card+` && !document.querySelector('[data-back]')`)
}

// TestRealBrowserBackOnAPhone: on a phone too, Back from a module's Settings opened first leads to its screen, and
// from Runs opened by an account back to the account (SCR-014).
func TestRealBrowserBackOnAPhone(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.TasksManifest)
	e.Must("deck.connection_set", map[string]any{"name": "anthropic", "url": "https://api.anthropic.com/v1"}, nil)
	e.Must("deck.account_rename", map[string]any{"name": "anthropic", "title": "Work API"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "anthropic", "model": "claude-haiku-4-5", "kind": "text"}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.Open(e, "#/p/tasks/settings")
	b.until("the module's settings with a way back in the phone's head", `document.querySelector('[role=tab]') && document.querySelector('[data-phone-head] [data-back]')`)
	b.eval(`(document.querySelector('[data-phone-head] [data-back]').click(), '')`)
	b.until("Back leads to the module's screen", `location.hash === '#/p/tasks/tasks' && !document.querySelector('[role=tab]')`)

	b.Open(e, "#/deck/settings?tab=Models")
	card := `[...document.querySelectorAll('[data-item]')].find((x) => x.offsetParent && x.innerText.includes('Work API') && x.querySelector('[data-logos]'))`
	b.until("the account's card", card)
	b.eval(`(() => { const c = ` + card + `; let u = [...c.querySelectorAll('button')].find((x) => x.innerText.trim() === 'Runs');
		if (!u) { const m = c.querySelector('[data-more]'); m.click(); u = [...document.querySelectorAll('[data-more-menu="' + m.dataset.more + '"] button')].find((x) => x.textContent.trim() === 'Runs'); }
		u.click(); return '' })()`)
	b.until("Runs of the account with its way back in the phone's head", `location.hash.startsWith('#/deck/schedule') && document.querySelector('[data-phone-head] [data-back]')`)
	b.shot("back-from-runs-phone")
	b.eval(`(document.querySelector('[data-phone-head] [data-back]').click(), '')`)
	b.until("Back returns to the account", `location.hash.startsWith('#/deck/settings') && location.hash.includes('tab=Models') && `+card+` && !document.querySelector('[data-back]')`)
}

// TestRealBrowserAModuleTakesATask: a module's head has "Give <module> a task", which opens the chat in a new topic
// whose message carries the module's screen (SCR-030).
func TestRealBrowserAModuleTakesATask(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tasks", harness.TasksManifest)
	before := e.Say(0, "an earlier talk")

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/tasks/tasks")
	task := `document.querySelector('[data-module-lead] [data-module-task]')`
	b.until("the module's head gives it a task", task+`?.innerText.trim() === 'Give tasks a task'`)
	b.shot("module-task")
	b.eval(`(` + task + `.click(), '')`)
	b.until("a new topic with the module's screen", `document.querySelector('[data-chat-panel] [data-chat-empty]') && document.querySelector('[data-context]')?.innerText.includes('tasks')`)
	b.type_(`document.querySelector('[data-chat-input]')`, "plan the week")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	var topic int64
	e.Until("the task in a topic of its own", func() bool {
		var ts []harness.ChatTopic
		e.ChatTopics(false, &ts)
		i := slices.IndexFunc(ts, func(x harness.ChatTopic) bool { return x.ID != before })
		if i >= 0 {
			topic = ts[i].ID
		}
		return i >= 0 && len(e.ChatMessages(topic)) > 0
	})
	ms := e.ChatMessages(topic)
	if ms[0].Text != "plan the week" || !strings.Contains(string(ms[0].Screen), `"project":"tasks"`) {
		t.Fatalf("the task goes with the module's screen: %+v", ms)
	}
	if ms := e.ChatMessages(before); slices.ContainsFunc(ms, func(m harness.ChatMessage) bool { return m.Text == "plan the week" }) {
		t.Fatalf("the earlier topic takes nothing: %+v", ms)
	}
}

// TestRealBrowserFailedRunsOpenHealth: "failed N times" in a module's head and on its card opens the Health tab of its
// settings, which lists the failed run (SCR-025, SCR-026).
func TestRealBrowserFailedRunsOpenHealth(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))
	e.Project("digest", harness.Manifest(`{"collections": [{"name": "tasks", "description": "A task.", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}],
  "screens": [{"name": "main", "title": "Main", "blocks": [{"type": "table", "title": "Tasks", "source": {"collection": "tasks"}, "empty": "No tasks yet",
    "columns": [{"label": "Task", "bind": "title"}]}]}],
  "commands": [`+harness.AgentCommand("work", "")+`], "triggers": [{"command": "work", "cron": "0 9 * * *"}]}`))
	var ts []struct {
		ID          int64
		LastProcess int64 `json:"last_process"`
	}
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, nil)
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.WaitState(ts[0].LastProcess, "error")

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/p/digest/main")
	fails := `document.querySelector('[data-module-lead] a[data-fails]')`
	b.until("the head says how its runs fail", fails+`?.innerText.includes('failed')`)
	b.eval(`(` + fails + `.click(), '')`)
	b.until("the Health tab of its settings", `location.hash.startsWith('#/p/digest/settings') && location.hash.includes('tab=Health')
		&& document.querySelector('[role=tab][aria-selected=true]')?.innerText.includes('Health')
		&& [...document.querySelectorAll('[data-item]')].some((x) => x.offsetParent && x.innerText.includes('the model is down'))`)
	b.shot("fails-health")
	b.eval(`(document.querySelector('[data-module-back]').click(), '')`)
	b.until("Back returns to the module's screen", `location.hash === '#/p/digest/main'`)

	// A press on the card's line of how its runs fail opens Health, not the card's screen. spec: SCR-026
	b.Open(e, "")
	b.until("the card says how its runs fail", `document.querySelector('[data-module="digest"] [data-card-fails]')?.offsetParent`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.evaluate(() => {
		const r = document.querySelector('[data-module="digest"] [data-card-fails]').getBoundingClientRect(); return [r.left + 4, r.top + r.height / 2] });
		await page.mouse.click(r[0], r[1]); }`})
	b.until("the card's line opens Health", `location.hash.startsWith('#/p/digest/settings') && location.hash.includes('tab=Health')`)
}
