package frame

import (
	"context"
	"slices"

	"deck2/internal/access"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store/db"
)

type dockPinIn struct {
	Project string `desc:"The module to pin to the dock or take out of it"`
	Pinned  bool   `desc:"True pins the module at the end of the dock, false takes it out"`
}

// dockPin pins a module at the end of the dock or takes it out; the pins of projects gone are dropped. spec: SCR-039
func (s *Service) dockPin(ctx context.Context, act registry.Actor, in dockPinIn) (any, error) {
	p, err := access.ByName(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	if p.Builtin != 0 {
		return nil, registry.Invalid("the master stands in the dock as Deki and is not pinned")
	}
	var dock []int64
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		ps, err := q.ListWorkspaceProjects(ctx, act.Workspace)
		if err != nil {
			return err
		}
		dock = slices.DeleteFunc(settings.Dock(ctx, q, act.Workspace), func(id int64) bool {
			return id == p.ID || !slices.ContainsFunc(ps, func(x db.Project) bool { return x.ID == id })
		})
		if in.Pinned {
			dock = append(dock, p.ID)
		}
		return settings.SetDock(ctx, q, act.Workspace, dock)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "pinned": in.Pinned, "dock": len(dock)}, nil
}

// pinPress is the press of a module's card that pins it to the dock, or unpins it when it is pinned.
func pinPress(ws map[string]string, project string, pinned bool) *manifest.Press {
	if pinned {
		return &manifest.Press{Label: manifest.Tr(ws, "Unpin from dock"), Icon: "pinned-off", Command: registry.Deck("dock_pin"),
			Params: map[string]any{"project": project, "pinned": false}}
	}
	return &manifest.Press{Label: manifest.Tr(ws, "Pin to dock"), Icon: "pin", Command: registry.Deck("dock_pin"),
		Params: map[string]any{"project": project, "pinned": true}}
}

func (s *Service) dockCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("dock_pin", "Pin to dock",
			"Pins a module at the end of the dock at the foot of every screen, the same on every device, or takes it out.",
			registry.OwnerSide, s.dockPin).Brings(registry.FromDeck).Stays(),
	}
}
