package docs

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/epiclabs-io/diff3"

	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

const (
	KindPrompt   = "prompt"
	KindManifest = "manifest"
	KindSkill    = "skill"
	KindScript   = "script"
	KindCustom   = "custom"
	KindDoc      = "doc"
	KindArtifact = "artifact"
	KindMemory   = "memory"
	KindTheme    = "theme"
)

var Kinds = []string{KindPrompt, KindManifest, KindScript, KindSkill, KindCustom, KindArtifact, KindMemory, KindDoc, KindTheme}

// Editable says a document is edited as text on a screen: md, but not the manifest, scripts or custom blocks.
func Editable(kind, name string) bool {
	return !slices.Contains([]string{KindManifest, KindScript, KindCustom}, kind) && strings.HasSuffix(name, ".md")
}

const (
	ManifestName = "manifest.json"
	PromptName   = "prompt.md"
)

// MaxFile is the largest file deck takes into a document from a folder.
const MaxFile = 1 << 20

// MaxFolder is the most text an import takes from one folder.
const MaxFolder = 32 << 20

var docSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Scope is where documents live: a project of a workspace, or the workspace itself when Project is 0.
type Scope struct {
	Workspace int64
	Project   int64
}

func ProjectScope(p db.Project) Scope { return Scope{Workspace: p.WorkspaceID, Project: p.ID} }

// Ref locates a document; OwnerKind binds it to a record.
type Ref struct {
	Scope
	OwnerKind string
	OwnerID   int64
	Name      string
}

// Find is the document a ref names, sql.ErrNoRows when it is deleted.
func Find(ctx context.Context, q *db.Queries, r Ref) (db.Document, error) {
	d, err := q.FindDocument(ctx, r.Find())
	if err == nil && d.DeletedAt.Valid {
		return db.Document{}, sql.ErrNoRows
	}
	return d, err
}

func (r Ref) Find() db.FindDocumentParams {
	f := db.FindDocumentParams{WorkspaceID: r.Workspace, ProjectID: store.ID(r.Project), Name: r.Name}
	if r.OwnerKind == OwnerRecord {
		f.RecordID = store.ID(r.OwnerID)
	}
	return f
}

// OwnerRecord is the kind of row that owns a document of its project.
const OwnerRecord = "record"

// Owner is the kind and id of the record that owns a document; empty for none.
func Owner(d db.Document) (string, int64) {
	if d.RecordID.Valid {
		return OwnerRecord, d.RecordID.Int64
	}
	return "", 0
}

// RefOf locates a document again by its scope, owner and name.
func RefOf(d db.Document) Ref {
	kind, id := Owner(d)
	return Ref{Scope: Scope{Workspace: d.WorkspaceID, Project: d.ProjectID.Int64}, OwnerKind: kind, OwnerID: id, Name: d.Name}
}

func checkDocName(name string) error {
	if name == "" || len(name) > 200 {
		return registry.Invalid("document name must be 1-200 characters")
	}
	for _, seg := range strings.Split(name, "/") {
		if !docSegment.MatchString(seg) {
			return registry.Invalid("document name %q must be a relative path of letters, digits, '.', '_' and '-'", name)
		}
	}
	return nil
}

// Save writes a new revision and makes it current, creating the document on first save; the text the document
// has already is no new revision, and changed is false.
func Save(ctx context.Context, q *db.Queries, ref Ref, kind, text, author, reason string) (d db.Document, n int64, changed bool, err error) {
	if !slices.Contains(Kinds, kind) {
		return db.Document{}, 0, false, registry.Invalid("unknown document kind %q; one of %s", kind, strings.Join(Kinds, ", "))
	}
	if err := checkDocName(ref.Name); err != nil {
		return db.Document{}, 0, false, err
	}
	if want, ok := reservedNames[ref.Name]; ok && ref.OwnerKind == "" && kind != want {
		return db.Document{}, 0, false, registry.Invalid("%q is reserved for the %s document", ref.Name, want)
	}
	if err := checkSkillText(kind, ref.Name, text); err != nil {
		return db.Document{}, 0, false, err
	}
	if err := CheckMemory(kind, ref.Name, text); err != nil {
		return db.Document{}, 0, false, err
	}
	if err := checkSkinDoc(ref, kind, text); err != nil {
		return db.Document{}, 0, false, err
	}
	d, err = q.FindDocument(ctx, ref.Find())
	if err == nil && d.DeletedAt.Valid && author != registry.Owner && !ownMemory(ctx, q, ref, kind, author) {
		return d, 0, false, registry.Conflict("%s was deleted; the owner can bring it back, or save it under another name", ref.Name)
	}
	restored := err == nil && d.DeletedAt.Valid
	if restored {
		if _, err := q.RestoreDocument(ctx, d.ID); err != nil {
			return d, 0, false, err
		}
		d.DeletedAt = sql.NullString{}
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		f := ref.Find()
		d, err = q.CreateDocument(ctx, db.CreateDocumentParams{WorkspaceID: f.WorkspaceID, ProjectID: f.ProjectID,
			RecordID: f.RecordID, Kind: kind, Name: ref.Name})
		if err != nil {
			return d, 0, false, err
		}
	case err != nil:
		return d, 0, false, err
	case d.Kind != kind:
		return d, 0, false, registry.Invalid("document %q is a %s, not a %s", ref.Name, d.Kind, kind)
	}
	if d.Current != 0 && !restored {
		if r, err := q.GetRevision(ctx, db.GetRevisionParams{DocumentID: d.ID, N: d.Current}); err == nil && r.Text == text {
			return d, d.Current, false, nil
		}
	}
	n, err = q.NextRevision(ctx, d.ID)
	if err != nil {
		return d, 0, false, err
	}
	m, err := markOf(ctx, q, d, text)
	if err != nil {
		return d, 0, false, err
	}
	if _, err := q.AddRevision(ctx, db.AddRevisionParams{DocumentID: d.ID, N: n, Text: text, Author: author, Reason: reason,
		Untrusted: m.Text, ReadFrom: m.From}); err != nil {
		return d, 0, false, err
	}
	if err := q.SetDocumentCurrent(ctx, db.SetDocumentCurrentParams{Current: n, ID: d.ID}); err != nil {
		return d, 0, false, err
	}
	d.Current = n
	return d, n, true, nil
}

// Mark is the mark of a revision: where the untrusted text of its writer came from, in words and as data (untrusted.From);
// Keep keeps the mark of the current revision under a writer without one, as an edit of a part does.
type Mark struct {
	Text, From string
	Keep       bool
}

type markKey struct{}

type showKey struct{}

// Showing is ctx whose saves of a module's documents are lines of Done without you with their undo, whoever saves.
func Showing(ctx context.Context) context.Context { return context.WithValue(ctx, showKey{}, true) }

// Shown says the saves of ctx are lines of Done without you.
func Shown(ctx context.Context) bool {
	v, _ := ctx.Value(showKey{}).(bool)
	return v
}

// Marking is ctx whose saves of documents carry m. spec: GATE-018, DGATE-011
func Marking(ctx context.Context, m Mark) context.Context {
	return context.WithValue(ctx, markKey{}, m)
}

// markOf is the mark of a revision of d with text: its writer's, else the current one's for a writer that keeps it, else
// that of an earlier marked revision with the same text, which it brings back.
func markOf(ctx context.Context, q *db.Queries, d db.Document, text string) (Mark, error) {
	m, _ := ctx.Value(markKey{}).(Mark)
	if m.Text != "" {
		return m, nil
	}
	if m.Keep && d.Current != 0 {
		r, err := q.GetRevision(ctx, db.GetRevisionParams{DocumentID: d.ID, N: d.Current})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Mark{}, err
		}
		if r.Untrusted != "" {
			return Mark{Text: r.Untrusted, From: r.ReadFrom}, nil
		}
	}
	r, err := q.MarkOfText(ctx, db.MarkOfTextParams{DocumentID: d.ID, Text: text})
	if errors.Is(err, sql.ErrNoRows) {
		return Mark{}, nil
	}
	return Mark{Text: r.Untrusted, From: r.ReadFrom}, err
}

// ownMemory is the memory of the master in its own project, which it may write again after a delete.
func ownMemory(ctx context.Context, q *db.Queries, ref Ref, kind, author string) bool {
	if kind != KindMemory || author != registry.Master || ref.OwnerKind != "" {
		return false
	}
	p, err := q.GetProject(ctx, ref.Scope.Project)
	return err == nil && p.Builtin == 1
}

// Conflict is a place where edit and next both changed the same lines of base.
type Conflict struct{ Base, Edit, Next []string }

// Merge3 puts the change from base to edit into next, line by line; where both change the same lines next stands,
// and each such place comes back as a conflict.
func Merge3(edit, base, next string) (string, []Conflict) {
	var out []string
	var conflicts []Conflict
	for _, r := range diff3.Diff3Merge(strings.Split(edit, "\n"), strings.Split(base, "\n"), strings.Split(next, "\n"), true) {
		if c := r.Conflict; c != nil {
			if lines, ok := beside(c.A, c.O, c.B); ok {
				out = append(out, lines...)
				continue
			}
			out = append(out, c.B...)
			conflicts = append(conflicts, Conflict{Base: c.O, Edit: c.A, Next: c.B})
			continue
		}
		out = append(out, r.Ok...)
	}
	return strings.Join(out, "\n"), conflicts
}

// change is a run of base lines [from, to) a side replaced with lines.
type change struct {
	from, to int
	lines    []string
}

func (c change) grows() bool { return len(c.lines) > c.to-c.from }

func changes(base, side []string) []change {
	var out []change
	at := 0
	for _, r := range diff3.DiffComm(base, side) {
		if r.Common != nil {
			at += len(r.Common)
			continue
		}
		out = append(out, change{at, at + len(r.File1), r.File2})
		at += len(r.File1)
	}
	return out
}

// beside merges a place diff3 calls a conflict where the changes of the two sides only touch: they share no line of
// base and, where they meet, not both add lines; lines added before a changed line go first.
func beside(a, base, b []string) ([]string, bool) {
	all := append(changes(base, a), changes(base, b)...)
	slices.SortStableFunc(all, func(x, y change) int { return cmp.Or(cmp.Compare(x.from, y.from), cmp.Compare(x.to, y.to)) })
	var out []string
	at := 0
	for i, c := range all {
		if c.from < at || i > 0 && c.from == at && all[i-1].grows() && c.grows() {
			return nil, false
		}
		out = append(append(out, base[at:c.from]...), c.lines...)
		at = c.to
	}
	return append(out, base[at:]...), true
}

// Diff is what changed from old to next by lines: removed lines with -, added with +, a line of context around each
// change and … for the lines between.
func Diff(old, next string) string {
	rs := diff3.DiffComm(strings.Split(old, "\n"), strings.Split(next, "\n"))
	var b strings.Builder
	for i, r := range rs {
		if r.Common == nil {
			b.WriteString(prefixed("- ", r.File1) + prefixed("+ ", r.File2))
			continue
		}
		var keep []string
		if i > 0 {
			keep = append(keep, r.Common[0])
		}
		if i < len(rs)-1 && (i == 0 || len(r.Common) > 1) {
			if len(keep)+1 < len(r.Common) {
				keep = append(keep, "…")
			}
			keep = append(keep, r.Common[len(r.Common)-1])
		}
		b.WriteString(prefixed("  ", keep))
	}
	return b.String()
}

// CurrentText returns the current text of a document of the given kind ("" for any); empty when missing.
func CurrentText(ctx context.Context, q *db.Queries, s Scope, kind, name string) (string, error) {
	row, err := q.CurrentText(ctx, db.CurrentTextParams{WorkspaceID: s.Workspace, ProjectID: store.ID(s.Project), Name: name, Kind: kind})
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return row.Text, err
}

// reservedNames bind document names the core reads to their kind.
var reservedNames = map[string]string{ManifestName: KindManifest, PromptName: KindPrompt}

// Get is a document by id; a deleted one is missing.
func Get(ctx context.Context, q *db.Queries, id int64) (db.Document, error) {
	d, err := q.GetDocument(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && d.DeletedAt.Valid {
		return d, registry.NotFound("no document %d", id)
	}
	return d, err
}

func Revision(ctx context.Context, q *db.Queries, d db.Document, n int64) (db.DocumentRevision, error) {
	if n == 0 {
		n = d.Current
	}
	r, err := q.GetRevision(ctx, db.GetRevisionParams{DocumentID: d.ID, N: n})
	if errors.Is(err, sql.ErrNoRows) {
		return r, registry.NotFound("document %d has no revision %d", d.ID, n)
	}
	return r, err
}

// UpdateReason starts the reason of a revision holding the text of a module's version an update brought: the base of
// the next update.
const UpdateReason = "the module's version at its link"

// OwnReason refuses a caller's reason that only an update of a module writes.
func OwnReason(reason string) error {
	if strings.HasPrefix(strings.TrimSpace(reason), UpdateReason) {
		return registry.Invalid("a reason starting %q is deck's own, written by an update of a module", UpdateReason)
	}
	return nil
}

func RevertReason(n int64, reason string) string {
	if reason == "" {
		return fmt.Sprintf("revert to revision %d", n)
	}
	return fmt.Sprintf("revert to revision %d: %s", n, reason)
}

// Description is the first line of a project prompt, without a markdown heading mark.
func Description(prompt string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(prompt), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "# "))
}

// Since refuses a whole text of d from revision base, the one its writer read, when others saved after it: it names
// their revisions, who saved them and why.
func Since(ctx context.Context, q *db.Queries, d db.Document, base int64) error {
	if base == 0 || d.Current <= base {
		return nil
	}
	revs, err := q.ListRevisions(ctx, d.ID)
	if err != nil {
		return err
	}
	var after []string
	for _, r := range slices.Backward(revs) {
		if r.N > base {
			after = append(after, fmt.Sprintf("revision %d by %s at %s (%s)", r.N, r.Author, r.CreatedAt, untrusted.Line(cmp.Or(r.Reason, "no reason given"), 200)))
		}
	}
	return registry.Conflict("%s changed since you read revision %d: %s. Read it again and make your change on top of it, with old "+
		"and new parts or the whole text with if_revision=%d", d.Name, base, strings.Join(after, "; "), d.Current)
}
