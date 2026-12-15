package browser

import (
	"context"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// barsManifest is a module whose screen and widget each hold a chart of kind bar over its items.
var barsManifest = harness.Manifest(`{"title": "Counts",
  "collections": [{"name": "items", "description": "An item.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "n": {"type": "integer"}}, "required": ["name"]}}],
  "screens": [{"name": "main", "title": "Counts", "blocks": [
    {"type": "chart", "kind": "bar", "title": "By item", "source": {"collection": "items", "sort": "name"}, "x": "name", "series": [{"label": "n", "y": "n"}]}]}],
  "widget": {"name": "card", "sizes": ["2x2"], "blocks": [
    {"type": "chart", "kind": "bar", "title": "By item", "source": {"collection": "items", "sort": "name"}, "x": "name", "series": [{"label": "n", "y": "n"}]}]},
  "menu": ["main"]}`)

// barsOf says whether the chart under the selector draws bars, not a line.
func barsOf(at string) string {
	return `(() => { const c = document.querySelector('` + at + `'); return !!c && c.querySelectorAll('.recharts-bar-rectangle path').length > 0 && !c.querySelector('.recharts-line') })()`
}

// TestRealBrowserABarChartDrawsBars: a chart of kind bar draws bars on a module's screen, in its widget and in the
// chat, not a line. spec: SCR-002, SCR-042
func TestRealBrowserABarChartDrawsBars(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithProvider(&harness.Fake{ProviderName: "claude-code", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if strings.Contains(c.Req.Prompt, "Show the counts") {
			if out, bad := c.Tool(ctx, "chat_block_show", map[string]any{"block": `{"type": "chart", "title": "Counts", "kind": "bar",
  "x": ["Mon", "Tue", "Wed"], "series": [{"label": "Count", "values": [2, 1, 3]}]}`}); bad {
				return provider.Result{Text: "refused: " + out}
			}
			return provider.Result{Text: "Six in three days."}
		}
		return provider.Result{Text: "ok"}
	}}))
	e.Project("bars", barsManifest)
	b := cards(t, e, map[string][2]int64{"bars": {2, 2}})
	b.until("the widget's chart draws bars", barsOf(`[data-module="bars"] [data-chart-block]`))

	b.open(b.base + "/#/p/bars/main")
	b.until("the screen's chart draws bars", barsOf(`[data-main] [data-chart-block]`))
	b.shot("bars-screen")

	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat", `document.querySelector('[data-chat-input]')`)
	b.type_(`document.querySelector('[data-chat-input]')`, "Show the counts of the week")
	b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	b.until("the chat's chart draws bars", barsOf(`[data-message="master"] [data-shown="chart"]`))
	b.shot("bars-chat")
}

// TestRealBrowserSpendWithNothingPaidDrawsNoChart: Spend under its title says nothing paid, no chart of zeros; once
// paid, bars with short dates and an account's counts with their words. spec: MDL-028, SCR-011
func TestRealBrowserSpendWithNothingPaidDrawsNoChart(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText(`{"verdict": "true", "confidence": 0.9}`)
		},
	})
	e := harness.New(t)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/spend")
	b.until("Spend under its title", `[...document.querySelectorAll('[data-main] [data-screen-head] h2')].some((h) => h.innerText.trim() === 'Spend')`)
	b.until("nothing paid said", `[...document.querySelectorAll('[data-stat] [data-empty]')].some((x) => x.innerText.includes('Nothing paid'))`)
	if got := b.eval(`String(!!document.querySelector('[data-main] [data-chart-block]'))`); got != "false" {
		t.Fatalf("no chart of zeros with nothing paid: %s", got)
	}
	b.shot("spend-nothing-paid")

	e.Must("deck.connection_set", map[string]any{"name": "groq", "url": api.URL + "/v1", "key": "k"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "qwen3-fact", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"groq/qwen3-fact"}}, nil)
	e.Project("films", harness.ModelManifest)
	e.WaitState(e.Start("films", "factcheck", map[string]any{"claim": "one"}), "done")
	b.open(b.base + "/?reload=1#/deck/spend")
	b.until("the days paid as bars", barsOf(`[data-main] [data-chart-block]`))
	// The days are the lines of the chart that are no sum of its y axis.
	const ticksOf = `document.querySelector('[data-main] [data-chart-block]').innerText.split('\n').filter((l) => l.trim() && !l.includes('$')).join('|')`
	b.until("the days on the axis", ticksOf+` !== ''`)
	ticks := b.eval(ticksOf)
	if ticks == "" || strings.Contains(ticks, "2026") || strings.Contains(ticks, "/") {
		t.Fatalf("the days say short dates: %q", ticks)
	}
	b.unfold("By account and model")
	b.until("an account's line says its tokens and runs", `[...document.querySelectorAll('[data-main] [data-block]')].some((x) => /tokens · \d+ runs?/.test(x.innerText))`)
	b.shot("spend-paid")
}
