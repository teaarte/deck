package providers

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/words"
)

// Name is the one name of an account of a workspace the owner reads wherever it shows: the title the owner gave it,
// else its own name. spec: MDL-045
func (s *Service) Name(ctx context.Context, workspace int64, account string) string {
	return cmp.Or(settings.Title(ctx, s.St.Q, workspace, account), account)
}

// cliTitles are the names the owner knows the CLIs deck signs in to by.
var cliTitles = map[string]string{"claude-code": "Claude Code", "codex": "Codex"}

// Accounts are the owner's sign-ins (logins of CLIs, ACP agents, connections of keys) from what a read of the models
// gave, and adds the kinds of account this deck may add. spec: MDL-045, DMDL-029
func (s *Service) Accounts(ctx context.Context, act registry.Actor, conns []provider.Connection, agents []provider.Agent,
	seats []provider.Seat) ([]provider.Account, []provider.AccountAdd) {
	ws := words.In(registry.Lang(ctx))
	tr := func(p string) string { return manifest.TrText(ws, p) }
	accounts, adds := []provider.Account{}, []provider.AccountAdd{}
	seat := map[string]provider.Seat{}
	taken := map[string]bool{}
	for _, m := range seats {
		seat[m.Name], taken[m.Name] = m, true
	}
	agent := map[string]provider.Agent{}
	for _, a := range agents {
		agent[a.Name] = a
	}
	for _, c := range conns {
		taken[c.Name] = true
	}
	for _, c := range conns {
		switch v, ok := seat[c.Name]; {
		case c.API == "cli" && ok && v.Login == c.Name:
			a := provider.Account{Name: c.Name, Type: "cli", Agent: c.Agent, Logo: c.Agent, Status: v.Status, Error: v.Error, Model: c.Name,
				Builtin: c.Name == c.Agent, Removable: c.Name != c.Agent}
			if g, ok := agent[c.Name]; ok && a.Builtin {
				a.Status, a.Error = g.Status, g.Error
				a.Line = g.Version
			}
			if h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Limit(c.Name)); err == nil {
				a.Limit = tr(h.Error)
			}
			a.Can = slices.Clone(v.Can)
			accounts = append(accounts, a)
		case c.API != "cli":
			cv := c
			a := provider.Account{Name: c.Name, Type: "key", Logo: c.Name + " " + c.URL, Removable: c.Models == 0, Connection: &cv}
			for _, m := range seats {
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
	for _, g := range agents {
		if g.Builtin {
			continue
		}
		accounts = append(accounts, provider.Account{Name: g.Name, Type: "acp", Agent: g.Name, Logo: g.Name, Status: g.Status, Error: g.Error,
			Line: g.Version, Removable: g.Own})
	}
	for i := range accounts {
		a := &accounts[i]
		a.Title = s.Name(ctx, act.Workspace, a.Name)
		if a.Type != "key" {
			a.Line = stateLine(a.Status, a.Error, a.Line, a.Limit, tr)
		}
		a.Roles = []string{}
		var said []string
		modules := map[string]bool{}
		for _, m := range seats {
			if !worksFor(*a, m) {
				continue
			}
			for _, r := range m.Serves {
				if !slices.Contains(a.Roles, r) {
					a.Roles = append(a.Roles, r)
					said = append(said, tr(provider.RoleWord(r)))
				}
			}
			for _, p := range m.Modules {
				modules[p] = true
			}
		}
		if n := len(modules); n > 0 {
			said = append(said, tr(fmt.Sprintf("in %d modules", n)))
		}
		a.Serves = strings.Join(said, " · ")
		if a.Serves == "" {
			a.Serves = tr("no work yet")
		}
		can := a.Can
		a.Can, a.CanLabels = []string{}, []string{}
		for _, r := range can {
			if !slices.Contains(a.Roles, r) {
				a.Can, a.CanLabels = append(a.Can, r), append(a.CanLabels, tr(provider.RoleWord(r)))
			}
		}
	}
	for _, pv := range s.Builtin {
		g, ok := agent[pv.Name()]
		if _, logins := pv.(provider.Logins); !logins || !ok || g.Status == health.Missing || g.Status == health.Off {
			continue
		}
		add := provider.AccountAdd{Kind: pv.Name(), Type: "cli", Title: cmp.Or(cliTitles[pv.Name()], pv.Name()), Logo: pv.Name(),
			Text: tr("A subscription: sign in with its account")}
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
		provider.AccountAdd{Kind: "key", Type: "key", Title: tr("A provider by its key"), Text: tr("An API on the web or a server of your own, by its address and key"), Logo: "key"},
		provider.AccountAdd{Kind: "acp", Type: "acp", Title: tr("An ACP agent"), Text: tr("Your own agent by its command; it runs on a model of a connection"), Logo: "acp"})
	return accounts, adds
}

// worksFor says an account does the work of a model: the model of its login, of its connection or in its agent.
func worksFor(a provider.Account, m provider.Seat) bool {
	switch a.Type {
	case "cli":
		return m.Login == a.Name
	case "key":
		return m.Connection == a.Name
	}
	return m.Agent == a.Name && m.Login == ""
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
