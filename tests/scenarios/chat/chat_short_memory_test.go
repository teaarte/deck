package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// instruction is a memory fact of the owner's instruction for a while, ending on expires or, without it, never.
func instruction(name, body, expires string) string {
	end := ""
	if expires != "" {
		end = "expires: " + expires + "\n"
	}
	return "---\nname: " + name + "\ndescription: " + body + "\ntype: instruction\n" + end + "---\n\n" + body + "\n"
}

type heldRow struct {
	Document          int64
	Project, Name     string
	Description, Term string
	Until             string
}

func TestAnInstructionWithATermGoesWhenItEnds(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock(), harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "ok"}
	}))
	posts := e.Project("posts", harness.PlainManifest)
	end := harness.T0.Add(24 * time.Hour).Format(time.DateOnly)
	e.Must("deck.document_save", map[string]any{"project": "posts", "name": "memory/weather.md", "kind": "memory",
		"text": instruction("weather", "Watch the weather in Italy", end)}, nil)
	e.Must("deck.document_save", map[string]any{"name": "memory/short.md", "kind": "memory",
		"text": instruction("short", "Answer in short", "")}, nil)

	var held []heldRow
	e.Must("deck.memory_instructions_list", map[string]any{}, &held)
	if len(held) != 2 || held[0].Project != "master" && held[1].Project != "master" {
		t.Fatalf("the owner sees both instructions in force: %+v", held)
	}
	for _, h := range held {
		if h.Name == "weather" && (h.Until != end || h.Term != "until "+end) || h.Name == "short" && (h.Until != "" || h.Term != "until you cancel") {
			t.Fatalf("each says until when it holds: %+v", h)
		}
	}
	var m struct {
		Kinds []struct{ ID, Text, Meta string }
	}
	e.Must("deck.memory_map", map[string]any{}, &m)
	if len(m.Kinds) != 5 || m.Kinds[4].ID != "for_a_while" || !strings.HasPrefix(m.Kinds[4].Text, "2 instructions, ") || !strings.Contains(m.Kinds[4].Meta, end) {
		t.Fatalf("the scheme of memory kinds counts what is for a while and its nearest end: %+v", m.Kinds)
	}

	e.WaitState(e.Run(posts, "work"), "done")
	p := e.Fake.Calls()[len(e.Fake.Calls())-1].Prompt
	if !strings.Contains(p, "Instructions the owner gave project posts") || !strings.Contains(p, "Watch the weather in Italy") ||
		strings.Contains(p, "Answer in short") {
		t.Fatalf("a turn of the module gets its instruction in force, not the owner's:\n%s", p)
	}
	topic := e.Say(0, "hello")
	e.MasterSaid(topic, 1)
	if p := e.Fake.Calls()[len(e.Fake.Calls())-1].Prompt; !strings.Contains(p, "Instructions the owner gave you for a while") ||
		!strings.Contains(p, "Answer in short") || strings.Contains(p, "Watch the weather in Italy") {
		t.Fatalf("the master gets the owner's instruction, without an index line:\n%s", p)
	}

	e.Clock.Add(48 * time.Hour)
	e.WaitState(e.Run(posts, "work"), "done")
	if p := e.Fake.Calls()[len(e.Fake.Calls())-1].Prompt; strings.Contains(p, "Watch the weather in Italy") {
		t.Fatalf("the day after its term the instruction reaches no turn, before any sleep:\n%s", p)
	}
	e.Must("deck.memory_instructions_list", map[string]any{}, &held)
	if len(held) != 1 || held[0].Name != "short" {
		t.Fatalf("an ended instruction leaves the list: %+v", held)
	}

	e.Must("deck.document_delete", map[string]any{"document": held[0].Document}, nil)
	e.Must("deck.memory_instructions_list", map[string]any{}, &held)
	if len(held) != 0 {
		t.Fatalf("the owner's cancel ends it at once: %+v", held)
	}
	again := e.Say(0, "and now")
	e.MasterSaid(again, 1)
	if p := e.Fake.Calls()[len(e.Fake.Calls())-1].Prompt; strings.Contains(p, "Answer in short") {
		t.Fatalf("a cancelled instruction reaches no turn:\n%s", p)
	}
}
