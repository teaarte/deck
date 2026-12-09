package browser

import (
	"strconv"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserDoneWithoutYouIsAnIconAndTwoTabs (SCR-023): Today has no heading of its own; Done without you is an
// icon button named by its label and tooltip, opening a wide window of two tabs, the changes and the notes.
func TestRealBrowserDoneWithoutYouIsAnIconAndTwoTabs(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, _, _ := islandEnv(t, 1440, 900)
	e.Must("deck.owner_notify", map[string]any{"project": "notes", "text": "a note for the tabs"}, nil)

	b.Open(e, "#/")
	b.until("the calm island", islandEl+`?.dataset.island && `+islandStill)
	if got := clickIsland(b); got != "island" {
		t.Fatalf("a press on the island reaches it: %s", got)
	}
	button := todayPanel + `?.querySelector('[data-screen-head] [data-dialog-open="changes"]')`
	b.until("Today unfolded with its button of what was done without the owner", button)
	if got := b.eval(`[` + todayPanel + `.querySelectorAll('[data-screen-head] :is(h1, h2)').length, ` + button + `.innerText.trim(), ` + button + `.getAttribute('aria-label')].join('|')`); got != "0||Done without you" {
		t.Fatalf("no heading Today, and Done without you an icon named by its label: %s", got)
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.hover('[data-today-panel] [data-dialog-open="changes"]'); }`})
	b.until("its tooltip", `[...document.querySelectorAll('[role=tooltip]')].some((x) => x.innerText.includes('Done without you'))`)

	b.eval(`(` + button + `.click(), '')`)
	window := `document.querySelector('[data-dialog="changes"] .mantine-Modal-content')`
	b.until("the window with two tabs", window+` && `+window+`.querySelectorAll('[role=tab]').length === 2`)
	w, _ := strconv.ParseFloat(b.eval(`String(`+window+`.getBoundingClientRect().width)`), 64)
	if w < 700 {
		t.Fatalf("the window is wide: %v px", w)
	}
	if got := b.eval(`[...` + window + `.querySelectorAll('[role=tab]')].map((x) => x.innerText.trim()).join('|')`); got != "Done without you|Notes" {
		t.Fatalf("the tabs are the changes and the notes: %s", got)
	}
	b.eval(`([...` + window + `.querySelectorAll('[role=tab]')][1].click(), '')`)
	b.until("the notes in their tab", window+`.innerText.includes('a note for the tabs')`)
	b.shot("today-done-without-you")
}
