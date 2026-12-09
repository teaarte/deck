package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// made makes a call a row lets run, cleared, with its line in the journal; one shown after is among the changes made
// without the owner, with its undo, and a press it took is given back when it fails.
func (g *Gateway) made(ctx context.Context, call Call, act registry.Actor, c *registry.Command, project int64, input json.RawMessage, v Verdict, params string) (any, error) {
	var press Allow
	if v.Name == "pressed" {
		taken, took, err := g.take(ctx, act, c, input)
		if err != nil {
			return nil, err
		}
		if !took {
			v.Row = Row{"ask", DoAsk, "the owner's press was taken by another call: deck asks them"}
			return g.request(ctx, act, c, project, input, v)
		}
		press = taken
	}
	var undo string
	var back json.RawMessage
	if v.Does == DoShow && c.Gate.Undo != nil {
		var ok bool
		if undo, back, ok = c.Gate.Undo(ctx, act.Workspace, input); !ok {
			undo = ""
		}
		if !ok && v.Name == "auto" {
			v.Row = Row{"ask", DoAsk, "auto mode says yes only to what deck can take back, and deck cannot make the undo of this call: deck asks the owner"}
			return g.request(ctx, act, c, project, input, v)
		}
	}
	right := needOf(v.Need)
	l, err := g.before(ctx, call, act, c, project, input, v, right, params)
	if err == nil && l.kept != nil {
		err = errMadeAgain
	}
	if err != nil {
		if v.Name == "pressed" {
			g.giveBack(ctx, act, press)
		}
		if err == errMadeAgain {
			return *l.kept, nil
		}
		return nil, err
	}
	run := ctx
	if l.marks != nil {
		run = store.WithWrites(ctx, l.marks)
	}
	if l.revision != nil {
		run = docs.Marking(run, *l.revision)
	}
	if v.Name == "auto" && v.Does == DoRun {
		run = docs.Showing(run)
	}
	if l.numbers {
		run = registry.OnlyNumbers(run)
	}
	out, sent, err := g.run(run, act, c, input)
	var change *db.AddFeedParams
	if err == nil && v.Does == DoShow {
		what := cmp.Or(v.Subject.Where, untrusted.Cut(Canonical(input), 300))
		text, short := fmt.Sprintf("%s made without you: %s", c.Name, what), fmt.Sprintf("%s made without you", c.Name)
		switch v.Name {
		case "pressed":
			text, short = fmt.Sprintf("%s by your press: %s", c.Name, what), fmt.Sprintf("%s by your press", c.Name)
		case "auto":
			text, short = fmt.Sprintf("%s made without you by auto mode: %s", c.Name, what), fmt.Sprintf("%s made by auto mode", c.Name)
		}
		change = &db.AddFeedParams{CreatedAt: store.Time(g.st.Now()), WorkspaceID: act.Workspace, ProjectID: cmp.Or(project, act.ProjectID),
			Author: act.Author(), Text: text, Actions: "[]", Params: "{}", ProcessID: store.ID(act.ProcessID), What: short}
		if undo != "" {
			change.Command, change.Params = undo, string(back)
		}
	}
	// What a lost call acted on, for the owner's retry: as its tool says, else as deck saw it.
	print := cmp.Or(sent.At, v.Subject.Print)
	if l.sent && sent.Reached == registry.Lost && err != nil && print == "" {
		print = g.print(context.WithoutCancel(ctx), act.Workspace, project, c.Name, input)
	}
	g.after(ctx, call, act, c, project, right, params, l, out, sent, print, err, change)
	if err != nil && v.Does == DoShow && v.Name == "pressed" {
		g.giveBack(ctx, act, press)
	}
	if l.sent && sent.Reached == registry.Lost && err != nil {
		err = fmt.Errorf("%w; the outcome is unknown and the owner decides whether to repeat it", err)
	}
	return out, err
}

// run is the stage that makes a call the table let run: the registry's last check, then the command's handler, the one
// place a handler runs; one that acts outside deck says how far the call got.
func (g *Gateway) run(ctx context.Context, act registry.Actor, c *registry.Command, input json.RawMessage) (any, registry.Sent, error) {
	ctx, act, err := g.reg.Ready(ctx, act, c, input)
	if err != nil {
		return nil, registry.Sent{}, err
	}
	if c.Sender != nil {
		return c.Sender(ctx, act, input)
	}
	out, err := c.Handler(ctx, act, input)
	return out, registry.Sent{}, err
}

// before writes, in one Tx before a call runs, the mark of what it brings and its line or intent in the journal; a failed
// Tx or an identical open intent refuses the call. The modules it writes are marked with its first write (l.marks).
func (g *Gateway) before(ctx context.Context, call Call, act registry.Actor, c *registry.Command, project int64, input json.RawMessage, v Verdict, right registry.Need, params string) (*line, error) {
	l := &line{sent: c.Sender != nil}
	if call.Inside {
		return l, nil
	}
	if act.ProcessID != 0 && g.numbers(ctx, act, c, input) {
		l.numbers = true
	} else if act.ProcessID != 0 {
		if err := g.rows.Unveil(ctx, act.ProcessID); err != nil {
			return nil, fault.Wrap(fmt.Sprintf("%s was not made: its mark could not be written", c.Name), err)
		}
	}
	read, readFrom, err := g.brought(ctx, act, c, project, input)
	if err != nil {
		return nil, fault.Wrap(fmt.Sprintf("%s was not made: what it brings could not be read", c.Name), err)
	}
	taint, taintFrom, targets, err := g.taint(ctx, act, c, project, input, v, call.answer != 0 && !call.cut)
	if err != nil {
		return nil, fault.Wrap(fmt.Sprintf("%s was not made: the mark of its writer could not be read", c.Name), err)
	}
	if m := revision(c, input, taint, taintFrom); m != (docs.Mark{}) {
		l.revision = &m
	}
	lined := !c.Readable && call.journaled()
	l.key = keyOf(act, c, input, call.Key)
	if len(targets) > 0 {
		l.marks = func(ctx context.Context, q *db.Queries) error {
			for _, id := range targets {
				if err := q.MarkProjectUntrusted(ctx, db.MarkProjectUntrustedParams{Untrusted: taint, ReadFrom: taintFrom.String(), ID: id}); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if read == "" && !lined && l.key == nil {
		return l, nil
	}
	var refused error
	err = g.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if l.key != nil {
			kept, err := g.claim(ctx, q, *l.key)
			if fault.Refusal(err) != nil {
				refused = err
				return nil
			}
			if l.kept = kept; err != nil || kept != nil {
				return err
			}
		}
		if read != "" {
			if err := g.rows.MarkRead(ctx, q, act.ProcessID, read, readFrom); err != nil {
				return err
			}
		}
		if !lined {
			return nil
		}
		var err error
		if l.sent {
			l.id, refused = g.intend(ctx, q, act, c, project, input, call.answer)
			if l.id == 0 {
				return refused
			}
			return nil
		}
		l.id, err = q.LogToolCall(ctx, g.lineOf(act, project, c.Name, right, Making, params, ""))
		return err
	})
	if err != nil {
		return nil, fault.Wrap(fmt.Sprintf("%s was not made: its mark and its line in the journal could not be written", c.Name), err)
	}
	if refused != nil {
		return nil, refused
	}
	return l, nil
}

// after writes, in one Tx, the outcome of a call on its line or intent, or the line its command keeps, that it wrote,
// and the change shown to the owner; a failed Tx leaves the line making or started, which Recover makes unknown.
func (g *Gateway) after(ctx context.Context, call Call, act registry.Actor, c *registry.Command, project int64, right registry.Need, params string, l *line,
	out any, sent registry.Sent, print string, err error, change *db.AddFeedParams) {
	outcome, text := "done", ""
	if err != nil {
		outcome, text = "rejected", err.Error()
	}
	wrote := err == nil && writes(act, c)
	own := registry.ResultOf(out).Line
	lined := own != nil || call.journaled()
	if !lined && !wrote && change == nil && l.key == nil {
		return
	}
	terr := g.st.Tx(context.WithoutCancel(ctx), func(ctx context.Context, q *db.Queries) error {
		if wrote {
			if err := g.rows.MarkWrote(ctx, q, act.ProcessID); err != nil {
				return err
			}
		}
		if l.key != nil {
			if err := g.keepKey(ctx, q, *l.key, c, out, l.sent && sent.Reached == registry.Lost, err); err != nil {
				return err
			}
		}
		switch {
		case !lined:
		case l.sent && l.id != 0:
			if err := g.settle(ctx, q, l.id, sent, err, print); err != nil {
				return err
			}
		case own != nil:
			// The line before wrote is gone when the call took its project along.
			if l.id != 0 {
				n, err := q.TakeToolCall(ctx, db.TakeToolCallParams{ProjectID: store.ID(own.Project), Need: own.Need.Right, Subject: own.Need.Subject,
					Params: own.Params, Outcome: outcome, Error: text, ID: l.id})
				if err != nil || n == 1 {
					return err
				}
			}
			if _, err := q.LogToolCall(ctx, g.lineOf(act, own.Project, c.Name, own.Need, outcome, own.Params, text)); err != nil {
				return err
			}
		case l.id != 0:
			if _, err := q.FinishToolCall(ctx, db.FinishToolCallParams{Outcome: outcome, Error: text, ID: l.id}); err != nil {
				return err
			}
		default:
			if _, err := q.LogToolCall(ctx, g.lineOf(act, project, c.Name, right, outcome, params, text)); err != nil {
				return err
			}
		}
		if change != nil {
			return store.AddChange(ctx, q, *change)
		}
		return nil
	})
	if terr != nil {
		slog.Error("the outcome of a call", "command", c.Name, "err", terr)
	}
}

// line is the line of a call in the journal: before writes it making, or started as the intent of a call that acts
// outside deck, and after its outcome, or the line its command keeps itself.
type line struct {
	id int64
	// sent marks the intent of a call that acts outside deck; key is the call's key, kept what a call of it gave.
	sent bool
	key  *db.TakeCallKeyParams
	kept *registry.Result
	// marks writes the mark of the modules the call writes, with its first write.
	marks func(ctx context.Context, q *db.Queries) error
	// revision is the mark of the revisions of documents the call saves.
	revision *docs.Mark
	// numbers marks a process's call let through unveiled as a write of numbers, booleans and enumerations.
	numbers bool
}

// Making is the outcome of the line of a call deck is making; an intent to act outside deck makes it started.
const Making = "making"
