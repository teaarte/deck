package models

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"deck2/internal/health"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/settings"
)

// accountView is one sign-in of the owner's: a login of a CLI, an ACP agent or a connection with its key, with what
// it serves and its state. spec: MDL-045
type accountView struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// By is what it signs in by: a login of a CLI, an ACP agent or a connection reached by its key.
	Type  string `json:"by" enum:"cli|acp|key"`
	Agent string `json:"agent,omitempty"`
	Logo  string `json:"logo"`
	// Status is its last check; Line says it in one line, Error in full.
	Status string `json:"status"`
	Line   string `json:"line"`
	Error  string `json:"error,omitempty"`
	// Roles are the kinds of work of the workspace assigned to it, Serves them in words with the modules it works in.
	Roles  []string `json:"roles"`
	Serves string   `json:"serves"`
	// Can are the kinds of work it may take still, in the words of CanLabels; Model is the model they go to.
	Can       []string `json:"can"`
	CanLabels []string `json:"can_labels"`
	Model     string   `json:"model,omitempty"`
	Limit     string   `json:"limit,omitempty"`
	Builtin   bool     `json:"builtin"`
	Removable bool     `json:"removable"`
	// Connection is the connection of an account of type key, as its form edits it.
	Connection *connectionView `json:"connection,omitempty"`
}

// addView is a kind of account the owner may add now, with the name the next one of it takes; Taken are the names
// accounts and models have already.
type addView struct {
	Kind  string   `json:"kind"`
	Type  string   `json:"by" enum:"cli|acp|key"`
	Taken []string `json:"taken"`
	Title string   `json:"title"`
	Text  string   `json:"text"`
	Logo  string   `json:"logo"`
	Name  string   `json:"name,omitempty"`
}

// cliTitles are the names the owner knows the CLIs deck signs in to by.
var cliTitles = map[string]string{"claude-code": "Claude Code", "codex": "Codex"}

// accounts are the owner's sign-ins from what the list read: the logins of the CLIs, the ACP agents and the
// connections of keys; adds are the kinds of account this deck may add.
func (s *Service) accounts(ctx context.Context, act registry.Actor, out *modelsView, tr func(string) string) ([]accountView, []addView) {
	accounts, adds := []accountView{}, []addView{}
	view := map[string]modelView{}
	for _, m := range out.Models {
		view[m.Name] = m
	}
	agent := map[string]agentView{}
	for _, a := range out.Agents {
		agent[a.Name] = a
	}
	taken := map[string]bool{}
	for _, c := range out.Connections {
		taken[c.Name] = true
	}
	for name := range view {
		taken[name] = true
	}
	for _, c := range out.Connections {
		switch v, ok := view[c.Name]; {
		case c.API == "cli" && ok && v.Login == c.Name:
			a := accountView{Name: c.Name, Type: "cli", Agent: c.Agent, Logo: c.Agent, Status: v.Status, Error: v.Error, Model: c.Name,
				Builtin: c.Name == c.Agent, Removable: c.Name != c.Agent}
			if g, ok := agent[c.Name]; ok && a.Builtin {
				a.Status, a.Error = g.Status, g.Error
				a.Line = g.Version
			}
			if h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Limit(c.Name)); err == nil {
				a.Limit = tr(h.Error)
			}
			a.Can = slices.Clone(Roles(v))
			accounts = append(accounts, a)
		case c.API != "cli":
			cv := c
			a := accountView{Name: c.Name, Type: "key", Logo: c.Name + " " + c.URL, Removable: c.Models == 0, Connection: &cv}
			for _, m := range out.Models {
				if m.Connection == c.Name && m.Status == health.Error && a.Error == "" {
					a.Status, a.Error = health.Error, m.Error
				}
			}
			if a.Status == "" && c.Node != "" && !c.Online {
				a.Status = health.Warning
			}
			key := tr("No key")
			if c.Key == "set" {
				key = tr("Key set")
			}
			a.Line = c.Where + " · " + key
			accounts = append(accounts, a)
		}
	}
	for _, g := range out.Agents {
		if g.Builtin {
			continue
		}
		accounts = append(accounts, accountView{Name: g.Name, Type: "acp", Agent: g.Name, Logo: g.Name, Status: g.Status, Error: g.Error,
			Line: g.Version, Removable: g.Own})
	}
	roles := served(out)
	for i := range accounts {
		a := &accounts[i]
		a.Title = settings.Title(ctx, s.St.Q, act.Workspace, a.Name)
		if a.Title == "" {
			a.Title = a.Name
		}
		if a.Type != "key" {
			a.Line = stateLine(a.Status, a.Error, a.Line, a.Limit, tr)
		}
		mine := modelsOf(*a, out)
		a.Roles = []string{}
		var words []string
		modules := map[string]bool{}
		for _, r := range roles {
			if slices.Contains(mine, r.model) && !slices.Contains(a.Roles, r.role) {
				a.Roles = append(a.Roles, r.role)
				words = append(words, tr(roleWord(r.role)))
			}
		}
		for _, m := range out.Models {
			if slices.Contains(mine, m.Name) {
				for _, p := range m.Places {
					modules[strings.SplitN(p, " · ", 2)[0]] = true
				}
			}
		}
		if n := len(modules); n > 0 {
			words = append(words, tr(fmt.Sprintf("in %d modules", n)))
		}
		a.Serves = strings.Join(words, " · ")
		if a.Serves == "" {
			a.Serves = tr("no work yet")
		}
		can := a.Can
		a.Can, a.CanLabels = []string{}, []string{}
		for _, r := range can {
			if !slices.Contains(a.Roles, r) {
				a.Can, a.CanLabels = append(a.Can, r), append(a.CanLabels, tr(roleWord(r)))
			}
		}
	}
	for _, pv := range s.Builtin {
		g, ok := agent[pv.Name()]
		if _, logins := pv.(provider.Logins); !logins || !ok || g.Status == health.Missing || g.Status == health.Off {
			continue
		}
		title := cliTitles[pv.Name()]
		if title == "" {
			title = pv.Name()
		}
		add := addView{Kind: pv.Name(), Type: "cli", Title: title, Logo: pv.Name(), Text: tr("A subscription: sign in with its account")}
		if g.Status == health.NeedsLogin || g.Status == "" {
			add.Name = pv.Name()
		}
		for n := 2; add.Name == ""; n++ {
			if name := fmt.Sprintf("%s-%d", pv.Name(), n); !taken[name] {
				add.Name = name
			}
		}
		add.Taken = slices.Sorted(maps.Keys(taken))
		adds = append(adds, add)
	}
	adds = append(adds,
		addView{Kind: "key", Type: "key", Title: tr("A provider by its key"), Text: tr("An API on the web or a server of your own, by its address and key"), Logo: "key"},
		addView{Kind: "acp", Type: "acp", Title: tr("An ACP agent"), Text: tr("Your own agent by its command; it runs on a model of a connection"), Logo: "acp"})
	return accounts, adds
}

// modelsOf are the names of the models whose work an account does.
func modelsOf(a accountView, out *modelsView) []string {
	var names []string
	for _, m := range out.Models {
		switch {
		case a.Type == "cli" && m.Login == a.Name,
			a.Type == "key" && m.Connection == a.Name,
			a.Type == "acp" && m.Agent == a.Name && m.Login == "":
			names = append(names, m.Name)
		}
	}
	return names
}

type assigned struct{ role, model string }

// served are the kinds of work of the whole workspace and the models they go to, first or as fallbacks.
func served(out *modelsView) []assigned {
	var list []assigned
	for _, a := range out.Assignments {
		if a.Project == "" && a.Command == "" {
			for _, m := range a.Models {
				list = append(list, assigned{a.Role, m})
			}
		}
	}
	return list
}

// stateLine says the state of a login or an agent in one line.
func stateLine(status, failure, version, limit string, tr func(string) string) string {
	switch status {
	case health.OK:
		return strings.Join(slices.DeleteFunc([]string{tr("Works"), version, limit}, func(s string) bool { return s == "" }), " · ")
	case health.NeedsLogin:
		return tr("Needs a sign-in")
	case health.Off:
		return tr("turned off")
	case health.Checking:
		return tr("checking")
	case health.Paused:
		if limit != "" {
			return limit
		}
		return tr("paused")
	case "":
		return tr("Not checked yet")
	case health.Missing:
		if failure == "" {
			return tr("not installed")
		}
	}
	if failure != "" {
		line, _, _ := strings.Cut(failure, "\n")
		if r := []rune(line); len(r) > 120 {
			line = string(r[:120])
		}
		return line
	}
	return status
}
