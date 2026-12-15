package models

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/schemas"
)

type modelSetIn struct {
	Connection   string  `desc:"Connection the model is reached through"`
	Model        string  `desc:"The model's name in the API, such as google/gemini-3.1-flash-lite-image"`
	Name         string  `opt:"" desc:"How deck names the model in assignments and calls; when left out, connection/model, or connection-model in lowercase letters, digits and '-' for a model in an agent"`
	Kind         string  `opt:"" desc:"What the model makes, or search for a search service such as SearXNG; text when the catalog says nothing"`
	InputUSD     float64 `json:"input_usd" opt:"" desc:"USD per million input tokens, or of the unit"`
	OutputUSD    float64 `json:"output_usd" opt:"" desc:"USD per million output tokens; a model priced per character or second has none"`
	Unit         string  `enum:"token|char|second" opt:"" desc:"What the price per million counts: tokens, characters deck sends, or seconds of a recording the API reports; tokens for a new model"`
	CallUSD      float64 `json:"call_usd" opt:"" desc:"USD per call, for a model priced per picture, clip or request"`
	Subscription *bool   `opt:"" desc:"The owner pays the model by a subscription: a call's cost is an estimate, left out of the money spent"`
	Free         *bool   `opt:"" desc:"The model costs nothing, so a trial or a draft calls it without the owner's yes; kept unless it or a price is given"`
	Options      string  `type:"json" opt:"" desc:"Fields deck adds to every call of the model, such as {\"language\": \"ru\"} of stt, {\"voice\": \"…\"} of tts, or {\"effort\": \"low\"}, the one option of a CLI's model; {} clears them; a text value past 16 KB is kept as a file of the model, {\"$file\": id}"`
	Agent        string  `opt:"" desc:"The agent that runs a text model for agent commands: claude-code or codex, the CLI on the owner's subscription on the connection of that name; or an ACP agent, goose or one of agent_set, in deck's sandbox with a shell and files, then named as a provider"`
	// CheckMinutes give a slow model more time for its self-check.
	CheckMinutes int64 `json:"check_minutes" opt:"" desc:"Minutes the self-check of a model in an agent may take, for a slow one; deck's own ceiling when left out"`
	// TPM and Context are limits of the model a request past which deck sends to the next model.
	TPM     *int64 `json:"tpm" opt:"" desc:"Tokens a minute the model takes, such as 8000 of a free tier; past it a request goes to the next model of its assignment; 0 for none"`
	Context *int64 `json:"context" opt:"" desc:"Tokens one request may hold; past it a request goes to the next model of its assignment; 0 for none"`
	// Tools is the most tools one request of the model takes.
	Tools *int64 `json:"tools" opt:"" desc:"The most tools one request takes, such as 128: a request with more goes to the next model, agent work with more is not offered it; deck learns it from an API answer that says so; 0 for none; a new model id starts at 0"`
}

// modelCommands are model_set, whose call held for the owner says the model it adds or changes and what it sets,
// and model_delete.
func (s *Service) modelCommands() []*registry.Command {
	c := registry.Def("model_set", "Set model",
		"Adds or changes a model of a connection. A field left out keeps the model's own, or for a new model comes from the catalog of the connection. A module or Deki proposes a model this way; the owner adds it with one button.",
		registry.Everyone, s.modelSet).Brings(registry.FromDeck).Enum("kind", modelproxy.Kinds...)
	// A model sets prices and what is free: money, which only the owner's answer to its request changes.
	c.Gate.Needs = gateway.Itself(c.Name, true)
	c.Gate.Subject = func(_ context.Context, _ registry.At, input json.RawMessage) registry.Subject {
		return registry.Subject{Where: modelTarget(input)}
	}
	d := registry.Def("model_delete", "Remove model",
		"Removes a model and takes it out of the assignments that name it. A module the owner lets send it always removes without the owner a free model its own call added that no assignment names, and the owner sees it with an undo; any other removal waits for the owner.",
		registry.Everyone, s.modelDelete).Brings(registry.FromDeck)
	// A removal takes the model out of its assignments, which no undo brings back: only the owner's answer to its
	// request allows it, or their always to a module that removes a spare model its own call added.
	d.Gate.Needs = func(ctx context.Context, a registry.Actor, _ registry.Subject, input json.RawMessage) ([]registry.Need, error) {
		n := registry.Need{Right: manifest.Send, Subject: d.Name, Asked: true}
		var in modelDeleteIn
		if !a.Trial && json.Unmarshal(input, &in) == nil {
			if m, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: a.Workspace, Name: in.Name}); err == nil {
				spare, err := s.spare(ctx, s.St.Q, a, m.Model)
				if err != nil {
					return nil, err
				}
				n.Asked = !spare
			}
		}
		return []registry.Need{n}, nil
	}
	return []*registry.Command{c, d}
}

// modelTarget says what a call of model_set sets, for the owner who decides on it.
func modelTarget(input json.RawMessage) string {
	var in map[string]any
	_ = json.Unmarshal(input, &in)
	name := fmt.Sprint(in["connection"], "/", in["model"])
	if n, ok := in["name"].(string); ok && n != "" {
		name = n
	}
	var sets []string
	for _, k := range slices.Sorted(maps.Keys(in)) {
		if k != "connection" && k != "model" && k != "name" {
			sets = append(sets, fmt.Sprintf("%s %v", k, in[k]))
		}
	}
	return name + " → " + cmp.Or(strings.Join(sets, ", "), "as the catalog of the connection has it")
}

// spare says a module may remove a model without the owner: the call of its own project added it, it is free, no
// assignment names it and it keeps no files.
func (s *Service) spare(ctx context.Context, q *db.Queries, a registry.Actor, m db.Model) (bool, error) {
	free := m.Free == 1 || !m.InputUsd.Valid && !m.OutputUsd.Valid && !m.CallUsd.Valid && m.Subscription == 0
	if !a.Confined() || a.ProjectID == 0 || m.ProjectID.Int64 != a.ProjectID || !free || strings.Contains(m.Options, `"$file"`) {
		return false, nil
	}
	used, err := s.Used(ctx, q, m.WorkspaceID, m.Name)
	return used == "", err
}

// Used is the work an assignment of a workspace gives a model, on a node too: its command, else its kind of work;
// empty when none names it.
func (s *Service) Used(ctx context.Context, q *db.Queries, workspace int64, name string) (string, error) {
	rows, err := q.ListAssignments(ctx, workspace)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		var names []string
		_ = json.Unmarshal([]byte(r.Models), &names)
		if slices.ContainsFunc(names, func(n string) bool {
			base, _, _ := provider.AtNode(n)
			return n == name || base == name
		}) {
			if r.Project != "" {
				return r.Project + "." + r.Command, nil
			}
			return r.Role, nil
		}
	}
	return "", nil
}

// providerName is the default name of a model in an agent: connection-model, as schemas.ProjectName takes it.
func providerName(connection, model string) string {
	base, _, _ := strings.Cut(model, "[")
	var b strings.Builder
	for _, r := range strings.ToLower(connection + "-" + base) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			r = '-'
		}
		if r != '-' || !strings.HasSuffix(b.String(), "-") {
			b.WriteRune(r)
		}
	}
	name := b.String()
	return strings.Trim(name[:min(len(name), 40)], "-")
}

// back is the input of model_set that makes a model again as it is.
func back(m db.Model, connection string) json.RawMessage {
	in := map[string]any{"connection": connection, "model": m.Model, "name": m.Name, "kind": m.Kind, "unit": m.Unit, "free": m.Free == 1,
		"subscription": m.Subscription == 1, "options": m.Options, "tpm": m.Tpm, "context": m.Context, "tools": m.Tools}
	for k, v := range map[string]sql.NullFloat64{"input_usd": m.InputUsd, "output_usd": m.OutputUsd, "call_usd": m.CallUsd} {
		if v.Valid {
			in[k] = v.Float64
		}
	}
	if m.Agent != "" {
		in["agent"], in["check_minutes"] = m.Agent, m.CheckMinutes
	}
	b, _ := json.Marshal(in)
	return b
}

func (s *Service) modelSet(ctx context.Context, act registry.Actor, in modelSetIn) (any, error) {
	c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Connection})
	if err != nil {
		return nil, registry.NotFound("no connection %q", in.Connection)
	}
	if strings.TrimSpace(in.Model) == "" {
		return nil, registry.Invalid("a model needs its name in the API")
	}
	if (c.Api == modelproxy.APICLI || in.Agent != "") && in.Name == "" {
		in.Name = providerName(in.Connection, in.Model)
	}
	in.Name = cmp.Or(in.Name, in.Connection+"/"+in.Model)
	if strings.ContainsAny(in.Name, " @") {
		return nil, registry.Invalid("a model name has no spaces or @, got %q", in.Name)
	}
	if old, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: in.Name}); err == nil && login(old.Connection) &&
		old.Connection.Name == in.Name && old.Connection.ID != c.ID {
		return nil, registry.Invalid("%s is a login of %s and stays on its own connection", in.Name, old.Connection.Agent)
	}
	if c.Api == modelproxy.APICLI {
		in.Agent = cmp.Or(in.Agent, c.Agent)
	} else if old, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: in.Name}); err == nil && in.Agent == "" && old.Connection.Api == modelproxy.APICLI {
		return nil, registry.Invalid("%s is a model of %s; a model of connection %s takes another name, or an agent", in.Name, old.Connection.Name, c.Name)
	}
	if in.Agent != "" {
		if err := s.checkAgent(ctx, act.Workspace, c, in); err != nil {
			return nil, err
		}
		in.Kind = modelproxy.KindText
	}
	m := db.AddModelParams{WorkspaceID: act.Workspace, ConnectionID: c.ID, Name: in.Name, Model: in.Model, Kind: in.Kind, Options: "{}",
		InputUsd: positive(in.InputUSD), OutputUsd: positive(in.OutputUSD), CallUsd: positive(in.CallUSD), Unit: in.Unit,
		Agent: in.Agent, CheckMinutes: in.CheckMinutes}
	if act.Confined() {
		m.ProjectID = store.ID(act.ProjectID)
	}
	unpriced := in.Free == nil && !m.InputUsd.Valid && !m.OutputUsd.Valid && !m.CallUsd.Valid
	if old, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: in.Name}); err == nil {
		if unpriced {
			m.InputUsd, m.OutputUsd, m.CallUsd, m.Free, unpriced = old.Model.InputUsd, old.Model.OutputUsd, old.Model.CallUsd, old.Model.Free, false
		}
		m.Kind, m.CheckMinutes, m.Unit = cmp.Or(m.Kind, old.Model.Kind), cmp.Or(m.CheckMinutes, old.Model.CheckMinutes), cmp.Or(m.Unit, old.Model.Unit)
		m.Subscription, m.Tpm, m.Context = old.Model.Subscription, old.Model.Tpm, old.Model.Context
		if old.Model.Model == m.Model {
			// A limit learned of the API belongs to the model it was learned of.
			m.Tools = old.Model.Tools
		}
	}
	for _, l := range []struct {
		in  *int64
		out *int64
	}{{in.TPM, &m.Tpm}, {in.Context, &m.Context}, {in.Tools, &m.Tools}} {
		if l.in != nil && *l.in < 0 {
			return nil, registry.Invalid("a limit of a model is a number, of tokens or of tools, or 0 for none")
		}
		if l.in != nil {
			*l.out = *l.in
		}
	}
	m.Unit = cmp.Or(m.Unit, modelproxy.UnitToken)
	if m.Unit != modelproxy.UnitToken && m.OutputUsd.Valid {
		return nil, registry.Invalid("a model priced per %s has one price, input_usd per million; output_usd is for tokens", m.Unit)
	}
	if c.Api != modelproxy.APICLI && (unpriced || m.Kind == "") {
		if got, ok := s.Catalog(ctx, act.Workspace, c, in.Model); ok {
			if unpriced {
				m.InputUsd, m.OutputUsd, m.CallUsd, m.Free = got.InputUsd, got.OutputUsd, got.CallUsd, got.Free
				if cmp.Or(m.Kind, got.Kind) == modelproxy.KindTTS && in.Unit == "" && m.InputUsd.Valid && !m.OutputUsd.Valid {
					m.Unit = modelproxy.UnitChar
				}
			}
			m.Kind = cmp.Or(m.Kind, got.Kind)
		}
	}
	if in.Free != nil {
		m.Free = store.Bool(*in.Free)
	}
	if in.Subscription != nil {
		m.Subscription = store.Bool(*in.Subscription)
	}
	if c.Api == modelproxy.APICLI {
		m.Subscription = 1
	}
	m.Kind = cmp.Or(m.Kind, modelproxy.KindText)
	if in.Options != "" {
		var o map[string]any
		if err := json.Unmarshal([]byte(in.Options), &o); err != nil {
			return nil, registry.Invalid("options are a JSON object: %v", err)
		}
		if err := s.CheckFiles(ctx, act.Workspace, in.Name, o); err != nil {
			return nil, err
		}
		m.Options = in.Options
	}
	var out db.Model
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if old, err := q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: in.Name}); err == nil {
			if in.Options == "" {
				m.Options = old.Model.Options
			}
			if in.Agent == "" {
				m.Agent, m.CheckMinutes = old.Model.Agent, old.Model.CheckMinutes
			}
		}
		if twin, err := q.ModelTwin(ctx, db.ModelTwinParams{ConnectionID: c.ID, Model: m.Model, Kind: m.Kind, Options: m.Options, Name: m.Name}); err == nil {
			return registry.Invalid("%s of connection %s is already model %s; change that one, its agent too", m.Model, c.Name, twin)
		}
		if in.Agent != "" {
			if err := health.Clear(ctx, q, health.Of{Workspace: act.Workspace}, health.Model(in.Name)); err != nil {
				return err
			}
			if c.Api == modelproxy.APICLI {
				err = health.Clear(ctx, q, health.Of{}, health.Provider(in.Name))
			} else {
				err = process.ProviderHealth(ctx, q, s.St.Now(), in.Name, health.Checking, "the self-check of the model in its agent is about to run")
			}
			if err != nil {
				return err
			}
		}
		out, err = q.AddModel(ctx, m)
		return err
	})
	if err != nil {
		return nil, err
	}
	if out.Options, err = s.KeepBig(ctx, act.Workspace, out); err != nil {
		return nil, err
	}
	if in.Agent != "" && c.Api != modelproxy.APICLI {
		s.Providers.Check(in.Name)
	}
	return s.ModelView(ctx, out, c.Name), nil
}

// checkAgent refuses a model in an agent deck cannot run: an agent runs refuses, a name that is not one of a
// provider, a model or effort its CLI does not list.
func (s *Service) checkAgent(ctx context.Context, workspace int64, c db.Connection, in modelSetIn) error {
	// The name is deck's whatever the machine holds: a name of another workspace is refused first.
	n, err := s.St.Q.ModelInOtherWorkspace(ctx, db.ModelInOtherWorkspaceParams{Name: in.Name, WorkspaceID: workspace})
	switch {
	case err != nil:
		return err
	case n > 0:
		return registry.Invalid("another workspace has a provider %q; its health and self-check go by name, so pick another", in.Name)
	}
	names, installed := s.Providers.Agents(ctx)
	cli, err := s.runs(ctx, workspace, c, in.Agent, names, installed)
	switch {
	case err != nil:
		return err
	case !schemas.ProjectName.MatchString(in.Name) || s.builtin(in.Name) != nil:
		return registry.Invalid("a model in an agent is a provider; name it with lowercase letters, digits and '-', not %q or a built-in provider", in.Name)
	case in.CheckMinutes < 0 || in.CheckMinutes > 60:
		return registry.Invalid("check_minutes is 1 to 60, or 0 for deck's own ceiling")
	case cli != nil:
		return s.checkCLI(ctx, workspace, cli, in)
	}
	return nil
}

// runs is the one rule of which agent a model of a connection may run in: a login of a CLI in its own CLI alone, an
// installed ACP agent a model of an OpenAI-compatible connection; the CLI when the agent is one. spec: MDL-045, DMDL-029
func (s *Service) runs(ctx context.Context, workspace int64, c db.Connection, agent string, names []string, installed map[string]bool) (provider.Modeled, error) {
	cli, _ := s.builtin(agent).(provider.Modeled)
	if c.Api == modelproxy.APICLI {
		// A model of a login is checked against the list of the CLI on that login.
		pv, _ := s.Providers.Provider(ctx, workspace, c.Name)
		cli, _ = pv.(provider.Modeled)
	}
	switch {
	case c.Api == modelproxy.APICLI && agent != c.Agent:
		return nil, registry.Invalid("the models of connection %s run in %s, not %s", c.Name, c.Agent, agent)
	case cli != nil && c.Api != modelproxy.APICLI:
		return nil, registry.Invalid("a model of %s is on its own connection %s, not %s", agent, agent, c.Name)
	case cli == nil && (!slices.Contains(names, agent) || s.builtin(agent) != nil):
		return nil, registry.Invalid("no agent %q; deck knows %s", agent, strings.Join(names, ", "))
	case cli == nil && c.Api != "openai":
		return nil, registry.Invalid("an agent runs a model of an OpenAI-compatible connection, not %s", c.Api)
	case cli == nil && !installed[agent]:
		return nil, registry.Invalid("%s is not installed on this machine", agent)
	}
	return cli, nil
}

// checkCLI refuses a model its CLI does not list or cannot run deck's turns on, and an effort the model does not take;
// the options of a model of a CLI are its effort alone.
func (s *Service) checkCLI(ctx context.Context, workspace int64, cli provider.Modeled, in modelSetIn) error {
	options := in.Options
	if old, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: in.Name}); err == nil && options == "" {
		options = old.Model.Options
	}
	effort, err := modelproxy.CLIEffort(cmp.Or(options, "{}"))
	if err != nil {
		return err
	}
	list, err := cli.Models(ctx)
	if err != nil {
		return registry.Invalid("%v", err)
	}
	var names []string
	for _, m := range list {
		names = append(names, m.Names[0])
		if !slices.Contains(m.Names, in.Model) {
			continue
		}
		switch {
		case m.Refused != "":
			return registry.Invalid("%s: %s", in.Model, m.Refused)
		case effort != "" && len(m.Efforts) == 0:
			return registry.Invalid("%s takes no effort in %s; leave effort out of options", in.Model, in.Agent)
		case effort != "" && !slices.Contains(m.Efforts, effort):
			return registry.Invalid("%s takes effort %s in %s, not %q", in.Model, strings.Join(m.Efforts, ", "), in.Agent, effort)
		}
		return nil
	}
	return registry.Invalid("%s lists no model %q; it lists %s", in.Agent, in.Model, strings.Join(names, ", "))
}

func positive(f float64) sql.NullFloat64 { return sql.NullFloat64{Float64: f, Valid: f > 0} }

type modelDeleteIn struct {
	Name string `desc:"Model name"`
}

// modelDelete removes a model; one a module removed without the owner's yes the owner sees with its undo.
func (s *Service) modelDelete(ctx context.Context, act registry.Actor, in modelDeleteIn) (any, error) {
	var n int64
	_, approved := gateway.Approved(ctx)
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		active, err := q.CountActiveOnProvider(ctx, db.CountActiveOnProviderParams{Provider: in.Name, WorkspaceID: act.Workspace})
		if err != nil {
			return err
		}
		if active > 0 {
			return registry.Invalid("%d processes still run on %s; stop them or let them finish first", active, in.Name)
		}
		old, err := q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: in.Name})
		if err == nil && login(old.Connection) && old.Connection.Name == in.Name {
			return registry.Invalid("%s is a login of %s; remove it with connection_delete", in.Name, old.Connection.Agent)
		}
		var unasked bool
		if err == nil {
			if unasked, err = s.spare(ctx, q, act, old.Model); err != nil {
				return err
			}
			if act.Confined() && !approved && !unasked {
				return registry.Conflict("%s changed meanwhile: it is no free model of this module that no assignment names; the owner removes it", in.Name)
			}
			if err := q.DeleteFilesOf(ctx, db.DeleteFilesOfParams{OwnerKind: "model", OwnerID: old.Model.ID}); err != nil {
				return err
			}
		}
		if n, err = q.DeleteModel(ctx, db.DeleteModelParams{WorkspaceID: act.Workspace, Name: in.Name}); err != nil || n == 0 {
			return err
		}
		if err := s.Unassign(ctx, q, act.Workspace, in.Name); err != nil {
			return err
		}
		if err := q.DeleteModelHealth(ctx, db.DeleteModelHealthParams{WorkspaceID: store.ID(act.Workspace), Model: health.Model(in.Name), Provider: health.Provider(in.Name), Name: in.Name}); err != nil || !unasked || approved {
			return err
		}
		return store.AddChange(ctx, q, db.AddFeedParams{CreatedAt: store.Time(s.St.Now()), WorkspaceID: act.Workspace, ProjectID: act.ProjectID,
			Author: act.Author(), Text: fmt.Sprintf("deleted model %s", untrusted.Line(in.Name, 80)), Actions: "[]", Command: registry.Deck("model_set"),
			Params: string(back(old.Model, old.Connection.Name)), ProcessID: store.ID(act.ProcessID), What: "deleted models"})
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, registry.NotFound("no model %q", in.Name)
	}
	return map[string]any{"removed": in.Name}, nil
}

// Free says a model of the workspace is marked free, on a node too; deck's own agents are not.
func (s *Service) Free(ctx context.Context, workspace int64, name string) bool {
	if base, _, ok := provider.AtNode(name); ok {
		name = base
	}
	m, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: name})
	return err == nil && m.Model.Free == 1
}

// Exists reports whether a name is a built-in provider or a model of the workspace, on a node of it too.
func (s *Service) Exists(ctx context.Context, workspace int64, name string) bool {
	if s.builtin(name) != nil {
		return true
	}
	if _, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: name}); err == nil {
		return true
	}
	if _, _, ok := provider.AtNode(name); !ok {
		return false
	}
	_, err := s.Providers.Provider(ctx, workspace, name)
	return err == nil
}

// builtin is a built-in provider by name; nil when there is none.
func (s *Service) builtin(name string) provider.Provider {
	for _, pv := range s.Builtin {
		if pv.Name() == name {
			return pv
		}
	}
	return nil
}

// login says a connection is a login of a CLI the owner added, not the built-in one of its name.
func login(c db.Connection) bool {
	return c.Api == modelproxy.APICLI && c.Agent != "" && c.Name != c.Agent
}
