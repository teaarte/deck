package browser

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// todayPanel is Today unfolded from the island.
const todayPanel = `document.querySelector('[data-island] [data-today-panel]')`

// decisionRows are the rows of what waits on Today, its block of the gavel; decisionCard the ask card a row opened.
const (
	decisionRows = `[...(` + todayPanel + `?.querySelector('[data-block]:has([data-block-icon] [data-icon="gavel"])')?.querySelectorAll('[data-item]') ?? [])]`
	decisionCard = `document.querySelector('[data-today-ask]')`
)

// openDecision opens on Today unfolded the card of the row of what waits whose text holds text.
func (b *playwright) openDecision(text string) {
	b.t.Helper()
	row := decisionRows + `.find((r) => r.innerText.includes(` + strconv.Quote(text) + `))`
	b.until("the row of "+text, row)
	b.eval(`(` + row + `.click(), '')`)
	b.until("the card of "+text, decisionCard+`?.innerText.includes(`+strconv.Quote(text)+`)`)
}

// islandHit says where a point at the island's middle lands: "in" inside [data-island], else what lies there.
const islandHit = `(() => { const r = ` + islandEl + `.getBoundingClientRect(), at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
	return at && at.closest('[data-island]') ? 'in' : at ? at.outerHTML.slice(0, 120) : 'nothing' })()`

// firstWidgetTop is the top of the first widget of the desktop.
const firstWidgetTop = `String(document.querySelector('[data-cell] [data-widget-view]')?.getBoundingClientRect().top)`

// clickIsland presses the middle of the island with the mouse, as the owner does, and says whether the press reached it.
func clickIsland(b *playwright) string {
	b.eval(`(window.reached = '', document.addEventListener('click', (e) => { window.reached = e.target.closest('[data-island]') ? 'island' : e.target.outerHTML.slice(0, 120) }, { capture: true, once: true }), '')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const r = await page.evaluate(() => { const r = document.querySelector('[data-island]').getBoundingClientRect(); return [r.left + r.width / 2, r.top + Math.min(r.height / 2, 20)] }); await page.mouse.click(r[0], r[1]); }`})
	return b.eval(`window.reached`)
}

// todayEnv is islandEnv with the reading module, whose screen is long and whose widget stands on the desktop.
func todayEnv(t *testing.T, w, h int) (*harness.Env, *playwright, func(id string), func() int) {
	t.Helper()
	e, b, post, sent := islandEnv(t, w, h)
	e.Project("reading", readingManifest)
	var rows []map[string]any
	for i := 0; i < 40; i++ {
		rows = append(rows, map[string]any{"title": fmt.Sprintf("Article %02d", i), "source": "docs", "status": "inbox", "minutes": i})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "reading", "collection": "articles", "records": harness.Jsonl(rows...)}, nil)
	return e, b, post, sent
}

// TestRealBrowserTodayUnfoldsFromTheIsland: the calm island floats over every screen, moving nothing, pressed anywhere;
// it unfolds Today, grows for an ask, covers no chat button, is a sheet on a phone and still with reduced motion.
func TestRealBrowserTodayUnfoldsFromTheIsland(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, sent := todayEnv(t, 1440, 900)

	b.Open(e, "#/")
	b.until("the desktop with the reading widget under the calm island", `document.querySelector('[data-apps]') && document.querySelector('[data-cell="reading"] [data-widget-view]') && `+
		islandEl+`?.dataset.island === 'idle' && `+islandStill)
	if got := b.eval(`[!!` + islandEl + `.querySelector('[data-today-date]'), !!` + islandEl + `.querySelector('[data-state="idle"]'), !` + islandEl + `.querySelector('[data-island-line]'),
		` + islandEl + `.innerText.trim() === ` + islandEl + `.querySelector('[data-today-date]').innerText.trim(), !` + islandEl + `.innerText.includes('Deki')].join(' ')`); got != "true true true true true" {
		t.Fatalf("the calm island is the date and a dot, no line and no master's name: %s %q", got, b.eval(islandEl+`.innerText`))
	}
	folded := b.islandAt()
	if math.Abs(folded.X+folded.W/2-folded.VW/2) > 2 || folded.Y > 20 || folded.W > 240 {
		t.Fatalf("the calm island is a small pill at the top centre: %+v", folded)
	}
	with := b.eval(firstWidgetTop)
	b.eval(`(document.querySelector('[data-island-layer]').style.display = 'none', '')`)
	without := b.eval(firstWidgetTop)
	b.eval(`(document.querySelector('[data-island-layer]').style.display = '', '')`)
	if with != without || with == "undefined" {
		t.Fatalf("the island moves no widget: %s with it, %s without", with, without)
	}
	b.shot("today-desktop")

	// While work runs the calm island says its line; a press unfolds Today over the desktop; Esc folds it.
	e.Project("slow", harness.ScriptManifest("go", "", ""))
	e.SaveScript("slow", "scripts/main.py", "import time\ntime.sleep(300)\n")
	e.Start("slow", "go", nil)
	b.until("the calm island says what runs", islandEl+`?.dataset.island === 'working' && `+islandEl+`.querySelector('[data-island-line]')?.innerText.trim() && `+islandStill)
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the calm island reaches it: %s", got)
	}
	b.until("Today unfolded with Decisions, Running and Done without you", todayPanel+`?.querySelector('[data-block]') && `+todayPanel+`.innerText.includes('Running')
		&& `+todayPanel+`.querySelector('[data-dialog-open="changes"]') && `+islandStill)
	if got := b.eval(firstWidgetTop); got != with {
		t.Fatalf("Today unfolded moves no widget: %s, was %s", got, with)
	}
	if r := b.islandAt(); r.W < 380 || r.W > 460 || r.H < 300 || math.Abs(r.X+r.W/2-r.VW/2) > 2 {
		t.Fatalf("on a computer Today is about a phone's width, grown down from the pill: %+v", r)
	}
	b.shot("today-panel")
	b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
	b.until("Today folded by Esc", `!`+todayPanel+` && !(`+islandEl+`.dataset.today)`)

	// On a module's screen with blocks under the island it is drawn over them and takes its presses, folded and grown.
	b.Open(e, "#/p/reading/list")
	b.until("the reading list", `document.querySelectorAll('[data-block] tbody tr').length > 20 && `+islandStill)
	b.eval(`(document.querySelector('[data-main]').scrollTop = 160, '')`)
	b.until("blocks under the island", `(() => { const r = `+islandEl+`.getBoundingClientRect(); return [...document.querySelectorAll('[data-block]')].some((x) => { const o = x.getBoundingClientRect(); return o.top < r.bottom && o.bottom > r.top && o.left < r.right && o.right > r.left }) })()`)
	if got := b.eval(islandHit); got != "in" {
		t.Fatalf("over a module's screen the folded island is on top: %s", got)
	}
	b.shot("today-module")
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the island over a module's screen reaches it: %s", got)
	}
	b.until("Today unfolded from a module's screen in one press", todayPanel+`?.querySelector('[data-block]') && location.hash === '#/p/reading/list'`)
	if got := b.eval(islandHit); got != "in" {
		t.Fatalf("over a module's screen Today is on top: %s", got)
	}
	b.eval(`(document.querySelector('[data-main] [data-block]').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true })), '')`)
	b.until("Today folded by a press outside", `!`+todayPanel)
	b.gear()
	b.until("the gear's menu from a module's screen, Today first", `document.querySelector('[data-gear-menu] [data-gear-item]')?.dataset.gearItem === 'today'`)
	b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="settings"]').click(), '')`)
	b.until("Settings from the gear's menu, with no tabs of deck's screens", `location.hash.startsWith('#/deck/settings') && document.querySelector('[data-dock-gear][aria-current=page]') && !document.querySelector('[data-places]')`)

	// An ask grows the island by itself over the module's screen; a press decides it; two show 2, Later on each folds them.
	b.Open(e, "#/p/reading/list")
	b.until("the reading list", `document.querySelector('[data-block] tbody tr') && `+islandStill)
	post("a")
	b.until("the island grown into the ask's card", islandEl+`?.dataset.island === 'ask' && 'grown' in `+islandEl+`.dataset && `+
		islandEl+`.querySelector('[data-ask] [data-verb="allow"]') && `+islandStill)
	if got := b.eval(islandHit); got != "in" {
		t.Fatalf("over a module's screen the grown island is on top: %s", got)
	}
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the grown island over a module's screen reaches it: %s", got)
	}
	b.until("the press on its pill folded it", `!('grown' in `+islandEl+`.dataset)`)
	b.press(`[data-island-pill]`)
	b.until("the pill opens the ask again", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask] [data-verb="allow"]') && `+islandStill)
	b.shot("today-module-ask")
	before := sent()
	b.press(`[data-island] [data-ask] [data-verb="allow"]`)
	e.Until("the post the island allowed goes out", func() bool { return sent() == before+1 })
	b.until("the island calm again", islandEl+`?.dataset.island !== 'ask' && !('grown' in `+islandEl+`.dataset)`)
	post("b")
	post("c")
	b.until("the island grown into the first of two", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-island-count]')?.innerText === '2' && `+islandStill)
	first := b.eval(islandEl + `.querySelector('[data-ask]').dataset.ask`)
	b.later()
	b.until("Later puts the second ask in place of the first", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask]')?.dataset.ask !== '`+first+`'`)
	b.later()
	b.until("Later on the last folds the stack to the calm pill", `!('grown' in `+islandEl+`.dataset) && !`+islandEl+`.querySelector('[data-island-count]') && `+islandStill)
	if n := len(allAsks(e)); n != 2 {
		t.Fatalf("Later leaves both asks waiting: %d", n)
	}
	b.shot("today-later")
	for _, a := range allAsks(e) {
		e.Must("deck.ask_answer", map[string]any{"ask": a.ID, "answer": "deny"}, nil)
	}
	b.until("the island calm", islandEl+`?.dataset.island !== 'ask' && `+islandStill)

	// Over the chat at full width the calm island covers none of its buttons.
	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("the chat beside", `document.querySelector('[data-chat-panel] [data-chat-full]')`)
	b.eval(`(document.querySelector('[data-chat-full]').click(), '')`)
	b.until("the chat at full width", `document.querySelector('[data-chat-panel]').getBoundingClientRect().width > innerWidth - 80 && `+islandStill)
	if got := b.eval(`(() => { const i = ` + islandEl + `.getBoundingClientRect();
		const hit = [...document.querySelectorAll('[data-chat-panel] :is(button, a, [role=button], input, textarea)')].filter((x) => { const o = x.getBoundingClientRect();
			return o.width > 0 && o.left < i.right && i.left < o.right && o.top < i.bottom && i.top < o.bottom });
		return hit.length ? hit.map((x) => x.outerHTML.slice(0, 80)).join(' | ') : 'none' })()`); got != "none" {
		t.Fatalf("the calm island covers none of the chat's buttons: %s", got)
	}
	b.shot("today-chat-full")
	b.eval(`(document.querySelector('[data-chat-full]').click(), document.querySelector('[data-chat-close]').click(), '')`)

	// With reduced motion the island and Today change at once.
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }); }`})
	b.until("reduced motion", `matchMedia('(prefers-reduced-motion: reduce)').matches`)
	b.eval(`(document.querySelector('[data-island-pill]').click(), '')`)
	b.until("Today unfolded", todayPanel)
	if got := b.eval(`[getComputedStyle(` + islandEl + `).transitionDuration, getComputedStyle(` + islandEl + `.lastElementChild).transitionDuration, ` +
		islandEl + `.getAnimations({ subtree: true }).filter((a) => a.playState === 'running' && a.effect.getTiming().iterations !== Infinity).length].join(' ')`); got != "0s 0s 0" {
		t.Fatalf("with reduced motion Today unfolds without motion: %q", got)
	}
	b.eval(`(document.querySelector('[data-island-pill]').click(), '')`)
	b.until("Today folded by a press on the pill", `!`+todayPanel)

	// On a phone the island stands at the top centre and Today is a sheet to the full height.
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'no-preference' }); }`})
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.Open(e, "#/p/reading/list")
	b.until("a phone", `document.querySelector('[data-dock][data-phone]') && `+islandStill)
	if r := b.islandAt(); math.Abs(r.X+r.W/2-r.VW/2) > 2 || r.Y > 20 {
		t.Fatalf("on a phone the island stands at the top centre: %+v", r)
	}
	b.eval(`(scrollTo(0, 300), '')`)
	if got := b.eval(islandHit); got != "in" {
		t.Fatalf("on a phone the island stays on top as the screen scrolls: %s", got)
	}
	b.shot("today-phone")
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the island on a phone reaches it: %s", got)
	}
	b.until("Today as a sheet", todayPanel+` && `+islandStill)
	if got := b.eval(`(() => { const r = ` + islandEl + `.getBoundingClientRect(); return String(r.width >= innerWidth - 30 && r.height >= innerHeight - 40) })()`); got != "true" {
		t.Fatalf("on a phone Today is a sheet from the top to the full height: %s", b.eval(islandRect))
	}
	b.shot("today-phone-sheet")
	b.eval(`(document.querySelector('[data-today-grip]').click(), '')`)
	b.until("the sheet folded by its grip", `!`+todayPanel)
}

// TestRealBrowserAnOldLinkOpensToday: the address of Today kept from before, with the ask it names, opens the desktop
// with Today unfolded at that ask; no page of Today exists, and folding it leaves the desktop.
func TestRealBrowserAnOldLinkOpensToday(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, _ := todayEnv(t, 1440, 900)
	post("a")
	post("b")
	asks := e.Asks()
	if len(asks) != 2 {
		t.Fatalf("two asks wait: %d", len(asks))
	}
	second := fmt.Sprint(asks[1].ID)
	b.Open(e, "#/deck/cockpit?focus="+second)
	b.until("the desktop with Today unfolded at the ask the link names", `document.querySelector('[data-apps]') && `+todayPanel+`?.querySelector('[data-today-ask]')?.dataset.todayAsk === '`+second+`'`)
	if got := b.eval(`[!document.querySelector('[data-main] [data-screen-view]'), !document.querySelector('[data-places]'), document.querySelector('[data-dock-home]').getAttribute('aria-current')].join(' ')`); got != "true true page" {
		t.Fatalf("no page of Today: the desktop under it: %s", got)
	}
	b.shot("today-old-link")
	b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
	b.until("folded, the desktop's own address", `!`+todayPanel+` && !location.hash.includes('cockpit') && document.querySelector('[data-apps]')`)
	if strings.Contains(b.eval(`document.title`), "Today") {
		t.Fatalf("the window's title names no page of Today: %s", b.eval(`document.title`))
	}
}
