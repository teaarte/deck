package models

import (
	"cmp"
	"context"
	"database/sql"
	"deck2/internal/events"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/money"
	"deck2/internal/provider"
	"deck2/internal/provider/acp"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type modelView struct {
	Name       string          `json:"name"`
	Connection string          `json:"connection"`
	Model      string          `json:"model"`
	Kind       modelproxy.Kind `json:"kind"`
	Agent      string          `json:"agent,omitempty"`
	// Login is the subscription login of a CLI it runs on, which the owner signs in to; empty for any other.
	Login string `json:"login,omitempty"`
	// Options are the fields deck adds to every call of the model, as JSON.
	Options   string   `json:"options,omitempty"`
	InputUSD  *float64 `json:"input_usd,omitempty"`
	OutputUSD *float64 `json:"output_usd,omitempty"`
	CallUSD   *float64 `json:"call_usd,omitempty"`
	Unit      string   `json:"unit" enum:"token|char|second"`
	Free      bool     `json:"free"`
	// Local is a model of the owner's own hardware: without a price it is free.
	Local bool `json:"-"`
	// Subscription is a model paid by the owner's subscription: what a call would cost is an estimate, out of the money spent.
	Subscription bool `json:"subscription"`
	// TPM and Context are the tokens a minute and of one request the model takes, 0 when not known.
	TPM     int64 `json:"tpm,omitempty"`
	Context int64 `json:"context,omitempty"`
	// Tools is the most tools one request of the model takes, 0 when not known.
	Tools int64 `json:"tools,omitempty"`
	// Builtin is a provider deck was started with; Status, Error, Verdict, Speed and Version are of its last self-check.
	Builtin bool `json:"builtin"`
	// Spare says the calling module may remove it without the owner: its own call added it, free, in no assignment.
	Spare   bool    `json:"spare,omitempty"`
	Status  string  `json:"status,omitempty" enum:"ok|warning|error|checking|paused|needs_login|missing|off"`
	Error   string  `json:"error,omitempty"`
	Verdict string  `json:"verdict,omitempty"`
	Speed   float64 `json:"speed,omitempty"`
	Version string  `json:"version,omitempty"`
	// Price is how its price reads; Used says some work of a project goes to it now or is assigned to it.
	Price string `json:"price"`
	Used  bool   `json:"used"`
	// Provider is the group it stands in: the subscriptions, else its connection; Label is it as the owner reads it,
	// by the name of its account.
	Provider string `json:"provider"`
	Label    string `json:"label"`
	// Account is the name of the account it works through: its login, its connection, or the CLI it is.
	Account string `json:"account"`
	// Node is the node an agent runs on, such as claude-code@Mac on Mac; empty for one of deck's machine.
	Node string `json:"node,omitempty"`
	// Projects is how many modules some work of goes to it, deck's own defaults apart; Places that work, first or as a
	// fallback.
	Projects int      `json:"projects"`
	Places   []string `json:"places,omitempty"`
	// UsedIn says in words how many modules it is in, empty for none.
	UsedIn string `json:"used_in,omitempty"`
	// Roles are the kinds of work it can take; Note says it in short, such as price, speed and context; Logo are
	// the words naming the model itself, for its mark: its maker's, the provider's mark is that of Provider.
	Roles []string `json:"roles"`
	Note  string   `json:"note,omitempty"`
	Logo  string   `json:"logo"`
	// Use is what its calls of the period asked used and spent; Limit the limits of a free model, both with a period.
	Use   *useOf     `json:"use,omitempty"`
	Limit *freeLimit `json:"limit,omitempty"`
}

// useOf is a model's calls of a period from the journal of calls; SpendUSD is null when some had no known price.
// Text says the period, calls, tokens and spend in the owner's words.
type useOf struct {
	Calls    int64    `json:"calls"`
	Tokens   int64    `json:"tokens"`
	SpendUSD *float64 `json:"spend_usd"`
	Text     string   `json:"text"`
}

// freeLimit is what deck knows of the limits of a free model: Quota is unknown, as no provider reports what is
// left; Refused are its calls of the period refused for a limit, the last at RefusedAt; Reset ends its pause.
type freeLimit struct {
	TPM       int64  `json:"tpm,omitempty"`
	Quota     string `json:"quota" enum:"unknown"`
	Refused   int64  `json:"refused"`
	RefusedAt string `json:"refused_at,omitempty"`
	Reset     string `json:"reset,omitempty"`
	// Minute is the tokens of its calls in the last minute, to set against TPM; Text says the limits and the pause.
	Minute int64  `json:"minute"`
	Text   string `json:"text"`
}

// lastCheck fills in the state of a model: of its last self-check in an agent, else of its last call.
func (s *Service) lastCheck(ctx context.Context, pl *pool, v *modelView) {
	if h, err := pl.Health(ctx, v.Name); err == nil {
		v.Status, v.Error, v.Verdict, v.Speed, v.Version = h.Status, h.Error, h.Verdict, h.Speed, h.Version
	}
}

type modelsView struct {
	Agents      []provider.Agent      `json:"agents"`
	Connections []provider.Connection `json:"connections"`
	Models      []modelView           `json:"models"`
	Assignments []assignmentView      `json:"assignments"`
	// Choices are the models of deck that could do each kind of work, once a kind.
	Choices []choiceView `json:"choices"`
	// Uses are the kinds of work the projects call models for apart from their commands, such as the pictures of
	// their scripts, with the model each goes to.
	Uses []useView `json:"uses"`
	// Work is every command of a project that runs on a model and every kind of work of its scripts, with the model
	// each runs on; without a project, of every project and then the defaults of each kind of work.
	Work []workView `json:"work"`
	// Waits are what of the models waits for the owner, the broken first.
	Waits []waitView `json:"waits"`
	// Accounts are the owner's sign-ins in one list, Adds the kinds of account the owner may add now.
	Accounts []provider.Account    `json:"accounts"`
	Adds     []provider.AccountAdd `json:"adds"`
}

// choiceView is the models of deck that could do a kind of work, in the order deck lists them, with the group of each.
type choiceView struct {
	Role   modelproxy.Role `json:"role"`
	Models []string        `json:"models"`
	Groups []string        `json:"groups"`
	Labels []string        `json:"labels"`
}

type useView struct {
	Project string `json:"project"`
	provider.Work
}

// workView is a command or a kind of work of scripts of a project with its model; Own says the project or the
// command has an assignment of its own, else the model is the default.
type workView struct {
	// Kind is a command, the work of scripts or the default of a kind of work where nothing has its own.
	Kind         string `json:"kind" enum:"command|script|default"`
	Project      string `json:"project"`
	ProjectTitle string `json:"project_title,omitempty"`
	Command      string `json:"command,omitempty"`
	Title        string `json:"title"`
	Own          bool   `json:"own"`
	// Accounts are the names of the accounts of its chain, in its order, each once. spec: MDL-044
	Accounts []string `json:"accounts,omitempty"`
	provider.Work
}

func nullable(f sql.NullFloat64) *float64 {
	if !f.Valid {
		return nil
	}
	return &f.Float64
}

type modelsListIn struct {
	Project string `type:"project" opt:"" desc:"Only the assignments and uses of this project and its commands"`
	Lang    string `opt:"" desc:"Language of the prices, such as ru; English without one"`
	Period  string `opt:"" enum:"day|week|month" desc:"Adds each model's use over it"`
}

func (s *Service) modelsList(ctx context.Context, act registry.Actor, in modelsListIn) (modelsView, error) {
	ws := words.In(registry.Lang(ctx))
	tr := func(p string) string { return manifest.TrText(ws, p) }
	out := modelsView{Agents: s.agents(ctx, act.Workspace, tr), Connections: []provider.Connection{}, Models: []modelView{}, Assignments: []assignmentView{},
		Choices: []choiceView{}, Uses: []useView{}, Work: []workView{}}
	conns, err := s.St.Q.ListConnections(ctx, act.Workspace)
	if err != nil {
		return out, err
	}
	models, err := s.St.Q.ListModels(ctx, act.Workspace)
	if err != nil {
		return out, err
	}
	b := s.book(ctx, act.Workspace, registry.Lang(ctx))
	for _, c := range conns {
		v := provider.Connection{Name: c.Name, Title: b.pool.name(ctx, c.Name), API: c.Api, Agent: c.Agent, URL: c.Url, Key: "none", Local: c.Local != 0, Online: true}
		if c.NodeID.Valid {
			v.Online = s.Online(c.NodeID.Int64)
			if d, err := s.St.Q.NodeByID(ctx, c.NodeID.Int64); err == nil {
				v.Node = d.Name
			}
		}
		if strings.ContainsAny(c.Url, "@?#") {
			v.URL = "(an address with a key in it; set it again without)"
		}
		if s.Key(act.Workspace, c.Name) != "" {
			v.Key = "set"
		}
		switch {
		case v.Node != "" && v.Online:
			v.Where = tr(fmt.Sprintf("through node %s", v.Node))
		case v.Node != "":
			v.Where = tr(fmt.Sprintf("through node %s, away now", v.Node))
		case c.Api == "cli" && c.Name != c.Agent:
			v.Where = tr(fmt.Sprintf("another login of %s", c.Agent))
		case c.Api == "cli":
			v.Where = tr("the CLI on the subscription")
		default:
			v.Where = tr("directly from deck")
		}
		for _, m := range models {
			if m.Model.ConnectionID == c.ID {
				v.Models++
			}
		}
		out.Connections = append(out.Connections, v)
	}
	out.Models = s.shown(ctx, act, models)
	for i := range out.Models {
		m := &out.Models[i]
		m.Provider, m.Roles, m.Note, m.Logo = providerOf(*m, tr, func(a string) string { return b.pool.name(ctx, a) }), Roles(*m), Note(*m, tr), LogoOf(*m)
		m.Label = b.pool.label(ctx, m.Name, tr)
		m.Account = b.pool.name(ctx, cmp.Or(m.Login, m.Connection, m.Name))
	}
	rows, err := s.St.Q.ListAssignments(ctx, act.Workspace)
	if err != nil {
		return out, err
	}
	var pid int64
	own := ""
	switch {
	case act.Kind == registry.Token && in.Project == "":
		// A token reads the models of the workspace, and the assignments of a module only one it names.
	case act.Confined():
		p, err := access.ReadModels(ctx, s.St.Q, act, in.Project)
		if err != nil {
			return out, err
		}
		pid, own = p.ID, p.Name
	default:
		if pid, err = access.Filter(ctx, s.St.Q, act, in.Project); err != nil {
			return out, err
		}
	}
	for _, r := range rows {
		if in.Project != "" && r.Project != in.Project {
			continue
		}
		if act.Confined() && r.Project != "" && r.Project != own {
			continue
		}
		v := assignmentView{Project: r.Project, Command: r.Command, Role: modelproxy.Role(r.Role)}
		_ = json.Unmarshal([]byte(r.Models), &v.Models)
		for _, name := range v.Models {
			if b.pool.Exists(ctx, name) && b.pool.Up(ctx, name) {
				v.Using = name
				break
			}
		}
		v.Down, v.Why = s.why(ctx, b.pool, v.Models, v.Using, tr)
		out.Assignments = append(out.Assignments, v)
	}
	used, err := s.uses(ctx, act, b, pid, registry.Lang(ctx), &out)
	if err != nil {
		return out, err
	}
	for _, role := range modelproxy.Roles {
		w := provider.Work{Choices: b.Of(role)}
		if agentic(role) {
			w.Choices = b.Agents()
		}
		w = b.Grouped(w)
		out.Choices = append(out.Choices, choiceView{Role: modelproxy.Role(role), Models: w.Choices, Groups: w.ChoiceGroups, Labels: labelsOf(w.ChoiceOptions)})
	}
	places := placesOf(out.Work, tr)
	for i := range out.Work {
		out.Work[i].Accounts = b.accountsOf(chainOf(out.Work[i].Work))
	}
	for i := range out.Models {
		out.Models[i].Price, out.Models[i].Used = Price(out.Models[i], tr), used[out.Models[i].Name]
		out.Models[i].Error = tr(out.Models[i].Error)
		p := places[out.Models[i].Name]
		n := len(p.projects)
		if p.projects[""] {
			n--
		}
		out.Models[i].Projects, out.Models[i].Places = n, p.places
		switch {
		case n == 1:
			out.Models[i].UsedIn = tr("in one module")
		case n > 1:
			out.Models[i].UsedIn = tr(fmt.Sprintf("in %d modules", n))
		case p.projects[""]:
			out.Models[i].UsedIn = tr("default")
		}
	}
	// By provider, and in each those that work goes to first.
	slices.SortStableFunc(out.Models, func(a, b modelView) int {
		return cmp.Or(byProvider(a, b), cmp.Compare(boolRank(b.Used), boolRank(a.Used)))
	})
	for i := range out.Agents {
		out.Agents[i].Error = tr(out.Agents[i].Error)
	}
	out.Accounts, out.Adds = s.Accounts(ctx, act, out.Connections, out.Agents, s.ledger(ctx, act, b, &out, registry.Lang(ctx)))
	out.Waits = waits(&out, tr)
	if in.Period != "" && act.OwnerSide() {
		err = s.used(ctx, act, in.Period, out.Models, tr)
	}
	return out, err
}

// The words of a model's use over a period, by the period.
var useWords = map[string]string{"day": "Today: %d calls, %d tokens, %s", "week": "7 days: %d calls, %d tokens, %s",
	"month": "30 days: %d calls, %d tokens, %s"}

// used gives each model its use of a period from spend_list, and a free one its limits.
// spec: MDL-049, DMDL-029
func (s *Service) used(ctx context.Context, act registry.Actor, period string, models []modelView, tr func(string) string) error {
	rows, err := s.Spend(ctx, act, period)
	if err != nil {
		return err
	}
	by := map[string]money.Spent{}
	for _, r := range rows {
		by[r.Model] = r
	}
	now := s.St.Now()
	minute := map[string]int64{}
	last, err := s.St.Q.SpendSince(ctx, db.SpendSinceParams{WorkspaceID: act.Workspace, Since: store.Time(now.Add(-time.Minute))})
	if err != nil {
		return err
	}
	for _, r := range last {
		minute[r.Provider] += r.InputTokens + r.OutputTokens
	}
	zone := settings.Zone(ctx, s.St.Q, act.Workspace)
	for i := range models {
		m := &models[i]
		r := by[m.Name]
		m.Use = &useOf{Calls: r.Calls, Tokens: r.Tokens}
		spend := tr("spend unknown")
		switch {
		case m.Subscription:
			spend = tr("subscription")
		case r.Unpriced == 0:
			spend = money.Dollars(r.CostUSD)
		}
		if r.Unpriced == 0 {
			m.Use.SpendUSD = &r.CostUSD
		}
		m.Use.Text = fmt.Sprintf(tr(useWords[period]), r.Calls, r.Tokens, spend)
		if !m.Free {
			continue
		}
		m.Limit = &freeLimit{TPM: m.TPM, Quota: "unknown", Minute: minute[m.Name], Refused: r.Refused, RefusedAt: r.RefusedAt}
		m.Limit.Text = tr("limits unknown")
		if m.TPM > 0 {
			m.Limit.Text = fmt.Sprintf(tr("%d tokens a minute, %d in the last minute; quota unknown"), m.TPM, m.Limit.Minute)
		}
		if at, err := store.ParseTime(r.RefusedAt); r.Refused > 0 && err == nil {
			m.Limit.Text += "; " + fmt.Sprintf(tr("refusals for a limit: %d, the last at %s"), r.Refused, clock(at.In(zone), now))
		}
		if st := s.Providers.Standing(ctx, act.Workspace, m.Name); st.Err == nil && st.Health.Status == health.Paused {
			pause := tr("paused for a limit")
			if !st.Until.IsZero() {
				m.Limit.Reset = store.Time(st.Until)
				pause = fmt.Sprintf(tr("paused for a limit till %s"), clock(st.Until.In(zone), now))
			}
			m.Limit.Text += "; " + pause
		}
	}
	return nil
}

// clock is a time as the owner reads it beside now: the hour and minute within a day of now, else with its date.
func clock(at, now time.Time) string {
	if d := at.Sub(now); d >= 24*time.Hour || d <= -24*time.Hour {
		return at.Format("2006-01-02 15:04")
	}
	return at.Format("15:04")
}

// shown are the models of a workspace as the owner reads them, each with its state: the built-in providers, the
// models of its connections and the agents of its nodes.
func (s *Service) shown(ctx context.Context, act registry.Actor, models []db.ListModelsRow) []modelView {
	out, pl := []modelView{}, s.pool(act.Workspace)
	for _, pv := range s.Builtin {
		_, sub := pv.(provider.Subscribed)
		v := modelView{Name: pv.Name(), Kind: RoleText, Agent: pv.Name(), Builtin: true, Subscription: sub}
		if l, ok := pv.(provider.Subscribed); ok {
			v.Login = l.OnLogin()
		}
		s.lastCheck(ctx, pl, &v)
		s.offStatus(ctx, pl, &v)
		out = append(out, v)
	}
	for _, r := range models {
		m := r.Model
		v := modelView{Name: m.Name, Connection: r.Connection.Name, Model: m.Model, Kind: modelproxy.Kind(m.Kind), Agent: m.Agent, Options: s.shownOptions(ctx, m.Options),
			InputUSD: nullable(m.InputUsd), OutputUSD: nullable(m.OutputUsd), CallUSD: nullable(m.CallUsd), Unit: m.Unit, Free: m.Free != 0, Local: r.Connection.Local != 0,
			Subscription: m.Subscription != 0, TPM: m.Tpm, Context: m.Context, Tools: m.Tools}
		if r.Connection.Api == "cli" {
			v.Login = r.Connection.Name
		}
		if act.Confined() {
			spare, err := s.spare(ctx, s.St.Q, act, m)
			v.Spare = err == nil && spare
		}
		s.lastCheck(ctx, pl, &v)
		s.offStatus(ctx, pl, &v)
		out = append(out, v)
	}
	for _, v := range s.onNodes(ctx, pl, out) {
		s.lastCheck(ctx, pl, &v)
		out = append(out, v)
	}
	return out
}

// AgentWorks says some model of the workspace may take an agent turn by Providers.Standing: an agent built in, a
// login of a CLI or an ACP agent that is on, installed and up or in its check; another model of a login is the login's.
func (s *Service) AgentWorks(ctx context.Context, act registry.Actor) (bool, error) {
	models, err := s.St.Q.ListModels(ctx, act.Workspace)
	if err != nil {
		return false, err
	}
	pl := s.pool(act.Workspace)
	works := func(m modelView) bool {
		if m.Agent == "" || !m.Builtin && m.Subscription && m.Login != m.Name {
			return false
		}
		r := pl.Standing(ctx, m.Name)
		return r.Off == "" && r.Health.Status != health.Missing && (r.Up || r.Err == nil && r.Health.Status == health.Checking)
	}
	var base []modelView
	for _, pv := range s.Builtin {
		v := modelView{Name: pv.Name(), Agent: pv.Name(), Builtin: true}
		if l, ok := pv.(provider.Subscribed); ok {
			v.Subscription, v.Login = true, l.OnLogin()
		}
		base = append(base, v)
	}
	for _, r := range models {
		v := modelView{Name: r.Model.Name, Agent: r.Model.Agent, Subscription: r.Model.Subscription != 0}
		if r.Connection.Api == "cli" {
			v.Login = r.Connection.Name
		}
		base = append(base, v)
	}
	if slices.ContainsFunc(base, works) {
		return true, nil
	}
	return slices.ContainsFunc(s.onNodes(ctx, pl, base), works), nil
}

type placed struct {
	projects map[string]bool
	places   []string
}

// placesOf are, by model, the modules and the work that goes to it, first or as a fallback.
func placesOf(work []workView, tr func(string) string) map[string]placed {
	out := map[string]placed{}
	for _, w := range work {
		names := w.Models
		if len(names) == 0 && w.Model != "" {
			names = []string{w.Model}
		}
		for i, name := range names {
			p := out[name]
			if p.projects == nil {
				p.projects = map[string]bool{}
			}
			p.projects[w.Project] = true
			place := cmp.Or(w.ProjectTitle, "deck") + " · " + w.Title
			if i > 0 {
				place += " (" + tr("fallback") + ")"
			}
			if !slices.Contains(p.places, place) {
				p.places = append(p.places, place)
			}
			out[name] = p
		}
	}
	return out
}

// uses fills in the uses of the projects the caller reaches, all of them or only pid, with the work of pid looked up
// in b, and says which models some work goes to or is assigned to.
func (s *Service) uses(ctx context.Context, act registry.Actor, b *Book, pid int64, lang string, out *modelsView) (map[string]bool, error) {
	used := map[string]bool{}
	for _, a := range out.Assignments {
		for _, name := range a.Models {
			used[name] = true
		}
	}
	projects, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	ws, titles := words.In(lang), docs.Titles(ctx, s.St.Q, act.Workspace)
	for _, p := range projects {
		if pid != 0 && p.ID != pid {
			continue
		}
		roles := s.rolesWork(ctx, b, p.ID)
		for _, w := range roles {
			out.Uses = append(out.Uses, useView{Project: p.Name, Work: w})
		}
		po := b.pool.project(ctx, p.ID)
		if po.mErr != nil {
			continue
		}
		m := po.m
		mws := manifest.Words(ws, m, lang)
		title := titles(p.ID)
		own := func(command, role string) bool {
			return slices.ContainsFunc(out.Assignments, func(a assignmentView) bool {
				return a.Project == p.Name && string(a.Role) == role && (a.Command == command || a.Command == "") && len(a.Models) > 0
			})
		}
		for _, c := range m.Commands {
			if c.Executor.Type == "agent" || c.Executor.Type == "model" {
				w := s.commandWork(ctx, b, p.ID, c.Name)
				out.Work = append(out.Work, workView{Kind: "command", Project: p.Name, ProjectTitle: title, Command: c.Name,
					Title: manifest.Tr(mws, c.Title), Own: own(c.Name, w.Role), Work: w})
			}
		}
		for _, w := range roles {
			out.Work = append(out.Work, workView{Kind: "script", Project: p.Name, ProjectTitle: title, Title: manifest.Tr(ws, provider.RoleWord(w.Role)),
				Own: own("", w.Role), Work: w})
		}
	}
	if pid == 0 {
		for _, a := range out.Assignments {
			if a.Project != "" {
				continue
			}
			w := provider.Work{Role: string(a.Role), Models: a.Models, Model: a.Using, Why: a.Why, Down: a.Down}
			if len(a.Models) > 0 {
				w.Model, w.Price = a.Models[0], b.Price(a.Models[0])
			}
			if w.Choices = b.Of(w.Role); agentic(w.Role) {
				w.Choices = b.Agents()
			}
			out.Work = append(out.Work, workView{Kind: "default", Title: manifest.Tr(ws, provider.RoleWord(w.Role)), Own: true, Work: b.Grouped(w)})
		}
		// The views of cards go to the master's model until the owner picks one.
		if !slices.ContainsFunc(out.Assignments, func(a assignmentView) bool { return a.Project == "" && a.Role == RoleWidget }) {
			out.Work = append(out.Work, workView{Kind: "default", Title: manifest.Tr(ws, provider.RoleWord(RoleWidget)), Work: b.Grouped(provider.Work{Role: RoleWidget, Choices: b.Agents()})})
		}
	}
	for name := range s.places(ctx, act.Workspace, b) {
		used[name] = true
	}
	return used, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// offStatus marks a model whose program is not installed or that the owner turned off, in place of its last check.
func (s *Service) offStatus(ctx context.Context, pl *pool, v *modelView) {
	if off := pl.Off(ctx, v.Name); off != "" {
		v.Status, v.Error, v.Verdict, v.Speed = off, "", "", 0
	}
}

// agents are the built-in providers with a self-check and the ACP agents deck knows; a built-in one that is not
// installed says how to install it, one the workspace turned off says so.
func (s *Service) agents(ctx context.Context, workspace int64, tr func(string) string) []provider.Agent {
	var out []provider.Agent
	pl := s.book(ctx, workspace, registry.Lang(ctx)).pool
	for _, pv := range s.Builtin {
		if _, ok := pv.(provider.SelfChecker); !ok {
			continue
		}
		v := provider.Agent{Name: pv.Name(), Builtin: true}
		if h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Provider(pv.Name())); err == nil {
			v.Version = h.Version
		}
		if h, err := pl.Health(ctx, pv.Name()); err == nil {
			v.Status, v.Error = h.Status, h.Error
		}
		if off := pl.Off(ctx, pv.Name()); off != "" {
			v.Status, v.Error = off, ""
		}
		if i, ok := pv.(provider.Installed); ok && v.Status == health.Missing {
			v.Error = tr(fmt.Sprintf("not installed; install it: %s", i.Install()))
		}
		out = append(out, v)
	}
	names, installed := s.Providers.Agents(ctx)
	for _, name := range names {
		if s.builtin(name) != nil {
			continue
		}
		_, shipped := acp.Shipped[name]
		v := provider.Agent{Name: name, Status: health.Missing, Own: !shipped}
		if installed[name] {
			v.Status = "checking"
		}
		if h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Agent(name)); err == nil {
			v.Version, v.Status, v.Error = h.Version, h.Status, h.Error
		}
		out = append(out, v)
	}
	return out
}

// ModelView is a model as its form shows it, a file of its options by its name and size.
func (s *Service) ModelView(ctx context.Context, m db.Model, connection string) any {
	return modelView{Name: m.Name, Connection: connection, Model: m.Model, Kind: modelproxy.Kind(m.Kind), Agent: m.Agent, Options: s.shownOptions(ctx, m.Options),
		InputUSD: nullable(m.InputUsd), OutputUSD: nullable(m.OutputUsd), CallUSD: nullable(m.CallUsd), Unit: m.Unit, Free: m.Free != 0,
		Subscription: m.Subscription != 0, TPM: m.Tpm, Context: m.Context, Tools: m.Tools}
}

func (s *Service) listCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("models_list", "Models",
			"Lists the connections models are reached through, the models with their kind and price, the models that could do each kind of work, and which models do which work.",
			registry.Everyone, s.modelsList).Brief("models.name", "models.kind", "models.status", "connections.name", "connections.online", "agents.name", "agents.status").Brings(registry.FromDeck).On(events.Models, events.Assignments, events.Projects, events.Health, events.Settings),
	}
}

// chainOf is the models of a work: the one it goes to now when it is not assigned, then the assigned in order.
func chainOf(w provider.Work) []string {
	names := w.Models
	if w.Model != "" && !slices.Contains(names, w.Model) {
		names = append([]string{w.Model}, names...)
	}
	return names
}

// accountsOf are the names of the accounts the models work through, each once, in their order; a model the book
// does not hold stands for itself.
func (b *Book) accountsOf(models []string) []string {
	var out []string
	for _, name := range models {
		a := name
		if v, ok := b.models[name]; ok {
			a = cmp.Or(v.Login, v.Connection, v.Name)
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// labelsOf are the labels of options, in their order.
func labelsOf(opts []provider.Option) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o.Label
	}
	return out
}
