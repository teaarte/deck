package browser

import (
	"strconv"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserDoneWithoutYouIsLabelledWithTwoTabs (SCR-023): Today has no heading; Done without you, its icon and
// name on the first block's title line, opens a wide window headed once by it, of two tabs, the changes and the notes.
func TestRealBrowserDoneWithoutYouIsLabelledWithTwoTabs(t *testing.T) {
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
	if got := b.eval(`[` + todayPanel + `.querySelectorAll('[data-screen-head] :is(h1, h2)').length, ` + button + `.innerText.trim(), !!` + button + `.querySelector('svg')].join('|')`); got != "0|Done without you|true" {
		t.Fatalf("no heading Today, and Done without you a button of its icon and its name: %s", got)
	}
	line := `(() => {
		const h = ` + button + `.getBoundingClientRect(), t = ` + todayPanel + `.querySelector('[data-grid] > * h3')?.getBoundingClientRect();
		if (!t || Math.abs(h.top + h.height / 2 - (t.top + t.height / 2)) > 8) return 'off the first block\'s title line';
		return h.left < t.right ? 'over the title' : 'ok';
	})()`
	if got := b.eval(line); got != "ok" {
		t.Fatalf("on a computer Done without you stands on the first block's title line: %s", got)
	}

	b.eval(`(` + button + `.click(), '')`)
	window := `document.querySelector('[data-dialog="changes"] .mantine-Modal-content')`
	b.until("the window with two tabs", window+` && `+window+`.querySelectorAll('[role=tab]').length === 2`)
	w, _ := strconv.ParseFloat(b.eval(`String(`+window+`.getBoundingClientRect().width)`), 64)
	if w < 700 {
		t.Fatalf("the window is wide: %v px", w)
	}
	if got := b.eval(`[...` + window + `.querySelectorAll('[role=tab]')].map((x) => x.innerText.trim()).join('|')`); got != "Changes|Notes" {
		t.Fatalf("the tabs are the changes and the notes: %s", got)
	}
	if got := b.eval(`String(` + window + `.innerText.split('Done without you').length - 1)`); got != "1" {
		t.Fatalf("the window says Done without you once, as its heading: %s", got)
	}
	b.eval(`([...` + window + `.querySelectorAll('[role=tab]')][1].click(), '')`)
	b.until("the notes in their tab", window+`.innerText.includes('a note for the tabs')`)
	b.shot("today-done-without-you")
}
