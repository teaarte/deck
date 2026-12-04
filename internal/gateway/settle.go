package gateway

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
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
	c, err := g.reg.Lookup(ctx, f.Who.Workspace, f.Call.Command)
	if err != nil {
		return AsAsked
	}
	if ownProposal(f) {
		// deck's own proposal goes stale on nothing; it is done once its text is the document's.
		if c.Gate.Subject(Proposing(ctx), registry.At{Workspace: f.Who.Workspace, Look: probe}, f.Call.Input).InForce {
			return InForce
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
var inForce, _ = json.Marshal(Outcome{Result: json.RawMessage(`{"in_force": true, "note": "what this call would make was so already; deck did not make it again"}`)})

// Done closes a frozen call whose change is in force already as allowed, with nothing made; false when it was no
// longer open.
func (g *Gateway) Done(ctx context.Context, a db.Ask) (bool, error) {
	n, err := store.TxGet(g.st, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		n, err := q.ClaimDecision(ctx, db.ClaimDecisionParams{Answer: "allow", ID: a.ID, Now: store.Time(g.st.Now())})
		if err != nil || n == 0 {
			return n, err
		}
		id := sql.NullInt64{Int64: a.ID, Valid: true}
		if err := q.StartDecision(ctx, id); err != nil {
			return n, err
		}
		return n, q.SettleDecision(ctx, db.SettleDecisionParams{Result: string(inForce), AskID: id})
	})
	if err != nil || n == 0 {
		return false, err
	}
	g.Record(ctx, a, "done", "in force already: deck did not make it again")
	return true, nil
}

// Stale closes a frozen call whose subject changed as refused, so its caller asks again if it still needs it.
func (g *Gateway) Stale(ctx context.Context, a db.Ask) (bool, error) {
	if err := g.asks.Answer(ctx, a.ID, ask.Stale); err != nil {
		if err == ask.ErrNotOpen {
			return false, nil
		}
		return false, err
	}
	g.Record(ctx, a, "rejected", "out of date: what it acts on changed since it was asked for")
	return true, nil
}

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

// Propose keeps the text of an expired or stale save of a document as deck's own proposal of it, from its revision, with
// the writer's mark and no term; 0 for another call, a document not there yet or a text it has. spec: GATE-015, DGATE-008
func (g *Gateway) Propose(ctx context.Context, a db.Ask, became string) (int64, error) {
	f, err := ask.Decode[Frozen](a.Payload)
	if err != nil || a.Kind != ask.KindCall || f.As != "" {
		return 0, nil
	}
	var in struct {
		Text     string   `json:"text"`
		Manifest string   `json:"manifest"`
		Old      []string `json:"old"`
		New      []string `json:"new"`
		Reason   string   `json:"reason"`
	}
	var doc, rev int64
	if _, err := fmt.Sscanf(f.Tool, "document %d revision %d", &doc, &rev); err != nil || json.Unmarshal(f.Call.Input, &in) != nil {
		return 0, nil
	}
	text := in.Text
	switch f.Call.Command {
	case registry.Deck("document_save"):
	case registry.Deck("manifest_save"):
		text = in.Manifest
	default:
		return 0, nil
	}
	d, err := g.st.Q.GetDocument(ctx, doc)
	if err != nil || d.WorkspaceID != a.WorkspaceID || d.RecordID.Valid || d.DeletedAt.Valid {
		return 0, nil
	}
	if len(in.Old) > 0 {
		r, err := g.st.Q.GetRevision(ctx, db.GetRevisionParams{DocumentID: d.ID, N: rev})
		if err != nil {
			return 0, err
		}
		if text, err = docs.Edit(r.Text, in.Old, in.New, docs.Loose(d.Kind, d.Name)); err != nil {
			return 0, nil
		}
	}
	project := ""
	if d.ProjectID.Valid {
		p, err := g.st.Q.GetProject(ctx, d.ProjectID.Int64)
		if err != nil {
			return 0, err
		}
		project = p.Name
	}
	act, err := g.who(ctx, g.st.Q, f.Who)
	if err != nil {
		return 0, err
	}
	saves, err := g.reg.Lookup(ctx, a.WorkspaceID, f.Call.Command)
	if err != nil {
		return 0, err
	}
	c, err := g.reg.Lookup(ctx, a.WorkspaceID, registry.Deck("document_propose"))
	if err != nil {
		return 0, err
	}
	why := cmp.Or(f.Reason, strings.TrimSpace(in.Reason))
	reason := fmt.Sprintf("the request of %s to save it %s; deck keeps its text as a proposal", act.Author(), became)
	if why != "" {
		reason += ": " + untrusted.Line(why, 300)
	}
	input, _ := json.Marshal(map[string]any{"name": d.Name, "project": project, "text": text, "reason": reason, "if_revision": rev})
	sub := c.Gate.Subject(Proposing(ctx), registry.At{Workspace: a.WorkspaceID, Project: d.ProjectID.Int64}, input)
	if sub.Print == "" || sub.InForce {
		return 0, nil
	}
	p := Freeze(act, c.Name, input)
	p.As, p.Tool, p.Target, p.Changes, p.Diff, p.Reason = AsOwner, sub.Print, sub.Where, sub.Changes, sub.Diff, why
	// The writer's mark goes with the text to the revision the owner's yes saves. spec: GATE-018
	if read, from, _ := g.taint(ctx, act, saves, d.ProjectID.Int64, f.Call.Input, Verdict{}, false); read != "" {
		p.Read, p.From = read, fromOf(from.String())
	}
	held, err := store.TxGet(g.st, ctx, func(ctx context.Context, q *db.Queries) (db.Ask, error) {
		return Hold(ctx, q, act, d.ProjectID.Int64, 0, ask.KindCall, "", fmt.Sprintf("deck keeps the text %s asked to save in %s as a proposal: its request %s",
			act.Author(), strings.TrimSpace(d.Name+" "+project), became), p, time.Time{}, g.st.Now())
	})
	return held.ID, err
}
