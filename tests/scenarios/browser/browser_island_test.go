package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// islandEl is the island of the page.
const islandEl = `document.querySelector('[data-island]')`

// islandRect is the island's rect and the page's width as JSON.
const islandRect = `JSON.stringify((() => { const r = ` + islandEl + `.getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height, vw: innerWidth, vh: innerHeight } })())`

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

// capsule is "ok" when the island is a solid black capsule, its radius half its height, with no frame, blur or material.
const capsule = `(() => { const el = ` + islandEl + `, s = getComputedStyle(el), h = el.getBoundingClientRect().height, bad = [];
  if (s.backgroundColor !== 'rgb(0, 0, 0)' || s.backgroundImage !== 'none') bad.push('background ' + s.backgroundColor + ' ' + s.backgroundImage);
  if (Math.abs(parseFloat(s.borderTopLeftRadius) - h / 2) > 0.5) bad.push('radius ' + s.borderTopLeftRadius + ' of ' + h);
  if (s.borderTopWidth !== '0px' || s.borderBottomWidth !== '0px') bad.push('border ' + s.borderTopWidth);
  if (s.backdropFilter !== 'none') bad.push('backdrop ' + s.backdropFilter);
  if (el.dataset.surface) bad.push('material ' + el.dataset.surface);
  return bad.join(', ') || 'ok' })()`

// hugs is the island's width less that of its pill's content, its paddings and gaps.
const hugs = `(() => { const p = ` + islandEl + `.querySelector('[data-island-pill]'), s = getComputedStyle(p);
  const kids = [...p.children].filter((x) => x.getBoundingClientRect().width > 0);
  const w = kids.reduce((n, x) => n + x.getBoundingClientRect().width, 0) + parseFloat(s.columnGap) * (kids.length - 1) + parseFloat(s.paddingLeft) + parseFloat(s.paddingRight);
  return String(` + islandEl + `.getBoundingClientRect().width - w) })()`

// lightOnBlack is "ok" when the text and the buttons of the island's card are light, else the dark ones.
const lightOnBlack = `(() => { const lum = (c) => { const m = c.match(/[\d.]+/g).map(Number), k = c.startsWith('color(') ? 1 : 255;
    return (0.2126 * m[0] + 0.7152 * m[1] + 0.0722 * m[2]) / k };
  const els = [...` + islandEl + `.querySelectorAll('[data-ask] [data-headline], [data-ask] [data-change], [data-ask] button')];
  const bad = els.filter((x) => lum(getComputedStyle(x).color) < 0.7).map((x) => x.outerHTML.slice(0, 60) + ' ' + getComputedStyle(x).color);
  return els.length ? bad.join(' | ') || 'ok' : 'no card' })()`

// bounded is "ok" when the open island takes at most two thirds of the window, its body scrolls and the ask's buttons are
// in view and pressed where they stand.
const bounded = `(() => { const r = ` + islandEl + `.getBoundingClientRect(), body = ` + islandEl + `.querySelector('[data-ask]').parentElement, bad = [];
  if (r.height > innerHeight * 2 / 3 + 1) bad.push('height ' + r.height + ' of ' + innerHeight);
  if (body.scrollHeight <= body.clientHeight || !/auto|scroll/.test(getComputedStyle(body).overflowY)) bad.push('no scroll ' + body.scrollHeight + '/' + body.clientHeight);
  for (const x of ` + islandEl + `.querySelectorAll('[data-ask] button[data-verb]')) {
    const b = x.getBoundingClientRect(), at = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2);
    if (b.top < 0 || b.bottom > innerHeight || b.bottom > r.bottom + 1 || !at || !x.contains(at)) bad.push('button out of view ' + x.dataset.verb);
  }
  return bad.join(', ') || 'ok' })()`

// sampleFrames records the island's box each frame for 240 frames, and the easing of its morph while it runs.
const sampleFrames = `(window.fr = [], window.ease = '', window.nd = ` + islandEl + `, (function f() { const el = ` + islandEl + `, r = el.getBoundingClientRect();
  const m = el.getAnimations().find((x) => x.id === 'morph'); if (m) ease = m.effect.getTiming().easing;
  fr.push([r.width, r.height, el === nd, performance.now()]); if (fr.length < 240) requestAnimationFrame(f) })(), '')`

// framesOf says how the sampled box moved: what broke the morph, the most values a side passed between its ends, the
// easing; a jump is a step of over half the way between two frames that came in time, not one a slow host dropped.
const framesOf = `JSON.stringify((() => { const a = fr[0], z = fr[fr.length - 1], bad = []; let mids = 0;
  if (fr.some((x) => !x[2])) bad.push('another node');
  for (const [i, side] of [[0, 'width'], [1, 'height']]) {
    const lo = Math.min(a[i], z[i]), span = Math.max(a[i], z[i]) - lo;
    if (span < 2) continue;
    const mid = new Set(fr.map((x) => Math.round(x[i])).filter((v) => Math.abs(v - a[i]) >= 1 && Math.abs(v - z[i]) >= 1)).size;
    mids = Math.max(mids, mid);
    if (mid < 3) bad.push(side + ' passes ' + mid + ' values from ' + Math.round(a[i]) + ' to ' + Math.round(z[i]));
    if (fr.some((x) => x[i] < lo - span * 0.15 - 2 || x[i] > lo + span * 1.15 + 2)) bad.push(side + ' leaves its way: ' + fr.map((x) => Math.round(x[i])).join(' '));
    if (fr.some((x, k) => k && x[3] - fr[k - 1][3] < 25 && Math.abs(x[i] - fr[k - 1][i]) > span / 2)) bad.push(side + ' jumps: ' + fr.map((x) => Math.round(x[i])).join(' '));
  }
  return { bad: bad.join(', ') || 'ok', mids, ease } })())`

// cutWindow is "ok" when the sampled frames end at the island's box as it stands and moved 2 px or more from their first.
const cutWindow = `(() => { const a = fr[0], z = fr[fr.length - 1], r = ` + islandEl + `.getBoundingClientRect(), bad = [];
  if (Math.max(Math.abs(z[0] - a[0]), Math.abs(z[1] - a[1])) < 2) bad.push('no change from ' + a[0] + 'x' + a[1]);
  if (Math.abs(z[0] - r.width) >= 1 || Math.abs(z[1] - r.height) >= 1) bad.push('last ' + z[0] + 'x' + z[1] + ', now ' + r.width + 'x' + r.height);
  return bad.join(', ') || 'ok' })()`

// morphs samples the island's box each frame while act changes it, and says how it moved.
func (b *playwright) morphs(act func()) (bad string, mids int, ease string) {
	b.t.Helper()
	b.eval(sampleFrames)
	act()
	b.until("the frames of the change", `fr.length >= 240`)
	var m struct {
		Bad  string
		Mids int
		Ease string
	}
	if err := json.Unmarshal([]byte(b.eval(framesOf)), &m); err != nil {
		b.t.Fatalf("the frames: %v", err)
	}
	return m.Bad, m.Mids, m.Ease
}

type rect struct{ X, Y, W, H, VW, VH float64 }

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
	b.until("a calm island, a black capsule", islandEl+`?.dataset.island === 'idle' && `+islandStill+` && `+capsule+` === 'ok'`)
	return e, b, post, func() int { return len(svc.Requests()) }
}

// grows checks the island grew from the top centre, black as it stands; on a phone into a sheet at the foot.
func grows(t *testing.T, b *playwright, folded, grown rect) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) < 2 }
	phone := grown.VW < 600
	switch {
	case grown.W <= folded.W || grown.H <= folded.H*2:
		t.Fatalf("the island grows into the ask's card: %+v then %+v", folded, grown)
	case !phone && !near(grown.Y, folded.Y):
		t.Fatalf("the island keeps its top: %+v then %+v", folded, grown)
	case phone && grown.Y+grown.H < grown.VH-40:
		t.Fatalf("on a phone the open ask is a sheet at the foot: %+v then %+v", folded, grown)
	case !near(grown.X+grown.W/2, folded.X+folded.W/2):
		t.Fatalf("the island grows from the centre: %+v then %+v", folded, grown)
	}
	if got := b.eval(`getComputedStyle(` + islandEl + `).backgroundColor`); got != "rgb(0, 0, 0)" {
		t.Fatalf("the grown island stays black: %s", got)
	}
	if got := b.eval(islandHTML); got != "ok" {
		t.Fatalf("the island's buttons are HTML: %s", got)
	}
	// The card says nothing internal at once; what a yes lets happen, its target included, is under its details.
	shown := islandEl + `.querySelectorAll('[data-ask] :is([data-heading], [data-headline], [data-why], [data-waits])')`
	if got := b.eval(`[...` + shown + `].map((x) => x.innerText).join(' ')`); got == "" || strings.Contains(got, "127.0.0.1:") || strings.Contains(got, "token #") {
		t.Fatalf("nothing internal shows on the island: %q", got)
	}
	if phone {
		if got := b.eval(`[...` + islandEl + `.querySelectorAll('[data-ask] button')].map((x) => x.getBoundingClientRect().height).filter((h) => h < 44).join()`); got != "" {
			t.Fatalf("on a phone the buttons of an ask are 44 px: %s", got)
		}
	}
	b.eval(`(` + islandEl + `.querySelector('[data-ask] [data-details]:not([aria-expanded=true])')?.click(), '')`)
	b.until("what a yes changes under the details", islandEl+`.querySelector('[data-ask]')?.innerText.includes('POST')`)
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
	if got := b.eval(`document.documentElement.dataset.deckMotion !== 'off' && getComputedStyle(document.documentElement).getPropertyValue('--deck-motion-spring')`); got == "" || got == "false" || got == "0ms" {
		t.Fatalf("the island grows in motion, by the theme's spring: %q", got)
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

// openFrames records each frame for 240 frames the island's height, corners, how many morphs it started, its width and
// the frame's time, and the time of the press on the island.
const openFrames = `(window.of = [], window.ms = new Set(), window.pressedAt = 0, document.addEventListener('click', () => { pressedAt ||= performance.now() }, true),
  (function f(now) { const el = ` + islandEl + `, r = el.getBoundingClientRect();
  for (const a of el.getAnimations()) if (a.id === 'morph') ms.add(a);
  of.push([r.height, parseFloat(getComputedStyle(el).borderTopLeftRadius), ms.size, r.width, now ?? performance.now()]); if (of.length < 240) requestAnimationFrame(f) })(), '')`

// answeredAt is how long after the press the first frame showed the island's box changed, in ms; -1 for never.
const answeredAt = `(() => { const a = of[0], x = of.find((y) => y[4] >= pressedAt && (Math.abs(y[0] - a[0]) >= 1 || Math.abs(y[3] - a[3]) >= 1));
  return String(x && pressedAt ? Math.round(x[4] - pressedAt) : -1) })()`

// openedOnce is "ok" when the opening grew in one morph, back only by the spring's settle (5%), corners passing values
// between, to the island's box and derived corners; the sheet's concentric, less its inset.
const openedOnce = `(() => { const el = ` + islandEl + `, r = el.getBoundingClientRect(), a = of[0], z = of[of.length - 1], bad = [];
  const want = Math.min(a[1] * 26 / 18, r.width / 3), ss = getComputedStyle(el.querySelector('[data-today-panel]').closest('[data-surface]').parentElement), sheet = parseFloat(ss.borderTopLeftRadius), inset = parseFloat(ss.marginLeft);
  if (z[2] !== 1) bad.push(z[2] + ' morphs');
  for (const [i, side] of [[0, 'height'], [1, 'corners']]) {
    const span = Math.abs(z[i] - a[i]); let top = -Infinity;
    for (const x of of) { if (x[i] < top - span * 0.05 - 0.5) { bad.push(side + ' went back: ' + of.map((y) => y[i].toFixed(1)).join(' ')); break } top = Math.max(top, x[i]) }
  }
  if (new Set(of.map((x) => x[1].toFixed(1)).filter((v) => v !== a[1].toFixed(1) && v !== z[1].toFixed(1))).size < 3) bad.push('corners jump: ' + of.map((y) => y[1].toFixed(1)).join(' '));
  if (Math.abs(z[0] - r.height) >= 1) bad.push('ended at ' + z[0] + ', the box is ' + r.height);
  if (Math.abs(z[1] - want) > 0.5) bad.push('corners ' + z[1] + ', derived ' + want);
  if (Math.abs(sheet - (want - inset)) > 0.5) bad.push('sheet corners ' + sheet + ', derived ' + (want - inset));
  return bad.join(', ') || 'ok' })()`

// corners are the island's and its sheet's corners, in px.
const corners = `[` + islandEl + `, document.querySelector('[data-today-panel]').closest('[data-surface]').parentElement].map((x) => parseFloat(getComputedStyle(x).borderTopLeftRadius).toFixed(2)).join(' ')`

// TestRealBrowserTheIslandOpensOnce: cold and on a slow network, a press grows the island at once and Today unfolds it
// in one morph to its whole height, size and corners on one clock, to the corners the theme's island-radius derives.
func TestRealBrowserTheIslandOpensOnce(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, _, _ := islandEnv(t, 1440, 900)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const s = await page.context().newCDPSession(page);
		await s.send('Network.enable');
		await s.send('Network.emulateNetworkConditions', { offline: false, latency: 200, downloadThroughput: -1, uploadThroughput: -1 }); }`})
	opened := `'today' in ` + islandEl + `.dataset && ` + islandEl + `.querySelector('[data-today-panel] [data-block]') && ` + islandStill
	b.eval(openFrames)
	b.press(`[data-island-pill]`)
	b.until("the frames of the opening", `of.length >= 240`)
	b.until("Today unfolded", opened)
	if got := b.eval(openedOnce); got != "ok" {
		t.Fatalf("with a cold cache Today unfolds the island once: %s", got)
	}
	// The press answers in the next frames, not after Today's read: two frames of a slow host's 60 Hz.
	if got, _ := strconv.Atoi(b.eval(answeredAt)); got < 0 || got > 50 {
		t.Fatalf("with a cold cache and a slow network the island grows at once from the press: %d ms", got)
	}

	e.Must("deck.theme_save", map[string]any{"name": "corners", "text": `{"version": 1, "title": {"en": "Corners"}, "mood": "m",
		"tokens": {"island-radius": "9px"}}`}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "corners"}, nil)
	b.eval(`(location.hash = '#/', location.reload(), '')`)
	b.until("the calm island of the theme", islandEl+`?.dataset.island === 'idle' && getComputedStyle(`+islandEl+`).borderTopLeftRadius === '9px' && `+islandStill)
	b.press(`[data-island-pill]`)
	b.until("Today unfolded", opened)
	if got := b.eval(corners); got != "13.00 5.00" {
		t.Fatalf("island-radius 9px gives the open island 9 x 26/18 and its sheet 8 px less, its inset: %s", got)
	}
}

// TestRealBrowserIslandOnAPhone: on a phone the island sits at the top centre and an ask opens as a sheet at the foot;
// Later on each ask of its stack sets it aside and folds the island.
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
	b.later()
	b.until("Later puts the next ask of the stack in its place", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask]')?.dataset.ask !== '`+first+`'`)
	b.later()
	b.until("the island folded, both asks set aside", `!('grown' in `+islandEl+`.dataset) && !`+islandEl+`.querySelector('[data-island-count]') && `+islandStill)
	if n := len(allAsks(e)); n != 2 {
		t.Fatalf("later leaves both asks waiting: %d", n)
	}
	if got := b.eval(`(() => { const d = document.querySelector('[data-dock][data-phone]')?.getBoundingClientRect(), i = ` + islandEl + `.getBoundingClientRect();
		return String(!!d && d.bottom <= innerHeight && i.bottom <= d.top) })()`); got != "true" {
		t.Fatalf("the dock at the foot of a phone, the island over it at the top: %s", got)
	}
	b.shot("island-phone-folded")
}

// TestRealBrowserIslandHoldsAStackOfAsks: a question in words hides no call ask; Later sets an ask aside and a newer ask
// grows the island; asks answered in a row keep it open; a press outside folds it, the pill opens it, then the question's topic.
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
	b.later()
	folded("Later sets it aside and folds the island to the pill", 1)
	bb := post("b")
	card("a newer ask after Later grows the island", bb, 2)
	c, d := post("c"), post("d")
	card("the stack keeps its first card, counting the rest", bb, 4)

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
	folded("a press outside folds the stack to the pill", 2)
	b.press(`[data-island-pill]`)
	card("the pill opens the stack again at what is left", d, 2)
	b.press(`[data-island] [data-ask] [data-verb="allow"]`)
	folded("the stack empty, the island folds, the question left", 1)
	e.Until("every answered post goes out", func() bool { return len(svc.Requests()) == len(before)+3 })
	b.press(`[data-island-pill]`)
	b.until("the pill opens the question's topic", `document.querySelector('[data-chat-panel] [data-chat-input]') && document.querySelector('[data-chat-panel]').innerText.includes('Plane')`)
	if as := e.Asks(); len(as) != 1 || as[0].Kind != "question" {
		t.Fatalf("only the question in words waits: %+v (topic %d)", as, topic)
	}
}

// TestRealBrowserTheIslandIsACapsule: in both schemes a black capsule as wide as its dot, date and time; it morphs into
// Today and an ask's card and back by a spring, or a cut; open, light on black within 2/3 of the window.
func TestRealBrowserTheIslandIsACapsule(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, _, _ := islandEnv(t, 1440, 900)
	_, tok := e.Token("terminal", "deck.*", "notes.*")
	long := strings.Repeat("A long line of the note that the module posts to the service. ", 60)
	post := func(id string) int64 {
		t.Helper()
		if code, out := e.As(tok).Call("notes.post", map[string]any{"id": id, "text": long}); code >= 300 || !strings.Contains(string(out), `"waiting"`) {
			t.Fatalf("a post waits for the owner: %d %s", code, out)
		}
		as := e.Asks()
		return as[len(as)-1].ID
	}
	sizes := []struct{ w, h int }{{1440, 900}, {390, 844}}
	look := func(w, h int, scheme, state string) {
		t.Helper()
		b.call("browser_resize", map[string]any{"width": w, "height": h})
		b.keepLook(e, "scheme", scheme)
		b.eval(`(location.hash = '#/', location.reload(), '')`)
		b.until("the island "+state+" in "+scheme, `document.documentElement.dataset.mantineColorScheme === '`+scheme+`' && `+islandEl+
			`?.dataset.island === '`+map[bool]string{true: "ask", false: "idle"}[state == "open"]+`' && `+islandStill)
	}

	calm := map[int]float64{}
	for _, sz := range sizes {
		for _, scheme := range []string{"light", "dark"} {
			look(sz.w, sz.h, scheme, "calm")
			if got := b.eval(capsule); got != "ok" {
				t.Fatalf("calm in %s at %d the island is a black capsule: %s", scheme, sz.w, got)
			}
			if got, err := strconv.ParseFloat(b.eval(hugs), 64); err != nil || math.Abs(got) > 3 {
				t.Fatalf("calm in %s at %d the island is as wide as its content: %.1f px more (%v)", scheme, sz.w, got, err)
			}
			if got := b.eval(islandEl + `.querySelector('[data-today-time]')?.innerText ?? ''`); !strings.Contains(got, ":") {
				t.Fatalf("the calm island shows the time: %q", got)
			}
			calm[sz.w] = b.islandAt().W
			b.shot(fmt.Sprintf("island-capsule-calm-%s-%d", scheme, sz.w))
		}
	}

	answer := func() {
		t.Helper()
		b.press(`[data-island] [data-ask] [data-verb="allow"]`)
		b.until("the island calm again", islandEl+`?.dataset.island === 'idle' && `+islandStill)
	}
	grown := `'grown' in ` + islandEl + `.dataset && ` + islandEl + `.querySelector('[data-ask] [data-verb="allow"]') && ` + islandStill
	escape := func() {
		b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
	}
	for _, sz := range sizes {
		look(sz.w, sz.h, "light", "calm")
		// The island grows on the spring and folds on the theme's ease-in, speeding up toward its end.
		folding := b.eval(`getComputedStyle(document.documentElement).getPropertyValue('--deck-ease-in').trim()`)
		morph := func(what string, act func(), done string, fold bool) {
			t.Helper()
			bad, _, ease := b.morphs(act)
			b.until("the island "+what, done)
			if bad != "ok" || fold && ease != folding || !fold && !strings.HasPrefix(ease, "linear(") {
				t.Fatalf("at %d the island %s by a morph of one node on its easing: %s (easing %q)", sz.w, what, bad, ease)
			}
		}
		morph("opens Today", func() { b.press(`[data-island-pill]`) }, `'today' in `+islandEl+`.dataset && `+islandStill, false)
		morph("folds Today", escape, `!('today' in `+islandEl+`.dataset) && `+islandStill, true)
		morph("grows for an ask", func() { post(fmt.Sprintf("m%d", sz.w)) }, grown, false)
		morph("folds the ask", func() { b.press(`[data-island-pill]`) }, `!('grown' in `+islandEl+`.dataset) && `+islandStill, true)
		b.press(`[data-island-pill]`)
		b.until("the ask open again", grown)
		answer()
	}

	look(1440, 900, "light", "calm")
	a := post("a")
	b.until("the island grown into the ask's card", grown)
	for _, sz := range sizes {
		for _, scheme := range []string{"light", "dark"} {
			look(sz.w, sz.h, scheme, "open")
			b.press(`[data-island-pill]`)
			b.until("the island grown", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask] [data-details]') && `+islandStill)
			if got := b.eval(lightOnBlack); got != "ok" {
				t.Fatalf("open in %s at %d the card is light on black: %s", scheme, sz.w, got)
			}
			if open := b.islandAt().W; open <= calm[sz.w] {
				t.Fatalf("at %d the calm island (%.0f) is narrower than the open one (%.0f)", sz.w, calm[sz.w], open)
			}
			b.press(`[data-island] [data-ask] [data-details]`)
			b.until("the ask's details open", islandEl+`.querySelector('[data-ask] [data-details][aria-expanded=true]') && `+islandStill)
			if got := b.eval(bounded); got != "ok" {
				t.Fatalf("open in %s at %d with the details the island is bounded: %s", scheme, sz.w, got)
			}
			b.shot(fmt.Sprintf("island-capsule-open-%s-%d", scheme, sz.w))
		}
	}

	look(1440, 900, "light", "open")
	b.press(`[data-island-pill]`)
	b.until("the ask's card", islandEl+`.querySelector('[data-ask="`+fmt.Sprint(a)+`"] [data-verb="allow"]')`)
	answer()
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }); }`})
	b.until("reduced motion", `matchMedia('(prefers-reduced-motion: reduce)').matches`)
	cut := func(what, id string) {
		t.Helper()
		_, mids, _ := b.morphs(func() { post(id) })
		b.until("the island grown "+what, grown)
		// The sampled frames end at the grown box, 2 px or more from where they began: the island grew inside them.
		if got := b.eval(cutWindow); got != "ok" {
			t.Fatalf("%s the island grows inside the sampled frames: %s", what, got)
		}
		if mids > 1 {
			t.Fatalf("%s the island grows in a cut: %d values between", what, mids)
		}
		answer()
	}
	cut("with reduced motion", "b")
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'no-preference' }); }`})
	b.keepLook(e, "motion", "off")
	b.eval(`(location.reload(), '')`)
	b.until("the motion off", `document.documentElement.dataset.deckMotion === 'off' && `+islandEl+`?.dataset.island === 'idle'`)
	cut("with the motion off", "c")

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.clock.install({ time: new Date(2026, 2, 14, 9, 41, 30) }); await page.reload(); }`})
	b.until("the calm island at the page's time", islandEl+`?.querySelector('[data-today-time]')?.innerText.includes('09:41') && `+islandEl+`.querySelector('[data-today-date]').innerText.includes('14')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.clock.fastForward('01:00'); }`})
	b.until("a minute later the island shows the new time", islandEl+`?.querySelector('[data-today-time]')?.innerText.includes('09:42')`)
}

// centres are the horizontal centres of the island, the dock and the screen's column, the dock's and the column's
// null when not shown.
const centres = `(() => { const c = (el) => { const r = el?.getBoundingClientRect(); return r && r.width ? (r.left + r.right) / 2 : null };
  return [c(` + islandEl + `), c(document.querySelector('[data-dock]')), c(document.querySelector('[data-main]'))] })()`

// slideFrames records the centres each frame for 90 frames.
const slideFrames = `(window.cf = [], (function f() { cf.push(` + centres + `); if (cf.length < 90) requestAnimationFrame(f) })(), '')`

// offCentre is "ok" when in every frame the island's centre is the dock's within a pixel, and the island moved through
// at least three places, gliding while the column took its width at once; else the frames.
const offCentre = `(() => { const bad = cf.filter(([i, d]) => Math.abs(i - d) > 1);
  const moved = new Set(cf.map((x) => Math.round(x[0]))).size;
  return !bad.length && moved >= 3 ? 'ok' : 'moved ' + moved + ': ' + cf.map((x) => x.map(Math.round).join('/')).join(' ') })()`

// TestRealBrowserTheIslandCentresOnTheColumn: the island centres on the screen's column, and on the dock in every frame
// of the chat's slide in and out; at full width it keeps a band of its own above the chat's head.
func TestRealBrowserTheIslandCentresOnTheColumn(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	_, b, _, _ := islandEnv(t, 1440, 900)
	still := func(what string) {
		t.Helper()
		b.until(what, `!document.querySelector('[data-chat-panel]')?.getAnimations().length && `+islandStill)
		if got := b.eval(`(() => { const [i, d, m] = ` + centres + `; return Math.abs(i - d) <= 1 && Math.abs(i - m) <= 1 ? 'ok' : [i, d, m].join(' ') })()`); got != "ok" {
			t.Fatalf("%s the island's centre is the dock's and the column's: %s", what, got)
		}
	}
	slide := func(what, press, done string) {
		t.Helper()
		b.eval(slideFrames)
		b.eval(`(setTimeout(() => document.querySelector('` + press + `').click(), 50), '')`)
		b.until("the frames of the slide", `cf.length >= 90`)
		if got := b.eval(offCentre); got != "ok" {
			t.Fatalf("while the chat %s the island centres on the column as the dock: %s", what, got)
		}
		b.until("the chat "+what, done)
	}
	still("before the chat")
	slide("slides in", "[data-dock-deki]", `document.querySelector('[data-chat-panel] [data-chat-full]')`)
	still("with the chat beside")
	b.shot("island-centre-beside")
	slide("slides out", "[data-chat-close]", `!document.querySelector('[data-chat-panel]')`)
	still("after the chat")

	b.eval(`(document.querySelector('[data-dock-deki]').click(), '')`)
	b.until("the chat beside", `document.querySelector('[data-chat-panel] [data-chat-full]') && `+islandStill)
	b.eval(`(document.querySelector('[data-chat-full]').click(), '')`)
	b.until("the chat at full width", `document.querySelector('[data-chat-panel]').getBoundingClientRect().width > innerWidth - 80 && `+islandStill)
	if got := b.eval(`(() => { const i = ` + islandEl + `.getBoundingClientRect(), c = (i.left + i.right) / 2;
		const line = [...document.querySelectorAll('[data-chat-panel] *')].map((x) => [x, x.getBoundingClientRect(), getComputedStyle(x)])
		  .filter(([x, r, s]) => r.width > 100 && r.top >= i.top && (parseFloat(s.borderTopWidth) > 0 || parseFloat(s.borderBottomWidth) > 0))
		  .map(([x, r, s]) => parseFloat(s.borderTopWidth) > 0 ? r.top : r.bottom).sort((a, b) => a - b)[0];
		const hit = [...document.querySelectorAll('[data-chat-panel] :is(button, a, [role=button], input, textarea)')].filter((x) => { const o = x.getBoundingClientRect();
		  return o.width > 0 && o.left < i.right && i.left < o.right && o.top < i.bottom && i.top < o.bottom });
		return [Math.abs(c - innerWidth / 2) <= 1 ? 'centred' : 'off ' + c, line - i.bottom >= i.top ? 'room' : 'crowded ' + (line - i.bottom) + ' below, ' + i.top + ' above',
		  hit.length ? 'covers ' + hit.map((x) => x.outerHTML.slice(0, 60)).join(' | ') : 'clear'].join(' ') })()`); got != "centred room clear" {
		t.Fatalf("at full width the calm island sits centred in a band of its own over the chat: %s", got)
	}
	b.shot("island-centre-full")

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.until("a phone", `matchMedia('(max-width: 48em)').matches && `+islandStill)
	if got := b.eval(`(() => { const r = ` + islandEl + `.getBoundingClientRect(); return Math.abs((r.left + r.right) / 2 - innerWidth / 2) <= 1 ? 'ok' : r.left + ' ' + r.right })()`); got != "ok" {
		t.Fatalf("on a phone the island stays at the top centre: %s", got)
	}
}
