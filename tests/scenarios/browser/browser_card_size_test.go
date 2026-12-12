package browser

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"testing"

	"deck2/tests/harness"
)

// gridOf is the desktop as it stands: its columns, a card of one cell, the gap between two cards of a row, the room
// the grid stands in and the margins it leaves on either side.
const gridOf = `(() => { const grid = document.querySelector('[data-apps] [data-cols]'), room = grid.parentElement.getBoundingClientRect();
	const box = (id) => document.querySelector('[data-cell="' + id + '"]').getBoundingClientRect(), a = box('alpha'), b = box('beta'), g = grid.getBoundingClientRect();
	return JSON.stringify({ cols: Number(grid.dataset.cols), w: a.width, h: a.height, gap: b.left - a.right, room: room.width,
		left: g.left - room.left, right: room.right - g.right, edge: b.right - room.right }) })()`

// TestRealBrowserACardKeepsItsSizeAcrossWidths: a card of one cell is 208×184 at every width, grown by the large font,
// centred columns as many as fit, two on a phone; the chat lays the cards out once. spec: SCR-026, DSCR-022, WEB-002
func TestRealBrowserACardKeepsItsSizeAcrossWidths(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.Project(name, harness.PlainManifest)
	}
	b := Open(t)
	type grid struct {
		Cols                               int
		W, H, Gap, Room, Left, Right, Edge float64
	}
	read := func(at string) (g grid) {
		t.Helper()
		b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.mouse.move(1, 1); }`})
		if err := json.Unmarshal([]byte(b.eval(gridOf)), &g); err != nil {
			t.Fatalf("%s: the grid: %v", at, err)
		}
		return g
	}
	for _, width := range []int{800, 1280, 1920, 2560} {
		at := fmt.Sprintf("%d px", width)
		b.call("browser_resize", map[string]any{"width": width, "height": 1000})
		b.Open(e, "#/")
		b.until(at+": the cards", `document.querySelector('[data-cols]') && document.querySelector('[data-cell="gamma"]')`)
		b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
		b.until(at+": the chat closed and the cards in one row", `!document.querySelector('[data-chat-panel]') &&
			document.querySelector('[data-cell="alpha"]').getBoundingClientRect().top === document.querySelector('[data-cell="beta"]').getBoundingClientRect().top`)
		g := read(at)
		t.Logf("%s: %+v", at, g)
		if math.Abs(g.W-208) > 1 || math.Abs(g.H-184) > 1 {
			t.Errorf("%s: a card of one cell is %.1f×%.1f, not 208×184", at, g.W, g.H)
		}
		if fit := int(math.Floor((g.Room + g.Gap) / (g.W + g.Gap))); g.Cols != fit {
			t.Errorf("%s: %d columns in a room of %.1f px, where %d fit", at, g.Cols, g.Room, fit)
		}
		if math.Abs(g.Left-g.Right) > 1 || g.Left < -0.5 {
			t.Errorf("%s: the grid's margins are %.1f and %.1f", at, g.Left, g.Right)
		}
	}

	// The Look's large font grows the cell by the scale it gives every size.
	b.call("browser_resize", map[string]any{"width": 1280, "height": 1000})
	b.Open(e, "#/")
	b.keepLook(e, "font", "large")
	b.until("the large font: the cards", `document.querySelector('[data-cell="gamma"]')`)
	scale, _ := strconv.ParseFloat(b.eval(`getComputedStyle(document.documentElement).getPropertyValue('--mantine-scale').trim()`), 64)
	large := `Math.abs(document.querySelector('[data-cell="alpha"]').getBoundingClientRect().width - ` + fmt.Sprint(208*scale) + `) <= 1`
	if scale <= 1 {
		t.Fatalf("the large font scales the sizes up: %v", scale)
	}
	b.until("the large font: a cell grown with it", large)
	if g := read("the large font"); math.Abs(g.W-208*scale) > 1 || math.Abs(g.H-184*scale) > 1 {
		t.Errorf("the large font: a card of one cell is %.1f×%.1f, not %.1f×%.1f", g.W, g.H, 208*scale, 184*scale)
	}
	b.keepLook(e, "font", "default")

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.Open(e, "#/")
	b.until("the phone: the cards", `document.querySelector('[data-dock][data-phone]') && document.querySelector('[data-cell="gamma"]')`)
	phone := read("the phone")
	t.Logf("the phone: %+v", phone)
	if phone.Cols != 2 || phone.Left > 0.5 || math.Abs(phone.Edge) > 1 {
		t.Errorf("a phone has two columns across its width: %+v", phone)
	}

	b.call("browser_resize", map[string]any{"width": 1920, "height": 1000})
	b.Open(e, "#/")
	b.until("the cards and Deki in the dock", `document.querySelector('[data-dock-deki]') && document.querySelector('[data-cell="gamma"]')`)
	b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
	b.until("the chat closed", `!document.querySelector('[data-chat-panel]') && !document.querySelector('aside[data-panel]')?.offsetParent`)
	wide := colsOf(b)
	// A card in the last column has to move when the chat takes a column.
	place(b, wide, harness.DeskCard{ID: "alpha", X: 0, Y: 0, W: 1, H: 1}, harness.DeskCard{ID: "beta", X: 1, Y: 0, W: 1, H: 1},
		harness.DeskCard{ID: "gamma", X: int64(wide - 1), Y: 0, W: 1, H: 1})
	b.open(b.base + "/?placed=1#/")
	b.until("gamma in the last column", `document.querySelector('[data-cell="gamma"]')?.getBoundingClientRect().left > innerWidth / 2`)
	b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
	b.until("the chat closed again", `!document.querySelector('[data-chat-panel]') && !document.querySelector('aside[data-panel]')?.offsetParent`)
	// slide presses a button and follows, frame by frame until the slide has long ended, the layout the grid gives its
	// cards and the size each card is drawn at.
	slide := func(button string) (n struct {
		Changes, Cols int
		Sizes         []string
	}) {
		t.Helper()
		out := b.eval(`(async () => {
			const frame = () => new Promise((r) => requestAnimationFrame(() => r()));
			const cells = () => [...document.querySelectorAll('[data-cols] .react-grid-item')];
			const laid = () => cells().map((c) => c.dataset.cell + ' ' + c.style.transform + ' ' + c.style.width).sort().join('|');
			const sizes = new Set();
			const size = () => cells().forEach((c) => { const r = c.getBoundingClientRect(); sizes.add(c.dataset.cell + ' ' + Math.round(r.width) + 'x' + Math.round(r.height)); });
			let last = laid(), changes = 0;
			size();
			document.querySelector('` + button + `').click();
			const end = performance.now() + 2000;
			while (performance.now() < end) { await frame(); size(); const now = laid(); if (now !== last) { changes++; last = now; } }
			return JSON.stringify({ changes, cols: Number(document.querySelector('[data-cols]').dataset.cols), sizes: [...sizes].sort() });
		})()`)
		if err := json.Unmarshal([]byte(out), &n); err != nil {
			t.Fatalf("the slide tells its layouts: %s", out)
		}
		return n
	}
	in := slide("[data-dock-deki]")
	out := slide("[data-chat-close]")
	t.Logf("columns %d, in %+v, out %+v", wide, in, out)
	if in.Cols >= wide || out.Cols != wide || in.Changes != 1 || out.Changes != 1 {
		t.Fatalf("the chat's open and close lay the cards out once each: %d columns, in %+v, out %+v", wide, in, out)
	}
	if len(in.Sizes) != 3 || len(out.Sizes) != 3 {
		t.Fatalf("no card changes its size as the chat opens and closes: in %v, out %v", in.Sizes, out.Sizes)
	}
}
