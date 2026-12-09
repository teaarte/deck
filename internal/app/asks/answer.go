package asks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

type askAnswerIn struct {
	Ask    int64   `type:"ask" desc:"Ask id"`
	Answer string  `type:"text" desc:"The answer"`
	Reason string  `type:"text" opt:"" desc:"Why not, sent with deny to the agent"`
	Also   []int64 `opt:"" desc:"Other asks of the same subject, answered the same one by one after it"`
	All    bool    `opt:"" desc:"Allow all: with allow, ask and also may be of any subject, each answered with the asks of its subject; one whose yes is more than one press stays"`
}

func (s *Service) askAnswer(ctx context.Context, act registry.Actor, in askAnswerIn) (any, error) {
	if in.All {
		return s.allowAll(ctx, act, in)
	}
	if len(in.Also) == 0 {
		return s.answerOne(ctx, act, in)
	}
	first, err := s.St.Q.GetAsk(ctx, in.Ask)
	if err != nil || first.WorkspaceID != act.Workspace {
		return nil, registry.NotFound("no ask %d", in.Ask)
	}
	key, _ := s.subject(ctx, first)
	for _, id := range in.Also {
		q, err := s.St.Q.GetAsk(ctx, id)
		if err != nil || q.WorkspaceID != act.Workspace {
			return nil, registry.Invalid("request %d is not of the same subject as request %d", id, in.Ask)
		}
		if k, _ := s.subject(ctx, q); key == "" || k != key {
			return nil, registry.Invalid("request %d is not of the same subject as request %d", id, in.Ask)
		}
	}
	// One answered already on its own is skipped; the rest are answered all the same, the right of always by the first.
	var answered, skipped []int64
	var last error
	for i, id := range append([]int64{in.Ask}, in.Also...) {
		answer := in.Answer
		if i > 0 && answer == gateway.AllowAlways {
			answer = "allow"
		}
		if _, err := s.answerOne(ctx, act, askAnswerIn{Ask: id, Answer: answer, Reason: in.Reason}); err != nil {
			slog.Warn("answer an ask of the same subject", "ask", id, "err", err)
			skipped, last = append(skipped, id), err
			continue
		}
		answered = append(answered, id)
	}
	if len(answered) == 0 {
		return nil, last
	}
	return map[string]any{"ok": true, "answered": answered, "skipped": skipped}, nil
}

// allowAll allows once every open request of ask and also, and the others of each one's subject, one after another,
// each the owner's own answer; a question, sign-in, unknown outcome, module to enable or one set aside stays. spec: SCR-041
func (s *Service) allowAll(ctx context.Context, act registry.Actor, in askAnswerIn) (any, error) {
	if in.Answer != "allow" {
		return nil, registry.Invalid("all takes the answer allow")
	}
	open, err := s.St.Q.ListWorkspaceOpenAsks(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	now := s.St.Now()
	keys := map[int64]string{}
	var calls []db.Ask
	for _, q := range open {
		if key, _ := s.mergedBy(ctx, q); q.Kind == ask.KindCall && !aside(q, now) && !strings.HasPrefix(key, "sign_in\x00") {
			keys[q.ID] = key
			calls = append(calls, q)
		}
	}
	answered, skipped := []int64{}, []int64{}
	done := map[int64]bool{}
	var last error
	for _, id := range append([]int64{in.Ask}, in.Also...) {
		key, ok := keys[id]
		if !ok {
			skipped = append(skipped, id)
			continue
		}
		for _, q := range calls {
			if done[q.ID] || q.ID != id && (key == "" || keys[q.ID] != key) {
				continue
			}
			done[q.ID] = true
			if _, err := s.answerOne(ctx, act, askAnswerIn{Ask: q.ID, Answer: "allow"}); err != nil {
				slog.Warn("allow all", "ask", q.ID, "err", err)
				skipped, last = append(skipped, q.ID), err
				continue
			}
			answered = append(answered, q.ID)
		}
	}
	switch {
	case len(answered) > 0:
		return map[string]any{"ok": true, "answered": answered, "skipped": skipped}, nil
	case last != nil:
		return nil, last
	}
	return nil, registry.Invalid("none of these asks is allowed by one press")
}

// answerOne answers one thing that waits for the owner.
func (s *Service) answerOne(ctx context.Context, act registry.Actor, in askAnswerIn) (any, error) {
	if in.Reason = strings.TrimSpace(in.Reason); in.Reason != "" && in.Answer == "deny" {
		in.Answer = "deny:" + in.Reason
	}
	q, err := s.St.Q.GetAsk(ctx, in.Ask)
	if errors.Is(err, sql.ErrNoRows) || err == nil && q.WorkspaceID != act.Workspace {
		return nil, registry.NotFound("no ask %d", in.Ask)
	}
	if err != nil {
		return nil, err
	}
	if q.State == ask.StateOpen && q.ExpiresAt.Valid && q.ExpiresAt.String <= store.Time(s.St.Now()) {
		s.ExpireAsks(ctx, s.St.Now())
		if q, err = s.St.Q.GetAsk(ctx, in.Ask); err != nil {
			return nil, err
		}
	}
	if q.State == ask.StateExpired && q.Kind == ask.KindCall {
		return s.dismissExpired(ctx, q, in.Answer)
	}
	if err := ask.Check(q, in.Answer); err != nil {
		return nil, err
	}
	if out, ok, err := s.Shown(ctx, act, q, in.Answer); ok {
		return out, err
	}
	if q.Kind == ask.KindCall || q.Kind == ask.KindUnknown {
		return s.decide(ctx, act, q, in.Answer)
	}
	if err := s.Broker.Answer(ctx, in.Ask, in.Answer); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// dismissExpired clears an expired confirmation on deny; the agent was already told it expired.
func (s *Service) dismissExpired(ctx context.Context, q db.Ask, answer string) (any, error) {
	if !ask.Denies(answer) {
		return nil, registry.Conflict("this request expired and the caller was told no; it can only be cleared")
	}
	err := s.St.Tx(ctx, func(ctx context.Context, tq *db.Queries) error {
		_, err := tq.DismissExpiredAsk(ctx, q.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// decide answers a frozen call or an unknown outcome: a yes makes the call and keeps the answer to its right, for
// always or the work of its process; a no tells the caller and is kept for a right its module declared.
func (s *Service) decide(ctx context.Context, act registry.Actor, q db.Ask, answer string) (any, error) {
	if !slices.Contains([]string{"allow", gateway.AllowWork, gateway.AllowAlways, ask.UnknownRetry}, answer) {
		if q.Kind == ask.KindCall {
			if err := s.Gateway.Deny(ctx, act, q, answer); err != nil {
				return nil, err
			}
			s.LateAnswer(ctx, q)
			return map[string]any{"ok": true}, nil
		}
		if err := s.Broker.Answer(ctx, q.ID, answer); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	}
	if q.State != ask.StateOpen {
		return nil, ask.ErrNotOpen
	}
	if q.Kind == ask.KindCall {
		switch got, err := s.settle(ctx, q, true); {
		case err != nil:
			return nil, err
		case got == gateway.InForce:
			return map[string]any{"ok": true, "in_force": true}, nil
		case got == proposed && gateway.OwnProposal(q):
			return nil, gateway.ErrReproposed
		case got == proposed:
			return nil, gateway.ErrProposed
		case got == gateway.Changed:
			return nil, gateway.ErrStale
		case got == gateway.Refused:
			return nil, gateway.ErrRefused
		}
	}
	out, err := s.Gateway.Decide(s.Gateway.Proposal(ctx, q), act, q, answer)
	if errors.Is(err, ask.ErrNotOpen) {
		return nil, err
	}
	s.LateAnswer(ctx, q)
	if err != nil {
		return out, err
	}
	return map[string]any{"ok": true, "result": out}, nil
}

// LateAnswer delivers an answer nobody was waiting for live; an answer to a process that has finished goes to the
// master.
func (s *Service) LateAnswer(ctx context.Context, q db.Ask) {
	if !q.ProcessID.Valid {
		// The runs of triggers that wait on a request of their module go on by their own wake.
		s.Runner.Wake(ctx)
		return
	}
	if err := s.Runner.Deliver(ctx, q.ProcessID.Int64); err != nil {
		slog.Error("deliver answer", "process", q.ProcessID.Int64, "err", err)
	}
	p, err := s.St.Q.GetProcess(ctx, q.ProcessID.Int64)
	a, aerr := s.St.Q.GetAsk(ctx, q.ID)
	if err == nil && aerr == nil && p.FinishedAt.Valid && a.Kind == ask.KindQuestion && a.State == ask.StateAnswered && !a.DeliveredAt.Valid {
		if err := s.unheard(ctx, p, a, "it had finished before the answer came"); err != nil {
			slog.Error("hand the master an answer", "ask", a.ID, "err", err)
		}
	}
}

// ExpireAsks brings back asks set aside, closes those past their term and tells who asked. A request expires with its
// save held as deck's proposal in its Tx; one whose proposal fails stays open up to dropAfter. spec: GATE-015
func (s *Service) ExpireAsks(ctx context.Context, now time.Time) {
	s.Back(ctx, now)
	open, err := s.St.Q.ListOpenCallAsks(ctx)
	if err != nil {
		slog.Error("expire confirmations", "err", err)
		return
	}
	var expired []db.Ask
	held := map[int64][]string{}
	for _, a := range open {
		if !a.ExpiresAt.Valid || a.ExpiresAt.String > store.Time(now) {
			continue
		}
		q, err := s.expireCall(ctx, a, now)
		switch {
		case err != nil:
			slog.Error("expire confirmations: keep an expired save as a proposal", "ask", a.ID, "err", err)
			f, _ := ask.Decode[gateway.Frozen](a.Payload)
			held[a.WorkspaceID] = append(held[a.WorkspaceID], fmt.Sprintf("request %d (%s): %v", a.ID, f.Call.Command, err))
		case q.ID != 0:
			expired = append(expired, q)
		}
	}
	s.heldBack(ctx, now, held)
	others, err := store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) ([]db.Ask, error) {
		return q.ExpireStaleAsks(ctx, store.Time(now))
	})
	if err != nil {
		slog.Error("expire questions", "err", err)
	}
	seen := map[int64]bool{}
	for _, q := range append(expired, others...) {
		if q.Kind == ask.KindCall {
			s.Gateway.Record(ctx, q, "expired", "the owner did not answer in time")
		}
		if seen[q.ProcessID.Int64] {
			continue
		}
		seen[q.ProcessID.Int64] = true
		s.LateAnswer(ctx, q)
	}
}

// dropAfter is how long past its term a request whose proposal fails stays open before it expires without it.
const dropAfter = 24 * time.Hour

// expireCall expires one request past its term with deck's proposal of the save it keeps, in one Tx; a zero ask when
// it was no longer open. Past dropAfter it expires without the proposal and a note tells the owner what was dropped.
func (s *Service) expireCall(ctx context.Context, a db.Ask, now time.Time) (db.Ask, error) {
	k, err := s.Gateway.Keeps(ctx, a, "expired")
	if err != nil && a.ExpiresAt.String > store.Time(now.Add(-dropAfter)) {
		return db.Ask{}, err
	}
	dropped := err
	return store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) (db.Ask, error) {
		got, err := q.ExpireCallAsk(ctx, db.ExpireCallAskParams{ID: a.ID, Now: store.Time(now)})
		if errors.Is(err, sql.ErrNoRows) {
			return db.Ask{}, nil
		}
		if err != nil {
			return db.Ask{}, err
		}
		if dropped != nil {
			return got, s.droppedNote(ctx, q, a, dropped)
		}
		_, err = k.Hold(ctx, q, s.St.Now())
		return got, err
	})
}

// droppedNote tells the owner in the master's feed which expired request deck dropped without its proposal, and why.
func (s *Service) droppedNote(ctx context.Context, q *db.Queries, a db.Ask, why error) error {
	m, err := access.Master(ctx, q, a.WorkspaceID)
	if err != nil {
		return err
	}
	f, _ := ask.Decode[gateway.Frozen](a.Payload)
	text := fmt.Sprintf("Request %d (%s %s) expired a day past its term without its save: deck could not keep it as a proposal: %s",
		a.ID, f.Call.Command, untrusted.Line(f.Target, 200), untrusted.Line(why.Error(), 300))
	_, err = store.AddNote(ctx, q, db.AddFeedParams{CreatedAt: store.Time(s.St.Now()), WorkspaceID: a.WorkspaceID, ProjectID: m.ID,
		Author: "deck", Text: text, Actions: "[]", Params: "{}", Cause: health.Proposals})
	return err
}

// heldBack names in a workspace's health the requests past their term that stay open as deck could not keep their
// saves as proposals, and clears the row of a workspace with none.
func (s *Service) heldBack(ctx context.Context, now time.Time, held map[int64][]string) {
	spaces, err := s.St.Q.ListWorkspaces(ctx)
	if err != nil {
		return
	}
	for _, ws := range spaces {
		of := health.Of{Workspace: ws}
		lines := held[ws]
		if _, err := health.Get(ctx, s.St.Q, of, health.Proposals); len(lines) == 0 && err != nil {
			continue
		}
		err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			if len(lines) == 0 {
				return health.Clear(ctx, q, of, health.Proposals)
			}
			text := health.WithDetails(fmt.Sprintf("%d requests past their term stay open: deck could not keep what they would save as a proposal", len(lines)),
				strings.Join(lines, "\n"))
			_, err := health.Set(ctx, q, now, of, health.Proposals, health.Error, text)
			return err
		})
		if err != nil {
			slog.Error("health of requests held open", "workspace", ws, "err", err)
		}
	}
}

func (s *Service) answerCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("ask_answer", "Answer",
			"Answers what waits for the owner: a question with text; a request about a call with allow (once), allow_work (for the work of its process), allow_always or deny (no, which a module that declared the right does not ask again; deny:<reason> tells why); a sign-in of a provider with retry or new_session; an unknown outcome with retry or done. Deny on an expired request clears it. All with allow allows once each request of ask and also, of any subject; the rest stay.",
			registry.OwnerOnly, s.askAnswer).Stays().Fresh(s.always),
	}
}

// always says an answer is the owner's always to a right whose always takes a fresh passkey.
func (s *Service) always(ctx context.Context, _ registry.Actor, input json.RawMessage) (bool, error) {
	var in askAnswerIn
	if err := json.Unmarshal(input, &in); err != nil || in.Answer != gateway.AllowAlways {
		return false, nil
	}
	q, err := s.St.Q.GetAsk(ctx, in.Ask)
	if err != nil {
		return true, nil
	}
	f, err := ask.Decode[gateway.Frozen](q.Payload)
	if err != nil || f.Need == nil {
		return true, nil
	}
	m, _, err := docs.Rights(ctx, s.St.Q, q.ProjectID.Int64)
	return err != nil || slices.ContainsFunc(f.Needs(), m.Keyed), nil
}
