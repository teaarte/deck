package browser

import (
	"context"
	"fmt"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserTheIslandAnswersWithTheChoices (SCR-041, SCR-036): a module's question of three choices grows the
// island into the one card of an ask with its choices, as Today shows it; one picked answers it, and the island says so.
func TestRealBrowserTheIslandAnswersWithTheChoices(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	got := make(chan string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		question := "Which way to the coast?"
		d := c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []any{map[string]any{"question": question, "header": "Way",
			"options": []any{map[string]any{"label": "Train"}, map[string]any{"label": "Plane"}, map[string]any{"label": "Car"}}}}})
		upd, _ := d["updatedInput"].(map[string]any)
		answers, _ := upd["answers"].(map[string]any)
		got <- fmt.Sprint(answers[question])
		return provider.Result{Text: "booked"}
	}), harness.WithConfig(func(c *app.Config) { c.QuestionWait = 5 * time.Minute }))
	e.Project("trips", harness.Manifest(`{"title": "Trips", "commands": [
    {"name": "plan", "title": "Plan", "description": "Plans a trip.", "input": {"type": "object", "properties": {}},
      "executor": {"type": "agent", "prompt": "Plan the trip."}}]}`))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	b.until("a calm island", islandEl+`?.dataset.island === 'idle'`)

	run := e.Start("trips", "plan", nil)
	b.until("the island grown into the question's card with its three choices", `'grown' in `+islandEl+`.dataset && `+
		islandEl+`.querySelectorAll('[data-ask][data-kind="question"] [data-option]').length === 3 && !`+islandEl+`.querySelector('[data-action-text]')`)
	b.shot("island-question")
	b.eval(`(` + islandEl + `.querySelector('[data-option="Plane"]').click(), '')`)
	b.until("the answer ready", islandEl+`.querySelector('[data-ask] [data-verb="answer"]:not([disabled])')`)
	b.press(`[data-island] [data-ask] [data-verb="answer"]`)
	select {
	case a := <-got:
		if a != "Plane" {
			t.Fatalf("the choice picked in the island answers the question: %q", a)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("the island's answer reaches the run")
	}
	b.until("the island says the ask was answered", islandEl+`.querySelector('[data-island-answered]') && !('grown' in `+islandEl+`.dataset)`)
	b.shot("island-answered")
	e.WaitState(run, "done")
}
