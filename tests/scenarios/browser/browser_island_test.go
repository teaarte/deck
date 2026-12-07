package browser

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// islandEl is the island of the page.
const islandEl = `document.querySelector('[data-island]')`

// islandRect is the island's rect and the page's width as JSON.
const islandRect = `JSON.stringify((() => { const r = ` + islandEl + `.getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height, vw: innerWidth } })())`

// islandStill holds once the island's growth ended: no transition of it runs.
const islandStill = `(` + islandEl + `.getAnimations({ subtree: true }).every((a) => a.playState !== 'running' || a.effect.getTiming().iterations === Infinity))`

// islandHTML is "ok" when each button of the island answers a press at its middle.
const islandHTML = `(() => {
  const bad = [...` + islandEl + `.querySelectorAll('button')].filter((el) => {
    const r = el.getBoundingClientRect();
    if (r.width < 4 || r.height < 4) return false;
    const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
    return !at || !el.contains(at);
  });
  return bad.length ? 'not pressed as HTML: ' + bad.map((el) => el.outerHTML.slice(0, 80)).join(' | ') : 'ok';
})()`

type rect struct{ X, Y, W, H, VW float64 }

func (b *playwright) islandAt() rect {
	b.t.Helper()
	var r rect
	if err := json.Unmarshal([]byte(b.eval(islandRect)), &r); err != nil {
		b.t.Fatalf("the island's rect: %v", err)
	}
	return r
}

// islandEnv is a deck with a module whose posts through a token wait for the owner, and the browser on Today.
func islandEnv(t *testing.T, w, h int) (*harness.Env, *playwright, func(id string), func() int) {
	t.Helper()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t)
	e.Project("notes", asksModule(svc.URL))
	_, tok := e.Token("terminal", "deck.*", "notes.*")
	post := func(id string) {
		t.Helper()
		if code, out := e.As(tok).Call("notes.post", map[string]any{"id": id, "text": "hi"}); code >= 300 || !strings.Contains(string(out), `"waiting"`) {
			t.Fatalf("a post waits for the owner: %d %s", code, out)
		}
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": w, "height": h})
	b.Open(e, "#/deck/cockpit")
	b.until("a calm island in the panel's material", islandEl+`?.dataset.island === 'idle' && `+islandStill+` && `+materialOf("[data-island]")+`?.kind === 'panel'`)
	return e, b, post, func() int { return len(svc.Requests()) }
}

// grows checks the island grew from its anchor, the right corner or the top centre, wearing its material as it stands.
func grows(t *testing.T, b *playwright, folded, grown rect, centre bool) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) < 2 }
	switch {
	case grown.W <= folded.W || grown.H <= folded.H*2:
		t.Fatalf("the island grows into the ask's card: %+v then %+v", folded, grown)
	case !near(grown.Y, folded.Y):
		t.Fatalf("the island keeps its top: %+v then %+v", folded, grown)
	case centre && !near(grown.X+grown.W/2, folded.X+folded.W/2):
		t.Fatalf("on a phone the island grows from the top centre: %+v then %+v", folded, grown)
	case !centre && !near(grown.X+grown.W, folded.X+folded.W):
		t.Fatalf("on a computer the island grows from its right corner: %+v then %+v", folded, grown)
	}
	if got := b.eval(everyWorn); got != "ok" {
		t.Fatalf("the grown island wears its material where it stands: %s", got)
	}
	if got := b.eval(islandHTML); got != "ok" {
		t.Fatalf("the island's buttons are HTML: %s", got)
	}
	// The change is what a yes lets happen, its target included, beside the yes as on Today; the rest says nothing internal.
	change := islandEl + `.querySelector('[data-ask] [data-change]')?.innerText ?? ''`
	if got := b.eval(change); !strings.Contains(got, "POST") {
		t.Fatalf("the island shows what a yes changes beside it: %q", got)
	}
	if got := b.eval(islandEl + `.innerText.replace(` + change + `, '')`); strings.Contains(got, "127.0.0.1") || strings.Contains(got, "token #") {
		t.Fatalf("nothing internal shows on the island: %q", got)
	}
}

// TestRealBrowserIslandGrowsForAnAsk: on a computer the calm island at the top right grows from its corner into the
// ask's card, its buttons the ask's own; folded it keeps the count; with reduced motion it grows at once, still there.
func TestRealBrowserIslandGrowsForAnAsk(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, sent := islandEnv(t, 1440, 900)
	folded := b.islandAt()
	if folded.X+folded.W < folded.VW-420 || folded.Y > 80 {
		t.Fatalf("the island sits at the top right: %+v", folded)
	}
	if got := b.eval(`getComputedStyle(` + islandEl + `).transitionDuration`); got == "0s" || got == "" {
		t.Fatalf("the island grows in motion: %q", got)
	}
	b.shot("island-calm")

	post("a")
	b.until("the island grown into the ask's card", islandEl+`?.dataset.island === 'ask' && 'grown' in `+islandEl+`.dataset && `+
		islandEl+`.querySelector('[data-ask] [data-verb="allow"]') && `+islandStill)
	grows(t, b, folded, b.islandAt(), false)
	b.shot("island-ask")

	b.press(`[data-island-pill]`)
	b.until("the island folded, the ask counted", `!('grown' in `+islandEl+`.dataset) && `+islandEl+`.querySelector('[data-island-count]')?.innerText === '1' && `+islandStill)
	if len(e.Asks()) != 1 {
		t.Fatal("folding leaves the ask waiting")
	}
	b.shot("island-folded")
	b.press(`[data-island-pill]`)
	b.until("the island grown again", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask] [data-verb="allow"]')`)
	before := sent()
	b.press(`[data-island] [data-ask] [data-verb="allow"]`)
	e.Until("the post the island allowed goes out", func() bool { return sent() == before+1 })
	b.until("the island calm again", islandEl+`?.dataset.island !== 'ask' && !('grown' in `+islandEl+`.dataset)`)

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }); }`})
	b.until("reduced motion", `matchMedia('(prefers-reduced-motion: reduce)').matches`)
	still := b.islandAt()
	post("b")
	b.until("the island grown at once with reduced motion", `'grown' in `+islandEl+`.dataset && `+islandStill)
	if got := b.eval(`[getComputedStyle(` + islandEl + `).transitionDuration, getComputedStyle(` + islandEl + `.lastElementChild).transitionDuration].join(' ')`); got != "0s 0s" {
		t.Fatalf("with reduced motion the island grows without motion: %q", got)
	}
	grows(t, b, still, b.islandAt(), false)
	b.shot("island-reduced")
}

// TestRealBrowserIslandOnAPhone: on a phone the island sits at the top centre and grows from it; folded it keeps the
// count.
func TestRealBrowserIslandOnAPhone(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, _ := islandEnv(t, 390, 844)
	folded := b.islandAt()
	if math.Abs(folded.X+folded.W/2-folded.VW/2) > 2 || folded.Y > 80 {
		t.Fatalf("the island sits at the top centre: %+v", folded)
	}
	b.shot("island-phone-calm")
	post("a")
	post("b")
	b.until("the island grown into the first ask", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask]') && `+islandStill)
	grows(t, b, folded, b.islandAt(), true)
	b.shot("island-phone-ask")
	b.press(`[data-island] [data-verb="later"]`)
	b.until("the island folded, both asks counted", `!('grown' in `+islandEl+`.dataset) && `+islandEl+`.querySelector('[data-island-count]')?.innerText === '2' && `+islandStill)
	if n := len(e.Asks()); n != 2 {
		t.Fatalf("later leaves both asks waiting: %d", n)
	}
	if got := b.eval(`(() => { const d = document.querySelector('[data-dock][data-phone]')?.getBoundingClientRect(), i = ` + islandEl + `.getBoundingClientRect();
		return String(!!d && d.bottom <= innerHeight && i.bottom <= d.top) })()`); got != "true" {
		t.Fatalf("the dock at the foot of a phone, the island over it at the top: %s", got)
	}
	b.shot("island-phone-folded")
}
