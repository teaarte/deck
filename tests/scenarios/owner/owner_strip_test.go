package owner

import (
	"encoding/json"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// stripRead is what the strip's widget gives: the attention as the island's, Today's first line, and the raw data.
type stripRead struct {
	Attention string
	Today     []struct{ Kind, Title string }
	Raw       string
	Nodes     string
}

// strip reads deck's strip widget as the client does.
func strip(e *harness.Env) stripRead {
	e.T.Helper()
	var m map[string]json.RawMessage
	e.Must("deck.widget_get", map[string]any{"widget": "strip"}, &m)
	parts := harness.ChatParts(e.T, m)
	r := stripRead{Attention: string(parts["attention"]), Raw: string(m["data"]), Nodes: string(m["nodes"])}
	if err := json.Unmarshal(parts["today"], &r.Today); err != nil {
		e.T.Fatalf("the strip gives Today's line: %v %s", err, m["data"])
	}
	return r
}

// islandAttention is the attention the island's widget gives, as written.
func islandAttention(e *harness.Env) string {
	e.T.Helper()
	var m map[string]json.RawMessage
	e.Must("deck.widget_get", map[string]any{"widget": "island"}, &m)
	return string(harness.ChatParts(e.T, m)["attention"])
}

// TestTheStripHoldsTodayAndTheChat: the strip's widget gives Today's first line and deck's one attention, the same
// the island gives, calm and with a decision waiting; screen_get no longer sizes a screen to a card.
func TestTheStripHoldsTodayAndTheChat(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)

	same := func(why string) stripRead {
		t.Helper()
		var lines []struct{ Kind, Title string }
		e.Must("deck.today_get", nil, &lines)
		r := strip(e)
		if len(lines) == 0 || len(r.Today) != 1 || r.Today[0] != lines[0] {
			t.Fatalf("%s: the strip's line is Today's first: %+v, Today %+v", why, r.Today, lines)
		}
		if island := islandAttention(e); r.Attention == "" || r.Attention != island {
			t.Fatalf("%s: the strip's attention is the island's: %s, island %s", why, r.Attention, island)
		}
		return r
	}
	calm := same("calm")
	if !strings.Contains(calm.Attention, `"state":"idle"`) {
		t.Fatalf("a calm deck has a calm strip: %s", calm.Attention)
	}
	if !strings.Contains(calm.Nodes, `"asks"`) || !strings.Contains(calm.Nodes, `"processes"`) || !strings.Contains(calm.Nodes, `"feed"`) {
		t.Fatalf("the strip follows the topics of its reads: %s", calm.Nodes)
	}

	asks := pressAsks(e, pressRun(e, "picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}))
	if len(asks) != 1 {
		t.Fatalf("the run waits for one call: %+v", asks)
	}
	r := same("a decision waits")
	if !strings.Contains(r.Attention, `"state":"ask"`) || !strings.Contains(r.Attention, `"count":1`) || r.Today[0].Kind != "asks" {
		t.Fatalf("the strip says the decision first, counted: %s %+v", r.Attention, r.Today)
	}
	for _, leak := range []string{`"process"`, `"open"`, "assignment_set", "openrouter.ai", "127.0.0.1"} {
		if strings.Contains(r.Raw, leak) {
			t.Fatalf("the strip holds nothing internal, %s: %s", leak, r.Raw)
		}
	}

	e.Refused("deck.screen_get", map[string]any{"screen": "cockpit", "widget": "2x1"}, 422, "widget")
}
