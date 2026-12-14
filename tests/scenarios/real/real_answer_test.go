package real

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/provider/claudecode"
	"deck2/tests/harness"
)

// TestRealClaudeCodeGoesOnAfterAnAnswer: Deki on the installed Claude Code asks a question in the chat and stops for
// it; once the owner answers, the session goes on and replies in the same topic, which keeps the question answered.
func TestRealClaudeCodeGoesOnAfterAnAnswer(t *testing.T) {
	realCLI(t)
	home := realHome(t)
	e := harness.New(t, harness.WithHome(home), harness.WithProvider(claudecode.New(home, nil)),
		harness.WithConfig(func(c *app.Config) { realWaits(c); c.QuestionWait = 20 * time.Second }), harness.WithWait(5*time.Minute))
	topic := e.Say(0, "Before anything else, ask me with the AskUserQuestion tool which colour I like, with exactly two "+
		"options: red and blue. Then reply with one sentence that names the colour I picked.")
	var reply int64
	e.Until("the reply to start", func() bool {
		for _, m := range e.ChatMessages(topic) {
			if m.Role == "owner" && m.Process != 0 {
				reply = m.Process
			}
		}
		return reply != 0
	})
	stopped := e.WaitState(reply, "waiting:answer", "done", "error")
	if stopped.State != "waiting:answer" {
		t.Fatalf("the reply stops for the owner's answer: %+v", stopped)
	}
	q := e.WaitAsk()
	if q.Kind != "question" {
		t.Fatalf("the reply asks a question: %+v", q)
	}
	e.Answer(q.ID, "blue")
	said := masterReplies(e, topic, 1)
	if !strings.Contains(strings.ToLower(said[len(said)-1].Text), "blue") {
		t.Fatalf("the session goes on with the answer in its topic: %+v", said)
	}
	var v struct {
		Messages []struct {
			Role     string
			Answered []struct{ Question, Answer string }
		}
	}
	e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &v)
	for _, m := range v.Messages {
		if m.Role == "owner" && len(m.Answered) == 1 && m.Answered[0].Answer == "blue" {
			return
		}
	}
	t.Fatalf("the topic keeps the question answered: %+v", v)
}
