package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"deck2/internal/provider"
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

// islandEnv is a deck with a module whose posts through a token wait for the owner, and the browser on the desktop.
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
	b.Open(e, "#/")
	b.until("a calm island in the panel's material", islandEl+`?.dataset.island === 'idle' && `+islandStill+` && `+materialOf("[data-island]")+`?.kind === 'panel'`)
	return e, b, post, func() int { return len(svc.Requests()) }
}

// grows checks the island grew from the top centre, wearing its material as it stands.
func grows(t *testing.T, b *playwright, folded, grown rect) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) < 2 }
	switch {
	case grown.W <= folded.W || grown.H <= folded.H*2:
		t.Fatalf("the island grows into the ask's card: %+v then %+v", folded, grown)
	case !near(grown.Y, folded.Y):
		t.Fatalf("the island keeps its top: %+v then %+v", folded, grown)
	case !near(grown.X+grown.W/2, folded.X+folded.W/2):
		t.Fatalf("the island grows from the top centre: %+v then %+v", folded, grown)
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

// TestRealBrowserIslandGrowsForAnAsk: on a computer the calm island at the top centre grows from it into the ask's
// card, its buttons the ask's own; folded it keeps the count; with reduced motion it grows at once, still there.
func TestRealBrowserIslandGrowsForAnAsk(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, sent := islandEnv(t, 1440, 900)
	folded := b.islandAt()
	if math.Abs(folded.X+folded.W/2-folded.VW/2) > 2 || folded.Y > 80 {
		t.Fatalf("the island sits at the top centre: %+v", folded)
	}
	if got := b.eval(`getComputedStyle(` + islandEl + `).transitionDuration`); got == "0s" || got == "" {
		t.Fatalf("the island grows in motion: %q", got)
	}
	b.shot("island-calm")

	post("a")
	b.until("the island grown into the ask's card", islandEl+`?.dataset.island === 'ask' && 'grown' in `+islandEl+`.dataset && `+
		islandEl+`.querySelector('[data-ask] [data-verb="allow"]') && `+islandStill)
	grows(t, b, folded, b.islandAt())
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
	grows(t, b, still, b.islandAt())
	b.shot("island-reduced")
}

// TestRealBrowserIslandOnAPhone: on a phone the island sits at the top centre and grows from it; Later on each ask
// of its stack folds it, keeping the count.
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
	grows(t, b, folded, b.islandAt())
	b.shot("island-phone-ask")
	first := b.eval(islandEl + `.querySelector('[data-ask]').dataset.ask`)
	b.press(`[data-island] [data-verb="later"]`)
	b.until("Later puts the next ask of the stack in its place", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask]')?.dataset.ask !== '`+first+`'`)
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

// TestRealBrowserIslandHoldsAStackOfAsks: a question in words hides no call ask; after Later a newer ask grows the
// island; asks answered in a row keep it open; a press outside folds it, the pill opens it, then the question's topic.
func TestRealBrowserIslandHoldsAStackOfAsks(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Tool(ctx, "chat_block_show", map[string]any{"block": `{"type": "choice", "title": "Way", "options": [{"label": "Train"}, {"label": "Plane"}]}`})
		return provider.Result{}
	}))
	e.Project("notes", asksModule(svc.URL))
	_, tok := e.Token("terminal", "deck.*", "notes.*")
	post := func(id string) int64 {
		t.Helper()
		if code, out := e.As(tok).Call("notes.post", map[string]any{"id": id, "text": "hi"}); code >= 300 || !strings.Contains(string(out), `"waiting"`) {
			t.Fatalf("a post waits for the owner: %d %s", code, out)
		}
		as := e.Asks()
		return as[len(as)-1].ID
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("a calm island", islandEl+`?.dataset.island === 'idle'`)
	card := func(what string, id int64, count int) {
		t.Helper()
		// A count of 0 is not checked: an answer held for its moment of Undo is still counted.
		b.until(what, fmt.Sprintf(`'grown' in %s.dataset && %s.querySelector('[data-ask]')?.dataset.ask === '%d'
			&& %s.querySelectorAll('[data-ask]').length === 1 && (%d === 0 || %s.querySelector('[data-island-count]')?.innerText === '%d')`,
			islandEl, islandEl, id, islandEl, count, islandEl, count))
	}
	folded := func(what string, count int) {
		t.Helper()
		b.until(what, fmt.Sprintf(`!('grown' in %s.dataset) && %s.querySelector('[data-island-count]')?.innerText === '%d'`, islandEl, islandEl, count))
	}

	topic := e.Say(0, "which way")
	b.until("a question in words on the island", islandEl+`?.dataset.island === 'ask'`)
	folded("the question in words stays the pill with its count", 1)
	a := post("a")
	card("a call ask behind the question grows the island", a, 2)
	b.press(`[data-island] [data-ask] [data-verb="later"]`)
	folded("Later folds it to the pill", 2)
	bb := post("b")
	card("a newer ask after Later grows the island", bb, 3)
	c, d := post("c"), post("d")
	card("the stack keeps its first card, counting the rest", bb, 5)

	b.eval(`(window.islandFolds = 0, new MutationObserver(() => { if (!('grown' in ` + islandEl + `.dataset)) window.islandFolds++ })
		.observe(` + islandEl + `, { attributes: true, attributeFilter: ['data-grown'] }), '')`)
	before := svc.Requests()
	b.press(`[data-island] [data-ask] [data-verb="allow"]`)
	card("the next ask in place of the answered", c, 0)
	b.press(`[data-island] [data-ask] [data-verb="allow"]`)
	card("the next again", d, 0)
	if got := b.eval(`String(window.islandFolds)`); got != "0" {
		t.Fatalf("the island stays open between the asks of its stack: folded %s times", got)
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.mouse.click(8, 450); }`})
	e.Until("the answered posts go out", func() bool { return len(svc.Requests()) == len(before)+2 })
	folded("a press outside folds the stack to the pill", 3)
	b.press(`[data-island-pill]`)
	card("the pill opens the stack again at its oldest", a, 3)
	b.press(`[data-island] [data-ask] [data-verb="allow"]`)
	card("then the next", d, 0)
	b.press(`[data-island] [data-ask] [data-verb="allow"]`)
	folded("the stack empty, the island folds, the question left", 1)
	e.Until("every answered post goes out", func() bool { return len(svc.Requests()) == len(before)+4 })
	b.press(`[data-island-pill]`)
	b.until("the pill opens the question's topic", `document.querySelector('[data-chat-panel] [data-chat-input]') && document.querySelector('[data-chat-panel]').innerText.includes('Plane')`)
	if as := e.Asks(); len(as) != 1 || as[0].Kind != "question" {
		t.Fatalf("only the question in words waits: %+v (topic %d)", as, topic)
	}
}
