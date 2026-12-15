package browser

import (
	"fmt"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserDekisHeadSaysItsNameOnce: Deki's head shows the mascot's face and its name once, and its settings offer
// no menu of Settings and Files, on a computer and a phone (SCR-038, SCR-014).
func TestRealBrowserDekisHeadSaysItsNameOnce(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.Open(e, "#/deck/apps")
	head := `(document.querySelector('[data-module-head]')?.parentElement ?? document.querySelector('[data-phone-head]'))`
	named := `[...` + head + `.querySelectorAll('*')].filter((x) => x.offsetParent
		&& [...x.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent).join('').trim() === 'Deki').length`
	for _, size := range [][2]int{{1400, 900}, {390, 844}} {
		b.call("browser_resize", map[string]any{"width": size[0], "height": size[1]})
		b.open(b.base + fmt.Sprintf("/?w=%d#/p/master/settings", size[0]))
		b.until(fmt.Sprintf("%dx%d Deki's settings with the mascot's face in the head", size[0], size[1]),
			`location.hash === '#/p/master/settings' && document.querySelector('[data-main] [role=tab]') && `+head+`?.querySelector('[data-deki=head]')`)
		if got := b.eval(`String(` + named + `)`); got != "1" {
			t.Fatalf("%dx%d Deki's head says its name once: %s", size[0], size[1], got)
		}
		if got := b.eval(`String(!document.querySelector('[data-module-more]'))`); got != "true" {
			t.Fatalf("%dx%d Deki's settings offer no Settings and no Files in a menu", size[0], size[1])
		}
		b.shot(fmt.Sprintf("deki-head-%d", size[0]))
	}
}
