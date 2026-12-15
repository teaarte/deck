package providers

import (
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheNameTheOwnerGaveShowsWhereverTheAccountShows: a login the owner renamed reads by that name in the choices of
// models_list, a work row, a chain of fallbacks and a refusal, and its connection's name is in none of them.
func TestTheNameTheOwnerGaveShowsWhereverTheAccountShows(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c))
	secondLogin(e, "good-code-2")
	e.Must("deck.account_rename", map[string]any{"name": "claude-code-2", "title": "Personal"}, nil)
	e.Project("chain", harness.Declare(harness.PlainManifest, bothLogins))
	e.Project("own", harness.Declare(harness.PlainManifest, bothLogins))
	e.Project("bare", harness.PlainManifest)
	e.UseModels("chain.work", "claude-code", "claude-code-2")
	e.UseModels("own.work", "claude-code-2")

	var list struct {
		Choices []struct {
			Role           string
			Models, Labels []string
		}
		Work []struct {
			Project string
			provider.Work
		}
		Accounts []provider.Account
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	var said []string
	for _, ch := range list.Choices {
		if ch.Role == "agent" {
			if i := slices.Index(ch.Models, "claude-code-2"); i < 0 || ch.Labels[i] != "Personal" {
				t.Fatalf("the choices of agent work name the login by its title: %+v", ch)
			}
			said = append(said, ch.Labels...)
		}
	}
	row := func(project string) provider.Work {
		for _, w := range list.Work {
			if w.Project == project {
				return w.Work
			}
		}
		t.Fatalf("no work row of %s: %+v", project, list.Work)
		return provider.Work{}
	}
	own, chain := row("own"), row("chain")
	if own.Model != "claude-code-2" || own.Label != "Personal" || !slices.Contains(own.ChoiceOptions, provider.Option{Value: "claude-code-2", Label: "Personal"}) {
		t.Fatalf("a work row on the login says its title, its value stays the login: %+v", own)
	}
	if len(chain.Labels) != 2 || chain.Labels[1] != "Personal" || chain.Models[1] != "claude-code-2" {
		t.Fatalf("the chain of fallbacks names the login by its title: %+v", chain)
	}
	said = slices.Concat(said, []string{own.Label}, own.Labels, own.ChoiceGroups, chain.Labels)
	for _, o := range slices.Concat(own.ChoiceOptions, chain.ChoiceOptions) {
		said = append(said, o.Label)
	}
	for _, a := range list.Accounts {
		if a.Name == "claude-code-2" {
			said = append(said, a.Title)
		}
	}

	var topics struct{ Options []provider.Option }
	e.Must("deck.chat_topics_list", map[string]any{}, &topics)
	if !slices.Contains(topics.Options, provider.Option{Value: "claude-code-2", Label: "Personal"}) {
		t.Fatalf("the chat's topic picker offers the login by its title: %+v", topics.Options)
	}
	for _, o := range topics.Options {
		said = append(said, o.Label)
	}

	status, body := e.Call("deck.assignment_set", map[string]any{"role": "agent", "project": "bare", "command": "work", "models": []string{"claude-code-2"}})
	if status != 422 || !strings.Contains(string(body), "Personal") {
		t.Fatalf("a refusal of the login names it by its title: %d %s", status, body)
	}
	said = append(said, string(body))
	for _, s := range said {
		if strings.Contains(s, "claude-code-2") {
			t.Fatalf("the login's connection name shows where its title should: %q in %q", "claude-code-2", said)
		}
	}
}

// TestALoginOnANodeReadsAsItsAccountOnTheNode: the CLI's login a node runs reads as the account's title on that node.
func TestALoginOnANodeReadsAsItsAccountOnTheNode(t *testing.T) {
	t.Parallel()
	e, _, _, _ := claudeOnNode(t, time.Minute)
	e.Must("deck.account_rename", map[string]any{"name": "claude-code", "title": "Work"}, nil)
	var list struct {
		Models []struct{ Name, Label string }
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	i := slices.IndexFunc(list.Models, func(m struct{ Name, Label string }) bool { return m.Name == "claude-code@Mac" })
	if i < 0 || list.Models[i].Label != "Work · on Mac" {
		t.Fatalf("a login on a node reads as its account on the node: %+v", list.Models)
	}
}

// TestAnAccountIsNamedAsItIsAdded: spec: MDL-045. A login, a key and an ACP agent take the name the owner gives as
// they are added, which the accounts, the labels of models and a work's chain read; a change without a name keeps it.
func TestAnAccountIsNamedAsItIsAdded(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c))
	e.Refused("deck.connection_set", map[string]any{"name": "claude-code-2", "api": "cli", "agent": "claude-code", "title": "Per\nsonal"}, 422, "one line")
	e.Must("deck.connection_set", map[string]any{"name": "claude-code-2", "api": "cli", "agent": "claude-code", "title": " Personal "}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": "https://api.groq.com/openai/v1", "title": "Fast key"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": "https://api.groq.com/openai/v1", "key": "gsk-2"}, nil)
	e.Must("deck.agent_set", map[string]any{"name": "mine", "command": []string{"mine-agent", "acp"}, "title": "My agent"}, nil)
	e.Project("own", harness.Declare(harness.PlainManifest, bothLogins))
	e.UseModels("own.work", "claude-code-2")

	var list struct {
		Accounts []provider.Account
		Models   []struct{ Name, Label string }
		Work     []struct {
			Project string
			provider.Work
		}
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	titles := map[string]string{}
	for _, a := range list.Accounts {
		titles[a.Name] = a.Title
	}
	if titles["claude-code-2"] != "Personal" || titles["groq"] != "Fast key" || titles["mine"] != "My agent" {
		t.Fatalf("each account reads by the name it was added under: %v", titles)
	}
	for _, m := range list.Models {
		if m.Name == "claude-code-2" && m.Label != "Personal" {
			t.Fatalf("the login's model reads by its account's name: %+v", m)
		}
	}
	for _, w := range list.Work {
		if w.Project == "own" && (len(w.Labels) != 1 || w.Labels[0] != "Personal") {
			t.Fatalf("the work's chain names the login as it was added: %+v", w.Work)
		}
	}
}

// TestHealthNamesAnAccountByTheNameTheOwnerGave: the rows of Health of an account's key and connection read the
// title the owner gave it, not its connection's name. spec: MDL-045
func TestHealthNamesAnAccountByTheNameTheOwnerGave(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, nil).Lists("sk-good", "gpt-4.1")
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "router-7", "title": "Work router", "api": "openai", "url": api.URL + "/v1", "key": "sk-good"}, nil)
	e.WaitHealth("key:router-7", "ok")
	var rows []struct{ Subject, Title string }
	e.Must("deck.health_list", map[string]any{}, &rows)
	i := slices.IndexFunc(rows, func(r struct{ Subject, Title string }) bool { return r.Subject == "key:router-7" })
	if i < 0 || rows[i].Title != "Work router" {
		t.Fatalf("the row of the key reads the account's title: %+v", rows)
	}
}
