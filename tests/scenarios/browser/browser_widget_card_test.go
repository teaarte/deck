package browser

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// cardOf is a module whose widget is the blocks given, over records of items.
func cardOf(blocks string) string {
	return harness.Manifest(`{"collections": [{"name": "items", "description": "An item.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "n": {"type": "integer"}}, "required": ["name"]}}],
  "widget": {"name": "card", "sizes": ["1x1", "2x1", "2x2", "2x3"], "blocks": [` + blocks + `]}}`)
}

// statsOf are n stat blocks, each of the items.
func statsOf(n int) string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf(`{"type": "stat", "title": "Count %d", "source": {"collection": "items"}, "value": "len(rows) + %d"}`, i, i))
	}
	return strings.Join(out, ", ")
}

// slotsOf are the blocks of the card of a module as it lays them: each one's kind, whether it shows, and its edges
// against the card's.
const slotsOf = `((m) => { const card = document.querySelector('[data-module="' + m + '"]'), c = card.getBoundingClientRect();
  const box = card.querySelector('[data-widget-blocks]').getBoundingClientRect();
  return JSON.stringify([...card.querySelectorAll('[data-widget-blocks] > *')].map((x) => { const r = x.getBoundingClientRect();
    return { kind: x.dataset.kind, shown: !x.hidden && r.height > 0, bottom: r.bottom - c.bottom, width: r.width - box.width, below: box.bottom - r.bottom }; })) })`

type slot struct {
	Kind   string
	Shown  bool
	Bottom float64
	Width  float64
	Below  float64
}

// cards opens deck with the modules placed in cards of the sizes given, each of three items, and waits for their widgets.
func cards(t *testing.T, e *harness.Env, sizes map[string][2]int64) *playwright {
	t.Helper()
	for name := range sizes {
		e.Must("deck.record_upsert", map[string]any{"project": name, "collection": "items", "records": harness.Jsonl(
			map[string]any{"name": "a", "n": 1}, map[string]any{"name": "b", "n": 2}, map[string]any{"name": "c", "n": 3})}, nil)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1100})
	b.Open(e, "")
	b.until("the tiles", `document.querySelector('[data-cols]') && document.querySelector('[data-module]')`)
	var placed []harness.DeskCard
	x := int64(0)
	for name, s := range sizes {
		placed = append(placed, harness.DeskCard{ID: name, X: x, Y: 0, W: s[0], H: s[1]})
		x += s[0]
	}
	place(b, colsOf(b), placed...)
	b.open(b.base + "/?reload=cards")
	for name := range sizes {
		b.until(name+" laid", `document.querySelector('[data-module="`+name+`"]') && !document.querySelector('[data-module="`+name+`"] [data-widget-unread]')`)
	}
	return b
}

func slots(t *testing.T, b *playwright, module string) []slot {
	t.Helper()
	var out []slot
	if err := json.Unmarshal([]byte(b.eval(slotsOf+`('`+module+`')`)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRealBrowserACardShowsTheFieldsThatFitItsHeight: a taller card shows more of the widget's blocks in their order,
// and none it shows goes past its edge. spec: SCR-026, SCR-042
func TestRealBrowserACardShowsTheFieldsThatFitItsHeight(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("low", cardOf(statsOf(8)))
	e.Project("tall", cardOf(statsOf(8)))
	b := cards(t, e, map[string][2]int64{"low": {2, 1}, "tall": {2, 3}})
	b.until("the stats", `document.querySelectorAll('[data-module="tall"] [data-stat]').length === 8`)
	b.shot("widget-card-heights")
	shown := map[string]int{}
	for _, m := range []string{"low", "tall"} {
		for i, s := range slots(t, b, m) {
			if s.Shown && s.Bottom > 1 {
				t.Fatalf("%s: block %d goes past the card's edge by %.0f px", m, i, s.Bottom)
			}
			if s.Shown {
				if shown[m] != i {
					t.Fatalf("%s: the blocks show in their order: %+v", m, slots(t, b, m))
				}
				shown[m]++
			}
		}
	}
	if shown["low"] < 1 || shown["tall"] <= shown["low"] || shown["tall"] == 8 && shown["low"] == 8 {
		t.Fatalf("a taller card shows more blocks: %v", shown)
	}
}

// clipOf is, for the card of a module, the least room between a block's title and the left edge that cuts it, and how
// far the chart's foot goes past the edge that cuts it below.
const clipOf = `((m) => { const card = document.querySelector('[data-module="' + m + '"]');
  const edge = (el, x) => { let at = x ? -Infinity : Infinity;
    for (let p = el.parentElement; p && p !== card.parentElement; p = p.parentElement) { const s = getComputedStyle(p), r = p.getBoundingClientRect();
      if (x && s.overflowX !== 'visible') at = Math.max(at, r.left + p.clientLeft);
      if (!x && s.overflowY !== 'visible') at = Math.min(at, r.top + p.clientTop + p.clientHeight); }
    return at; };
  const left = Math.min(...[...card.querySelectorAll('[data-widget-blocks] h3')].map((h) => h.getBoundingClientRect().left - edge(h, true)));
  const svg = card.querySelector('[data-chart-block] svg');
  return [Math.round(left), Math.round(svg.getBoundingClientRect().bottom - edge(svg, false))].join(' ') })`

// TestRealBrowserAChartFillsTheRoomBelow: a chart under a stat takes the card's whole width and the room left down to
// its foot; in a low card too, its axis and the block's title stay whole. spec: SCR-026, SCR-042
func TestRealBrowserAChartFillsTheRoomBelow(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	chart := cardOf(statsOf(1) + `, {"type": "chart", "title": "Trend", "source": {"collection": "items", "sort": "n"}, "x": "n", "series": [{"label": "n", "y": "n"}]}`)
	e.Project("trend", chart)
	e.Project("low", chart)
	b := cards(t, e, map[string][2]int64{"trend": {2, 2}, "low": {2, 1}})
	b.until("the low chart", `document.querySelector('[data-module="low"] [data-chart-block] svg')`)
	b.until("the chart", `document.querySelector('[data-module="trend"] [data-chart-block] svg')`)
	b.shot("widget-card-chart")
	got := slots(t, b, "trend")
	if len(got) != 2 || !got[1].Shown || got[1].Kind != "chart" || got[1].Width < -1 || got[1].Below > 2 {
		t.Fatalf("the chart takes the whole width and the room below: %+v", got)
	}
	var h float64
	_, _ = fmt.Sscan(b.eval(`String(document.querySelector('[data-module="trend"] [data-chart-block] svg').getBoundingClientRect().height)`), &h)
	if h < 60 {
		t.Fatalf("the chart is drawn as high as the room it has: %.0f px", h)
	}
	for _, m := range []string{"trend", "low"} {
		var left, past int
		_, _ = fmt.Sscan(b.eval(clipOf+`('`+m+`')`), &left, &past)
		if left < 4 || past > 0 {
			t.Fatalf("%s: a title's first letter has room before the edge that cuts it (%d px) and the chart's axis is above the foot (%d px past)", m, left, past)
		}
	}
}

// TestRealBrowserALongValueWraps: a value longer than the card's width wraps onto more lines, whole, with no ellipsis.
// spec: SCR-026
func TestRealBrowserALongValueWraps(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	long := "down 215 KB/s, up 176 KB/s on the home network link"
	e.Project("net", cardOf(`{"type": "stat", "title": "Network", "source": {"collection": "items"}, "value": "'`+long+`'"}`))
	b := cards(t, e, map[string][2]int64{"net": {1, 2}})
	b.until("the value", `document.querySelector('[data-module="net"] [data-stat]')?.innerText.includes('KB/s')`)
	b.shot("widget-card-long")
	got := b.eval(`(() => { const el = document.querySelector('[data-module="net"] [data-stat]'), s = getComputedStyle(el);
		const line = parseFloat(s.lineHeight) || parseFloat(s.fontSize) * 1.3;
		return [el.innerText.replace(/\n/g, ' '), el.getBoundingClientRect().height > line * 1.5, el.scrollWidth > el.clientWidth + 1, s.textOverflow].join('|') })()`)
	if got != long+"|true|false|clip" {
		t.Fatalf("the long value wraps, whole and uncut: %s", got)
	}
}

// TestRealBrowserACardWithNoFieldsShowsItsCover: a module whose widget has no block shows its cover with its name and
// state, never an empty frame. spec: SCR-026
func TestRealBrowserACardWithNoFieldsShowsItsCover(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("setups", harness.Manifest(`{"title": "Setups lab", "collections": [{"name": "items", "description": "An item.", "key": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "n": {"type": "integer"}}, "required": ["name"]}}],
  "widget": {"name": "card", "sizes": ["2x1"], "blocks": []}}`))
	b := cards(t, e, map[string][2]int64{"setups": {2, 1}})
	b.shot("widget-card-cover")
	got := b.eval(`(() => { const card = document.querySelector('[data-module="setups"]');
		return [!!card.querySelector('[data-widget-view]'), card.dataset.surface, card.innerText.includes('Setups lab')].join(' ') })()`)
	if got != "false card true" {
		t.Fatalf("a card with no blocks is the module's cover with its name: %s", got)
	}
}
