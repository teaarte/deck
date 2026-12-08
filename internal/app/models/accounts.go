package models

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/provider"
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

// seats are the models a read listed as the account view reads them: the kinds of work each fits, the defaults of
// the workspace it serves and the modules its work is in.
func seats(out *modelsView) []provider.Seat {
	list := make([]provider.Seat, 0, len(out.Models))
	for _, m := range out.Models {
		v := provider.Seat{Name: m.Name, Login: m.Login, Connection: m.Connection, Agent: m.Agent, Status: m.Status, Error: m.Error,
			Can: Roles(m), Serves: []string{}}
		for _, a := range out.Assignments {
			if a.Project == "" && a.Command == "" && slices.Contains(a.Models, m.Name) && !slices.Contains(v.Serves, a.Role) {
				v.Serves = append(v.Serves, a.Role)
			}
		}
		for _, p := range m.Places {
			if module, _, _ := strings.Cut(p, " · "); !slices.Contains(v.Modules, module) {
				v.Modules = append(v.Modules, module)
			}
		}
		list = append(list, v)
	}
	return list
}
