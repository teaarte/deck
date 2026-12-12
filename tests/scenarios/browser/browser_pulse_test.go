package browser

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserAPulseDrawsOnlyItsCount: a failed run changes the pulse of the menu; the tabs that count failures
// draw again with the new count, the tabs inside them, which count nothing, do not.
func TestRealBrowserAPulseDrawsOnlyItsCount(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))

	b := Open(t)
	b.Open(e, "#/deck/settings?tab=Models")
	b.until("the tabs of Settings and the tabs of Models inside them", `[...document.querySelectorAll('[role=tab]')].some((x) => x.offsetParent && x.innerText.trim() === 'All models') && !document.querySelector('[data-tab-count="failures"]')`)
	time.Sleep(1500 * time.Millisecond)
	b.eval(`(window.deckDraws = {}, '')`)

	var ts []struct {
		ID          int64
		LastProcess int64 `json:"last_process"`
	}
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.Must("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, nil)
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	e.WaitState(ts[0].LastProcess, "error")
	b.until("the failure counted on the tab of Health", `document.querySelector('[data-tab-count="failures"]')?.innerText.trim() === '1'`)
	time.Sleep(1500 * time.Millisecond)
	var draws map[string]float64
	_ = json.Unmarshal([]byte(b.eval(`JSON.stringify(window.deckDraws)`)), &draws)
	t.Logf("draws: %v", draws)
	if draws["tabs"] > 1 {
		t.Errorf("a new count draws the tabs %v times, not only the tabs that show it once", draws["tabs"])
	}
}
