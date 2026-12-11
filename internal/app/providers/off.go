package providers

import (
	"cmp"
	"context"

	"deck2/internal/health"
	"deck2/internal/modelproxy"
	"deck2/internal/provider"
	"deck2/internal/provider/acp"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store/db"
)

// Off is why a provider of a workspace takes no work: health.Missing, or health.Off when the owner turned off an
// account it works through; empty when it is on. On a node only a CLI login is an account of its own.
func (s *Service) Off(ctx context.Context, workspace int64, name string) string {
	base, node, at := provider.AtNode(name)
	if !at {
		base = name
	}
	through := []string{name}
	pv := s.builtinNamed(base)
	if row, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: base}); err == nil {
		switch {
		case row.Connection.Api == modelproxy.APICLI:
			pv = s.builtinNamed(row.Model.Agent)
			login := row.Connection.Name
			if at {
				login += "@" + node
			}
			through = append(through, login)
		case row.Model.Agent != "":
			through = append(through, row.Connection.Name, row.Model.Agent)
			if !at && !s.Installed(row.Model.Agent) {
				return health.Missing
			}
		default:
			through = append(through, row.Connection.Name)
		}
	}
	if i, ok := pv.(provider.Installed); ok && !at && !i.Installed() {
		return health.Missing
	}
	offs := settings.Offs(ctx, s.St.Q, workspace)
	for _, account := range through {
		if offs[account] != "" {
			return health.Off
		}
	}
	return ""
}

// MemoryOff are the settings each agent of deck turns its own memory off with, by the name the owner knows it by.
func (s *Service) MemoryOff() map[string][]string {
	out := map[string][]string{"Goose": acp.MemoryOff}
	for _, pv := range s.Builtin {
		if f, ok := pv.(provider.Forgetter); ok {
			out[cmp.Or(cliTitles[pv.Name()], pv.Name())] = f.MemoryOff()
		}
	}
	return out
}

// resting says a built-in provider is checked by no workspace: its program is missing, or every workspace turned it
// off.
func (s *Service) resting(ctx context.Context, pv provider.Provider) bool {
	if i, ok := pv.(provider.Installed); ok && !i.Installed() {
		return true
	}
	spaces, _ := s.St.Q.ListWorkspaces(ctx)
	for _, ws := range spaces {
		if s.Off(ctx, ws, pv.Name()) == "" {
			return false
		}
	}
	return len(spaces) > 0
}

type providerSwitchIn struct {
	Provider string `desc:"A built-in provider: claude-code or codex"`
	Off      bool   `desc:"True turns it off, false on again"`
}

// providerSwitch turns a built-in provider off or on for the workspace, as account_switch does any account.
func (s *Service) providerSwitch(ctx context.Context, act registry.Actor, in providerSwitchIn) (any, error) {
	if _, ok := s.builtinNamed(in.Provider).(provider.SelfChecker); !ok {
		return nil, registry.Invalid("%q is no built-in provider; a model of an agent is removed in Settings → Models", in.Provider)
	}
	if _, err := s.accountSwitch(ctx, act, accountSwitchIn{Name: in.Provider, Off: in.Off}); err != nil {
		return nil, err
	}
	return map[string]any{"provider": in.Provider, "off": in.Off}, nil
}

// What an account is, by what removing it does: signed out, kept off, or deleted with what is its own.
const (
	byBuiltin = "builtin"
	byNode    = "node"
	byShipped = "shipped"
	byLogin   = "login"
	byKey     = "key"
	byAgent   = "agent"
)

// account is what an account of a workspace is by its name, with its connection when it is one. spec: MDL-045
func (s *Service) account(ctx context.Context, workspace int64, name string) (string, db.Connection, error) {
	if base, node, at := provider.AtNode(name); at {
		if _, ok := s.builtinNamed(base).(provider.SelfChecker); ok {
			if _, err := s.NodeNamed(ctx, workspace, node); err == nil {
				return byNode, db.Connection{}, nil
			}
		}
		return "", db.Connection{}, registry.NotFound("no account %q", name)
	}
	if _, ok := s.builtinNamed(name).(provider.SelfChecker); ok {
		return byBuiltin, db.Connection{}, nil
	}
	if c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: workspace, Name: name}); err == nil {
		switch {
		case added(c):
			return byLogin, c, nil
		case c.Api == modelproxy.APICLI:
			return byBuiltin, c, nil
		}
		return byKey, c, nil
	}
	if _, ok := acp.Shipped[name]; ok {
		return byShipped, db.Connection{}, nil
	}
	if _, err := s.St.Q.GetACPAgent(ctx, name); err == nil {
		return byAgent, db.Connection{}, nil
	}
	return "", db.Connection{}, registry.NotFound("no account %q", name)
}

type accountSwitchIn struct {
	Name string `desc:"The account: a login of a CLI (claude-code, claude-code-2, claude-code@Mac on a node), a connection of a key or an ACP agent"`
	Off  bool   `desc:"True turns it off, false on again; on brings back one removed"`
}

// accountSwitch turns an account off or on for the workspace: off, it takes no work, the work on it goes on to the
// next of its chain, and its models are not offered. spec: MDL-045
func (s *Service) accountSwitch(ctx context.Context, act registry.Actor, in accountSwitchIn) (any, error) {
	kind, _, err := s.account(ctx, act.Workspace, in.Name)
	if err != nil {
		return nil, err
	}
	if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return settings.SetProviderOff(ctx, q, act.Workspace, in.Name, in.Off)
	}); err != nil {
		return nil, err
	}
	if in.Off && kind == byBuiltin {
		if err := s.rest(ctx, in.Name); err != nil {
			return nil, err
		}
	}
	if !in.Off {
		s.startCheck(in.Name, true)
	}
	return map[string]any{"name": in.Name, "off": in.Off}, nil
}

// rest drops the health of a built-in provider no workspace checks any more.
func (s *Service) rest(ctx context.Context, name string) error {
	if pv := s.builtinNamed(name); pv == nil || !s.resting(ctx, pv) {
		return nil
	}
	return s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return health.Clear(ctx, q, health.Of{}, health.Provider(name))
	})
}

type accountDeleteIn struct {
	Name string `desc:"The account, as account_switch names it"`
}

// accountDelete removes an account: one the owner added with what is its own; the built-in login of a CLI signed
// out, and one on a node or an agent deck ships, off with no card until account_switch turns it on. spec: MDL-045
func (s *Service) accountDelete(ctx context.Context, act registry.Actor, in accountDeleteIn) (any, error) {
	kind, c, err := s.account(ctx, act.Workspace, in.Name)
	switch {
	case err != nil:
		return nil, err
	case kind == byKey:
		return s.connectionDelete(ctx, act, connectionDeleteIn{Name: in.Name})
	case kind == byLogin:
		return s.loginDelete(ctx, act, c)
	case kind == byAgent:
		return s.agentDelete(ctx, act, agentDeleteIn{Name: in.Name})
	}
	if err := s.checkEnded(ctx, in.Name); err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if kind == byBuiltin {
			active, err := q.CountActiveOnProvider(ctx, db.CountActiveOnProviderParams{Provider: in.Name, WorkspaceID: act.Workspace})
			if err != nil {
				return err
			}
			if active > 0 {
				return registry.Invalid("%d processes still run on %s; stop them or let them finish first", active, in.Name)
			}
		}
		return settings.RemoveProvider(ctx, q, act.Workspace, in.Name)
	})
	if err != nil {
		return nil, err
	}
	if kind != byBuiltin {
		return map[string]any{"removed": in.Name}, nil
	}
	if err := s.rest(ctx, in.Name); err != nil {
		return nil, err
	}
	if err := s.checkEnded(ctx, in.Name); err != nil {
		return nil, err
	}
	if cli, ok := s.builtinNamed(in.Name).(provider.Logins); ok {
		if err := cli.Forget(in.Name); err != nil {
			return nil, err
		}
	}
	return map[string]any{"removed": in.Name}, nil
}

func (s *Service) offCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("provider_switch", "Turn provider off",
			"Turns a built-in provider (claude-code, codex) off or on again, as account_switch does; a provider whose program is not installed is off by itself.",
			registry.OwnerOnly, s.providerSwitch).Stays(),
		registry.Def("account_switch", "Turn account off",
			"Turns an account off or on again: a login of a CLI, on a node too, a connection of a key or an ACP agent. Off, deck gives it no work, the work on it goes on to the next model of its chain and none of its models is offered; on brings back one removed.",
			registry.OwnerOnly, s.accountSwitch).Stays(),
		registry.Def("account_delete", "Remove account",
			"Removes an account: a login the owner added with its sign-in, a key's connection with its models no work names (refused while a work names one), an ACP agent no model runs in; the built-in login of a CLI is signed out, and it, a login on a node and an agent deck ships stay off with no card until account_switch turns them on.",
			registry.OwnerOnly, s.accountDelete).Stays(),
	}
}
