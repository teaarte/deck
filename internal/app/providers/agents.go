package providers

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"deck2/internal/health"
	"deck2/internal/provider"
	"deck2/internal/provider/acp"
	"deck2/internal/registry"
	"deck2/internal/sandbox"
	"deck2/internal/settings"
	"deck2/internal/store/db"
	"deck2/schemas"
)

// agent is an ACP agent by its profile, on the program deck was given for it or finds by its command, in deck's
// folder and sandbox.
func (s *Service) agent(ctx context.Context, c acp.Config) (*acp.Adapter, error) {
	if g, ok := s.profile(ctx, c.Agent); ok {
		c.Profile = &g
	}
	c.Binary, c.Home, c.Sandbox = s.ACPBinaries[c.Agent], s.Home, s.Sandbox
	return acp.New(c)
}

// profile is an ACP agent by name: one deck ships or one the owner added. spec: MDL-050
func (s *Service) profile(ctx context.Context, name string) (acp.Agent, bool) {
	if g, ok := acp.Shipped[name]; ok {
		return g, true
	}
	row, err := s.St.Q.GetACPAgent(ctx, name)
	if err != nil {
		return acp.Agent{}, false
	}
	g := acp.Agent{Skills: row.Skills}
	if json.Unmarshal([]byte(row.Command), &g.Command) != nil || json.Unmarshal([]byte(row.Env), &g.Env) != nil || len(g.Command) == 0 {
		return acp.Agent{}, false
	}
	g.Skills = cmp.Or(g.Skills, ".agents/skills")
	return g, true
}

// ACPAgents are the names of the ACP agents: those deck ships, then those the owner added.
func (s *Service) ACPAgents(ctx context.Context) []string {
	out := acp.Names()
	rows, _ := s.St.Q.ListACPAgents(ctx)
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out
}

// Installed says deck finds the program of an ACP agent.
func (s *Service) Installed(agent string) bool {
	bin := s.ACPBinaries[agent]
	if g, ok := s.profile(cmp.Or(s.Ctx, context.Background()), agent); bin == "" && ok {
		bin = g.Program()
	}
	if bin == "" {
		return false
	}
	_, err := sandbox.Find(bin)
	return err == nil
}

// discover keeps one health row of an ACP agent: its version, red when it gives none, none when it is not installed.
func (s *Service) discover(ctx context.Context, name string) {
	subject := health.Agent(name)
	if !s.Installed(name) {
		_ = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return health.Clear(ctx, q, health.Of{}, subject)
		})
		return
	}
	a, err := s.agent(ctx, acp.Config{Agent: name})
	if err != nil {
		return
	}
	vctx, cancel := context.WithTimeout(ctx, versionTimeout)
	v, err := a.Version(vctx)
	cancel()
	s.agentRow(ctx, name, v, err)
}

// agentRow writes the health row of an ACP agent from the version it gave or why it gave none.
func (s *Service) agentRow(ctx context.Context, name, version string, failed error) {
	status, text := "ok", ""
	if failed != nil {
		version, status, text = "", "error", failed.Error()
	}
	_ = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if _, err := health.Set(ctx, q, s.St.Now(), health.Of{}, health.Agent(name), status, text); err != nil {
			return err
		}
		return q.SetHealthVersion(ctx, db.SetHealthVersionParams{Version: version, Subject: health.Agent(name)})
	})
}

// versionErr is why a self-check found no version of its agent; nil when it found one.
func versionErr(c provider.Check) error {
	if c.Version != "" {
		return nil
	}
	if c.Err != nil {
		return c.Err
	}
	return errors.New("the self-check found no version")
}

type agentSetIn struct {
	Name    string   `desc:"The agent's name, lowercase letters, digits and '-'"`
	Command []string `desc:"The command that starts it as an ACP agent, its program first, such as [\"my-agent\", \"acp\"]"`
	Env     []string `opt:"" desc:"KEY=value lines of its environment; {model_url}, {model} and {key} take deck's proxy with the turn's token in its path, the model and a stand-in key the proxy ignores, never a connection's key"`
	Skills  string   `opt:"" desc:"The folder in its home where it reads skills; .agents/skills when left out"`
	Title   string   `opt:"" desc:"The name the owner reads the account by, one line; without it a new one shows its name and a changed one keeps its own"`
}

type agentDeleteIn struct {
	Name string `desc:"The agent's name"`
}

// agentCommands are agent_set and agent_delete: the owner's own ACP agents. spec: MDL-050
func (s *Service) agentCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("agent_set", "Set agent",
			"Adds or changes an ACP agent by its command and environment; it runs in deck's box on a model through deck's proxy. model_set runs a model in it.",
			registry.OwnerOnly, s.agentSet).Stays(),
		registry.Def("agent_delete", "Remove agent",
			"Removes an ACP agent the owner added that no model runs in.",
			registry.OwnerOnly, s.agentDelete).Stays(),
	}
}

func (s *Service) agentSet(ctx context.Context, act registry.Actor, in agentSetIn) (any, error) {
	title, err := titleOf(in.Title)
	if err != nil {
		return nil, err
	}
	g := acp.Agent{Command: in.Command, Env: in.Env, Skills: in.Skills}
	switch _, shipped := acp.Shipped[in.Name]; {
	case !schemas.ProjectName.MatchString(in.Name):
		return nil, registry.Invalid("an agent's name is lowercase letters, digits and '-', not %q", in.Name)
	case shipped || s.builtinNamed(in.Name) != nil:
		return nil, registry.Invalid("%s is an agent of deck; name yours otherwise", in.Name)
	}
	if err := g.Check(); err != nil {
		return nil, registry.Invalid("%v", err)
	}
	command, _ := json.Marshal(g.Command)
	g.Env = append([]string{}, g.Env...)
	env, _ := json.Marshal(g.Env)
	var row db.AcpAgent
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		var err error
		if row, err = q.SetACPAgent(ctx, db.SetACPAgentParams{Name: in.Name, Command: string(command), Env: string(env), Skills: in.Skills}); err != nil || title == "" {
			return err
		}
		return settings.SetTitle(ctx, q, act.Workspace, in.Name, title)
	})
	if err != nil {
		return nil, err
	}
	s.Go(func(ctx context.Context) { s.discover(ctx, in.Name) })
	return map[string]any{"name": row.Name, "command": g.Command, "env": g.Env, "installed": s.Installed(in.Name)}, nil
}

func (s *Service) agentDelete(ctx context.Context, act registry.Actor, in agentDeleteIn) (any, error) {
	if _, shipped := acp.Shipped[in.Name]; shipped {
		return nil, registry.Invalid("%s is an agent of deck, not one the owner added", in.Name)
	}
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		used, err := q.ModelsOfAgent(ctx, in.Name)
		if err != nil {
			return err
		}
		if len(used) > 0 {
			var names []string
			for _, u := range used {
				names = append(names, u.Name+" ("+u.Workspace+")")
			}
			return registry.Invalid("models run in %s: %s; remove them or set another agent first", in.Name, strings.Join(names, ", "))
		}
		n, err := q.DeleteACPAgent(ctx, in.Name)
		if err != nil {
			return err
		}
		if n == 0 {
			return registry.NotFound("no agent %q the owner added", in.Name)
		}
		if err := forgetAccount(ctx, q, act.Workspace, in.Name); err != nil {
			return err
		}
		return health.Clear(ctx, q, health.Of{}, health.Agent(in.Name))
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"removed": in.Name}, nil
}
