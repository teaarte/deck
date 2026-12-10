package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// islandAsk is an open ask the island gives, in deck's one shape of an ask.
type islandAsk struct {
	ID       int64            `json:"id"`
	Kind     string           `json:"kind"`
	Headline string           `json:"headline"`
	Topic    int64            `json:"topic"`
	Later    bool             `json:"later"`
	Actions  []map[string]any `json:"actions"`
	// Shown are what the ask's card draws beside its yes, as on Today and in the chat; details fold behind a press.
	Shown askShown `json:"-"`
}

// askShown are the fields of an ask its card draws: why it waits, what a yes changes, and the folded details.
type askShown struct {
	Waits   string `json:"waits"`
	Change  string `json:"change"`
	Where   string `json:"where"`
	Diff    string `json:"diff"`
	Details string `json:"details"`
}

// islandRead is what the island's widget gives: the attention's state, the count of every ask not set aside as the
// pill counts them, a page of the open asks, and the raw data.
type islandRead struct {
	State string
	Count int64
	Ask   []islandAsk
	// Raw is the island's data without the folded details of its ask.
	Raw   string
	Nodes string
}

// island reads deck's island widget as the client does.
func island(e *harness.Env) islandRead {
	e.T.Helper()
	var m map[string]json.RawMessage
	e.Must("deck.widget_get", map[string]any{"widget": "island"}, &m)
	parts := harness.ChatParts(e.T, m)
	var r islandRead
	var state string
	if err := json.Unmarshal(parts["state"], &state); err != nil {
		e.T.Fatalf("the island gives the attention's state: %v %s", err, m["data"])
	}
	var shown []askShown
	if json.Unmarshal(parts["asks"], &r.Ask) != nil || json.Unmarshal(parts["asks"], &shown) != nil {
		e.T.Fatalf("the island gives the open asks: %s", m["data"])
	}
	raw := string(m["data"])
	for i := range r.Ask {
		r.Ask[i].Shown = shown[i]
		folded, _ := json.Marshal(shown[i].Details)
		raw = strings.ReplaceAll(raw, string(folded), `""`)
	}
	if err := json.Unmarshal(parts["waiting"], &r.Count); err != nil {
		e.T.Fatalf("the island counts what waits: %v %s", err, m["data"])
	}
	r.State, r.Raw, r.Nodes = state, raw, string(m["nodes"])
	return r
}

// TestTheIslandShowsWhatNeedsTheOwnerFirst: the island's widget gives the attention's state, its count and the open
// asks with what a yes changes and its own buttons, answered by a press; then the failure, the note, the run, a question.
func TestTheIslandShowsWhatNeedsTheOwnerFirst(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	defer close(release)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if strings.Contains(c.Req.Prompt, "which way") {
			c.Tool(ctx, "chat_block_show", map[string]any{"block": `{"type": "choice", "title": "Way", "options": [{"label": "Train"}, {"label": "Plane"}]}`})
			return provider.Result{}
		}
		var in struct{ Clip string }
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			_ = json.Unmarshal([]byte(m[1]), &in)
		}
		switch in.Clip {
		case "slow":
			select {
			case <-release:
			case <-ctx.Done():
			}
		case "broken":
			return provider.Fail(fault.TaskFailed, "the cutter is down")
		}
		return provider.Result{Text: "cut"}
	}))
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("clips", cutModule)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)

	if r := island(e); r.State != "idle" || r.Count != 0 || len(r.Ask) != 0 {
		t.Fatalf("a calm deck has a calm island: %+v", r)
	}
	broken := e.Start("clips", "cut", map[string]any{"clip": "broken"})
	e.WaitState(broken, "error")
	slow := e.Start("clips", "cut", map[string]any{"clip": "slow"})
	e.WaitState(slow, "running")
	e.Must("deck.owner_notify", map[string]any{"project": "films", "text": "a new video is ready"}, nil)
	first := pressAsks(e, pressRun(e, "picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}))
	second := pressAsks(e, pressRun(e, "picker", "deck.model_set", map[string]any{"connection": "openrouter", "model": "llama", "kind": "text"}))
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("each run waits for one call: %+v %+v", first, second)
	}

	r := island(e)
	if r.State != "ask" || r.Count != 2 || len(r.Ask) != 2 || r.Ask[0].ID != first[0].ID || r.Ask[1].ID != second[0].ID || r.Ask[0].Kind != "call" || r.Ask[0].Headline == "" {
		t.Fatalf("what waits comes first, counted, with the open asks oldest first: %+v", r)
	}
	var asks []askShown
	e.Must("deck.asks_list", nil, &asks)
	if len(asks) != 2 || r.Ask[0].Shown != asks[0] || r.Ask[1].Shown != asks[1] || asks[0].Change == "" || asks[0].Details == "" {
		t.Fatalf("the island's ask shows what a yes changes, its details folded, as Today does: %+v %+v", r.Ask[0].Shown, asks)
	}
	for _, leak := range []string{`"process"`, `"by"`, `"command":"deck.assignment_set"`, `"open"`, `"record"`, `"payload"`, `"who"`,
		"assignment_set", "model_set", "openrouter.ai", "127.0.0.1", "localhost"} {
		if strings.Contains(r.Raw, leak) {
			t.Fatalf("the island holds nothing internal outside its folded details, %s: %s", leak, r.Raw)
		}
	}
	if !strings.Contains(r.Nodes, `"asks"`) || !strings.Contains(r.Nodes, `"processes"`) || !strings.Contains(r.Nodes, `"feed"`) {
		t.Fatalf("the island follows the topics of its reads: %s", r.Nodes)
	}

	press := func(a islandAsk, key string) {
		t.Helper()
		var allow map[string]any
		for _, b := range a.Actions {
			if b["verb"] == "allow" {
				allow = b
			}
		}
		if allow == nil || a.Actions[len(a.Actions)-1]["verb"] != "later" {
			t.Fatalf("the island's buttons are the ask's own, later last: %+v", a.Actions)
		}
		params, _ := allow["params"].(map[string]any)
		e.Pressing(key).Must(allow["command"].(string), params, nil)
		var command string
		// The key of a press is deck's own, shown nowhere.
		e.SQLRow(`SELECT command FROM call_key WHERE key = ?`, key).Scan(&command)
		if command != "deck.ask_answer" {
			t.Fatalf("the answer by the island's button is the owner's press: %q", command)
		}
	}
	press(r.Ask[0], "island-1")
	e.Until("the second ask after the first", func() bool {
		r = island(e)
		return r.State == "ask" && r.Count == 1 && len(r.Ask) == 1 && r.Ask[0].ID == second[0].ID
	})
	press(r.Ask[0], "island-2")

	want := func(state string) {
		t.Helper()
		e.Until(fmt.Sprintf("the island says %s", state), func() bool {
			r = island(e)
			return r.State == state && len(r.Ask) == 0
		})
	}
	want("error")
	e.Must("deck.process_dismiss", map[string]any{"process": broken}, nil)
	want("done")
	var notes []struct{ ID int64 }
	e.Must("deck.feed_list", map[string]any{"kind": "note", "unread": true}, &notes)
	for _, n := range notes {
		e.Must("deck.feed_mark_read", map[string]any{"entry": n.ID}, nil)
	}
	want("working")
	release <- struct{}{}
	e.WaitState(slow, "done")
	want("idle")

	topic := e.Say(0, "which way")
	e.Until("a question of the chat on the island, with the topic it waits in", func() bool {
		r = island(e)
		return r.State == "ask" && len(r.Ask) == 1 && r.Ask[0].Kind == "question" && r.Ask[0].Topic == topic
	})
}

// TestTheIslandCountsEveryAskBeyondItsPage: the island's count is every ask that waits, while its list is a page.
// spec: SCR-036
func TestTheIslandCountsEveryAskBeyondItsPage(t *testing.T) {
	t.Parallel()
	ag := &harness.SeqAgent{}
	e := harness.New(t, harness.WithAgent(ag.Script))
	e.Project("web", strings.Replace(harness.BrowserManifest(`{"read": ["mail.example"]}`), `"executor": {"type": "agent"`, `"runs": "many", "executor": {"type": "agent"`, 1))
	for i := range 45 {
		e.Start("web", "browse", harness.Steps(harness.Step{Tool: "browser_login_request",
			Args: map[string]any{"url": fmt.Sprintf("https://mail%d.example/login", i), "why": "a sign-in form"}}))
	}
	e.Until("45 asks wait", func() bool { return len(e.Asks()) == 45 })
	if r := island(e); r.State != "ask" || r.Count != 45 || len(r.Ask) != 40 {
		t.Fatalf("the island counts all 45 asks and lists a page of 40: %s %d %d", r.State, r.Count, len(r.Ask))
	}
}

// TestTheIslandSaysNoModelCanWorkAsAnAgent: while no model works as an agent the island's read holds the line that
// says so, whose button opens the adding of an account; once one works, the first setup with Deki takes its place.
func TestTheIslandSaysNoModelCanWorkAsAnAgent(t *testing.T) {
	t.Parallel()
	// spec: MST-032, DMST-027
	e := harness.New(t)
	type line struct {
		Kind, Title string
		Actions     []map[string]any
	}
	first := func() line {
		t.Helper()
		var m map[string]json.RawMessage
		e.Must("deck.widget_get", map[string]any{"widget": "island"}, &m)
		var lines []line
		if err := json.Unmarshal(harness.ChatParts(t, m)["today"], &lines); err != nil || len(lines) != 1 {
			t.Fatalf("the island gives the first line of Today: %v %s", err, m["data"])
		}
		return lines[0]
	}
	var models struct {
		Models []struct{ Name, Agent string }
	}
	e.Must("deck.models_list", nil, &models)
	agents := 0
	for _, m := range models.Models {
		if m.Agent != "" {
			agents++
			// The self-check of each agent of the test says what a CLI signed out says.
			e.SQL(`INSERT INTO health (subject, status, error) VALUES (?, 'needs_login', 'not signed in')`, "provider:"+m.Name)
		}
	}
	if agents == 0 {
		t.Fatal("the test's deck has agents to sign out")
	}
	l := first()
	last := len(l.Actions) - 1
	if l.Kind != "access" || l.Title != "No model can work as an agent yet" || last < 0 || l.Actions[last]["screen"] != "settings" ||
		fmt.Sprint(l.Actions[last]["params"]) != "map[dialog:account tab:Models]" || l.Actions[last]["label"] != "Add an API key" {
		t.Fatalf("while no model works the island says so and its last button adds a key: %+v", l)
	}
	var start []line
	e.Must("deck.today_start_list", nil, &start)
	if len(start) != 1 || start[0].Kind != l.Kind || start[0].Title != l.Title {
		t.Fatalf("the island's line is the one Today starts with: %+v", start)
	}
	// The self-checks of the agents say they work again.
	e.SQL(`DELETE FROM health WHERE subject LIKE 'provider:%'`)
	if l := first(); l.Kind != "setup" || l.Title != "Set deck up with Deki" || len(l.Actions) != 1 || l.Actions[0]["command"] != "deck.chat_send" {
		t.Fatalf("once a model works the island offers the first setup with Deki: %+v", l)
	}
}
