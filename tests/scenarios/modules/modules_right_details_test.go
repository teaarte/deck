package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/gateway"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/words"
	"deck2/tests/harness"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// rightDetail is a row of deck.right_details_list.
type rightDetail struct {
	Right, Who, Subject, Says, Why string
	Data, To, Went, Stops          []string
	RunUSD                         float64 `json:"run_usd"`
	Cap, Budget, Free              string
	Spent                          *struct {
		Today, Month float64
		Text         string
	}
	Models []struct {
		Name string
		Free bool
	}
	AllFree bool `json:"all_free"`
}

func detailsOf(e *harness.Env, in map[string]any) map[string]rightDetail {
	var rows []rightDetail
	e.Must("deck.right_details_list", in, &rows)
	out := map[string]rightDetail{}
	for _, r := range rows {
		out[r.Subject] = r
	}
	return out
}

// TestANetworkRightSaysItsSitesDataAndWhatANoStops: spec: GATE-042, DGATE-029. * reads as any site, the why comes from
// the module's i18n, with the data that may go out, the host its script reached and the script a no stops.
func TestANetworkRightSaysItsSitesDataAndWhatANoStops(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	host := strings.TrimPrefix(svc.URL, "http://")
	e := harness.New(t)
	e.Project("reach", harness.ScriptManifest("go", "", fmt.Sprintf(`, "rights": [{"right": "network", "what": ["*", %q], "why": "reads the news"}],
  "i18n": {"ru": {"reads the news": "(ru) reads the news", "Run": "(ru) Run"}}`, host)))
	e.SaveScript("reach", "scripts/main.py", harness.PythonLib+`
print(json.dumps({"got": fetch("`+svc.URL+`/a")}))
`)
	if p := e.WaitState(e.Start("reach", "go", nil), "done", "error"); p.State != "done" || !strings.Contains(string(p.Result), "200") {
		t.Fatalf("the script reaches its host: %+v %+v", p, e.Fault(p.ID))
	}
	e.Until("the door's line of the run", func() bool {
		var calls []struct{ Subject string }
		e.Must("deck.calls_list", map[string]any{"project": "reach", "outcome": "reached"}, &calls)
		return len(calls) > 0
	})
	// Newer lines of the journal that reach no site, more than went looks through, seeded.
	e.SQL(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 300)
	  INSERT INTO tool_call (workspace_id, project_id, tool, need, outcome, subject)
	  SELECT p.workspace_id, p.id, 'reach.go', 'send', 'done', 'go' FROM n, project p WHERE p.name = 'reach'`)
	got := detailsOf(e, map[string]any{"project": "reach", "right": "network"})
	star, one := got["*"], got[host]
	if !strings.Contains(star.Says, "any site") || strings.Contains(star.Says, "*") || star.Who != "programs" || star.Why != "reads the news" {
		t.Fatalf("a network on * says any site, never the sign: %+v", star)
	}
	// * covers names, not the address the test's service has.
	for _, r := range []rightDetail{star, one} {
		if !slices.Contains(r.Data, "items") || !slices.Equal(r.Stops, []string{"Run"}) || r.Subject == host && !slices.Equal(r.Went, []string{host}) {
			t.Fatalf("the details name the host reached, the collection that may go out and the script a no stops: %+v", r)
		}
	}
	ru := detailsOf(e, map[string]any{"project": "reach", "right": "network", "subject": "*", "lang": "ru"})
	if r := ru["*"]; len(ru) != 1 || r.Why != "(ru) reads the news" || !strings.Contains(r.Says, words.In("ru")["any site"]) || !slices.Equal(r.Stops, []string{"(ru) Run"}) {
		t.Fatalf("the why and the titles come in the owner's language from the module's i18n: %+v", ru)
	}
	e.Refused("deck.right_details_list", map[string]any{"project": "reach", "right": "money"}, 404, "declares no right money")
}

// TestAMoneyRightSaysItsCapSpendAndModels: spec: GATE-042, DGATE-029. Money says its cap, the spend of today and the
// month, the models on its role each free or paid, all free, and the daily budget; only the owner reads it.
func TestAMoneyRightSaysItsCapSpendAndModels(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var tools []string
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText(`{"verdict": "false", "confidence": 0.9}`)
		},
	})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if res, err := c.Session.ListTools(ctx, &mcp.ListToolsParams{}); err == nil {
			mu.Lock()
			for _, tl := range res.Tools {
				tools = append(tools, tl.Name)
			}
			mu.Unlock()
		}
		return provider.Result{Text: "ok"}
	}))
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": api.URL + "/v1", "key": "gsk-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "fact-model", "kind": "text", "input_usd": 0.5, "output_usd": 1}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"groq/fact-model"}}, nil)
	films := e.Project("films", harness.Declared(strings.Replace(harness.ModelManifest, `"why": "its commands are models"}`,
		`"why": "its commands are models", "run_usd": 0.5}`, 1)))
	if got := e.WaitState(e.Start("films", "factcheck", map[string]any{"claim": "Snails beat knights"}), "done", "error"); got.State != "done" {
		t.Fatalf("the model command ran: %+v %+v", got, e.Fault(got.ID))
	}
	text := detailsOf(e, map[string]any{"project": "films", "right": "money", "subject": "@text"})["@text"]
	if text.RunUSD != 0.5 || !strings.Contains(text.Cap, "$0.50") || text.Spent == nil || text.Spent.Today <= 0 || text.Spent.Month < text.Spent.Today ||
		len(text.Models) != 1 || text.Models[0].Name != "groq/fact-model" || text.Models[0].Free || text.AllFree || text.Free != "" ||
		!slices.Contains(text.Stops, "Fact check") || text.Budget != "" {
		t.Fatalf("a money right says its cap, the paid call of today and of the month and the paid model on its role: %+v", text)
	}
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "fact-model", "kind": "text", "free": true}, nil)
	e.Must("deck.setting_set", map[string]any{"name": "budget_usd", "value": "2", "project": "films"}, nil)
	text = detailsOf(e, map[string]any{"project": "films", "right": "money", "subject": "@text"})["@text"]
	if !text.AllFree || len(text.Models) != 1 || !text.Models[0].Free || !strings.Contains(text.Free, "Nothing is spent") || !strings.Contains(text.Budget, "$2.00") {
		t.Fatalf("with only free models the right says nothing is spent, and the daily budget once set: %+v", text)
	}

	for _, who := range []registry.Actor{{Kind: registry.Master, Workspace: 1}, {Kind: registry.Agent, Workspace: 1, ProjectID: films}} {
		_, err := e.App.Gateway.Call(t.Context(), gateway.Call{Who: who, Command: "deck.right_details_list", Input: json.RawMessage(`{"project": "films", "right": "money"}`)})
		if err == nil {
			t.Fatalf("only the owner reads the details of a right, not %v", who.Kind)
		}
	}
	e.MasterSaid(e.Say(0, "hello"), 1)
	mu.Lock()
	defer mu.Unlock()
	if len(tools) == 0 || slices.ContainsFunc(tools, func(n string) bool { return strings.Contains(n, "right_details_list") }) {
		t.Fatalf("the master's tools leave the details of rights out: %v", tools)
	}
}
