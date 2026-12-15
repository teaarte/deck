package snapshots

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type diskListIn struct {
	Project string `type:"project" opt:"" desc:"Project name; deck's parts and every module of the workspace when left out"`
	Lang    string `opt:"" desc:"Language of the titles, such as ru; English without one"`
}

// diskRow is a part of what deck takes on its disk in bytes; a row of part module is one module with its records
// and documents in the base, its stored files, its folder and the caches in that folder.
type diskRow struct {
	Part      string `json:"part"`
	Title     string `json:"title"`
	Size      int64  `json:"size"`
	Project   string `json:"project,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Records   int64  `json:"records"`
	Documents int64  `json:"documents"`
	Files     int64  `json:"files"`
	Folder    int64  `json:"folder"`
	Caches    int64  `json:"caches"`
}

// diskList is what deck takes on its disk by part, then a row a module, the largest first.
// spec: OPS-018, DOPS-017
func (s *Service) diskList(ctx context.Context, act registry.Actor, in diskListIn) ([]diskRow, error) {
	var ps []db.Project
	if in.Project != "" {
		p, err := access.Project(ctx, s.St.Q, act, in.Project)
		if err != nil {
			return nil, err
		}
		ps = []db.Project{p}
	} else {
		all, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
		if err != nil {
			return nil, err
		}
		ps = all
	}
	sp, err := s.space(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := s.St.Q.CountWorkspaceFiles(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	records, err := s.St.Q.SizeWorkspaceRecords(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	documents, err := s.St.Q.SizeWorkspaceDocuments(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	ws := words.In(registry.Lang(ctx))
	tr := func(t string) string { return manifest.Tr(ws, t) }
	out := []diskRow{}
	if in.Project == "" {
		out = append(out, diskRow{Part: "base", Title: tr("Base"), Size: sp.base},
			diskRow{Part: "snapshots", Title: tr("Snapshots"), Size: sp.snapshots},
			diskRow{Part: "files", Title: tr("Files"), Size: sp.files})
		if sp.work != nil {
			out = append(out, diskRow{Part: "modules", Title: tr("Folders of modules"), Size: sp.work.modules, Caches: sp.work.caches},
				diskRow{Part: "runs", Title: tr("Folders of runs"), Size: sp.work.runs})
		}
		out = append(out, diskRow{Part: "free", Title: tr("Free"), Size: sp.free})
	}
	var mods []diskRow
	for _, p := range ps {
		r := diskRow{Part: "module", Project: p.Name, Title: p.Name, Icon: "box"}
		if m, err := docs.Manifest(ctx, s.St.Q, p); err == nil {
			r.Title, r.Icon, _ = manifest.Nav(p.Name, m, ws)
			r.Icon = cmp.Or(r.Icon, "box")
		}
		for _, c := range counts {
			if c.ProjectID == p.ID {
				r.Files = c.Size
			}
		}
		for _, c := range records {
			if c.ProjectID == p.ID {
				r.Records = c.Size
			}
		}
		for _, c := range documents {
			if c.ProjectID.Int64 == p.ID {
				r.Documents = c.Size
			}
		}
		if sp.work != nil {
			for _, m := range sp.work.by {
				if m.id == p.ID {
					r.Folder, r.Caches = m.size, m.caches
				}
			}
		}
		r.Size = r.Records + r.Documents + r.Files + r.Folder
		mods = append(mods, r)
	}
	slices.SortFunc(mods, func(a, b diskRow) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), strings.Compare(a.Project, b.Project))
	})
	return append(out, mods...), nil
}
