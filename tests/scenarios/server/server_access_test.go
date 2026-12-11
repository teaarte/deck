package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/internal/app"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestALocalConnectionWithoutANodeInDecksImageSaysItReachesTheContainer: deck in its image warns of a local connection
// on 127.0.0.1 without a node, not of one on the local network; a fix clears it; deck outside its image says nothing.
func TestALocalConnectionWithoutANodeInDecksImageSaysItReachesTheContainer(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithConfig(func(c *app.Config) { c.Image = "ghcr.io/teaarte/deck" }))
	e.Must("deck.connection_set", map[string]any{"name": "media", "url": "http://127.0.0.1:8190/v1", "local": true}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "lan", "url": "http://192.168.1.20:11434/v1", "local": true}, nil)
	row := e.WaitHealth("connection:media", "warning")
	if !strings.Contains(row.Error, "this address is the container itself") || !strings.Contains(row.Error, "add a node") {
		t.Fatalf("the row says the address is the container and what to do: %+v", row)
	}
	var ru []struct{ Subject, Error string }
	e.In("ru").Must("deck.health_list", nil, &ru)
	if i := slices.IndexFunc(ru, func(r struct{ Subject, Error string }) bool { return r.Subject == "connection:media" }); i < 0 || ru[i].Error != words.In("ru")[row.Error] || ru[i].Error == "" {
		t.Fatalf("the row speaks the owner's language: %+v", ru)
	}
	e.Must("deck.connection_set", map[string]any{"name": "media", "url": "http://192.168.1.20:8190/v1", "local": true}, nil)
	e.Until("the row goes once the address is fixed", func() bool { return e.HealthRowOf("connection:media") == nil })
	e.App.Health.Derive(context.Background(), 0, nil)
	if e.HealthRowOf("connection:lan") != nil {
		t.Fatal("a connection on the local network reaches its machine from the container")
	}

	out := harness.New(t)
	out.Must("deck.connection_set", map[string]any{"name": "media", "url": "http://127.0.0.1:8190/v1", "local": true}, nil)
	out.App.Health.Derive(context.Background(), 0, nil)
	if out.HealthRowOf("connection:media") != nil {
		t.Fatal("deck outside its image reaches the owner's machine on 127.0.0.1")
	}
}

// TestTodayLeadsToAccessWhileNoModelCanWorkAsAnAgent: while every agent is signed out or missing, the first line of
// Today says so, with a sign-in of each CLI deck finds and a key to add; with one that works, the line is gone.
func TestTodayLeadsToAccessWhileNoModelCanWorkAsAnAgent(t *testing.T) {
	t.Parallel()
	// spec: SCR-036, DMST-027
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c), harness.WithCodex(harness.NewCodex(t)))
	type line struct {
		ID, Kind, Title, Text string
		Actions               []map[string]any
	}
	access := func() *line {
		var lines []line
		e.Must("deck.today_get", nil, &lines)
		if len(lines) > 0 && lines[0].ID == "access" {
			return &lines[0]
		}
		if slices.ContainsFunc(lines, func(l line) bool { return l.ID == "access" }) {
			t.Fatalf("the line of access comes first: %+v", lines)
		}
		return nil
	}
	if l := access(); l != nil {
		t.Fatalf("with an agent that works there is no line of access: %+v", l)
	}
	var models struct {
		Models []struct{ Name, Agent string }
	}
	e.Must("deck.models_list", nil, &models)
	var agents []string
	for _, m := range models.Models {
		if m.Agent != "" {
			agents = append(agents, m.Name)
		}
	}
	if i := slices.Index(agents, "claude-code"); i > 0 {
		agents[0], agents[i] = agents[i], agents[0]
	}
	for i, name := range agents {
		// The self-checks say Claude Code is signed out and the other agents are not installed.
		e.SQL(`INSERT INTO health (subject, status, error) VALUES (?, ?, 'not signed in')`, "provider:"+name, []string{"needs_login", "missing"}[min(i, 1)])
	}
	l := access()
	if len(agents) < 2 || agents[0] != "claude-code" || l == nil || l.Title != "No model can work as an agent yet" || l.Text != "Sign in to an agent's CLI or add a key of a model API" {
		t.Fatalf("the first line of Today leads to access while %v work in none: %+v", agents, l)
	}
	// One sign-in of the CLI signed out, none of one not installed, and a key to add.
	acts := make([]string, len(l.Actions))
	for i, a := range l.Actions {
		acts[i] = fmt.Sprint(a["label"], " ", a["screen"], " ", a["params"])
	}
	if want := []string{"Connect Claude Code settings map[agent:claude-code dialog:signin login:claude-code sub:Accounts tab:Models]",
		"Add an API key settings map[dialog:account tab:Models]"}; !slices.Equal(acts, want) {
		t.Fatalf("the line's buttons sign in to each CLI found and add a key:\n got %q\nwant %q", acts, want)
	}
	var list struct{ Accounts []struct{ Name string } }
	e.Must("deck.models_list", nil, &list)
	if !slices.ContainsFunc(list.Accounts, func(a struct{ Name string }) bool { return a.Name == "claude-code" }) {
		t.Fatalf("the sign-in dialog finds the account of its login: %+v", list.Accounts)
	}
	var ru []line
	e.In("ru").Must("deck.today_get", nil, &ru)
	if len(ru) == 0 || ru[0].Title != words.In("ru")[l.Title] || ru[0].Title == "" || len(ru[0].Actions) != 2 ||
		ru[0].Actions[0]["label"] != fmt.Sprintf(words.In("ru")["Connect %s"], "Claude Code") || ru[0].Actions[1]["label"] != words.In("ru")["Add an API key"] {
		t.Fatalf("the line speaks the owner's language: %+v", ru)
	}
	// The self-check of Claude Code says it works again.
	e.SQL(`UPDATE health SET status = 'ok' WHERE subject = ?`, "provider:"+agents[0])
	if l := access(); l != nil {
		t.Fatalf("an agent that works again takes the line away: %+v", l)
	}
	// A login the owner removed is offered back by Add an account, not by a sign-in with no card to sign in.
	e.Must("deck.account_delete", map[string]any{"name": "claude-code"}, nil)
	l = access()
	if l == nil {
		t.Fatal("with the only agent removed the line of access comes back")
	}
	acts = acts[:0]
	for _, a := range l.Actions {
		acts = append(acts, fmt.Sprint(a["label"], " ", a["screen"], " ", a["params"]))
	}
	if want := []string{"Add an API key settings map[dialog:account tab:Models]"}; !slices.Equal(acts, want) {
		t.Fatalf("a removed login gets no sign-in button:\n got %q\nwant %q", acts, want)
	}
	// Codex signed out too: its own sign-in by the same kind.
	e.SQL(`UPDATE health SET status = 'needs_login' WHERE subject = ?`, "provider:codex")
	acts = acts[:0]
	for _, a := range access().Actions {
		acts = append(acts, fmt.Sprint(a["label"], " ", a["screen"], " ", a["params"]))
	}
	if want := []string{"Connect Codex settings map[agent:codex dialog:signin login:codex sub:Accounts tab:Models]",
		"Add an API key settings map[dialog:account tab:Models]"}; !slices.Equal(acts, want) {
		t.Fatalf("a signed-out Codex gets its sign-in button:\n got %q\nwant %q", acts, want)
	}
}
