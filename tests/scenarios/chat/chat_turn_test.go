package chat

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"deck2/internal/app"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

func chatBlock(e *harness.Env, filter string) harness.ChatD5 {
	e.T.Helper()
	return harness.BlockData[harness.ChatD5](e.T, harness.ChatData(e.T, e.Screen("", "chat", map[string]any{"filter": filter})))
}

// TestAnEmptyTopicSuggestsWhatTheModuleOfTheScreenDoes: a topic without messages suggests the commands of the module
// of the owner's screen that take no input, its agents first; none on a screen of deck or once the topic has messages.
func TestAnEmptyTopicSuggestsWhatTheModuleOfTheScreenDoes(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "ok"} }))
	e.Project("jobs", harness.ScriptManifest("run", "", ""))
	c := chatBlock(e, `{"b0": {"topic": "new", "project": "jobs"}}`)
	if len(c.Suggest) != 2 || c.Suggest[0].Text != "Publish" || c.Suggest[0].Icon != "sparkles" || c.Suggest[1].Text != "Run" || c.Suggest[1].Icon != "player-play" {
		t.Fatalf("the commands of the module, its agents first: %+v", c.Suggest)
	}
	if c := chatBlock(e, `{"b0": {"topic": "new"}}`); len(c.Suggest) != 0 {
		t.Fatalf("a screen of deck suggests nothing: %+v", c.Suggest)
	}
	topic := e.Say(0, "hello")
	e.MasterSaid(topic, 1)
	if c := chatBlock(e, fmt.Sprintf(`{"b0": {"topic": "%d", "project": "jobs"}}`, topic)); len(c.Suggest) != 0 {
		t.Fatalf("a topic with messages suggests nothing: %+v", c.Suggest)
	}
}

// TestTheTopicShowsWhatItsTurnWaitsToBeAllowed: a call of the turn that waits for the owner is a card of the topic
// with a yes that names it and a no, both held a few seconds; the yes lets the turn go on.
func TestTheTopicShowsWhatItsTurnWaitsToBeAllowed(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "x"}`) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.N == 1 {
			out, _ := c.Tool(ctx, "notes__post", map[string]any{"id": "a", "text": "hi"})
			return provider.Result{Text: "asked: " + out}
		}
		return provider.Result{Text: "posted"}
	}), harness.WithConfig(

		harness.WithTTL))

	e.Project("notes", harness.PostManifest(svc.URL, ""))
	e.Secret("notes", "svc", "k")
	topic := e.Say(0, "post a note")
	filter := fmt.Sprintf(`{"b0": {"topic": "%d"}}`, topic)
	var c harness.ChatD5
	e.Until("the call to wait in the topic", func() bool { c = chatBlock(e, filter); return len(c.Asks) == 1 })
	a := c.Asks[0]
	if a.Kind != "call" || len(a.Actions) < 2 {
		t.Fatalf("the waiting call with its buttons: %+v", a)
	}
	yes, no := a.Actions[0], a.Actions[1]
	if yes.Verb != "allow" || !yes.Primary || !yes.Hold || !strings.HasPrefix(yes.Label, "Allow once: ") || yes.Until == "" || yes.Command != "deck.ask_answer" ||
		no.Verb != "deny_kept" || no.Primary || !no.Hold || a.Actions[2].Verb != "allow_work" || a.Actions[3].Verb != "allow_always" {
		t.Fatalf("a yes once that names the call and a kept no, then for this work and always, all held: %+v", a.Actions)
	}
	e.Must(yes.Command, yes.Params, nil)
	e.Until("the call made", func() bool { return len(svc.Requests()) == 1 })
	e.Until("the card gone", func() bool { return len(chatBlock(e, filter).Asks) == 0 })
}

// TestAStoppedReplySaysHowFarItGotAndGoesOnOnItsOwnModel: a reply the owner stopped says so with its steps and last
// words, and goes on on its own model; a broken one names why in words.
func TestAStoppedReplySaysHowFarItGotAndGoesOnOnItsOwnModel(t *testing.T) {
	t.Parallel()
	var turns atomic.Int32
	stepped := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch turns.Add(1) {
		case 1:
			c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: "Reading the notes"})
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t1", Title: "projects_list", Text: "{}"})
			close(stepped)
			<-ctx.Done()
			return provider.Fail(fault.TaskFailed, "stopped")
		case 2:
			if !strings.Contains(c.Req.Prompt, "This continues process") {
				return provider.Result{Text: "not told"}
			}
			return provider.Result{Text: "went on"}
		}
		return provider.Fail(fault.TaskFailed, "it broke")
	}))

	topic := e.Say(0, "read the notes")
	filter := fmt.Sprintf(`{"b0": {"topic": "%d"}}`, topic)
	var open []struct{ ID int64 }
	e.Until("the reply to run", func() bool {
		e.Must("deck.processes_list", map[string]any{"open": true}, &open)
		return len(open) == 1 && turns.Load() == 1
	})
	<-stepped
	e.Must("deck.process_stop", map[string]any{"process": open[0].ID}, nil)
	var c harness.ChatD5
	e.Until("the stopped reply", func() bool {
		c = chatBlock(e, filter)
		return len(c.Messages) > 0 && c.Messages[0].Reply != nil && c.Messages[0].Reply.Cut != nil
	})
	cut := c.Messages[0].Reply.Cut
	if !cut.Stopped || cut.Steps != 1 || cut.Said != "Reading the notes" || len(cut.Retry) != 1 || cut.Retry[0].Verb != "continue" || cut.Retry[0].Params["provider"] != "fake" {
		t.Fatalf("a stopped reply with its steps, last words and one way on: %+v", cut)
	}
	if code, _ := e.Call("deck.chat_retry", map[string]any{"message": c.Messages[0].ID, "provider": "other"}); code == 200 {
		t.Fatal("a stopped reply goes on on its own model only")
	}
	e.Must(cut.Retry[0].Command, cut.Retry[0].Params, nil)
	if said := e.MasterSaid(topic, 1); said[0].Text != "went on" {
		t.Fatalf("the reply goes on, told what the stopped one did: %+v", said)
	}
	e.Say(topic, "and again")
	e.Until("the broken reply", func() bool {
		c = chatBlock(e, filter)
		m := c.Messages[len(c.Messages)-1]
		if m.Reply != nil && m.Reply.Cut != nil {
			cut = m.Reply.Cut
			return true
		}
		return false
	})
	if cut.Stopped || cut.Reason != "the agent reported an error" || len(cut.Retry) != 1 || cut.Retry[0].Verb != "retry" {
		t.Fatalf("a broken reply names why in words and the other model: %+v", cut)
	}
}

// TestTheChatMarksAPaidModelAndShowsOneLineACall: only a model priced in deck's settings is paid; a turn reads one line
// a call, none for deck's inner calls, and it and its reply carry their model's logo. spec: MST-008
func TestTheChatMarksAPaidModelAndShowsOneLineACall(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	f := harness.NewACP(t)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t1", Title: "projects_list", Text: "{}"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "t1", Status: "completed"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t2", Title: gateway.PermissionTool(), Text: `{"tool_name": "Read"}`})
		c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "t2", Status: "completed"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t3", Title: "Read", Text: `{"file_path": "a"}`})
		c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "t3", Status: "completed"})
		select {
		case <-release:
		case <-ctx.Done():
		}
		return provider.Result{Text: "read"}
	}), harness.WithConfig(func(c *app.Config) { c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")} }))
	// Two agent models of a connection, one priced and one on a subscription, without a self-check of their agent.
	e.SQL(`INSERT INTO connection (workspace_id, name, url) VALUES (1, 'cloud', 'https://api.example/v1');
		INSERT INTO model (workspace_id, connection_id, name, model, agent, input_usd, output_usd) SELECT 1, id, 'priced', 'gpt-5', 'goose', 1, 4 FROM connection WHERE name = 'cloud';
		INSERT INTO model (workspace_id, connection_id, name, model, agent, input_usd, subscription) SELECT 1, id, 'monthly', 'glm-5', 'goose', 1, 1 FROM connection WHERE name = 'cloud'`)

	var marks struct {
		Models  []string          `json:"models"`
		Logos   map[string]string `json:"logos"`
		Paid    map[string]bool   `json:"paid"`
		Modules any               `json:"modules"`
	}
	e.Must("deck.chat_topics_list", nil, &marks)
	if !slices.Contains(marks.Models, "priced") || !slices.Contains(marks.Models, "monthly") {
		t.Fatalf("the models of the master's replies: %+v", marks)
	}
	if !marks.Paid["priced"] || marks.Paid["monthly"] || marks.Paid["fake"] || len(marks.Paid) != 1 {
		t.Fatalf("only the model priced in deck's settings is paid: %+v", marks.Paid)
	}
	if !strings.Contains(marks.Logos["priced"], "gpt-5") || !strings.Contains(marks.Logos["monthly"], "glm-5") || marks.Logos["fake"] != "fake" {
		t.Fatalf("each model gives the words of its mark: %+v", marks.Logos)
	}
	if marks.Modules != nil {
		t.Fatalf("the topics have no module filter: %+v", marks.Modules)
	}

	topic := e.Say(0, "read the notes")
	var turn struct {
		Turn *struct {
			Logo  string `json:"logo"`
			Lines []struct {
				Kind  string `json:"kind"`
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"lines"`
		} `json:"turn"`
	}
	in := map[string]any{"topic": strconv.FormatInt(topic, 10)}
	e.Until("the turn's calls", func() bool {
		e.Must("deck.chat_turn_get", in, &turn)
		return turn.Turn != nil && len(turn.Turn.Lines) >= 4
	})
	var calls []string
	for _, l := range turn.Turn.Lines {
		if l.ID == "t2" {
			t.Fatalf("no line of deck's inner call: %+v", turn.Turn.Lines)
		}
		if l.Kind == "tool" {
			calls = append(calls, l.Title)
		}
	}
	if len(calls) != 2 || calls[0] != "projects_list" || calls[1] != "Read" || turn.Turn.Logo != "fake" {
		t.Fatalf("one line a call of the agent and the logo of the turn's model: %+v", turn.Turn)
	}
	close(release)
	said := e.MasterSaid(topic, 1)
	var chat struct {
		Messages []struct {
			ID   int64 `json:"id"`
			Work *struct {
				Provider string `json:"provider"`
				Logo     string `json:"logo"`
				Steps    int64  `json:"steps"`
			} `json:"work"`
		} `json:"messages"`
	}
	var work *struct {
		Provider string `json:"provider"`
		Logo     string `json:"logo"`
		Steps    int64  `json:"steps"`
	}
	e.Until("the reply's work", func() bool {
		e.Must("deck.chat_get", in, &chat)
		for _, m := range chat.Messages {
			if m.ID == said[0].ID {
				work = m.Work
			}
		}
		return work != nil
	})
	if work.Logo != "fake" || work.Provider != "fake" || work.Steps != 2 {
		t.Fatalf("the reply's work names its model with its logo and counts the agent's calls only: %+v", work)
	}
}

// TestATurnSaysWhatItDoesNow: a turn says what it does now in the owner's words, naming no command or tool, with its
// kind; its retry after it broke names the other provider, the main button. spec: SCR-016, DMST-008
func TestATurnSaysWhatItDoesNow(t *testing.T) {
	t.Parallel()
	next := make(chan struct{})
	var turns atomic.Int32
	main := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if turns.Add(1) > 1 {
			return provider.Result{Text: "again"}
		}
		step := func() bool {
			select {
			case <-next:
				return true
			case <-ctx.Done():
				return false
			}
		}
		calls := []struct{ id, title string }{{"t1", "document_get"}, {"t2", "web_search"}, {"t3", "Write"}}
		if !step() {
			return provider.Fail(fault.TaskFailed, "stopped")
		}
		for i, call := range calls {
			if i > 0 {
				c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: calls[i-1].id, Status: "completed"})
			}
			c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: call.id, Title: call.title, Text: "{}"})
			if !step() {
				return provider.Fail(fault.TaskFailed, "stopped")
			}
		}
		return provider.Fail(fault.TaskFailed, "it broke")
	}}
	other := &harness.Fake{ProviderName: "other", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "Done on other."}
	}}
	e := harness.New(t, harness.WithProvider(main, other))
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "master", "command": "reply", "models": []string{"fake", "other"}}, nil)
	topic := e.Say(0, "find and write it down")
	in := map[string]any{"topic": strconv.FormatInt(topic, 10)}
	var turn struct {
		Turn *struct {
			State string `json:"state"`
			Now   struct {
				Text string `json:"text"`
				Act  string `json:"act"`
			} `json:"now"`
		} `json:"turn"`
	}
	for _, want := range []struct{ act, text, tool string }{
		{"think", "thinks", ""}, {"read", "calls «Get document»", "document_get"},
		{"search", "searches the web", "web_search"}, {"write", "writes a file", "Write"},
	} {
		e.Until("the turn to "+want.act, func() bool {
			e.Must("deck.chat_turn_get", in, &turn)
			return turn.Turn != nil && turn.Turn.State == "running" && turn.Turn.Now.Act == want.act
		})
		now := turn.Turn.Now
		if now.Text != want.text || want.tool != "" && strings.Contains(now.Text, want.tool) || strings.ContainsAny(now.Text, "_.") {
			t.Fatalf("what the turn does now in the owner's words, naming no command or tool: %+v, want %+v", now, want)
		}
		next <- struct{}{}
	}
	var chat struct {
		Messages []struct {
			Reply *struct {
				Cut *struct {
					Retry []struct {
						Label, Verb string
						Primary     bool
						Params      map[string]any
					} `json:"retry"`
				} `json:"cut"`
			} `json:"reply"`
		} `json:"messages"`
	}
	e.Until("the broken turn", func() bool {
		e.Must("deck.chat_get", in, &chat)
		return len(chat.Messages) == 1 && chat.Messages[0].Reply != nil && chat.Messages[0].Reply.Cut != nil
	})
	retry := chat.Messages[0].Reply.Cut.Retry
	if len(retry) != 1 || retry[0].Label != "Answer on other" || retry[0].Verb != "retry" || !retry[0].Primary || retry[0].Params["provider"] != "other" {
		t.Fatalf("the retry names the other provider and is the main button: %+v", retry)
	}
}
