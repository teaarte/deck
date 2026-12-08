package browser

import (
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserADraftWaitsInTheIsland: a starter imported is a module that waits to be enabled: the island grows
// into its card with Enable, Review and Later, and Today's Decisions holds it. spec: SCR-041, SCR-023
func TestRealBrowserADraftWaitsInTheIsland(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	// A deck with no module grows the island into the first setup; Esc folds it to the calm pill.
	b.until("the island grown into the first setup", islandEl+`?.querySelector('[data-island-note="setup"]') && `+islandStill)
	b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
	b.until("a calm island", islandEl+`?.dataset.island === 'idle' && !('grown' in `+islandEl+`.dataset) && `+islandStill)
	folded := b.islandAt()

	e.Must("deck.project_import", map[string]any{"starter": "free-models"}, nil)
	card := islandEl + `.querySelector('[data-ask][data-kind="enable"]')`
	b.until("the island grown into the draft's card", islandEl+`?.dataset.island === 'ask' && 'grown' in `+islandEl+`.dataset && `+
		card+`?.querySelector('[data-verb="enable"]') && `+card+`.querySelector('[data-verb="review"]') && `+card+`.querySelector('[data-verb="later"]') && `+islandStill)
	if got := b.eval(card + `.querySelector('[data-headline]').innerText`); got != "Enable Free models" {
		t.Fatalf("the draft's card is headed Enable and its title: %q", got)
	}
	if grown := b.islandAt(); grown.W <= folded.W || grown.H <= folded.H*2 {
		t.Fatalf("the island grows into the draft's card: %+v then %+v", folded, grown)
	}
	b.shot("draft-island")

	b.press(`[data-island-pill]`)
	b.until("the island folded, the draft counted", `!('grown' in `+islandEl+`.dataset) && `+islandEl+`.querySelector('[data-island-count]')?.innerText === '1'`)
	b.gear()
	b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="today"]').click(), '')`)
	b.until("Today's Decisions holds the draft with its Enable", todayPanel+`?.innerText.includes('Enable Free models') && `+
		todayPanel+`.querySelector('[data-verb="enable"]')`)
	b.shot("draft-today")
}
