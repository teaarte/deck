package providers

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestASumUnderADollarReadsTheSameEverywhere: spec: MDL-028. A paid call reads one sum on the model's card, in the
// spend of its module, in the module's report and in Today, in either language: cents from a cent up, as the client.
func TestASumUnderADollarReadsTheSameEverywhere(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		cost float64
		sum  string
	}{{0.004, "$0.004"}, {0.4321, "$0.43"}, {0.9999996, "$1.00"}} {
		t.Run(c.sum, func(t *testing.T) {
			t.Parallel()
			api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
				"/api/v1/chat/completions": func(int, map[string]any) (int, string, string) {
					return 200, "application/json", harness.PictureAnswer(c.cost)
				},
			})
			e := harness.New(t)
			e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or-real"}, nil)
			e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/gemini-3.1-flash-lite-image", "kind": "image", "name": "painter", "call_usd": 0.04}, nil)
			e.Project("films", harness.Declared(harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["openrouter"], "why": "calls models"}]`)))
			e.SaveScript("films", "scripts/main.py", modelScript)
			got := e.WaitState(e.Start("films", "media", map[string]any{"key": "openrouter/chat/completions", "other": picture}), "done", "error")
			var out map[string]any
			if got.State != "done" || json.Unmarshal(got.Result, &out) != nil || out["status"] != 200.0 {
				t.Fatalf("the script called the model: %+v", got)
			}
			sum := c.sum

			var models struct {
				Models []struct {
					Name string
					Use  *struct{ Text string }
				}
			}
			e.Must("deck.models_list", map[string]any{"period": "day"}, &models)
			card := ""
			for _, m := range models.Models {
				if m.Name == "painter" && m.Use != nil {
					card = m.Use.Text
				}
			}
			if !strings.HasSuffix(card, ", "+sum) {
				t.Fatalf("the model's card says the sum: %q", card)
			}

			var days []struct{ Project, Models string }
			e.Must("deck.spend_days_list", map[string]any{"by": "project", "days": 1}, &days)
			spend := ""
			for _, d := range days {
				if d.Project == "films" {
					spend = d.Models
				}
			}
			if !strings.HasPrefix(spend, "painter — "+sum+" · ") {
				t.Fatalf("the spend of the module says the sum: %+v", days)
			}

			var report []struct{ Right, Counted string }
			e.Must("deck.project_report", map[string]any{"project": "films", "days": 1}, &report)
			counted := ""
			for _, r := range report {
				if r.Right == "money" {
					counted = r.Counted
				}
			}
			if !strings.HasSuffix(counted, " · "+sum) {
				t.Fatalf("the module's report says the sum: %+v", report)
			}

			for _, lang := range []string{"", "ru"} {
				var lines []struct{ Kind, Title string }
				e.Must("deck.today_get", map[string]any{"lang": lang}, &lines)
				title := ""
				for _, l := range lines {
					if l.Kind == "spent" {
						title = l.Title
					}
				}
				if !strings.HasSuffix(title, ": "+sum) || lang == "ru" && strings.HasPrefix(title, "Spent") {
					t.Fatalf("Today says the sum in %q: %q", lang, title)
				}
			}
		})
	}
}
