package browser

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// fitsItsCard is what of the cards of the tiles goes out of its card, or cuts a value or a button: empty when nothing
// does. What a widget clips inside the card is out of sight, not out of the card.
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
    for (const el of card.querySelectorAll('[data-widget-view] *, [data-widget-of] ~ *')) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || getComputedStyle(el).visibility === 'hidden' || el.closest('[hidden]')) continue;
      const v = seen(el, card);
      if (v && (v.left < c.left - 1 || v.right > c.right + 1 || v.top < c.top - 1 || v.bottom > c.bottom + 1)) {
        out.push(card.dataset.cell + ': ' + el.tagName + ' ' + (el.innerText || '').slice(0, 30).replace(/\n/g, ' ') + ' out');
        break;
      }
    }
    for (const el of card.querySelectorAll('[data-stat], button')) {
      const r = el.getBoundingClientRect();
      if (!r.width) continue;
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
// widget's blocks fill its card at 1x1, 2x1 and 2x2 from one read, its skin worn at each. spec: SCR-026, SCR-035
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
		"text": fmt.Sprintf(`{"theme": %q, "revision": %d, "look": {"glow": 0.4}}`, th.Name, th.Revision)}, nil)
	b := Open(t)
	for _, phone := range []bool{false, true} {
		width, height, look := 1400, 1100, "computer"
		if phone {
			width, height, look = 390, 844, "phone"
		}
		b.call("browser_resize", map[string]any{"width": width, "height": height})
		b.Open(e, "")
		b.until("the cards", `document.querySelector('[data-cell] [data-widget-view]') && document.querySelector('[data-cols]')`)
		cols := colsOf(b)
		var cards []harness.DeskCard
		x, y, row := int64(0), int64(0), int64(0)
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
		b.until("every card with its widget", fmt.Sprintf(`document.querySelectorAll('[data-cell] [data-widget-view] [data-stat]').length >= %d`, len(sizes)))
		time.Sleep(time.Second)
		b.shot("widgets-" + look)
		if got := b.eval(fitsItsCard); got != "" {
			t.Errorf("on a %s, cards hold what they show: %s", look, got)
		}
	}

	// One widget in a card of 1x1, then 2x1, then 2x2: the blocks that fit each fill it, from the one read it had.
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1100})
	b.open(b.base + "/?reload=roles")
	b.until("the cards", `document.querySelector('[data-cell="lab0"] [data-widget-view] [data-stat]') && document.querySelector('[data-cols]')`)
	cols := colsOf(b)
	place(b, cols, harness.DeskCard{ID: "lab0", X: 0, Y: 0, W: 1, H: 1})
	b.open(b.base + "/?reload=one")
	b.until("the widget at 1x1", `document.querySelector('[data-cell="lab0"] [data-widget-view][data-size="1x1"][data-skin="own"] [data-stat]')`)
	b.eval(widgetReads)
	b.arrange()
	b.until("the placing", `document.querySelector('[data-card-menu="lab0"]')`)
	laid := `(() => { const w = document.querySelector('[data-cell="lab0"] [data-widget-view]');
		return [w.dataset.size, w.dataset.skin, [...w.querySelectorAll('[data-widget-blocks] > :not([hidden])')].length].join(' ') })()`
	shown := func() (size, skin string, n int) {
		_, _ = fmt.Sscan(b.eval(laid), &size, &skin, &n)
		return size, skin, n
	}
	size, skin, n := shown()
	if size != "1x1" || skin != "own" || n < 1 {
		t.Fatalf("the widget at 1x1 shows its first block: %s %s %d", size, skin, n)
	}
	b.eval(`(document.querySelector('[data-cell="lab0"] [data-widget-view]').dataset.mark = 'one', '')`)
	for _, step := range []struct{ size, want string }{{"2x1", "2x1"}, {"2x2", "2x2"}} {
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
			t.Fatalf("the widget at %s is laid from the read it had, in the widget drawn before: reads %s, then %s", step.size, before, got)
		}
		was := n
		if size, skin, n = shown(); size != step.want || skin != "own" || n < was || step.size == "2x2" && n <= 1 {
			t.Fatalf("the blocks that fit %s fill the card: %s %s %d after %d", step.size, size, skin, n, was)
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

// widgetShown is what the fixture widget shows the owner, the same in every skin: the text of its blocks but a chart's
// axes, which follow the card's width, and its buttons.
const widgetShown = `(() => { const w = document.querySelector('[data-widget-view]');
  const text = [...w.querySelectorAll('[data-widget-blocks] > *')].map((x) => x.dataset.kind === 'chart' ? 'chart' : x.innerText);
  return JSON.stringify({ text, buttons: [...w.querySelectorAll('button')].map((x) => x.innerText) }) })()`

// widgetWorn holds once the widget of the page wears its material.
var widgetWorn = `(` + materialOf("[data-widget-view]") + `?.kind === 'widget')`

// TestRealBrowserAWidgetWithoutItsSkinShowsTheSameDataAndButtons: a fixture widget on the foreign page shows the same
// text and buttons in its skin, none and a broken one, on the theme's material; its button presses through the port.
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
		b.until("the widget of the "+skin+" skin in its look", `document.querySelector('[data-widget-view]') && `+widgetWorn)
		want := map[string]string{"own": "own", "none": "plain", "broken": "plain"}[skin]
		if got := b.eval(`document.querySelector('[data-widget-view]').dataset.skin`); got != want {
			t.Fatalf("the %s skin is worn as %q, want %q", skin, got, want)
		}
		shown[skin] = b.eval(widgetShown)
		fill[skin] = b.eval(`getComputedStyle(document.querySelector('[data-widget-view]')).getPropertyValue('--surface-fill')`)
		if n := b.eval(`document.querySelectorAll('canvas').length + ''`); n != "0" {
			t.Fatalf("the page of the %s skin draws on %s canvases", skin, n)
		}
		b.shot("widget-skin-" + skin)
	}
	for _, want := range []string{"42", "alpha", "beta", "Tell"} {
		if !strings.Contains(shown["own"], want) {
			t.Fatalf("the skinned widget does not show %q: %s", want, shown["own"])
		}
	}
	if shown["none"] != shown["own"] || shown["broken"] != shown["own"] {
		t.Fatalf("a widget shows other text or buttons without its skin:\nown    %s\nnone   %s\nbroken %s", shown["own"], shown["none"], shown["broken"])
	}
	if fill["own"] != fill["none"] || fill["broken"] != fill["none"] {
		t.Fatalf("a skin changes the theme's material: own %q, none %q, broken %q", fill["own"], fill["none"], fill["broken"])
	}
	// A picture of the skin is laid over the surface at the size it was made for, and the text over it is backed.
	b.OpenVia(at, e, "&widget=layered&size=2x2")
	b.until("the skin's picture laid over the fill at 2x2", `document.querySelector('[data-widget-view][data-backed][data-layer^="data:image/png"]') &&
		getComputedStyle(document.querySelector('[data-widget-view]')).backgroundImage.includes('url("data:image/png')`)
	b.shot("widget-skin-layered")
	b.OpenVia(at, e, "&widget=layered&size=1x1")
	b.until("no picture at 1x1, which it was not made for", `document.querySelector('[data-widget-view][data-size="1x1"]:not([data-layer])') && `+widgetWorn+` &&
		!getComputedStyle(document.querySelector('[data-widget-view]')).backgroundImage.includes('url(')`)
	b.OpenVia(at, e, "&widget=own&size=2x2")
	b.until("the skin's glow inside the card", `document.querySelector('[data-widget-view][data-skin="own"]:not([data-backed])') &&
		getComputedStyle(document.querySelector('[data-widget-view]')).backgroundImage.includes('radial-gradient')`)
	b.eval(`([...document.querySelectorAll('[data-widget-view] button')].find((x) => x.innerText === 'Tell').click(), '')`)
	b.until("the widget's button presses through the port", `JSON.parse(document.querySelector('[data-foreign-heard]').innerText).some((x) => x.press && x.press.command === 'web.tell')`)
}

// TestRealBrowserACardKeepsItsWidgetWhileTheLanguageChanges: a module's card shows the widget it showed until its read in
// the new language answers, never a blank card. spec: SCR-035
func TestRealBrowserACardKeepsItsWidgetWhileTheLanguageChanges(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("shelf", harness.WidgetsManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "shelf", "collection": "items", "records": harness.Jsonl(map[string]any{"name": "first", "n": 1})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/")
	card := `document.querySelector('[data-widget-of="shelf"]')`
	b.until("the card shows its widget", card+` && !`+card+`.querySelector('[data-widget-unread]') && `+card+`.innerText.includes('first')`)
	// The card's reads are held back, so what it shows between the change and the new read stays in view.
	b.eval(`(() => { window.held = []; const f = window.unheld = window.fetch;
  window.fetch = (u, o) => String(u).endsWith('/deck.widget_get') && JSON.parse(o?.body ?? '{}').project === 'shelf'
    ? new Promise((r) => window.held.push(() => r(f(u, o)))) : f(u, o); return '' })()`)
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	b.until("the page in Russian, the card's read in it asked", `document.documentElement.lang === 'ru' && window.held.length > 0`)
	if got := b.eval(card + `.innerText.includes('first') || !!` + card + `.querySelector('[data-widget-unread]')`); got != "true" {
		t.Fatalf("the card keeps what it showed, or its unread line, while its new read goes: %q", b.eval(card+`.innerText`))
	}
	b.eval(`(window.fetch = window.unheld, window.held.forEach((go) => go()), '')`)
	b.until("the card read in Russian", card+`.innerText.includes('first') && !`+card+`.querySelector('[data-widget-unread]')`)
}
