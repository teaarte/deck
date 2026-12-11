package rights

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/money"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/upgrade"
	"deck2/internal/words"
)

// Models is what rights needs of the models (models.Service).
type Models interface {
	// OnMoney are the models a subject of money of a module stands on now, read by q, and which of them cost nothing.
	OnMoney(ctx context.Context, q *db.Queries, workspace, project int64, subject string) (names []string, free []bool, err error)
}

type rightDetailsIn struct {
	Project string `type:"project" desc:"The module whose right it is"`
	Right   string `desc:"The right of the catalog"`
	Subject string `opt:"" desc:"A subject the module declares the right on; each it declares when left out"`
	Lang    string `opt:"" desc:"Language of the words, such as ru; English without one"`
}

// detail is a right a module declares on one subject as the owner reads it before and after answering. spec: GATE-042
type detail struct {
	Right   manifest.RightName `json:"right"`
	Who     string             `json:"who,omitempty"`
	Subject string             `json:"subject"`
	Says    string             `json:"says"`
	Why     string             `json:"why"`
	// Data are what of the module's may go out on a network or data right; To where data may be sent.
	Data []string `json:"data,omitempty"`
	To   []string `json:"to,omitempty"`
	// Went are the hosts the module reached on a network right, the newest first.
	Went []string `json:"went,omitempty"`
	// Stops are the commands and tools a no stops, by title.
	Stops []string `json:"stops,omitempty"`
	// Cap is run_usd in words; Spent today and this month; Budget the module's daily budget, when set.
	RunUSD float64      `json:"run_usd,omitempty"`
	Cap    string       `json:"cap,omitempty"`
	Spent  *spentDetail `json:"spent,omitempty"`
	Budget string       `json:"budget,omitempty"`
	// Models are those on a subject of money now; Free says all of them cost nothing.
	Models  []modelDetail `json:"models,omitempty"`
	AllFree bool          `json:"all_free,omitempty"`
	Free    string        `json:"free,omitempty"`
}

type spentDetail struct {
	Today float64 `json:"today"`
	Month float64 `json:"month"`
	Text  string  `json:"text"`
}

type modelDetail struct {
	Name string `json:"name"`
	Free bool   `json:"free"`
}

// rightDetails are the rows of a right of a module on each subject it declares, or on subject. spec: DGATE-029
func (s *Service) rightDetails(ctx context.Context, act registry.Actor, in rightDetailsIn) ([]detail, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return nil, registry.Invalid("the manifest of %s does not load: %v", p.Name, err)
	}
	lang := registry.Lang(ctx)
	ws := words.In(lang)
	tr := func(t string) string { return manifest.Tr(ws, t) }
	mws := manifest.Words(ws, m, lang)
	out := []detail{}
	for _, d := range m.Rights {
		if d.Right != in.Right {
			continue
		}
		for _, subject := range d.What {
			if in.Subject != "" && subject != in.Subject || slices.ContainsFunc(out, func(x detail) bool { return x.Who == d.Whom() && x.Subject == subject }) {
				continue
			}
			v := detail{Right: manifest.RightName(d.Right), Who: d.Whom(), Subject: subject, Says: m.SaysOn(tr, d.Right, d.Who, subject),
				Why: manifest.Tr(mws, d.Why), Stops: stops(m, mws, d.Right, d.Whom(), subject)}
			if upgrade.Traced(d.Why) {
				v.Why = s.description(ctx, p, m)
			}
			if err := s.detail(ctx, p, m, tr, mws, &v); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil, registry.NotFound("module %s declares no right %s on %s", p.Name, in.Right, cmp.Or(in.Subject, "anything"))
	}
	return out, nil
}

// detail fills in what a right of its kind says beyond its line and why.
func (s *Service) detail(ctx context.Context, p db.Project, m *manifest.Manifest, tr func(string) string, mws map[string]string, v *detail) error {
	switch string(v.Right) {
	case manifest.Network:
		v.Data = s.dataOf(ctx, p, m, tr, mws)
		went, err := s.went(ctx, p, v.Who, v.Subject)
		v.Went = went
		return err
	case manifest.Data:
		shown := v.Subject
		if !slices.Contains(m.Services(), v.Subject) && !m.Posts(registry.Need{Right: manifest.Data, Subject: v.Subject}) {
			shown = s.dataName(ctx, p.WorkspaceID, tr, v.Subject)
			v.Says = manifest.Says(tr, manifest.Data, "", []string{shown})
		}
		v.Data = []string{shown}
		for _, d := range m.Rights {
			if d.Right == manifest.Network {
				v.To = append(v.To, d.What...)
			}
		}
		if i := slices.Index(v.To, "*"); i >= 0 {
			v.To[i] = tr(manifest.AnySite)
		}
	case manifest.Send:
		v.Says = manifest.Says(tr, manifest.Send, "", []string{s.commandTitle(ctx, p, v.Subject)})
	case manifest.Money:
		return s.money(ctx, p, m, tr, v)
	}
	return nil
}

// dataOf are the module's data that may go out where it reaches: its collections, its folders and the data of
// others it reads, by name.
func (s *Service) dataOf(ctx context.Context, p db.Project, m *manifest.Manifest, tr func(string) string, mws map[string]string) []string {
	var out []string
	for _, c := range m.Collections {
		out = append(out, manifest.Tr(mws, c.Name))
	}
	for _, d := range m.Rights {
		if d.Right == manifest.Files {
			out = append(out, d.What...)
		}
	}
	for _, subject := range m.DataOf() {
		if !slices.Contains(m.Services(), subject) {
			out = append(out, s.dataName(ctx, p.WorkspaceID, tr, subject))
		}
	}
	return out
}

// went are the hosts the journal keeps of a module reaching subject as who, the newest first, at most 10.
func (s *Service) went(ctx context.Context, p db.Project, who, subject string) ([]string, error) {
	days := settings.Keep(ctx, s.St.Q, p.WorkspaceID, 0, "keep_runs_days")
	since := store.Time(s.St.Now().Add(-time.Duration(days) * 24 * time.Hour))
	calls, err := s.St.Q.ListProjectReachesSince(ctx, db.ListProjectReachesSinceParams{ProjectID: store.ID(p.ID), Need: manifest.Network,
		Outcome: gateway.Reached, Since: since, Lim: wentScan})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range calls {
		var params struct{ Who string }
		_ = json.Unmarshal([]byte(c.Params), &params)
		if manifest.WhomOf(manifest.Network, params.Who) != who || slices.Contains(out, c.Subject) || !manifest.Covers(manifest.Network, subject, c.Subject) {
			continue
		}
		if out = append(out, c.Subject); len(out) == 10 {
			break
		}
	}
	return out, nil
}

// wentScan is how many of the newest reaches of a module went looks through.
const wentScan = 200

// money says what a run may spend on a subject, what the module spent today and this month, its daily budget, and
// the models on the subject now, each free or paid.
func (s *Service) money(ctx context.Context, p db.Project, m *manifest.Manifest, tr func(string) string, v *detail) error {
	v.RunUSD = m.RunUSD(registry.Need{Right: manifest.Money, Subject: v.Subject})
	v.Cap = tr("the manifest sets no cap on a run")
	if v.RunUSD > 0 {
		v.Cap = fmt.Sprintf(tr("at most %s a run"), money.Dollars(v.RunUSD))
	}
	now := s.St.Now()
	local := now.In(settings.Zone(ctx, s.St.Q, p.WorkspaceID))
	y, mo, d := local.Date()
	spent := &spentDetail{}
	for _, at := range []struct {
		from time.Time
		sum  *float64
	}{{time.Date(y, mo, d, 0, 0, 0, 0, local.Location()), &spent.Today}, {time.Date(y, mo, 1, 0, 0, 0, 0, local.Location()), &spent.Month}} {
		r, err := s.St.Q.ProjectSpendSince(ctx, db.ProjectSpendSinceParams{ProjectID: store.ID(p.ID), Since: store.Time(at.from)})
		if err != nil {
			return err
		}
		*at.sum = r.CostUsd
	}
	spent.Text = fmt.Sprintf(tr("spent today %s, this month %s"), money.Dollars(spent.Today), money.Dollars(spent.Month))
	v.Spent = spent
	day, err := process.Budgeted(ctx, s.St.Q, p.WorkspaceID, p.ID, now)
	if err != nil {
		return err
	}
	var budget []string
	if day.Tokens > 0 {
		budget = append(budget, fmt.Sprintf(tr("%d tokens"), day.Tokens))
	}
	if day.USD > 0 {
		budget = append(budget, money.Dollars(day.USD))
	}
	if len(budget) > 0 {
		v.Budget = fmt.Sprintf(tr("daily budget: %s"), strings.Join(budget, " · "))
	}
	names, free, err := s.Models.OnMoney(ctx, s.St.Q, p.WorkspaceID, p.ID, v.Subject)
	if err != nil {
		return err
	}
	for i, name := range names {
		v.Models = append(v.Models, modelDetail{Name: name, Free: free[i]})
	}
	if v.AllFree = len(names) > 0 && !slices.Contains(free, false); v.AllFree {
		v.Free = tr("Nothing is spent: every model on it is free or local")
	}
	return nil
}

// stops are the commands and tools of a module a no to a right on subject stops, by title in its words: those that
// need it, the programs or agents whose way out it is, the model commands of a subject of money.
func stops(m *manifest.Manifest, mws map[string]string, right, who, subject string) []string {
	var out []string
	add := func(title, name string) {
		if t := manifest.Tr(mws, cmp.Or(title, name)); !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	called, service := slices.Contains(m.Called(), subject), slices.Contains(m.Services(), subject)
	for _, c := range m.Commands {
		kind := c.Executor.Type
		switch {
		case right == manifest.Send && subject == c.Name,
			right == manifest.Money && kind == "model" && cmp.Or(c.Executor.Model, "@"+c.Executor.Kind) == subject,
			right == manifest.Money && called && (kind == "script" || kind == "agent"),
			right == manifest.Network && who == manifest.Programs && kind == "script",
			right == manifest.Network && who == manifest.Agents && kind == "agent",
			right == manifest.Login && kind == "agent",
			slices.Contains([]string{manifest.Data, manifest.Files, manifest.Modules}, right) && !service && (kind == "script" || kind == "agent"):
			add(c.Title, c.Name)
		}
	}
	for _, t := range m.Tools.HTTP {
		if r, on := manifest.ToolRight(t, m.Login(t)); r == right && (right != manifest.Network || who == manifest.Programs) && manifest.Covers(right, subject, on) {
			add(t.Title, t.Name)
		}
	}
	return out
}

func (s *Service) detailCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("right_details_list", "Details of a right",
			"Lists what a right of a module on each subject it declares, or on subject, means: what it lets the module do, why in the module's words, which of its data may go out and where, the hosts it reached (newest 10 the journal keeps), what a no stops; for money the cap of a run, the spend of today and this month, the daily budget and the models on the subject now, each free or paid.",
			registry.OwnerOnly, s.rightDetails).Enum("right", manifest.Names()...).
			On(events.Projects, events.Documents, events.Calls, events.Usage, events.Settings, events.Models, events.Assignments),
	}
}
