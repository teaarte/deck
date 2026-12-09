package project

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/upgrade"
)

// moduleKind is the document kind of a file of a module folder.
func moduleKind(m *manifest.Manifest, name string) string {
	switch {
	case name == docs.ManifestName:
		return docs.KindManifest
	case name == docs.PromptName:
		return docs.KindPrompt
	case strings.HasPrefix(name, docs.SkillsDir):
		return docs.KindSkill
	case strings.HasPrefix(name, docs.MemoryDir):
		return docs.KindMemory
	case strings.HasPrefix(name, "custom/"):
		return docs.KindCustom
	case slices.ContainsFunc(m.Scripts, func(s manifest.Script) bool { return s.File == name }):
		return docs.KindScript
	}
	return docs.KindDoc
}

type projectImportIn struct {
	Folder  string `opt:"" desc:"Absolute path of the folder"`
	File    string `type:"file" opt:"" desc:"A .zip of a module folder, as deck.project_export makes it; instead of folder"`
	Starter string `opt:"" desc:"A module deck ships for a start, by its name in deck.starters_list; instead of folder or file"`
	Link    string `opt:"" desc:"An https link of a module's .zip; a library entry has its sha256 checked, another link is marked not from the library"`
	Name    string `opt:"" desc:"Project name; the folder or file name when omitted"`
}

// importable lets someone other than the owner import only from the data of the master and from the folders the
// owner gave a project of the workspace, before anything in the folder is read; it is that folder and dir in it.
func (s *Service) importable(ctx context.Context, act registry.Actor, dir string) (string, string, error) {
	refused := registry.Refuse("%s is not a folder %s imports from: a draft comes from the data of the master or "+
		"from a folder the owner gave a project in Settings", dir, act.As())
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", refused
	}
	roots, err := s.St.Q.ListWorkspaceFolderPaths(ctx, act.Workspace)
	if err != nil {
		return "", "", err
	}
	if mp, err := access.Master(ctx, s.St.Q, act.Workspace); err == nil {
		roots = append(roots, s.Home.Data(mp.ID))
	}
	for _, r := range roots {
		if r, err := filepath.EvalSymlinks(r); err == nil && home.Within(r, real) {
			rel, _ := filepath.Rel(r, real)
			return r, rel, nil
		}
	}
	return "", "", refused
}

// projectImport creates a draft from a module folder, or from a .zip of one, in one transaction; hidden files are
// left out.
func (s *Service) projectImport(ctx context.Context, act registry.Actor, in projectImportIn) (any, error) {
	if n := btoi(in.Folder != "") + btoi(in.File != "") + btoi(in.Starter != "") + btoi(in.Link != ""); n != 1 {
		return nil, registry.Invalid("give folder, file or starter, or a link: one of them")
	}
	var (
		files                       []docs.File
		skipped                     []string
		from, name, version, unread string
	)
	switch {
	case in.Link != "":
		var err error
		if files, skipped, name, version, unread, err = s.Uploads.ReadLink(ctx, act, in.Link); err != nil {
			return nil, err
		}
		from = "link " + in.Link
	case in.Starter != "":
		var err error
		if files, err = s.Uploads.Starter(in.Starter); err != nil {
			return nil, err
		}
		from, name = "starter "+in.Starter, in.Starter
	case in.File != "":
		var err error
		if files, skipped, name, err = s.Uploads.ReadUpload(ctx, act, in.File); err != nil {
			return nil, err
		}
		from = "file " + name
	default:
		dir, err := home.Abs(in.Folder)
		if err != nil {
			return nil, registry.Invalid("%v", err)
		}
		top, rel := dir, "."
		if act.Kind != registry.Owner {
			if top, rel, err = s.importable(ctx, act, dir); err != nil {
				return nil, err
			}
		}
		if files, skipped, err = s.Uploads.ReadFolder(top, rel); err != nil {
			return nil, registry.Invalid("cannot read %s: %v", dir, err)
		}
		from, name = dir, filepath.Base(dir)
	}
	if len(skipped) > 0 {
		return nil, registry.Invalid("%s has files deck cannot take: %s", from, strings.Join(skipped, "; "))
	}
	out, err := s.importFiles(ctx, act, cmp.Or(in.Name, name), from, files, source{link: in.Link, version: version, unread: unread})
	if err != nil || in.File == "" {
		return out, err
	}
	// A .zip with the data of the module brings it back into the draft.
	res := out.(map[string]any)
	p, err := s.St.Q.GetProject(ctx, res["id"].(int64))
	if err != nil {
		return out, err
	}
	n, err := s.Uploads.RestoreUpload(ctx, act, p, in.File)
	if err != nil {
		return nil, fmt.Errorf("deck: draft %s was made, its data did not come back: %w", p.Name, err)
	}
	if n > 0 {
		res["data"] = n
	}
	return res, nil
}

// source is the https link a module was installed from and the version the library gave it, empty when it is not
// an entry of the library; unread is why the library's index did not read.
type source struct{ link, version, unread string }

// importFiles creates a draft from the files of a module; from is the folder they came from, or the file in words.
func (s *Service) importFiles(ctx context.Context, act registry.Actor, name, from string, files []docs.File, src source) (any, error) {
	var raw, prompt string
	total := 0
	for _, f := range files {
		total += len(f.Text)
		switch f.Name {
		case docs.ManifestName:
			raw = f.Text
		case docs.PromptName:
			prompt = f.Text
		}
	}
	if total > docs.MaxFolder {
		return nil, registry.Invalid("%s holds more than 32 MB of text", from)
	}
	if raw == "" {
		return nil, registry.Invalid("%s has no %s", from, docs.ManifestName)
	}
	raw = upgrade.Manifest(raw)
	pm, err := s.parseManifest([]byte(raw), false)
	if err != nil {
		return nil, err
	}
	reason := "imported from " + from
	p, err := s.createProject(ctx, act, name, []byte(raw), prompt, store.ProjectDraft, func(ctx context.Context, q *db.Queries, p db.Project) error {
		if filepath.IsAbs(from) {
			if err := q.SetImportedFrom(ctx, db.SetImportedFromParams{ImportedFrom: from, ID: p.ID}); err != nil {
				return err
			}
		}
		if src.link != "" {
			if err := q.SetProjectLink(ctx, db.SetProjectLinkParams{Link: src.link, LibraryVersion: src.version, ID: p.ID}); err != nil {
				return err
			}
		}
		for _, f := range files {
			if f.Name == docs.ManifestName || f.Name == docs.PromptName {
				continue
			}
			ref := docs.Ref{Scope: docs.ProjectScope(p), Name: f.Name}
			if _, _, _, err := docs.Save(ctx, q, ref, moduleKind(pm.m, f.Name), f.Text, act.Author(), reason); err != nil {
				return registry.Invalid("%s: %v", f.Name, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"id": p.ID, "name": p.Name, "status": p.Status, "files": len(files), "rights": s.Ungranted(ctx, p, pm.m)}
	w := append(s.unassigned(ctx, p, pm.m), s.untold(ctx, p, pm.m)...)
	if src.unread != "" {
		w = append(w, "the library did not read, so this module is not from the library: "+src.unread)
	}
	if len(w) > 0 {
		out["warnings"] = w
	}
	out["needs"] = slices.DeleteFunc(s.needs(ctx, p, pm.m, nil, nil), func(n needView) bool { return n.Done })
	return out, nil
}

type projectUpdateIn struct {
	Project string `type:"project" desc:"Project name"`
	Draft   string `opt:"" desc:"Set by deck on the request it holds: the print of the update whose diff the owner's yes saves"`
}

// updateConflict is a place of a file both the module's new version and an edit changed, each its own way.
type updateConflict struct {
	File string `json:"file"`
	Path string `json:"path,omitempty"`
	Edit string `json:"edit"`
	New  string `json:"new"`
}

type updateView struct {
	Project   string           `json:"project"`
	Version   string           `json:"version,omitempty"`
	Changed   []string         `json:"changed,omitempty"`
	Conflicts []updateConflict `json:"conflicts,omitempty"`
	// Waiting is the ask that holds the update of an enabled module as a draft until the owner's yes.
	Waiting int64  `json:"waiting,omitempty"`
	Text    string `json:"text,omitempty"`
	Saved
}

func (v updateView) Effect() (registry.Effect, int64) {
	if v.Waiting != 0 {
		return registry.Waiting, v.Waiting
	}
	return registry.Done, 0
}

// fileUpdate is what an update writes of a file: the new version's text, and the text with the edits merged in.
type fileUpdate struct {
	name, kind, cur, next, merged string
	doc                           db.Document
	gone                          bool
}

// projectUpdate brings the newest version of a module, the library's newest entry of its name or its link, with the
// edits since merged in; conflicts change nothing, and an enabled module's update waits for the owner's yes. spec: MOD-030
func (s *Service) projectUpdate(ctx context.Context, act registry.Actor, in projectUpdateIn) (any, error) {
	out, err := s.update(ctx, act, in)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) update(ctx context.Context, act registry.Actor, in projectUpdateIn) (updateView, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return updateView{}, err
	}
	if p.Link == "" {
		return updateView{}, registry.Invalid("%s was not installed by a link, so it has no newer version", p.Name)
	}
	files, skipped, link, version, err := s.Uploads.ReadUpdate(ctx, act, p.Link, p.LibraryVersion)
	if err != nil {
		return updateView{}, err
	}
	if len(skipped) > 0 {
		return updateView{}, registry.Invalid("%s has files deck cannot take: %s", link, strings.Join(skipped, "; "))
	}
	next := map[string]string{}
	for _, f := range files {
		next[f.Name] = f.Text
	}
	if next[docs.ManifestName] == "" {
		return updateView{}, registry.Invalid("%s has no %s", link, docs.ManifestName)
	}
	nm, err := s.parseManifest([]byte(upgrade.Manifest(next[docs.ManifestName])), false)
	if err != nil {
		return updateView{}, err
	}
	next[docs.ManifestName] = string(nm.text)
	out := updateView{Project: p.Name, Version: version}
	ds, err := s.St.Q.ListDocuments(ctx, db.ListDocumentsParams{WorkspaceID: p.WorkspaceID, ProjectID: store.ID(p.ID)})
	if err != nil {
		return out, err
	}
	var ups []fileUpdate
	var manifestRev int64
	var curManifest string
	merged := next[docs.ManifestName]
	for _, d := range ds {
		if d.RecordID.Valid {
			continue
		}
		cur, err := docs.Revision(ctx, s.St.Q, d, 0)
		if err != nil {
			return out, err
		}
		base, had, err := installedText(ctx, s.St.Q, d)
		if err != nil {
			return out, err
		}
		n, inNext := next[d.Name]
		delete(next, d.Name)
		up := fileUpdate{name: d.Name, kind: d.Kind, cur: cur.Text, next: n, merged: n, doc: d}
		switch {
		case !inNext && (!had || cur.Text != base):
			if had {
				out.Conflicts = append(out.Conflicts, updateConflict{File: d.Name, Edit: untrusted.Cut(cur.Text, 2000), New: "none"})
			}
			continue
		case !inNext:
			up.gone = true
		case d.Name == docs.ManifestName:
			manifestRev, curManifest = d.Current, cur.Text
			m, cs, err := manifest.Merge3([]byte(cur.Text), []byte(upgrade.Manifest(base)), []byte(n))
			if err != nil {
				return out, registry.Invalid("the manifest does not merge: %v", err)
			}
			for _, c := range cs {
				out.Conflicts = append(out.Conflicts, updateConflict{File: d.Name, Path: c.Path,
					Edit: untrusted.Cut(string(orNone(c.Edit)), 2000), New: untrusted.Cut(string(orNone(c.Next)), 2000)})
			}
			merged = manifest.Canonical(string(m))
			continue
		case !had && cur.Text == n:
			continue
		case !had:
			out.Conflicts = append(out.Conflicts, updateConflict{File: d.Name, Edit: untrusted.Cut(cur.Text, 2000), New: untrusted.Cut(n, 2000)})
			continue
		case had:
			var cs []docs.Conflict
			up.merged, cs = docs.Merge3(cur.Text, base, n)
			for _, c := range cs {
				out.Conflicts = append(out.Conflicts, updateConflict{File: d.Name,
					Edit: untrusted.Cut(strings.Join(c.Edit, "\n"), 2000), New: untrusted.Cut(strings.Join(c.Next, "\n"), 2000)})
			}
		}
		if up.gone || up.merged != cur.Text || up.next != base {
			ups = append(ups, up)
		}
	}
	if len(out.Conflicts) > 0 {
		return out, nil
	}
	pm, err := s.parseManifest([]byte(merged), false)
	if err != nil {
		return out, err
	}
	for name, text := range next {
		if name != docs.ManifestName {
			ups = append(ups, fileUpdate{name: name, kind: moduleKind(pm.m, name), next: text, merged: text})
		}
	}
	slices.SortFunc(ups, func(a, b fileUpdate) int { return strings.Compare(a.name, b.name) })
	if string(pm.text) != curManifest {
		out.Changed = append(out.Changed, docs.ManifestName)
	}
	for _, up := range ups {
		out.Changed = append(out.Changed, up.name)
	}
	if p.Status == store.ProjectEnabled && len(out.Changed) > 0 {
		print := updatePrint(p, link, version, manifestRev, pm.text, ups)
		if _, yes := gateway.Approved(ctx); !yes {
			out.Waiting, out.Text, err = s.holdUpdate(ctx, act, p, link, version, print, curManifest, string(pm.text), ups)
			return out, err
		}
		if in.Draft != print {
			return out, registry.Conflict("the update of %s changed since you saw it: the module or its newer version moved; update it again to see the change as it is now", p.Name)
		}
	}
	reason := docs.UpdateReason + " " + link
	if version != "" {
		reason += ", version " + version
	}
	manifestReason, nextManifest := reason, string(nm.text)
	if string(pm.text) != nextManifest {
		manifestReason = "the edits carried over to " + reason
	}
	scope := docs.ProjectScope(p)
	out.Saved, err = s.saveManifest(ctx, act, p, pm.text, manifestReason, 0, manifestRev, func(ctx context.Context, q *db.Queries) error {
		if string(pm.text) != nextManifest {
			ref := docs.Ref{Scope: scope, Name: docs.ManifestName}
			if _, _, _, err := docs.Save(ctx, q, ref, docs.KindManifest, nextManifest, act.Author(), reason); err != nil {
				return err
			}
		}
		for _, up := range ups {
			if up.doc.ID != 0 {
				now, err := docs.Get(ctx, q, up.doc.ID)
				if err != nil || now.Current != up.doc.Current {
					return cmp.Or(err, registry.Conflict("%s of %s changed meanwhile", up.name, p.Name))
				}
			}
			if up.gone {
				if _, err := q.DeleteDocument(ctx, db.DeleteDocumentParams{DeletedAt: store.At(s.St.Now()), ID: up.doc.ID}); err != nil {
					return err
				}
				continue
			}
			ref := docs.Ref{Scope: scope, Name: up.name}
			if _, _, _, err := docs.Save(ctx, q, ref, up.kind, up.next, act.Author(), reason); err != nil {
				return registry.Invalid("%s: %v", up.name, err)
			}
			if up.merged != up.next {
				if _, _, _, err := docs.Save(ctx, q, ref, up.kind, up.merged, act.Author(), "the edits carried over to "+reason); err != nil {
					return registry.Invalid("%s: %v", up.name, err)
				}
			}
		}
		return q.SetProjectLink(ctx, db.SetProjectLinkParams{Link: link, LibraryVersion: version, ID: p.ID})
	})
	return out, err
}

// installedText is the text of the newest revision of d that a module's version brought, at install or by the owner's
// update.
func installedText(ctx context.Context, q *db.Queries, d db.Document) (string, bool, error) {
	rs, err := q.ListRevisions(ctx, d.ID)
	if err != nil {
		return "", false, err
	}
	for _, r := range rs {
		if strings.HasPrefix(r.Reason, docs.UpdateReason) && r.Author == registry.Owner || r.N == 1 && (r.Reason == "create project" || strings.HasPrefix(r.Reason, "imported from ")) {
			rev, err := docs.Revision(ctx, q, d, r.N)
			return rev.Text, true, err
		}
	}
	return "", false, nil
}

func orNone(v []byte) []byte {
	if v == nil {
		return []byte("none")
	}
	return v
}

func (s *Service) importCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("project_import", "Import module",
			"Creates a draft project from a module folder, a .zip of one, a link of a .zip, or a starter module deck ships: manifest.json, prompt.md and the other files by their document names; the result names what it needs to work.",
			registry.OwnerSide, s.projectImport).Brings(registry.FromDeck).Stays(),
		registry.Def("project_update", "Update module",
			"Brings the newer version of a module installed by a link, the edits since merged in; grants nothing. Where both changed one place nothing changes and conflicts lists them. An enabled module's update waits for the owner's yes to its diff: waiting names that request; a no keeps the module as it is.",
			registry.OwnerOnly, s.projectUpdate).Brings(registry.FromOutside).Stays(),
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
