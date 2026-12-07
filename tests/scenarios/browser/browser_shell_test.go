package browser

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestRealBrowserShell drives the frame of deck in a real browser, tiles, tabs, chat and columns:
// DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserShell -v.
func TestRealBrowserShell(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "score" {
			select {
			case <-hold:
			case <-ctx.Done():
			}
		}
		return harness.WebNotesAgent()(ctx, c)
	}))

	manifest := strings.Replace(harness.WebNotes, harness.Manifest(`{`), harness.Manifest(`{"icon": "rocket",`), 1)
	manifest = strings.Replace(manifest, `{"type": "table", "title": "Notes",`, `{"type": "table", "title": "Notes", "icon": "notes",`, 1)
	manifest = strings.Replace(manifest, `"columns": [{"label": "Title", "bind": "title"}]`, `"columns": [{"label": "Title", "bind": "title"}, {"label": "Status", "bind": "source"}, {"label": "Note", "bind": "note"}]`, 1)
	manifest = strings.Replace(manifest, `{"name": "note", "title": "Note", "record": "notes",`, `{"name": "more", "title": "More", "blocks": [{"type": "list", "title": "Same", "source": {"collection": "notes"}, "item": {"title": "title"}}]},
    {"name": "note", "title": "Note", "record": "notes",`, 1)
	manifest = strings.Replace(manifest, `"menu": ["main"]`, `"menu": ["main", "more"]`, 1)
	e.Project("web", strings.Replace(manifest, `{"label": "Open", "screen": "note"}`, `{"label": "Open", "icon": "arrow-right", "screen": "note"}`, 1))
	e.Project("solo", harness.WebNotes)
	for _, n := range []string{"glass", "pixel", "neon", "paper", "default"} {
		e.Example(n)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "alpha", "source": "mail", "note": strings.Repeat("the model did not finish the self-check within the ceiling ", 6)}, map[string]any{"title": "a-very-long-title-without-any-spaces-that-would-push-the-table-out-of-its-block-" + strings.Repeat("x", 120), "source": "web"})}, nil)
	e.WaitState(e.Start("web", "tell", nil), "done")
	e.WaitState(e.Start("web", "score", map[string]any{"title": "x"}), "running")

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "")
	b.until("the tiles are the home of deck", `document.querySelector('[data-apps]') && document.querySelector('[data-module="web"]') && ![...document.querySelectorAll('[data-block]')].some((x) => !x.closest('[data-widget]'))`)
	if got := b.eval(`[!document.querySelector('header'), !document.querySelector('[data-nav]'), !document.querySelector('[data-toolbar] a, [data-toolbar] [data-chat-toggle]'), !!document.querySelector('[data-dock] [data-dock-deki][data-chat-toggle]')].join(' ')`); got != "true true true true" {
		t.Fatalf("the desktop has no header bar and no side menu, nothing of the way or the master at the top, Deki in the dock at the foot: %s", got)
	}
	if got := b.eval(`[...document.querySelectorAll('[data-module]')].map((x) => x.dataset.module).sort().join(' ')`); got != "solo web" {
		t.Fatalf("the tiles of the modules without deck and the master: %s", got)
	}
	b.until("the icon of a module without a cover on its tile", `document.querySelector('[data-module="web"] [data-app-tile-icon] [data-icon="rocket"]')`)
	b.shot("shell-tiles")
	if got := b.eval(`String(!document.querySelector('[data-apps-links]'))`); got != "true" {
		t.Fatalf("no links under the tiles: %s", got)
	}
	b.open(b.base + "/#/deck/schedule")
	b.until("the schedule", `location.hash === '#/deck/schedule'`)
	b.until("the tab named after its screen, with Deki for its icon", `/^(\(\d+\) )?Schedule · deck$/.test(document.title) && document.querySelector('link[rel=icon]').getAttribute('href') === '/favicon.png'`)
	if got := b.eval(`(() => { const home = document.querySelector('[data-dock-home]').getBoundingClientRect(), island = document.querySelector('[data-island]').getBoundingClientRect();
		const tabs = [...document.querySelectorAll('[data-places] a')].map((a) => a.getAttribute('href'));
		return [home.bottom > innerHeight - 100, Math.abs(island.left + island.width / 2 - innerWidth / 2) < 2 && island.top < 40, !tabs.some((h) => h.startsWith('#/deck/cockpit')), document.querySelector('[data-places] a[aria-current=page]').getAttribute('href')].join(' ') })()`); got != "true true true #/deck/schedule" {
		t.Fatalf("the way to the tiles in the dock at the foot, the island at the top centre, deck's screens as tabs, Today none of them: %s", got)
	}
	b.eval(`(document.querySelector('[data-island-pill]').click(), '')`)
	b.until("Today from the island over the schedule", `location.hash === '#/deck/schedule' && document.querySelector('[data-today-panel]')`)
	b.until("what runs as a row of Today and its date", `[...document.querySelectorAll('[data-today-panel] [data-item]')].some((x) => x.innerText.includes('Score')) && document.querySelector('[data-island] [data-today-date]')`)
	if got := b.eval(`String(document.querySelectorAll('[data-today-panel] [data-stat]').length)`); got != "0" {
		t.Fatalf("Today counts once, in its top, with no tiles that say it again: %s", got)
	}
	if got := b.eval(`(() => { const grid = document.querySelector('[data-today-panel] [data-grid]').getBoundingClientRect();
		const history = document.querySelector('[data-today-panel] [data-screen-head] [data-dialog-open="changes"]')?.getBoundingClientRect();
		return String(!!history && history.bottom <= grid.top) })()`); got != "true" {
		t.Fatalf("the history of Today is in its head: %s", got)
	}
	b.until("the sky of juce drawn behind the shell", `document.documentElement.dataset.deckTheme === 'juce' && `+backdropPictures+` === 'wide'`)
	b.shot("shell-cockpit")
	b.until("the count of new notifications ahead of the tab's name", `/^\(1\) .+ · deck$/.test(document.title)`)

	b.eval(`(document.querySelector('[data-dock-home]').click(), '')`)
	b.until("the tiles again", `document.querySelector('[data-module="web"]')`)
	b.eval(`(document.querySelector('[data-app="web"]').click(), '')`)
	b.until("a tile opens its module with its screens as tabs", `location.hash === '#/p/web/main' && document.querySelector('[data-places] a[href="#/p/web/more"]') && document.querySelector('[data-places] a[aria-current=page]')?.getAttribute('href') === '#/p/web/main'`)
	b.until("what the module does now in the head of its screen", `document.querySelector('[data-screen-head] [data-module-lead] [data-doing]')?.innerText.includes('Score')`)
	if got := b.eval(`(() => { const tab = document.querySelector('[data-places] a[aria-current=page]').innerText.trim();
		return [document.querySelector('[data-screen-head] h2')?.innerText.trim() === tab, !!document.querySelector('[data-assign]')].join(' ') })()`); got != "false false" {
		t.Fatalf("the screen does not repeat its tab as its title, and no button only opens the chat: %s", got)
	}
	b.shot("shell-module")
	b.until("the rows of the notes", `[...document.querySelectorAll('[data-block] tr button')].some((x) => x.innerText.includes('Open'))`)
	if got := b.eval(`String(!document.querySelector('[data-back]'))`); got != "true" {
		t.Fatalf("no way back on a screen of tabs: %s", got)
	}
	b.eval(`([...document.querySelectorAll('[data-block] tr button')].find((x) => x.innerText.includes('Open')).click(), '')`)
	b.until("an open record has the way back", `/^#\/p\/web\/note\/\d+/.test(location.hash) && document.querySelector('[data-back]')`)
	b.eval(`(document.querySelector('[data-back]').click(), '')`)
	b.until("back to the list", `location.hash === '#/p/web/main'`)

	b.open(b.base + "/#/p/web/main")
	b.until("the project screen", `document.querySelector('[data-block] table')`)
	if got := b.eval(`(() => { const t = [...document.querySelectorAll('[data-block]')].find((x) => x.querySelector('table')); return String(t.scrollWidth <= t.clientWidth + 1) })()`); got != "true" {
		t.Fatalf("a long word stays inside its block: %s", got)
	}
	if got := b.eval(`[...document.querySelectorAll('th')].filter((x) => x.offsetParent && x.getBoundingClientRect().height > 48).map((x) => x.innerText).join('|')`); got != "" {
		t.Fatalf("a header of a table beside a long column keeps its words whole: %s", got)
	}
	b.until("the icons of a block and its button", `document.querySelector('[data-block-icon] [data-icon="notes"]') && document.querySelector('button [data-icon="arrow-right"]')`)
	b.shot("shell-light")

	b.open(b.base + "/#/deck/spend?period=30 days")
	b.until("the stats and the chart of the spend", `[...document.querySelectorAll('[data-stat]')].filter((x) => x.offsetParent).length === 2 && [...document.querySelectorAll('[data-chart-block] svg')].some((x) => x.getBoundingClientRect().width > 0)`)
	if got := b.eval(`String(new Set([...document.querySelectorAll('[data-stat]')].filter((x) => x.offsetParent).map((x) => Math.round(x.closest('[data-block]').getBoundingClientRect().top))).size)`); got != "1" {
		t.Fatalf("the two numbers of the spend stand in one row: %s", got)
	}
	b.shot("shell-spend")
	if got := b.eval(`(() => { const g = [...document.querySelectorAll('[data-grid]')].find((x) => x.offsetParent).getBoundingClientRect(); const cells = [...[...document.querySelectorAll('[data-grid]')].find((x) => x.offsetParent).children].map((c) => c.getBoundingClientRect());
		const top = cells.filter((c) => Math.abs(c.top - cells[0].top) < 2); return String(Math.abs(top[top.length - 1].right - g.right) < 2) })()`); got != "true" {
		t.Fatalf("the blocks of a row fill the width of the screen: %s", got)
	}
	b.open(b.base + "/#/deck/schedule")
	// What runs by itself is the master's custom block, drawn in its frame; no table of triggers is left.
	b.until("the schedule in its frame", `[...document.querySelectorAll('[data-block]')].some((x) => x.offsetParent && x.innerText.includes('What runs by itself') && x.querySelector('iframe'))`)
	if got := b.eval(`[...document.querySelectorAll('td')].filter((x) => x.offsetParent && /^[0-9*\/,-]+( [0-9*\/,-]+){4}$/.test(x.innerText.trim())).map((x) => x.innerText).join('|')`); got != "" {
		t.Fatalf("no schedule shows as cron: %s", got)
	}
	b.shot("shell-schedule")
	b.open(b.base + "/#/deck/settings?tab=Modules")
	b.until("the tabs of settings", `[...document.querySelectorAll('[role=tab]')].some((x) => x.innerText.trim() === 'Models')`)
	b.eval(`([...document.querySelectorAll('[role=tab]')].find((x) => x.innerText.trim() === 'Models').click(), '')`)
	b.until("the cards of who does what", `[...document.querySelectorAll('[data-cards] [data-item]')].some((x) => x.offsetParent)`)
	if got := b.eval(`[...document.querySelectorAll('th')].filter((x) => x.offsetParent && x.getBoundingClientRect().height > 48).map((x) => x.innerText).join('|')`); got != "" {
		t.Fatalf("a header of a table keeps its words whole: %s", got)
	}

	b.open(b.base + "/#/p/web/main")
	b.until("the project screen", `document.querySelector('[data-block] table')`)
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat panel", `document.querySelector('[data-chat-panel] [data-chat-input]')`)
	b.call("browser_resize", map[string]any{"width": 1100, "height": 900})
	if got := b.eval(`String(document.querySelector('[data-main]').getBoundingClientRect().width >= 380)`); got != "true" {
		t.Fatalf("a narrow window keeps room for the screen beside the chat: %s", got)
	}
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	fill := `(() => { const p = document.querySelector('[data-chat-panel]').getBoundingClientRect(); const i = document.querySelector('[data-chat-panel] [data-chat-send]').getBoundingClientRect();
		return String(p.bottom - i.bottom < 40 && p.height > innerHeight - 60) })()`
	if got := b.eval(fill); got != "true" {
		t.Fatalf("the chat takes the full height of its panel: %s", got)
	}
	before, _ := strconv.Atoi(b.eval(`String(Math.round(document.querySelector('[data-chat-panel]').getBoundingClientRect().width))`))
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const g = await page.locator('[data-chat-panel] [role=separator]').boundingBox();
		await page.mouse.move(g.x + 5, g.y + g.height / 2); await page.mouse.down(); await page.mouse.move(g.x - 195, g.y + g.height / 2, { steps: 8 }); await page.mouse.up(); }`})
	after, _ := strconv.Atoi(b.eval(`String(Math.round(document.querySelector('[data-chat-panel]').getBoundingClientRect().width))`))
	if after < before+150 {
		t.Fatalf("a drag of its edge widens the chat: %d → %d", before, after)
	}
	b.shot("shell-chat")
	b.eval(`(document.querySelector('[data-chat-full]').click(), '')`)
	b.until("the chat on the full screen", `!document.querySelector('[data-main]').offsetParent && document.querySelector('[data-chat-panel]').getBoundingClientRect().width > 900`)
	if got := b.eval(fill); got != "true" {
		t.Fatalf("the full screen chat takes the full height: %s", got)
	}
	b.shot("shell-chat-full")
	b.eval(`(document.querySelector('[data-chat-full]').click(), '')`)
	b.until("the screen back beside the chat", `document.querySelector('[data-main]').offsetParent`)

	b.open(b.base + "/#/deck/settings?tab=Look")
	b.until("the appearance tab", `document.querySelector('[data-look="theme"]')`)
	b.look("theme", "glass")
	b.look("scheme", "dark")
	b.until("the dark glass", `document.documentElement.dataset.deckTheme === 'glass' && document.documentElement.dataset.mantineColorScheme === 'dark'`)
	b.until("the language of the interface on the interface tab", `document.querySelector('[data-look="language"]')`)
	b.open(b.base + "/#/deck/settings")
	b.until("the glass of the theme document on the tabs", `(() => { const m = `+materialOf(".mantine-Tabs-list")+`;
		return !!m && m.blur === 18 && document.getElementById('deck-theme').textContent.includes('--deck-tabs-blur: 18px') })()`)
	var worn struct{ Name string }
	e.Must("deck.theme_get", map[string]any{}, &worn)
	if worn.Name != "glass" {
		t.Fatalf("the theme is the whole deck's, kept on the server: %+v", worn)
	}
	b.open(b.base + "/#/deck/settings?tab=Look")
	b.until("the switch of the mascot", `document.querySelector('[data-look="mascot"]')`)
	b.eval(`(document.querySelector('[data-look="mascot"]').click(), '')`)
	b.until("no Deki anywhere once the mascot is off", `!document.querySelector('[data-deki]')`)
	b.eval(`(document.querySelector('[data-look="mascot"]').click(), '')`)
	b.open(b.base + "/#/p/web/main")
	b.until("the dark project screen", `document.querySelector('[data-block] table')`)
	b.shot("shell-glass-dark")
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
	b.open(b.base + "/#/deck/cockpit")
	b.until("the dark cockpit", `document.querySelector('[data-today-date]') && document.querySelector('[data-grid] [data-block]')`)
	b.shot("shell-glass-dark-cockpit")
	b.open(b.base + "/#/deck/settings?tab=Look")
	b.until("the appearance tab", `document.querySelector('[data-look="scheme"]')`)
	b.look("scheme", "light")
	b.eval(`(document.querySelector('[data-accent="grape"]').click(), '')`)
	b.open(b.base + "/#/p/web/main")
	b.until("the light glass", `document.querySelector('[data-block] table') && document.documentElement.dataset.mantineColorScheme === 'light'`)
	b.shot("shell-glass-light")

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/#/p/web/main")
	b.until("the dock of the phone", `document.querySelector('[data-dock][data-phone]') && document.querySelector('[data-block] table')`)
	if got := b.eval(`String(document.documentElement.scrollWidth <= innerWidth + 1)`); got != "true" {
		t.Fatalf("the screen fits the width of a phone: %s", got)
	}
	if got := b.eval(`(() => { const d = document.querySelector('[data-dock]').getBoundingClientRect();
		return [innerHeight - d.bottom >= 14, d.left >= 0 && d.right <= innerWidth, [...document.querySelectorAll('[data-dock] [data-dock-active]')].map((x) => x.dataset.dockActive).join(','),
			!!document.querySelector('[data-dock-active="web"][aria-current=page]'), !document.querySelector('[data-toolbar]'), document.querySelector('[data-phone-title]')?.innerText].join(' ') })()`); got != "true true web true true web" {
		t.Fatalf("the dock at the foot of a phone, the module the owner is in marked there, the title of the module on top: %s", got)
	}
	b.shot("shell-phone")
	b.eval(`(document.querySelector('[data-dock-gear]').click(), '')`)
	b.until("the rest of deck behind the gear", `location.hash.startsWith('#/deck/settings') && ['#/deck/spend', '#/deck/files', '#/deck/schedule'].every((h) => document.querySelector('[data-places] a[href="' + h + '"]'))`)
	b.shot("shell-phone-gear")
	b.eval(`(document.querySelector('[data-places] a[href="#/deck/spend"]').click(), '')`)
	b.until("Spend from the gear's tabs, the gear marked", `location.hash.startsWith('#/deck/spend') && document.querySelector('[data-dock-gear][aria-current=page]')`)
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("Deki opens the chat as a sheet over the dock", `document.querySelector('[data-chat-phone] [data-chat-input]') && !document.querySelector('[data-dock]')?.getClientRects().length`)
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
	b.open(b.base + "/#/deck/cockpit")
	b.until("the cockpit on a phone", `document.querySelector('[data-today-date]') && document.querySelector('[data-grid] [data-block]')`)
	if got := b.eval(`String(document.documentElement.scrollWidth <= innerWidth + 1)`); got != "true" {
		t.Fatalf("the cockpit fits the width of a phone: %s", got)
	}
	b.shot("shell-phone-cockpit")

	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	for _, look := range []string{"pixel light", "neon dark", "paper light", "default dark", "juce dark"} {
		parts := strings.Fields(look)
		b.open(b.base + "/?theme=" + parts[0] + "&scheme=" + parts[1] + "#/p/web/main")
		b.until("the preview of "+look, `document.documentElement.dataset.deckTheme === '`+parts[0]+`' && document.documentElement.dataset.mantineColorScheme === '`+parts[1]+`' && document.querySelector('[data-block] table')`)
		b.shot("theme-" + parts[0] + "-" + parts[1])
	}
	if got := b.eval(`String(` + backdropPictures + ` === 'wide')`); got != "true" {
		t.Fatalf("the clouds of juce are its picture behind the page: %s", got)
	}
	var cur struct{ Name string }
	e.Must("deck.theme_get", map[string]any{}, &cur)
	if cur.Name != "glass" {
		t.Fatalf("a preview changes no theme: %+v", cur)
	}
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat beside the screen", `document.querySelector('[data-chat-panel] [data-chat]')`)
	if got := b.eval(`String(` + materialOf("[data-chat-panel] [data-chat]") + `)`); got != "null" {
		t.Fatalf("the chat has one background, none of a block under its text: %s", got)
	}
	if got := b.eval(`String(!!` + materialOf("[data-main] [data-block]") + `)`); got != "true" {
		t.Fatalf("a block on the screen keeps its own background: %s", got)
	}
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
	b.open(b.base + "/#/deck/settings?tab=Modules")
	b.look("theme", "pixel")
	b.open(b.base + "/#/deck/settings?tab=Modules")
	b.until("the projects of settings in pixels", `document.documentElement.dataset.deckTheme === 'pixel' && document.querySelector('[data-item] [data-actions]')`)
	if got := b.eval(`(() => { const bs = [...document.querySelector('[data-item] [data-actions]').children].map((x) => x.getBoundingClientRect());
		return String(bs.every((r, i) => i === 0 || r.left - bs[i - 1].right >= 6)) })()`); got != "true" {
		t.Fatalf("the hard shadow of a pixel button leaves room before the next one: %s", got)
	}
	b.shot("theme-pixel-settings")
	b.look("theme", "neon")
	b.until("no scheme in neon, only its note", `!document.querySelector('[data-look="scheme"]') && document.querySelector('[data-look-note="scheme"]')?.innerText.includes('Neon') && document.documentElement.dataset.mantineColorScheme === 'dark'`)
	b.look("theme", "juce")
	b.until("juce gives the device its accent", `JSON.parse(localStorage.getItem('deck-look')).accent === 'coral'`)
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	b.until("the interface in the language the owner picked", `document.querySelector('[data-places]')?.innerText.includes('Настройки') && document.querySelector('[data-island-pill]')?.getAttribute('aria-label') === '`+words.In("ru")["Today"]+`' && document.querySelector('[data-chat-toggle]')?.getAttribute('aria-label').includes('Деки')`)
	b.shot("shell-ru")
	b.open(b.base + "/#/deck/settings?tab=Health")
	b.until("a link to a tab opens it in any language", `document.querySelector('[role="tab"][aria-selected="true"]')?.innerText.includes('Здоровье')`)
	b.eval(`([...document.querySelectorAll('[role="tab"]')].find((x) => x.innerText.includes('Дополнительно')).click(), '')`)
	b.until("the address names the tab as written", `/tab=Advanced$/.test(location.hash)`)
	b.open(b.base + "/#/deck/settings?tab=Advanced")
	b.until("the settings named in the language of the owner", `document.body.innerText.includes('Сколько агентских процессов')`)
	e.Must("deck.owner_notify", map[string]any{"project": "web", "text": "one more note"}, nil)
	b.open(b.base + "/#/deck/cockpit")
	readAll := `document.querySelector('[data-block] [data-verb="read_all"]')`
	b.until("the button that reads every note in the head of the feed", readAll)
	b.eval(`(` + readAll + `.click(), '')`)
	b.until("the owner asked before every note is read", `document.querySelector('[data-confirm-yes]')`)
	b.eval(`(document.querySelector('[data-confirm-yes]').click(), '')`)
	b.until("no note left to read", `!`+readAll)
}
