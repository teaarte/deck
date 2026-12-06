package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/sandbox"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"

	"github.com/google/uuid"
)

// Deliver resumes a process that waits for the owner with every answer or expiry it has not seen yet.
// It is safe to call concurrently: only one caller wins the claim of the wait back to running.
func (r *Runner) Deliver(ctx context.Context, processID int64) error {
	pending, err := r.untold(ctx, processID)
	if err != nil || pending.empty() {
		return err
	}
	p, err := r.st.Q.GetProcess(ctx, processID)
	if err != nil {
		return err
	}
	if p.Kind == KindTool || p.Kind == KindModel {
		return r.deliverTool(ctx, p, pending)
	}
	if Waits(p, WaitLimit) || r.forTheOwner(ctx, processID, pending) {
		return nil
	}
	if Waits(p, WaitRight) {
		// A turn that waits to start goes on by its own wake once its request is answered.
		r.Wake(ctx)
		return nil
	}
	for _, a := range pending.asks {
		if ask.Provider(a.Ask) && a.Ask.State == ask.StateExpired {
			return r.loginPast(ctx, p, a.Ask)
		}
		if ask.Provider(a.Ask) {
			return r.relogin(ctx, processID, a.Ask, pending)
		}
	}
	if ok, err := r.claim(ctx, processID, WaitAnswer); err != nil || !ok {
		return err
	}
	if err := r.resume(ctx, processID, pending.message()+r.stillWaiting(ctx, processID), pending.ids(), false); err != nil {
		r.apply(ctx, processID, Fail{F: fault.Wrap("resume after answer", err)})
		return err
	}
	return nil
}

// stillWaiting lists what the owner still owes a process that resumes meanwhile.
func (r *Runner) stillWaiting(ctx context.Context, processID int64) string {
	open, err := r.st.Q.ListOpenAsksOfProcess(ctx, processID)
	if err != nil || len(open) == 0 {
		return ""
	}
	s := "\nStill waiting for the owner:\n"
	for _, a := range open {
		s += "- " + untrusted.Line(a.Text, 300) + "\n"
	}
	return s
}

// claim takes a process that waits for reason back to running; false when it does not wait for it.
func (r *Runner) claim(ctx context.Context, processID int64, reason string) (bool, error) {
	n, err := store.TxGet(r.st, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		return q.ClaimProcess(ctx, db.ClaimProcessParams{ID: processID, Reason: reason})
	})
	return n > 0, err
}

// relogin continues a process that stopped on a lost login: the same session, or a new one that gets the
// gateway journal of the old one as its report of what was done.
func (r *Runner) relogin(ctx context.Context, processID int64, login db.Ask, pending untold) error {
	var n int64
	err := r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		var err error
		if n, err = q.ClaimProcess(ctx, db.ClaimProcessParams{ID: processID, Reason: WaitSignIn}); err != nil || n == 0 {
			return err
		}
		_, err = q.DeliverAsk(ctx, db.DeliverAskParams{ID: login.ID, Now: store.Time(r.now())})
		return err
	})
	if err != nil || n == 0 {
		return err
	}
	others := pending.except(told{}, ask.Provider)
	var msg string
	fresh := login.Answer == ask.LoginNewSession
	if fresh {
		msg = r.report(ctx, processID)
	} else {
		msg = "deck: you were logged out and the owner has logged in again. Continue where you stopped."
	}
	if !others.empty() {
		msg += "\n" + others.message()
	}
	if err := r.resume(ctx, processID, msg, others.ids(), fresh); err != nil {
		r.apply(ctx, processID, Fail{F: fault.Wrap("continue after login", err)})
		return err
	}
	return nil
}

// loginPast ends a process whose login the owner left past its term.
func (r *Runner) loginPast(ctx context.Context, p db.Process, login db.Ask) error {
	if ok, err := r.claim(ctx, p.ID, WaitSignIn); err != nil || !ok {
		return err
	}
	_ = r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		_, err := q.DeliverAsk(ctx, db.DeliverAskParams{ID: login.ID, Now: store.Time(r.now())})
		return err
	})
	r.apply(ctx, p.ID, Fail{F: fault.New(fault.ModelLogin,
		fmt.Sprintf("deck: %s waited for a login until %s, its term, and the owner did not log in", p.Provider, login.ExpiresAt.String))})
	return nil
}

// report tells a new session what the cut-off one did, from the gateway journal.
func (r *Runner) report(ctx context.Context, processID int64) string {
	calls, _ := r.st.Q.ListToolCalls(ctx, store.ID(processID))
	var b strings.Builder
	b.WriteString("deck: an earlier session on this task was cut off by a lost login and cannot be continued.\n")
	if len(calls) == 0 {
		b.WriteString("It made no deck tool calls.\n")
	} else {
		b.WriteString("Its deck tool calls, in order:\n")
		for _, c := range calls {
			fmt.Fprintf(&b, "- %s: %s", c.Tool, c.Outcome)
			if c.Params != "" {
				fmt.Fprintf(&b, " %s", untrusted.Line(c.Params, 300))
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("Check what already exists (records, files) before redoing any of it.")
	return b.String()
}

// Recover settles what only a stop of deck leaves, as deck starts and no turn lives yet: its table is the comment of
// each step. What else waits — closed, parked, held, unanswered — the tick redoes, the first right after it.
func (r *Runner) Recover(ctx context.Context) error {
	// A group of processes of a turn: killed.
	if err := r.reap(ctx); err != nil {
		return err
	}
	// A folder lock of a closed process: dropped.
	if err := r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return q.DropStaleFolderLocks(ctx) }); err != nil {
		return err
	}
	// A call started whose outcome no one heard: unknown.
	if err := r.gw.Recover(ctx); err != nil {
		return err
	}
	// A running tool, model or script: interrupted; an agent: resumed in its session with what it was not told, else
	// interrupted.
	ps, err := r.st.Q.ListProcessesByState(ctx, StateRunning)
	if err != nil {
		return err
	}
	var failed []error
	for _, p := range ps {
		next, herr := r.handedOn(ctx, p)
		failed = append(failed, herr)
		if next != 0 {
			r.apply(ctx, p.ID, Fail{F: fault.New(fault.DeckRestart, fmt.Sprintf("deck restarted after process #%d took on the work of this one", next))})
			continue
		}
		if p.Kind == KindTool || p.Kind == KindModel {
			text := map[string]string{KindTool: "deck restarted while the tool call ran", KindModel: "deck restarted while the model call ran"}[p.Kind]
			r.apply(ctx, p.ID, Fail{F: fault.New(fault.DeckRestart, text), State: StateInterrupted})
			_ = os.RemoveAll(r.runDir(p.ID))
			continue
		}
		if p.Kind == KindScript {
			r.apply(ctx, p.ID, Fail{F: fault.New(fault.DeckRestart, "deck restarted while the script ran"), State: StateInterrupted})
			r.warn(ctx, p.ID, fmt.Sprintf("Script command %s was interrupted by a restart of deck; run it again if it is still needed.", p.Command))
			_ = os.RemoveAll(r.runDir(p.ID))
			continue
		}
		if p.SessionID == "" {
			r.apply(ctx, p.ID, Fail{F: fault.New(fault.DeckRestart, "deck restarted before the session started"), State: StateInterrupted})
			continue
		}
		// The ceiling stood still while deck was down: it counts up to the last output seen.
		err := r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return q.PauseCeilingAtLastOutput(ctx, p.ID) })
		msg := "deck restarted, continue where you stopped."
		pending, uerr := r.untold(ctx, p.ID)
		// One process that will not resume leaves the others to resume.
		if err = errors.Join(err, uerr); err != nil {
			failed = append(failed, fmt.Errorf("process %d: %w", p.ID, err))
			continue
		}
		if !pending.empty() {
			msg = "deck restarted. " + pending.message()
		}
		if open, err := r.st.Q.ListOpenAsksOfProcess(ctx, p.ID); err == nil && gateway.Unresolved(open) != "" {
			msg += "\n" + gateway.Unresolved(open)
		}
		if err := r.resumeHeld(ctx, p, msg, pending.ids()); err != nil {
			r.apply(ctx, p.ID, Fail{F: fault.Of(err), State: StateInterrupted})
		}
	}
	return errors.Join(failed...)
}

// deliverParked delivers what reached the processes that wait for the owner's answer or login: the answer whose own
// delivery failed or that came while deck was down. A claim of the wait keeps it to one delivery.
func (r *Runner) deliverParked(ctx context.Context) {
	for _, reason := range []string{WaitAnswer, WaitSignIn} {
		parked, err := r.st.Q.ListWaitingFor(ctx, reason)
		if err != nil {
			slog.Error("parked processes", "err", err)
			return
		}
		for _, p := range parked {
			if err := r.Deliver(ctx, p.ID); err != nil && ctx.Err() == nil {
				slog.Error("deliver", "process", p.ID, "err", err)
			}
		}
	}
}

func (r *Runner) reap(ctx context.Context) error {
	groups, err := r.st.Q.ListProcessGroups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if g.Kind == KindScript {
			sandbox.Reap(int(g.Pgid), r.scripts.Sandbox.Mark(sandbox.KindScript, fmt.Sprint(g.ID)))
		} else if g.SessionID != "" {
			// The mark of an agent's box carries its session, as the command line of one an older deck started did.
			sandbox.Reap(int(g.Pgid), g.SessionID)
		}
		r.setGroup(ctx, g.ID, 0)
	}
	return nil
}

func (r *Runner) setGroup(ctx context.Context, processID int64, pgid int) {
	_ = r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return q.SetProcessGroup(ctx, db.SetProcessGroupParams{Pgid: int64(pgid), ID: processID})
	})
}

// resumeHeld resumes an agent deck left running with the slot it had, taken before later waiters get theirs.
func (r *Runner) resumeHeld(ctx context.Context, p db.Process, message string, asks told) error {
	proj, err := r.st.Q.GetProject(ctx, p.ProjectID)
	if err != nil {
		return err
	}
	s := r.takeSlot(ctx, proj.WorkspaceID)
	if err := r.resumeTurn(ctx, p.ID, message, asks, false, s); err != nil {
		s.release(ctx)
		return err
	}
	return nil
}

// resume spawns the provider on the existing session, or on a new one whose first prompt keeps the message.
// The caller has set the state to running; the asks are marked delivered once the provider returns.
func (r *Runner) resume(ctx context.Context, processID int64, message string, asks told, fresh bool) error {
	return r.resumeTurn(ctx, processID, message, asks, fresh, nil)
}

// resumeTurn is resume of a turn that holds a slot already, when s is not nil.
func (r *Runner) resumeTurn(ctx context.Context, processID int64, message string, asks told, fresh bool, s *slot) error {
	p, err := r.st.Q.GetProcess(ctx, processID)
	if err != nil {
		return err
	}
	t, err := r.turnOf(ctx, p)
	if err != nil {
		return err
	}
	t.resume, t.message, t.asks = !fresh, message, asks
	if fresh {
		t.session, t.message = uuid.NewString(), ""
		err := r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return q.StartProcessSession(ctx, db.StartProcessSessionParams{SessionID: t.session, StartNote: message, ID: processID})
		})
		if err != nil {
			return err
		}
	}
	t.slot = s
	r.spawn(t)
	return nil
}

// turnOf is a fresh start of the session a process has, with the command of its manifest revision.
func (r *Runner) turnOf(ctx context.Context, p db.Process) (turn, error) {
	if p.SessionID == "" && p.Kind == KindAgent {
		return turn{}, errors.New("process has no session to resume")
	}
	m, err := docs.ManifestAt(ctx, r.st.Q, p.ProjectID, p.ManifestRevision)
	if err != nil {
		return turn{}, err
	}
	cmd := m.Command(p.Command)
	if cmd == nil {
		return turn{}, fmt.Errorf("command %q no longer exists", p.Command)
	}
	return turn{process: p.ID, project: p.ProjectID, m: m, cmd: cmd, input: p.Input, session: p.SessionID}, nil
}

// outcome tells an agent what a call deck made gave.
func (row askRow) outcome() string {
	o := row.answer
	if !row.held {
		return "deck holds no answer of it past its restart; read what the call acts on to see what came of it."
	}
	if o.Error != "" {
		return "It did not succeed.\n" + untrusted.Value("Error", untrusted.Cut(o.Error, 2000), 300)
	}
	return "\n" + untrusted.Block("Result", untrusted.Cut(string(o.Result), 4000))
}
