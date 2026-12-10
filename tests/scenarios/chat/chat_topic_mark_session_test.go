package chat

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestANewSessionOfAMarkedTopicStartsUnmarked: an attached file marks its session; a new session of the topic starts
// unmarked, saves a module's prompt freely and stays so; a marked summary it is retold marks it.
func TestANewSessionOfAMarkedTopicStartsUnmarked(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	saved := ""
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "reply" && strings.Contains(c.Req.Prompt, "save now") {
			out, _ := c.Tool(ctx, "document_save", map[string]any{"project": "plain", "name": "prompt.md", "kind": "prompt", "text": "New words."})
			mu.Lock()
			saved = out
			mu.Unlock()
		}
		return provider.Result{Text: "ok"}
	}))
	e.Project("plain", harness.PlainManifest)
	file := e.Upload("master", "page.txt", "text/plain", "a page")
	topic := e.Say(0, "look at this", map[string]any{"files": []string{fmt.Sprint(file)}})
	e.MasterSaid(topic, 1)
	if got := markOf(e, lastReply(e)); got != "files given with the message" {
		t.Fatalf("the turn that takes an attached file is marked: %q", got)
	}
	e.Say(topic, "and then?")
	e.MasterSaid(topic, 2)
	if got := markOf(e, lastReply(e)); got == "" {
		t.Fatal("a turn of the same session is marked")
	}
	// A session deck holds no more, as when the topic goes on with another model.
	e.SQL(`DELETE FROM chat_session WHERE topic_id = ?`, topic)
	e.Say(topic, "save now")
	e.MasterSaid(topic, 3)
	if got := markOf(e, lastReply(e)); got != "" {
		t.Fatalf("a new session of the topic starts unmarked: %q", got)
	}
	mu.Lock()
	out := saved
	mu.Unlock()
	var d struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "plain", "name": "prompt.md"}, &d)
	if strings.Contains(out, "waiting") || d.Text != "New words." {
		t.Fatalf("the unmarked turn saves the module's prompt freely: %s %q", out, d.Text)
	}
	e.Say(topic, "anything else?")
	e.MasterSaid(topic, 4)
	if got := markOf(e, lastReply(e)); got != "" {
		t.Fatalf("the new session's next turn is not marked by what an older session read: %q", got)
	}
	name := fmt.Sprintf("topics/%d/summary.md", topic)
	e.Must("deck.document_save", map[string]any{"project": "master", "name": name, "kind": "doc", "text": "We looked at a page."}, nil)
	// Text from outside the summary's revision holds, seeded.
	e.SQL(`UPDATE document_revision SET untrusted = 'a page' WHERE document_id IN (SELECT id FROM document WHERE name = ?)`, name)
	// The session deck holds no more again.
	e.SQL(`DELETE FROM chat_session WHERE topic_id = ?`, topic)
	e.Say(topic, "one more")
	e.MasterSaid(topic, 5)
	if got, want := markOf(e, lastReply(e)), fmt.Sprintf("the memory of master (%s), written by a page", name); got != want {
		t.Fatalf("a new session is marked by the marked summary it is retold: %q, want %q", got, want)
	}
}

// lastReply is the newest reply process of the master.
func lastReply(e *harness.Env) int64 {
	e.T.Helper()
	var id int64
	// The reply, whose id the test does not hold.
	e.SQLRow(`SELECT MAX(id) FROM process WHERE command = 'reply'`).Scan(&id)
	return id
}

// markOf is where the text from outside a process read came from, as its row keeps it.
func markOf(e *harness.Env, id int64) string {
	e.T.Helper()
	var read string
	// deck shows the mark of a process only in the owner's words, so the test reads the phrase it keeps.
	e.SQLRow(`SELECT read_untrusted FROM process WHERE id = ?`, id).Scan(&read)
	return read
}
