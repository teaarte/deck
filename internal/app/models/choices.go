package models

import (
	"context"

	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type modelChoicesIn struct {
	Connection string `desc:"The connection picked"`
	Kind       string `opt:"" enum:"text|image|tts|stt|music|video|search" desc:"The kind picked"`
}

// modelChoices are the choices of the next step of adding a model: the kinds its connection takes, and with a kind
// the agents that may run it.
type modelChoices struct {
	Kinds  []kindChoice  `json:"kinds"`
	Agents []agentChoice `json:"agents"`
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

var kinds = []string{modelproxy.KindText, modelproxy.KindImage, modelproxy.KindTTS, modelproxy.KindSTT, modelproxy.KindMusic, modelproxy.KindVideo, modelproxy.KindSearch}

// modelChoices offers the agents model_set takes: runs, the one rule of both. spec: MDL-045, DMDL-029
func (s *Service) modelChoices(ctx context.Context, act registry.Actor, in modelChoicesIn) (modelChoices, error) {
	out := modelChoices{Kinds: []kindChoice{}, Agents: []agentChoice{}}
	c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Connection})
	if err != nil {
		return out, registry.NotFound("no connection %q", in.Connection)
	}
	ws := words.In(registry.Lang(ctx))
	for _, k := range kinds {
		if c.Api != modelproxy.APICLI || k == modelproxy.KindText {
			out.Kinds = append(out.Kinds, kindChoice{Connection: c.Name, Account: s.Name(ctx, act.Workspace, c.Name), Kind: k, Title: manifest.TrText(ws, k)})
		}
	}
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

func (s *Service) choiceCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("model_choices_list", "Model choices", "The kinds a model of a connection may make and the agents that may run one of a kind.",
			registry.OwnerOnly, s.modelChoices).Brings(registry.FromDeck).On(events.Models, events.Health),
	}
}
