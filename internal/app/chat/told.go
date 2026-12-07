package chat

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/ask"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// roleDeck is a message deck writes itself: how a work started from the topic ended or what it waits for.
const roleDeck = "deck"

// toldState is what a message of deck keeps in its context: the state of the work it tells of, why it failed, the
// ask it waits for and the run it tells of.
type toldState struct {
	State     string `json:"state"`
	ErrorType string `json:"error_type,omitempty"`
	Ask       int64  `json:"ask,omitempty"`
	Run       string `json:"run,omitempty"`
}

// workTopic is the topic a process of the built-in master other than a reply was started from, or 0; only the
// master's topic is a topic of the chat.
func (s *Service) workTopic(ctx context.Context, p db.Process) (int64, int64, error) {
	topic, err := topicOf(p)
	if err != nil || topic == 0 {
		return 0, 0, nil
	}
	if reply, err := s.replyIn(ctx, p); err != nil || reply != 0 {
		return 0, 0, err
	}
	proj, err := s.St.Q.GetProject(ctx, p.ProjectID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && proj.Builtin == 0 {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	t, err := s.St.Q.GetTopic(ctx, topic)
	if errors.Is(err, sql.ErrNoRows) || err == nil && t.WorkspaceID != proj.WorkspaceID {
		return 0, 0, nil
	}
	return t.ID, proj.WorkspaceID, err
}

// tell keeps one message of deck a work in its topic, told again in place as it waits and ends, its result whole; the
// work's own notes are read at its end, so the owner is not called twice for one thing. spec: MST-029, DMST-024
func (s *Service) tell(ctx context.Context, p db.Process) error {
	topic, ws, err := s.workTopic(ctx, p)
	if err != nil || topic == 0 {
		return err
	}
	text, it := p.Result, toldState{State: p.State, ErrorType: p.ErrorType, Run: runOf(p)}
	switch {
	case !p.FinishedAt.Valid && !process.Waits(p, process.WaitAnswer):
		return nil
	case p.State == process.StateError || p.State == process.StateInterrupted:
		text = p.Error
		if fs, err := s.St.Q.ListFollowers(ctx, store.ID(p.ID)); err == nil && len(fs) > 0 {
			next := fs[len(fs)-1]
			text = fmt.Sprintf("restarted as #%d on %s: %s", next.ID, next.Provider, p.Error)
		}
	case !p.FinishedAt.Valid:
		asks, _ := s.St.Q.ListOpenAsksOfProcess(ctx, p.ID)
		if len(asks) == 0 {
			return nil
		}
		last := slices.MaxFunc(asks, func(a, b db.Ask) int { return cmp.Compare(a.ID, b.ID) })
		text, it.Ask = "", last.ID
		if last.Kind == ask.KindQuestion || last.Kind == ask.KindCall && gateway.Holds(last.Payload) {
			text = untrusted.Cut(last.Text, 500)
		} else if why, _ := ask.Decode[struct{ Reason string }](last.Payload); why.Reason != "" {
			// A request says why its caller asks.
			text = untrusted.Cut(why.Reason, 500)
		}
	}
	state, _ := json.Marshal(it)
	text, key, now := strings.TrimSpace(text), workKey(p), store.Time(s.St.Now())
	return s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		// A hook that heard an older row tells nothing: the hook of the row's later change tells it.
		cur, err := q.GetProcess(ctx, p.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil || cur.State != p.State || runOf(cur) != runOf(p) || cur.FinishedAt.Valid != p.FinishedAt.Valid {
			return err
		}
		m, err := q.FindMessageByKey(ctx, db.FindMessageByKeyParams{WorkspaceID: ws, RetryKey: key})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if _, err := q.AddMessage(ctx, db.AddMessageParams{CreatedAt: now, TopicID: topic, Role: roleDeck,
				Text: text, Context: string(state), ProcessID: p.ID, RetryKey: key}); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			n, err := q.RetellMessage(ctx, db.RetellMessageParams{Text: text, Context: string(state), At: now, ID: m.ID})
			if err != nil || n == 0 {
				return err
			}
			if err := q.UnseeChat(ctx, db.UnseeChatParams{Below: m.ID - 1, TopicID: m.TopicID}); err != nil {
				return err
			}
			topic = m.TopicID
		}
		if err := q.TouchTopic(ctx, db.TouchTopicParams{Now: now, ID: topic}); err != nil {
			return err
		}
		if !p.FinishedAt.Valid {
			return nil
		}
		return q.ReadNotesOfProcess(ctx, db.ReadNotesOfProcessParams{ProcessID: store.ID(p.ID), Now: now})
	})
}

// stillAsks says the ask a message of a waiting work told of is still open.
func (s *Service) stillAsks(ctx context.Context, m db.ChatMessage, it toldState) bool {
	id := it.Ask
	if id == 0 {
		// A message an older deck wrote names its ask in its key.
		var process int64
		if _, err := fmt.Sscanf(m.RetryKey, "deck:%d:ask:%d", &process, &id); err != nil {
			return true
		}
	}
	a, err := s.St.Q.GetAsk(ctx, id)
	return err != nil || a.State == ask.StateOpen
}

// workKey is the key of the one message deck keeps of a work in its topic.
func workKey(p db.Process) string {
	return fmt.Sprintf("deck:%d:work", p.ID)
}

// runOf names the run of a work: its start, or the last time it went on.
func runOf(p db.Process) string {
	return cmp.Or(p.ReopenedAt.String, p.StartedAt)
}

// toldRun is the run a message of deck tells of; a message an older deck wrote names it in its key.
func toldRun(m db.ChatMessage, it toldState) string {
	if it.Run != "" {
		return it.Run
	}
	run, _ := strings.CutPrefix(m.RetryKey, fmt.Sprintf("deck:%d:end:", m.ProcessID))
	return run
}

// toldView is how a work started from the topic ended or what it waits for, in the owner's words.
type toldView struct {
	procView
	// Reason is why a failed work failed; Error is what deck wrote of it.
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`
	// Left is what a work that failed last left, with its undo; Go sends it on in its session.
	Left []undoView      `json:"left,omitempty"`
	Go   *manifest.Press `json:"go,omitempty"`
}

// told is the view of a message of deck: the state it was written at, the work it tells of and why that failed.
func (s *Service) told(ctx context.Context, m db.ChatMessage, ws map[string]string, tr func(string) string) *toldView {
	p, err := s.St.Q.GetProcess(ctx, m.ProcessID)
	if err != nil {
		return nil
	}
	var it toldState
	_ = json.Unmarshal([]byte(m.Context), &it)
	proj, _ := s.St.Q.GetProject(ctx, p.ProjectID)
	if !slices.Contains(process.Final, it.State) && !s.stillAsks(ctx, m, it) {
		// The owner answered what this message told the work waits for: it tells how the work stands now.
		at := p
		if slices.Contains(process.Final, p.State) {
			// The end is told only with its text, by the hook of the end.
			at.State, at.FinishedAt = process.StateRunning, sql.NullString{}
		}
		return &toldView{procView: procView{ID: p.ID, Project: proj.Name, Command: p.Command, State: at.State, Open: openProcess(p.ID, tr),
			Shown: process.Show(at, "", false, tr)}}
	}
	run := toldRun(m, it)
	live := slices.Contains(process.Final, it.State) && p.ReopenedAt.Valid && run != runOf(p) &&
		!slices.Contains(process.Final, p.State)
	if live {
		// The work went on after the end this message told: it tells how the work stands now until its next end.
		it = toldState{State: p.State}
	}
	at := p
	at.State = cmp.Or(it.State, p.State)
	question := ""
	if live {
		at.FinishedAt = sql.NullString{}
	} else if !slices.Contains(process.Final, at.State) {
		at.FinishedAt, question = sql.NullString{}, m.Text
	} else {
		at.FinishedAt = sql.NullString{String: cmp.Or(p.FinishedAt.String, m.CreatedAt), Valid: true}
	}
	v := &toldView{procView: procView{ID: p.ID, Project: proj.Name, Command: p.Command, State: at.State, Open: openProcess(p.ID, tr),
		Shown: process.Show(at, question, false, tr)}}
	if at.State == process.StateError || at.State == process.StateInterrupted {
		why := it.ErrorType
		if at.State == process.StateInterrupted {
			why = cmp.Or(why, fault.DeckRestart)
		}
		if why = fault.Said(why); why != "" {
			v.Reason = tr(why)
		}
		v.Error = m.Text
		if !(p.Kind == process.KindScript && slices.Contains(fault.ByScript, it.ErrorType)) {
			v.Error = manifest.TrText(ws, m.Text)
		}
		// Only the message of how the work stands now offers to go on.
		fs, _ := s.St.Q.ListFollowers(ctx, store.ID(p.ID))
		if run == runOf(p) && p.FinishedAt.Valid && p.State == at.State && len(fs) == 0 {
			v.Left = s.undos(ctx, p.ID)
			if p.Kind == process.KindAgent && p.SessionID != "" {
				v.Go = manifest.Call("continue", registry.Deck("process_rework"), map[string]any{"process": p.ID,
					registry.AllowsKey: s.Sign(registry.Deck("process_rework"), registry.NoCalls)})
				v.Go.Primary = true
			}
		}
	}
	return v
}

// openProcess is the button of a told work that opens its process, named so beside the work's own words.
func openProcess(id int64, tr func(string) string) *manifest.Press {
	b := manifest.Open("process", id)
	b.Label = tr("Open the process")
	return b
}
