package chat

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestATurnNamesTheRecentTopicsWithoutTheirText: a turn of a new topic is told the other topics the owner wrote in
// lately, newest first, by number, day and summary, with none of their text; a marked one does not mark it.
func TestATurnNamesTheRecentTopicsWithoutTheirText(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "ok"}
	}))
	file := e.Upload("master", "page.txt", "text/plain", "a page")
	first := e.Say(0, "alpha words of the first", map[string]any{"files": []string{fmt.Sprint(file)}})
	e.MasterSaid(first, 1)
	if markOf(e, lastReply(e)) == "" {
		t.Fatal("the first topic is marked by its file")
	}
	e.Must("deck.document_save", map[string]any{"project": "master", "name": fmt.Sprintf("topics/%d/summary.md", first), "kind": "doc", "text": "The first."}, nil)
	second := e.Say(0, "gamma words of the second")
	e.MasterSaid(second, 1)
	third := e.Say(0, "beta")
	e.MasterSaid(third, 1)
	var prompt string
	for _, c := range e.Fake.Calls() {
		if strings.Contains(c.Prompt, "beta") {
			prompt = c.Prompt
		}
	}
	lines := regexp.MustCompile(`(?m)^- topic (\d+), last written \d{4}-\d{2}-\d{2}, (.+)$`).FindAllStringSubmatch(prompt, -1)
	want := [][2]string{{fmt.Sprint(second), "no summary yet"}, {fmt.Sprint(first), fmt.Sprintf("summary topics/%d/summary.md", first)}}
	if len(lines) != 2 || lines[0][1] != want[0][0] || lines[0][2] != want[0][1] || lines[1][1] != want[1][0] || lines[1][2] != want[1][1] {
		t.Fatalf("the turn names the other topics, newest first, with their summaries: %q\n%s", lines, prompt)
	}
	if strings.Contains(prompt, "alpha words") || strings.Contains(prompt, "gamma words") || strings.Contains(prompt, "The first.") {
		t.Fatalf("no text of another topic goes into the turn:\n%s", prompt)
	}
	if got := markOf(e, lastReply(e)); got != "" {
		t.Fatalf("a marked other topic does not mark the turn: %q", got)
	}
}
