package chat

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// cutView is what a broken or stopped reply left: why, its steps and last words, its calls, what of them the owner can
// undo, and the providers it can go again on for this reply only; a stopped one goes on on its own.
type cutView struct {
	Stopped bool              `json:"stopped,omitempty"`
	Reason  string            `json:"reason,omitempty"`
	Steps   int               `json:"steps"`
	Said    string            `json:"said,omitempty"`
	Did     []string          `json:"did"`
	Undo    []undoView        `json:"undo"`
	Retry   []*manifest.Press `json:"retry"`
}

// undoView is a change a broken reply left, with the button that takes it back.
type undoView struct {
	Text   string          `json:"text"`
	Action *manifest.Press `json:"action"`
}

// broke reports whether a reply ended without its answer: an error or an interruption, not a stop of the owner.
func broke(p db.Process) bool {
	return p.State == process.StateError || p.State == process.StateInterrupted
}

// stopped reports whether the owner stopped a reply.
func stopped(p db.Process) bool {
	return p.State == process.StateStopped && p.ErrorType == fault.Stopped
}

// cut is what a broken or stopped reply left and how it can go again; nil for one that ended by itself.
func (s *Service) cut(ctx context.Context, p db.Process, message int64, tr func(string) string) *cutView {
	if !broke(p) && !stopped(p) {
		return nil
	}
	tools, _ := s.Runner.Tail(p.ID, workLines, "tool")
	v := &cutView{Stopped: stopped(p), Steps: len(tools), Said: s.Runner.Said(p.ID), Did: s.Runner.Did(ctx, p.ID),
		Retry: []*manifest.Press{}}
	why := p.ErrorType
	if p.State == process.StateInterrupted {
		why = cmp.Or(why, fault.DeckRestart)
	}
	if why = fault.Said(why); why != "" && !v.Stopped {
		v.Reason = tr(why)
	}
	v.Undo = s.undos(ctx, p.ID)
	if v.Stopped {
		v.Retry = append(v.Retry, manifest.Call("continue", registry.Deck("chat_retry"), map[string]any{"message": message, "provider": p.Provider}))
		return v
	}
	for _, name := range s.others(ctx, p) {
		a := manifest.Call("retry", registry.Deck("chat_retry"), map[string]any{"message": message, "provider": name})
		a.Label = fmt.Sprintf(tr("Answer on %s"), name)
		v.Retry = append(v.Retry, a)
	}
	return v
}

// undos are what a process left that the owner can take back, each with its button.
func (s *Service) undos(ctx context.Context, processID int64) []undoView {
	out := []undoView{}
	left, err := process.LeftBy(ctx, s.St.Q, processID)
	if err != nil {
		slog.Error("what a process left", "process", processID, "err", err)
	}
	for _, l := range left {
		var a *manifest.Press
		switch {
		case l.Kind == process.LeftChange && l.Undo:
			a = manifest.Call("undo", registry.Deck("feed_undo"), map[string]any{"entry": l.ID})
		case l.Kind == process.LeftRecord:
			a = manifest.Call("delete", registry.Deck("record_delete"), map[string]any{"record": l.ID})
			a.Confirm, a.Parts = true, manifest.RecordParts
		case l.Kind == process.LeftFile:
			a = manifest.Call("delete", registry.Deck("file_delete"), map[string]any{"file": l.ID})
			a.Confirm = true
		default:
			continue
		}
		out = append(out, undoView{Text: l.Text, Action: a})
	}
	return out
}

// others are the providers the master's reply may go again on, but the one it broke on.
func (s *Service) others(ctx context.Context, p db.Process) []string {
	cmd, err := s.replyCommand(ctx, p.ProjectID)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(s.Fits(ctx, p.ProjectID, cmd), func(n string) bool { return n == p.Provider })
}

// replyCommand is the command of the master that answers the owner.
func (s *Service) replyCommand(ctx context.Context, masterID int64) (*manifest.Command, error) {
	p, err := s.St.Q.GetProject(ctx, masterID)
	if err != nil {
		return nil, err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return nil, err
	}
	if cmd := m.Command(m.EventCommand(manifest.OnMessage)); cmd != nil {
		return cmd, nil
	}
	return nil, registry.Invalid("project master has no trigger on %s", manifest.OnMessage)
}

type chatRetryIn struct {
	Message  int64  `desc:"Id of the owner's message whose reply broke off"`
	Provider string `desc:"Provider to answer on, for this reply only"`
}

// chatRetry answers the messages of a broken reply again on another provider; the topic keeps its own after it.
func (s *Service) chatRetry(ctx context.Context, act registry.Actor, in chatRetryIn) (any, error) {
	m, err := s.St.Q.GetMessage(ctx, in.Message)
	if errors.Is(err, sql.ErrNoRows) || err == nil && m.ProcessID == 0 {
		return nil, registry.NotFound("no reply of message %d", in.Message)
	}
	if err != nil {
		return nil, err
	}
	t, err := s.ownTopic(ctx, s.St.Q, act, m.TopicID)
	if err != nil {
		return nil, registry.NotFound("no message %d", in.Message)
	}
	p, err := s.St.Q.GetProcess(ctx, m.ProcessID)
	if err != nil {
		return nil, err
	}
	if mp, err := access.Master(ctx, s.St.Q, t.WorkspaceID); err != nil || mp.ID != p.ProjectID || !broke(p) && !stopped(p) {
		return nil, registry.Conflict("the reply of message %d did not break off and was not stopped", in.Message)
	}
	switch {
	case stopped(p) && in.Provider != p.Provider:
		return nil, registry.Invalid("a stopped reply goes on on its own provider %s", p.Provider)
	case broke(p) && !slices.Contains(s.others(ctx, p), in.Provider):
		return nil, registry.Invalid("%s is not another provider the master may answer on now", in.Provider)
	}
	note := s.Runner.HandOnNote(ctx, p, p.Provider, untrusted.Line(p.Error, 300))
	s.start.Lock()
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		n, err := q.ReleaseMessages(ctx, db.ReleaseMessagesParams{TopicID: t.ID, ProcessID: p.ID})
		if err == nil && n == 0 {
			return registry.Conflict("the messages of this reply went to another one already")
		}
		if err != nil {
			return err
		}
		// The next reply goes with the owner's choice even after a restart; the reply that takes the messages clears it.
		// The note comes from the reply it follows, whose mark the next reply takes as it starts.
		return q.SetTopicAgain(ctx, db.SetTopicAgainParams{Provider: in.Provider, Note: strings.TrimSpace(note.Body), Follows: p.ID, ID: t.ID})
	})
	s.start.Unlock()
	if err != nil {
		return nil, err
	}
	s.Go(func(context.Context) { s.pump(context.WithoutCancel(ctx), t.ID) })
	return map[string]any{"topic": t.ID, "provider": in.Provider}, nil
}

func (s *Service) cutCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("chat_retry", "Answer again on another provider",
			"Answers the messages of a reply that broke off once more, on another provider the master may use, for this reply only.",
			registry.OwnerOnly, s.chatRetry).Stays(),
	}
}
