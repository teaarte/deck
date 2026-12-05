package project

import (
	"context"
	"slices"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/store/db"
)

// nodeNeed is what a module needs of the machines, from the agents and models its manifest names and where its scripts
// run (ScriptsAt): what no machine has, and the node off that alone has the rest. spec: OPS-015, DOPS-014
func (s *Service) nodeNeed(ctx context.Context, workspace, projectID int64, m *manifest.Manifest, folders []db.ProjectFolder) (missing []string, waitsFor string) {
	missing = []string{}
	if s.Where == nil {
		return missing, ""
	}
	wait := func(node string) {
		if waitsFor == "" {
			waitsFor = node
		}
	}
	if m != nil {
		runs := named(m)
		for _, name := range append(runs, uses(m, runs)...) {
			node, off, ok := s.Where(ctx, workspace, name, slices.Contains(runs, name))
			switch {
			case !ok:
				missing = append(missing, name)
			case off:
				wait(node)
			}
		}
	}
	if len(folders) > 0 && s.ScriptsAt != nil {
		switch place, err := s.ScriptsAt(ctx, projectID); {
		case err != nil:
			for _, f := range folders {
				missing = once(missing, f.Name)
			}
		case place.Away != "":
			wait(place.Away)
		}
	}
	return missing, waitsFor
}

// Need is what a module needs of the machines, as projects_list says it: what no machine has, and the node off that
// alone has the rest.
func (s *Service) Need(ctx context.Context, p db.Project, m *manifest.Manifest) (missing []string, waitsFor string) {
	fs, _ := s.St.Q.ListProjectFolders(ctx, p.ID)
	return s.nodeNeed(ctx, p.WorkspaceID, p.ID, m, fs)
}

// Lacks are the agents and models a manifest names that no machine of a workspace has.
func (s *Service) Lacks(ctx context.Context, workspace int64, m *manifest.Manifest) []string {
	missing, _ := s.nodeNeed(ctx, workspace, 0, m, nil)
	return missing
}

// named are the agents and models the commands of a manifest run on, each once: the providers of its commands and the
// models of its model commands; the free models and @roles are the owner's assignment, not a machine.
func named(m *manifest.Manifest) []string {
	var out []string
	for _, c := range m.Commands {
		out = once(out, c.Provider)
		out = once(out, c.Executor.Model)
	}
	return out
}

// uses are what a manifest spends money through that its commands do not run on.
func uses(m *manifest.Manifest, runs []string) []string {
	var out []string
	for _, u := range m.Uses() {
		if !slices.Contains(runs, u) {
			out = once(out, u)
		}
	}
	return out
}

func once(out []string, name string) []string {
	if name != "" && name != manifest.FreeProvider && !strings.HasPrefix(name, "@") && !slices.Contains(out, name) {
		out = append(out, name)
	}
	return out
}
