package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/tools"
)

// modules collects the commands not written in Go: those of module manifests with their HTTP and MCP tools, and
// deck's tools a running server describes; each manifest revision and grant is compiled once.
type modules struct {
	a        *App
	mu       sync.Mutex
	prepared map[preparedKey][]*registry.Command
}

// commands are the commands of the module name of a workspace, of every one when name is empty; deck's are the tools
// of its browser.
func (s *modules) commands(ctx context.Context, workspace int64, name string) ([]*registry.Command, error) {
	if name == registry.Builtin {
		return s.a.Browser.Commands(ctx), nil
	}
	var ps []db.Project
	if name == "" {
		all, err := s.a.Store.Q.ListWorkspaceProjects(ctx, workspace)
		if err != nil {
			return nil, err
		}
		ps = all
	} else {
		p, err := s.a.Store.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: workspace, Name: name})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		ps = []db.Project{p}
	}
	var out []*registry.Command
	if name == "" {
		out = s.a.Browser.Commands(ctx)
	}
	ms, failed := docs.All(ctx, s.a.Store.Q, ps)
	for _, p := range ps {
		m := ms[p.ID]
		if m == nil {
			slog.Error("project manifest", "project", p.Name, "err", failed[p.ID])
			continue
		}
		granted, err := docs.Grants(ctx, s.a.Store.Q, p.ID)
		if err != nil {
			slog.Error("project rights", "project", p.Name, "err", err)
			continue
		}
		out = append(out, s.compiled(p, m, granted)...)
		mcpCmds, err := s.a.MCP.Commands(ctx, s.a.Store.Q, p, m)
		if err != nil {
			return nil, err
		}
		for _, cmd := range mcpCmds {
			if err := registry.Prepare(cmd); err != nil {
				slog.Error("project tool", "tool", cmd.Name, "err", err)
				continue
			}
			out = append(out, cmd)
		}
	}
	return out, nil
}

// compiled are the commands and HTTP tools of a manifest as registry commands, compiled once per revision and the
// network its programs hold, local names marked, which its tools reach; a command that declares send needs that right.
func (s *modules) compiled(p db.Project, m *manifest.Manifest, granted manifest.Grants) []*registry.Command {
	hosts, reach := m.Held(granted, manifest.Network, manifest.Programs), m.Policy(granted, manifest.Programs)
	key := preparedKey{p.ID, m, fmt.Sprint(reach)}
	s.mu.Lock()
	cmds, ok := s.prepared[key]
	s.mu.Unlock()
	if ok {
		return cmds
	}
	for _, c := range m.Commands {
		need, sends := m.CommandNeed(c.Name)
		cmd := registry.Loose(p.Name+"."+c.Name, c.Title, c.Description, c.Callable(), c.InputSchema(),
			s.startHandler(p.ID, m, c.Name)).Retried().Brings(registry.FromData)
		cmd.Result, cmd.ProjectID, cmd.Words = c.Result, p.ID, m.I18n
		switch reads := readerNeeds(&c, hosts); {
		case sends:
			cmd.Gate.Needs = func(context.Context, registry.Actor, registry.Subject, json.RawMessage) ([]registry.Need, error) {
				return []registry.Need{need}, nil
			}
			cmd.Gate.Undo = tools.UndoOf(p.Name, c.Undo)
		case len(reads) > 0:
			// The input of a call of a reader of the web goes out with its searches and pages.
			cmd.Gate.Needs = func(context.Context, registry.Actor, registry.Subject, json.RawMessage) ([]registry.Need, error) {
				return reads, nil
			}
		default:
			cmd.Stays()
		}
		if err := registry.Prepare(cmd); err != nil {
			slog.Error("project command", "command", cmd.Name, "err", err)
			continue
		}
		cmds = append(cmds, cmd)
	}
	for _, t := range m.Tools.HTTP {
		if m.SignsIn(t.Name) {
			continue
		}
		cmd := s.a.Tools.Command(p, t, m.Login(t), reach)
		if err := registry.Prepare(cmd); err != nil {
			slog.Error("project tool", "tool", cmd.Name, "err", err)
			continue
		}
		cmds = append(cmds, cmd)
	}
	s.mu.Lock()
	if s.prepared == nil || len(s.prepared) >= 256 {
		s.prepared = map[preparedKey][]*registry.Command{}
	}
	s.prepared[key] = cmds
	s.mu.Unlock()
	return cmds
}

// readerNeeds are the rights a call of a reader of the web needs, any one of them: the network of the hosts its module's
// programs hold, where its input may go.
func readerNeeds(c *manifest.Command, hosts []string) []registry.Need {
	if !c.WebOnly() {
		return nil
	}
	out := make([]registry.Need, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, registry.Need{Right: manifest.Network, Who: manifest.Programs, Subject: h})
	}
	return out
}

type preparedKey struct {
	project  int64
	manifest *manifest.Manifest
	hosts    string
}

// startHandler runs a command of the manifest the registry checked the call against; the calling process
// or the finished process of a trigger becomes its parent.
func (s *modules) startHandler(projectID int64, m *manifest.Manifest, command string) registry.Handler {
	// The one field of format project names the module the command works on.
	builds := manifest.ObjectOf(m.Command(command).Input).Format("project")
	return func(ctx context.Context, act registry.Actor, raw json.RawMessage) (any, error) {
		input, err := manifest.DecodeObject(raw)
		if err != nil {
			return nil, registry.Invalid("input: %v", err)
		}
		o := process.Origin{Parent: act.ProcessID, Trigger: act.TriggerID, Confirmed: act.Confirmed, Now: act.Now, Key: act.Key, Trial: act.Trial, Alone: act.Alone,
			Same: turnOf(act), Provider: act.Model}
		if act.Kind == registry.Token && act.Outside {
			o.From = []process.Source{process.InputOfToken(act.Token)}
		}
		// A run of a trigger not after a process joins its run still going rather than starting beside it.
		if act.Kind == registry.Trigger && act.ProcessID == 0 && o.Key == "" {
			o.Key = fmt.Sprintf("trigger:%d", act.TriggerID)
		}
		// Only the owner's own press names calls; the yes of a start is the owner's or the master's turn of their word.
		var pressed []gateway.Allow
		if act.Kind == registry.Owner && act.Allows != "" {
			if err := json.Unmarshal([]byte(act.Allows), &pressed); err != nil {
				return nil, registry.Invalid("allows: %v", err)
			}
		}
		names := ""
		if len(builds) == 1 {
			names, _ = input[builds[0]].(string)
		}
		started, own, err := s.a.Gateway.Started(ctx, act, projectID, names)
		if err != nil {
			return nil, err
		}
		o.Own = own
		if len(pressed) > 0 || len(started) > 0 {
			o.Allows = gateway.Allows(pressed, started...)
		}
		st, err := s.a.Runner.Begin(ctx, projectID, m, command, input, o)
		if err != nil || st.Process == 0 || !turnOf(act) || m.Command(command).Executor.Type == process.KindAgent {
			return st, err
		}
		return s.a.Processes.Outcome(ctx, act, st)
	}
}

// turnOf says the caller is the turn of an agent calling now, which gets the outcome of a short command in its call.
func turnOf(act registry.Actor) bool {
	return act.Live && act.ProcessID != 0 && (act.Kind == registry.Master || act.Kind == registry.Agent && act.Run == "")
}
