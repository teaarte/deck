package browser

import (
	"fmt"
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
	b.OpenVia(at, e, "&widget=own&size=2x2")
	b.until("the dark skin under light text gets the backing", `document.querySelector('[data-widget-view][data-backed]')`)
	b.eval(`([...document.querySelectorAll('[data-widget-view] button')].find((x) => x.innerText === 'Tell').click(), '')`)
	b.until("the widget's button presses through the port", `JSON.parse(document.querySelector('[data-foreign-heard]').innerText).some((x) => x.press && x.press.command === 'web.tell')`)
}
