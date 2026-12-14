package owner

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// quotaStream is an answered turn of Claude Code whose rate_limit_event says 62 % of its five hours used.
func quotaStream(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(harness.Testdata("claude/ok.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	ls := strings.Split(strings.TrimSpace(string(b)), "\n")
	ls[2] = `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1790379000,"rateLimitType":"five_hour",` +
		`"unifiedWindows":{"five_hour":{"utilization":0.62,"resetsAt":1790379000}}},"session_id":"{{session}}"}`
	return strings.Join(ls, "\n") + "\n"
}

// TestSpendShowsEachAccountWithItsLimit: spec: MDL-028, DMDL-017. Spend groups the models by the account they spend
// on, each account with the line of its limits as its card shows it, and the work of Deki and the master is one row.
func TestSpendShowsEachAccountWithItsLimit(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText(`{"answer": "yes"}`)
		},
	})
	c := harness.NewCLI(t)
	c.StreamText(1, quotaStream(t))
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, call *harness.Call) provider.Result {
		out, bad := call.Tool(ctx, "model_call", map[string]any{"model": "glm", "kind": "text", "prompt": "hi"})
		return provider.Result{Text: fmt.Sprintf("%v %s", bad, out)}
	}), harness.WithCLI(c))
	e.Must("deck.connection_set", map[string]any{"name": "zai", "api": "openai", "url": api.URL + "/v1", "key": "k"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "zai", "model": "glm-5", "name": "glm", "kind": "text", "free": true}, nil)
	e.Must("deck.account_rename", map[string]any{"name": "zai", "title": "Z work"}, nil)
	e.Project("plain", harness.OnLogin(harness.PlainManifest))
	e.UseModels("plain.work", "claude-code")
	e.UseModels("master.reply", "fake")
	if got := e.WaitState(e.Start("plain", "work", nil), "done", "error"); got.State != "done" {
		t.Fatalf("the turn on the login is done: %+v", got)
	}
	e.Must("deck.model_call", map[string]any{"model": "glm", "kind": "text", "prompt": "hi"}, nil)
	topic := e.Say(0, "Ask the model")
	if said := e.MasterSaid(topic, 1)[0].Text; !strings.HasPrefix(said, "false") {
		t.Fatalf("the master calls the model: %s", said)
	}

	var models struct{ Accounts []provider.Account }
	e.Must("deck.models_list", nil, &models)
	card := map[string]provider.Account{}
	for _, a := range models.Accounts {
		card[a.Name] = a
	}
	login := card["claude-code"]
	if !strings.Contains(login.Limit, "62 percent used") || card["zai"].Title != "Z work" {
		t.Fatalf("the cards hold the limit of the login and the account's title: %+v", models.Accounts)
	}
	var rows []struct {
		Provider, Account, Limit string
	}
	e.Must("deck.spend_days_list", map[string]any{"by": "provider"}, &rows)
	of := map[string]string{}
	for _, r := range rows {
		of[r.Provider] = r.Account + " | " + r.Limit
	}
	if of["claude-code"] != login.Title+" | "+login.Limit || of["glm"] != "Z work | " {
		t.Fatalf("each model says its account with the line of its limits as its card shows it: %+v", rows)
	}

	var projects []struct {
		Project, Title string
		Calls          int64
	}
	e.Must("deck.spend_days_list", map[string]any{"by": "project"}, &projects)
	deki := 0
	for _, p := range projects {
		if p.Project == "master" || p.Project == "" && (p.Title != "Deki" || p.Calls != 2) {
			t.Fatalf("the work of deck and the master is one row, Deki: %+v", projects)
		}
		if p.Project == "" {
			deki++
		}
	}
	if deki != 1 {
		t.Fatalf("Deki has its row: %+v", projects)
	}

	items := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "spend", "By account and model", nil)["items"])
	heads, titles := map[string]string{}, map[string]string{}
	for _, it := range items {
		heads[it.Logo], titles[it.Logo] = it.Group, it.Title
	}
	if heads["claude-code"] != login.Title+" · "+login.Limit || heads["glm"] != "Z work" || titles["claude-code"] != "Claude Code" || titles["glm"] != "Z work · glm" {
		t.Fatalf("Spend lists the models under their accounts, each with its limits: %+v", items)
	}
}

// TestSpendReadsTheTotalsOfThePeriodFirst: spec: MDL-028, DSCR-028. Spend has no side: the period stands on top, the
// totals of that period follow it, and a call older than the period is left out of what is paid.
func TestSpendReadsTheTotalsOfThePeriodFirst(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText(`{"answer": "yes"}`)
		},
	})
	e := harness.New(t, harness.WithClock())
	e.Must("deck.connection_set", map[string]any{"name": "groq", "url": api.URL + "/v1", "key": "k"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "qwen3", "name": "qwen", "kind": "text", "call_usd": 0.25}, nil)
	call := func() {
		e.Must("deck.model_call", map[string]any{"model": "qwen", "kind": "text", "prompt": "hi"}, nil)
	}
	call()
	e.Clock.Add(10 * 24 * time.Hour)
	call()

	v := e.View("", "spend", nil)
	if len(v.Side) != 0 || len(v.Dialogs()) != 0 || len(v.Blocks) < 3 {
		t.Fatalf("spend has no side and no dialog: %+v %+v", v.Side, v.Blocks)
	}
	if v.Blocks[0].Kind != "filter" || v.Blocks[1].Title != "Paid" || v.Blocks[2].Title != "Covered by subscriptions, about" {
		t.Fatalf("the period stands on top, the totals right after it: %+v", v.Blocks[:3])
	}
	for period, want := range map[string]string{"7 days": "0.25", "30 days": "0.5"} {
		got := string(e.ScreenBlock("", "spend", "Paid", map[string]any{"params": `{"period": "` + period + `"}`})["value"])
		if got != want {
			t.Fatalf("what is paid follows the period %s, a call 10 days old in 30 days only: %s, want %s", period, got, want)
		}
	}
}
