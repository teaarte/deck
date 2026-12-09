package project

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/upgrade"
	"deck2/internal/words"
	"deck2/master"
)

type manifestGetIn struct {
	Project string `type:"project" opt:"" desc:"Project name; defaults to the caller's own project"`
}

// manifestView is the current manifest of a project with its document and revision.
type manifestView struct {
	Project  string `json:"project"`
	Document int64  `json:"document"`
	Revision int64  `json:"revision"`
	Manifest string `json:"manifest"`
	// Warnings are problems the manifest is read with; its next save fails on them.
	Warnings []string `json:"warnings,omitempty"`
}

func (s *Service) manifestGet(ctx context.Context, act registry.Actor, in manifestGetIn) (manifestView, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return manifestView{}, err
	}
	ref := docs.Ref{Scope: docs.ProjectScope(p), Name: docs.ManifestName}
	d, err := docs.Find(ctx, s.St.Q, ref)
	if err != nil {
		return manifestView{}, err
	}
	r, err := docs.Revision(ctx, s.St.Q, d, 0)
	if err != nil {
		return manifestView{}, err
	}
	if act.Live && act.ProcessID != 0 {
		s.Runner.Saw(ctx, act.ProcessID, d.ID, d.Current)
	}
	v := manifestView{Project: p.Name, Document: d.ID, Revision: d.Current, Manifest: r.Text}
	v.Warnings = append(v.Warnings, s.problems(ctx, p)...)
	if m, err := docs.ManifestAt(ctx, s.St.Q, p.ID, d.Current); err == nil {
		v.Warnings = slices.Concat(v.Warnings, s.unassigned(ctx, p, m), s.heavy(ctx, p, m))
	}
	return v, nil
}

type manifestSaveIn struct {
	Project    string   `type:"project" desc:"Project name"`
	Manifest   string   `type:"json" opt:"" desc:"The whole manifest JSON; leave it out to change parts of the current one with old and new"`
	Old        []string `type:"text[]" opt:"" desc:"Parts of the current manifest as manifest_get gives it to replace, each occurring in it exactly once, as it is or with runs of spaces and line breaks taken as one"`
	New        []string `type:"text[]" opt:"" desc:"The text that replaces each old part, in the same order"`
	Reason     string   `opt:"" desc:"Why it changed"`
	IfRevision int64    `json:"if_revision" opt:"" desc:"Only while the current revision is still this one"`
	Undo       int64    `opt:"" desc:"A revision whose change from the one before it is taken back from the current manifest, later changes kept; alone, without manifest or parts"`
}

func (s *Service) manifestSave(ctx context.Context, act registry.Actor, in manifestSaveIn) (any, error) {
	if err := docs.OwnReason(in.Reason); err != nil {
		return nil, err
	}
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	whole := len(in.Old) == 0 && in.IfRevision == 0 && in.Undo == 0
	if err := s.edited(ctx, p, &in); err != nil {
		return nil, err
	}
	d, err := docs.Find(ctx, s.St.Q, docs.Ref{Scope: docs.ProjectScope(p), Name: docs.ManifestName})
	if err != nil {
		return nil, err
	}
	if whole && act.Live && act.ProcessID != 0 {
		// A whole manifest of a turn goes only over the revision the turn read.
		base, err := s.Runner.Seen(ctx, s.St.Q, act.ProcessID, d.ID)
		if err != nil {
			return nil, err
		}
		if err := docs.Since(ctx, s.St.Q, d, base); err != nil {
			return nil, err
		}
		in.IfRevision = base
	}
	saved, err := s.SaveManifest(ctx, act, p, []byte(in.Manifest), in.Reason, 0, in.IfRevision)
	if err == nil && act.Live && act.ProcessID != 0 && saved.Revision != 0 {
		s.Runner.Saw(ctx, act.ProcessID, d.ID, saved.Revision)
	}
	return saved, err
}

// manifestSubject is what a save of a manifest changes of what deck runs: the module's instructions while it is enabled.
func (s *Service) manifestSubject(ctx context.Context, at registry.At, input json.RawMessage) registry.Subject {
	var in manifestSaveIn
	if json.Unmarshal(input, &in) != nil {
		return registry.Subject{}
	}
	p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: at.Workspace, Name: in.Project})
	if err != nil || s.edited(ctx, p, &in) != nil {
		return registry.Subject{}
	}
	sub := docs.Rewrites(ctx, s.St.Q, docs.ProjectScope(p), docs.KindManifest, docs.ManifestName, in.Manifest, false)
	cur, _, err := docs.Rights(ctx, s.St.Q, p.ID)
	next, perr := manifest.Parse([]byte(in.Manifest), s.Deck)
	sub.Widens = err != nil || perr != nil || cur.Widens(next)
	return sub
}

// manifestKeeps is the manifest an expired or stale save keeps. spec: GATE-015
func (s *Service) manifestKeeps(ctx context.Context, _ registry.At, sub registry.Subject, input json.RawMessage) (registry.Keep, bool) {
	var in manifestSaveIn
	if json.Unmarshal(input, &in) != nil {
		return registry.Keep{}, false
	}
	return docs.Kept(ctx, s.St.Q, sub.Document, sub.Revision, in.Manifest, in.Old, in.New)
}

// manifestParts says a save edits parts of the current manifest.
func manifestParts(input json.RawMessage) bool {
	var in manifestSaveIn
	return json.Unmarshal(input, &in) == nil && len(in.Old) > 0
}

// edited puts the whole manifest a save gives in in.Manifest: as it came, the current one with its old parts replaced
// by the new or with the change of a revision taken back, pinned to the revision it was read at.
func (s *Service) edited(ctx context.Context, p db.Project, in *manifestSaveIn) error {
	if in.Undo != 0 {
		if in.Manifest != "" || len(in.Old) > 0 || len(in.New) > 0 {
			return registry.Invalid("give the revision to undo alone, without a manifest or parts")
		}
		return s.undone(ctx, p, in)
	}
	if len(in.Old) > 0 || len(in.New) > 0 {
		if in.Manifest != "" {
			return registry.Invalid("give the whole manifest or old and new parts, not both")
		}
		d, err := docs.Find(ctx, s.St.Q, docs.Ref{Scope: docs.ProjectScope(p), Name: docs.ManifestName})
		if err != nil {
			return err
		}
		if in.IfRevision != 0 && d.Current != in.IfRevision {
			return registry.Conflict("the manifest of %s is at revision %d now, not %d", p.Name, d.Current, in.IfRevision)
		}
		r, err := docs.Revision(ctx, s.St.Q, d, 0)
		if err != nil {
			return err
		}
		if in.Manifest, err = docs.Edit(r.Text, in.Old, in.New, true); err != nil {
			return err
		}
		in.IfRevision = d.Current
	}
	if strings.TrimSpace(in.Manifest) == "" {
		return registry.Invalid("give the whole manifest JSON, or old and new parts of the current one")
	}
	return nil
}

// undone puts in in.Manifest the current manifest with the change of revision in.Undo from the one before it taken
// back by the structural merge of an update, so later changes stay; a part changed since is a conflict. spec: GATE-008
func (s *Service) undone(ctx context.Context, p db.Project, in *manifestSaveIn) error {
	d, err := docs.Find(ctx, s.St.Q, docs.Ref{Scope: docs.ProjectScope(p), Name: docs.ManifestName})
	if err != nil {
		return err
	}
	if in.IfRevision != 0 && d.Current != in.IfRevision {
		return registry.Conflict("the manifest of %s is at revision %d now, not %d", p.Name, d.Current, in.IfRevision)
	}
	var texts [3]string
	for i, n := range []int64{in.Undo - 1, in.Undo, d.Current} {
		r, err := docs.Revision(ctx, s.St.Q, d, n)
		if err != nil {
			return err
		}
		texts[i] = upgrade.Manifest(r.Text)
	}
	m, cs, err := manifest.Merge3([]byte(texts[0]), []byte(texts[1]), []byte(texts[2]))
	if err != nil {
		return registry.Invalid("the manifest does not merge: %v", err)
	}
	if len(cs) > 0 {
		paths := make([]string, len(cs))
		for i, c := range cs {
			paths[i] = c.Path
		}
		return registry.Conflict("the manifest of %s changed after this where it would go back (%s); return to an earlier version from its history",
			p.Name, strings.Join(paths, ", "))
	}
	in.Manifest, in.IfRevision = manifest.Canonical(string(m)), d.Current
	return nil
}

// Commands are the commands of manifests.
func (s *Service) manifestCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("manifest_get", "Get manifest",
			"Returns the current manifest of a project as text; with fields such as manifest.writes, manifest.commands.<name> or manifest.screens.<name>, only that part of it, as text in the same form.",
			registry.Everyone, s.manifestGet).On(events.Projects),
		registry.Def("manifest_save", "Save manifest",
			"Validates a manifest and stores it as a new revision: the whole manifest, or old parts of the current one replaced with new ones.",
			registry.OwnerSide, s.manifestSave).Brings(registry.FromDeck).Stays().About(s.manifestSubject).Keeping(s.manifestKeeps).
			Revising(manifestParts),
	}
}

type parsed struct {
	m    *manifest.Manifest
	text []byte
}

// parseManifest validates a manifest and returns the text to store, upgraded to the current format in the one stored
// form (manifest.Canonical); only the built-in project answers events of deck other than an ask.
func (s *Service) parseManifest(raw []byte, builtin bool) (parsed, error) {
	m, err := manifest.Parse(raw, s.Deck)
	if err != nil {
		return parsed{}, registry.Invalid("%v", err)
	}
	if w := m.Warnings(); len(w) > 0 {
		return parsed{}, registry.Invalid("%s", strings.Join(w, "\n"))
	}
	for _, t := range m.Triggers {
		if t.On != "" && t.On != manifest.OnAsk && !builtin {
			return parsed{}, registry.Invalid("a trigger on %s belongs to the built-in project %s", t.On, master.Name)
		}
		if _, needs := m.CommandNeed(t.Command); t.On == manifest.OnAsk && needs {
			return parsed{}, registry.Invalid("a trigger on ask starts a command without the owner, so not %s, which needs the right send", t.Command)
		}
	}
	return parsed{m: m, text: []byte(manifest.Canonical(string(m.Text())))}, nil
}

// Saved is a stored manifest revision.
type Saved struct {
	Revision int64 `json:"revision,omitempty"`
	// Ungranted are the rights it declares that the owner has not answered always yet, in deck's words.
	Ungranted []string `json:"ungranted,omitempty"`
	// Screens name the blocks of the project's screens that fail on the data there is now.
	Screens []string `json:"screens,omitempty"`
	// Unused are the keys of its i18n that are no text of the manifest; Untranslated the texts a language of it lacks.
	Unused       []string `json:"unused_i18n,omitempty"`
	Untranslated []string `json:"untranslated,omitempty"`
	// Warnings are what keeps the saved manifest from working, such as a model command no model takes.
	Warnings []string `json:"warnings,omitempty"`
}

// SaveManifest checks a manifest and saves it with its triggers and migrated records in one transaction; what it
// declares grants nothing; nonzero ifRevision must still be current.
func (s *Service) SaveManifest(ctx context.Context, act registry.Actor, p db.Project, raw []byte, reason string, revertTo, ifRevision int64) (Saved, error) {
	return s.saveManifest(ctx, act, p, raw, reason, revertTo, ifRevision, nil)
}

// saveManifest is SaveManifest with more written in its transaction just before the manifest.
func (s *Service) saveManifest(ctx context.Context, act registry.Actor, p db.Project, raw []byte, reason string, revertTo, ifRevision int64,
	more func(ctx context.Context, q *db.Queries) error) (Saved, error) {
	if err := cmp.Or(access.MayChange(ctx, s.St.Q, act, p), access.Unpaused(act, p)); err != nil {
		return Saved{}, err
	}
	pm, err := s.parseManifest(raw, p.Builtin == 1)
	if err != nil {
		return Saved{}, err
	}
	plan, err := s.migrate(ctx, p, pm.m, revertTo, false)
	if err != nil {
		return Saved{}, err
	}
	// The records are checked against the new schemas outside the writer; the writer checks again only when they
	// changed meanwhile.
	seen, err := s.St.Q.RecordsMark(ctx, p.ID)
	if err != nil {
		return Saved{}, err
	}
	if err := checkRecords(ctx, s.St.Q, p, pm.m, plan); err != nil {
		return Saved{}, err
	}
	var saved Saved
	changed := false
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := checkData(ctx, q, p, pm.m); err != nil {
			return err
		}
		if err := s.checkToolFit(ctx, q, p.WorkspaceID, p.ID, pm.m); err != nil {
			return err
		}
		if now, err := q.RecordsMark(ctx, p.ID); err != nil || now != seen {
			if err == nil {
				err = checkRecords(ctx, q, p, pm.m, plan)
			}
			if err != nil {
				return err
			}
		}
		ref := docs.Ref{Scope: docs.ProjectScope(p), Name: docs.ManifestName}
		cur, err := docs.Find(ctx, q, ref)
		if err != nil {
			return err
		}
		if ifRevision != 0 && cur.Current != ifRevision {
			return registry.Conflict("the manifest of %s is at revision %d now, not %d", p.Name, cur.Current, ifRevision)
		}
		if more != nil {
			if err := more(ctx, q); err != nil {
				return err
			}
		}
		var n int64
		if _, n, changed, err = docs.Save(ctx, q, ref, docs.KindManifest, string(pm.text), act.Author(), reason); err != nil {
			return err
		}
		if saved.Revision = n; !changed {
			return nil
		}
		if err := q.DeleteScreenHealth(ctx, db.DeleteScreenHealthParams{ProjectID: store.ID(p.ID), Subjects: health.OfScreen + ":*"}); err != nil {
			return err
		}
		for name, mg := range plan {
			if err := applyMigration(ctx, q, store.Time(s.St.Now()), p.ID, pm.m.Collection(name), mg, cur.Current, n); err != nil {
				return err
			}
		}
		if err = s.Noted(ctx, q, act, p.ID, cur, n, fmt.Sprintf("%s changed the manifest of %s", act.Author(), p.Name), fmt.Sprintf("changed the manifest of %s", p.Name), reason); err != nil {
			return err
		}
		return s.Scheduler.Sync(ctx, q, p.ID, pm.m)
	})
	if err != nil {
		return saved, err
	}
	if changed {
		s.Emit(events.Event{Workspace: p.WorkspaceID, Topic: events.Projects, Project: p.Name})
		s.PrepareLater(p.ID)
	}
	saved.Screens = s.CheckScreens(ctx, act, p, pm.m)
	saved.Unused, saved.Untranslated = s.words(ctx, p, pm.m)
	saved.Warnings = slices.Concat(s.unassigned(ctx, p, pm.m), s.unpaged(ctx, p, pm.m), s.untold(ctx, p, pm.m))
	saved.Ungranted = s.Ungranted(ctx, p, pm.m)
	return saved, nil
}

// Reconcile brings stored triggers in line with the current manifests; run it on start.
func (s *Service) Reconcile(ctx context.Context) error {
	ps, err := s.St.Q.ListProjects(ctx)
	if err != nil {
		return err
	}
	for _, p := range ps {
		err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			m, err := docs.Manifest(ctx, q, p)
			if err != nil {
				return err
			}
			return s.Scheduler.Sync(ctx, q, p.ID, m)
		})
		if err != nil {
			slog.Error("reconcile triggers", "project", p.Name, "err", err)
		}
		s.PrepareLater(p.ID)
	}
	return nil
}

// Save is SaveManifest for a service that takes any result.
func (s *Service) Save(ctx context.Context, act registry.Actor, p db.Project, raw []byte, reason string, revertTo, ifRevision int64) (any, error) {
	return s.SaveManifest(ctx, act, p, raw, reason, revertTo, ifRevision)
}

// words are the keys of the i18n of a manifest of p that nothing uses and the texts it does not translate; data
// wants no translation.
func (s *Service) words(ctx context.Context, p db.Project, m *manifest.Manifest) (unused, untranslated []string) {
	var also, values []string
	if p.ID != 0 {
		prompt, _ := docs.CurrentText(ctx, s.St.Q, docs.ProjectScope(p), docs.KindPrompt, docs.PromptName)
		also, values = []string{docs.Description(prompt)}, s.filterValues(ctx, p.ID, m)
	}
	unused = m.UnusedWords(also, values)
	untranslated = m.Untranslated(func(lang, text string) bool { return words.In(lang)[text] != "" }, also...)
	return unused, untranslated
}

// filterValues are the values the records of a project hold in the fields its screens filter by, which a filter
// shows in the words of the manifest where it has them.
func (s *Service) filterValues(ctx context.Context, project int64, m *manifest.Manifest) []string {
	var out []string
	for col, fields := range m.Filtered() {
		for _, f := range fields {
			vs, err := s.St.Q.FieldValues(ctx, db.FieldValuesParams{Path: `$."` + f + `"`, ProjectID: project, Collection: col, Lim: 100})
			if err == nil {
				out = append(out, vs...)
			}
		}
	}
	return out
}
