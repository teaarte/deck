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

type kindChoice struct {
	Connection string `json:"connection"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
}

type agentChoice struct {
	Name string `json:"name"`
}

var kinds = []string{modelproxy.KindText, modelproxy.KindImage, modelproxy.KindTTS, modelproxy.KindSTT, modelproxy.KindMusic, modelproxy.KindVideo, modelproxy.KindSearch}

// modelChoices follows model_set: a login of a CLI makes text in its own CLI alone, an ACP agent a text model of openai.
// spec: MDL-045, DMDL-029
func (s *Service) modelChoices(ctx context.Context, act registry.Actor, in modelChoicesIn) (modelChoices, error) {
	out := modelChoices{Kinds: []kindChoice{}, Agents: []agentChoice{}}
	c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Connection})
	if err != nil {
		return out, registry.NotFound("no connection %q", in.Connection)
	}
	ws := words.In(registry.Lang(ctx))
	for _, k := range kinds {
		if c.Api != modelproxy.APICLI || k == modelproxy.KindText {
			out.Kinds = append(out.Kinds, kindChoice{Connection: c.Name, Kind: k, Title: manifest.TrText(ws, k)})
		}
	}
	switch {
	case in.Kind != modelproxy.KindText:
	case c.Api == modelproxy.APICLI:
		out.Agents = append(out.Agents, agentChoice{Name: c.Agent})
	case c.Api == "openai":
		for _, a := range s.Agents(ctx) {
			if s.Installed(a) {
				out.Agents = append(out.Agents, agentChoice{Name: a})
			}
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
