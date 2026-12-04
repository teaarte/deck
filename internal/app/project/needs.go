package project

import (
	"context"
	"slices"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/store/db"
)

// nodeNeed is what a module needs of the machines, derived from the agents and models its manifest names and the
// folders it has: what no machine has, and the node off that alone has the rest. spec: OPS-015, DOPS-014
func (s *Service) nodeNeed(ctx context.Context, workspace int64, m *manifest.Manifest, folders []db.ProjectFolder) (missing []string, waitsFor string) {
	missing = []string{}
	if s.Where == nil || s.NodeOf == nil {
		return missing, ""
	}
	wait := func(node string) {
		if waitsFor == "" {
			waitsFor = node
		}
	}
	if m != nil {
		for _, name := range named(m) {
			node, off, ok := s.Where(ctx, workspace, name)
			switch {
			case !ok:
				missing = append(missing, name)
			case off:
				wait(node)
			}
		}
	}
	var seen []string
	for _, f := range folders {
		if slices.Contains(seen, f.Name) {
			continue
		}
		seen = append(seen, f.Name)
		served, away := false, ""
		for _, r := range folders {
			if r.Name != f.Name {
				continue
			}
			if r.NodeID == 0 {
				served = true
				break
			}
			if node, off, ok := s.NodeOf(ctx, r.NodeID); ok && !off {
				served = true
			} else if ok && away == "" {
				away = node
			}
		}
		switch {
		case served:
		case away != "":
			wait(away)
		default:
			missing = append(missing, f.Name)
		}
	}
	return missing, waitsFor
}

// Lacks are the agents and models a manifest names that no machine of a workspace has.
func (s *Service) Lacks(ctx context.Context, workspace int64, m *manifest.Manifest) []string {
	missing, _ := s.nodeNeed(ctx, workspace, m, nil)
	return missing
}

// named are the agents and models a manifest names, each once: the providers of its commands, the models of its model
// commands and what it spends money through; the free models and @roles are the owner's assignment, not a machine.
func named(m *manifest.Manifest) []string {
	var out []string
	add := func(name string) {
		if name != "" && name != manifest.FreeProvider && !strings.HasPrefix(name, "@") && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, c := range m.Commands {
		add(c.Provider)
		add(c.Executor.Model)
	}
	for _, u := range m.Uses() {
		add(u)
	}
	return out
}
