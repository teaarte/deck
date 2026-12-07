package browser

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// fitsItsCard is what of the cards of the tiles goes out of its card, or wraps a number or cuts a button: empty when
// nothing does. What a widget clips inside the card is out of sight, not out of the card.
const fitsItsCard = `(() => {
  const out = [];
  const seen = (el, card) => {
    let r = el.getBoundingClientRect(), l = r.left, t = r.top, ri = r.right, b = r.bottom;
    for (let p = el.parentElement; p && p !== card; p = p.parentElement) {
      if (getComputedStyle(p).overflow === 'visible') continue;
      const q = p.getBoundingClientRect();
      l = Math.max(l, q.left); t = Math.max(t, q.top); ri = Math.min(ri, q.right); b = Math.min(b, q.bottom);
    }
    return ri > l && b > t ? { left: l, top: t, right: ri, bottom: b } : null;
  };
  for (const card of document.querySelectorAll('[data-cell]')) {
    const c = card.getBoundingClientRect();
    for (const el of card.querySelectorAll('[data-widget] *, [data-widget-view] *, [data-widget-of] ~ *')) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || getComputedStyle(el).visibility === 'hidden' || el.closest('[hidden]')) continue;
      const v = seen(el, card);
      if (v && (v.left < c.left - 1 || v.right > c.right + 1 || v.top < c.top - 1 || v.bottom > c.bottom + 1)) {
        out.push(card.dataset.cell + ': ' + el.tagName + ' ' + (el.innerText || '').slice(0, 30).replace(/\n/g, ' ') + ' out');
        break;
      }
    }
    for (const el of card.querySelectorAll('[data-stat], [data-role="lead"] > :first-child, button')) {
      const r = el.getBoundingClientRect();
      if (!r.width) continue;
      const line = parseFloat(getComputedStyle(el).lineHeight) || parseFloat(getComputedStyle(el).fontSize) * 1.3;
      if (!el.matches('button') && r.height > line * 1.5) out.push(card.dataset.cell + ': number wraps ' + el.innerText.replace(/\n/g, ' '));
      if (el.scrollWidth > el.clientWidth + 1) out.push(card.dataset.cell + ': cut ' + el.innerText.replace(/\n/g, ' '));
    }
  }
  return out.join('; ');
})()`

// widgetReads counts the reads of the widget of a module the page makes from now on, in window.widgetReads.
const widgetReads = `(() => { window.widgetReads = 0; if (!window.countsReads) { window.countsReads = true; const f = window.fetch;
  window.fetch = (u, o) => { if (String(u).endsWith('/deck.widget_get') && JSON.parse(o?.body ?? '{}').project === 'lab0') window.widgetReads++; return f(u, o); } } return '' })()`

// quiet is "true" once the page has read no widget of lab0 for a second.
const quiet = `new Promise((done) => { let was = window.widgetReads, since = performance.now();
  const look = () => { if (window.widgetReads !== was) { was = window.widgetReads; since = performance.now(); }
    if (performance.now() - since > 1000) done('true'); else setTimeout(look, 100); }; look(); })`

// TestRealBrowserWidgetsFitTheirCards: cards of every size hold what they show on a computer and a phone, and one
// socket's roles fill its card at 1x1, 2x1 and 2x2 from one read, its skin worn at each. spec: SCR-026, SCR-035
func TestRealBrowserWidgetsFitTheirCards(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	sizes := [][2]int{{1, 1}, {2, 1}, {2, 2}, {3, 2}, {1, 2}, {3, 3}}
	at := time.Now().Add(-39 * time.Second).UTC().Format(time.RFC3339)
	var recs []map[string]any
	for i := range 12 {
		recs = append(recs, map[string]any{"name": fmt.Sprintf("A rather long name of item number %d that goes on", i), "n": i, "at": at})
	}
	for i := range sizes {
		name := fmt.Sprintf("lab%d", i)
		e.Project(name, harness.WidgetsOfWork)
		e.Must("deck.record_upsert", map[string]any{"project": name, "collection": "items", "records": harness.Jsonl(recs...)}, nil)
	}
	var th struct {
		Name     string
		Revision int64
	}
	e.Must("deck.theme_get", nil, &th)
	e.Must("deck.document_save", map[string]any{"project": "lab0", "name": "skins/card.json", "kind": "doc", "reason": "by hand",
		"text": fmt.Sprintf(`{"theme": %q, "revision": %d, "look": {"fill": "rgba(40, 90, 200, 0.3)", "glow": 0.4}}`, th.Name, th.Revision)}, nil)
	b := Open(t)
	for _, phone := range []bool{false, true} {
		width, height, look := 1400, 1100, "computer"
		if phone {
			width, height, look = 390, 844, "phone"
		}
		b.call("browser_resize", map[string]any{"width": width, "height": height})
		b.Open(e, "")
		b.until("the cards", `document.querySelector('[data-cell="today"] [data-widget]') && document.querySelector('[data-cols]')`)
		cols := colsOf(b)
		today := int64(2)
		if phone {
			today = 1
		}
		cards := []harness.DeskCard{{ID: "today", X: 0, Y: 0, W: int64(min(2, cols)), H: today}}
		x, y, row := int64(min(2, cols)), int64(0), today
		for i, s := range sizes {
			w, h := int64(min(s[0], cols)), int64(s[1])
			if x+w > int64(cols) {
				x, y, row = 0, y+row, 0
			}
			cards = append(cards, harness.DeskCard{ID: fmt.Sprintf("lab%d", i), X: x, Y: y, W: w, H: h})
			x += w
			row = max(row, h)
		}
		place(b, cols, cards...)
		b.open(b.base + "/?reload=" + look)
		b.until("every card with its widget", fmt.Sprintf(`document.querySelectorAll('[data-cell] [data-widget-view] [data-role="lead"]').length >= %d &&
			document.querySelector('[data-cell="today"] [data-widget] [data-block]')`, len(sizes)))
		time.Sleep(time.Second)
		b.shot("widgets-" + look)
		if got := b.eval(fitsItsCard); got != "" {
			t.Errorf("on a %s, cards hold what they show: %s", look, got)
		}
		if got := b.eval(`(() => { const d = document.querySelector('[data-card-deki] img')?.getBoundingClientRect(); if (!d) return 'no Deki';
			return [...document.querySelectorAll('[data-cell="today"] [data-item]')].filter((l) => { const r = l.getBoundingClientRect();
				return r.right > d.left && r.left < d.right && r.bottom > d.top && r.top < d.bottom }).map((l) => l.innerText).join('; ') })()`); got != "" {
			t.Errorf("on a %s, Deki stands clear of Today's lines: %s", look, got)
		}
		if text := b.eval(`document.querySelector('[data-cell="today"]').innerText`); !strings.Contains(text, "Сегодня") {
			t.Errorf("Today in Russian on a %s: %q", look, text)
		}
	}

	// One socket in a card of 1x1, then 2x1, then 2x2: the roles of each size fill it, from the one read it had.
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1100})
	b.open(b.base + "/?reload=roles")
	b.until("the cards", `document.querySelector('[data-cell="lab0"] [data-widget-view] [data-role="lead"]') && document.querySelector('[data-cols]')`)
	cols := colsOf(b)
	place(b, cols, harness.DeskCard{ID: "lab0", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "today", X: 0, Y: 3, W: 2, H: 2})
	b.open(b.base + "/?reload=one")
	b.until("the socket at 1x1", `document.querySelector('[data-cell="lab0"] [data-widget-view][data-size="1x1"][data-skin="own"] [data-role="lead"]')`)
	b.eval(widgetReads)
	b.eval(`(document.querySelector('[data-placing-toggle]').click(), '')`)
	b.until("the placing", `document.querySelector('[data-card-menu="lab0"]')`)
	laid := `(() => { const w = document.querySelector('[data-cell="lab0"] [data-widget-view]');
		return [w.dataset.size, w.dataset.skin, [...w.querySelectorAll('[data-role="lead"]')].map((x) => x.dataset.out).join(','),
			[...w.querySelectorAll('[data-role="line"]')].map((x) => x.dataset.out).join(','), w.querySelectorAll('[data-actions] button').length].join(' ') })()`
	if got := b.eval(laid); got != "1x1 own price  0" {
		t.Fatalf("the socket at 1x1 shows its lead alone: %s", got)
	}
	b.eval(`(document.querySelector('[data-cell="lab0"] [data-widget-view]').dataset.mark = 'one', '')`)
	for _, step := range []struct{ size, want string }{{"2x1", "2x1 own price needs_you 1"}, {"2x2", "2x2 own price needs_you,new 1"}} {
		if got := b.eval(quiet); got != "true" {
			t.Fatalf("the page settles: %s", got)
		}
		before := b.eval(`String(window.widgetReads)`)
		// The menu stays open after a size is pressed; it is opened only when shut.
		b.eval(`(document.querySelector('[data-card-menu-list="lab0"]') || document.querySelector('[data-card-menu="lab0"]').click(), '')`)
		b.until("the card's menu", `document.querySelector('[data-card-menu-list="lab0"] [data-size="`+step.size+`"]')`)
		// The size is laid in the frames that follow the press, before any read could answer.
		got := b.eval(`new Promise((done) => { document.querySelector('[data-card-menu-list="lab0"] [data-size="` + step.size + `"]').click();
			const look = () => { const w = document.querySelector('[data-cell="lab0"] [data-widget-view]');
				if (w?.dataset.size === '` + step.size + `') done(String(window.widgetReads) + ' ' + (w.dataset.mark ?? 'new')); else requestAnimationFrame(look); }; look(); })`)
		if got != before+" one" {
			t.Fatalf("the socket at %s is laid from the read it had, in the widget drawn before: reads %s, then %s", step.size, before, got)
		}
		if got := b.eval(laid); got != step.want {
			t.Fatalf("the roles of %s fill the card: %s, want %s", step.size, got, step.want)
		}
		if got := b.eval(fitsItsCard); got != "" {
			t.Errorf("at %s, the card holds what it shows: %s", step.size, got)
		}
	}
	// A screenshot under SwiftShader waits out the jiggle of the placing, so it is taken once the placing closes.
	b.eval(`(document.querySelector('[data-placing-done]').click(), '')`)
	b.until("the placing closed", `!document.querySelector('[data-apps][data-placing]')`)
	b.shot("widget-roles")
}

// widgetShown is what the fixture widget shows the owner, the same in every skin: its text and its buttons.
const widgetShown = `(() => { const w = document.querySelector('[data-widget-view]');
  return JSON.stringify({ text: w.innerText, buttons: [...w.querySelectorAll('button')].map((x) => x.innerText), fields: [...w.querySelectorAll('[data-field]')].map((x) => x.dataset.field) }) })()`

// widgetDrawn is "ok" once the engine drew a widget's surface at the widget's rect.
const widgetDrawn = `(() => { const c = ` + engineCanvas + `, r = document.querySelector('[data-widget-view]').getBoundingClientRect();
  return !!c && (c.drawn ?? []).some((d) => d.kind === 'widget' && Math.abs(d.x - r.left) < 1.5 && Math.abs(d.y - r.top) < 1.5 && Math.abs(d.w - r.width) < 1.5) })()`

// TestRealBrowserAWidgetWithoutItsSkinShowsTheSameDataAndButtons: a fixture widget on the foreign page shows the same
// text and buttons in its skin, none and a broken one, over the engine's surface; its button presses through the port.
func TestRealBrowserAWidgetWithoutItsSkinShowsTheSameDataAndButtons(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.RoutedManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha"})}, nil)
	at := foreignPage(t, e)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 900, "height": 700})
	shown := map[string]string{}
	fill := map[string]string{}
	for _, skin := range []string{"own", "none", "broken"} {
		b.OpenVia(at, e, "&widget="+skin+"&size=2x2")
		b.until("the widget of the "+skin+" skin drawn by the engine", `document.querySelector('[data-widget-view]') && `+widgetDrawn)
		want := map[string]string{"own": "own", "none": "plain", "broken": "plain"}[skin]
		if got := b.eval(`document.querySelector('[data-widget-view]').dataset.skin`); got != want {
			t.Fatalf("the %s skin is worn as %q, want %q", skin, got, want)
		}
		shown[skin] = b.eval(widgetShown)
		fill[skin] = b.eval(`getComputedStyle(document.querySelector('[data-widget-view]')).getPropertyValue('--engine-fill')`)
		if n := b.eval(`document.querySelectorAll('canvas').length + ''`); n != "1" {
			t.Fatalf("the page of the %s skin has %s canvases, want the engine's one", skin, n)
		}
		b.shot("widget-skin-" + skin)
	}
	for _, want := range []string{"42", "alpha", "beta", "Tell", "note"} {
		if !strings.Contains(shown["own"], want) {
			t.Fatalf("the skinned widget does not show %q: %s", want, shown["own"])
		}
	}
	if shown["none"] != shown["own"] || shown["broken"] != shown["own"] {
		t.Fatalf("a widget shows other text or buttons without its skin:\nown    %s\nnone   %s\nbroken %s", shown["own"], shown["none"], shown["broken"])
	}
	if fill["none"] == fill["own"] || fill["broken"] != fill["none"] {
		t.Fatalf("the plain skin is not the material worn without a skin: own %q, none %q, broken %q", fill["own"], fill["none"], fill["broken"])
	}
	// A picture of the skin is laid over the surface at the size it was made for, and the text over it is backed.
	b.OpenVia(at, e, "&widget=layered&size=2x2")
	b.until("the engine draws the skin's picture at 2x2", `document.querySelector('[data-widget-view][data-backed][data-layer^="data:image/png"]') &&
		(`+engineCanvas+`?.drawn ?? []).some((d) => d.kind === 'widget' && d.layer.startsWith('data:image/png'))`)
	b.shot("widget-skin-layered")
	b.OpenVia(at, e, "&widget=layered&size=1x1")
	b.until("no picture at 1x1, which it was not made for", `document.querySelector('[data-widget-view][data-size="1x1"]:not([data-layer])') && `+widgetDrawn+` &&
		!(`+engineCanvas+`?.drawn ?? []).some((d) => d.layer)`)
	b.OpenVia(at, e, "&widget=own&size=2x2")
	b.until("the dark skin under light text gets the backing", `document.querySelector('[data-widget-view][data-backed]')`)
	b.eval(`([...document.querySelectorAll('[data-widget-view] button')].find((x) => x.innerText === 'Tell').click(), '')`)
	b.until("the widget's button presses through the port", `JSON.parse(document.querySelector('[data-foreign-heard]').innerText).some((x) => x.press && x.press.command === 'web.tell')`)
}

// frameTimes measures the page for ms after a second of warm-up: rAF frame times, the engine's own frames, long tasks.
const frameTimes = `(ms) => new Promise((done) => { const c = ` + engineCanvas + `, longs = [], d = [];
  const po = new PerformanceObserver((l) => l.getEntries().forEach((x) => longs.push(x.duration))); po.observe({ type: 'longtask' });
  setTimeout(() => { const f0 = +(c?.dataset.frames ?? 0); let last = 0, start = 0;
    const tick = (now) => { if (start) d.push(now - last); else start = now; last = now;
      if (now - start < ms) return requestAnimationFrame(tick);
      po.disconnect(); const s = [...d].sort((a, b) => a - b), at = (q) => s[Math.min(s.length - 1, Math.floor(q * s.length))] ?? 0;
      done(JSON.stringify({ frames: d.length, median: at(0.5), p95: at(0.95), fps: d.length / ((now - start) / 1000),
        engine: (+(c?.dataset.frames ?? 0) - f0) / ((now - start) / 1000), ticking: c?.dataset.ticking ?? '',
        longs: longs.length, longest: Math.max(0, ...longs) })) };
    requestAnimationFrame(tick) }, 1000) })`

// mounted changes the hash and times the screen's mount until cond holds, with the long tasks meanwhile.
const mounted = `(hash, ok) => new Promise((done) => { const longs = [];
  const po = new PerformanceObserver((l) => l.getEntries().forEach((x) => longs.push(Math.round(x.duration)))); po.observe({ type: 'longtask' });
  const t0 = performance.now(); location.hash = hash;
  const look = () => { if (!ok()) return requestAnimationFrame(look); const t = performance.now() - t0;
    setTimeout(() => { po.disconnect(); done(JSON.stringify({ ms: Math.round(t), longs })) }, 1500) }; look() })`

// gpuPath is the renderer of WebGL the browser names: SwiftShader on a host without a GPU.
const gpuPath = `(() => { const g = document.createElement('canvas').getContext('webgl2'), x = g?.getExtension('WEBGL_debug_renderer_info');
  const s = x ? g.getParameter(x.UNMASKED_RENDERER_WEBGL) : 'unknown'; g?.getExtension('WEBGL_lose_context')?.loseContext(); return s })()`

// TestRealBrowserThirtyLivingCards logs frames of 30 cards of the pilot's widget in its skin, then 20 living and 10
// still, and the mount of two screens; it bounds no number. spec: SCR-035, SCR-026
func TestRealBrowserThirtyLivingCards(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	e := harness.New(t, harness.WithAgent(harness.Ok))
	const n = 30
	var th struct {
		Name     string
		Revision int64
	}
	e.Must("deck.theme_get", nil, &th)
	for i := range n {
		name := fmt.Sprintf("fm%d", i)
		e.Must("deck.project_import", map[string]any{"starter": "free-models", "name": name}, nil)
		e.Must("deck.project_enable", map[string]any{"project": name, "revision": e.ManifestRevision(name)}, nil)
		put := func(collection string, recs ...map[string]any) {
			e.Must("deck.record_upsert", map[string]any{"project": name, "collection": collection, "records": harness.Jsonl(recs...)}, nil)
		}
		put("models", map[string]any{"source": "openrouter", "model_id": "a", "name": "A", "status": "rated", "score": 8 + i%2})
		put("alerts", map[string]any{"model": "openrouter/a", "active": true, "day": "2026-12-05"})
		put("digests", map[string]any{"day": "2026-12-05", "text": "x", "rated": 3}, map[string]any{"day": "2026-12-04", "text": "x", "rated": 5})
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1920, "height": 1200})
	b.Open(e, "")
	b.until("the tiles", `document.querySelector('[data-cols]') && document.querySelector('canvas[data-engine]')`)
	cols := colsOf(b)
	// fm0 is 2x1, where the widget has its button; the others 1x1.
	var cards []harness.DeskCard
	x, y := int64(0), int64(0)
	for i := range n {
		w := int64(1)
		if i == 0 {
			w = 2
		}
		if x+w > int64(cols) {
			x, y = 0, y+1
		}
		cards = append(cards, harness.DeskCard{ID: fmt.Sprintf("fm%d", i), X: x, Y: y, W: w, H: 1})
		x += w
	}
	cards = append(cards, harness.DeskCard{ID: "today", X: 0, Y: y + 1, W: int64(min(2, cols)), H: 2})
	place(b, cols, cards...)
	all := fmt.Sprintf(`document.querySelectorAll('[data-cell^="fm"] [data-widget-view][data-skin="own"] [data-role="lead"]').length >= %d`, n)
	b.open(b.base + "/?reload=thirty")
	b.until("30 cards with the pilot's widget in its skin", all)
	t.Logf("pilot: GPU path %q, engine %s, %d columns, %s of %d widgets in view", b.eval(gpuPath), b.eval(engineCanvas+`.dataset.engine`), cols,
		b.eval(`String([...document.querySelectorAll('[data-cell^="fm"] [data-widget-view]')].filter((w) => w.getBoundingClientRect().bottom <= innerHeight).length)`), n)
	measure := func(what string) {
		t.Helper()
		t.Logf("pilot: %s over 10 s: %s", what, b.eval(`(`+frameTimes+`)(10000)`))
	}
	measure("30 living cards")

	// The resize of the window lays the cards anew: the engine draws each at its new rect from the skin it had.
	skins := func() string {
		return b.eval(`String([...document.querySelectorAll('[data-cell^="fm"] [data-widget-view]')].map((w) => w.dataset.skin).join())`)
	}
	before := skins()
	b.eval(widgetReads)
	b.call("browser_resize", map[string]any{"width": 1500, "height": 1100})
	b.until("every widget in view drawn at its new rect", `(() => { const c = `+engineCanvas+`; if (!c?.drawn || innerWidth !== 1500) return false;
		return [...document.querySelectorAll('[data-cell^="fm"] [data-widget-view]')].filter((w) => w.getBoundingClientRect().bottom <= innerHeight).every((w) => {
			const r = w.getBoundingClientRect(); return c.drawn.some((d) => d.kind === 'widget' && Math.abs(d.x - r.left) < 1.5 && Math.abs(d.y - r.top) < 1.5 && Math.abs(d.w - r.width) < 1.5) }) })()`)
	if got := b.eval(quiet); got != "true" {
		t.Fatalf("the page settles after the resize: %s", got)
	}
	if after, reads := skins(), b.eval(`String(window.widgetReads)`); after != before || reads != "0" {
		t.Errorf("a resize redraws the cards from the skins they had: %s, then %s, %s reads", before, after, reads)
	}
	t.Log("pilot: a resize redrew every card in view from the skin it had, with no read of a widget")
	b.call("browser_resize", map[string]any{"width": 1920, "height": 1200})

	// 20 living and the other 10 still, then all still: a skin without float and particles moves nothing.
	still := func(from, to int) {
		t.Helper()
		for i := from; i < to; i++ {
			e.Must("deck.document_save", map[string]any{"project": fmt.Sprintf("fm%d", i), "name": "skins/models.json", "kind": "doc", "reason": "by hand",
				"text": fmt.Sprintf(`{"theme": %q, "revision": %d, "look": {"fill": "rgba(46, 160, 110, 0.22)", "border": "rgba(46, 160, 110, 0.55)", "glow": 0.35, "blur": 0.5, "reflection": 0.2}}`, th.Name, th.Revision)}, nil)
		}
		b.open(b.base + fmt.Sprintf("/?reload=still%d", from))
		b.until("30 cards again", all)
	}
	still(20, n)
	measure("20 living and 10 still cards")
	still(0, 20)
	measure("30 still cards")

	// The plain skin: a card whose skin is of another theme shows the same data and buttons.
	shownOf := `(() => { const w = document.querySelector('[data-cell="fm0"] [data-widget-view]');
		return JSON.stringify({ skin: w.dataset.skin, text: w.innerText, buttons: [...w.querySelectorAll('button')].map((x) => x.innerText) }) })()`
	own := b.eval(shownOf)
	e.Must("deck.document_save", map[string]any{"project": "fm0", "name": "skins/models.json", "kind": "doc", "reason": "by hand",
		"text": `{"theme": "elsewhere", "revision": 0, "look": {"glow": 0.35}}`}, nil)
	b.until("fm0 in the plain skin", `document.querySelector('[data-cell="fm0"] [data-widget-view][data-skin="plain"]')`)
	plain := b.eval(shownOf)
	t.Logf("pilot: own skin %s; plain skin %s", own, plain)
	var o, p struct {
		Skin, Text string
		Buttons    []string
	}
	_ = json.Unmarshal([]byte(own), &o)
	_ = json.Unmarshal([]byte(plain), &p)
	if o.Skin != "own" || o.Text != p.Text || !slices.Equal(o.Buttons, p.Buttons) || len(o.Buttons) == 0 {
		t.Errorf("the plain skin shows the same data and buttons as the own one")
	}

	// The mount of a screen: a module's screen from the tiles, and the tiles of 30 cards from it.
	t.Logf("pilot: mount of the module's screen: %s", b.eval(`(`+mounted+`)('#/p/fm1/models', () => [...document.querySelectorAll('[data-block]')].some((x) => !x.closest('[data-cell]')))`))
	t.Logf("pilot: mount of the tiles with 30 cards: %s", b.eval(`(`+mounted+`)('#/', () => document.querySelectorAll('[data-cell^="fm"] [data-widget-view] [data-role="lead"]').length >= `+strconv.Itoa(n)+`)`))
	if _, failed := b.try("browser_take_screenshot", map[string]any{"filename": "web-pilot-thirty.png"}); failed {
		t.Log("pilot: no screenshot of 30 cards in the tool's time")
	}
}
