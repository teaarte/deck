package chat

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// screenContext is the screen of the owner a message was written on.
type screenContext struct {
	Project string `json:"project,omitempty"`
	Screen  string `json:"screen,omitempty"`
	Record  int64  `json:"record,omitempty"`
	Process int64  `json:"process,omitempty"`
	// Tab is the tab of the screen the owner has open. spec: SCR-037
	Tab string `json:"tab,omitempty"`
	// Size is the size of the card of the tiles the owner pressed on, columns by rows of cells.
	Size string `json:"size,omitempty"`
	// Files are the stored files the owner attached to the message.
	Files []int64 `json:"files,omitempty"`
	// Ask is the request the owner pressed Explain on. spec: GATE-039
	Ask int64 `json:"ask,omitempty"`
	// Quote is the message of the topic, or the part of its text, the owner replies to. spec: MST-030
	Quote *quoted `json:"quote,omitempty"`
}

// quoted is a message of the topic an owner's message replies to: its id, whose it is and the part of its text the
// owner picked, none for the whole.
type quoted struct {
	Message int64  `json:"message"`
	Role    string `json:"role,omitempty"`
	Text    string `json:"text,omitempty"`
}

// quoteView is the quote of a message as chat_get gives it: the quoted message, whose it is and its text or the part.
type quoteView struct {
	Message int64  `json:"message"`
	Role    string `json:"role"`
	Text    string `json:"text"`
}

// Quote cuts: what a turn's prompt and what chat_get carry of a quoted text.
const (
	quoteInPrompt = 4000
	quoteInView   = 500
)

// quotes checks a quote: its message is of the topic and the part quoted is in its text; it keeps whose the message is.
func quotes(ctx context.Context, q *db.Queries, topic int64, c *quoted) error {
	m, err := q.GetMessage(ctx, c.Message)
	if errors.Is(err, sql.ErrNoRows) || err == nil && m.TopicID != topic {
		return registry.Invalid("the quote names no message %d of this topic", c.Message)
	}
	if err != nil {
		return err
	}
	if c.Text != "" && !strings.Contains(folded(m.Text), folded(c.Text)) {
		return registry.Invalid("the quoted text is not in message %d", c.Message)
	}
	c.Role = m.Role
	return nil
}

// folded is s with every run of white space one space, so a part picked on the screen matches its message.
func folded(s string) string { return strings.Join(strings.Fields(s), " ") }

// quoteOf is the quote a message holds, read against the quoted message while it is there; nil for none.
func (s *Service) quoteOf(ctx context.Context, raw string, n int) *quoteView {
	var c screenContext
	if raw == "" || json.Unmarshal([]byte(raw), &c) != nil || c.Quote == nil {
		return nil
	}
	v := quoteView{Message: c.Quote.Message, Role: c.Quote.Role, Text: c.Quote.Text}
	if m, err := s.St.Q.GetMessage(ctx, c.Quote.Message); err == nil {
		v.Role = m.Role
		if v.Text == "" {
			v.Text = strings.TrimSpace(m.Text)
		}
	}
	v.Text = untrusted.Cut(v.Text, n)
	return &v
}

// quoteText is the quote of a message as a turn's prompt gives it above the owner's text; empty for none.
func (s *Service) quoteText(ctx context.Context, raw string) string {
	q := s.quoteOf(ctx, raw, quoteInPrompt)
	if q == nil {
		return ""
	}
	label := fmt.Sprintf("The owner replies to message %d of the %s", q.Message, cmp.Or(q.Role, "topic"))
	return untrusted.Block(label+", quoting", q.Text)
}

// quoteLine is the quote of a message in a retelling, one quoted line; empty for none.
func quoteLine(raw string) string {
	var c screenContext
	if raw == "" || json.Unmarshal([]byte(raw), &c) != nil || c.Quote == nil {
		return ""
	}
	if c.Quote.Text == "" {
		return fmt.Sprintf("(replying to message %d of the %s) ", c.Quote.Message, cmp.Or(c.Quote.Role, "topic"))
	}
	return fmt.Sprintf("(replying to message %d of the %s, quoting %s) ", c.Quote.Message, cmp.Or(c.Quote.Role, "topic"),
		untrusted.Line(c.Quote.Text, 300))
}

func screenText(raw string) string {
	var s screenContext
	if raw == "" || json.Unmarshal([]byte(raw), &s) != nil {
		return ""
	}
	var parts []string
	if s.Project != "" {
		parts = append(parts, "project "+untrusted.Line(s.Project, 60))
	}
	if s.Screen != "" {
		parts = append(parts, "screen "+untrusted.Line(s.Screen, 60))
	}
	if s.Tab != "" {
		parts = append(parts, "tab "+untrusted.Line(s.Tab, 60))
	}
	if s.Size != "" {
		parts = append(parts, "size "+untrusted.Line(s.Size, 12))
	}
	for _, f := range []struct {
		name string
		id   int64
	}{{"record", s.Record}, {"process", s.Process}} {
		if f.id != 0 {
			parts = append(parts, fmt.Sprintf("%s %d", f.name, f.id))
		}
	}
	if a := s.address(); a != "" {
		parts = append(parts, "its address for screen_capture "+a)
	}
	return strings.Join(parts, ", ")
}

// address is the screen in deck's client, as screen_capture takes it; empty when no screen is named.
func (s screenContext) address() string {
	var a string
	switch {
	case s.Project != "" && s.Screen != "":
		a = "#/p/" + url.PathEscape(s.Project) + "/" + url.PathEscape(s.Screen)
	case s.Project != "" || s.Screen == "":
		return ""
	case s.Screen == "apps":
		return "#/"
	default:
		a = "#/deck/" + url.PathEscape(s.Screen)
	}
	if id := cmp.Or(s.Record, s.Process); id != 0 {
		a += fmt.Sprintf("/%d", id)
	}
	if s.Tab != "" {
		a += "?" + url.Values{"tab": {s.Tab}}.Encode()
	}
	return a
}
