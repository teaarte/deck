package browser

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// lookManifest is a module whose one screen holds a stat, chips, a list with a warn tone and a table of half width.
var lookManifest = harness.Manifest(`{"collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "score": {"type": "integer"}, "status": {"type": "string"},
      "owner": {"type": "string"}, "place": {"type": "string"}}, "required": ["title"]}}],
  "commands": [{"name": "tell", "title": "Tell", "description": "Tells the owner.", "result": {"type": "object"},
    "executor": {"type": "agent", "prompt": "Tell."}}],
  "screens": [{"name": "main", "title": "Look", "blocks": [
    {"type": "stat", "title": "Top score", "source": {"collection": "notes", "sort": "-score", "limit": 1}, "value": "rows[0].score"},
    {"type": "list", "title": "Chips", "source": {"collection": "notes"}, "item": {"title": "title"}, "actions": [{"label": "Tell", "command": "tell"}]},
    {"type": "list", "title": "New", "source": {"collection": "notes"}, "item": {"title": "title", "text": "status", "tone": "status == 'new' ? 'warn' : ''"}},
    {"type": "table", "title": "Half", "icon": "notes", "span": 1, "source": {"collection": "notes"},
      "columns": [{"label": "Title", "bind": "title"}, {"label": "Status", "bind": "status"}, {"label": "Owner", "bind": "owner"},
        {"label": "Place", "bind": "place"}], "actions": [{"label": "Tell", "command": "tell"}]},
    {"type": "list", "title": "Beside", "span": 1, "source": {"collection": "notes"}, "item": {"title": "title", "text": "owner"}}]}],
  "menu": ["main"]}`)

// lookSizes are the sizes the Look's font scales: a chip's padding, the dock's height and a stat's value.
const lookSizes = `(() => { const px = (sel, prop) => { const el = document.querySelector(sel);
	return el ? (prop === 'height' ? el.getBoundingClientRect().height : parseFloat(getComputedStyle(el)[prop])) : 0 };
	return [px('[data-chip]', 'paddingLeft'), px('[data-dock]', 'height'), px('[data-stat]', 'fontSize')].join(' ') })()`

const lookReady = `document.querySelector('[data-chip]') && document.querySelector('[data-dock]') && document.querySelector('[data-stat]')`

// TestRealBrowserLargeTextScalesEveryPart: the look is deck's, an old cached one carried to it once; large text grows chips,
// the dock and stats; icons load alone; a narrow table wraps; warn has no triangle; Use keeps its scheme; touch is 44px.
func TestRealBrowserLargeTextScalesEveryPart(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("look", lookManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "look", "collection": "notes", "records": harness.Jsonl(
		map[string]any{"title": "A long title of a note that wraps in a narrow table", "score": 7, "status": "new", "owner": "Someone with a long name", "place": "A place far away from here"},
		map[string]any{"title": "beta", "score": 3, "status": "read", "owner": "Other", "place": "Home"})}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/p/look/main")
	b.until("the stat, the chips and the dock", lookReady)
	// A device that cached its look before deck kept it keeps it: deck keeps it once, Mantine's old key of the scheme too.
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), accent: 'teal', density: 'compact' })),
		localStorage.setItem('mantine-color-scheme-value', 'dark'), location.reload(), '')`)
	b.until("the look the device cached carried to deck", lookReady+` && `+lookWorn("accent", "teal")+` && `+lookWorn("scheme", "dark")+
		` && document.documentElement.dataset.mantineColorScheme === 'dark' && !localStorage.getItem('mantine-color-scheme-value')`)
	b.until("deck keeps the carried parts as the device's own", `fetch('/api/commands/deck.look_list', { method: 'POST', body: '{}' }).then((r) => r.json()).then((ps) =>
		['accent:teal', 'density:compact', 'scheme:dark'].every((w) => ps.some((p) => p.name + ':' + p.value === w && p.own)) && ps.some((p) => p.name === 'font' && !p.own))`)
	// Once deck keeps a look, a cache that says otherwise yields to it.
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), accent: 'grape' })), location.reload(), '')`)
	b.until("a cache of a device deck keeps a look for worn as deck gives it", lookReady+` && `+lookWorn("accent", "teal"))
	b.keepLook(e, "accent", "coral")
	b.keepLook(e, "density", "default")
	b.keepLook(e, "scheme", "auto")
	b.until("the block's icon loaded alone", `document.querySelector('[data-block-icon] [data-icon="notes"]')`)
	if got := b.eval(`performance.getEntriesByType('resource').map((r) => r.name).filter((n) => n.includes('tabler-nodes')).join(' ')`); got != "" {
		t.Fatalf("the whole icon set loads: %s", got)
	}
	if got := b.eval(`String(performance.getEntriesByType('resource').some((r) => r.name.endsWith('/icons/notes.json')))`); got != "true" {
		t.Fatalf("the icon loads by its name: %s", got)
	}

	half := `[...document.querySelectorAll('[data-table]')].find((x) => x.closest('[data-block]')?.innerText.includes('Half'))`
	b.until("the half-width table narrow", half+`?.matches('[data-narrow]')`)
	if got := b.eval(`(() => { const s = ` + half + `.querySelector('.mantine-ScrollArea-viewport, .mantine-Table-scrollContainer') ?? ` + half + `;
		return String(s.scrollWidth <= s.clientWidth + 1) })()`); got != "true" {
		t.Fatalf("a half-width table scrolls sideways: %s", got)
	}
	if got := b.eval(`(() => { const r = ` + half + `.querySelector('tbody tr'); return String(!!r.querySelector('[data-more]') && !r.querySelector('[data-verb]')) })()`); got != "true" {
		t.Fatalf("a narrow table's row keeps its buttons in its menu: %s", b.eval(half+`.querySelector('tbody tr').innerHTML.slice(0, 400)`))
	}

	warn := `[...document.querySelectorAll('[data-item][data-tone="warn"]')]`
	b.until("a line of warn tone", warn+`.length > 0`)
	if got := b.eval(`String(` + warn + `.every((x) => x.querySelector('[data-tone-icon] .tabler-icon-point-filled') && !x.querySelector('.tabler-icon-alert-triangle')))`); got != "true" {
		t.Fatalf("a warn line wears a mark, no error's triangle: %s", b.eval(warn+`[0].innerHTML.slice(0, 400)`))
	}
	b.shot("look-default")

	base := floats(t, b.eval(lookSizes))
	b.keepLook(e, "font", "large")
	b.eval(`(location.reload(), '')`)
	b.until("the screen in large text", lookReady+` && getComputedStyle(document.documentElement).getPropertyValue('--mantine-scale').trim() === '1.15'`)
	large := floats(t, b.eval(lookSizes))
	for i, part := range []string{"a chip's padding", "the dock", "a stat's value"} {
		if base[i] <= 0 || large[i] < base[i]*1.1 {
			t.Fatalf("%s grows with the font: %.2f then %.2f", part, base[i], large[i])
		}
	}
	b.shot("look-large")
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	head := `document.querySelector('[data-chat-panel] [data-deki="head"]')`
	b.until("Deki's face in the head of the chat", head)
	if w := floats(t, b.eval(`String(`+head+`.getBoundingClientRect().width)`)); w[0] < 32*1.1 {
		t.Fatalf("Deki's face grows with the font, a control's step: %.2f", w[0])
	}
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
	b.until("the chat closed", `!document.querySelector('[data-chat-panel]')`)

	b.keepLook(e, "font", "small")
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const s = await page.context().newCDPSession(page);
		await s.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 }); await page.reload(); }`})
	b.until("a touch screen in small text", lookReady+` && matchMedia('(pointer: coarse)').matches && getComputedStyle(document.documentElement).getPropertyValue('--mantine-scale').trim() === '0.9'`)
	if got := b.eval(`[...document.querySelectorAll('.mantine-ActionIcon-root, .mantine-CloseButton-root')].filter((x) => x.offsetParent)
		.map((x) => x.getBoundingClientRect()).filter((r) => r.width < 43.5 || r.height < 43.5).map((r) => r.width + 'x' + r.height).join(' ')`); got != "" {
		t.Fatalf("an icon button on a touch screen is 44px at least: %s", got)
	}
	if got := b.eval(`String(document.querySelectorAll('.mantine-ActionIcon-root').length)`); got == "0" {
		t.Fatal("the screen shows no icon button to measure")
	}
	b.shot("look-touch")

	b.open(b.base + "/?scheme=dark#/p/look/main")
	b.until("the preview of the dark scheme", `document.documentElement.dataset.mantineColorScheme === 'dark' && document.querySelector('[data-preview="use"]')`)
	b.eval(`(document.querySelector('[data-preview="use"]').click(), '')`)
	b.until("Use keeps the link's scheme on this device", `!document.querySelector('[data-preview-bar]') && document.documentElement.dataset.mantineColorScheme === 'dark' && `+lookWorn("scheme", "dark"))
	type part struct {
		Name, Value string
		Own         bool
	}
	var parts []part
	if e.Must("deck.look_list", nil, &parts); !slices.Contains(parts, part{"scheme", "dark", true}) {
		t.Fatalf("deck keeps the scheme Use put on: %+v", parts)
	}

	b.open(b.base + "/#/deck/settings?tab=Look&dialog=themes")
	b.until("the one theme named", `[...document.querySelectorAll('[data-item]')].some((x) => x.innerText.includes('Juce'))`)
	// The theme in use greys its Wear with the reason (SCR-045): no Wear to press.
	if got := b.eval(`String(document.querySelectorAll('[data-item]').length + ' ' + !!document.querySelector('[data-item] [data-verb="wear"]:not(:disabled)') + ' ' + !!document.querySelector('[data-item] [data-greyed="wear"][data-main]'))`); got != "1 false true" {
		t.Fatalf("the one theme is listed with no choice to make, its Wear greyed: %s", got)
	}
}

// floats reads numbers apart by spaces.
func floats(t *testing.T, s string) []float64 {
	t.Helper()
	var out []float64
	for _, f := range strings.Fields(s) {
		n, err := strconv.ParseFloat(f, 64)
		if err != nil {
			t.Fatalf("not numbers: %q", s)
		}
		out = append(out, n)
	}
	return out
}
