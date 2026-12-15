package providers

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"deck2/internal/egress"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
	"deck2/schemas"
)

type connectionSetIn struct {
	Name  string `desc:"Connection name: lowercase letters, digits and '-'"`
	API   string `json:"api" enum:"openai|google|anthropic|raw|cli" opt:"" desc:"What the API speaks: openai for OpenAI-compatible ones (OpenRouter, Ollama, Groq, NVIDIA), google and anthropic for their own, raw for a service deck passes the key to as a bearer token, cli for another subscription login of a CLI agent; without it, by the address"`
	Agent string `opt:"" enum:"claude-code|codex" desc:"Of api cli: the CLI the login is of; the login is signed in to with agent_login by the name of the connection"`
	URL   string `opt:"" desc:"Base URL of the API, such as https://openrouter.ai/api/v1; none for api cli"`
	Key   string `type:"secret" opt:"" desc:"The API key; deck keeps it apart from the secrets of modules, and a connection changed without it keeps its own"`
	Local bool   `opt:"" desc:"The models run on the owner's own hardware"`
	Node  string `opt:"" desc:"Where it runs: empty when deck reaches the address itself; the name of a node in Devices, such as Mac, for a server of that machine on 127.0.0.1"`
	Title string `opt:"" desc:"The name the owner reads the account by, one line; without it a new one shows its name and a changed one keeps its own"`
}

func (s *Service) connectionSet(ctx context.Context, act registry.Actor, in connectionSetIn) (any, error) {
	title, err := titleOf(in.Title)
	if err != nil {
		return nil, err
	}
	in.Title = title
	if in.API == modelproxy.APICLI || in.Agent != "" {
		return s.loginSet(ctx, act, in)
	}
	switch {
	case !schemas.ProjectName.MatchString(in.Name):
		return nil, registry.Invalid("connection name %q: lowercase letters, digits and '-'", in.Name)
	case !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://"):
		return nil, registry.Invalid("the url of a connection is http or https, got %q", in.URL)
	case strings.ContainsAny(in.URL, "@?#"):
		return nil, registry.Invalid("the url takes no user, query or key; give the key in key, deck keeps it apart")
	}
	if old, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Name}); err == nil && old.Api == modelproxy.APICLI {
		return nil, registry.Invalid("connection %s is the %s CLI on the owner's subscription, which deck keeps itself; name another one", in.Name, in.Name)
	}
	if in.API == "" {
		in.API = apiOf(in.URL)
	}
	node, err := s.nodeOf(ctx, act.Workspace, in.Node, in.URL)
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if _, err := q.AddConnection(ctx, db.AddConnectionParams{WorkspaceID: act.Workspace, Name: in.Name, Api: in.API, Url: in.URL,
			Local: store.Bool(in.Local), NodeID: node}); err != nil || in.Title == "" {
			return err
		}
		return settings.SetTitle(ctx, q, act.Workspace, in.Name, in.Title)
	})
	if err != nil {
		return nil, err
	}
	if key := strings.TrimSpace(in.Key); key != "" {
		if err := s.WriteKey(act.Workspace, in.Name, key); err != nil {
			return nil, err
		}
	}
	c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Name})
	if err != nil {
		return nil, err
	}
	line, err := s.checkKey(ctx, act.Workspace, c)
	if err != nil {
		return nil, err
	}
	return map[string]any{"connection": in.Name, "key": in.Key != "", "line": line}, nil
}

// checkKey reads a key connection's list of models, keeping a read or a refused key as the verdict of its card, and
// says it in the owner's words; a key a list does not need is checked by its provider's path, else by a first call.
func (s *Service) checkKey(ctx context.Context, workspace int64, c db.Connection) (string, error) {
	if c.Api == "raw" {
		// A service's own API lists no models to check a key by.
		line := fmt.Sprintf("%s has no check of its own: its next work shows whether it answers", s.Name(ctx, workspace, c.Name))
		return manifest.TrText(words.In(registry.Lang(ctx)), line), nil
	}
	status, err := 0, error(nil)
	check := keyCheck(c.Url)
	if check != "" {
		status, err = s.Models.Asks(ctx, workspace, c, check, false)
	}
	var ids []string
	if err == nil {
		ids, status, err = s.Models.ListModels(ctx, workspace, c)
	}
	of, subject := health.Of{Workspace: workspace}, health.Key(c.Name)
	var line string
	switch {
	case err == nil && check == "" && s.public(ctx, workspace, c):
		line = fmt.Sprintf("Models it lists: %d, to anyone, so its key is checked by the first call of a model", len(ids))
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return health.Clear(ctx, q, of, subject) })
	case err == nil:
		line = fmt.Sprintf("Models it lists: %d", len(ids))
		err = health.Write(ctx, s.St, of, subject, health.OK, line)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		line = fmt.Sprintf("The key was refused: %v", err)
		err = health.Write(ctx, s.St, of, subject, health.Error, line)
	default:
		if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
			line = "It lists no models, so its key is checked by the first call of a model; add a model by its id"
		} else {
			line = fmt.Sprintf("deck did not reach its list of models: %v", err)
		}
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return health.Clear(ctx, q, of, subject) })
	}
	return manifest.TrText(words.In(registry.Lang(ctx)), line), err
}

// public reports whether the list of models of a connection with a key answers without it too.
func (s *Service) public(ctx context.Context, workspace int64, c db.Connection) bool {
	status, err := s.Models.Asks(ctx, workspace, c, "models", true)
	return err == nil && status == http.StatusOK
}

// apiOf is the API an address speaks: anthropic and google at their own hosts, openai at any other.
func apiOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return "openai"
	}
	switch host := u.Hostname(); {
	case host == "api.anthropic.com":
		return "anthropic"
	case host == "generativelanguage.googleapis.com":
		return "google"
	}
	return "openai"
}

// nodeOf is the node of a workspace by its name, which serves only the addresses of its own machine; none for no name.
func (s *Service) nodeOf(ctx context.Context, workspace int64, name, address string) (sql.NullInt64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return sql.NullInt64{}, nil
	}
	if u, err := url.Parse(address); err != nil || !egress.IsLoopback(u.Hostname()) {
		return sql.NullInt64{}, registry.Invalid("a node serves only the addresses of its own machine, such as http://127.0.0.1:8178; %q is not one", address)
	}
	device, err := s.NodeNamed(ctx, workspace, name)
	if err != nil {
		return sql.NullInt64{}, err
	}
	return sql.NullInt64{Int64: device, Valid: true}, nil
}

type connectionDeleteIn struct {
	Name string `desc:"Connection name"`
}

// connectionDelete removes a connection with its models while no work names one of them.
func (s *Service) connectionDelete(ctx context.Context, act registry.Actor, in connectionDeleteIn) (any, error) {
	if c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Name}); err == nil && c.Api == modelproxy.APICLI {
		if !added(c) {
			return nil, registry.Invalid("connection %s is the %s CLI, which deck keeps itself; remove it with account_delete", in.Name, in.Name)
		}
		return s.loginDelete(ctx, act, c)
	}
	var n int64
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		models, err := q.ListModels(ctx, act.Workspace)
		if err != nil {
			return err
		}
		for _, m := range models {
			if m.Connection.Name != in.Name {
				continue
			}
			if work, err := s.Models.Used(ctx, q, act.Workspace, m.Model.Name); err != nil {
				return err
			} else if work != "" {
				return registry.Invalid("model %s of %s does the work %s; give that work another model in the settings of its module first", m.Model.Name, in.Name, work)
			}
			if active, err := q.CountActiveOnProvider(ctx, db.CountActiveOnProviderParams{Provider: m.Model.Name, WorkspaceID: act.Workspace}); err != nil {
				return err
			} else if active > 0 {
				return registry.Invalid("%d processes still run on %s; stop them or let them finish first", active, m.Model.Name)
			}
			if err := q.DeleteFilesOf(ctx, db.DeleteFilesOfParams{OwnerKind: "model", OwnerID: m.Model.ID}); err != nil {
				return err
			}
			if err := q.DeleteModelHealth(ctx, db.DeleteModelHealthParams{WorkspaceID: store.ID(act.Workspace), Model: health.Model(m.Model.Name),
				Provider: health.Provider(m.Model.Name), Name: m.Model.Name}); err != nil {
				return err
			}
		}
		n, err = q.DeleteConnection(ctx, db.DeleteConnectionParams{WorkspaceID: act.Workspace, Name: in.Name})
		if err != nil || n == 0 {
			return err
		}
		return forgetAccount(ctx, q, act.Workspace, in.Name)
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, registry.NotFound("no connection %q", in.Name)
	}
	return map[string]any{"removed": in.Name}, nil
}

// forgetAccount drops what the owner set of an account by its name, its title and its switch, so one added again
// under the name starts anew.
func forgetAccount(ctx context.Context, q *db.Queries, workspace int64, name string) error {
	if err := settings.SetTitle(ctx, q, workspace, name, ""); err != nil {
		return err
	}
	if err := health.Clear(ctx, q, health.Of{Workspace: workspace}, health.Key(name)); err != nil {
		return err
	}
	return settings.SetProviderOff(ctx, q, workspace, name, false)
}

func (s *Service) connectionCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("connection_set", "Set connection",
			"Adds or changes a connection models are reached through: its API, address and key.",
			registry.OwnerOnly, s.connectionSet).Stays(),
		registry.Def("connection_delete", "Remove connection",
			"Removes a connection with its models; refused while a work of a module goes to one of them.",
			registry.OwnerOnly, s.connectionDelete).Stays(),
		registry.Def("account_rename", "Rename account",
			"Names an account for the owner: a login of a CLI, on a node too, a connection or an ACP agent; its name, which work and rights go by, stays.",
			registry.OwnerOnly, s.accountRename).Stays(),
	}
}
