package documents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

type documentProposeIn struct {
	Name    string `desc:"A skill file as document_get names it, such as skills/memory/SKILL.md, or a memory fact memory/<fact>.md that is not a lesson"`
	Project string `type:"project" opt:"" desc:"The project of the document, master for the skills of the master; without it a skill of the workspace or a fact of the owner's memory"`
	Text    string `type:"text" opt:"" desc:"The whole new text; left out with delete"`
	Delete  bool   `opt:"" desc:"Propose deleting the memory fact instead of a new text"`
	Reason  string `desc:"Why: the lessons it comes from by their names, or the quote of the episode with its source (process:<id>, topic:<id>)"`
	Kind    string `opt:"" desc:"The kind of a new document; only deck proposes one, of a request to create it that expired or went stale"`
	// IfRevision is the revision the proposal was written from; a document changed since is not overwritten.
	IfRevision int64 `json:"if_revision" desc:"The revision of the document the proposal was written from, as document_get gives it"`
}

// proposalDiff is the most of a diff an ask shows the owner; a longer change is refused, not cut.
const proposalDiff = 2000

// proposeCommands are document_propose, whose call by the master waits for the owner's yes with the diff it makes.
func (s *Service) proposeCommands() []*registry.Command {
	c := registry.Def("document_propose", "Propose a document change",
		"Proposes a new text of a skill file or of a memory fact of the owner or a module, or deleting a fact, with why; the owner makes the change with one button, and without the owner's yes the document stays as it is.",
		registry.OwnerSide, s.documentPropose).Brings(registry.FromDeck)
	// The subject is the revision the proposal changes, so a yes does not apply it over a newer text.
	c.Gate.Subject = func(ctx context.Context, at registry.At, input json.RawMessage) registry.Subject {
		in, _, cur, err := s.proposed(ctx, s.St.Q, registry.MasterIn(at.Workspace), input)
		if in.Delete && errors.Is(err, errGone) {
			return registry.Subject{InForce: true}
		}
		if err != nil {
			return registry.Subject{}
		}
		where := in.Name
		if in.Project != "" {
			where += " of " + in.Project
		}
		out := registry.Subject{Print: fmt.Sprintf("document %d revision %d", cur.DocumentID, cur.N), Document: cur.DocumentID, Revision: cur.N, InForce: !in.Delete && cur.Text == in.Text,
			Where: where + ": " + in.Reason + "\n" + docs.Diff(cur.Text, in.Text)}
		if cur.DocumentID == 0 {
			// A new document: once one of its name is there, the proposal is held again over it.
			out.Print = "new"
		}
		if gateway.Proposed(ctx) {
			// deck's own proposal is held again with its diff on a newer revision; its whole diff is under the details.
			// spec: GATE-015
			out.Where = where + ": " + in.Reason
			out.Diff = strings.Split(strings.TrimRight(docs.Diff(cur.Text, in.Text), "\n"), "\n")
		}
		if in.Delete {
			out.Where, out.Changes = where+": "+in.Reason, []string{fmt.Sprintf("Delete %s", in.Name)}
			return out
		}
		added, removed := 0, 0
		for _, l := range strings.Split(docs.Diff(cur.Text, in.Text), "\n") {
			switch {
			case strings.HasPrefix(l, "+ "):
				added++
			case strings.HasPrefix(l, "- "):
				removed++
			}
		}
		out.Changes = []string{}
		if added+removed > 0 {
			out.Changes = []string{fmt.Sprintf("Rewrite %s: %d lines added, %d removed", in.Name, added, removed)}
		}
		return out
	}
	// The owner says yes to the diff the request shows; a press or an answer for the work does not stand for it.
	asked := gateway.Itself(c.Name, true)
	c.Gate.Needs = func(ctx context.Context, act registry.Actor, sub registry.Subject, input json.RawMessage) ([]registry.Need, error) {
		if done, err := s.proposal(ctx, act, input); err != nil || done {
			return nil, err
		}
		return asked(ctx, act, sub, input)
	}
	return []*registry.Command{c}
}

// errGone is a proposed document that is not there.
var errGone = registry.NotFound("no such document to change; a proposal changes a skill file or a memory fact that is there")

// proposed is the document a proposal changes, as it is now.
func (s *Service) proposed(ctx context.Context, q *db.Queries, act registry.Actor, input json.RawMessage) (documentProposeIn, db.Document, db.DocumentRevision, error) {
	var in documentProposeIn
	if err := json.Unmarshal(input, &in); err != nil {
		return in, db.Document{}, db.DocumentRevision{}, registry.Invalid("%v", err)
	}
	_, d, cur, err := s.proposable(ctx, q, act, in)
	return in, d, cur, err
}

// modules are the kinds of documents of a module deck alone proposes, of a request to save one that expired or went
// stale. spec: GATE-015
var modules = []string{docs.KindPrompt, docs.KindScript, docs.KindCustom, docs.KindManifest}

// proposable is a skill file, or a memory fact not a lesson (the owner's in master without a project), with its current
// revision; in deck's own proposal also a module's prompt, script, custom block or manifest.
func (s *Service) proposable(ctx context.Context, q *db.Queries, act registry.Actor, in documentProposeIn) (docs.Ref, db.Document, db.DocumentRevision, error) {
	kind := docs.KindSkill
	module := false
	switch {
	case docs.SkillOf(in.Name) != "":
		if in.Delete {
			return docs.Ref{}, db.Document{}, db.DocumentRevision{}, registry.Invalid("a skill file is changed, not deleted, by a proposal")
		}
	case strings.HasPrefix(in.Name, docs.MemoryDir) && in.Name != docs.MemoryIndex:
		kind = docs.KindMemory
	case gateway.Proposed(ctx) && !in.Delete:
		module = true
	default:
		return docs.Ref{}, db.Document{}, db.DocumentRevision{}, registry.Invalid("%q is neither a skill file skills/<skill>/<file> nor a memory fact memory/<fact>.md; "+
			"a module's prompt, script or manifest is proposed only by deck, of a request to save it that expired or went stale", in.Name)
	}
	sc, err := access.DocScope(ctx, q, act, in.Project)
	if err == nil && sc.Project == 0 && kind == docs.KindMemory {
		var p db.Project
		p, err = access.Master(ctx, q, act.Workspace)
		sc = docs.ProjectScope(p)
	}
	if err != nil {
		return docs.Ref{}, db.Document{}, db.DocumentRevision{}, err
	}
	ref := docs.Ref{Scope: sc, Name: in.Name}
	d, err := docs.Find(ctx, q, ref)
	if errors.Is(err, sql.ErrNoRows) && created(ctx, in, module, kind) {
		return ref, db.Document{Kind: in.Kind}, db.DocumentRevision{}, nil
	}
	if errors.Is(err, sql.ErrNoRows) || err == nil && (module && !slices.Contains(modules, d.Kind) || !module && d.Kind != kind) {
		return ref, d, db.DocumentRevision{}, errGone
	}
	if err != nil {
		return ref, d, db.DocumentRevision{}, err
	}
	cur, err := docs.Revision(ctx, q, d, 0)
	if err != nil {
		return ref, d, cur, err
	}
	if kind == docs.KindMemory {
		for _, text := range []string{cur.Text, in.Text} {
			if f, err := docs.ParseFact(text); err == nil && f.Type == docs.Lesson {
				return ref, d, cur, registry.Invalid("%s is a lesson: lessons are saved with document_save, without the owner", in.Name)
			}
		}
	}
	return ref, d, cur, nil
}

// created says deck's own proposal creates a document of its kind, of a request to create it that expired or went
// stale; a manifest is never new. spec: GATE-015
func created(ctx context.Context, in documentProposeIn, module bool, kind string) bool {
	if !gateway.Proposed(ctx) || in.Delete || in.IfRevision != 0 || in.Kind == docs.KindManifest {
		return false
	}
	return module && slices.Contains(modules, in.Kind) || !module && in.Kind == kind
}

// proposal refuses a proposal that could not be made before it waits for the owner; one in force already runs. deck's
// own goes over the revision whose diff it showed and has no limit of its diff. spec: GATE-015
func (s *Service) proposal(ctx context.Context, act registry.Actor, input json.RawMessage) (bool, error) {
	own := gateway.Proposed(ctx)
	in, d, cur, err := s.proposed(ctx, s.St.Q, act, input)
	if err != nil {
		return false, err
	}
	if err := proposalShape(in); err != nil {
		return false, err
	}
	if !in.Delete && cur.Text == in.Text {
		return true, nil
	}
	if cur.N != in.IfRevision {
		return false, registry.Conflict("%s is at revision %d now, not %d: read it again and propose from it", in.Name, cur.N, in.IfRevision)
	}
	switch {
	case in.Delete, slices.Contains(modules, d.Kind):
	case docs.SkillOf(in.Name) != "":
		err = docs.CheckText(docs.KindSkill, in.Name, in.Text)
	default:
		err = docs.CheckMemory(docs.KindMemory, in.Name, in.Text)
	}
	if err != nil {
		return false, err
	}
	if n := len(docs.Diff(cur.Text, in.Text)); !own && n > proposalDiff {
		return false, registry.Invalid("the change is a diff of %d bytes, more than the %d an ask shows the owner: propose a smaller change", n, proposalDiff)
	}
	return false, nil
}

// proposalShape is a reason, and a text or a delete, not both.
func proposalShape(in documentProposeIn) error {
	switch {
	case strings.TrimSpace(in.Reason) == "":
		return registry.Invalid("say why it changes: the lessons it comes from, or the quote of the episode with its source")
	case in.Delete && in.Text != "":
		return registry.Invalid("give the new text or delete, not both")
	case !in.Delete && in.Text == "":
		return registry.Invalid("give the whole new text, or delete for a memory fact")
	}
	return nil
}

func (s *Service) documentPropose(ctx context.Context, act registry.Actor, in documentProposeIn) (any, error) {
	if err := proposalShape(in); err != nil {
		return nil, err
	}
	var n int64
	var changed bool
	var manifestOf int64
	reason := in.Reason
	if act.Kind != registry.Owner {
		reason = fmt.Sprintf("proposed by %s: %s", act.Author(), in.Reason)
	}
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		ref, d, cur, err := s.proposable(ctx, q, act, in)
		if err != nil {
			return err
		}
		if !in.Delete && cur.Text == in.Text {
			n = cur.N
			return nil
		}
		if cur.N != in.IfRevision {
			return registry.Conflict("%s is at revision %d now, not %d: read it again and propose from it", in.Name, cur.N, in.IfRevision)
		}
		if in.Delete {
			changed = true
			_, err := q.DeleteDocument(ctx, db.DeleteDocumentParams{DeletedAt: store.At(s.St.Now()), ID: d.ID})
			return err
		}
		if d.Kind == docs.KindManifest {
			// A manifest saves through its checks, after this Tx.
			manifestOf = d.ProjectID.Int64
			return nil
		}
		// It applies only by the owner's yes, so it is the owner's edit; the reason says who proposed it.
		var saved db.Document
		if saved, n, changed, err = docs.Save(ctx, q, ref, d.Kind, in.Text, registry.Owner, reason); err != nil || !changed {
			return err
		}
		return s.docChanged(ctx, q, act, saved, n, reason)
	})
	if err != nil {
		return nil, err
	}
	if manifestOf != 0 {
		p, err := s.St.Q.GetProject(ctx, manifestOf)
		if err != nil {
			return nil, err
		}
		saved, err := s.SaveManifest(ctx, act, p, []byte(in.Text), reason, 0, 0)
		if err != nil {
			return nil, err
		}
		return map[string]any{"name": in.Name, "project": p.Name, "saved": saved}, nil
	}
	if in.Delete {
		return map[string]any{"name": in.Name, "deleted": true}, nil
	}
	return map[string]any{"name": in.Name, "revision": n, "changed": changed}, nil
}
