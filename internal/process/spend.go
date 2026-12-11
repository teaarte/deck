package process

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"deck2/internal/money"
	"deck2/internal/provider"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// ModelCall is one call of a model for the journal of model calls: of a process when it has one, else of a project.
type ModelCall struct {
	Workspace, Project, Process int64
	// Provider is what the call is shown by: a model of deck's settings, or the provider of an agent turn.
	Provider     string
	Usage        provider.Usage
	Subscription bool
	// Command names a call without a process, such as a self-check; Refused is a call the model refused for a limit.
	Command string
	Refused bool
}

// LogModelCall is the one writer of the journal of model calls; a call of a provider that counts only the session
// costs what the session grew by since its last call, or all of it when the count started over.
func LogModelCall(ctx context.Context, q *db.Queries, c ModelCall, now string) error {
	u := c.Usage
	if u.CostUSD == nil && u.SessionCostUSD != nil && c.Process == 0 {
		u.CostUSD = u.SessionCostUSD
	}
	if u.CostUSD == nil && u.SessionCostUSD != nil {
		p, err := q.GetProcess(ctx, c.Process)
		if err != nil {
			return err
		}
		last, err := q.LastSessionCost(ctx, p.SessionID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		cost := *u.SessionCostUSD - last
		if cost < 0 {
			cost = *u.SessionCostUSD
		}
		u.CostUSD = &cost
	}
	return q.LogModelCall(ctx, db.LogModelCallParams{WorkspaceID: c.Workspace, ProjectID: store.ID(c.Project), ProcessID: store.ID(c.Process),
		ConnectionID: store.ID(u.Connection), Provider: c.Provider, RequestModel: u.RequestModel, ResponseModel: u.Model,
		InputTokens: u.Input, OutputTokens: u.Output, CacheReadTokens: u.CacheRead, CacheCreationTokens: u.CacheCreation,
		DurationMs: u.Duration.Milliseconds(), CostUsd: store.Cost(u.CostUSD), CreatedAt: now,
		SessionCostUsd: store.Cost(u.SessionCostUSD), Subscription: store.Bool(c.Subscription), Command: c.Command, Refused: store.Bool(c.Refused)})
}

// usage writes one model call of an agent turn; a model of deck's settings tells whether it is on a subscription.
func (r *Runner) usage(ctx context.Context, workspace, processID int64, pv provider.Provider, u provider.Usage) {
	r.answered(processID)
	LogUsage(ctx, r.st, ModelCall{Workspace: workspace, Process: processID, Usage: u}, pv, r.now())
}

// LogUsage keeps a call of the model of an agent turn of provider pv, in a transaction of its own: on a subscription
// when the provider or the model of its connection is one.
func LogUsage(ctx context.Context, st *store.Store, c ModelCall, pv provider.Provider, now time.Time) {
	_, c.Subscription = pv.(provider.Subscribed)
	c.Provider = pv.Name()
	err := st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if m, err := q.GetModelOf(ctx, db.GetModelOfParams{ConnectionID: c.Usage.Connection, Model: c.Usage.RequestModel}); c.Usage.Connection != 0 && err == nil {
			c.Subscription = m.Model.Subscription != 0
		}
		return LogModelCall(ctx, q, c, store.Time(now))
	})
	if err != nil {
		slog.Error("model call journal", "process", c.Process, "command", c.Command, "err", err)
	}
}

// Spent adds up what calls cost: the paid ones, nil when one has no price or there is none, and apart what those
// on a subscription would cost, nil when there is none with a price.
func Spent[T any](calls []T, of func(T) (cost sql.NullFloat64, subscription bool)) (paid, subscribed *float64) {
	sum, sub, priced, n, m := 0.0, 0.0, true, 0, 0
	for _, c := range calls {
		cost, s := of(c)
		switch {
		case s && cost.Valid:
			sub, m = sub+cost.Float64, m+1
		case !s:
			sum, priced, n = sum+cost.Float64, priced && cost.Valid, n+1
		}
	}
	if n > 0 && priced {
		paid = &sum
	}
	if m > 0 {
		subscribed = &sub
	}
	return paid, subscribed
}

// OnBudget is what a turn held by its module's daily budget waits on, beside the wait of a limit.
const OnBudget = "daily budget"

// Day is what a module used today against its daily budget, raised by the owner's additions: Over once either sum
// is spent or its paid calls with no price outnumber the additions, until the next midnight of the zone. spec: MDL-051
type Day struct {
	Tokens, Used, Unpriced int64
	USD, Paid              float64
	Over                   bool
	Until                  time.Time
}

// Budgeted reads a module's day; one with no budget is never over, and its day is read no further.
func Budgeted(ctx context.Context, q *db.Queries, workspace, project int64, now time.Time) (Day, error) {
	tokens, usd := settings.Budget(ctx, q, workspace, project)
	if tokens == 0 && usd == 0 {
		return Day{}, nil
	}
	local := now.In(settings.Zone(ctx, q, workspace))
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	times := 1 + settings.Added(ctx, q, workspace, project, midnight.Format(time.DateOnly))
	spent, err := q.ModuleSpendSince(ctx, db.ModuleSpendSinceParams{WorkspaceID: workspace, Since: store.Time(midnight), ProjectID: store.ID(project)})
	if err != nil {
		return Day{}, err
	}
	d := Day{Tokens: tokens * times, USD: usd * float64(times), Used: spent.Tokens, Paid: spent.CostUsd, Unpriced: spent.Unpriced,
		Until: midnight.AddDate(0, 0, 1)}
	d.Over = d.Tokens > 0 && d.Used >= d.Tokens || d.USD > 0 && (d.Paid >= d.USD || d.Unpriced >= times)
	return d, nil
}

// Budget is the day's budget as the owner reads it: its tokens and its dollars.
func (d Day) Budget() string {
	var out []string
	if d.Tokens > 0 {
		out = append(out, fmt.Sprintf("%d tokens", d.Tokens))
	}
	if d.USD > 0 {
		out = append(out, money.Dollars(d.USD))
	}
	return strings.Join(out, " and ")
}
