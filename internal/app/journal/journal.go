// Package journal reads what deck did: the calls of the gateway, the spend of model calls and the runs by day.
package journal

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/money"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

// Service reads the journal.
type Service struct {
	St *store.Store
	// Payers give the account each model of the workspace of an actor spends on (app/models).
	Payers func(ctx context.Context, act registry.Actor) func(model string) payer
	// Explain is how the gateway would decide a call now.
	Explain func(ctx context.Context, act registry.Actor, command string, input json.RawMessage) (gateway.Verdict, error)
	// Lookup is a command of the registry by its full name.
	Lookup func(ctx context.Context, workspace int64, name string) (*registry.Command, error)
}

type callsListIn struct {
	Project string `type:"project" opt:"" desc:"Project name; without it an agent of a project gets its own, the owner and the master every project"`
	Outcome string `opt:"" desc:"Only this outcome: done, rejected, waiting, expired, unknown, making, started, or reached for the hosts the programs of a box reached"`
	Limit   int64  `opt:"" desc:"At most this many, 200 by default"`
	Process int64  `opt:"" desc:"Only the calls of this process"`
}

// callRow is a call of the gateway: who called what, with the right it needed, and how it ended.
type callView struct {
	ID      int64  `json:"id"`
	Tool    string `json:"tool"`
	Actor   string `json:"actor"`
	Project string `json:"project"`
	Process int64  `json:"process"`
	// Need is the right of deck's catalog the call needed, empty for one that stayed in deck, and Subject what it was
	// on; Count is how many requests a line of the door counts, one for a call.
	Need       string `json:"need"`
	Subject    string `json:"subject,omitempty"`
	Count      int64  `json:"count"`
	Outcome    string `json:"outcome"`
	ExternalID string `json:"external_id"`
	Error      string `json:"error"`
	Params     string `json:"params"`
	CreatedAt  string `json:"created_at"`
}

// callsList is the journal of gateway calls of the workspace, newest first: who called what and how it ended.
func (s *Service) callsList(ctx context.Context, act registry.Actor, in callsListIn) ([]callView, error) {
	project, err := access.Filter(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	rows, err := s.St.Q.ListWorkspaceToolCalls(ctx, db.ListWorkspaceToolCallsParams{WorkspaceID: act.Workspace, ProjectID: project,
		Outcome: in.Outcome, ProcessID: in.Process, Lim: registry.Limit(in.Limit, 200, 500)})
	if err != nil {
		return nil, err
	}
	names, err := access.Names(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	out := make([]callView, 0, len(rows))
	for _, c := range rows {
		out = append(out, callView{ID: c.ID, Tool: c.Tool, Actor: c.Actor, Project: names[c.ProjectID.Int64], Process: c.ProcessID.Int64,
			Need: c.Need, Subject: c.Subject, Count: c.Count, Outcome: c.Outcome, ExternalID: c.ExternalID, Error: c.Error, Params: c.Params, CreatedAt: c.CreatedAt})
	}
	return out, nil
}

// spendRow is what model calls of a command on a provider and model used up.
type SpendView struct {
	Project string `json:"project"`
	Command string `json:"command"`
	// Title is what the command does in the owner's words, its name when deck knows no such command.
	Title    string `json:"title"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Calls    int64  `json:"calls"`
	// Unpriced are the paid calls deck knows no cost of, left out of CostUSD.
	Unpriced        int64   `json:"unpriced"`
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CacheReadTokens int64   `json:"cache_read_tokens"`
	CostUSD         float64 `json:"cost_usd"`
	// SubscriptionUSD is what the calls on a subscription would cost, an estimate out of CostUSD; Subscription says
	// some calls were on one.
	SubscriptionUSD float64 `json:"subscription_usd"`
	Subscription    bool    `json:"subscription"`
	LastAt          string  `json:"last_at"`
}

type spendListIn struct {
	Project string `type:"project" opt:"" desc:"Only the model calls of this project"`
	Period  string `opt:"" enum:"day|week|month" desc:"Only the last day, 7 or 30 days"`
	By      string `opt:"" enum:"model" desc:"model: one row a model"`
}

// since is the start of a period back from now, empty for all time.
func since(now time.Time, period string) string {
	days := map[string]int{"day": 1, "week": 7, "month": 30}[period]
	if days == 0 {
		return ""
	}
	return store.Time(now.AddDate(0, 0, -days))
}

// payer is the account a model spends on in the shape app/models declares as Payer.
type payer = struct {
	Account, Limit, Label string
	Place                 int
}

// Spend is spend_list by model over a period (day, week or month) with the calls each model refused for a limit, in
// the shape app/models reads.
func (s *Service) Spend(ctx context.Context, act registry.Actor, period string) ([]money.Spent, error) {
	rows, err := s.spendList(ctx, act, spendListIn{Period: period, By: "model"})
	if err != nil {
		return nil, err
	}
	refused, err := s.St.Q.RefusalsSince(ctx, db.RefusalsSinceParams{WorkspaceID: act.Workspace, Since: since(s.St.Now(), period)})
	if err != nil {
		return nil, err
	}
	out := make([]money.Spent, 0, len(rows)+len(refused))
	for _, r := range rows {
		out = append(out, money.Spent{Model: r.Provider, Calls: r.Calls, Unpriced: r.Unpriced, Tokens: r.InputTokens + r.OutputTokens, CostUSD: r.CostUSD})
	}
	for _, r := range refused {
		i := slices.IndexFunc(out, func(m money.Spent) bool { return m.Model == r.Provider })
		if i < 0 {
			out, i = append(out, money.Spent{Model: r.Provider}), len(out)
		}
		out[i].Refused, out[i].RefusedAt = r.Refused, r.LastAt
	}
	return out, nil
}

// spendList is the tokens and cost of model calls by project, command, provider and model, the largest first.
func (s *Service) spendList(ctx context.Context, act registry.Actor, in spendListIn) ([]SpendView, error) {
	by := int64(0)
	if in.By == "model" {
		by = 1
	}
	rows, err := s.St.Q.SpendByCommand(ctx, db.SpendByCommandParams{WorkspaceID: act.Workspace, ByModel: by, Since: since(s.St.Now(), in.Period)})
	if err != nil {
		return nil, err
	}
	names, err := access.Names(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	lang := registry.Lang(ctx)
	out := make([]SpendView, 0, len(rows))
	for _, r := range rows {
		if in.Project != "" && names[r.ProjectID] != in.Project {
			continue
		}
		title := r.Command
		if c, err := s.Lookup(ctx, act.Workspace, names[r.ProjectID]+"."+r.Command); r.Command != "" && err == nil {
			title = cmp.Or(c.Titled(lang), r.Command)
		}
		out = append(out, SpendView{Project: names[r.ProjectID], Command: r.Command, Title: title, Provider: r.Provider, Model: r.Model, Calls: r.Calls,
			Unpriced: r.Unpriced, InputTokens: r.InputTokens, OutputTokens: r.OutputTokens, CacheReadTokens: r.CacheReadTokens, CostUSD: r.CostUsd,
			SubscriptionUSD: r.SubscriptionUsd, Subscription: r.Subscription != 0, LastAt: r.LastAt})
	}
	return out, nil
}

type spendDaysListIn struct {
	Days int64  `opt:"" desc:"Days back from today, 1 to 366; 30 by default"`
	By   string `opt:"" enum:"day|provider|project|project_provider" desc:"day: a row for every day, the empty ones too; provider, project or each provider of each project: their totals over the days"`
	Lang string `opt:"" desc:"Language of the titles of the projects, such as ru; English without one"`
}

// spendDailyRow is the model calls of a day, a provider or a project; Age is how many days back the day is.
type spendDayView struct {
	Day      string `json:"day,omitempty"`
	Age      int64  `json:"age"`
	Provider string `json:"provider,omitempty"`
	// Account is the title of the account the model spends on and Limit the line of its limits, by provider only.
	Account string `json:"account,omitempty"`
	Limit   string `json:"limit,omitempty"`
	Project string `json:"project,omitempty"`
	// Title is the project in the owner's words, deck's own work and the master's as Deki; by provider, the model's.
	Title        string  `json:"title,omitempty"`
	Calls        int64   `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	Tokens       int64   `json:"tokens"`
	CostUSD      float64 `json:"cost_usd"`
	// SubscriptionUSD is what the calls on a subscription would cost, an estimate out of CostUSD.
	SubscriptionUSD float64 `json:"subscription_usd"`
	Subscription    bool    `json:"subscription"`
	// Runs and Scheduled are the processes a model ran over the days, those of a schedule apart; by provider only.
	Runs      int64 `json:"runs"`
	Scheduled int64 `json:"scheduled"`
	// Share is the part of all tokens of the days, from 0 to 1.
	Share float64 `json:"share"`
	// Icon is the icon of a project; Models what each model of a project or a day spent, a line each, or a model's own.
	Icon   string `json:"icon,omitempty"`
	Models string `json:"models,omitempty"`
}

// spent is what a model spent: its money and tokens.
type spent struct {
	cost, sub float64
	tokens    int64
}

// spentLines are the models of a row by what they spent, the dearest and then the busiest first, a line each.
func spentLines(by map[string]*spent, max int, label func(string) payer) string {
	names := slices.Collect(maps.Keys(by))
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(by[b].cost+by[b].sub, by[a].cost+by[a].sub), cmp.Compare(by[b].tokens, by[a].tokens), strings.Compare(a, b))
	})
	var lines []string
	for i, n := range names {
		if i == max {
			lines = append(lines, fmt.Sprintf("… %d more", len(names)-max))
			break
		}
		lines = append(lines, label(n).Label+" — "+by[n].line())
	}
	return strings.Join(lines, "\n")
}

// line is the money and tokens of what a model spent.
func (s spent) line() string {
	return s.sum() + " · " + compact(s.tokens)
}

// sum is the money a model spent; one on a subscription spends none, so it is the estimate.
func (s spent) sum() string {
	if s.cost == 0 && s.sub > 0 {
		return "≈" + money.Dollars(s.sub)
	}
	return money.Dollars(s.cost)
}

// counted is the line of a model's account: its money, its tokens and its runs, each count with its word.
func counted(ws map[string]string, s spent, runs int64) string {
	run := manifest.TrText(ws, fmt.Sprintf("%d runs", runs))
	if runs == 1 {
		run = manifest.TrText(ws, "1 run")
	}
	return s.sum() + " · " + manifest.TrText(ws, fmt.Sprintf("%s tokens", compact(s.tokens))) + " · " + run
}

// compact is a count of tokens in short, such as 33.6M.
func compact(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	}
	return fmt.Sprint(n)
}

// window is the start of the first of the last days of the owner, as stored, and the days in order, oldest first.
func (s *Service) window(loc *time.Location, days int64) (string, []string) {
	if days < 1 || days > 366 {
		days = 30
	}
	y, m, d := s.St.Now().In(loc).Date()
	first := time.Date(y, m, d-int(days-1), 0, 0, 0, 0, loc)
	out := make([]string, 0, days)
	for i := range int(days) {
		out = append(out, first.AddDate(0, 0, i).Format(time.DateOnly))
	}
	return store.Time(first), out
}

// day is the day of the owner in loc a minute of the base, 2006-01-02T15:04 in UTC, falls on.
func day(loc *time.Location, minute string) string {
	t, err := time.Parse("2006-01-02T15:04", minute)
	if err != nil {
		return ""
	}
	return t.In(loc).Format(time.DateOnly)
}

// spendDaily is the tokens and cost of model calls of the last days by day, provider, project or both.
func (s *Service) spendDaily(ctx context.Context, act registry.Actor, in spendDaysListIn) ([]spendDayView, error) {
	loc := settings.Zone(ctx, s.St.Q, act.Workspace)
	since, days := s.window(loc, in.Days)
	rows, err := s.St.Q.SpendSince(ctx, db.SpendSinceParams{WorkspaceID: act.Workspace, Since: since})
	if err != nil {
		return nil, err
	}
	by := map[string]*spendDayView{}
	var order []string
	add := func(key string, r db.SpendSinceRow, base spendDayView) {
		row, ok := by[key]
		if !ok {
			row = &base
			by[key] = row
			order = append(order, key)
		}
		row.Calls += r.Calls
		row.InputTokens += r.InputTokens
		row.OutputTokens += r.OutputTokens
		row.Tokens += r.InputTokens + r.OutputTokens
		row.CostUSD += r.CostUsd
		row.SubscriptionUSD += r.SubscriptionUsd
		row.Subscription = row.Subscription || r.Subscription != 0
	}
	if in.By == "" || in.By == "day" {
		for i, d := range days {
			by[d] = &spendDayView{Day: d, Age: int64(len(days) - 1 - i)}
		}
		order = days
	}
	var total int64
	models := map[string]map[string]*spent{}
	for _, r := range rows {
		if r.Project == registry.Master {
			// The master is Deki, as deck's own work is.
			r.Project = ""
		}
		total += r.InputTokens + r.OutputTokens
		key := r.Project
		if in.By == "" || in.By == "day" {
			key = day(loc, r.Minute)
		}
		if models[key] == nil {
			models[key] = map[string]*spent{}
		}
		m := models[key][r.Provider]
		if m == nil {
			m = &spent{}
			models[key][r.Provider] = m
		}
		m.cost += r.CostUsd
		m.sub += r.SubscriptionUsd
		m.tokens += r.InputTokens + r.OutputTokens
		switch in.By {
		case "provider":
			add(r.Provider, r, spendDayView{Provider: r.Provider})
		case "project":
			add(r.Project, r, spendDayView{Project: r.Project})
		case "project_provider":
			add(r.Project+"\x00"+r.Provider, r, spendDayView{Project: r.Project, Provider: r.Provider})
		default:
			if d := day(loc, r.Minute); by[d] != nil {
				add(d, r, spendDayView{})
			}
		}
	}
	if in.By == "provider" {
		runs, err := s.St.Q.RunsSince(ctx, db.RunsSinceParams{WorkspaceID: act.Workspace, Since: since})
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			if r.Provider == "" {
				continue
			}
			row, ok := by[r.Provider]
			if !ok {
				row = &spendDayView{Provider: r.Provider}
				by[r.Provider] = row
				order = append(order, r.Provider)
			}
			row.Runs, row.Scheduled = row.Runs+r.Runs, row.Scheduled+r.Scheduled
		}
	}
	titles, icons, ws := s.titles(ctx, act, in), s.icons(ctx, act), words.In(registry.Lang(ctx))
	pay := func(model string) payer { return payer{Label: model} }
	if s.Payers != nil {
		pay = s.Payers(ctx, act)
	}
	place := map[string]int{}
	out := make([]spendDayView, 0, len(order))
	for _, k := range order {
		row := *by[k]
		if row.Provider != "" {
			p := pay(row.Provider)
			row.Account, row.Limit, place[row.Provider] = p.Account, p.Limit, p.Place
		}
		if in.By == "project" || in.By == "project_provider" {
			row.Title, row.Icon = titles(row.Project), icons(row.Project)
		}
		switch in.By {
		case "project":
			row.Models = spentLines(models[row.Project], 8, pay)
		case "", "day":
			row.Models = spentLines(models[row.Day], 6, pay)
		case "provider":
			row.Title = pay(row.Provider).Label
			row.Models = counted(ws, spent{cost: row.CostUSD, sub: row.SubscriptionUSD, tokens: row.Tokens}, row.Runs)
		}
		if total > 0 {
			row.Share = math.Round(float64(row.Tokens)*1000/float64(total)) / 1000
		}
		out = append(out, row)
	}
	if in.By != "" && in.By != "day" {
		slices.SortFunc(out, func(x, y spendDayView) int {
			return cmp.Or(cmp.Compare(y.Tokens, x.Tokens), cmp.Compare(y.Runs, x.Runs))
		})
		// By model, the models of an account stand together, the dearest first.
		if in.By == "provider" {
			slices.SortStableFunc(out, func(x, y spendDayView) int {
				return cmp.Or(cmp.Compare(place[x.Provider], place[y.Provider]), cmp.Compare(y.CostUSD, x.CostUSD))
			})
		}
	}
	return out, nil
}

// icons give the icon of a project by its name; deck's own work wears Deki's.
func (s *Service) icons(ctx context.Context, act registry.Actor) func(string) string {
	seen := map[string]string{}
	return func(name string) string {
		if name == "" {
			return "sparkles"
		}
		if i, ok := seen[name]; ok {
			return i
		}
		i := "box"
		if p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: name}); err == nil {
			if m, err := docs.Manifest(ctx, s.St.Q, p); err == nil {
				_, icon, _ := manifest.Nav(name, m, nil)
				i = cmp.Or(icon, i)
			}
		}
		seen[name] = i
		return i
	}
}

// titles give the title of a project by its name in the owner's words; deck's own work is Deki.
func (s *Service) titles(ctx context.Context, act registry.Actor, in spendDaysListIn) func(string) string {
	ws, named := words.In(registry.Lang(ctx)), settings.Named(ctx, s.St.Q, act.Workspace)
	seen := map[string]string{}
	return func(name string) string {
		if name == "" {
			return named(ws, manifest.Tr(ws, "Deki"))
		}
		if t, ok := seen[name]; ok {
			return t
		}
		t := name
		if p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: name}); err == nil {
			if m, err := docs.Manifest(ctx, s.St.Q, p); err == nil {
				t, _, _ = manifest.Nav(name, m, manifest.Words(ws, m, registry.Lang(ctx)))
			}
		}
		seen[name] = t
		return t
	}
}

// Commands are the commands of the journal.
func (s *Service) Commands() []*registry.Command {
	return append(s.explainCommands(),
		registry.Read("calls_list", "Journal of calls",
			"Lists the calls of the gateway, newest first: tool, who, project, process, the right of deck's catalog it needed (empty for one that stayed in deck), outcome, external id and error; params only of calls that needed a right.",
			registry.OwnerOnly, s.callsList).On(events.Calls),
		registry.Read("spend_list", "Spend",
			"Lists the tokens and cost of model calls by project, command, provider and model, the largest first.",
			registry.OwnerSide, s.spendList).Brief("project", "command", "model", "cost_usd").On(events.Usage),
		registry.Read("spend_days_list", "Spend by day",
			"Gives the tokens, calls and cost of model calls of the last days: a row for every day, or the totals of each provider or project with their share; by provider also the runs each model did, the account it spends on with the line of its limits.",
			registry.OwnerSide, s.spendDaily).Brief("day", "account", "cost_usd").On(events.Usage, events.Processes, events.Projects, events.Settings).
			Follows(registry.Deck("models_list")),
	)
}
