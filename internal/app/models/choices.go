package models

import (
	"context"
	"slices"
	"strings"

	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type modelChoicesIn struct {
	Connection string `desc:"The connection picked"`
	Kind       string `opt:"" desc:"The kind picked"`
}

// modelChoices are the choices of the next step of adding a model: the kinds its connection takes, and with a kind
// the agents that may run it and the models of the kind its API or CLI lists.
type modelChoices struct {
	Kinds  []kindChoice  `json:"kinds"`
	Agents []agentChoice `json:"agents"`
	Models []modelChoice `json:"models"`
}

// modelChoice is a model a connection lists by its id in the API.
type modelChoice struct {
	Model string `json:"model"`
}

// kindChoice is a kind a connection takes; Account is the connection by the name the owner reads it by.
type kindChoice struct {
	Connection string `json:"connection"`
	Account    string `json:"account"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
}

// agentChoice is an agent that may run the model, Title it by the name the owner reads it by.
type agentChoice struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// modelChoices offers the agents model_set takes: runs, the one rule of both. spec: MDL-045, DMDL-029
func (s *Service) modelChoices(ctx context.Context, act registry.Actor, in modelChoicesIn) (modelChoices, error) {
	out := modelChoices{Kinds: []kindChoice{}, Agents: []agentChoice{}, Models: []modelChoice{}}
	c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Connection})
	if err != nil {
		return out, registry.NotFound("no connection %q", in.Connection)
	}
	ws := words.In(registry.Lang(ctx))
	for _, k := range modelproxy.Kinds {
		if c.Api != modelproxy.APICLI || k == modelproxy.KindText {
			out.Kinds = append(out.Kinds, kindChoice{Connection: c.Name, Account: s.Name(ctx, act.Workspace, c.Name), Kind: k, Title: manifest.KeyText(ws, k)})
		}
	}
	if in.Kind == "" {
		return out, nil
	}
	out.Models = s.offered(ctx, act.Workspace, c, in.Kind)
	if in.Kind != modelproxy.KindText {
		return out, nil
	}
	names, installed := s.Providers.Agents(ctx)
	for _, a := range names {
		if _, err := s.runs(ctx, act.Workspace, c, a, names, installed); err == nil {
			out.Agents = append(out.Agents, agentChoice{Name: a, Title: s.Name(ctx, act.Workspace, a)})
		}
	}
	return out, nil
}

// offered are the models of a kind a connection lists, by its CLI for a login and by its API for a key, a model whose
// list says no kind under every kind; none when it lists none. spec: MDL-045, DMDL-029
func (s *Service) offered(ctx context.Context, workspace int64, c db.Connection, kind string) []modelChoice {
	out := []modelChoice{}
	if c.Api == modelproxy.APICLI {
		names, installed := s.Providers.Agents(ctx)
		cli, err := s.runs(ctx, workspace, c, c.Agent, names, installed)
		if err != nil || cli == nil || kind != modelproxy.KindText {
			return out
		}
		list, _ := cli.Models(ctx)
		for _, m := range list {
			if m.Refused == "" && len(m.Names) > 0 {
				out = append(out, modelChoice{Model: m.Names[0]})
			}
		}
		return out
	}
	list, _, err := s.list(ctx, workspace, c)
	if err != nil {
		return out
	}
	for _, m := range list {
		if k := m.kind(); k == "" || k == kind {
			out = append(out, modelChoice{Model: m.ID})
		}
	}
	slices.SortFunc(out, func(a, b modelChoice) int { return strings.Compare(a.Model, b.Model) })
	return out
}

func (s *Service) choiceCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("model_choices_list", "Model choices", "The kinds a model of a connection may make and, of a kind, the agents that may run one and the models it lists.",
			registry.OwnerOnly, s.modelChoices).Brings(registry.FromDeck).On(events.Models, events.Health).Enum("kind", modelproxy.Kinds...),
	}
}
