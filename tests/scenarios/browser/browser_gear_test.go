package browser

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserTheGearScreenHoldsDecksAndTheMastersScreens: deck's screens and the master's are one row of tabs, the
// same on deck's settings and on a screen of the master's (SCR-040).
func TestRealBrowserTheGearScreenHoldsDecksAndTheMastersScreens(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	var m struct {
		System []struct {
			Key   string
			Links []struct{ Project, Name, Title string }
		}
	}
	e.Must("deck.menu_get", nil, &m)
	var master []string
	for _, g := range m.System {
		if g.Key == "master" {
			for _, l := range g.Links {
				master = append(master, "#/p/"+l.Project+"/"+l.Name)
			}
		}
	}
	if len(master) == 0 {
		t.Fatalf("menu_get gives the master's group: %+v", m.System)
	}

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/settings")
	b.until("the tabs of the gear screen", `document.querySelectorAll('[data-places] a').length > 5`)
	row := `[...document.querySelectorAll('[data-places] a')].map((a) => a.getAttribute('href') + '=' + a.innerText.trim()).join('|')`
	tabs := b.eval(row)
	for _, want := range []string{"#/deck/settings=Settings", "#/deck/look=Look", "#/deck/schedule=Schedule", "#/deck/spend=Spend", "#/deck/files=Files"} {
		if !strings.Contains("|"+tabs+"|", "|"+want+"|") {
			t.Fatalf("the gear screen holds %s: %s", want, tabs)
		}
	}
	for _, h := range master {
		if !strings.Contains(tabs, h+"=") {
			t.Fatalf("the gear screen holds the master's %s: %s", h, tabs)
		}
	}
	seen := map[string]bool{}
	for _, tab := range strings.Split(tabs, "|") {
		name := tab[strings.Index(tab, "=")+1:]
		if seen[name] {
			t.Fatalf("each tab has its own name, %q twice: %s", name, tabs)
		}
		seen[name] = true
	}
	if got := b.eval(`document.querySelector('[data-places] a[aria-current=page]')?.getAttribute('href')`); got != "#/deck/settings" {
		t.Fatalf("the settings tab is current: %s", got)
	}
	b.shot("gear-deck")

	b.eval(`(document.querySelector('[data-places] a[href="` + master[0] + `"]').click(), '')`)
	b.until("the master's screen", `location.hash === '`+master[0]+`' && document.querySelector('[data-places] a[aria-current=page]')?.getAttribute('href') === '`+master[0]+`'`)
	if got := b.eval(row); got != tabs {
		t.Fatalf("a master's tab shows the same row:\n%s\n%s", got, tabs)
	}
	b.shot("gear-master")
}
