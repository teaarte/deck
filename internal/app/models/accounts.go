package models

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/words"
)

// label is how a model of the workspace reads to the owner: the name of its account, the model after it when the
// owner named the account and it holds more, and the node of one on a node. spec: MDL-045
func (p *pool) label(ctx context.Context, name string, tr func(string) string) string {
	base, node, at := provider.AtNode(name)
	if !at {
		base = name
	}
	if p.accounts == nil {
		p.accounts = map[string]string{}
		rows, _ := p.s.St.Q.ListModels(ctx, p.workspace)
		for _, r := range rows {
			p.accounts[r.Model.Name] = r.Connection.Name
		}
	}
	out, account := base, base
	if c, ok := p.accounts[base]; ok {
		account = c
	}
	switch t := p.name(ctx, account); {
	case account == base:
		out = t
	case t != account:
		out = t + " · " + strings.TrimPrefix(base, account+"/")
	}
	if at {
		out = fmt.Sprintf(tr("%s · on %s"), out, node)
	}
	return out
}

// name is the name the owner reads an account by, asked once.
func (p *pool) name(ctx context.Context, account string) string {
	if p.names == nil {
		p.names = map[string]string{}
	}
	v, ok := p.names[account]
	if !ok {
		v = p.s.Name(ctx, p.workspace, account)
		p.names[account] = v
	}
	return v
}

// ledger is what the read out tells the accounts: each model with its label, the works that go to it and why the fit
// of a work left it out, the works of the modules by their titles and, to the owner, who works on a login. spec: MDL-045
func (s *Service) ledger(ctx context.Context, act registry.Actor, b *Book, out *modelsView, lang string) provider.Ledger {
	l := provider.Ledger{Seats: make([]provider.Seat, 0, len(out.Models))}
	for _, m := range out.Models {
		l.Seats = append(l.Seats, provider.Seat{Name: m.Name, Login: m.Login, Connection: m.Connection, Agent: m.Agent, Kind: string(m.Kind),
			Logo: m.Logo, Status: m.Status, Error: m.Error, Label: m.Label, Places: m.Places, Left: b.left[m.Name]})
	}
	for _, w := range out.Work {
		if w.Role == "" {
			continue
		}
		j := provider.Job{Module: cmp.Or(w.ProjectTitle, "deck"), Title: w.Title, Role: w.Role, Project: w.Project, Command: w.Command,
			Fits: w.Choices, Now: w.Model, NowLabel: w.Label}
		if j.Now == "" && len(w.Models) > 0 {
			j.Now, j.NowLabel = w.Models[0], b.Label(w.Models[0])
		}
		l.Jobs = append(l.Jobs, j)
	}
	if !act.OwnerSide() {
		return l
	}
	ws := words.In(lang)
	l.Holders = func(cli, login string) []string {
		projects, err := s.St.Q.ListWorkspaceProjects(ctx, b.pool.workspace)
		if err != nil {
			return nil
		}
		var titles []string
		for _, p := range projects {
			po := b.pool.project(ctx, p.ID)
			if po.gErr != nil {
				continue
			}
			if declared, denied := po.onLogin(cli, login); declared && !denied {
				title, _, _ := manifest.Nav(p.Name, po.m, manifest.Words(ws, po.m, lang))
				titles = append(titles, title)
			}
		}
		return titles
	}
	return l
}
