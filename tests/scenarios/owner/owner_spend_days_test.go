package owner

import (
	"encoding/json"
	"testing"

	"deck2/tests/harness"
)

// TestSpendBarsKeepTheDaysWithoutSpending: Spend's chart draws every day of the period, those that paid nothing as
// zeros, and stays empty while the period paid nothing. spec: SCR-042, MDL-028
func TestSpendBarsKeepTheDaysWithoutSpending(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText(`{"verdict": "true", "confidence": 0.9}`)
		},
	})
	e := harness.New(t)
	week := map[string]any{"params": `{"period": "7 days"}`}
	if d := e.ScreenBlock("", "spend", "Paid by day", week); string(d["state"]) != `"empty"` || d["value"] != nil {
		t.Fatalf("with nothing paid the chart is empty: %v", d)
	}
	e.Must("deck.connection_set", map[string]any{"name": "groq", "url": api.URL + "/v1", "key": "k"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "qwen3-fact", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"groq/qwen3-fact"}}, nil)
	e.Project("films", harness.ModelManifest)
	e.WaitState(e.Start("films", "factcheck", map[string]any{"claim": "one"}), "done")

	var chart struct {
		X      []string
		Series []struct{ Values []*float64 }
	}
	_ = json.Unmarshal(e.ScreenBlock("", "spend", "Paid by day", week)["value"], &chart)
	paid, zeros := 0, 0
	if len(chart.Series) == 1 {
		for _, v := range chart.Series[0].Values {
			switch {
			case v != nil && *v > 0:
				paid++
			case v != nil:
				zeros++
			}
		}
	}
	if len(chart.X) != 7 || paid != 1 || zeros != 6 {
		t.Fatalf("the bars are the seven days, the day that paid and six of nothing: %+v", chart)
	}
}
