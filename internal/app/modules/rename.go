package modules

import (
	"context"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/manifest"
	"deck2/internal/registry"
)

type projectRenameIn struct {
	Project string `type:"project" desc:"The module"`
	Title   string `desc:"The name the owner sees"`
}

// projectRename gives a module the name the owner sees as a new revision of its manifest; its name, which commands,
// data and rights go by, stays. spec: SCR-045
func (s *Service) projectRename(ctx context.Context, act registry.Actor, in projectRenameIn) (any, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, registry.Invalid("a module needs a name to show")
	}
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	if p.Builtin == 1 {
		return nil, registry.Invalid("Deki is renamed by deck.mascot_set")
	}
	cur, err := docs.CurrentText(ctx, s.St.Q, docs.ProjectScope(p), docs.KindManifest, docs.ManifestName)
	if err != nil {
		return nil, err
	}
	text, err := manifest.WithMember([]byte(cur), "title", title)
	if err != nil {
		return nil, registry.Invalid("the manifest of %s is not read: %v", p.Name, err)
	}
	return s.SaveManifest(ctx, act, p, text, "renamed to "+title, 0, 0)
}

func (s *Service) renameCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("project_rename", "Rename module",
			"Gives a module the name the owner sees, as a new revision of its manifest; its name, which its commands, data and rights go by, stays.",
			registry.OwnerOnly, s.projectRename).Stays(),
	}
}
