package providers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestFreeModelsFirstAreAChainAsAnAssignment: sleep starts on the free agent model of a connection; refused at its
// limit, the turn goes on on the next model, and while the free one is paused the next sleep starts there.
func TestFreeModelsFirstAreAChainAsAnAssignment(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	llm := harness.NewModels(t, nil).Chat(func(n int, _ harness.ChatRequest) harness.ChatReply {
		if n <= 3 {
			return harness.TextReply("ok")
		}
		return harness.ChatReply{Status: 429, Header: http.Header{"Retry-After": {"3600"}}, Body: `{"error": {"message": "free tier used up"}}`}
	})
	f.StreamText(4, harness.AcpStream(harness.AcpInit, `{"reply": "session/new", "result": {"sessionId": "s-1"}}`, `{"reply": "session/prompt"}`,
		harness.AcpModel, `{"end": "end_turn"}`))
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result { return provider.Result{Text: "slept"} }),
		harness.WithACP(f, llm))
	e.MasterAwake()
	e.Must("deck.model_set", map[string]any{"connection": "acp", "model": "m", "name": "acp", "free": true}, nil)
	provOf := func(id int64) (p struct {
		Provider, State string
		ErrorType       string `json:"error_type"`
	}) {
		e.Must("deck.process_get", map[string]any{"process": id}, &p)
		return p
	}
	var r struct{ Process int64 }
	e.Must("master.sleep", map[string]any{}, &r)
	e.Until("the sleep goes on on the next model", func() bool {
		var n int
		// The process a hand-on started, by the one it follows.
		e.SQLRow(`SELECT count(*) FROM process WHERE follows_id = ? AND state = 'done' AND provider = 'fake'`, r.Process).Scan(&n)
		return n == 1
	})
	if p := provOf(r.Process); p.Provider != "acp" || p.State != "error" || p.ErrorType != "model.limit" {
		t.Fatalf("sleep started on the free model, which refused at its limit: %+v", p)
	}
	e.Must("master.sleep", map[string]any{}, &r)
	e.WaitState(r.Process, "done")
	if p := provOf(r.Process); p.Provider != "fake" {
		t.Fatalf("while the free model is paused sleep starts on the next: %+v", p)
	}
}

// TestAModelsCardShowsItsUseAndSpend: a model's card says its use and spend of the period as spend_list counts them,
// a free model its minute's limit and pause, an unknown price as unknown; its use opens the model's runs.
func TestAModelsCardShowsItsUseAndSpend(t *testing.T) {
	t.Parallel()
	// spec: MDL-049, DMDL-029
	var refuse atomic.Bool
	var reset atomic.Int64
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(_ int, body map[string]any) (int, string, string) {
			if body["model"] == "f:free" && refuse.Load() {
				return 429, "application/json", fmt.Sprintf(`{"error": {"message": "Rate limit exceeded: free-models-per-day", "code": 429,
				  "metadata": {"headers": {"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "%d"}}}}`, reset.Load())
			}
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	e := harness.New(t, harness.WithClock())
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": api.URL + "/v1", "key": "k-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "p", "name": "priced", "kind": "text", "input_usd": 1, "output_usd": 2}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "u", "name": "unpriced", "kind": "text"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "f:free", "name": "free", "kind": "text", "free": true, "tpm": 8000}, nil)
	ask := func(model string) {
		t.Helper()
		if code, out := e.Call("deck.model_call", map[string]any{"model": model, "kind": "text", "prompt": "hi"}); code != 200 {
			t.Fatalf("%s answers: %d %s", model, code, out)
		}
	}
	ask("priced")
	// That call and the self-checks of the models are ten days old: a week does not count them, a month does.
	e.Clock.Add(10 * 24 * time.Hour)
	for _, m := range []string{"free", "free", "priced", "unpriced"} {
		ask(m)
	}
	reset.Store(e.Clock.Now().Add(time.Hour).UnixMilli())
	refuse.Store(true)
	if code, out := e.Call("deck.model_call", map[string]any{"model": "free", "kind": "text", "prompt": "hi"}); code == 200 {
		t.Fatalf("the free model is refused for a limit: %s", out)
	}

	type spent struct {
		Calls, Tokens int64
		SpendUSD      *float64
	}
	journal := func(period string) map[string]spent {
		var rows []struct {
			Provider        string
			Calls, Unpriced int64
			In              int64   `json:"input_tokens"`
			Out             int64   `json:"output_tokens"`
			CostUSD         float64 `json:"cost_usd"`
		}
		e.Must("deck.spend_list", map[string]any{"period": period, "by": "model"}, &rows)
		out := map[string]spent{}
		for _, r := range rows {
			s := spent{Calls: r.Calls, Tokens: r.In + r.Out}
			if r.Unpriced == 0 {
				cost := r.CostUSD
				s.SpendUSD = &cost
			}
			out[r.Provider] = s
		}
		return out
	}
	var listed struct {
		Models []struct {
			Name string
			Use  struct {
				Calls, Tokens int64
				SpendUSD      *float64 `json:"spend_usd"`
				Text          string
			}
		}
	}
	cards := func(picked string, period string) map[string]harness.ListItem {
		extra := map[string]any{}
		if picked != "" {
			extra["params"] = fmt.Sprintf(`{"period": %q}`, picked)
		}
		out := map[string]harness.ListItem{}
		for _, it := range e.AllModels(extra) {
			out[it.Title] = it
		}
		e.Must("deck.models_list", map[string]any{"period": period}, &listed)
		return out
	}
	useButton := func(it harness.ListItem) map[string]any {
		for _, a := range it.Actions {
			if a["screen"] == "schedule" && a["icon"] == "history" && a["label"] != "Runs" {
				return a
			}
		}
		return nil
	}
	for _, c := range []struct{ picked, period, words string }{{"", "week", "7 days:"}, {"30 days", "month", "30 days:"}} {
		got, want := cards(c.picked, c.period), journal(c.period)
		for _, m := range listed.Models {
			w, ok := want[m.Name]
			if !ok {
				continue
			}
			if m.Use.Calls != w.Calls || m.Use.Tokens != w.Tokens || (m.Use.SpendUSD == nil) != (w.SpendUSD == nil) ||
				m.Use.SpendUSD != nil && *m.Use.SpendUSD != *w.SpendUSD {
				t.Fatalf("%s: the use of %s is what spend_list counts: %+v, %+v", c.period, m.Name, m.Use, w)
			}
			b := useButton(got[m.Name])
			if b == nil || b["label"] != m.Use.Text || !strings.HasPrefix(m.Use.Text, c.words) ||
				!strings.Contains(m.Use.Text, fmt.Sprintf("%d calls, %d tokens", w.Calls, w.Tokens)) {
				t.Fatalf("%s: the card of %s presses on its use and spend: %+v %q", c.period, m.Name, b, m.Use.Text)
			}
		}
		if want["priced"].Calls == 0 || want["free"].Calls != 2 {
			t.Fatalf("%s: the calls of the period are counted: %+v", c.period, want)
		}
		if c.period == "week" && want["priced"].Calls != 1 || c.period == "month" && want["priced"].Calls < 2 {
			t.Fatalf("%s: the period picked bounds the calls: %+v", c.period, want["priced"])
		}
	}

	got := cards("", "week")
	priced, unpriced, free := useButton(got["priced"]), useButton(got["unpriced"]), useButton(got["free"])
	if l := fmt.Sprint(unpriced["label"]); !strings.HasSuffix(l, "spend unknown") || strings.Contains(l, "$") {
		t.Fatalf("an unknown price says unknown, not zero: %q", l)
	}
	if l := fmt.Sprint(priced["label"]); !strings.Contains(l, "$0.") {
		t.Fatalf("a priced model says what it spent: %q", l)
	}
	if l := fmt.Sprint(free["label"]); !strings.HasSuffix(l, ", $0.00") {
		t.Fatalf("a free model spent nothing: %q", l)
	}
	if txt := got["free"].Text; !strings.Contains(txt, "8000 tokens a minute") || !strings.Contains(txt, "quota unknown") ||
		!strings.Contains(txt, "paused for a limit till ") {
		t.Fatalf("a free model's card says its minute's limit, its use against it and its pause with the reset: %q", txt)
	}
	if strings.Contains(got["priced"].Text, "tokens a minute") {
		t.Fatalf("a paid model has no limits on its card: %q", got["priced"].Text)
	}
	params, _ := priced["params"].(map[string]any)
	if params["tab"] != "Runs" || params["model"] != "p" || params["period"] != "7 days" {
		t.Fatalf("the press on the use opens the runs of the model over the period: %+v", priced)
	}
}
