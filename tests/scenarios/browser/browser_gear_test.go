package browser

import (
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// gear presses the dock's gear and waits for its menu.
func (b *playwright) gear() {
	b.t.Helper()
	b.eval(`(document.querySelector('[data-dock-gear]').click(), '')`)
	b.until("the gear's menu", `document.querySelector('[data-gear-menu] [data-gear-item="arrange"]')`)
}

// arrange opens the desktop's cards to arrange from the gear's menu.
func (b *playwright) arrange() {
	b.t.Helper()
	b.gear()
	b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="arrange"]').click(), '')`)
	b.until("the cards to arrange", `document.querySelector('[data-apps][data-placing]') && !document.querySelector('[data-gear-menu]')`)
}

// TestRealBrowserTheGearUnfoldsDecksScreens: the dock's gear unfolds one menu of Today, deck's and the master's screens
// and the arranging of the desktop, from the desktop and a module's screen; deck's screens carry no tabs (SCR-040).
func TestRealBrowserTheGearUnfoldsDecksScreens(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, _ := todayEnv(t, 1440, 900)
	// web is a module of two screens.
	web := strings.Replace(harness.WebNotes, `{"name": "note", "title": "Note", "record": "notes",`, `{"name": "more", "title": "More", "blocks": [{"type": "list", "title": "Same", "source": {"collection": "notes"}, "item": {"title": "title"}}]},
    {"name": "note", "title": "Note", "record": "notes",`, 1)
	e.Project("web", strings.Replace(web, `"menu": ["main"]`, `"menu": ["main", "more"]`, 1))
	var m struct {
		System []struct {
			Key   string
			Links []struct{ Project, Name string }
		}
	}
	e.Project("slow", harness.ScriptManifest("go", "", ""))
	e.SaveScript("slow", "scripts/main.py", "import time\ntime.sleep(300)\n")
	e.Start("slow", "go", nil)
	e.Must("deck.menu_get", nil, &m)
	want := []string{"today", "schedule", "spend", "files"}
	for _, g := range m.System {
		if g.Key == "master" {
			for _, l := range g.Links {
				want = append(want, l.Project+"/"+l.Name)
			}
		}
	}
	if len(want) == 4 {
		t.Fatalf("menu_get gives the master's group: %+v", m.System)
	}
	master := want[4]
	want = append(want, "settings", "arrange")
	items := `[...document.querySelectorAll('[data-gear-menu] [data-gear-item]')].map((x) => x.dataset.gearItem).join(' ')`
	// inWindow says the menu stands whole inside the window.
	inWindow := `(() => { const r = document.querySelector('[data-gear-menu]').getBoundingClientRect(); return String(r.top >= 0 && r.left >= 0 && r.bottom <= innerHeight && r.right <= innerWidth) })()`
	esc := func() { b.call("browser_press_key", map[string]any{"key": "Escape"}) }

	for _, from := range []string{"#/", "#/p/reading/list"} {
		b.Open(e, from)
		b.until("the screen and its dock", `document.querySelector('[data-dock-gear]') && (document.querySelector('[data-apps]') || document.querySelector('[data-block] tbody tr'))`)
		b.gear()
		if got := b.eval(items); got != strings.Join(want, " ") {
			t.Fatalf("from %s the gear holds Today, Schedule, Spend, Files, the master's screens, Settings and the arranging:\n%s\nwant\n%s", from, got, strings.Join(want, " "))
		}
		if got := b.eval(`String(!document.querySelector('[data-gear-menu]').innerText.includes('Look'))`); got != "true" {
			t.Fatalf("Look is no item of the gear: %s", b.eval(`document.querySelector('[data-gear-menu]').innerText`))
		}
		if got := b.eval(inWindow); got != "true" {
			t.Fatalf("from %s the menu opens within the window", from)
		}
		b.shot("gear-menu-" + strings.ReplaceAll(strings.Trim(from, "#/"), "/", "-"))
		b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="today"]').click(), '')`)
		b.until("Today unfolded from the gear with Decisions, Running and Done without you", todayPanel+`?.querySelector('[data-focus], [data-focus-done]') && `+todayPanel+`.innerText.includes('Running')
			&& `+todayPanel+`.querySelector('[data-dialog-open="changes"]') && !document.querySelector('[data-gear-menu]')`)
		esc()
		b.until("Today folded", `!`+todayPanel)
	}

	// While an ask waits, the gear's Today unfolds Today all the same.
	post("a")
	b.until("the island grown for the ask", islandEl+`?.dataset.grown !== undefined`)
	b.gear()
	b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="today"]').click(), '')`)
	b.until("Today unfolded while an ask waits", todayPanel+`?.querySelector('[data-focus], [data-focus-card]') && `+todayPanel+`.innerText.includes('Running')`)
	b.shot("gear-today-ask")
	esc()
	b.until("Today folded", `!`+todayPanel)
	for _, a := range e.Asks() {
		e.Answer(a.ID, "deny")
	}

	b.gear()
	esc()
	b.until("Esc folds the menu", `!document.querySelector('[data-gear-menu]')`)
	b.gear()
	b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="schedule"]').click(), '')`)
	b.until("the schedule with no tabs of deck's screens, the gear marked", `location.hash.startsWith('#/deck/schedule') && document.querySelector('[data-main] [data-block]')
		&& !document.querySelector('[data-places]') && document.querySelector('[data-dock-gear][aria-current=page]') && !document.querySelector('[data-dock-home][aria-current=page]')`)
	b.shot("gear-schedule")
	b.gear()
	b.eval(fmt.Sprintf(`(document.querySelector('[data-gear-menu] [data-gear-item="%s"]').click(), '')`, master))
	b.until("the master's screen with no tabs, the gear marked", `location.hash.startsWith('#/p/`+master+`') && !document.querySelector('[data-places]') && document.querySelector('[data-dock-gear][aria-current=page]')`)

	b.arrange()
	b.until("the desktop with its cards arranging", `document.querySelector('[data-card-menu="reading"]') && !location.hash.includes('arrange')`)
	if got := b.eval(`String(!document.querySelector('[data-placing-toggle]'))`); got != "true" {
		t.Fatal("the desktop has no pencil of its own")
	}
	b.eval(`(document.querySelector('[data-card-menu="reading"]').click(), '')`)
	b.until("a card's menu offers its sizes", `document.querySelector('[data-card-menu-list="reading"] [data-size="2x1"]')`)
	b.shot("gear-arrange")
	esc()
	b.until("the card's menu closed", `!document.querySelector('[data-card-menu-list]')`)
	if b.eval(`String(!!document.querySelector('[data-apps][data-placing]'))`) == "true" {
		b.eval(`(document.querySelector('[data-placing-done]').click(), '')`)
	}
	b.until("the arranging done", `!document.querySelector('[data-apps][data-placing]')`)

	b.open(b.base + "/#/p/web/main")
	b.until("a module of several screens keeps its own tabs", `document.querySelector('[data-places] a[href="#/p/web/more"]') && document.querySelector('[data-places] a[aria-current=page]')?.getAttribute('href') === '#/p/web/main'`)

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/?phone=1#/p/reading/list")
	b.until("the phone's dock", `document.querySelector('[data-dock][data-phone] [data-dock-gear]') && document.querySelector('[data-block]')`)
	b.gear()
	if got := b.eval(inWindow); got != "true" {
		t.Fatalf("at 390x844 the menu opens within the window: %s", b.eval(`JSON.stringify(document.querySelector('[data-gear-menu]').getBoundingClientRect())`))
	}
	if got := b.eval(items); got != strings.Join(want, " ") {
		t.Fatalf("a phone's gear holds the same: %s", got)
	}
	b.shot("gear-phone")
}
