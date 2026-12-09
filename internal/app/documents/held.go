package documents

import (
	"context"
	"fmt"

	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

// heldRow is an instruction the owner gave for a while, in force now, which the owner cancels by deleting it.
type heldRow struct {
	Document    int64  `json:"document"`
	Project     string `json:"project"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Until is the last day it holds, empty until the owner cancels it; Term says it in the owner's words.
	Until string `json:"until,omitempty"`
	Term  string `json:"term"`
}

type heldListIn struct {
	Lang string `opt:"" desc:"Language of the lines, such as ru; English without one"`
}

// held are the instructions in force in the memory of every project of the workspace, the nearest end first in each.
// spec: MST-036
func (s *Service) held(ctx context.Context, act registry.Actor, _ heldListIn) ([]heldRow, error) {
	ws := words.In(registry.Lang(ctx))
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	out := []heldRow{}
	for _, p := range ps {
		hs, err := docs.InForce(ctx, s.St.Q, p.WorkspaceID, p.ID, s.St.Now())
		if err != nil {
			return nil, err
		}
		for _, h := range hs {
			term := manifest.Tr(ws, "until you cancel")
			if h.Fact.Expires != "" {
				term = fmt.Sprintf(manifest.Tr(ws, "until %s"), h.Fact.Expires)
			}
			out = append(out, heldRow{Document: h.ID, Project: p.Name, Name: h.Fact.Name, Description: untrusted.Cut(h.Fact.Description, 200),
				Until: h.Fact.Expires, Term: term})
		}
	}
	return out, nil
}

func (s *Service) heldCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("memory_instructions_list", "Instructions for a while",
			"Lists the instructions the owner gave for a while that are in force, each with its module and the last day it holds or none until the owner cancels it.",
			registry.OwnerSide, s.held).Brief("document", "description", "term").Untooled().On(events.Documents, events.Projects),
	}
}
