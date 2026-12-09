package owner

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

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
	heads := map[string]string{}
	for _, it := range items {
		heads[it.Title] = it.Group
	}
	if heads["claude-code"] != login.Title+" · "+login.Limit || heads["glm"] != "Z work" {
		t.Fatalf("Spend lists the models under their accounts, each with its limits: %+v", items)
	}
}
