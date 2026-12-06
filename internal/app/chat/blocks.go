package chat

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"deck2/internal/ask"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
	"deck2/internal/screen"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/master"
	"deck2/schemas"
)

// blockMax is the most bytes of a block the master shows.
const blockMax = 16 << 10

// shown is a block the master shows in its reply, by the schema shown of the catalog.
type shown struct {
	Type    string         `json:"type"`
	Title   string         `json:"title,omitempty"`
	Options []shownOption  `json:"options,omitempty"`
	Input   map[string]any `json:"input,omitempty"`
	Values  map[string]any `json:"values,omitempty"`
	Submit  string         `json:"submit,omitempty"`
	Columns []shownColumn  `json:"columns,omitempty"`
	Rows    [][]any        `json:"rows,omitempty"`
	Kind    string         `json:"kind,omitempty"`
	Format  string         `json:"format,omitempty"`
	// Currency is of a chart; a column and a field of a card keep their own.
	Currency string        `json:"currency,omitempty"`
	X        []any         `json:"x,omitempty"`
	Series   []shownSeries `json:"series,omitempty"`
	Fields   []shownField  `json:"fields,omitempty"`
	// Ask is the question a choice or a form is: deck's, the one the owner answers here or where it waits for them.
	Ask int64 `json:"ask,omitempty"`
}

type shownOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type shownColumn struct {
	Label    string `json:"label"`
	Format   string `json:"format,omitempty"`
	Currency string `json:"currency,omitempty"`
}

type shownSeries struct {
	Label  string     `json:"label"`
	Values []*float64 `json:"values"`
}

type shownField struct {
	Label    string `json:"label"`
	Value    any    `json:"value"`
	Markdown bool   `json:"markdown,omitempty"`
	Format   string `json:"format,omitempty"`
	Currency string `json:"currency,omitempty"`
}

var shownSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return schemas.Compile(schemas.Catalog, "mem://catalog.json#/$defs/shown")
})

// parseShown reads a block the master shows and checks it whole: by the schema shown of the catalog, the fields of a
// form as the input of a command, and the rows and series by their columns and x.
func parseShown(raw string) (shown, error) {
	var b shown
	if len(raw) > blockMax {
		return b, fmt.Errorf("a block is at most %d bytes", blockMax)
	}
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(raw))
	if err != nil {
		return b, fmt.Errorf("the block is not JSON: %v", err)
	}
	sch, err := shownSchema()
	if err != nil {
		return b, err
	}
	if err := sch.Validate(doc); err != nil {
		return b, fmt.Errorf("the block does not fit the schema shown of the catalog: %v", err)
	}
	if err := json.Unmarshal([]byte(raw), &b); err != nil {
		return b, err
	}
	switch b.Type {
	case "choice":
		seen := map[string]bool{}
		for _, o := range b.Options {
			if seen[o.Label] {
				return b, fmt.Errorf("option %q comes twice", o.Label)
			}
			seen[o.Label] = true
		}
	case "form":
		in, _ := json.Marshal(b.Input)
		if err := schemas.CheckInput(in); err != nil {
			return b, fmt.Errorf("input: %v", err)
		}
		props := manifest.ObjectOf(in).Types()
		if len(props) == 0 || len(props) > 8 {
			return b, fmt.Errorf("a form asks for 1 to 8 fields")
		}
		for name, p := range b.Input["properties"].(map[string]any) {
			field, _ := p.(map[string]any)
			items, _ := field["items"].(map[string]any)
			if field["format"] == "file" || items["format"] == "file" {
				return b, fmt.Errorf("field %q: a form in the chat takes no files; the owner attaches them to a message", name)
			}
		}
		if err := fits(b.Input, b.Values, false); err != nil {
			return b, fmt.Errorf("values: %v", err)
		}
	case "table":
		for i, r := range b.Rows {
			if len(r) != len(b.Columns) {
				return b, fmt.Errorf("row %d has %d cells for %d columns", i+1, len(r), len(b.Columns))
			}
		}
	case "chart":
		for _, s := range b.Series {
			if len(s.Values) != len(b.X) {
				return b, fmt.Errorf("series %q has %d values for %d of x", s.Label, len(s.Values), len(b.X))
			}
		}
	}
	return b, nil
}

// fits checks values by the input of a form; values filled before the owner types may leave out required fields.
func fits(input, values map[string]any, whole bool) error {
	schema := maps.Clone(input)
	if !whole {
		delete(schema, "required")
	}
	raw, _ := json.Marshal(schema)
	sch, err := schemas.Compile(raw, "mem://values.json")
	if err != nil {
		return err
	}
	if values == nil {
		values = map[string]any{}
	}
	vs, _ := json.Marshal(values)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(vs))
	if err != nil {
		return err
	}
	return sch.Validate(doc)
}

type chatBlockShowIn struct {
	Block string `type:"json" desc:"The block, by the schema shown of the catalog: choice, form, table, chart or card with its data in place"`
}

// chatBlockShow shows a block of the catalog in the topic the reply turn answers, the final text of the turn over it;
// a choice or a form is a question too, which waits for the owner in the topic and among what waits for them.
func (s *Service) chatBlockShow(ctx context.Context, act registry.Actor, in chatBlockShowIn) (any, error) {
	p, err := s.St.Q.GetProcess(ctx, act.ProcessID)
	if err != nil {
		return nil, registry.Invalid("only a reply of the master in a chat topic, or a process it started, shows a block")
	}
	topic, work := s.replyOf(ctx, p), false
	if topic == 0 && p.ParentID.Valid {
		// A process a reply started shows its block in the reply's topic and waits there for the answer.
		if parent, err := s.St.Q.GetProcess(ctx, p.ParentID.Int64); err == nil {
			topic, work = s.replyOf(ctx, parent), true
		}
	}
	if topic == 0 {
		return nil, registry.Invalid("only a reply of the master in a chat topic, or a process it started, shows a block")
	}
	b, err := parseShown(in.Block)
	if err != nil {
		return nil, registry.Invalid("%v", err)
	}
	var id int64
	replaced := true
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		t, err := s.ownTopic(ctx, q, act, topic)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(b)
		id, err = q.ReplaceShownBlock(ctx, db.ReplaceShownBlockParams{Block: string(raw), TopicID: topic, ProcessID: p.ID, Since: p.StartedAt})
		if errors.Is(err, sql.ErrNoRows) {
			replaced = false
			var msg db.ChatMessage
			msg, err = q.AddBlockMessage(ctx, db.AddBlockMessageParams{TopicID: topic, ProcessID: p.ID, Block: string(raw), CreatedAt: store.Time(s.St.Now())})
			id = msg.ID
		}
		if err != nil {
			return err
		}
		if replaced {
			if err := s.dismissShown(ctx, q, p.ID, id, work); err != nil {
				return err
			}
		}
		if b.Type == "choice" || b.Type == "form" {
			// A question of a process waits in its one waiting state till the term of confirm_hours.
			of, term := int64(0), time.Time{}
			if work {
				of = p.ID
				if ttl := settings.ConfirmTTL(ctx, q, t.WorkspaceID, s.ConfirmTTL); ttl > 0 {
					term = s.St.Now().Add(ttl)
				}
			}
			a, err := ask.ForProject(ctx, q, t.WorkspaceID, p.ProjectID, of, ask.KindQuestion, cmp.Or(b.Title, t.Title), questionOf(ctx, b, cmp.Or(b.Title, t.Title), id), term)
			if err != nil {
				return err
			}
			b.Ask = a.ID
			raw, _ = json.Marshal(b)
			if err := q.SetMessageBlock(ctx, db.SetMessageBlockParams{Block: string(raw), ID: id}); err != nil {
				return err
			}
		}
		return q.TouchTopic(ctx, db.TouchTopicParams{Now: store.Time(s.St.Now()), ID: topic})
	})
	if err != nil {
		return nil, err
	}
	note := "the owner sees the block now; end the turn with one to three lines that go over it"
	if replaced {
		note = "the block took the place of the one this turn showed before; end the turn with one to three lines that go over it"
	}
	switch {
	case (b.Type == "choice" || b.Type == "form") && work:
		note += "; it is a question that waits for the owner in the topic and among what waits for them: end your turn now, and deck resumes this session with the answer, or with word that none came by its term"
	case b.Type == "choice" || b.Type == "form":
		note += "; it is a question that waits for the owner here and among what waits for them, and the answer comes as the next message of the topic, which a later turn acts on"
	}
	return map[string]any{"message": id, "note": note}, nil
}

// dismissShown takes back the question of a block another took the place of; the process that asked it is not told.
func (s *Service) dismissShown(ctx context.Context, q *db.Queries, process, message int64, work bool) error {
	if !work {
		return q.DismissShownQuestion(ctx, message)
	}
	open, err := q.ListOpenAsksOfProcess(ctx, process)
	if err != nil {
		return err
	}
	for _, a := range open {
		if pl, err := ask.Decode[ask.Shown](a.Payload); a.Kind != ask.KindQuestion || err != nil || pl.Message != message {
			continue
		}
		if _, err := q.ExpireAsk(ctx, a.ID); err != nil {
			return err
		}
		if _, err := q.DeliverAsk(ctx, db.DeliverAskParams{Now: store.Time(s.St.Now()), ID: a.ID}); err != nil {
			return err
		}
	}
	return nil
}

// questionOf is the payload of the question a choice or a form is: its first question in the shape every question
// of an agent has, the form in the shape the form block draws, and the message it answers.
func questionOf(ctx context.Context, b shown, text string, message int64) string {
	one := map[string]any{"question": text}
	if b.Title != "" {
		one["header"] = b.Title
	}
	switch b.Type {
	case "choice":
		one["options"] = b.Options
	case "form":
		_, data := b.inline(nil).Render(ctx)
		one["form"] = data["value"]
	}
	raw, _ := json.Marshal(map[string]any{"questions": []any{one}, "message": message})
	return string(raw)
}

// inline is a block the master shows as the block of a screen with its data in place: the cells, points and fields
// it gives stand for the rows of a source, and a form asks by deck.ask_answer, filled by the answer once given.
func (b shown) inline(answer map[string]any) screen.Inline {
	in := screen.Inline{Project: master.Name, Block: manifest.Block{Type: b.Type}}
	switch b.Type {
	case "table":
		for j, c := range b.Columns {
			in.Block.Columns = append(in.Block.Columns, manifest.Column{Label: c.Label, Bind: fmt.Sprintf("c%d", j), Format: c.Format, Currency: c.Currency})
		}
		for _, r := range b.Rows {
			row := map[string]any{}
			for j, v := range r {
				row[fmt.Sprintf("c%d", j)] = v
			}
			in.Rows = append(in.Rows, row)
		}
	case "chart":
		in.Block.Kind, in.Block.Format, in.Block.Currency, in.Block.X = b.Kind, b.Format, b.Currency, "x"
		for j, sr := range b.Series {
			in.Block.Series = append(in.Block.Series, manifest.Series{Label: sr.Label, Y: fmt.Sprintf("s%d", j)})
		}
		for i, x := range b.X {
			row := map[string]any{"x": x}
			for j, sr := range b.Series {
				if v := sr.Values[i]; v != nil {
					row[fmt.Sprintf("s%d", j)] = *v
				}
			}
			in.Rows = append(in.Rows, row)
		}
	case "card":
		row := map[string]any{}
		for j, f := range b.Fields {
			bind := fmt.Sprintf("f%d", j)
			in.Block.Fields = append(in.Block.Fields, manifest.Column{Label: f.Label, Bind: bind, Markdown: f.Markdown, Format: f.Format, Currency: f.Currency})
			row[bind] = f.Value
		}
		in.Rows = []map[string]any{row}
	case "form":
		schema, _ := json.Marshal(b.Input)
		in.Command = map[string]any{"name": registry.Deck("ask_answer"), "title": b.Title, "input": b.Input, "order": manifest.PropertyOrder(schema)}
		values := map[string]any{}
		props, _ := b.Input["properties"].(map[string]any)
		for k, p := range props {
			if d, ok := p.(map[string]any)["default"]; ok {
				values[k] = d
			}
		}
		maps.Copy(values, b.Values)
		if answer != nil {
			values = answer
		}
		in.Rows = []map[string]any{values}
	}
	return in
}

// AnswerShown answers the question of a block of the chat wherever the owner answered it: the block keeps the answer,
// the topic gets it as the owner's next message; false for any other ask.
func (s *Service) AnswerShown(ctx context.Context, act registry.Actor, a db.Ask, answer string) (any, bool, error) {
	// A question of an agent keeps the payload the agent gave; one of a block names its message.
	if a.Kind != ask.KindQuestion {
		return nil, false, nil
	}
	pl, err := ask.Decode[ask.Shown](a.Payload)
	if err != nil || pl.Message == 0 {
		return nil, false, nil
	}
	if a.ProcessID.Valid {
		return s.answerWork(ctx, act, a, pl.Message, answer)
	}
	if a.State != ask.StateOpen {
		return nil, true, ask.ErrNotOpen
	}
	gone := func() (any, bool, error) {
		err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return q.DismissShownQuestion(ctx, pl.Message) })
		return nil, true, errors.Join(err, registry.Gone("this question was taken back"))
	}
	m, err := s.St.Q.GetMessage(ctx, pl.Message)
	if errors.Is(err, sql.ErrNoRows) {
		return gone()
	}
	if err != nil {
		return nil, true, err
	}
	t, err := s.St.Q.GetTopic(ctx, m.TopicID)
	if errors.Is(err, sql.ErrNoRows) {
		return gone()
	}
	if err != nil || t.WorkspaceID != act.Workspace {
		return nil, true, cmp.Or(err, registry.NotFound("no chat topic %d", m.TopicID))
	}
	var b shown
	if err := json.Unmarshal([]byte(m.Block), &b); err != nil || b.Ask != a.ID {
		return nil, true, registry.Gone("this question was taken back")
	}
	kept, text, err := s.answerOf(ctx, b, answer)
	if err != nil {
		return nil, true, err
	}
	if len(text) > maxChatText {
		return nil, true, registry.Invalid("the answer is at most %d bytes", maxChatText)
	}
	var msg db.ChatMessage
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if n, err := q.AnswerAsk(ctx, db.AnswerAskParams{Answer: kept, Now: store.Time(s.St.Now()), ID: a.ID}); err != nil || n == 0 {
			return cmp.Or(err, ask.ErrNotOpen)
		}
		if n, err := q.AnswerMessage(ctx, db.AnswerMessageParams{Answer: kept, At: store.At(s.St.Now()), ID: m.ID}); err != nil || n == 0 {
			return cmp.Or(err, ask.ErrNotOpen)
		}
		// One answer of the topic: the other questions of its blocks wait no more, as after a message of the owner.
		if err := q.DismissTopicQuestions(ctx, m.TopicID); err != nil {
			return err
		}
		var err error
		if msg, err = q.AddMessage(ctx, db.AddMessageParams{CreatedAt: store.Time(s.St.Now()), TopicID: m.TopicID, Role: roleOwner, Text: text}); err != nil {
			return err
		}
		return q.TouchTopic(ctx, db.TouchTopicParams{Now: store.Time(s.St.Now()), ID: m.TopicID})
	})
	if err != nil {
		return nil, true, err
	}
	return s.sent(ctx, msg), true, nil
}

// answerWork answers the question of a block a process showed: the block keeps the answer and the process gets it in
// its session, as any answer of a question it waits on; the topic gets no message, so no reply of the master starts.
func (s *Service) answerWork(ctx context.Context, act registry.Actor, a db.Ask, message int64, answer string) (any, bool, error) {
	m, err := s.St.Q.GetMessage(ctx, message)
	if err != nil || m.ProcessID != a.ProcessID.Int64 {
		return nil, false, nil
	}
	var b shown
	if json.Unmarshal([]byte(m.Block), &b) != nil || b.Ask != a.ID {
		return nil, false, nil
	}
	t, err := s.St.Q.GetTopic(ctx, m.TopicID)
	if err != nil || t.WorkspaceID != act.Workspace {
		return nil, true, cmp.Or(err, registry.NotFound("no chat topic %d", m.TopicID))
	}
	if a.State != ask.StateOpen {
		return nil, true, ask.ErrNotOpen
	}
	kept, _, err := s.answerOf(ctx, b, answer)
	if err != nil {
		return nil, true, err
	}
	if len(kept) > maxChatText {
		return nil, true, registry.Invalid("the answer is at most %d bytes", maxChatText)
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := s.Asks.AnswerIn(ctx, q, a.ID, kept); err != nil {
			return err
		}
		if n, err := q.AnswerMessage(ctx, db.AnswerMessageParams{Answer: kept, At: store.At(s.St.Now()), ID: m.ID}); err != nil || n == 0 {
			return cmp.Or(err, ask.ErrNotOpen)
		}
		return q.TouchTopic(ctx, db.TouchTopicParams{Now: store.Time(s.St.Now()), ID: m.TopicID})
	})
	if err != nil {
		return nil, true, err
	}
	return map[string]any{"ok": true}, true, s.Asks.Woken(ctx, a.ID, kept)
}

// answerOf is the answer to a block as kept and as the owner's message says it: the option picked or their own
// words, or each field filled by its title. A question picker sends its answers by question, as a JSON object.
func (s *Service) answerOf(ctx context.Context, b shown, answer string) (string, string, error) {
	answer = strings.TrimSpace(answer)
	if b.Type == "choice" {
		var by map[string]string
		if json.Unmarshal([]byte(answer), &by) == nil && len(by) == 1 {
			for _, v := range by {
				answer = strings.TrimSpace(v)
			}
		}
		if answer == "" {
			return "", "", registry.Invalid("the answer is an option of the block or the owner's own words")
		}
		raw, _ := json.Marshal(map[string]string{"choice": answer})
		if b.Title != "" {
			return string(raw), untrusted.Flat(b.Title, 120) + ": " + answer, nil
		}
		return string(raw), answer, nil
	}
	if b.Type != "form" {
		return "", "", registry.Invalid("a %s takes no answer", b.Type)
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(cmp.Or(answer, "{}")), &values); err != nil {
		return "", "", registry.Invalid("the answer to a form is its fields as a JSON object: %v", err)
	}
	if err := fits(b.Input, values, true); err != nil {
		return "", "", registry.Invalid("values: %v", err)
	}
	schema, _ := json.Marshal(b.Input)
	tr := s.words(registry.Lang(ctx))
	lines := []string{}
	if b.Title != "" {
		lines = append(lines, untrusted.Flat(b.Title, 120))
	}
	for _, k := range manifest.PropertyOrder(schema) {
		v, ok := values[k]
		if !ok {
			continue
		}
		label := k
		if p, _ := b.Input["properties"].(map[string]any)[k].(map[string]any); p != nil {
			if t, _ := p["title"].(string); t != "" {
				label = t
			}
		}
		lines = append(lines, untrusted.Flat(label, 120)+": "+said(v, tr))
	}
	raw, _ := json.Marshal(values)
	return string(raw), strings.Join(lines, "\n"), nil
}

// said is a value of a field as the owner's message says it.
func said(v any, tr func(string) string) string {
	switch x := v.(type) {
	case bool:
		if x {
			return tr("Yes")
		}
		return tr("No")
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			out = append(out, said(e, tr))
		}
		return strings.Join(out, ", ")
	case float64:
		return fmt.Sprint(x)
	}
	return fmt.Sprint(v)
}

// blockView is a block of a message as the chat draws it: what its type takes beside its data, its data, and the
// owner's answer once given.
type blockView struct {
	Type     string         `json:"type"`
	Title    string         `json:"title,omitempty"`
	Props    map[string]any `json:"props,omitempty"`
	Data     map[string]any `json:"data"`
	Answered *answeredView  `json:"answered,omitempty"`
}

type answeredView struct {
	At     string `json:"at"`
	Choice string `json:"choice,omitempty"`
}

// shownView is the block of a message as the chat draws it: a block of a screen with its data in place, its buttons
// answering it until the owner did, and then the answer.
func shownView(ctx context.Context, m db.ChatMessage, asked func(int64) bool) *blockView {
	var b shown
	if err := json.Unmarshal([]byte(m.Block), &b); err != nil {
		return &blockView{Type: "card", Data: map[string]any{"state": "error", "error": err.Error()}}
	}
	v := &blockView{Type: b.Type, Title: b.Title}
	var answer map[string]any
	if m.AnsweredAt.Valid {
		_ = json.Unmarshal([]byte(m.Answer), &answer)
		v.Answered = &answeredView{At: m.AnsweredAt.String}
		v.Answered.Choice, _ = answer["choice"].(string)
	}
	// A choice or a form answers while its question waits: not one shown before blocks were questions, nor one the
	// owner wrote past in words.
	open := v.Answered == nil && b.Ask != 0 && asked(b.Ask)
	if b.Type == "choice" {
		v.Data = map[string]any{"state": "ready", "value": map[string]any{"options": b.answering(open)}}
		return v
	}
	v.Props, v.Data = b.inline(answer).Render(ctx)
	if len(v.Props) == 0 {
		v.Props = nil
	}
	if form, _ := v.Data["value"].(*protocol.Form); b.Type == "form" && open && form != nil {
		send := manifest.Answer("", registry.Deck("ask_answer"), "answer", map[string]any{"ask": b.Ask})
		if b.Submit != "" {
			send.Label = b.Submit
		} else {
			send.Verb = "answer"
		}
		form.Send = send
	}
	return v
}

// answering are the options of a choice, each a button that answers it while it is open.
func (b shown) answering(open bool) []map[string]any {
	opts := make([]map[string]any, 0, len(b.Options))
	for _, o := range b.Options {
		one := map[string]any{"label": o.Label}
		if o.Description != "" {
			one["description"] = o.Description
		}
		if open {
			act := manifest.Call("", registry.Deck("ask_answer"), map[string]any{"ask": b.Ask, "answer": o.Label})
			act.Label = o.Label
			one["action"] = act
		}
		opts = append(opts, one)
	}
	return opts
}

// shownLine tells a retelling of the topic what block a message showed and whether the owner answered it.
func shownLine(m db.ChatMessage) string {
	var b shown
	if m.Block == "" || json.Unmarshal([]byte(m.Block), &b) != nil {
		return ""
	}
	line := " [showed a " + b.Type
	if b.Title != "" {
		line += fmt.Sprintf(" %q", b.Title)
	}
	if m.AnsweredAt.Valid {
		line += ", answered later"
	}
	return line + "]"
}
