package browser

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// fitsItsCard is what of the cards of the tiles goes out of its card, or wraps a number or a button: empty when
// nothing does.
const fitsItsCard = `(() => {
  const out = [];
  for (const card of document.querySelectorAll('[data-cell]')) {
    const c = card.getBoundingClientRect();
    for (const el of card.querySelectorAll('[data-widget] *, [data-widget-head] *')) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || getComputedStyle(el).visibility === 'hidden' || el.closest('[hidden]')) continue;
      if (r.left < c.left - 1 || r.right > c.right + 1 || r.top < c.top - 1 || r.bottom > c.bottom + 1) {
        out.push(card.dataset.cell + ': ' + el.tagName + ' ' + (el.innerText || '').slice(0, 30).replace(/\n/g, ' ') + ' out');
        break;
      }
    }
    for (const el of card.querySelectorAll('[data-stat], button')) {
      const r = el.getBoundingClientRect();
      if (!r.width) continue;
      const line = parseFloat(getComputedStyle(el).lineHeight) || parseFloat(getComputedStyle(el).fontSize) * 1.3;
      if (el.matches('[data-stat]') && r.height > line * 1.5) out.push(card.dataset.cell + ': number wraps ' + el.innerText.replace(/\n/g, ' '));
      if (el.scrollWidth > el.clientWidth + 1) out.push(card.dataset.cell + ': cut ' + el.innerText.replace(/\n/g, ' '));
    }
  }
  return out.join('; ');
})()`

// TestRealBrowserWidgetsFitTheirCards: on a computer and a phone, cards of every size show only what they hold: no
// line, number or button goes out of its card or wraps; Today of a low card keeps its last line whole.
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
		b.until("every card with its view", fmt.Sprintf(`document.querySelectorAll('[data-cell] [data-widget] [data-block]').length >= %d`, len(sizes)+1))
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
