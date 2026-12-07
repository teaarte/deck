package browser

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// worstContrast is the lowest contrast of the text on the tabs of a phone and of a screen over the canvas under the
// glass: the fill of a surface the engine draws is its material, of one that floats its background.
const worstContrast = `(() => {
  const c = document.createElement('canvas'); c.width = c.height = 1;
  const x = c.getContext('2d', { willReadFrequently: true });
  const paint = (colors) => { x.clearRect(0, 0, 1, 1); for (const col of colors) { x.fillStyle = '#010203'; x.fillStyle = col;
    if (x.fillStyle === '#010203') throw new Error('no color: ' + col); x.fillRect(0, 0, 1, 1); }
    return [...x.getImageData(0, 0, 1, 1).data].slice(0, 3); };
  const lum = (p) => { const [r, g, b] = p.map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
  const ratio = (a, b) => { const [h, l] = [lum(a), lum(b)].sort((p, q) => q - p); return (h + 0.05) / (l + 0.05); };
  const canvas = getComputedStyle(document.documentElement).getPropertyValue('--engine-canvas').trim();
  const fillOf = (el) => { const f = getComputedStyle(el).getPropertyValue('--engine-fill').trim();
    return f && f !== 'none' ? f : getComputedStyle(el).backgroundColor; };
  const spots = [[canvas]];
  let worst = 99;
  for (const [sel, text] of [['[data-phone-tabs]', '[data-phone-tabs] [data-tab]'], ['[data-phone-tabs]', '[data-phone-tabs] [data-tab][data-active]'],
    ['.mantine-Tabs-list', '[role=tab]'], ['.mantine-Tabs-list', '[role=tab][data-active]']]) {
    const surface = document.querySelector(sel), el = document.querySelector(text);
    if (!surface || !el) continue;
    const fills = [];
    for (let n = el; n && n !== surface; n = n.parentElement) fills.unshift(getComputedStyle(n).backgroundColor);
    for (const spot of spots) {
      const under = [...spot, fillOf(surface), ...fills];
      worst = Math.min(worst, ratio(paint([...under, getComputedStyle(el).color]), paint(under)));
    }
  }
  return worst.toFixed(2);
})()`

// TestRealBrowserGlass: the engine blurs the page behind the tabs of glass by their material, what floats wears its
// material without blur, and a block stays solid: DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserGlass -v.
func TestRealBrowserGlass(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Example("glass")
	e.Example("default")
	e.Project("web", harness.WebNotesMark)
	e.Must("deck.document_save", map[string]any{"project": "web", "name": "custom/chart.html", "kind": "custom", "text": themeProbe}, nil)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "alpha", "source": "mail"}, map[string]any{"title": "beta", "source": "web"})}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.Open(e, "#/deck/look")
	b.until("the appearance tab with juce for a new device", `document.querySelector('[data-look="theme"][data-value="juce"]')`)
	style := func(sel, prop string) string {
		return b.eval(`getComputedStyle(document.querySelector('` + sel + `')).` + prop)
	}
	// tabs is the blur and fill of the material the engine drew for the tabs of a screen, "none" when it drew none.
	tabs := func() string {
		return b.eval(`(() => { const m = ` + materialOf(".mantine-Tabs-list") + `; return m ? m.blur + ' ' + m.fill : 'none' })()`)
	}
	b.open(b.base + "/#/deck/settings")
	b.until("the tabs of settings", `document.querySelector('.mantine-Tabs-list') && `+engineSettled)
	if got := tabs(); got != "none" {
		t.Fatalf("juce has no glass: %s", got)
	}
	b.open(b.base + "/#/deck/look")
	b.until("the look", `document.querySelector('[data-look="theme"]')`)
	b.look("theme", "glass")
	b.look("scheme", "light")
	b.until("the light glass theme", `document.documentElement.dataset.deckTheme === 'glass' && document.documentElement.dataset.mantineColorScheme === 'light'`)
	b.until("the interface tab", `document.querySelector('[data-appearance]').offsetParent`)
	b.shot("glass-look")
	b.open(b.base + "/#/deck/settings")
	b.until("the tabs of settings", `document.querySelector('.mantine-Tabs-list') && `+engineSettled)
	b.shot("glass-settings")
	if got := tabs(); !strings.HasPrefix(got, "18 rgba(255, 255, 255, 0.78)") {
		t.Fatalf("the engine draws the tabs as glass: %s", got)
	}
	if got, _ := strconv.ParseFloat(b.eval(worstContrast), 64); got < 4.5 {
		t.Fatalf("the text of the tabs on the glass is AA: %.2f", got)
	}

	b.open(b.base + "/#/p/web/main")
	b.until("the table and the custom block", `document.querySelector('[data-block] table') && document.querySelector('[data-custom]')`)
	if got := b.eval(`document.documentElement.dataset.deckTheme + ' ' + JSON.parse(localStorage.getItem('deck-theme')).name`); got != "glass glass" {
		t.Fatalf("the device keeps the last theme for the next load: %s", got)
	}
	table := `(() => { const el = [...document.querySelectorAll('[data-block]')].find((x) => x.querySelector('table')), c = ` + engineCanvas + `, b = el.getBoundingClientRect();
		const m = c.drawn.find((d) => Math.abs(d.x - b.left) < 1 && Math.abs(d.y - b.top) < 1); return m ? m.blur + ' ' + m.fill : 'none' })()`
	b.until("the engine settled", engineSettled)
	if got := b.eval(table); got != "0 rgb(255, 255, 255)" {
		t.Fatalf("a block with a table stays solid: %s", got)
	}
	e.Until("the custom block to report its theme", func() bool { return len(themesSeen(e)) > 0 })
	if got, body := themesSeen(e)[0], b.eval(`getComputedStyle(document.documentElement).getPropertyValue('--mantine-color-body').trim()`); got.Bg != body {
		t.Fatalf("a custom block gets the solid body of the host as its background: %+v, want %s", got, body)
	}
	if got, _ := strconv.ParseFloat(b.eval(worstContrast), 64); got < 4.5 {
		t.Fatalf("the text on the light glass is AA: %.2f", got)
	} else {
		t.Logf("the lowest contrast on the light glass: %.2f", got)
	}
	b.shot("glass-light")

	b.pick(`[data-filter="source"]`, "web")
	b.until("the glass dropdown of a select", `document.querySelector('.mantine-Select-dropdown')`)
	if got := style(".mantine-Select-dropdown", "backgroundColor") + " " + style(".mantine-Select-dropdown", "backdropFilter"); got != "rgba(255, 255, 255, 0.84) none" {
		t.Fatalf("the dropdown of a select floats in the dialog's material, with no blur: %s", got)
	}

	b.open(b.base + "/#/deck/look")
	b.until("the appearance tab", `document.querySelector('[data-look="scheme"]')`)
	b.look("scheme", "dark")
	b.until("the dark scheme", `document.documentElement.dataset.mantineColorScheme === 'dark'`)
	b.open(b.base + "/#/p/web/main")
	b.until("the table", `document.querySelector('[data-block] table') && `+engineSettled)
	if got := b.eval(`(() => { const m = ` + table + `; return m.split(' ')[0] + ' ' + /rgba|\/ 0?\./.test(m) })()`); got != "0 false" {
		t.Fatalf("a dark block with a table stays solid: %s", got)
	}
	if got, _ := strconv.ParseFloat(b.eval(worstContrast), 64); got < 4.5 {
		t.Fatalf("the text on the dark glass is AA: %.2f", got)
	} else {
		t.Logf("the lowest contrast on the dark glass: %.2f", got)
	}
	b.shot("glass-dark")

	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/#/p/web/main")
	b.until("the table on a phone", `document.querySelector('[data-block] table')`)
	if got := b.eval(`String(document.documentElement.scrollWidth <= innerWidth + 1)`); got != "true" {
		t.Fatalf("the glass screen fits the width of a phone: %s", got)
	}
	b.shot("glass-phone")
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const s = await page.context().newCDPSession(page);
		await s.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 }); }`})
	b.until("a touch screen", `matchMedia('(pointer: coarse)').matches`)
	if got := b.eval(`[...document.querySelectorAll('input:not([type=hidden]), textarea')].filter((i) => i.offsetParent && parseFloat(getComputedStyle(i).fontSize) < 16).map((i) => i.outerHTML.slice(0, 80)).join(' ')`); got != "" {
		t.Fatalf("fields on a touch screen take 16px, so Safari does not zoom into them: %s", got)
	}
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look')), font: 'large' })), location.reload(), '')`)
	b.until("large fields on a touch screen", `document.querySelector('input[data-field="title"]') && matchMedia('(pointer: coarse)').matches`)
	if got := b.eval(`getComputedStyle(document.querySelector('input[data-field="title"]')).fontSize`); got == "16px" {
		t.Fatalf("a field larger than 16px keeps its size on a touch screen: %s", got)
	}
	if got := style("[data-phone-tabs]", "backgroundColor") + " " + style("[data-phone-tabs]", "backdropFilter"); got != "rgba(34, 34, 40, 0.78) none" {
		t.Fatalf("the tab bar of a phone floats in the tabs' material, with no blur: %s", got)
	}
	if got, _ := strconv.ParseFloat(b.eval(worstContrast), 64); got < 4.5 {
		t.Fatalf("the text of the tabs of a phone on the glass is AA: %.2f", got)
	}
	b.eval(`(document.querySelector('[data-tab="more"]').click(), '')`)
	b.until("the menu of More on a phone in the dialog's material", `(() => { const m = document.querySelector('.mantine-Menu-dropdown, .mantine-Popover-dropdown, .mantine-Drawer-content');
		return !!m && getComputedStyle(m).backgroundColor === 'rgba(40, 40, 46, 0.86)' && getComputedStyle(m).backdropFilter === 'none' })()`)
	b.shot("glass-phone-menu")

	media := func(name, value string) {
		feature, _ := json.Marshal(map[string]any{"features": []map[string]string{{"name": name, "value": value}}})
		b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const s = await page.context().newCDPSession(page);
			await s.send('Emulation.setEmulatedMedia', ` + string(feature) + `); }`})
	}
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	media("prefers-reduced-transparency", "reduce")
	b.open(b.base + "/#/deck/settings")
	b.until("no glass with reduced transparency", `matchMedia('(prefers-reduced-transparency: reduce)').matches && document.querySelector('.mantine-Tabs-list') && `+engineSettled)
	if got := tabs(); !strings.HasPrefix(got, "0 ") {
		t.Fatalf("the engine blurs nothing behind the tabs with reduced transparency: %s", got)
	}
	if got, _ := strconv.ParseFloat(b.eval(worstContrast), 64); got < 4.5 {
		t.Fatalf("the text of the tabs reads without the blur: %.2f", got)
	}
	b.shot("glass-reduced")
	media("prefers-contrast", "more")
	b.until("more contrast", `matchMedia('(prefers-contrast: more)').matches && `+engineSettled)
	if got := tabs() + " " + b.eval(`getComputedStyle(document.querySelector('.mantine-Tabs-list')).getPropertyValue('--engine-shadow').trim()`); !strings.HasPrefix(got, "0 ") || !strings.Contains(got, "0 0 0 1px") {
		t.Fatalf("the tabs have no blur and a plain edge for more contrast: %s", got)
	}
	media("prefers-contrast", "no-preference")

	b.open(b.base + "/#/deck/look")
	b.until("the appearance tab", `document.querySelector('[data-look="theme"]')`)
	b.look("theme", "default")
	b.until("the default theme back", `document.documentElement.dataset.deckTheme === 'default'`)
	b.open(b.base + "/#/deck/settings")
	b.until("the tabs without glass", `document.documentElement.dataset.deckTheme === 'default' && `+engineSettled+` && !`+materialOf(".mantine-Tabs-list"))
}
