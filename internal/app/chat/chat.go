// Package chat is the chat of the owner with the master: topics, messages, the reply turns of the master and the
// memory its agents get.
package chat

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"deck2/internal/access"
	"deck2/internal/ask"
	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

const (
	roleOwner  = "owner"
	roleMaster = "master"
	// FileOwner is the owner kind of a file attached to a message.
	FileOwner = "chat_message"
	// retellTail is how many messages after the summary a new session gets word for word.
	retellTail = 30
	// summaryDue is how many messages since the summary make deck ask the master to update it.
	summaryDue = 20
)

// Service keeps the chat; the owner's messages and choices are in the base, in memory only what a restart may lose,
// each such field saying what a restart does to it.
type Service struct {
	St *store.Store
	// Emit tells deck's observers of a change no write of the store tells.
	Emit   func(events.Event)
	Asks   *ask.Broker
	Runner *process.Runner
	For    func(ctx context.Context, projectID int64, cmd *manifest.Command) (provider.Provider, error)
	// Named is a provider by name; Fits the providers a command may start on now.
	Named func(ctx context.Context, projectID int64, name string) (provider.Provider, error)
	Fits  func(ctx context.Context, projectID int64, cmd *manifest.Command) []string
	// Able are the providers that have what a command requires, the models a topic may keep.
	Able func(ctx context.Context, p db.Project, cmd *manifest.Command) []string
	// Facts say each model in short in a language, the words naming it for its mark, the group of its provider,
	// whether it is paid by its price in deck's settings and its label, by the name of its account.
	Facts func(ctx context.Context, workspace int64, lang string) func(model string) (note, logo, group string, paid bool, label string)
	// Go runs work beside the calls unless deck stops; the replies it leaves go at the next tick.
	Go func(func(context.Context)) bool
	// Lookup is a command by name.
	Lookup func(ctx context.Context, workspace int64, name string) (*registry.Command, error)
	// Sign is the field deck signs on a button of command it draws (registry.SignAllows).
	Sign func(command, calls string) string
	// Decisions are what processes wait for the owner to decide but their questions, each with its buttons.
	Decisions func(ctx context.Context, act registry.Actor, processes []int64, lang string) (any, error)
	// ConfirmTTL is deck's own term of a question a process shows in a topic when the owner set no confirm_hours.
	ConfirmTTL time.Duration

	mu sync.Mutex
	// queue runs the replies of a topic one at a time; a restart ends them, and the tick pumps the topics again.
	queue chatQueue
	// unstarted is why the reply of a topic did not start and when the tick tries again; after a restart the first
	// tick tries at once and the reason shows again if it fails.
	unstarted map[int64]unstarted
	// start keeps a reply starting apart from a topic or message being deleted, and the notes of deck a reply is told
	// from the reply of another topic.
	start sync.Mutex
}

// Hook keeps the master's replies in their topics.
func (s *Service) Hook() process.Hook { return replies{s: s} }

// summaryName is the document of project master with the summary of a topic.
func summaryName(topic int64) string { return fmt.Sprintf("topics/%d/summary.md", topic) }

// maxChatText is the longest message the owner sends in one go.
const maxChatText = 20000

// ownTopic is a topic of the actor's workspace.
func (s *Service) ownTopic(ctx context.Context, q *db.Queries, act registry.Actor, id int64) (db.ChatTopic, error) {
	t, err := q.GetTopic(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && t.WorkspaceID != act.Workspace {
		return t, registry.NotFound("no chat topic %d", id)
	}
	return t, err
}

// topicTitle is the first line of the first message, cut short.
func topicTitle(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) > 60 {
		line = string([]rune(line)[:60]) + "…"
	}
	return line
}

type chatSendIn struct {
	Text   string   `type:"text" desc:"The message"`
	Topic  int64    `opt:"" desc:"Chat topic; a new topic when omitted"`
	Screen string   `type:"json" opt:"" desc:"The screen the owner is on, as JSON: project, screen, record, process, tab"`
	Files  []string `type:"file[]" opt:"" desc:"Uploads of project master the owner attaches; the turn that takes the message gets copies"`
	Model  string   `opt:"" desc:"The model the replies of the topic go on from now; the master's model when omitted on a new topic"`
	Quote  string   `type:"json" opt:"" desc:"The message of the topic this one replies to, as JSON: message, its id, and text, the part of its text quoted, the whole when omitted"`
}

func (s *Service) chatSend(ctx context.Context, act registry.Actor, in chatSendIn) (any, error) {
	text := strings.TrimSpace(in.Text)
	switch {
	case text == "":
		return nil, registry.Invalid("the message is empty")
	case len(text) > maxChatText:
		return nil, registry.Invalid("a message is at most %d bytes", maxChatText)
	}
	var it screenContext
	if strings.TrimSpace(in.Screen) != "" {
		if err := json.Unmarshal([]byte(in.Screen), &it); err != nil {
			return nil, registry.Invalid("screen is a JSON object: %v", err)
		}
	}
	it.Files, it.Quote = nil, nil
	if strings.TrimSpace(in.Quote) != "" {
		var q quoted
		if err := json.Unmarshal([]byte(in.Quote), &q); err != nil || q.Message == 0 {
			return nil, registry.Invalid("quote is a JSON object with the id of a message of the topic as message")
		}
		q.Role, q.Text = "", strings.TrimSpace(q.Text)
		if len(q.Text) > maxChatText {
			return nil, registry.Invalid("a quote is at most %d bytes", maxChatText)
		}
		it.Quote = &q
	}
	for _, f := range in.Files {
		id, err := strconv.ParseInt(f, 10, 64)
		if err != nil {
			return nil, registry.Invalid("a file is the id of an upload: %q", f)
		}
		it.Files = append(it.Files, id)
	}
	master, err := access.Master(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	if in.Model != "" {
		if err := s.topicModel(ctx, master, in.Model); err != nil {
			return nil, err
		}
	}
	var msg db.ChatMessage
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		var t db.ChatTopic
		var err error
		if it.Ask != 0 {
			if err := openAsk(ctx, q, act, it.Ask); err != nil {
				return err
			}
		}
		if in.Topic != 0 {
			if t, err = s.ownTopic(ctx, q, act, in.Topic); err != nil {
				return err
			}
		} else if t, err = q.CreateTopic(ctx, db.CreateTopicParams{WorkspaceID: act.Workspace, Title: topicTitle(text)}); err != nil {
			return err
		}
		if it.Quote != nil {
			if err := quotes(ctx, q, t.ID, it.Quote); err != nil {
				return err
			}
		}
		screen := ""
		if b, _ := json.Marshal(it); string(b) != "{}" {
			screen = string(b)
		}
		if in.Model != "" && in.Model != t.Model {
			if err := q.SetTopicModel(ctx, db.SetTopicModelParams{Model: in.Model, ID: t.ID}); err != nil {
				return err
			}
		}
		if msg, err = q.AddMessage(ctx, db.AddMessageParams{CreatedAt: store.Time(s.St.Now()), TopicID: t.ID, Role: roleOwner, Text: text, Context: screen, Device: act.Device}); err != nil {
			return err
		}
		// The owner answered in words: the options and forms of the topic wait for them no more.
		if err := q.DismissTopicQuestions(ctx, t.ID); err != nil {
			return err
		}
		for _, id := range it.Files {
			n, err := q.BindFile(ctx, db.BindFileParams{OwnerKind: FileOwner, OwnerID: msg.ID, ID: id, ProjectID: master.ID, FromKind: "upload", FromID: 0})
			if err != nil {
				return err
			}
			if n == 0 {
				return registry.NotFound("no upload %d of project master", id)
			}
		}
		return q.TouchTopic(ctx, db.TouchTopicParams{Now: store.Time(s.St.Now()), ID: t.ID})
	})
	if err != nil {
		return nil, err
	}
	return s.sent(ctx, msg), nil
}

// sent wakes the master for a message of the owner and says where it went.
func (s *Service) sent(ctx context.Context, msg db.ChatMessage) map[string]any {
	s.pump(context.WithoutCancel(ctx), msg.TopicID)
	out := map[string]any{"topic": msg.TopicID, "message": msg.ID}
	if m, err := s.St.Q.GetMessage(ctx, msg.ID); err == nil && m.ProcessID != 0 {
		out["process"] = m.ProcessID
	}
	return out
}

// topicModel refuses a model the master's replies cannot run on.
func (s *Service) topicModel(ctx context.Context, master db.Project, model string) error {
	cmd, err := s.replyCommand(ctx, master.ID)
	if err != nil {
		return err
	}
	if able := s.Able(ctx, master, cmd); !slices.Contains(able, model) {
		return registry.Invalid("the master's replies do not run on %q; one of: %s", model, strings.Join(able, ", "))
	}
	return nil
}

type chatTopicModelSetIn struct {
	Topic int64  `desc:"Chat topic"`
	Model string `opt:"" desc:"The model its replies go on from the next one; the master's model when empty"`
}

// chatTopicModel sets the model a topic keeps; a reply going on keeps its own.
func (s *Service) chatTopicModel(ctx context.Context, act registry.Actor, in chatTopicModelSetIn) (any, error) {
	master, err := access.Master(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	if in.Model != "" {
		if err := s.topicModel(ctx, master, in.Model); err != nil {
			return nil, err
		}
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if _, err := s.ownTopic(ctx, q, act, in.Topic); err != nil {
			return err
		}
		return q.SetTopicModel(ctx, db.SetTopicModelParams{Model: in.Model, ID: in.Topic})
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"topic": in.Topic, "model": in.Model}, nil
}

type chatTopicArchiveIn struct {
	Topic    int64 `desc:"Chat topic"`
	Archived bool  `desc:"Archive when true, bring back when false"`
}

func (s *Service) chatTopicArchive(ctx context.Context, act registry.Actor, in chatTopicArchiveIn) (any, error) {
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if _, err := s.ownTopic(ctx, q, act, in.Topic); err != nil {
			return err
		}
		_, err := q.ArchiveTopic(ctx, db.ArchiveTopicParams{Archived: store.Bool(in.Archived), ID: in.Topic})
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"topic": in.Topic, "archived": in.Archived}, nil
}

type chatTopicDeleteIn struct {
	Topic int64 `desc:"Chat topic"`
}

func (s *Service) chatTopicDelete(ctx context.Context, act registry.Actor, in chatTopicDeleteIn) (any, error) {
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if _, err := s.ownTopic(ctx, q, act, in.Topic); err != nil {
			return err
		}
		if err := q.DismissTopicQuestions(ctx, in.Topic); err != nil {
			return err
		}
		_, err := q.DeleteTopic(ctx, db.DeleteTopicParams{DeletedAt: store.At(s.St.Now()), ID: in.Topic})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.start.Lock()
	p, err := s.St.Q.OpenTopicProcess(ctx, in.Topic)
	s.start.Unlock()
	if err == nil {
		_ = s.Runner.Cancel(ctx, p.ID, "deck: the owner deleted the chat topic", act.Kind == registry.Owner)
	}
	return map[string]any{"topic": in.Topic, "deleted": true}, nil
}

type chatMessageDeleteIn struct {
	Message int64 `desc:"Id of the owner's message the master has not taken yet"`
}

// chatMessageDelete deletes a message of the owner with its files while no turn of the master has it.
func (s *Service) chatMessageDelete(ctx context.Context, act registry.Actor, in chatMessageDeleteIn) (any, error) {
	s.start.Lock()
	defer s.start.Unlock()
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		m, err := q.GetMessage(ctx, in.Message)
		if errors.Is(err, sql.ErrNoRows) {
			return registry.NotFound("no message %d", in.Message)
		}
		if err != nil {
			return err
		}
		if _, err := s.ownTopic(ctx, q, act, m.TopicID); err != nil {
			return registry.NotFound("no message %d", in.Message)
		}
		switch {
		case m.Role != roleOwner:
			return registry.Refuse("only a message of the owner can be deleted")
		case m.ProcessID != 0:
			return registry.Conflict("the master's turn #%d has taken this message; it stays", m.ProcessID)
		}
		if n, err := q.DeleteWaitingMessage(ctx, m.ID); err != nil || n == 0 {
			return cmp.Or(err, registry.Conflict("the master has taken this message; it stays"))
		}
		if err := q.DropIdleTopicAgain(ctx, m.TopicID); err != nil {
			return err
		}
		return q.DeleteFilesOf(ctx, db.DeleteFilesOfParams{OwnerKind: FileOwner, OwnerID: m.ID})
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// explainText is the owner's message an Explain button sends; Today's says the same.
const explainText = "Explain this request: what changes, why, which rights and what I risk."

// openAsk refuses a request of another workspace or one no longer waiting.
func openAsk(ctx context.Context, q *db.Queries, act registry.Actor, id int64) error {
	a, err := q.GetAsk(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && a.WorkspaceID != act.Workspace:
		return registry.NotFound("no request %d", id)
	case err != nil:
		return err
	case a.State != ask.StateOpen:
		return registry.Conflict("request %d waits no more", id)
	}
	return nil
}

// explainButton opens a topic of the master holding the request. spec: GATE-039
func explainButton(id int64, tr func(string) string) *manifest.Press {
	p := manifest.Call("", registry.Deck("chat_send"), map[string]any{"text": tr(explainText), "screen": fmt.Sprintf(`{"ask": %d}`, id)})
	p.Label, p.Icon, p.Chat = tr("Explain"), "message-question", true
	return p
}

// explained are the requests the owner pressed Explain on in a topic.
func (s *Service) explained(ctx context.Context, topic int64) []int64 {
	ms, _ := s.St.Q.ListMessages(ctx, db.ListMessagesParams{TopicID: topic})
	var out []int64
	for _, m := range ms {
		var c screenContext
		if m.Role == roleOwner && m.Context != "" && json.Unmarshal([]byte(m.Context), &c) == nil && c.Ask != 0 && !slices.Contains(out, c.Ask) {
			out = append(out, c.Ask)
		}
	}
	return out
}

// decisions are what the processes wait for the owner to decide, as rows the chat may add to.
func (s *Service) decisions(ctx context.Context, act registry.Actor, processes []int64, lang string) ([]map[string]any, error) {
	v, err := s.Decisions(ctx, act, processes, lang)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	return rows, json.Unmarshal(b, &rows)
}

// topicAsks are the cards of a topic: what its turn waits for and the requests the owner pressed Explain on in it while
// they wait; any other request card has an Explain. spec: GATE-039
func (s *Service) topicAsks(ctx context.Context, act registry.Actor, topic int64, turn []int64, lang string) ([]map[string]any, error) {
	ids := s.explained(ctx, topic)
	procs := slices.Clone(turn)
	for _, id := range ids {
		if a, err := s.St.Q.GetAsk(ctx, id); err == nil {
			procs = append(procs, a.ProcessID.Int64)
		}
	}
	if len(procs) == 0 {
		return []map[string]any{}, nil
	}
	rows, err := s.decisions(ctx, act, procs, lang)
	if err != nil {
		return nil, err
	}
	tr := s.words(lang)
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		id, _ := r["id"].(float64)
		p, _ := r["process"].(float64)
		here := slices.Contains(ids, int64(id))
		if !here && (p == 0 || !slices.Contains(turn, int64(p))) {
			continue
		}
		if acts, _ := r["actions"].([]any); !here && r["kind"] == ask.KindCall && r["expired"] != true && len(acts) > 0 {
			// Explain goes before later, which stays last.
			n := len(acts) - 1
			r["actions"] = append(acts[:n:n], explainButton(int64(id), tr), acts[n])
		}
		out = append(out, r)
	}
	return out, nil
}

// brief is the request the owner pressed Explain on, as the master's turn reads it: deck's words of it, what the
// module said through untrusted. spec: GATE-039
func (s *Service) brief(ctx context.Context, t db.ChatTopic, id int64, lang string) process.Text {
	a, err := s.St.Q.GetAsk(ctx, id)
	if err != nil || a.WorkspaceID != t.WorkspaceID {
		return process.Text{}
	}
	var r map[string]any
	rows, _ := s.decisions(ctx, registry.MasterIn(t.WorkspaceID), []int64{a.ProcessID.Int64}, lang)
	for _, row := range rows {
		if n, _ := row["id"].(float64); int64(n) == id {
			r = row
		}
	}
	str := func(k string) string { v, _ := r[k].(string); return v }
	lines := []string{fmt.Sprintf("deck: the owner pressed Explain on request %d, a %s; its card with its buttons is in this topic.", id, a.Kind)}
	if r == nil {
		lines = append(lines, untrusted.Block("The request", a.Text))
		return process.Text{Body: strings.Join(lines, "\n"), From: noteOf(a)}
	}
	for _, f := range []struct{ label, v string }{{"Module", cmp.Or(str("module"), str("project"))}, {"Asked by", str("who")},
		{"What", cmp.Or(str("headline"), str("what"))}} {
		if f.v != "" {
			lines = append(lines, f.label+": "+untrusted.Line(f.v, 200))
		}
	}
	if f, err := ask.Decode[gateway.Frozen](a.Payload); err == nil {
		if says := gateway.NeedsSay(f.Needs(), f.Shown); len(says) > 0 {
			lines = append(lines, "The rights a yes touches: "+untrusted.Line(strings.Join(says, "; "), 500))
		}
	}
	if w := str("waits"); w != "" {
		lines = append(lines, "Why it waits for the owner: "+untrusted.Line(w, 300))
	}
	for _, f := range []struct{ label, text string }{
		{"Why the module asks, in its own words", str("why")},
		{"What a yes changes", strings.TrimSpace(str("change") + "\n" + str("diff"))},
		{"Where its text from outside came from", str("read")},
	} {
		if f.text != "" {
			lines = append(lines, untrusted.Block(f.label, untrusted.Cut(f.text, 4000)))
		}
	}
	return process.Text{Body: strings.Join(lines, "\n"), From: noteOf(a)}
}

// explains is the brief of the request a message of the owner was sent to explain; empty for any other.
func (s *Service) explains(ctx context.Context, t db.ChatTopic, m db.ChatMessage) process.Text {
	var c screenContext
	if m.Context == "" || json.Unmarshal([]byte(m.Context), &c) != nil || c.Ask == 0 {
		return process.Text{}
	}
	return s.brief(ctx, t, c.Ask, s.Lang(ctx, t.WorkspaceID, t.ID))
}

// noteOf is the process a request quotes, whose mark its brief carries.
func noteOf(a db.Ask) []process.Source {
	if !a.ProcessID.Valid {
		return nil
	}
	return []process.Source{process.NoteOf(a.ProcessID.Int64)}
}

// Commands are the commands of the chat.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.chatCommands(), s.viewsCommands(), s.cutCommands())
}

func (s *Service) chatCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("chat_send", "Tell the master",
			"Sends the owner's message to the master in a chat topic, a new one when none is given; the master's reply comes into the same topic.",
			registry.OwnerOnly, s.chatSend).Stays(),
		registry.Def("chat_topic_archive", "Archive topic",
			"Archives a chat topic or brings it back; a new message brings it back too.",
			registry.OwnerOnly, s.chatTopicArchive).Stays(),
		registry.Def("chat_message_delete", "Delete message",
			"Deletes a message of the owner with its files while the master has not taken it; a message a turn took stays.",
			registry.OwnerOnly, s.chatMessageDelete).Stays(),
		registry.Def("chat_topic_model_set", "Pick the model of a topic",
			"Sets the model the master's replies in a chat topic go on from the next one; empty brings back the master's own model.",
			registry.OwnerOnly, s.chatTopicModel).Stays(),
		registry.Def("chat_block_show", "Show a block in the chat",
			"Shows the owner one block in the topic this reply answers: options to pick, a form to fill (a number with minimum and maximum slides, its examples the marks), a table, a chart or a card, its data in place; the final text of the turn goes over it. Options and a form are a question that waits for the owner in the topic and among what waits for them; the answer, given in either, comes as the next message of the topic.",
			registry.OwnerSide, s.chatBlockShow).Brings(registry.FromDeck).Stays(),
		registry.Def("chat_topic_lang_set", "Mark the language of a topic",
			"Marks the language the owner wrote the latest message of the topic this reply answers in, when it is not the one deck gave: what comes of the topic, replies, works, requests and their words, is in it from now on.",
			registry.OwnerSide, s.chatTopicLang).Brings(registry.FromDeck).Stays(),
		registry.Def("chat_topic_delete", "Delete topic",
			"Deletes a chat topic with its messages and stops its reply if one is going.",
			registry.OwnerOnly, s.chatTopicDelete).Stays(),
	}
}
