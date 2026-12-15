package browser

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserLookSetsTheRoundness: Look's selects are named by their rows, the theme in use says so on a press,
// its Corners slide the roundness to 0 and square the dock, a card and a dialog; its earlier revision undoes it. spec: SCR-028
func TestRealBrowserLookSetsTheRoundness(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Project("alpha", harness.PlainManifest)
	var juce struct{ Text string }
	e.Must("deck.theme_get", map[string]any{"name": "juce"}, &juce)
	e.Must("deck.theme_save", map[string]any{"name": "juce", "text": juce.Text}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/deck/settings?tab=Look")
	b.until("the table of the look", lookShown)
	names := b.eval(`[...document.querySelectorAll('[data-table] [data-pick]')].map((x) => x.getAttribute('aria-label')).join('|')`)
	for _, want := range []string{"Color scheme", "Accent", "Density", "Font size", "Animations"} {
		if !strings.Contains(names, want) {
			t.Fatalf("each select is named by its row, %q missing: %s", want, names)
		}
	}
	if got := b.eval(`String(` + lookPick("motion") + `?.value)`); got != "On" {
		t.Fatalf("Animations read On: %s", got)
	}

	card := `[...document.querySelectorAll('[data-entity]')].find((x) => x.offsetParent && x.innerText.split('\n')[0].trim() === 'Juce')`
	b.until("the card of the theme in use", card)
	b.eval(`((` + card + `).querySelector('[data-entity-buttons]').parentElement.firstElementChild.click(), '')`)
	b.until("a press on it says it is in use", `[...document.querySelectorAll('[data-entity-details]')].some((x) => x.innerText.includes('It is the theme in use'))`)
	b.eval(`(document.querySelector('[data-entity-details] .mantine-Modal-close').click(), '')`)
	b.until("its details closed", `!document.querySelector('[data-entity-details] .mantine-Modal-content')`)

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.locator('[data-entity="juce"] [data-more]').click(); }`})
	corners := `[...document.querySelectorAll('[data-more-menu] button, [data-more-menu] a')].find((x) => x.offsetParent && x.innerText.trim() === 'Corners')`
	b.until("Corners in its menu", corners)
	b.eval(`((` + corners + `).click(), '')`)
	b.until("the slider at juce's roundness", `document.querySelector('[role=dialog] [data-field="roundness"] [data-range-slider]') && document.querySelector('[role=dialog] [data-range-value]')?.value === '1.3'`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		const v = page.locator('[role=dialog] [data-range-value]'); await v.fill('0'); await v.blur();
		await page.locator('[role=dialog] [data-submit]').click(); }`})
	var doc struct {
		ID       int64
		Revision int64
		Text     string
	}
	e.Until("the roundness 0 a new revision of the theme", func() bool {
		e.Must("deck.document_get", map[string]any{"name": "themes/juce.json"}, &doc)
		var th struct{ Roundness *float64 }
		return json.Unmarshal([]byte(doc.Text), &th) == nil && th.Roundness != nil && *th.Roundness == 0 && doc.Revision == 2
	})

	dock := materialOf("[data-dock]") + `?.radius`
	tile := materialOf("[data-app-tile]") + `?.radius`
	b.until("the dock squared", dock+` === 0`)
	b.open(b.base + "/#/")
	b.until("the card of a module squared", tile+` === 0`)
	dialog := `(() => { const d = document.querySelector('.mantine-Modal-content'); return d ? parseFloat(getComputedStyle(d).borderTopLeftRadius) || 0 : null })()`
	b.open(b.base + "/#/deck/settings?tab=Look&dialog=corners&name=juce&roundness=0")
	b.until("a dialog squared", dialog+` === 0`)
	b.shot("look-roundness-0")

	e.Must("deck.document_revert", map[string]any{"document": doc.ID, "revision": 1}, nil)
	b.until("the earlier revision rounds the dialog again", dialog+` > 0`)
	b.until("and the dock", dock+` > 0`)
	b.open(b.base + "/#/")
	b.until("and the card of a module", tile+` > 0`)
}
