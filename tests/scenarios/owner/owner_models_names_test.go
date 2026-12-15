package owner

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// shownTexts are the texts of a block's data the owner reads, leaving out the values buttons send and the words of
// marks.
func shownTexts(raw any) []string {
	var out []string
	switch v := raw.(type) {
	case string:
		out = append(out, v)
	case []any:
		for _, x := range v {
			out = append(out, shownTexts(x)...)
		}
	case map[string]any:
		for k, x := range v {
			if !slices.Contains([]string{"id", "logo", "logos", "params", "options", "value_of", "screen", "command", "input"}, k) {
				out = append(out, shownTexts(x)...)
			}
		}
	}
	return out
}

// readTexts are the texts of every block of a read screen the owner reads.
func readTexts(t *testing.T, v *harness.View) []string {
	t.Helper()
	var out []string
	for _, b := range v.All() {
		for k, raw := range b.Data {
			if k == "value" && b.Kind != "stat" {
				continue
			}
			var x any
			if err := json.Unmarshal(raw, &x); err != nil {
				t.Fatal(err)
			}
			out = append(out, shownTexts(x)...)
		}
	}
	return out
}

// TestTheModelsSettingsNameAccountsNotIds: spec: MDL-045, MDL-028, SCR-034. Spend and the pickers name the login by its
// account and its plan a subscription; a service is titled by what it does; Deki and a model's places a line each.
func TestTheModelsSettingsNameAccountsNotIds(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	e := harness.ClockCLIEnv(t, c)
	id := e.Run(e.Project("plain", harness.OnLogin(harness.Declared(harness.PlainManifest))), "work")
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("the turn runs: %+v", got)
	}

	spend := readTexts(t, e.View("", "spend", nil))
	if len(spend) == 0 || !slices.ContainsFunc(spend, func(s string) bool { return strings.Contains(s, "Claude Code") }) {
		t.Fatalf("Spend names the login by its account: %q", spend)
	}
	for _, s := range spend {
		if strings.Contains(s, "claude-code") {
			t.Fatalf("Spend shows the id of the login: %q in %q", s, spend)
		}
	}

	var list struct {
		Models []struct{ Name, Label, Provider, Account, Details string }
		Work   []struct {
			Project       string
			ProjectTitle  string `json:"project_title"`
			Choices       []string
			ChoiceGroups  []string          `json:"choice_groups"`
			ChoiceOptions []provider.Option `json:"choice_options"`
		}
	}
	e.Must("deck.models_list", nil, &list)
	works := 0
	for _, w := range list.Work {
		i := slices.Index(w.Choices, "claude-code")
		if i < 0 {
			continue
		}
		works++
		if w.ChoiceGroups[i] != "Claude Code · subscription" || w.ChoiceOptions[i].Label != "Claude Code" {
			t.Fatalf("a picker names the login and its plan a subscription: %+v", w)
		}
		if w.Project == "master" && w.ProjectTitle != "Deki" {
			t.Fatalf("the master's work names Deki: %+v", w)
		}
	}
	if works == 0 {
		t.Fatalf("the works pick the login: %+v", list.Work)
	}
	var topics struct{ Options []provider.Option }
	e.Must("deck.chat_topics_list", map[string]any{}, &topics)
	if !slices.Contains(topics.Options, provider.Option{Value: "claude-code", Label: "Claude Code"}) {
		t.Fatalf("the chat's picker names the login by its account: %+v", topics.Options)
	}
	fallbacks := e.Read("", "settings", map[string]any{"tab": "Models", "dialog": "assign"})
	for _, s := range readTexts(t, fallbacks) {
		if strings.Contains(s, "claude-code") || strings.Contains(s, "subscriptions") {
			t.Fatalf("the Fallbacks picker groups by the account's name: %q", s)
		}
	}

	accounts := map[string]harness.ListItem{}
	for _, it := range harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Models, where they come from", nil)["items"]) {
		accounts[it.Title] = it
	}
	if accounts["Search the web"].Details != "searxng" || accounts["Speech to text"].Details != "whisper" || accounts["Claude Code"].Title == "" {
		t.Fatalf("services are titled by what they do, their program under details: %+v", accounts)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "widget", "models": []string{"quiet"}}, nil)
	for _, m := range e.AllModels(nil) {
		if m.Title != "quiet" {
			continue
		}
		if !strings.Contains(m.Details, "Deki · Look into an error\n") || strings.Contains(m.Details, "master") || strings.Contains(m.Details, ";") {
			t.Fatalf("a model's details list its places a line each, naming Deki: %q", m.Details)
		}
		return
	}
	t.Fatalf("All models shows the agent: %+v", e.AllModels(nil))
}

// TestNothingWaitingDrawsNoWaitingBlock: spec: SCR-031, MDL-045. An empty "Waiting for you" has no word of its own, so
// the client draws none, and a key no model has used says it is not checked yet.
func TestNothingWaitingDrawsNoWaitingBlock(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": "https://api.groq.com/openai/v1", "key": "gsk-1"}, nil)
	waits := e.SettingsBlock("Waiting for you", nil)
	if s := harness.BlockData[string](t, waits["state"]); s != "empty" || waits["empty"] != nil {
		t.Fatalf("an empty Waiting for you has no word of its own, so the client draws none: %s %s", s, waits["empty"])
	}
	for _, it := range harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Models, where they come from", nil)["items"]) {
		if it.Title == "groq" {
			if !strings.HasPrefix(it.Text, "Not checked yet") {
				t.Fatalf("a key no model has used is not checked yet: %+v", it)
			}
			return
		}
	}
	t.Fatal("the key is an account")
}

// TestDecksHealthKeepsAFailingModuleAfterReadAll: spec: SCR-031, SCR-023. After read all deck's Health still shows the
// module whose run failed by its title, no "Everything works" beside it; Deki is no card of Settings → Modules.
func TestDecksHealthKeepsAFailingModuleAfterReadAll(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the news site is down")
	}))
	p := e.Project("news", harness.ManifestWith(harness.PlainManifest, `"title": "News fetcher"`))
	e.WaitState(e.Run(p, "work"), "error")
	e.Must("deck.feed_mark_read", map[string]any{"all": true}, nil)
	if fails := e.FailedRuns(); len(fails) != 0 {
		t.Fatalf("read all closed the failure: %+v", fails)
	}

	health := e.View("", "settings", map[string]any{"tab": "Health"})
	failing := health.Find("Modules failing now")
	if failing == nil {
		t.Fatal("deck's Health has the modules failing now")
	}
	items := failing.Items()
	if len(items) != 1 || items[0].Title != "News fetcher" || items[0].Tone != "error" || !strings.Contains(items[0].Details, "the news site is down") {
		t.Fatalf("the module whose last run failed shows by its title as failing now: %+v", items)
	}
	for _, s := range readTexts(t, health) {
		if strings.Contains(s, "Everything works") {
			t.Fatalf("Everything works stands beside a failing module: %q", s)
		}
	}

	var rows []struct{ Subject, Status, Title string }
	e.Must("deck.health_list", map[string]any{"project": "news"}, &rows)
	if !slices.ContainsFunc(rows, func(r struct{ Subject, Status, Title string }) bool {
		return r.Subject == "run:news" && r.Status == "error" && r.Title == "News fetcher"
	}) || slices.ContainsFunc(rows, func(r struct{ Subject, Status, Title string }) bool { return r.Subject == "project:news" }) {
		t.Fatalf("health lists the module's last run failing by a subject of its own, not its manifest's: %+v", rows)
	}

	for _, it := range e.View("", "settings", map[string]any{"tab": "Modules"}).Find("Modules").Items() {
		if it.Title == "master" || it.Title == "Deki" {
			t.Fatalf("Deki is no card of Settings → Modules: %+v", it)
		}
	}
}
