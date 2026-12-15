package browser

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserLookSetsTheRoundness: selects named by row, the theme in use's Wear greyed with why on the right;
// Corners slide the shipped juce to 0, squaring dock, card and dialog, and back. spec: SCR-028, SCR-045
func TestRealBrowserLookSetsTheRoundness(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Project("alpha", harness.PlainManifest)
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

	themes := `document.querySelector('[data-dialog-open="themes"]')`
	b.until("the button of the themes beside the look", themes)
	b.eval(`(` + themes + `.click(), '')`)
	card := `[...document.querySelectorAll('[data-dialog="themes"] [data-entity]')].find((x) => x.offsetParent && x.innerText.split('\n')[0].trim() === 'Juce')`
	b.until("the card of the theme in use", card)
	b.until("its Wear greyed on the right with why", `(() => { const m = (`+card+`).querySelector('[data-entity-buttons] [data-main]');
		return m?.matches('[data-greyed="wear"]') && m.querySelector('button')?.disabled && m.innerText.includes('It is the theme in use') })()`)
	b.eval(`((` + card + `).querySelector('[data-entity-buttons]').parentElement.firstElementChild.click(), '')`)
	b.until("a press on it says it is in use", `[...document.querySelectorAll('[data-entity-details]')].some((x) => x.innerText.includes('It is the theme in use'))`)
	b.eval(`(document.querySelector('[data-entity-details] .mantine-Modal-close').click(), '')`)
	b.until("its details closed", `!document.querySelector('[data-entity-details] .mantine-Modal-content')`)

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.locator('[data-entity="juce"] [data-more]').click(); }`})
	menu := `[...document.querySelectorAll('[data-more-menu] button, [data-more-menu] a')].filter((x) => x.offsetParent)`
	b.until("its menu begins with Rename", menu+`[0]?.innerText.trim() === 'Rename'`)
	corners := menu + `.find((x) => x.innerText.trim() === 'Corners')`
	b.until("Corners in its menu", corners)
	b.eval(`((` + corners + `).click(), '')`)
	b.until("the slider at juce's roundness", `document.querySelector('[role=dialog] [data-field="roundness"] [data-range-slider]') && document.querySelector('[role=dialog] [data-range-value]')?.value === '1.3'`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		const v = page.locator('[role=dialog] [data-range-value]'); await v.fill('0'); await v.blur();
		await page.locator('[role=dialog] [data-submit]').click(); }`})
	var doc struct {
		Revision int64
		Text     string
	}
	e.Until("the roundness 0 a new revision of the theme", func() bool {
		e.Must("deck.document_get", map[string]any{"name": "themes/juce.json"}, &doc)
		var th struct{ Roundness *float64 }
		return json.Unmarshal([]byte(doc.Text), &th) == nil && th.Roundness != nil && *th.Roundness == 0 && doc.Revision == 1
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

	// The first save of the shipped juce has no earlier revision: the slider back rounds it again.
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
		const v = page.locator('[role=dialog] [data-range-value]'); await v.fill('1.3'); await v.blur();
		await page.locator('[role=dialog] [data-submit]').click(); }`})
	e.Until("the roundness of juce back as deck ships it", func() bool {
		e.Must("deck.document_get", map[string]any{"name": "themes/juce.json"}, &doc)
		var th struct{ Roundness *float64 }
		return json.Unmarshal([]byte(doc.Text), &th) == nil && th.Roundness != nil && *th.Roundness == 1.3 && doc.Revision == 2
	})
	b.open(b.base + "/#/deck/settings?tab=Look&dialog=corners&name=juce&roundness=1.3")
	b.until("the slider back rounds the dialog again", dialog+` > 0`)
	b.until("and the dock", dock+` > 0`)
	b.open(b.base + "/#/")
	b.until("and the card of a module", tile+` > 0`)
}
