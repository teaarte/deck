package chat

import (
	"cmp"
	"context"
	"deck2/internal/events"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"deck2/internal/access"
	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/files"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

// chatLines is how many lines of the log of a running reply the chat shows.
const chatLines = 30

// topicView is a topic: its last message cut short, the module it is about and the reply still going.
type topicView struct {
	ID        int64      `json:"id"`
	Title     string     `json:"title"`
	Project   string     `json:"project,omitempty"`
	Archived  bool       `json:"archived"`
	UpdatedAt string     `json:"updated_at"`
	Last      string     `json:"last,omitempty"`
	Model     string     `json:"model,omitempty"`
	Reply     *replyView `json:"reply,omitempty"`
	// Tokens are those its replies and the work they started spent; RepliedOn the model of its last reply, Logo the
	// words of the mark of that model, else of its own or the master's.
	Tokens    int64  `json:"tokens"`
	RepliedOn string `json:"replied_on,omitempty"`
	Logo      string `json:"logo,omitempty"`
	// Busy is that its reply or a process a reply started has not ended, since Since; Waits that one waits for the
	// owner.
	Busy  bool   `json:"busy,omitempty"`
	Waits bool   `json:"waits,omitempty"`
	Since string `json:"since,omitempty"`
	// Read is the text from outside deck the words of the topic carry, where from: its replies are marked by it.
	Read string `json:"read,omitempty"`
	// Opens is what its open work holds open: the hosts of their boxes and the CLI whose login they run on.
	Opens *process.Opens `json:"opens,omitempty"`
}

// replyView is the process that answers a message, with its state and a button that opens it.
type replyView struct {
	Process  int64           `json:"process"`
	State    string          `json:"state"`
	Provider string          `json:"provider"`
	Error    string          `json:"error,omitempty"`
	Open     *manifest.Press `json:"open"`
	process.Shown
	// Cut is what a reply that broke off left, with its undo and the providers it can go again on.
	Cut *cutView `json:"cut,omitempty"`
}

type messageView struct {
	ID      int64           `json:"id"`
	Role    string          `json:"role"`
	Text    string          `json:"text"`
	Screen  json.RawMessage `json:"screen,omitempty"`
	Process int64           `json:"process,omitempty"`
	// Quote is the message of the topic, or the part of it, a message of the owner replies to. spec: MST-030
	Quote *quoteView `json:"quote,omitempty"`
	Reply *replyView `json:"reply,omitempty"`
	Files []fileView `json:"files,omitempty"`
	// Work is how the reply went, on the last message of the master of each reply.
	Work *workView `json:"work,omitempty"`
	// Told is how a work started from the topic went, on a message of deck.
	Told      *toldView `json:"told,omitempty"`
	CreatedAt string    `json:"created_at"`
	// Delete takes back a message of the owner no reply took yet.
	Delete *manifest.Press `json:"delete,omitempty"`
	// Block is the one block of the catalog a message of the master shows.
	Block *blockView `json:"block,omitempty"`
	// Answered are the questions the reply asked after a message of the owner, each with the answer. spec: SCR-007
	Answered []askedView `json:"answered,omitempty"`
}

// askedView is a question a reply asked in the chat and the owner's answer to it.
type askedView struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	At       string `json:"at"`
}

// fileView is a file of a message: one the owner attached, or one the reply and the processes it started made.
type fileView struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
	files.Seen
}

func viewFile(f db.File) fileView {
	return fileView{ID: f.ID, Name: f.Name, Type: f.Type, Size: f.Size, URL: files.At(f.ID), Seen: files.SeenOf(f)}
}

// made are the files a reply and the processes it started kept, in order.
func (s *Service) made(ctx context.Context, p db.Process) []fileView {
	var out []fileView
	fs, _ := s.St.Q.ListMadeFiles(ctx, p.ID)
	for _, f := range fs {
		out = append(out, viewFile(f))
	}
	return out
}

type questionView struct {
	Ask       int64            `json:"ask"`
	Text      string           `json:"text"`
	Questions []map[string]any `json:"questions"`
	Answer    *manifest.Press  `json:"answer"`
}

type turnView struct {
	Process  int64  `json:"process"`
	State    string `json:"state"`
	Provider string `json:"provider"`
	// Logo are the words naming the model of the turn for its mark.
	Logo      string           `json:"logo,omitempty"`
	StartedAt string           `json:"started_at,omitempty"`
	Lines     []map[string]any `json:"lines"`
	// Now is what the turn does now, written from its lines.
	Now       nowView         `json:"now"`
	Processes []procView      `json:"processes"`
	Stop      *manifest.Press `json:"stop"`
	Open      *manifest.Press `json:"open"`
	process.Shown
}

// chatView is the topic picked of the chat widget with its messages and buttons; a topic without messages suggests
// what to ask.
type chatView struct {
	Topic    *topicView      `json:"topic,omitempty"`
	Messages []messageView   `json:"messages"`
	Send     *manifest.Press `json:"send"`
	Archive  *manifest.Press `json:"archive,omitempty"`
	Delete   *manifest.Press `json:"delete,omitempty"`
	Choose   *manifest.Press `json:"choose,omitempty"`
	// Transcribe is the button that turns a recording of the owner, given as file, into text.
	Transcribe *manifest.Press `json:"transcribe"`
	// Suggest are what a new topic may ask of the module of the owner's screen.
	Suggest []suggestView `json:"suggest"`
	// Access says, on a topic without messages, that no model can answer yet, with the button that adds an account.
	Access *accessView `json:"access,omitempty"`
}

// accessView is the line that no model can answer yet and its buttons.
type accessView struct {
	Title   string            `json:"title"`
	Text    string            `json:"text,omitempty"`
	Actions []*manifest.Press `json:"actions"`
}

// topicsView are the topics of the chat widget, and the models the master's replies may go on with its own, which a
// topic without one takes.
type topicsView struct {
	Topics   []topicView `json:"topics"`
	Archived []topicView `json:"archived"`
	Models   []string    `json:"models"`
	Model    string      `json:"model,omitempty"`
	// Options are the models with their labels, by the names of their accounts; Model's first.
	Options []provider.Option `json:"options"`
	// Notes say each model in short, such as its price and speed; Logos are the words naming the model for its mark,
	// Groups the provider it stands under, whose mark is the provider's; Paid the models priced in deck's settings.
	Notes  map[string]string `json:"notes"`
	Logos  map[string]string `json:"logos"`
	Groups map[string]string `json:"groups"`
	Paid   map[string]bool   `json:"paid"`
}

// turnPart is the turn going on in the topic picked: its lines, the questions of its reply and what it and the
// processes it started wait for the owner to decide.
type turnPartView struct {
	Turn      *turnView      `json:"turn,omitempty"`
	Questions []questionView `json:"questions"`
	Asks      any            `json:"asks"`
	// Running is the work the replies of the topic started that goes on, Recent what of it ended within the hour.
	Running []runningView `json:"running"`
	Recent  []runningView `json:"recent"`
}

// suggestView is a command of a module as a text to put in the field.
type suggestView struct {
	Icon string `json:"icon"`
	Text string `json:"text"`
}

func viewReply(p db.Process, tr func(string) string) *replyView {
	return &replyView{Process: p.ID, State: p.State, Provider: p.Provider, Error: untrusted.Cut(p.Error, 500), Open: manifest.Open("process", p.ID),
		Shown: process.Show(p, "", false, tr)}
}

func viewMessage(ctx context.Context, m db.ChatMessage, asked func(int64) bool) messageView {
	v := messageView{ID: m.ID, Role: m.Role, Text: m.Text, Process: m.ProcessID, CreatedAt: m.CreatedAt}
	if m.Role == roleOwner && m.ProcessID == 0 {
		v.Delete = manifest.Call("delete", registry.Deck("chat_message_delete"), map[string]any{"message": m.ID})
	}
	if m.Context != "" && m.Role != roleDeck {
		v.Screen = json.RawMessage(m.Context)
	}
	if m.Block != "" {
		v.Block = shownView(ctx, m, asked)
	}
	return v
}

func viewTopic(t db.ListTopicSummariesRow, tr func(string) string) topicView {
	v := topicView{ID: t.ID, Title: t.Title, Project: t.Project, Archived: t.Archived == 1,
		UpdatedAt: t.UpdatedAt, Last: untrusted.Cut(t.LastText, 200), Model: t.Model, RepliedOn: t.RepliedOn}
	if t.OpenID != 0 {
		v.Reply = viewReply(db.Process{ID: t.OpenID, Kind: process.KindAgent, State: t.OpenState, WaitReason: t.OpenWaitReason, Provider: t.OpenProvider, Error: t.OpenError}, tr)
	}
	return v
}

// topics are the summaries of the topics of a workspace, newest first; with topic, that one alone.
func (s *Service) topics(ctx context.Context, workspace int64, archived bool, topic, lim int64, module string, tr func(string) string) ([]topicView, error) {
	rows, err := s.St.Q.ListTopicSummaries(ctx, db.ListTopicSummariesParams{WorkspaceID: workspace, Archived: store.Bool(archived), Topic: topic, Project: module, Lim: lim})
	if err != nil {
		return nil, err
	}
	out := make([]topicView, 0, len(rows))
	for _, t := range rows {
		out = append(out, viewTopic(t, tr))
	}
	return out, nil
}

// messages are messages of a topic with the reply each message of the owner got and the files it has.
func (s *Service) messages(ctx context.Context, workspace, topic int64, rows []db.ChatMessage, ws map[string]string, tr func(string) string) []messageView {
	replies := map[int64]*replyView{}
	files := map[int64][]fileView{}
	if fs, err := s.St.Q.ListMessageFiles(ctx, topic); err == nil {
		for _, f := range fs {
			files[f.OwnerID] = append(files[f.OwnerID], viewFile(f))
		}
	}
	s.mu.Lock()
	unstarted := s.unstarted[topic].why
	s.mu.Unlock()
	last := lastOf(rows)
	out := make([]messageView, 0, len(rows))
	asked := func(id int64) bool {
		a, err := s.St.Q.GetAsk(ctx, id)
		return err == nil && a.State == ask.StateOpen
	}
	for _, r := range rows {
		m := viewMessage(ctx, r, asked)
		if last[r.ProcessID] == r.ID && r.Role == roleMaster {
			if p, err := s.St.Q.GetProcess(ctx, r.ProcessID); err == nil {
				m.Work = s.work(ctx, workspace, p, tr)
				files[r.ID] = append(files[r.ID], s.made(ctx, p)...)
			}
		}
		if r.Role == roleDeck {
			m.Told = s.told(ctx, r, ws, tr)
		}
		m.Files = files[r.ID]
		if r.Role == roleOwner {
			m.Quote = s.quoteOf(ctx, r.Context, quoteInView)
		}
		if r.Role == roleOwner && r.ProcessID == 0 && unstarted != "" {
			m.Reply = &replyView{State: process.StateError, Error: untrusted.Cut("the reply did not start: "+unstarted, 500),
				Shown: process.Show(db.Process{State: process.StateError}, "", false, tr)}
		}
		if r.Role == roleOwner && r.ProcessID != 0 {
			if _, seen := replies[r.ProcessID]; !seen {
				replies[r.ProcessID] = nil
				if p, err := s.St.Q.GetProcess(ctx, r.ProcessID); err == nil {
					replies[r.ProcessID] = viewReply(p, tr)
					replies[r.ProcessID].Cut = s.cut(ctx, p, r.ID, tr)
				}
			}
			m.Reply = replies[r.ProcessID]
		}
		out = append(out, m)
	}
	if n := len(out); n > 0 {
		out[n-1].Reply = goesOn(out[n-1].Reply)
	}
	s.answered(ctx, rows, out)
	return out
}

// answered puts each question a reply asked, once answered, on the last message of the owner it took before the answer;
// one answered by a message of the owner or by a block of the master is shown there already.
func (s *Service) answered(ctx context.Context, rows []db.ChatMessage, out []messageView) {
	took := map[int64][]int{}
	for i, r := range rows {
		if r.Role == roleOwner && r.ProcessID != 0 {
			took[r.ProcessID] = append(took[r.ProcessID], i)
		}
	}
	for process, at := range took {
		asks, err := s.St.Q.ListAsksOfProcess(ctx, store.ID(process))
		if err != nil {
			continue
		}
		slices.Reverse(asks)
		for _, a := range asks {
			if a.Kind != ask.KindQuestion || a.State != ask.StateAnswered || a.Answer == "" {
				continue
			}
			if b, err := ask.Decode[ask.Shown](a.Payload); err != nil || b.Message != 0 || slices.ContainsFunc(at, func(i int) bool {
				return strings.TrimSpace(rows[i].Text) == strings.TrimSpace(a.Answer)
			}) {
				continue
			}
			i := at[0]
			for _, j := range at {
				if rows[j].CreatedAt <= a.AnsweredAt.String {
					i = j
				}
			}
			payload, _ := ask.Decode[ask.Question](a.Payload)
			var texts []string
			for _, raw := range payload.Questions {
				var one struct {
					Question string `json:"question"`
				}
				if json.Unmarshal(raw, &one) == nil && one.Question != "" {
					texts = append(texts, one.Question)
				}
			}
			answers := gateway.QuestionAnswers(texts, a.Answer)
			for _, q := range texts {
				out[i].Answered = append(out[i].Answered, askedView{Question: untrusted.Cut(q, 1000), Answer: untrusted.Cut(answers[q], 1000), At: a.AnsweredAt.String})
			}
		}
	}
}

// goesOn is the reply of the topic's last message with its first way to answer again the main one, unless the owner
// stopped it.
func goesOn(r *replyView) *replyView {
	if r == nil || r.Cut == nil || r.Cut.Stopped || len(r.Cut.Retry) == 0 {
		return r
	}
	cut, first := *r.Cut, *r.Cut.Retry[0]
	first.Primary = true
	cut.Retry = append([]*manifest.Press{&first}, r.Cut.Retry[1:]...)
	last := *r
	last.Cut = &cut
	return &last
}

type chatGetIn struct {
	Topic   string `opt:"" desc:"Topic id; new for none, the newest without one"`
	Project string `opt:"" desc:"The module of the screen the owner is on, whose commands a new topic suggests"`
	Lang    string `opt:"" desc:"Language of the words of the states of replies, such as ru; English without one"`
}

// words put the phrases of the chat in the owner's language.
func (s *Service) words(lang string) func(string) string {
	ws := words.In(lang)
	return func(phrase string) string { return manifest.Tr(ws, phrase) }
}

// picked is the topic a read of the chat is of: the one named, none for new, else the newest.
func (s *Service) picked(ctx context.Context, workspace int64, topic string, tr func(string) string) (*topicView, error) {
	var id int64
	switch {
	case topic == "new":
		return nil, nil
	case topic != "":
		n, err := strconv.ParseInt(topic, 10, 64)
		if err != nil {
			return nil, nil
		}
		id = n
	}
	ts, err := s.topics(ctx, workspace, false, id, 1, "", tr)
	if err != nil || len(ts) == 0 {
		return nil, err
	}
	return &ts[0], nil
}

// chat is the topic picked with its messages as the chat widget shows it.
func (s *Service) chat(ctx context.Context, act registry.Actor, in chatGetIn) (chatView, error) {
	v := chatView{Messages: []messageView{}, Suggest: []suggestView{}, Send: manifest.Call("send", registry.Deck("chat_send"), map[string]any{}),
		Transcribe: &manifest.Press{Label: "Speak", Command: registry.Deck("recording_transcribe"), Input: "file"}}
	var err error
	if in.Topic, err = s.readable(ctx, act, in.Topic); err != nil {
		return v, err
	}
	tr := s.words(registry.Lang(ctx))
	t, err := s.picked(ctx, act.Workspace, in.Topic, tr)
	if err != nil {
		return v, err
	}
	if t != nil {
		v.Topic = t
		v.Send = manifest.Call("send", registry.Deck("chat_send"), map[string]any{"topic": t.ID})
		v.Archive = manifest.Call("archive", registry.Deck("chat_topic_archive"), map[string]any{"topic": t.ID, "archived": !t.Archived})
		if t.Archived {
			v.Archive.Verb = "unarchive"
		}
		v.Choose = manifest.Answer("model", registry.Deck("chat_topic_model_set"), "model", map[string]any{"topic": t.ID})
		v.Delete = manifest.Call("delete", registry.Deck("chat_topic_delete"), map[string]any{"topic": t.ID})
		v.Delete.Confirm = true
		rows, err := s.St.Q.LastMessages(ctx, db.LastMessagesParams{TopicID: t.ID, Before: 1 << 62, Lim: 100})
		if err != nil {
			return v, err
		}
		lang := s.Lang(ctx, act.Workspace, t.ID)
		v.Messages = s.messages(ctx, act.Workspace, t.ID, rows, words.In(lang), s.words(lang))
	}
	if len(v.Messages) == 0 {
		v.Suggest = s.suggest(ctx, act.Workspace, in.Project, registry.Lang(ctx))
		if s.Access != nil {
			title, text, acts, ok, err := s.Access(ctx, act)
			if err != nil {
				return v, err
			}
			if ok {
				v.Access = &accessView{Title: title, Text: text, Actions: acts}
			}
		}
	}
	return v, nil
}

type chatTopicsListIn struct {
	Lang   string `opt:"" desc:"Language of the words of the states of replies, such as ru; English without one"`
	Module string `opt:"" desc:"Only the topics about this module, - for those about none; all without one"`
}

// chatTopics are the topics of the chat with the models of the master.
func (s *Service) chatTopics(ctx context.Context, act registry.Actor, in chatTopicsListIn) (topicsView, error) {
	var v topicsView
	var err error
	tr := s.words(registry.Lang(ctx))
	if v.Topics, err = s.topics(ctx, act.Workspace, false, 0, 50, in.Module, tr); err != nil {
		return v, err
	}
	if v.Archived, err = s.topics(ctx, act.Workspace, true, 0, 20, in.Module, tr); err != nil {
		return v, err
	}
	v.Models, v.Model = s.models(ctx, act.Workspace)
	facts := s.Facts(ctx, act.Workspace, registry.Lang(ctx))
	busy := s.busy(ctx, act.Workspace)
	for _, ts := range [][]topicView{v.Topics, v.Archived} {
		for i := range ts {
			_, ts[i].Logo, _, _, _ = facts(cmp.Or(ts[i].RepliedOn, ts[i].Model, v.Model))
			ts[i].Tokens, _ = s.St.Q.TopicTokens(ctx, ts[i].ID)
			ts[i].Read = untrusted.Cut(manifest.TrText(words.In(registry.Lang(ctx)), s.topicRead(ctx, db.ChatTopic{ID: ts[i].ID, WorkspaceID: act.Workspace})), 300)
			if b, ok := busy[ts[i].ID]; ok {
				ts[i].Busy, ts[i].Waits, ts[i].Since = true, b.Waits == 1, b.Since
				ts[i].Opens = opensOf(b.Opens)
			}
		}
	}
	v.Notes, v.Logos, v.Groups, v.Paid, v.Options = map[string]string{}, map[string]string{}, map[string]string{}, map[string]bool{}, []provider.Option{}
	for _, m := range append([]string{v.Model}, v.Models...) {
		if m == "" {
			continue
		}
		note, logo, group, paid, label := facts(m)
		if !slices.ContainsFunc(v.Options, func(o provider.Option) bool { return o.Value == m }) {
			v.Options = append(v.Options, provider.Option{Value: m, Label: label})
		}
		if note != "" {
			v.Notes[m] = note
		}
		v.Logos[m] = logo
		if group != "" {
			v.Groups[m] = group
		}
		if paid {
			v.Paid[m] = true
		}
	}
	return v, nil
}

// chatTurn is the turn going on in the topic picked.
func (s *Service) chatTurn(ctx context.Context, act registry.Actor, in chatGetIn) (turnPartView, error) {
	v := turnPartView{Questions: []questionView{}, Asks: []any{}, Running: []runningView{}, Recent: []runningView{}}
	var err error
	if in.Topic, err = s.readable(ctx, act, in.Topic); err != nil {
		return v, err
	}
	tr := s.words(registry.Lang(ctx))
	t, err := s.picked(ctx, act.Workspace, in.Topic, tr)
	if err != nil || t == nil {
		return v, err
	}
	lang := s.Lang(ctx, act.Workspace, t.ID)
	tr = s.words(lang)
	v.Running, v.Recent = s.running(ctx, act.Workspace, t.ID, tr)
	if t.Reply == nil {
		v.Asks, err = s.topicAsks(ctx, act, t.ID, nil, lang)
		return v, err
	}
	open := t.Reply
	v.Turn = &turnView{Process: open.Process, State: open.State, Provider: open.Provider, Logo: s.logo(ctx, act.Workspace, open.Provider),
		Processes: s.children(ctx, open.Process, false, tr),
		Lines:     s.turnLines(ctx, act.Workspace, open.Process, tr), Stop: manifest.Call("stop", registry.Deck("process_stop"), map[string]any{"process": open.Process}),
		Open: manifest.Open("process", open.Process), Shown: open.Shown}
	if p, err := s.St.Q.GetProcess(ctx, open.Process); err == nil {
		v.Turn.StartedAt = cmp.Or(p.ReopenedAt.String, p.StartedAt)
	}
	turn := []int64{open.Process}
	for _, c := range v.Turn.Processes {
		turn = append(turn, c.ID)
	}
	if v.Asks, err = s.topicAsks(ctx, act, t.ID, turn, lang); err != nil {
		return v, err
	}
	asks, err := s.St.Q.ListOpenAsksOfProcess(ctx, open.Process)
	if err != nil {
		return v, err
	}
	for _, q := range asks {
		if q.Kind != ask.KindQuestion {
			continue
		}
		payload, _ := ask.Decode[ask.Question](q.Payload)
		questions := []map[string]any{}
		for _, raw := range payload.Questions {
			var one map[string]any
			if json.Unmarshal(raw, &one) == nil {
				questions = append(questions, one)
			}
		}
		answer := manifest.Answer("answer", registry.Deck("ask_answer"), "answer", map[string]any{"ask": q.ID})
		v.Questions = append(v.Questions, questionView{Ask: q.ID, Text: q.Text, Questions: questions, Answer: answer})
	}
	if len(v.Questions) > 0 {
		v.Turn.Waits, v.Turn.Word, v.Turn.Tone = true, tr("waits for you"), "warn"
	}
	switch {
	case v.Turn.Waits:
		v.Turn.Now = nowView{Text: v.Turn.Word, Act: "wait"}
	case v.Turn.State != process.StateRunning:
		v.Turn.Now = nowView{Text: v.Turn.Word, Act: "think"}
	default:
		v.Turn.Now = nowOf(v.Turn.Lines, tr)
	}
	return v, nil
}

// models are the models the master's replies may go on and the one they go on without a model of the topic.
func (s *Service) models(ctx context.Context, workspace int64) ([]string, string) {
	m, err := access.Master(ctx, s.St.Q, workspace)
	if err != nil {
		return []string{}, ""
	}
	cmd, err := s.replyCommand(ctx, m.ID)
	if err != nil {
		return []string{}, ""
	}
	own := ""
	if pv, err := s.For(ctx, m.ID, cmd); err == nil {
		own = pv.Name()
	}
	return s.Able(ctx, m, cmd), own
}

// innerCall is a call of deck's gateway that only carries another, the permission its CLI asks for a call.
// spec: MST-008
func innerCall(title string) bool {
	return title == gateway.PermissionTool() || title == gateway.ApproveTool
}

// turnLines are the last calls and messages in the log of a process still open, each call with what it does, but
// deck's inner calls.
func (s *Service) turnLines(ctx context.Context, workspace, processID int64, tr func(string) string) []map[string]any {
	out := []map[string]any{}
	lines, _ := s.Runner.Tail(processID, chatLines, "tool", "tool_update", "message")
	said := map[string][2]string{}
	inner := map[string]bool{}
	for _, raw := range lines {
		var l map[string]any
		_ = json.Unmarshal(raw, &l)
		id, _ := l["id"].(string)
		if title, _ := l["title"].(string); l["kind"] == "tool" && innerCall(title) {
			inner[id] = true
			continue
		}
		if l["kind"] == "tool_update" && id != "" && inner[id] {
			continue
		}
		if text, ok := l["text"].(string); ok {
			l["text"] = untrusted.Cut(text, 300)
		}
		if title, _ := l["title"].(string); l["kind"] == "tool" && title != "" {
			d, ok := said[title]
			if !ok {
				d[0], d[1] = s.doing(ctx, workspace, title, tr)
				said[title] = d
			}
			l["doing"], l["act"] = d[0], d[1]
		}
		out = append(out, l)
	}
	return out
}

// suggestions is how many commands a new topic suggests.
const suggestions = 3

// suggest are the commands of a module the owner may give without input, its agents' first, by their titles in the
// owner's language; none without a module.
func (s *Service) suggest(ctx context.Context, workspace int64, project, lang string) []suggestView {
	out := []suggestView{}
	if project == "" {
		return out
	}
	p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: workspace, Name: project})
	if err != nil {
		return out
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return out
	}
	var agents, rest []suggestView
	for _, c := range m.Commands {
		var in struct {
			Required []string `json:"required"`
		}
		_ = json.Unmarshal(c.Input, &in)
		if c.Title == "" || len(in.Required) > 0 || !slices.Contains(c.Callable(), "owner") {
			continue
		}
		it := suggestView{Icon: "player-play", Text: manifest.Tr(manifest.Words(nil, m, lang), c.Title)}
		if c.Executor.Type == "agent" {
			it.Icon = "sparkles"
			agents = append(agents, it)
		} else {
			rest = append(rest, it)
		}
	}
	out = append(append(out, agents...), rest...)
	return out[:min(len(out), suggestions)]
}

// readable is the topic a read names, refused to any but the owner, save a reply turn of the master reading the topic it
// answers, which is also the topic of its read that names none.
func (s *Service) readable(ctx context.Context, act registry.Actor, topic string) (string, error) {
	if act.Kind == registry.Owner {
		return topic, nil
	}
	if p, err := s.St.Q.GetProcess(ctx, act.ProcessID); err == nil && act.ProcessID != 0 {
		own := strconv.FormatInt(s.replyOf(ctx, p), 10)
		if own != "0" && (topic == own || topic == "") {
			if g, err := s.St.Q.GetTopic(ctx, s.replyOf(ctx, p)); err == nil && g.WorkspaceID == act.Workspace {
				return own, nil
			}
		}
	}
	return "", registry.Refuse("the master reads only the topic of the chat it answers in, by its id")
}

func (s *Service) viewsCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("chat_get", "Chat",
			"Gives the topic picked of the chat with the master as deck's chat widget shows it: its messages, the replies they got and how they went, and its buttons; a topic without messages suggests what to ask.",
			registry.OwnerSide, s.chat).On(events.Chat, events.Processes, events.Asks, events.Feed, events.Collection, events.Models),
		registry.Read("chat_topics_list", "Chat topics",
			"Gives the topics of the chat with the master, the archived apart, with the models its replies may go on.",
			registry.OwnerOnly, s.chatTopics).On(events.Chat, events.Processes, events.Asks, events.Models, events.Assignments, events.Health),
		registry.Read("chat_turn_get", "Chat turn",
			"Gives the turn going on in a topic of the chat with the master: the lines of its log, the processes it started, its questions and what it waits for the owner to decide; and the work the replies of the topic started that goes on or ended within the hour.",
			registry.OwnerSide, s.chatTurn).On(events.Log, events.Asks, events.Processes),
	}
}

// opensOf is what the open work of a topic holds open, out of the lines of what each process holds.
func opensOf(lines string) *process.Opens {
	var out process.Opens
	for _, line := range strings.Split(lines, "\n") {
		var o process.Opens
		if json.Unmarshal([]byte(line), &o) != nil {
			continue
		}
		out.Login = cmp.Or(out.Login, o.Login)
		for _, h := range o.Hosts {
			if !slices.Contains(out.Hosts, h) {
				out.Hosts = append(out.Hosts, h)
			}
		}
	}
	if out.Login == "" && len(out.Hosts) == 0 {
		return nil
	}
	return &out
}
