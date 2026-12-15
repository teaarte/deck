package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestARefusalReadsInTheOwnersWords (SCR-034, SCR-041): a step the owner's no refused reaches Today as one line in the
// owner's words and language with the module's title in it, once; the process, commands and refusal are its details.
func TestARefusalReadsInTheOwnersWords(t *testing.T) {
	t.Parallel()
	// The run hands its result in and then ends with it.
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		_, _ = c.Tool(ctx, "result_submit", map[string]any{"result": map[string]any{"n": 1}})
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	m := harness.TestManifest([]string{harness.AgentCommand("collect", ""), harness.AgentCommand("send", harness.ProcessField)},
		[]string{`{"command": "send", "after": "collect"}`})
	m = harness.ManifestWith(strings.Replace(m, `"triggers": [`, `"rights": [{"right": "send", "what": ["send"], "why": "sends the letters"}], "triggers": [`, 1),
		`"title": "Weekly mailer", "i18n": {"ru": {"Weekly mailer": "Rassylka"}}`)
	p := e.Project("mailer", m)
	e.Must("deck.right_set", map[string]any{"project": "mailer", "right": "send", "subject": "send", "answer": "no"}, nil)
	run := e.Run(p, "collect")
	e.WaitState(run, "done")

	type note struct {
		Text, Details, Module string
		Repeats               int64
	}
	notes := func(c harness.Client) []note {
		var feed []note
		c.Must("deck.feed_list", map[string]any{"kind": "note", "project": "mailer"}, &feed)
		return feed
	}
	e.Until("the note of the refused step", func() bool { return len(notes(e.In(""))) == 1 })
	// What the run's finish starts is over.
	e.Settle()
	ru := words.In("ru")
	for _, c := range []struct {
		lang, line string
	}{
		{"", "Weekly mailer did not go on: you said no to sending in your name"},
		{"ru", fmt.Sprintf(ru["%s did not go on: %s"], "Rassylka", ru["you said no to sending in your name"])},
	} {
		got := notes(e.In(c.lang))[0]
		if got.Repeats > 1 {
			t.Fatalf("one refused step is one note, not told again: %+v", got)
		}
		if got.Text != c.line || strings.Contains(got.Text, "deck:") || strings.Contains(got.Text, "#") ||
			strings.Contains(got.Text, "collect") || strings.Contains(got.Text, "send ") {
			t.Fatalf("%q: the line in the owner's words with the module's title, no deck: and no id: %q, want %q", c.lang, got.Text, c.line)
		}
		if !strings.Contains(got.Details, "process #") || !strings.Contains(got.Details, "send") || !strings.Contains(got.Details, "said no") {
			t.Fatalf("%q: the process, the commands and the refusal stand under details: %+v", c.lang, got)
		}
	}

	was := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "cockpit", "What was", nil)["items"])
	shown := false
	for _, it := range was {
		if it.Title == "Weekly mailer did not go on: you said no to sending in your name" {
			shown = strings.Contains(it.Details, "process #")
		}
	}
	if !shown {
		t.Fatalf("Today shows the line with its details under it: %+v", was)
	}
}
