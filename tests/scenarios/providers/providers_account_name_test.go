package providers

import (
	"fmt"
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
	rows := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Who does what", nil)["items"])
	i := slices.IndexFunc(rows, func(r harness.ListItem) bool { return r.Group == "own" })
	if i < 0 || rows[i].Text != "Personal" {
		t.Fatalf("the row of the work on the login says its title: %+v", rows)
	}
	pick := harness.Verb(t, rows[i].Actions, "model")
	options, _ := pick["options"].([]any)
	labels, _ := pick["labels"].([]any)
	if j := slices.Index(options, any("claude-code-2")); j < 0 || len(labels) != len(options) || labels[j] != "Personal" {
		t.Fatalf("the picker of the row offers the login by its title, its value the login: %+v", pick)
	}
	for _, l := range labels {
		said = append(said, fmt.Sprint(l))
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
