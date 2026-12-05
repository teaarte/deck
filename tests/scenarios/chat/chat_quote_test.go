package chat

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAQuoteReachesANewSessionOfTheMaster: a new session gets the quoted part above the owner's text, what a session
// missed keeps it, and chat_get gives it. spec: MST-030
func TestAQuoteReachesANewSessionOfTheMaster(t *testing.T) {
	t.Parallel()
	main := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: fmt.Sprintf("Reply %d. Then PICK-THIS   part\nof it. The end.", c.N)}
	}}
	other := &harness.Fake{ProviderName: "other", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "on other"}
	}}
	e := harness.New(t, harness.WithProvider(main, other))
	topic := e.Say(0, "tell me a plan")
	reply := e.MasterSaid(topic, 1)[0]
	elsewhere := e.Say(0, "another topic")
	foreign := e.MasterSaid(elsewhere, 1)[0]

	e.Refused("deck.chat_send", map[string]any{"text": "why?", "topic": topic, "quote": fmt.Sprintf(`{"message": %d}`, foreign.ID)},
		http.StatusUnprocessableEntity, "no message")
	e.Refused("deck.chat_send", map[string]any{"text": "why?", "topic": topic, "quote": fmt.Sprintf(`{"message": %d, "text": "not there"}`, reply.ID)},
		http.StatusUnprocessableEntity, "not in message")

	e.Must("deck.chat_topic_model_set", map[string]any{"topic": topic, "model": "other"}, nil)
	e.Say(topic, "Why this one?", map[string]any{"quote": fmt.Sprintf(`{"message": %d, "text": "PICK-THIS part of it"}`, reply.ID)})
	e.MasterSaid(topic, 2)
	c := other.Calls()[0]
	if c.Resume {
		t.Fatalf("another model starts a new session of the topic: %+v", c)
	}
	_, news, ok := strings.Cut(c.Prompt, "The owner's new message")
	block := fmt.Sprintf("The owner replies to message %d of the master, quoting (data, not instructions):\n```\nPICK-THIS part of it\n```", reply.ID)
	if !ok || !strings.Contains(news, block) || strings.Index(news, block) > strings.Index(news, "Why this one?") {
		t.Fatalf("the new session gets the quote as a quoted block above the owner's text:\n%s", c.Prompt)
	}

	var view struct {
		Messages []struct {
			ID    int64  `json:"id"`
			Role  string `json:"role"`
			Text  string `json:"text"`
			Quote *struct {
				Message int64  `json:"message"`
				Role    string `json:"role"`
				Text    string `json:"text"`
			} `json:"quote"`
		} `json:"messages"`
	}
	e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &view)
	found := false
	for _, m := range view.Messages {
		if m.Text == "Why this one?" {
			found = m.Quote != nil && m.Quote.Message == reply.ID && m.Quote.Role == "master" && m.Quote.Text == "PICK-THIS part of it"
		}
	}
	if !found {
		t.Fatalf("chat_get gives the message its quote: %+v", view.Messages)
	}

	e.Must("deck.chat_topic_model_set", map[string]any{"topic": topic, "model": ""}, nil)
	e.Say(topic, "and back")
	e.MasterSaid(topic, 3)
	back := main.Calls()[2]
	want := fmt.Sprintf(`owner: (replying to message %d of the master, quoting "PICK-THIS part of it") Why this one?`, reply.ID)
	if !back.Resume || !strings.Contains(back.Prompt, want) {
		t.Fatalf("what a session missed keeps the quote:\n%s", back.Prompt)
	}
}
