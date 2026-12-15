package providers

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

// Name is the one name of an account of a workspace the owner reads wherever it shows: the title the owner gave it,
// else the name the owner knows a CLI's own login or a service by, else its own name. spec: MDL-045
func (s *Service) Name(ctx context.Context, workspace int64, account string) string {
	if t := settings.Title(ctx, s.St.Q, workspace, account); t != "" {
		return t
	}
	if t, ok := cliTitles[account]; ok {
		return t
	}
	return cmp.Or(s.serviceTitle(ctx, workspace, account), account)
}

// cliTitles are the names the owner knows the CLIs deck signs in to by.
var cliTitles = map[string]string{"claude-code": "Claude Code", "codex": "Codex"}

// serviceTitles say what a service does by the kind of its models.
var serviceTitles = map[string]string{modelproxy.KindSearch: "Search the web", modelproxy.KindSTT: "Speech to text",
	modelproxy.KindTTS: "Read text aloud", modelproxy.KindImage: "Draw pictures", modelproxy.KindMusic: "Make music",
	modelproxy.KindVideo: "Make videos"}

// servicesOf keys the titles of a workspace's services in a read.
type servicesOf struct {
	workspace int64
	lang      string
}

// serviceTitle is what a service reached by its own API does, by the one kind of its models; empty for another
// account. The services of a workspace are read once a read.
func (s *Service) serviceTitle(ctx context.Context, workspace int64, account string) string {
	lang := registry.Lang(ctx)
	return registry.Once(ctx, servicesOf{workspace, lang}, func() map[string]string {
		rows, _ := s.St.Q.ListModels(ctx, workspace)
		kinds := map[string]string{}
		for _, r := range rows {
			if r.Connection.Api != "raw" {
				continue
			}
			if k, ok := kinds[r.Connection.Name]; ok && k != r.Model.Kind {
				kinds[r.Connection.Name] = ""
				continue
			}
			kinds[r.Connection.Name] = r.Model.Kind
		}
		out := map[string]string{}
		for name, kind := range kinds {
			if t, ok := serviceTitles[kind]; ok {
				out[name] = manifest.TrText(words.In(lang), t)
			}
		}
		return out
	})[account]
}

// Accounts are the owner's sign-ins (logins of CLIs, a node's among them, ACP agents, connections of keys), one each,
// from what a read of the models gave, and adds the kinds of account this deck may add. spec: MDL-045, DMDL-029
func (s *Service) Accounts(ctx context.Context, act registry.Actor, conns []provider.Connection, agents []provider.Agent,
	on provider.Ledger) ([]provider.Account, []provider.AccountAdd) {
	seats := on.Seats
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
	login := func(name, cli string, v provider.Seat) provider.Account {
		a := provider.Account{Name: name, Type: "cli", Group: cmp.Or(cliMakers[cli], cliTitles[cli], cli), Agent: cli, Logo: cli,
			Status: v.Status, Error: v.Error, Builtin: name == cli, Harness: fmt.Sprintf(tr("Runs in %s"), cmp.Or(cliTitles[cli], cli))}
		if g, ok := agent[name]; ok && a.Builtin {
			a.Status, a.Error = g.Status, g.Error
			a.Line = g.Version
		}
		if h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Limit(name)); err == nil {
			a.Limit, a.Quotas = tr(h.Error), quotas(h, settings.Zone(ctx, s.St.Q, act.Workspace), s.St.Now(), tr)
			if len(a.Quotas) > 0 {
				texts := make([]string, len(a.Quotas))
				for i, q := range a.Quotas {
					texts[i] = q.Text
				}
				a.Limit = strings.Join(texts, "; ")
			}
		}
		return a
	}
	for _, c := range conns {
		switch v, ok := seat[c.Name]; {
		case c.API == "cli" && ok && v.Login == c.Name:
			// The CLI's own login shows once the CLI is installed.
			if a := login(c.Name, c.Agent, v); !a.Builtin || a.Status != health.Missing {
				accounts = append(accounts, a)
			}
		case c.API != "cli":
			cv := c
			a := provider.Account{Name: c.Name, Type: "key", Group: maker(c), Logo: c.Name + " " + c.URL, Connection: &cv}
			checked := false
			for _, m := range seats {
				if m.Connection == c.Name && m.Status == health.Error && a.Error == "" {
					a.Status, a.Error = health.Error, m.Error
				}
				checked = checked || m.Connection == c.Name && m.Status != ""
			}
			if a.Status == "" && c.Node != "" && !c.Online {
				a.Status = health.Warning
			}
			key := tr("No key")
			if c.Key == "set" {
				key = tr("Key set")
			}
			// The check of its key by its list of models comes first. spec: MDL-045
			if h, err := health.Get(ctx, s.St.Q, health.Of{Workspace: act.Workspace}, health.Key(c.Name)); err == nil {
				checked, key = true, tr(h.Error)
				if h.Status != health.OK {
					a.Status, a.Error = h.Status, key
				}
			}
			a.Line = c.Where + " · " + key
			// Neither its key nor a model of it was checked yet. spec: MDL-045
			if !checked && a.Status == "" {
				a.Line = tr("Not checked yet") + " · " + a.Line
			}
			accounts = append(accounts, a)
		}
	}
	for _, m := range seats {
		// A node signs in to its own CLI: the login is the CLI itself there, an account of its own.
		if _, _, at := provider.AtNode(m.Login); at && m.Login == m.Name && m.Agent != "" {
			a := login(m.Name, m.Agent, m)
			a.Title = m.Label
			accounts = append(accounts, a)
		}
	}
	offs := settings.Offs(ctx, s.St.Q, act.Workspace)
	// One turned off takes no work, so no read of the models gives it a seat.
	for _, pv := range s.offNodes(ctx, act.Workspace, offs) {
		base, node, _ := provider.AtNode(pv.Name())
		if _, ok := seat[pv.Name()]; !ok {
			a := login(pv.Name(), base, provider.Seat{Login: pv.Name()})
			a.Title = fmt.Sprintf(tr("%s · on %s"), s.Name(ctx, act.Workspace, base), node)
			accounts = append(accounts, a)
		}
	}
	for _, g := range agents {
		// An agent deck ships shows once it is installed.
		if g.Builtin || !g.Own && g.Status == health.Missing {
			continue
		}
		accounts = append(accounts, provider.Account{Name: g.Name, Type: "acp", Group: groupAgents, Agent: g.Name, Logo: g.Name, Status: g.Status, Error: g.Error,
			Line: g.Version})
	}
	// One the owner removed shows no card; Add an account offers it back.
	accounts = slices.DeleteFunc(accounts, func(a provider.Account) bool {
		if offs[a.Name] != settings.Removed {
			return false
		}
		adds = append(adds, provider.AccountAdd{Kind: a.Name, Type: a.Type, Title: cmp.Or(a.Title, s.Name(ctx, act.Workspace, a.Name)), Logo: a.Logo,
			Name: a.Name, Text: tr("Removed earlier: adding it brings it back as it was"), Back: true})
		return true
	})
	runs := map[string]bool{}
	for i := range accounts {
		a := &accounts[i]
		if offs[a.Name] != "" {
			a.Status, a.Error = health.Off, ""
		}
		if t := s.Name(ctx, act.Workspace, a.Name); a.Title == "" || t != a.Name {
			a.Title = t
		}
		if a.Type != "key" {
			limit := a.Limit
			if len(a.Quotas) > 0 {
				limit = ""
			}
			a.Line = stateLine(a.Status, a.Error, a.Line, limit, tr)
		}
		var mine []provider.Seat
		a.Logos = []string{}
		for _, m := range seats {
			if worksFor(*a, m) {
				mine = append(mine, m)
				if m.Logo != "" && !slices.Contains(a.Logos, m.Logo) {
					a.Logos = append(a.Logos, m.Logo)
				}
			}
		}
		if a.Type == "key" && len(mine) > 0 && !slices.ContainsFunc(mine, func(m provider.Seat) bool { return m.Kind == modelproxy.KindText || m.Agent != "" }) {
			a.Group = groupServices
		}
		if a.Type == "key" {
			a.Harness = harness(mine, agent, runs, tr)
		}
		a.Group, a.Models = cmp.Or(a.Group, a.Title), len(mine)
		give(a, mine, on.Jobs, tr)
	}
	// An agent whose models an account holds is said in that account's details, not as a card of its own.
	accounts = slices.DeleteFunc(accounts, func(a provider.Account) bool { return a.Type == "acp" && runs[a.Name] })
	slices.SortStableFunc(accounts, func(x, y provider.Account) int { return groupRank(x.Group) - groupRank(y.Group) })
	for i := range accounts {
		if slices.Contains([]string{groupLocal, groupAgents, groupServices}, accounts[i].Group) {
			accounts[i].Group = tr(accounts[i].Group)
		}
	}
	for _, pv := range s.Builtin {
		g, ok := agent[pv.Name()]
		if _, logins := pv.(provider.Logins); !logins || !ok || g.Status == health.Missing || g.Status == health.Off {
			continue
		}
		add := provider.AccountAdd{Kind: pv.Name(), Type: "cli", Title: cmp.Or(cliTitles[pv.Name()], pv.Name()), Logo: pv.Name(),
			Text: tr("Another subscription beside the first, with its own sign-in")}
		if g.Status == health.NeedsLogin || g.Status == "" {
			add.Name, add.Text = pv.Name(), tr("A subscription: sign in with its account")
		}
		for n := 2; add.Name == ""; n++ {
			if name := fmt.Sprintf("%s-%d", pv.Name(), n); !taken[name] {
				add.Name = name
			}
		}
		add.Taken = slices.Sorted(maps.Keys(taken))
		add.Modules = willWork(on, pv.Name(), add.Name, add.Title, tr)
		adds = append(adds, add)
	}
	for _, k := range keyProviders {
		add := provider.AccountAdd{Kind: "key", Type: "key", Title: k.title, Text: tr(k.text), Logo: k.name + " " + k.url, URL: k.url, API: k.api}
		if k.url == "" {
			add.Title, add.Logo = tr(k.title), "server"
		}
		for n := 1; add.Name == ""; n++ {
			name := k.name
			if n > 1 {
				name = fmt.Sprintf("%s-%d", k.name, n)
			}
			if !taken[name] {
				add.Name = name
			}
		}
		adds = append(adds, add)
	}
	adds = append(adds,
		provider.AccountAdd{Kind: "acp", Type: "acp", Title: tr("An ACP agent"), Text: tr("Your own agent by its command; it runs on a model of a connection"), Logo: "acp"})
	return accounts, adds
}

// offNodes are the logins on nodes of the workspace the owner turned off; no read of nodes while none is.
func (s *Service) offNodes(ctx context.Context, workspace int64, offs map[string]string) []provider.Provider {
	if !slices.ContainsFunc(slices.Collect(maps.Keys(offs)), func(k string) bool { return strings.Contains(k, "@") }) {
		return nil
	}
	return slices.DeleteFunc(s.onNodes(ctx, workspace, s.Builtin), func(pv provider.Provider) bool { return offs[pv.Name()] == "" })
}

// cliMakers are the makers of the models of the CLIs deck signs in to.
var cliMakers = map[string]string{"claude-code": "Claude", "codex": "OpenAI"}

// The headings of accounts that name no maker, in English until said in the owner's language.
const (
	groupLocal    = "Local"
	groupAgents   = "Agents"
	groupServices = "Services"
)

// groupRank orders the headings: Claude, OpenAI, the aggregators, Local, Agents, then Services. spec: MDL-045
func groupRank(group string) int {
	if i := slices.Index([]string{"Claude", "OpenAI"}, group); i >= 0 {
		return i
	}
	return 3 + slices.Index([]string{groupLocal, groupAgents, groupServices}, group)
}

// maker is the heading of a key's account: Local for a server of the owner's or on a node, else the maker of the
// models its address reaches or a known aggregator's name; empty for another, which goes under its own name.
func maker(c provider.Connection) string {
	if c.Local || c.Node != "" {
		return groupLocal
	}
	switch host := hostOf(c.URL); {
	case c.API == "anthropic" || host == "api.anthropic.com":
		return "Claude"
	case c.API == "google" || strings.HasSuffix(host, ".googleapis.com"):
		return "Google"
	case host == "api.openai.com":
		return "OpenAI"
	}
	for _, k := range keyProviders {
		if k.url != "" && hostOf(k.url) == hostOf(c.URL) {
			return k.title
		}
	}
	return ""
}

// hostOf is the host of an address, lower case; empty for none.
func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// harness says in lines the agents the models of a key's account run in, each with its version or its error, and
// marks them in runs.
func harness(mine []provider.Seat, agents map[string]provider.Agent, runs map[string]bool, tr func(string) string) string {
	var lines []string
	said := map[string]bool{}
	for _, m := range mine {
		if m.Agent == "" || m.Login != "" || said[m.Agent] {
			continue
		}
		said[m.Agent], runs[m.Agent] = true, true
		g := agents[m.Agent]
		line := strings.TrimSpace(fmt.Sprintf(tr("Runs in %s"), m.Agent) + " " + g.Version)
		if g.Error != "" {
			line += ": " + g.Error
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// keyProviders are the providers of models by a key deck knows the address of, then the owner's own server by its
// address; the one home of their addresses. check is the path that needs the key of one whose list answers without it.
var keyProviders = []struct{ name, title, text, url, api, check string }{
	{"openrouter", "OpenRouter", "One key for many models, paid and free", "https://openrouter.ai/api/v1", "openai", "key"},
	{"groq", "Groq", "Fast models with a free key", "https://api.groq.com/openai/v1", "openai", ""},
	{"nvidia", "NVIDIA", "Models with a free key for development", "https://integrate.api.nvidia.com/v1", "openai", ""},
	{"server", "Your own server", "A server of models of yours, by its address", "", "", ""},
}

// keyCheck is the path that checks the key of a connection to a provider whose list answers without one; empty for
// another.
func keyCheck(address string) string {
	for _, k := range keyProviders {
		if k.url != "" && hostOf(k.url) == hostOf(address) {
			return k.check
		}
	}
	return ""
}

// quotaPart is one window in the row Answered writes of a subscription's quota.
var quotaPart = regexp.MustCompile(`^(.+): (\d+) percent used, resets at (\S+)$`)

// quotas are the windows of the row of a subscription's quota, in words in the owner's time zone; none for a row of
// another state.
func quotas(h db.Health, zone *time.Location, now time.Time, tr func(string) string) []provider.Quota {
	if h.Status != health.OK {
		return nil
	}
	var out []provider.Quota
	for _, part := range strings.Split(h.Error, "; ") {
		m := quotaPart.FindStringSubmatch(part)
		if m == nil {
			return nil
		}
		at, err := store.ParseTime(m[3])
		if err != nil {
			return nil
		}
		at = at.In(zone)
		when := at.Format("15:04")
		if y, mo, d := at.Date(); y != now.In(zone).Year() || mo != now.In(zone).Month() || d != now.In(zone).Day() {
			when = at.Format("02.01 15:04")
		}
		used, _ := strconv.Atoi(m[2])
		out = append(out, provider.Quota{Text: tr(fmt.Sprintf(quotaOne, m[1], used, when)), Used: min(100, used)})
	}
	return out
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
