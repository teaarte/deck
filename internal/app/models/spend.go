package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"deck2/internal/fault"
	"deck2/internal/health"
	"deck2/internal/modelproxy"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Spent is what the calls of a model spent over a period: Unpriced are those deck knows no cost of. An alias of an
// unnamed struct, so the journal gives it without importing models.
type Spent = struct {
	Model                   string
	Calls, Unpriced, Tokens int64
	CostUSD                 float64
	// Refused are the calls it refused for a limit, RefusedAt the last of them.
	Refused   int64
	RefusedAt string
}

// price is what a call cost by the price of its model per million of its unit when the API did not say; nil when the
// model has no price.
func price(m db.Model, u provider.Usage) *float64 {
	if m.Free != 0 {
		zero := 0.0
		return &zero
	}
	if !m.InputUsd.Valid && !m.OutputUsd.Valid && !m.CallUsd.Valid {
		return nil
	}
	in, out := float64(u.Input), float64(u.Output)
	switch m.Unit {
	case modelproxy.UnitChar:
		if u.Chars == 0 {
			return nil
		}
		in, out = float64(u.Chars), 0
	case modelproxy.UnitSecond:
		if u.Seconds == 0 {
			return nil
		}
		in, out = u.Seconds, 0
	}
	cost := in*m.InputUsd.Float64/1e6 + out*m.OutputUsd.Float64/1e6 + m.CallUsd.Float64
	return &cost
}

// answered keeps in the health of a model whether it answered its last call: one that did not is red with the model
// that takes its work, its first or next good answer green; a model in an agent has the health of its self-check.
func (s *Service) answered(ctx context.Context, m db.Model, next string, status int, onNode bool) {
	if m.ID != 0 && status >= 200 && status < 400 {
		s.Providers.Called(ctx, m.WorkspaceID, m.Name, false, 0, "")
	}
	failed := status <= 0 || modelproxy.Fallible(status)
	if m.ID == 0 || m.Agent != "" || !failed && status >= 400 || fault.OfStatus(fault.ModelStatus(status), true) == fault.ModelLimit {
		// A usage limit pauses the model by what its answer said, not red.
		return
	}
	if onNode && status == 0 {
		// Nothing reached the model: the node is off or refused its port, which the node's row tells.
		return
	}
	text := "did not answer"
	switch {
	case status < 0:
		text = "broke off after the request; a call that may have reached it goes to no other model"
	case status > 0:
		text = fmt.Sprintf("answered HTTP %d", status)
	}
	switch {
	case status < 0:
	case next != "":
		text = fmt.Sprintf("%s; %s takes its work", text, next)
	default:
		text = fmt.Sprintf("%s; no model of its assignment is after it", text)
	}
	if m.Kind == RoleSearch && status == 0 {
		text = fmt.Sprintf(searchGone, text)
	}
	subject, of := health.Model(m.Name), health.Of{Workspace: m.WorkspaceID}
	_ = s.St.Tx(context.WithoutCancel(ctx), func(ctx context.Context, q *db.Queries) error {
		if failed {
			_, err := health.Set(ctx, q, s.St.Now(), of, subject, health.Error, text)
			return err
		}
		if h, err := health.Get(ctx, q, of, subject); errors.Is(err, sql.ErrNoRows) || err == nil && h.Status == health.Error {
			_, err = health.Set(ctx, q, s.St.Now(), of, subject, health.OK, "")
			return err
		}
		return nil
	})
}

// record keeps a call of a model made past an agent in the journal of model calls, priced by its model when the
// API did not say; a call the model refused for a limit is kept as refused, with no use and no price.
func (s *Service) record(ctx context.Context, act registry.Actor, m db.Model, c db.Connection, status int, u *provider.Usage) {
	refused := fault.OfStatus(fault.ModelStatus(status), true) == fault.ModelLimit
	switch {
	case refused:
		u = &provider.Usage{}
	case u == nil && (status <= 0 || status >= 400):
		return
	case u == nil:
		u = &provider.Usage{}
	}
	if u.CostUSD == nil && !refused {
		u.CostUSD = price(m, *u)
	}
	u.Connection, u.RequestModel = c.ID, m.Model
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return process.LogModelCall(ctx, q, process.ModelCall{Workspace: act.Workspace, Project: act.ProjectID, Process: act.ProcessID,
			Provider: m.Name, Usage: *u, Subscription: m.Subscription != 0, Refused: refused}, store.Time(s.St.Now()))
	})
	if err != nil {
		slog.Error("model call journal", "connection", c.Name, "err", err)
	}
}

// Payer is the account a model spends on: its title, the line of its limits as its card shows it and its place among
// the accounts. An alias of an unnamed struct, so the journal gives it without importing models.
type Payer = struct {
	Account, Limit string
	Place          int
}

// Payers give the account each model of the workspace spends on, by the owner's list of accounts: the login of its
// CLI, else its connection, else its agent. spec: MDL-028
func (s *Service) Payers(ctx context.Context, act registry.Actor) func(model string) Payer {
	out, err := s.modelsList(ctx, act, modelsListIn{})
	of := map[string]Payer{}
	if err != nil {
		slog.Error("spend accounts", "err", err)
	}
	place := map[string]int{}
	for i, a := range out.Accounts {
		place[a.Name] = i
	}
	for _, m := range out.Models {
		for _, name := range []string{m.Login, m.Connection, m.Agent} {
			if i, ok := place[name]; ok && name != "" {
				a := out.Accounts[i]
				of[m.Name] = Payer{Account: a.Title, Limit: a.Limit, Place: i}
				break
			}
		}
	}
	return func(model string) Payer {
		if p, ok := of[model]; ok {
			return p
		}
		return Payer{Place: len(out.Accounts)}
	}
}
