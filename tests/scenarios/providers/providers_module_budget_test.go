package providers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// spender is a fake agent whose turn of work reports 1100 tokens and asks the owner a color; its resume hands in
// the color, and a note is done at once.
func spender(ctx context.Context, c *harness.Call) provider.Result {
	switch {
	case c.Command() == "note":
		return harness.Ok(ctx, c)
	case c.Req.Resume:
		return provider.Result{Structured: json.RawMessage(`{"color": "red"}`)}
	}
	c.Req.OnUsage(provider.Usage{RequestModel: "big", Model: "big", Input: 800, Output: 300})
	c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{
		{"question": "Which color?", "options": []map[string]any{{"label": "red"}, {"label": "blue"}}}}})
	return provider.Result{Text: "asked"}
}

// overBudget runs the work of paint, a module of a daily budget of 1000 tokens, until its answered turn waits for
// the budget; the workspace's day is Tokyo's.
func overBudget(t *testing.T, e *harness.Env, paint int64) int64 {
	t.Helper()
	id := e.Run(paint, "work")
	if got := e.PassState(id, "waiting:answer", "done", "error"); got.State != "waiting:answer" {
		t.Fatalf("the work asks the owner: %+v %+v %v", got, e.Fault(id), e.Asks())
	}
	e.Answer(e.WaitAsk().ID, "red")
	if got := e.WaitState(id, "waiting:limit", "done", "error"); got.State != "waiting:limit" || got.Wait.On != "daily budget" {
		t.Fatalf("the turn after the budget is spent waits for it: %+v", got)
	}
	return id
}

func budgetEnv(t *testing.T) (*harness.Env, int64, *time.Location) {
	// The question waits a moment of deck's clock in the turn, so the answer comes to a resume.
	quick := harness.WithConfig(func(c *app.Config) { c.QuestionWait = 100 * time.Millisecond })
	e := harness.New(t, harness.WithAgent(spender), harness.WithClock(), quick)
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	e.Must("deck.setting_set", map[string]any{"name": "time_zone", "value": "Asia/Tokyo"}, nil)
	paint := e.Project("paint", harness.ColorManifest)
	e.Must("deck.setting_set", map[string]any{"name": "budget_tokens", "value": "1000", "project": "paint"}, nil)
	return e, paint, tokyo
}

// TestAModuleOverItsDailyTokensWaitsUntilMidnight: spec: MDL-051. Past its tokens a module's next turn waits for the
// workspace's next midnight while another module's runs, then goes on in the same session.
func TestAModuleOverItsDailyTokensWaitsUntilMidnight(t *testing.T) {
	t.Parallel()
	e, paint, tokyo := budgetEnv(t)
	e.Refused("deck.setting_set", map[string]any{"name": "budget_tokens", "value": "1000"}, 422, "daily budget of a module")
	var views []struct{ Name string }
	e.Must("deck.settings_list", map[string]any{}, &views)
	for _, v := range views {
		if strings.HasPrefix(v.Name, "budget_") {
			t.Fatalf("a budget is not a setting of the workspace: %+v", views)
		}
	}
	id := overBudget(t, e, paint)
	now := e.Clock.Now().In(tokyo)
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, tokyo)
	if until, err := time.Parse(time.RFC3339, e.Proc(id).Wait.Until); err != nil || !until.Equal(midnight) {
		t.Fatalf("the wait ends at the next midnight in Tokyo, %v: %q", midnight, e.Proc(id).Wait.Until)
	}

	e.Project("quiet", harness.TestManifest([]string{harness.AgentCommand("note", "")}, nil))
	if got := e.WaitState(e.Start("quiet", "note", nil), "done", "error"); got.State != "done" {
		t.Fatalf("another module's turn runs: %+v", got)
	}
	e.Tick()
	if got := e.Proc(id); got.State != "waiting:limit" {
		t.Fatalf("the module's turn waits until midnight: %+v", got)
	}

	e.Clock.Add(midnight.Sub(now) + time.Minute)
	e.Tick()
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("past midnight the turn goes on: %+v %+v", got, e.Fault(id))
	}
	calls := e.Fake.Calls()
	first, last := calls[0], calls[len(calls)-1]
	if !last.Resume || last.SessionID == "" || last.SessionID != first.SessionID {
		t.Fatalf("the same session goes on: first %q, last %q resume %v", first.SessionID, last.SessionID, last.Resume)
	}
}

// TestADollarBudgetCountsOnlyPaidCalls: spec: MDL-051. Subscription calls leave budget_usd unspent; past it a script's
// next call is refused as a limit naming its end, the model's health untouched.
func TestADollarBudgetCountsOnlyPaidCalls(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.PictureAnswer(0.6)
		},
	})
	e := harness.New(t)
	for _, c := range []struct {
		connection, name string
		subscription     bool
	}{{"openrouter", "painter", false}, {"plan", "planned", true}} {
		e.Must("deck.connection_set", map[string]any{"name": c.connection, "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or-" + c.connection}, nil)
		e.Must("deck.model_set", map[string]any{"connection": c.connection, "model": "google/gemini-3.1-flash-lite-image", "kind": "image",
			"name": c.name, "subscription": c.subscription}, nil)
	}
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "",
		`, "rights": [{"right": "money", "what": ["openrouter", "plan"], "why": "calls models"}]`)))
	e.SaveScript("films", "scripts/main.py", modelScript)
	e.Must("deck.setting_set", map[string]any{"name": "budget_usd", "value": "1", "project": "films"}, nil)
	call := func(connection string) map[string]any {
		t.Helper()
		got := e.WaitState(e.Start("films", "media", map[string]any{"key": connection + "/chat/completions", "other": picture}), "done", "error")
		var out map[string]any
		if got.State != "done" || json.Unmarshal(got.Result, &out) != nil {
			t.Fatalf("the script ran: %+v %+v", got, e.Fault(got.ID))
		}
		return out
	}
	for range 3 {
		if out := call("plan"); out["status"] != 200.0 {
			t.Fatalf("calls on a subscription spend no dollars of the budget: %+v", out)
		}
	}
	for range 2 {
		if out := call("openrouter"); out["status"] != 200.0 {
			t.Fatalf("a paid call under the budget goes: %+v", out)
		}
	}
	out := call("openrouter")
	if answer := out["answer"].(string); out["status"] != 429.0 || !strings.Contains(answer, "films spent its daily budget of $1.00") ||
		!strings.Contains(answer, "wait until ") {
		t.Fatalf("the call past the budget is refused as a limit naming its end: %+v", out)
	}
	for _, subject := range []string{"model:painter", "limit:openrouter"} {
		if h := e.HealthRowOf(subject); h != nil && h["status"] != "ok" {
			t.Fatalf("the module's budget leaves the model's health alone: %s %v", subject, h)
		}
	}
	if s := statuses(e); s["painter"] == "paused" {
		t.Fatalf("the model is not paused by a module's budget: %v", s)
	}
}

// TestAnUnpricedPaidCallSpendsADollarBudget: spec: MDL-051. A paid call deck has no price for spends budget_usd, so the
// next call is refused; each Add for today lets one more such call go.
func TestAnUnpricedPaidCallSpendsADollarBudget(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.TextReply("done").Body
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "custom", "api": "openai", "url": api.URL + "/v1", "key": "sk-or-custom"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "custom", "model": "house-model", "name": "house"}, nil)
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "",
		`, "rights": [{"right": "money", "what": ["custom"], "why": "calls models"}]`)))
	e.SaveScript("films", "scripts/main.py", modelScript)
	e.Must("deck.setting_set", map[string]any{"name": "budget_usd", "value": "100", "project": "films"}, nil)
	call := func() map[string]any {
		t.Helper()
		body := `{"model": "house-model", "messages": [{"role": "user", "content": "hi"}]}`
		got := e.WaitState(e.Start("films", "media", map[string]any{"key": "custom/chat/completions", "other": body}), "done", "error")
		var out map[string]any
		if got.State != "done" || json.Unmarshal(got.Result, &out) != nil {
			t.Fatalf("the script ran: %+v %+v", got, e.Fault(got.ID))
		}
		return out
	}
	if out := call(); out["status"] != 200.0 {
		t.Fatalf("the first call goes: %+v", out)
	}
	out := call()
	if answer, _ := out["answer"].(string); out["status"] != 429.0 || !strings.Contains(answer, "films spent its daily budget of $100.00") {
		t.Fatalf("the call after an unpriced paid one is refused as past the budget: %+v", out)
	}
	e.Must("deck.budget_add", map[string]any{"project": "films"}, nil)
	if out := call(); out["status"] != 200.0 {
		t.Fatalf("after Add for today one more unpriced call goes: %+v", out)
	}
	if out := call(); out["status"] != 429.0 {
		t.Fatalf("the unpriced call past the addition is refused: %+v", out)
	}
}

// TestAddForTodayLetsAModuleGoOn: spec: MDL-051. Today's attention has the module over its budget with Add for
// today; the press wakes its held turn and the row leaves, and spending as much again holds it again.
func TestAddForTodayLetsAModuleGoOn(t *testing.T) {
	t.Parallel()
	e, paint, _ := budgetEnv(t)
	id := overBudget(t, e, paint)
	row := func() map[string]any {
		var a struct{ Items []map[string]any }
		e.Must("deck.attention_get", nil, &a)
		for _, it := range a.Items {
			if it["project"] == "paint" && it["state"] == "paused" {
				return it
			}
		}
		return nil
	}
	it := row()
	open, _ := it["open"].(map[string]any)
	if it == nil || !strings.Contains(it["line"].(string), "paint spent its daily budget") || open["command"] != "deck.budget_add" {
		t.Fatalf("Today has the module that spent its budget with Add for today: %+v", it)
	}
	e.Must("deck.budget_add", map[string]any{"project": "paint"}, nil)
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("Add for today wakes the held turn: %+v %+v", got, e.Fault(id))
	}
	if it := row(); it != nil {
		t.Fatalf("the row leaves once the module may spend again: %+v", it)
	}
	overBudget(t, e, paint)
	if row() == nil {
		t.Fatalf("spending the added budget holds the module again")
	}
}

// TestABudgetIsANumberAboveZero: spec: MDL-051. A budget not finite or not above 0 is refused, so none stored never
// holds.
func TestABudgetIsANumberAboveZero(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("paint", harness.ColorManifest)
	for _, c := range []struct{ name, value string }{{"budget_usd", "NaN"}, {"budget_usd", "Inf"}, {"budget_usd", "-Inf"},
		{"budget_usd", "-1"}, {"budget_tokens", "NaN"}, {"budget_tokens", "-5"}} {
		e.Refused("deck.setting_set", map[string]any{"name": c.name, "value": c.value, "project": "paint"}, 422, c.name)
	}
	e.Must("deck.setting_set", map[string]any{"name": "budget_usd", "value": "2.5", "project": "paint"}, nil)
}
