package chat

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/words"
	"deck2/master"
)

// chatQueue runs the replies of a topic one at a time; a pump of a topic whose reply runs, even from a hook that
// reply set off, leaves the topic for the running loop.
type chatQueue struct {
	busy, due map[int64]bool
}

// pump starts the reply to the owner's messages of a topic that no reply took yet.
func (s *Service) pump(ctx context.Context, topic int64) {
	s.mu.Lock()
	if s.queue.due == nil {
		s.queue.busy, s.queue.due = map[int64]bool{}, map[int64]bool{}
	}
	s.queue.due[topic] = true
	if s.queue.busy[topic] {
		s.mu.Unlock()
		return
	}
	s.queue.busy[topic] = true
	for s.queue.due[topic] {
		delete(s.queue.due, topic)
		s.mu.Unlock()
		err := s.reply(ctx, topic)
		if err != nil && ctx.Err() == nil {
			slog.Error("chat reply", "topic", topic, "err", err)
		}
		s.unstart(topic, err, ctx.Err() == nil)
		s.mu.Lock()
	}
	delete(s.queue.busy, topic)
	s.mu.Unlock()
}

// unstarted is why the reply of a topic did not start, how many tries in a row did not, and when the tick tries again.
type unstarted struct {
	why   string
	tries int
	next  time.Time
}

// retryAfter is how long the tick waits to try a reply that did not start again: twice as long after each try, up to
// retryMost.
func retryAfter(tries int) time.Duration {
	return min(retryFirst<<min(tries-1, 10), retryMost)
}

const (
	retryFirst = 30 * time.Second
	retryMost  = 15 * time.Minute
)

// unstart keeps why the reply of a topic did not start, so its messages show it, and forgets it once one does.
func (s *Service) unstart(topic int64, err error, live bool) {
	s.mu.Lock()
	was := s.unstarted[topic].why
	switch {
	case err == nil:
		delete(s.unstarted, topic)
	case live:
		if s.unstarted == nil {
			s.unstarted = map[int64]unstarted{}
		}
		u := s.unstarted[topic]
		u.why, u.tries = err.Error(), u.tries+1
		u.next = s.St.Now().Add(retryAfter(u.tries))
		s.unstarted[topic] = u
	}
	now := s.unstarted[topic].why
	s.mu.Unlock()
	if t, err := s.St.Q.GetTopic(context.Background(), topic); was != now && err == nil {
		s.Emit(events.Event{Workspace: t.WorkspaceID, Topic: events.Chat})
	}
}

// PumpChats starts the replies to the owner's messages none took and no open reply will: those a stop of deck left
// and those whose reply did not start, once their time to try again came.
func (s *Service) PumpChats(ctx context.Context, now time.Time) {
	ids, err := s.St.Q.ListTopicsWithPending(ctx)
	if err != nil {
		slog.Error("chat topics with messages", "err", err)
		return
	}
	for _, id := range ids {
		s.mu.Lock()
		u, failed := s.unstarted[id]
		s.mu.Unlock()
		if failed && now.Before(u.next) {
			continue
		}
		// A reply that works, or waits for other than the owner, takes the messages by its hook as it closes or parks.
		if open, err := s.St.Q.OpenTopicProcess(ctx, id); err == nil && !process.Waits(open, process.WaitAnswer) {
			continue
		}
		s.pump(ctx, id)
	}
}

// reply hands the waiting messages of a topic to the master: into its parked reply, or a new reply process
// that resumes the topic's session of its provider or starts one with a retelling.
func (s *Service) reply(ctx context.Context, topicID int64) (err error) {
	s.start.Lock()
	defer s.start.Unlock()
	t, err := s.St.Q.GetTopic(ctx, topicID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	pending, err := s.St.Q.ListPendingMessages(ctx, topicID)
	if err != nil || len(pending) == 0 {
		return err
	}
	first, last := pending[0].ID, pending[len(pending)-1].ID
	files := attached(pending)
	notes, told := s.masterNotes(ctx, t.WorkspaceID)
	open, err := s.St.Q.OpenTopicProcess(ctx, topicID)
	if err == nil {
		// The reply goes on in the session of the topic, so what it is given carries the topic's words too.
		topic := s.topicWords(ctx, t, open.SessionID)
		given := ""
		if len(files) > 0 {
			if given, err = s.Runner.Give(ctx, open.ID, files); err != nil {
				return err
			}
		}
		if q := s.openQuestion(ctx, open.ID); q != 0 {
			texts := make([]string, 0, len(pending)+1)
			for _, m := range pending {
				texts = append(texts, strings.TrimSpace(m.Text))
			}
			if given != "" && s.Runner.Away(open.ID) {
				// A turn on a node gets the files with the next turn, after the one the answer goes on.
				if err := s.Runner.Remark(ctx, open.ID, process.Text{Body: "deck: the owner attached these to the answer of your question.\n" + given}); err != nil {
					return err
				}
				texts = append(texts, "deck: the files the owner attached come with your next turn.")
			} else if given != "" {
				texts = append(texts, given)
			}
			if err := s.Runner.Answer(ctx, open.ID, q, process.Text{Body: strings.Join(texts, "\n\n"), From: topic.From}); err == nil {
				return s.takeMessages(ctx, t, open.ID, open.SessionID, "", 0, last)
			}
		}
		if open.State == process.StateRunning {
			news, _, err := s.chatPrompt(ctx, t, pending, "", "", notes, false)
			if err != nil {
				return err
			}
			said := process.Join("\n", process.Text{Body: "deck: the owner wrote while you work."}, news, process.Text{Body: given}, topic)
			if s.Runner.Say(ctx, open.ID, said) == process.Refused {
				return err
			}
			return s.takeMessages(ctx, t, open.ID, open.SessionID, "", told, last)
		}
		if !process.Waits(open, process.WaitAnswer) {
			return nil
		}
		msg, sign, err := s.chatPrompt(ctx, t, pending, open.SessionID, open.Provider, notes, true)
		if err != nil {
			return err
		}
		if err := s.Runner.Remark(ctx, open.ID, process.Join("\n\n", msg, process.Text{Body: given}, topic)); err != nil {
			return err
		}
		return s.takeMessages(ctx, t, open.ID, open.SessionID, sign, told, last)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	p, err := access.Master(ctx, s.St.Q, t.WorkspaceID)
	if err != nil {
		return err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return err
	}
	reply := m.EventCommand(manifest.OnMessage)
	cmd := m.Command(reply)
	if cmd == nil {
		return registry.Invalid("project master has no trigger on %s", manifest.OnMessage)
	}
	// The owner's choice for a reply that broke off (chat_retry) goes first, then the model of the topic; a start it
	// fails, but for a stop of deck, drops it, so the next try goes on the topic's own.
	if t.AgainProvider != "" {
		defer func() {
			if err != nil && ctx.Err() == nil {
				s.dropAgain(t)
			}
		}()
	}
	provider := cmp.Or(t.AgainProvider, t.Model)
	if provider != "" && !slices.Contains(s.Able(ctx, p, cmd), provider) {
		return fmt.Errorf("the model %s of this topic does not run the master's replies now; pick another one at the top of the chat", provider)
	}
	pv, err := s.For(ctx, p.ID, cmd)
	if provider != "" {
		pv, err = s.Named(ctx, p.ID, provider)
	}
	if err != nil {
		return err
	}
	o := process.Origin{Session: uuid.NewString(), Files: files, Owners: true, Provider: provider, Follows: t.AgainFollows}
	sign := ""
	sess, err := s.St.Q.GetChatSession(ctx, db.GetChatSessionParams{TopicID: topicID, Provider: pv.Name()})
	switch {
	case err == nil:
		o.Session, o.Resume = sess.SessionID, true
		msg, now, err := s.chatPrompt(ctx, t, pending, sess.SessionID, pv.Name(), notes, true)
		if err != nil {
			return err
		}
		sign, o.Message = now, process.Join("\n\n", process.Text{Body: t.AgainNote}, msg)
	case errors.Is(err, sql.ErrNoRows):
		// A new session is told everything before the first waiting message, and the memory of now.
		if _, _, sign, err = s.masterMemory(ctx, p, topicID, nil, false); err != nil {
			return err
		}
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return q.SetChatSession(ctx, db.SetChatSessionParams{TopicID: topicID, Provider: pv.Name(), SessionID: o.Session,
				Seen: first - 1, Memory: sign})
		})
		if err != nil {
			return err
		}
	default:
		return err
	}
	retell, err := s.retelling(ctx, t, first)
	if err != nil {
		return err
	}
	if o.Resume {
		// A session that goes on keeps the marks of what it read; a new one only those of what it is retold.
		retell.From = append(retell.From, s.topicWords(ctx, t, o.Session).From...)
	}
	news, _, err := s.chatPrompt(ctx, t, pending, "", "", notes, false)
	if err != nil {
		return err
	}
	o.Note = process.Join("\n\n", retell, process.Text{Body: t.AgainNote}, news)
	id, err := s.Runner.Start(ctx, p.ID, m, reply, map[string]any{"topic": topicID}, o)
	if err != nil {
		if id != 0 {
			// The failed reply takes the messages, so its error shows and the topic does not start again.
			_ = s.takeMessages(ctx, t, id, o.Session, sign, 0, last)
		}
		return err
	}
	return s.takeMessages(ctx, t, id, o.Session, sign, told, last)
}

// dropAgain forgets the choice of chat_retry of a topic.
func (s *Service) dropAgain(t db.ChatTopic) {
	err := s.St.Tx(context.Background(), func(ctx context.Context, q *db.Queries) error {
		return q.SetTopicAgain(ctx, db.SetTopicAgainParams{ID: t.ID})
	})
	if err != nil {
		slog.Error("drop the choice of a retry", "topic", t.ID, "err", err)
	}
}

// takeMessages gives the waiting messages up to through, and chat_retry's choice, to the reply process, keeps the sign
// of the memory its session was given, if any, and drops the notes of deck the turn was told, up to told.
func (s *Service) takeMessages(ctx context.Context, t db.ChatTopic, processID int64, session, sign string, told, through int64) error {
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if t.AgainProvider != "" {
			if err := q.SetTopicAgain(ctx, db.SetTopicAgainParams{ID: t.ID}); err != nil {
				return err
			}
		}
		if told > 0 {
			if err := q.DeleteMasterNotes(ctx, db.DeleteMasterNotesParams{WorkspaceID: t.WorkspaceID, Through: told}); err != nil {
				return err
			}
		}
		if err := q.TakeMessages(ctx, db.TakeMessagesParams{ProcessID: processID, TopicID: t.ID, Through: through}); err != nil || sign == "" {
			return err
		}
		return q.SetChatMemory(ctx, db.SetChatMemoryParams{Memory: sign, TopicID: t.ID, SessionID: session})
	})
	return err
}

// masterNotes are the notes deck tells the master on its next turn, one a line, from the processes they quote, and the
// last of them.
func (s *Service) masterNotes(ctx context.Context, workspace int64) (process.Text, int64) {
	rows, _ := s.St.Q.ListMasterNotes(ctx, workspace)
	lines := make([]string, 0, len(rows))
	last := int64(0)
	var from []process.Source
	for _, r := range rows {
		lines, last = append(lines, r.Text), r.ID
		if r.ProcessID.Valid {
			from = append(from, process.NoteOf(r.ProcessID.Int64))
		}
	}
	return process.Text{Body: strings.Join(lines, "\n"), From: from}, last
}

// chatPrompt is what a reply turn gets: on resume the messages its session missed and the memory when it changed, then
// the owner's new messages with their screens and where the summary of the topic is; and the sign of the memory given.
func (s *Service) chatPrompt(ctx context.Context, t db.ChatTopic, pending []db.ChatMessage, session, provider string, notes process.Text, resume bool) (process.Text, string, error) {
	type message struct{ Where, Quote, Text, Ask string }
	v := struct {
		MemoryChanged, Explains bool
		Memory, Retold, Missed  string
		Topic                   int64
		Pending                 []message
		Summarized              bool
		Summary                 string
		Revision, After, Grown  int64
		Notes                   string
		Projects, Open, Recent  string
		Language                string
	}{Topic: t.ID, Summary: summaryName(t.ID), Language: words.Name(s.gives(ctx, t.WorkspaceID, t.ID))}
	if notes.Body != "" {
		v.Notes = untrusted.Block("notes", notes.Body)
	}
	sign := ""
	given := notes.From
	if resume {
		sess, err := s.St.Q.GetChatSession(ctx, db.GetChatSessionParams{TopicID: t.ID, Provider: provider})
		if err == nil && sess.SessionID == session {
			mp, err := access.Master(ctx, s.St.Q, t.WorkspaceID)
			if err != nil {
				return process.Text{}, "", err
			}
			mem, _, now, err := s.masterMemory(ctx, mp, t.ID, nil, false)
			if err != nil {
				return process.Text{}, "", err
			}
			sign = now
			v.MemoryChanged, v.Memory = now != sess.Memory, mem.Body
			if v.MemoryChanged {
				given = append(given, mem.From...)
			}
			missed, err := s.St.Q.ListMessages(ctx, db.ListMessagesParams{TopicID: t.ID, After: sess.Seen})
			if err != nil {
				return process.Text{}, "", err
			}
			var lines []db.ChatMessage
			for _, m := range missed {
				if m.ID < pending[0].ID && !s.knows(ctx, m, session) {
					lines = append(lines, m)
				}
			}
			switch {
			case len(lines) > retellTail:
				retold, err := s.retelling(ctx, t, pending[0].ID)
				if err != nil {
					return process.Text{}, "", err
				}
				v.Retold, given = retold.Body, append(given, retold.From...)
			case len(lines) > 0:
				v.Missed = untrusted.Block("Messages new to you, oldest first; what deck and the master said is a quoted string", transcript(lines))
			}
		}
	}
	for _, m := range pending {
		b := s.explains(ctx, t, m)
		v.Pending, given = append(v.Pending, message{Where: screenText(m.Context), Quote: s.quoteText(ctx, m.Context), Text: strings.TrimSpace(m.Text), Ask: b.Body}), append(given, b.From...)
		v.Explains = v.Explains || b.Body != ""
	}
	sum, err := s.summary(ctx, t)
	if err != nil {
		return process.Text{}, "", err
	}
	grown, err := s.St.Q.CountMessagesAfter(ctx, db.CountMessagesAfterParams{TopicID: t.ID, Since: sum.CreatedAt})
	if err != nil {
		return process.Text{}, "", err
	}
	v.Summarized, v.Revision, v.After = sum.N > 0, sum.N, grown
	if grown >= summaryDue {
		v.Grown = grown
	}
	v.Projects, v.Open, v.Recent = s.projectIndex(ctx, t.WorkspaceID), s.openWork(ctx, t), s.recentTopics(ctx, t)
	return process.Text{Body: master.Text("turn", v), From: given}, sign, nil
}

// summary is the current revision of the summary of a topic; empty when the master wrote none.
func (s *Service) summary(ctx context.Context, t db.ChatTopic) (db.DocumentRevision, error) {
	p, err := access.Master(ctx, s.St.Q, t.WorkspaceID)
	if err != nil {
		return db.DocumentRevision{}, err
	}
	d, err := docs.Find(ctx, s.St.Q, docs.Ref{Scope: docs.ProjectScope(p), Name: summaryName(t.ID)})
	if errors.Is(err, sql.ErrNoRows) {
		return db.DocumentRevision{}, nil
	}
	if err != nil {
		return db.DocumentRevision{}, err
	}
	return docs.Revision(ctx, s.St.Q, d, 0)
}

// retelling is the start of a topic for a session that did not see it: the summary and the messages after it,
// at most retellTail, before the message before; marked by the summary's revision and the tail's processes. spec: GATE-018
func (s *Service) retelling(ctx context.Context, t db.ChatTopic, before int64) (process.Text, error) {
	sum, err := s.summary(ctx, t)
	if err != nil {
		return process.Text{}, err
	}
	since, text := sum.CreatedAt, sum.Text
	tail, err := s.St.Q.LastMessages(ctx, db.LastMessagesParams{TopicID: t.ID, Before: before, Lim: retellTail})
	if err != nil {
		return process.Text{}, err
	}
	var after []db.ChatMessage
	for _, m := range tail {
		if m.CreatedAt >= since {
			after = append(after, m)
		}
	}
	procs := s.topicProcesses(ctx, t)
	if strings.TrimSpace(text) == "" && len(after) == 0 && procs == "" {
		return process.Text{}, nil
	}
	v := struct{ Summary, After, Processes string }{Processes: procs}
	var from []process.Source
	if strings.TrimSpace(text) != "" {
		v.Summary = untrusted.Block("Summary of the topic", text)
		if m, err := access.Master(ctx, s.St.Q, t.WorkspaceID); err == nil {
			from = []process.Source{process.MemoryOf(m.ID, sum.ID)}
		}
	}
	for _, m := range after {
		if m.ProcessID == 0 {
			continue
		}
		if p, err := s.St.Q.GetProcess(ctx, m.ProcessID); err == nil && p.ReadUntrusted != "" {
			from = append(from, process.InTopic(t.ID, p.ID))
			break
		}
	}
	if len(after) > 0 {
		v.After = untrusted.Block("Messages after the summary, word for word, oldest first; what deck and the master said is a quoted string", transcript(after))
	}
	return process.Text{Body: master.Text("retelling", v), From: from}, nil
}

// topicMarked is the process whose untrusted text the words of a topic carry, and what it read; 0 when none did. With
// a session, only of what it took part in: the messages since its first and the processes its replies started.
func (s *Service) topicMarked(ctx context.Context, t db.ChatTopic, session string) (int64, string) {
	if session == "" {
		if r, err := s.St.Q.TopicRead(ctx, t.ID); err == nil {
			return r.ID, r.ReadUntrusted
		}
	} else if r, err := s.St.Q.SessionTopicRead(ctx, db.SessionTopicReadParams{Topic: t.ID, Session: session}); err == nil {
		return r.ID, r.ReadUntrusted
	}
	m, err := access.Master(ctx, s.St.Q, t.WorkspaceID)
	if err != nil {
		return 0, ""
	}
	rows, _ := s.St.Q.ListTopicProcesses(ctx, db.ListTopicProcessesParams{MasterID: m.ID, Topic: t.ID, Lim: topicLinks})
	for _, r := range rows {
		if r.Process.ReadUntrusted == "" {
			continue
		}
		if session != "" {
			if parent, err := s.St.Q.GetProcess(ctx, r.Process.ParentID.Int64); err != nil || parent.SessionID != session {
				continue
			}
		}
		return r.Process.ID, r.Process.ReadUntrusted
	}
	return 0, ""
}

// topicRead is where the untrusted text the words of a topic carry came from; empty when none.
func (s *Service) topicRead(ctx context.Context, t db.ChatTopic) string {
	if id, read := s.topicMarked(ctx, t, ""); id != 0 {
		return fmt.Sprintf("topic %d: process %d, which read %s", t.ID, id, read)
	}
	return ""
}

// topicWords is where the words of a topic a session of it took part in came from: the process whose untrusted text
// they carry.
func (s *Service) topicWords(ctx context.Context, t db.ChatTopic, session string) process.Text {
	id, _ := s.topicMarked(ctx, t, session)
	return process.Text{From: []process.Source{process.InTopic(t.ID, id)}}
}

// topicLinks is how many processes the replies of a topic started a session that did not see them is told of.
const topicLinks = 10

// topicProcesses are the processes the replies of a topic started, newest first, one a line.
func (s *Service) topicProcesses(ctx context.Context, t db.ChatTopic) string {
	m, err := access.Master(ctx, s.St.Q, t.WorkspaceID)
	if err != nil {
		return ""
	}
	rows, err := s.St.Q.ListTopicProcesses(ctx, db.ListTopicProcessesParams{MasterID: m.ID, Topic: t.ID, Lim: topicLinks})
	if err != nil || len(rows) == 0 {
		return ""
	}
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, process.Link(r.Process, r.Project+"."+r.Process.Command))
	}
	return untrusted.Block("Processes of the topic", strings.Join(lines, "\n"))
}

// toldNothing says what a message of deck without a text of its work told; a message tells of a wait only while its
// work waits for the owner.
func toldNothing(state string) string {
	if state == process.StateWaiting {
		return "waits for the owner's answer to its request"
	}
	return "no text"
}

// transcript retells messages a line each; only the owner's text stands as written, what deck and the master said is
// one quoted line, so no line of a work's result reads as the owner's; a turn told them is marked by their processes.
func transcript(ms []db.ChatMessage) string {
	var b strings.Builder
	for _, m := range ms {
		text := strings.TrimSpace(m.Text)
		if m.Role != roleOwner && text != "" {
			text = strconv.Quote(text)
		}
		if m.Role == roleDeck {
			var s toldState
			_ = json.Unmarshal([]byte(m.Context), &s)
			fmt.Fprintf(&b, "deck: process #%d %s: %s\n", m.ProcessID, s.State, cmp.Or(text, toldNothing(s.State)))
			continue
		}
		quote := ""
		if m.Role == roleOwner {
			quote = quoteLine(m.Context)
		}
		fmt.Fprintf(&b, "%s: %s%s%s\n", m.Role, quote, text, shownLine(m))
	}
	return b.String()
}

// attached are the files the owner attached to messages.
func attached(ms []db.ChatMessage) []int64 {
	var out []int64
	for _, m := range ms {
		var s screenContext
		if json.Unmarshal([]byte(m.Context), &s) == nil {
			out = append(out, s.Files...)
		}
	}
	return out
}

// knows reports whether a session already has a message: its own reply, or one of the owner a turn of it took and
// answered; what deck wrote meanwhile and what a failed turn took it has not.
func (s *Service) knows(ctx context.Context, m db.ChatMessage, session string) bool {
	if m.ProcessID == 0 {
		return false
	}
	p, err := s.St.Q.GetProcess(ctx, m.ProcessID)
	if err != nil || p.SessionID != session {
		return false
	}
	return m.Role == roleMaster || p.State == process.StateDone
}
