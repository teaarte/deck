package chat

import (
	"context"
	"fmt"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// answeredV is a message of a topic with the questions its reply asked and the owner's answers.
type answeredV struct {
	Messages []struct {
		Role     string
		Text     string
		Answered []struct{ Question, Answer, At string }
	}
}

// TestAnAnsweredQuestionStaysInItsTopic: a question Deki asked in the chat, once the owner answers it, stays in the
// topic as a line with its answer under the message it followed; one answered by a message is not said twice.
func TestAnAnsweredQuestionStaysInItsTopic(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		d := c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []any{
			map[string]any{"question": "Which module should this go into?", "options": []any{map[string]any{"label": "Groceries"}, map[string]any{"label": "Garden"}}}}})
		upd, _ := d["updatedInput"].(map[string]any)
		answers, _ := upd["answers"].(map[string]any)
		return provider.Result{Text: fmt.Sprint("Put into ", answers["Which module should this go into?"])}
	}), harness.WithConfig(func(c *app.Config) { c.QuestionWait = time.Minute }))
	check := harness.NewCatalogCheck(t)

	topic := e.Say(0, "We are out of oat milk")
	var q ChatV
	e.Until("the question in the topic", func() bool {
		q = harness.BlockData[ChatV](t, e.Chat(chatIn(fmt.Sprint(topic))))
		return len(q.Questions) == 1
	})
	e.Must(q.Questions[0].Answer.Command, map[string]any{"ask": q.Questions[0].Answer.Params["ask"],
		"answer": `{"Which module should this go into?": "Groceries"}`}, nil)
	if said := e.MasterSaid(topic, 1); said[0].Text != "Put into Groceries" {
		t.Fatalf("the answer reaches the turn: %+v", said)
	}
	check.ChatWidget(t, e.ChatWidget(chatIn(fmt.Sprint(topic)), nil))
	var v answeredV
	e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &v)
	if len(v.Messages) != 2 || v.Messages[0].Role != "owner" || len(v.Messages[0].Answered) != 1 || len(v.Messages[1].Answered) != 0 {
		t.Fatalf("the answered question stays under the message it followed: %+v", v)
	}
	if a := v.Messages[0].Answered[0]; a.Question != "Which module should this go into?" || a.Answer != "Groceries" || a.At == "" {
		t.Fatalf("the line holds the question and its answer: %+v", a)
	}
	if c := harness.BlockData[ChatV](t, e.Chat(chatIn(fmt.Sprint(topic)))); len(c.Questions) != 0 {
		t.Fatalf("an answered question waits no more: %+v", c.Questions)
	}

	second := e.Say(0, "Buy seeds")
	e.Until("the second question", func() bool {
		return len(harness.BlockData[ChatV](t, e.Chat(chatIn(fmt.Sprint(second)))).Questions) == 1
	})
	e.Say(second, "Garden")
	if said := e.MasterSaid(second, 1); said[0].Text != "Put into Garden" {
		t.Fatalf("a message answers the question: %+v", said)
	}
	var w answeredV
	e.ChatRead(map[string]any{"topic": fmt.Sprint(second)}, &w)
	for _, m := range w.Messages {
		if len(m.Answered) != 0 {
			t.Fatalf("a question answered by a message is that message alone: %+v", w)
		}
	}
}
