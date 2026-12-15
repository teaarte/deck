package gateway

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// What became of the subject of a frozen call since it was asked for.
const (
	AsAsked = iota
	// InForce is a call whose change is so already.
	InForce
	// Changed is a call whose subject changed: a yes to it would act on what the owner did not see.
	Changed
	// Refused is a request of a module whose rights the owner answered since, saying no to one.
	Refused
)

// ErrStale tells the owner a call they answer is out of date; deck closed it and the caller heard so.
var ErrStale = registry.Conflict("this request is out of date: what it would change changed since it was asked for, so deck closed it and told the caller")

// ErrProposed tells the owner a request to save a document they answer is out of date; deck closed it, the caller heard
// so, and its text waits for the owner as deck's proposal of the document.
var ErrProposed = registry.Conflict("this request is out of date: the document changed since it was asked for, so deck closed it and told the caller; its text waits for your yes as deck's proposal of the document, with what diverged")

// Freshness says what became of what a frozen call acts on since it was asked for; probe also checks what a call out
// alone tells, as when the owner answers.
func (g *Gateway) Freshness(ctx context.Context, a db.Ask, probe bool) int {
	f, err := ask.Decode[Frozen](a.Payload)
	if err != nil {
		return AsAsked
	}
	if f.As == AsStart && f.Who.Process == 0 {
		return g.answered(ctx, f)
	}
	if f.Need != nil && f.As != AsTurn && g.refused(ctx, f) {
		return Refused
	}
	c, err := g.reg.Lookup(ctx, f.Who.Workspace, f.Call.Command)
	if err != nil {
		return AsAsked
	}
	if ownProposal(f) {
		// deck's own proposal is done once its text is the document's, and held again when the document moved since.
		s := c.Gate.Subject(Proposing(ctx), registry.At{Workspace: f.Who.Workspace, Look: probe}, f.Call.Input)
		switch {
		case s.InForce:
			return InForce
		case s.Print != "" && s.Print != f.Tool:
			return Changed
		}
		return AsAsked
	}
	if c.Gate.Subject == nil || f.As == AsTurn || f.As == AsStart {
		return AsAsked
	}
	s := c.Gate.Subject(ctx, registry.At{Workspace: f.Who.Workspace, Project: f.Who.Project, Look: probe}, f.Call.Input)
	switch {
	case s.InForce:
		return InForce
	case !s.Unseen && f.Tool != s.Print:
		return Changed
	}
	return AsAsked
}

// answered is what became of a start request of a module by its rights now: InForce when each is held, Refused when
// each is answered and one is a no, else AsAsked.
func (g *Gateway) answered(ctx context.Context, f Frozen) int {
	m, granted, err := docs.Rights(ctx, g.st.Q, f.Who.Project)
	if err != nil {
		return AsAsked
	}
	needs := f.Needs()
	switch {
	case slices.ContainsFunc(needs, func(n registry.Need) bool { return m.Declares(n) && !m.Holds(granted, n) && !granted.Denies(n) }):
		return AsAsked
	case slices.ContainsFunc(needs, func(n registry.Need) bool { return m.Declares(n) && granted.Denies(n) }):
		return Refused
	}
	return InForce
}

// refused says the owner said no since to a right of a frozen call that its module declares.
func (g *Gateway) refused(ctx context.Context, f Frozen) bool {
	m, granted, err := docs.Rights(ctx, g.st.Q, f.Who.Project)
	return err == nil && slices.ContainsFunc(f.Needs(), func(n registry.Need) bool { return m.Declares(n) && granted.Denies(n) })
}

// ErrRefused tells the owner a request they answer was closed by their no to its rights given since.
var ErrRefused = registry.Conflict("this request is closed: you said no to its rights in the module's rights since it was asked for")

// Refuse closes a frozen call whose rights the owner refused since as refused.
func (g *Gateway) Refuse(ctx context.Context, a db.Ask) (bool, error) {
	if err := g.asks.Answer(ctx, a.ID, "deny"); err != nil {
		if err == ask.ErrNotOpen {
			return false, nil
		}
		return false, err
	}
	g.Record(ctx, a, "rejected", "the owner said no to it in the rights of the module")
	return true, nil
}

// inForce is what a call whose change is so already gives its caller.
var inForce = Outcome{Result: json.RawMessage(`{"in_force": true, "note": "what this call would make was so already; deck did not make it again"}`)}

// Done closes a frozen call whose change is in force already as allowed, with nothing made; false when it was no
// longer open.
func (g *Gateway) Done(ctx context.Context, a db.Ask) (bool, error) {
	n, err := store.TxGet(g.st, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		n, err := q.ClaimDecision(ctx, db.ClaimDecisionParams{Answer: "allow", ID: a.ID, Now: store.Time(g.st.Now())})
		if err != nil || n == 0 {
			return n, err
		}
		if err := q.StartDecision(ctx, sql.NullInt64{Int64: a.ID, Valid: true}); err != nil {
			return n, err
		}
		return n, g.settleRun(ctx, q, a, inForce)
	})
	if err != nil || n == 0 {
		return false, err
	}
	g.Record(ctx, a, "done", "in force already: deck did not make it again")
	return true, nil
}

// Stale closes a frozen call whose subject changed as refused; a save of a document, or deck's own proposal of one,
// waits as deck's proposal held in the same Tx, its ask proposed. spec: GATE-015, DGATE-008
func (g *Gateway) Stale(ctx context.Context, a db.Ask) (closed bool, proposed int64, err error) {
	k, err := g.Keeps(ctx, a, "went stale")
	if err != nil {
		return false, 0, err
	}
	err = g.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := g.asks.AnswerIn(ctx, q, a.ID, ask.Stale); err != nil {
			return err
		}
		held, err := k.Hold(ctx, q, g.st.Now())
		proposed = held.ID
		return err
	})
	if errors.Is(err, ask.ErrNotOpen) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	err = g.asks.Woken(ctx, a.ID, ask.Stale)
	why := "out of date: what it acts on changed since it was asked for"
	if f, _ := ask.Decode[Frozen](a.Payload); ownProposal(f) {
		why = "the document changed since: deck holds its proposal again with what diverged"
	}
	g.Record(ctx, a, "rejected", why)
	return true, proposed, err
}

// OwnProposal says a is deck's own proposal of a document.
func OwnProposal(a db.Ask) bool {
	f, err := ask.Decode[Frozen](a.Payload)
	return err == nil && ownProposal(f)
}

// ErrReproposed tells the owner deck's proposal they answer is out of date: the document changed since it was held.
var ErrReproposed = registry.Conflict("this proposal is out of date: the document changed since deck held it, so deck holds it again with what diverged; read it and answer again")

type proposalKey struct{}

// Proposing is ctx of deck's own proposal of a document, made of a request to save it that expired or went stale.
// spec: GATE-015, DGATE-008
func Proposing(ctx context.Context) context.Context {
	return context.WithValue(ctx, proposalKey{}, true)
}

// Proposed says ctx is of deck's own proposal of a document.
func Proposed(ctx context.Context) bool {
	v, _ := ctx.Value(proposalKey{}).(bool)
	return v
}

// ownProposal says a frozen call is deck's own proposal of a document, which the owner's yes makes as the owner.
func ownProposal(f Frozen) bool {
	return f.As == AsOwner && f.Call.Command == registry.Deck("document_propose")
}

// Proposal is ctx for the owner's answer to a: for deck's own proposal, marked as one and carrying the mark of the
// writer whose save it keeps.
func (g *Gateway) Proposal(ctx context.Context, a db.Ask) context.Context {
	f, err := ask.Decode[Frozen](a.Payload)
	if err != nil || !ownProposal(f) {
		return ctx
	}
	ctx = Proposing(ctx)
	if f.Read == "" {
		return ctx
	}
	m := docs.Mark{Text: f.Read}
	if f.From != nil {
		m.From = f.From.String()
	}
	return docs.Marking(ctx, m)
}

// Kept is deck's proposal of a document, read before the Tx that holds it.
type Kept struct {
	act     registry.Actor
	project int64
	text    string
	f       Frozen
}

// Hold holds k inside the caller's Tx; nothing for a nil k.
func (k *Kept) Hold(ctx context.Context, q *db.Queries, now time.Time) (db.Ask, error) {
	if k == nil {
		return db.Ask{}, nil
	}
	return Hold(ctx, q, k.act, k.project, 0, ask.KindCall, "", k.text, k.f, time.Time{}, now)
}

// Keeps reads deck's proposal of the text an expired or stale save of a holds, or deck's own proposal a anew; nil for
// another call, a document not there or a text it has. spec: GATE-015, DGATE-008, GATE-018
func (g *Gateway) Keeps(ctx context.Context, a db.Ask, became string) (*Kept, error) {
	f, err := ask.Decode[Frozen](a.Payload)
	if err != nil || a.Kind != ask.KindCall {
		return nil, nil
	}
	if ownProposal(f) {
		return g.anew(ctx, a, f)
	}
	if f.As != "" {
		return nil, nil
	}
	saves, err := g.reg.Lookup(ctx, a.WorkspaceID, f.Call.Command)
	if err != nil || saves.Gate.Keeps == nil {
		return nil, nil
	}
	var d db.Document
	if f.Document != 0 {
		d, err = g.st.Q.GetDocument(ctx, f.Document)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if d.WorkspaceID != a.WorkspaceID || d.RecordID.Valid || d.DeletedAt.Valid {
			return nil, nil
		}
	}
	at := registry.At{Workspace: a.WorkspaceID, Project: f.Who.Project}
	k, ok := saves.Gate.Keeps(ctx, at, registry.Subject{Document: f.Document, Revision: f.Revision}, f.Call.Input)
	if !ok {
		return nil, nil
	}
	if f.Document == 0 {
		// A save that would have created it: the document is the one the save names.
		d = db.Document{Name: k.Name, Kind: k.Kind, ProjectID: store.ID(k.Project)}
	}
	var base db.DocumentRevision
	if k.Edits {
		if base, err = g.st.Q.GetRevision(ctx, db.GetRevisionParams{DocumentID: d.ID, N: k.Revision}); errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
	}
	project := ""
	if d.ProjectID.Valid {
		p, err := g.st.Q.GetProject(ctx, d.ProjectID.Int64)
		if err != nil {
			return nil, err
		}
		project = p.Name
	}
	// A caller gone since is named by its reference all the same.
	act, _ := g.who(ctx, g.st.Q, f.Who)
	c, err := g.reg.Lookup(ctx, a.WorkspaceID, registry.Deck("document_propose"))
	if err != nil {
		return nil, err
	}
	why := strings.TrimSpace(f.Reason)
	reason := fmt.Sprintf("the request of %s to save it %s; deck keeps its text as a proposal", act.Author(), became)
	if why != "" {
		reason += ": " + untrusted.Line(why, 300)
	}
	in := map[string]any{"name": d.Name, "project": project, "text": k.Text, "reason": reason, "if_revision": k.Revision}
	if f.Document == 0 {
		in["kind"] = k.Kind
	}
	input, _ := json.Marshal(in)
	p := Freeze(act, c.Name, input)
	p.As, p.Reason = AsOwner, why
	// The writer's mark goes with the text to the revision the owner's yes saves; an edit of parts keeps the mark of
	// the revision it edits, as a live one does. spec: GATE-018
	read, from, _, err := g.taint(ctx, act, saves, d.ProjectID.Int64, f.Call.Input, Verdict{}, false)
	if err != nil {
		return nil, err
	}
	if read != "" {
		p.Read, p.From = read, fromOf(from.String())
	} else if base.Untrusted != "" {
		p.Read, p.From = base.Untrusted, fromOf(base.ReadFrom)
	}
	if !g.shown(ctx, c, &p, a.WorkspaceID, d.ProjectID.Int64) {
		return nil, nil
	}
	return &Kept{act: act, project: d.ProjectID.Int64, f: p, text: fmt.Sprintf("deck keeps the text %s asked to save in %s as a proposal: its request %s",
		act.Author(), strings.TrimSpace(d.Name+" "+project), became)}, nil
}

// anew is deck's own proposal f held anew with what diverged since: the diff against the document as it is now.
func (g *Gateway) anew(ctx context.Context, a db.Ask, f Frozen) (*Kept, error) {
	c, err := g.reg.Lookup(ctx, a.WorkspaceID, f.Call.Command)
	if err != nil {
		return nil, err
	}
	act, _ := g.who(ctx, g.st.Q, f.Who)
	var in struct{ Name, Project string }
	_ = json.Unmarshal(f.Call.Input, &in)
	if !g.shown(ctx, c, &f, a.WorkspaceID, a.ProjectID.Int64) {
		return nil, nil
	}
	return &Kept{act: act, project: a.ProjectID.Int64, f: f, text: fmt.Sprintf("deck holds again its proposal of %s: the document changed since, and the diff is against its text now",
		strings.TrimSpace(in.Name+" "+in.Project))}, nil
}

// shown sets what the owner's yes to p acts on and sees as the document is now, and the revision it goes over, none
// for a new one; false when its text is the document's already or the document cannot be proposed.
func (g *Gateway) shown(ctx context.Context, c *registry.Command, p *Frozen, workspace, project int64) bool {
	sub := c.Gate.Subject(Proposing(ctx), registry.At{Workspace: workspace, Project: project}, p.Call.Input)
	if sub.InForce || sub.Print == "" {
		return false
	}
	var input map[string]any
	if json.Unmarshal(p.Call.Input, &input) != nil {
		return false
	}
	// The yes goes over only the revision whose diff the owner saw. spec: GATE-015
	input["if_revision"] = sub.Revision
	b, _ := json.Marshal(input)
	p.Call.Input = json.RawMessage(Canonical(b))
	p.Tool, p.Target, p.Changes, p.Diff = sub.Print, sub.Where, sub.Changes, sub.Diff
	p.Document, p.Revision = sub.Document, sub.Revision
	return true
}
