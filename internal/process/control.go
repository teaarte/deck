package process

import (
	"cmp"
	"context"
	"strings"
	"time"

	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// cut reports whether a turn was cut off: deck shut down, which leaves the process running to resume, or the
// process is no longer running, as after a stop, so the outcome of the turn has nothing to write.
func (r *Runner) cut(ctx, turnCtx context.Context, processID int64) bool {
	if turnCtx.Err() != nil {
		return true
	}
	p, err := r.st.Q.GetProcess(ctx, processID)
	return err != nil || p.State != StateRunning
}

// stopGrace is how long a rework waits for the turn of a stopped process to exit and its stop to close it.
const stopGrace = 5 * time.Second

// Stop ends a process as stopped, then cancels its turn; the folder, the hooks and a rework wait until that turn has
// exited. A stop of the owner drops its frozen calls.
func (r *Runner) Stop(ctx context.Context, processID int64, reason string, owner bool) error {
	return r.end(ctx, processID, StateStopped, fault.New(fault.Stopped, reason), owner)
}

// Cancel ends a process as stopped by deck itself, when what it worked for is gone or another took its work.
func (r *Runner) Cancel(ctx context.Context, processID int64, reason string, owner bool) error {
	return r.end(ctx, processID, StateStopped, fault.New(fault.DeckStopped, reason), owner)
}

// end closes a process that has not finished in state with failure f, as Stop does; drop closes its frozen calls too.
func (r *Runner) end(ctx context.Context, processID int64, state string, f *fault.F, drop bool) error {
	var n, done int64
	var closedCalls []db.Ask
	if !r.own(processID) {
		if p, err := r.st.Q.GetProcess(ctx, processID); err == nil && p.FinishedAt.Valid {
			return registry.Invalid("process %d has already finished", processID)
		}
		return registry.Conflict("process %d is closing", processID)
	}
	err := r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		// A process that handed in its result ends done with it, however it was stopped.
		var err error
		if done, err = q.StopSubmittedProcess(ctx, db.StopSubmittedProcessParams{FinishedAt: r.stamp(), ID: processID}); err != nil {
			return err
		}
		if n = done; n == 0 {
			if n, err = q.StopParkedProcess(ctx, db.StopParkedProcessParams{State: state, Error: f.Text, ErrorType: f.Type,
				ErrorDetails: untrusted.Cut(f.Details, detailsCap), FinishedAt: r.stamp(), ID: processID}); err != nil || n == 0 {
				return err
			}
		}
		closedCalls, err = q.CloseOpenAsksOfProcess(ctx, db.CloseOpenAsksOfProcessParams{ProcessID: processID, CallsToo: store.Bool(drop), Now: store.Time(r.now())})
		return err
	})
	if err != nil || n == 0 {
		r.disown(processID)
		return cmp.Or(err, registry.Invalid("process %d has already finished", processID))
	}
	settled := make(chan struct{})
	r.mu.Lock()
	lt := r.live[processID]
	r.closing[processID] = settled
	delete(r.marked, processID)
	delete(r.stderrCut, processID)
	r.mu.Unlock()
	after := func(ctx context.Context) {
		if done == 1 {
			r.keepSubmitted(ctx, processID)
		}
		r.dropped(ctx, closedCalls)
		r.closed(ctx, processID)
		r.disown(processID)
		r.Wake(ctx)
		r.mu.Lock()
		if r.closing[processID] == settled {
			delete(r.closing, processID)
		}
		r.mu.Unlock()
		close(settled)
	}
	if lt == nil {
		r.leave(ctx, processID)
		after(ctx)
		return nil
	}
	lt.cancel(nil)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		<-lt.done
		after(context.WithoutCancel(r.ctx))
	}()
	return nil
}

// Follows records that process id goes on with the work of process of, which marks it by what that one read.
func (r *Runner) Follows(ctx context.Context, id, of int64) error {
	return r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := q.SetFollows(ctx, db.SetFollowsParams{Follows: store.ID(of), ID: id}); err != nil {
			return err
		}
		return carries(ctx, q, id, workOf(of))
	})
}

// Rework sends a finished process back to its session with a remark and a full ceiling, marked by where the remark
// came from; a rework not by the owner's press of deck's button (own) takes the yes of the start.
func (r *Runner) Rework(ctx context.Context, processID int64, t Text, own bool) error {
	remark := t.Body
	r.mu.Lock()
	wait := r.closing[processID]
	if lt := r.live[processID]; wait == nil && lt != nil {
		wait = lt.done
	}
	r.mu.Unlock()
	if wait != nil {
		select {
		case <-wait:
		case <-time.After(stopGrace):
			return registry.Conflict("process %d is still stopping; send it back once it has", processID)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p, err := r.st.Q.GetProcess(ctx, processID)
	if err != nil {
		return err
	}
	m, err := docs.ManifestAt(ctx, r.st.Q, p.ProjectID, p.ManifestRevision)
	if err != nil {
		return err
	}
	cmd := m.Command(p.Command)
	if cmd == nil {
		return registry.Invalid("command %q no longer exists", p.Command)
	}
	if strings.TrimSpace(remark) == "" && p.State == StateDone {
		return registry.Invalid("a rework of a process that is done needs a remark")
	}
	if fs, err := r.st.Q.ListFollowers(ctx, store.ID(p.ID)); err == nil && len(fs) > 0 && strings.TrimSpace(remark) == "" {
		return registry.Invalid("process %d took over the work of process %d", fs[len(fs)-1].ID, p.ID)
	}
	sent := "deck: this task was sent back for rework.\n"
	if own {
		sent = "deck: the owner sent this task back for rework.\n"
	}
	msg := sent + untrusted.Value("Remark", strings.TrimSpace(remark), 500) +
		"\nKeep what is right and change what the remark asks for. Save changed documents again under the same" +
		" names, so each change is a new revision, then give the final result again."
	if strings.TrimSpace(remark) == "" {
		asks := "you are asked"
		if own {
			asks = "the owner asks you"
		}
		msg = "deck: the task stopped before its end, and " + asks + " to go on. What you did so far stays: check it," +
			" do not redo it, go on where you stopped, then give the final result."
	}
	note := strings.TrimSpace(p.StartNote + "\n" + msg)
	var n int64
	err = r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if cmd.Runs == manifest.RunsOne {
			if other, err := q.OtherRun(ctx, db.OtherRunParams{ProjectID: p.ProjectID, Command: p.Command, Trial: p.Trial, ID: p.ID}); err == nil {
				return registry.Conflict("run %d of %s is going, and it runs one at a time", other, p.Command)
			}
		}
		if p.RetryKey != "" {
			other, err := q.FindActiveProcess(ctx, db.FindActiveProcessParams{ProjectID: p.ProjectID, Command: p.Command, RetryKey: p.RetryKey, Trial: p.Trial})
			if err == nil && other.ID != p.ID {
				return registry.Invalid("process %d with the same retry key is still going", other.ID)
			}
		}
		n, err = q.ReopenProcess(ctx, db.ReopenProcessParams{CeilingMs: r.ceilingOf(m, cmd).Milliseconds(), StartNote: note,
			ReopenedAt: r.stamp(), ID: processID})
		if err != nil || n == 0 {
			return err
		}
		now, err := q.GetProcess(ctx, processID)
		if err != nil {
			return err
		}
		if err := joinsYes(ctx, q, now, Origin{Own: own}); err != nil {
			return err
		}
		return carries(ctx, q, processID, t.From...)
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return registry.Invalid("only a finished process with an agent session can go back for rework")
	}
	if err := r.resume(ctx, processID, msg, told{}, false); err != nil {
		r.apply(ctx, processID, Fail{F: fault.Wrap("rework", err)})
		return err
	}
	return nil
}
