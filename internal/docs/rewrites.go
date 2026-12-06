package docs

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// instructions are the kinds of documents that say what deck runs: a prompt, a skill, a script, a custom block, a
// manifest.
var instructions = []string{KindPrompt, KindSkill, KindScript, KindCustom, KindManifest}

// changeLines is the most of a change of an instruction a request shows the owner, a line each, changeBytes the most
// of its text and lineBytes of a line; a change cut short is no change the owner saw whole.
const changeLines, changeBytes, lineBytes = 60, 6000, 300

// Rewrites is what writing next to the document name of sc (of kind when new), or deleting it, changes of what deck
// runs: whether it instructs an enabled module or the workspace, the print of its revision and the lines of the change.
func Rewrites(ctx context.Context, q *db.Queries, sc Scope, kind, name, next string, gone bool) registry.Subject {
	sub := registry.Subject{Print: "new", Where: name}
	d, err := Find(ctx, q, Ref{Scope: sc, Name: name})
	cur := ""
	if err == nil {
		kind, sub.Print = d.Kind, fmt.Sprintf("document %d revision %d", d.ID, d.Current)
		sub.Document, sub.Revision = d.ID, d.Current
		if r, err := Revision(ctx, q, d, 0); err == nil {
			cur = r.Text
		}
	}
	if !slices.Contains(instructions, kind) {
		return sub
	}
	if sc.Project != 0 {
		p, err := q.GetProject(ctx, sc.Project)
		if err != nil || p.Status == store.ProjectDraft {
			return sub
		}
		sub.Where = name + " of " + p.Name
	}
	sub.Instructs = true
	if kind != KindCustom {
		sub.Module = sc.Project
	}
	if gone {
		sub.Changes = []string{"Delete " + sub.Where}
		return sub
	}
	lines := strings.Split(strings.TrimRight(Diff(cur, next), "\n"), "\n")
	size := 0
	for i, l := range lines {
		if len(l) > lineBytes {
			lines[i], sub.Cut = untrusted.Cut(l, lineBytes), true
		}
		if size += len(lines[i]); i == changeLines || size > changeBytes {
			lines, sub.Cut = append(lines[:i:i], fmt.Sprintf("… %d lines more", len(lines)-i)), true
			break
		}
	}
	sub.Changes, sub.Diff = []string{fmt.Sprintf("Change %s", sub.Where)}, lines
	return sub
}

// Kept is what a save of text whole, or of old parts replaced by new, would have written over revision of document;
// false when the revision is gone or a part does not fit. spec: GATE-015
func Kept(ctx context.Context, q *db.Queries, document, revision int64, text string, old, new []string) (registry.Keep, bool) {
	if document == 0 {
		return registry.Keep{}, false
	}
	if len(old) == 0 {
		return registry.Keep{Text: text, Revision: revision}, true
	}
	d, err := q.GetDocument(ctx, document)
	if err != nil {
		return registry.Keep{}, false
	}
	base, err := q.GetRevision(ctx, db.GetRevisionParams{DocumentID: d.ID, N: revision})
	if err != nil {
		return registry.Keep{}, false
	}
	if text, err = Edit(base.Text, old, new, Loose(d.Kind, d.Name)); err != nil {
		return registry.Keep{}, false
	}
	return registry.Keep{Text: text, Revision: revision, Edits: true}, true
}
