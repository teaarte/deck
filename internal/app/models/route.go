package models

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"deck2/internal/docs"
	"deck2/internal/egress"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Route finds where an actor's call of a model goes: the model of deck's settings the request names on its
// connection, or the models assigned to an @role for the caller's command in order, on any connection for @.
func (s *Service) Route(ctx context.Context, act registry.Actor, ask modelproxy.Ask) ([]modelproxy.Hop, error) {
	if err := s.overBudget(ctx, act); err != nil {
		return nil, err
	}
	connection, asked := ask.Connection, ask.Model
	command := ""
	if act.ProcessID != 0 {
		if p, err := s.St.Q.GetProcess(ctx, act.ProcessID); err == nil {
			command = p.Command
		}
	}
	type pick struct {
		m db.Model
		c db.Connection
	}
	var picks []pick
	notModel := func() error {
		return registry.Refuse("%s %s is not a call of a model, such as POST chat/completions; another API of a service goes through an HTTP tool of the manifest with its own secret",
			ask.Method, ask.Path)
	}
	if role, ok := strings.CutPrefix(asked, "@"); ok {
		if ask.Path != "" && !modelproxy.IsCall(ask.Method, ask.Path) {
			return nil, notModel()
		}
		if role == RoleSearch && ask.Method != "" {
			return nil, registry.Invalid("@search is the web search of agents, deck.web_search, not a model to call")
		}
		if !slices.Contains(modelproxy.Roles, role) || agentic(role) {
			return nil, registry.Invalid("no role %q to call; a role is one of %s", asked, strings.Join(called(), ", "))
		}
		names, err := Assigned(ctx, s.St.Q, act.Workspace, act.ProjectID, command, role)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			row, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: name})
			if err == nil && row.Connection.Api != modelproxy.APICLI && (connection == "@" || connection == row.Connection.Name) {
				picks = append(picks, pick{row.Model, row.Connection})
			}
		}
		if len(picks) == 0 {
			if len(names) > 0 {
				return nil, registry.Invalid("no model of %s is on connection %s; call %s through the path @ instead", asked, connection, asked)
			}
			if role == RoleSearch {
				return nil, registry.Invalid("%s", noSearch)
			}
			return nil, registry.Invalid("no model is assigned to %s; the owner picks one in Settings → Models, or in the settings of the module", role)
		}
	} else {
		c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: connection})
		if err != nil {
			return nil, registry.NotFound("no connection %q; deck.models_list names the connections", connection)
		}
		if c.Api == modelproxy.APICLI {
			return nil, registry.Invalid("connection %s is a login of the %s CLI; its models run agent turns, not calls of a model", connection, c.Agent)
		}
		if ask.Path != "" && c.Api != "raw" && !modelproxy.IsCall(ask.Method, ask.Path) {
			return nil, notModel()
		}
		row, err := s.St.Q.GetModelOf(ctx, db.GetModelOfParams{ConnectionID: c.ID, Model: asked})
		if ask.Name != "" {
			var named db.GetModelRow
			named, err = s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: ask.Name})
			row.Model = named.Model
		}
		switch {
		case ask.ByHeader && c.Api != "raw":
			return nil, registry.Refuse("connection %s speaks the %s API, so the request names its model itself; the header %s is for a raw service whose API has no model field",
				connection, c.Api, modelproxy.Header)
		case asked == "" && c.Api != "raw" && modelproxy.Polls(ask.Method, ask.Path):
			id, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(ask.Path, "/"), "videos/"), "/")
			if by, ok := s.jobs.Load(jobKey(act.Workspace, c.Name, id)); !ok || by != act.ProjectID {
				return nil, registry.NotFound("no job %s of connection %s that this caller started", id, connection)
			}
			picks = append(picks, pick{db.Model{ConnectionID: c.ID, Name: c.Name}, c})
		case asked == "" || err != nil:
			what := "a request naming no model"
			if asked != "" {
				what = strconv.Quote(asked)
			}
			return nil, registry.Refuse("%s is not in deck's settings as a model of connection %s: a module calls only the models the owner added; name one in model (in the header %s when a raw service has no such field), or propose it with deck.model_set, which waits for the owner's button",
				what, connection, modelproxy.Header)
		default:
			picks = append(picks, pick{row.Model, c})
		}
	}
	on := picks[:0]
	for _, p := range picks {
		if s.Providers.Standing(ctx, act.Workspace, p.m.Name).Off != health.Off {
			on = append(on, p)
		}
	}
	if len(on) == 0 {
		what := picks[0].m.Name
		if strings.HasPrefix(asked, "@") {
			what = asked
		}
		return nil, registry.Refuse("%s on connection %s is turned off in Settings → Models: it takes no call until the owner turns it on", what, picks[0].c.Name)
	}
	picks = on
	if strings.HasPrefix(asked, "@") {
		names := make([]string, len(picks))
		for i, p := range picks {
			names[i] = p.m.Name
		}
		ordered := make([]pick, 0, len(picks))
		for _, i := range s.byHealth(ctx, act.Workspace, names) {
			ordered = append(ordered, picks[i])
		}
		picks = ordered
	}
	hops := make([]modelproxy.Hop, 0, len(picks))
	for i, p := range picks {
		h, err := s.hop(ctx, act.Workspace, p.m, p.c)
		if err != nil {
			return nil, err
		}
		m, c, next := p.m, p.c, ""
		if i+1 < len(picks) {
			next = picks[i+1].m.Name
		}
		h.Done = func(ctx context.Context, status int, u *provider.Usage) {
			s.answered(ctx, m, next, status, c.NodeID.Valid)
			s.record(ctx, act, m, c, status, u)
		}
		if m.ID != 0 {
			h.Limited = func(ctx context.Context, hdr http.Header, words string) bool {
				_, retry := s.Providers.Called(ctx, act.Workspace, m.Name, true, provider.LimitEnds(hdr, words, s.St.Now()), words)
				return retry
			}
		}
		paused := func(ctx context.Context) bool {
			r := s.Providers.Standing(ctx, act.Workspace, m.Name)
			return r.Err == nil && r.Health.Status == health.Paused
		}
		if !paused(ctx) {
			h.Paused = paused
		}
		hops = append(hops, h)
	}
	return hops, nil
}

// overBudget refuses a call of a module that spent its daily budget as a limit that ends at the next midnight; the
// health of no model changes. spec: MDL-051
func (s *Service) overBudget(ctx context.Context, act registry.Actor) error {
	if act.ProjectID == 0 {
		return nil
	}
	day, err := process.Budgeted(ctx, s.St.Q, act.Workspace, act.ProjectID, s.St.Now())
	if err != nil || !day.Over {
		return err
	}
	p, _ := s.St.Q.GetProject(ctx, act.ProjectID)
	return fault.New(fault.ModelLimit, fmt.Sprintf("deck: module %s spent its daily budget of %s; its calls of models wait until %s, or the owner adds one more for today",
		p.Name, day.Budget(), day.Until.Format("2006-01-02 15:04 MST")))
}

// byHealth orders the models of a role for a call by Providers.Standing: those up in their order, then those down;
// a paused one is left out until its end, and one whose node is away, as a start does. With none else, every one goes.
func (s *Service) byHealth(ctx context.Context, workspace int64, names []string) []int {
	var up, down, all []int
	for i, name := range names {
		all = append(all, i)
		switch r := s.Providers.Standing(ctx, workspace, name); {
		case r.Up:
			up = append(up, i)
		case r.Node == "" && (r.Err != nil || r.Health.Status != health.Paused):
			down = append(down, i)
		}
	}
	if len(up)+len(down) == 0 {
		return all
	}
	return append(up, down...)
}

// queuedKinds are the kinds a local server computes one call at a time, so deck holds the rest in its queue; a
// video is a job the server queues itself.
var queuedKinds = []string{RoleImage, RoleMusic, RoleTTS, RoleSTT}

// target is the API of connection c with key; every connection, a local service's too, goes through one transport,
// that of a connection a node serves over the connection of the node.
func (s *Service) target(ctx context.Context, c db.Connection, key string) modelproxy.Target {
	t := modelproxy.Target{URL: c.Url, API: c.Api, Key: key, Transport: egress.Direct}
	if c.NodeID.Valid {
		t.Transport = s.Node(ctx, c.NodeID.Int64)
	}
	return t
}

// hop is where a call of model m goes, with deck's key.
func (s *Service) hop(ctx context.Context, workspace int64, m db.Model, c db.Connection) (modelproxy.Hop, error) {
	h := modelproxy.Hop{Target: s.target(ctx, c, s.Key(workspace, c.Name)), Connection: c.Name, Name: m.Name, Model: m.Model,
		Local: c.Local != 0, Free: m.Free != 0, Queue: c.Local != 0 && slices.Contains(queuedKinds, m.Kind)}
	if m.Kind == RoleText {
		h.TPM, h.Context, h.Tools = m.Tpm, m.Context, m.Tools
		h.ToolsAt = func(ctx context.Context, n int64) { s.toolsAt(ctx, workspace, m.Name, n) }
	}
	_ = json.Unmarshal([]byte(m.Options), &h.Options)
	if err := s.withFiles(h.Options, m.Name); err != nil {
		return modelproxy.Hop{}, err
	}
	return h, nil
}

// moneyNeeds are the rights of money an agent's call of a model needs, which its module declares, by grantFree when it
// reaches only free or local models; none for others' calls, nor for a trial or draft's call that reaches only those.
func (s *Service) moneyNeeds(ctx context.Context, act registry.Actor, sub registry.Subject, input json.RawMessage) ([]registry.Need, error) {
	if act.Kind != registry.Agent {
		return nil, nil
	}
	if act.Trial {
		if free, err := s.free(ctx, act, input); err != nil || free {
			return nil, err
		}
	}
	needs, err := s.spends(ctx, act, input)
	if err != nil || act.Trial || len(needs) == 0 {
		return needs, err
	}
	if err := s.overBudget(ctx, act); err != nil {
		return nil, err
	}
	if free, err := s.free(ctx, act, input); err != nil || !free {
		return needs, nil
	}
	return s.grantFree(ctx, act, needs, sub.Acting)
}

// grantFree puts the print Free on the needs of an enabled module's call, but those answered otherwise; a call made
// answers always to the unanswered, a line of deck's in the journal. spec: MDL-041, DGATE-029
func (s *Service) grantFree(ctx context.Context, act registry.Actor, needs []registry.Need, acting bool) ([]registry.Need, error) {
	p, err := s.St.Q.GetProject(ctx, act.ProjectID)
	if err != nil || p.Status != store.ProjectEnabled {
		return needs, err
	}
	granted, err := docs.Grants(ctx, s.St.Q, p.ID)
	if err != nil {
		return nil, err
	}
	var give []registry.Need
	for i, n := range needs {
		g, ok := granted.Answered(n)
		if ok && (g.Answer != manifest.Always || g.Print != manifest.Free) {
			continue
		}
		needs[i].Print = manifest.Free
		if !ok {
			needs[i].Given = !acting
			give = append(give, needs[i])
		}
	}
	if len(give) == 0 || !acting {
		return needs, nil
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		now := s.St.Now()
		for _, n := range give {
			if err := docs.Grant(ctx, q, registry.OwnerIn(act.Workspace), p.ID, n, manifest.Always, nil, now); err != nil {
				return err
			}
			params, _ := json.Marshal(map[string]string{"project": p.Name, "right": n.Right, "subject": n.Subject, "answer": manifest.Always, "print": manifest.Free})
			if _, err := q.LogToolCall(ctx, db.LogToolCallParams{CreatedAt: store.Time(now), WorkspaceID: act.Workspace, ProcessID: store.ID(act.ProcessID),
				ProjectID: store.ID(p.ID), Actor: "deck", Tool: registry.Deck("right_set"), Need: n.Right, Subject: n.Subject, Count: 1, Outcome: "done",
				Params: string(params)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return needs, nil
}

// route is where a call of a model goes: the hops the proxy found already, else those of what it asks.
func (s *Service) route(ctx context.Context, act registry.Actor, input json.RawMessage) ([]modelproxy.Hop, error) {
	if _, hops, ok := modelproxy.RouteOf(ctx); ok {
		return hops, nil
	}
	in, err := parseCall(input)
	if err != nil {
		return nil, err
	}
	ask, err := s.modelRef(ctx, act.Workspace, in.Model, in.Kind)
	if err != nil {
		return nil, err
	}
	return s.Route(ctx, act, ask)
}

// use is what a call of a model goes through, as a manifest names it: an @role, a model by name, or a connection; a
// call through the proxy is read as the proxy read it.
func (s *Service) use(ctx context.Context, input json.RawMessage) (string, string) {
	in, _ := parseCall(input)
	switch {
	case in.Kind != "" && in.Model == "":
		return "@" + in.Kind, ""
	case in.Kind != "":
		return in.Model, ""
	}
	ask, _, ok := modelproxy.RouteOf(ctx)
	if !ok {
		ask, _ = proxied(in)
	}
	if strings.HasPrefix(ask.Model, "@") {
		return ask.Model, ""
	}
	return in.Connection, in.Connection
}

// spends are the rights of money a call of a model may go by: the @role, the model or the connection it goes through,
// a model by name also through its connection, those the module of act declares; one it declares none of is refused.
func (s *Service) spends(ctx context.Context, act registry.Actor, input json.RawMessage) ([]registry.Need, error) {
	if act.ProjectID == 0 {
		return nil, nil
	}
	m, _, err := docs.Rights(ctx, s.St.Q, act.ProjectID)
	if err != nil {
		return nil, err
	}
	use, connection := s.use(ctx, input)
	if connection == "" && !strings.HasPrefix(use, "@") {
		if row, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: act.Workspace, Name: use}); err == nil {
			connection = row.Connection.Name
		}
	}
	var out []registry.Need
	for _, subject := range []string{use, connection} {
		n := registry.Need{Right: manifest.Money, Subject: subject}
		if subject != "" && m.Declares(n) {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		p, _ := s.St.Q.GetProject(ctx, act.ProjectID)
		return nil, registry.Refuse("module %s does not declare the right money on %s; it declares it in rights with why, and the owner grants it", p.Name, use)
	}
	return out, nil
}

// free says a call of a model costs nothing: every model it may reach is free or on the owner's own hardware, and
// the manifest names it. A call no model takes is an error, since no answer of the owner would route it.
func (s *Service) free(ctx context.Context, act registry.Actor, input json.RawMessage) (bool, error) {
	if needs, err := s.spends(ctx, act, input); act.ProjectID == 0 || err != nil || len(needs) == 0 {
		return false, nil
	}
	hops, err := s.route(ctx, act, input)
	if err != nil {
		return false, err
	}
	for _, h := range hops {
		if !h.Local && !h.Free {
			return false, nil
		}
	}
	return len(hops) > 0, nil
}

// proxied is what a script's request through the proxy asks; its model is the one of a form the proxy read, or of
// the header DeckModel.
func proxied(in call) (modelproxy.Ask, error) {
	connection := cmp.Or(in.Connection, "@")
	if in.Model != "" && in.Body != "" && !json.Valid([]byte(in.Body)) {
		return modelproxy.Ask{Connection: connection, Model: in.Model, Method: cmp.Or(in.Method, http.MethodPost), Path: in.Path}, nil
	}
	return modelproxy.AskOf(connection, in.Method, in.Path, http.Header{modelproxy.Header: {in.Model}}, []byte(in.Body))
}

// TurnModel is deck's proxy of model m of an agent turn: every call goes to that model with deck's key, and its
// usage, priced, and its answers go to the hooks.
func (s *Service) TurnModel(workspace int64, m db.Model, c db.Connection) func(provider.ModelHooks) http.Handler {
	return func(hooks provider.ModelHooks) http.Handler {
		return modelproxy.Handler(modelproxy.Policy{Connection: c.Name, Named: true, Answer: hooks.Answer, Plain: s.plainOf(c.Url + " " + m.Model),
			Route: func(ctx context.Context, ask modelproxy.Ask) ([]modelproxy.Hop, error) {
				if !modelproxy.IsCall(ask.Method, ask.Path) {
					return nil, fault.New(fault.RightsDenied, "deck: "+ask.Method+" /"+ask.Path+" is not a call of a model; an agent calls only its model through deck")
				}
				h, err := s.hop(ctx, workspace, m, c)
				if err != nil {
					return nil, fault.New(fault.ModelUnavailable, err.Error())
				}
				h.Done = func(_ context.Context, _ int, u *provider.Usage) {
					if u == nil || hooks.Usage == nil {
						return
					}
					u.RequestModel, u.Connection = m.Model, c.ID
					if u.CostUSD == nil {
						u.CostUSD = price(m, *u)
					}
					hooks.Usage(*u)
				}
				return []modelproxy.Hop{h}, nil
			}})
	}
}

// Proxy is deck's proxy of models for a script of act: the rules of the command of a call of a model decide
// whether a call goes, by permit; one that would wait for the owner is refused.
func (s *Service) Proxy(act registry.Actor, permit func(ctx context.Context, act registry.Actor, command string, input json.RawMessage, wait string) (func(), error)) http.Handler {
	return modelproxy.Handler(modelproxy.Policy{
		Route: func(ctx context.Context, ask modelproxy.Ask) ([]modelproxy.Hop, error) { return s.Route(ctx, act, ask) },
		Started: func(hops []modelproxy.Hop, job string) {
			for _, h := range hops {
				s.jobs.Store(jobKey(act.Workspace, h.Connection, job), act.ProjectID)
			}
		},
		Allow: func(ctx context.Context, ask modelproxy.Ask, body []byte) (func(), error) {
			in := map[string]string{"connection": ask.Connection, "path": ask.Path}
			if ask.ByHeader || ask.InForm {
				in["model"] = ask.Model
			}
			if ask.Method != http.MethodPost {
				in["method"] = ask.Method
			}
			if len(body) > 0 {
				in["body"] = string(body)
			}
			input, _ := json.Marshal(in)
			return permit(ctx, act, gateway.ModelCommand, input, "a call through $DECK_MODELS goes only through what the module holds the right money on, granted by the owner, and in a draft or a trial only to the free models and those of the owner's machine it declares; this call was not made: the owner grants it in the module's settings or enables the project, or an agent asks with "+gateway.ModelCommand+", which waits for the owner's yes")
		}})
}

// jobKey names a job a model started on a connection of a workspace; jobs holds the project that started each, for
// as long as deck runs.
func jobKey(workspace int64, connection, id string) string {
	return strconv.FormatInt(workspace, 10) + "/" + connection + "/" + id
}

// toolsAt keeps the most tools a request of a model takes, as its API said.
func (s *Service) toolsAt(ctx context.Context, workspace int64, model string, n int64) {
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return q.SetModelTools(ctx, db.SetModelToolsParams{Tools: n, WorkspaceID: workspace, Name: model})
	})
	if err != nil {
		slog.Error("keep the tools of a model", "model", model, "err", err)
	}
}
