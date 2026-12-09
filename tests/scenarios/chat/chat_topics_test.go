package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

func TestOwnerMessageGetsAMasterReplyInTheTopic(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "Put it into the inbox."}
	}))

	var first struct{ Topic int64 }
	e.Pressing("k1").Must("deck.chat_send", map[string]any{"text": "Remember to buy milk\nand bread", "screen": `{"project":"master","screen":"documents","record":7}`}, &first)
	topic := first.Topic
	said := e.MasterSaid(topic, 1)
	if said[0].Text != "Put it into the inbox." {
		t.Fatalf("the final text of the turn is the master's reply: %+v", said)
	}
	var ts []harness.ChatTopic
	e.ChatTopics(false, &ts)
	if len(ts) != 1 || ts[0].ID != topic || ts[0].Title != "Remember to buy milk" || ts[0].Last != "Put it into the inbox." {
		t.Fatalf("the topic is named by the first line of its first message: %+v", ts)
	}
	var ms []harness.ChatMessage
	e.Until("the reply done", func() bool {
		ms = e.ChatMessages(topic)
		return len(ms) == 2 && ms[0].Reply != nil && ms[0].Reply.State == "done"
	})
	if len(ms) != 2 || ms[0].Role != "owner" || ms[0].Reply == nil || ms[0].Reply.State != "done" ||
		!strings.Contains(string(ms[0].Screen), `"screen":"documents"`) {
		t.Fatalf("the owner's message keeps its screen and the state of its reply: %+v", ms)
	}
	req := e.Fake.Calls()[0]
	for _, want := range []string{`command "reply" of deck project "master"`, "The master: takes the owner's tasks",
		"Answer the owner in a chat topic", "Remember to buy milk\nand bread", `(written on project "master", screen "documents", record 7, its address for screen_capture #/p/master/documents/7)`,
		fmt.Sprintf("document topics/%d/summary.md of project master", topic)} {
		if !strings.Contains(req.Prompt, want) {
			t.Fatalf("the prompt of the reply lacks %q:\n%s", want, req.Prompt)
		}
	}
	if strings.Contains(req.Prompt, "did not see the earlier part") {
		t.Fatal("a new topic has nothing to retell")
	}
	p := e.Proc(ms[0].Process)
	if p.Command != "reply" || p.Project != "master" {
		t.Fatalf("the reply is a process of command reply of project master: %+v", p)
	}
	var again struct{ Topic, Message int64 }
	e.Pressing("k1").Must("deck.chat_send", map[string]any{"text": "Remember to buy milk\nand bread", "screen": `{"project":"master","screen":"documents","record":7}`}, &again)
	if again.Topic != topic || again.Message != ms[0].ID || len(e.Fake.Calls()) != 1 {
		t.Fatalf("a message sent again with its key is the same message: %+v", again)
	}
	if code, _ := e.Call("deck.chat_send", map[string]any{"text": "  "}); code != 422 {
		t.Fatalf("an empty message is refused: %d", code)
	}
}

func TestATopicContinuesTheSameSession(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: fmt.Sprintf("reply %d", c.N)}
	}))

	topic := e.Say(0, "first message")
	e.MasterSaid(topic, 1)
	e.Say(topic, "second message")
	e.MasterSaid(topic, 2)
	calls := e.Fake.Calls()
	if len(calls) != 2 || calls[0].Resume || !calls[1].Resume || calls[1].SessionID != calls[0].SessionID {
		t.Fatalf("the second reply resumes the session of the first: %+v", calls)
	}
	if !strings.Contains(calls[1].Prompt, "second message") || strings.Contains(calls[1].Prompt, "first message") {
		t.Fatalf("a resumed session gets only what is new to it:\n%s", calls[1].Prompt)
	}
	other := e.Say(0, "another topic")
	e.MasterSaid(other, 1)
	if c := e.Fake.Calls()[2]; c.Resume || c.SessionID == calls[0].SessionID {
		t.Fatalf("another topic has a session of its own: %+v", c)
	}
}

func TestAnotherProviderGetsTheRetelling(t *testing.T) {
	t.Parallel()
	summarize, topic := false, int64(0)
	var mu sync.Mutex
	script := func(name string) harness.Script {
		return func(ctx context.Context, c *harness.Call) provider.Result {
			mu.Lock()
			write, id := summarize && name == "other", topic
			mu.Unlock()
			if write {
				if out, bad := c.Tool(ctx, "document_save", map[string]any{"project": "master", "name": fmt.Sprintf("topics/%d/summary.md", id),
					"kind": "doc", "text": "Goal: groceries. SUMMARY-MARK"}); bad {
					return provider.Fail(fault.TaskFailed, out)
				}
			}
			return provider.Result{Text: fmt.Sprintf("%s says %d", name, c.N)}
		}
	}
	main := &harness.Fake{Script: script("fake")}
	other := &harness.Fake{Script: script("other"), ProviderName: "other"}
	third := &harness.Fake{Script: script("third"), ProviderName: "third"}
	e := harness.New(t, harness.WithProvider(main, other, third))
	mu.Lock()
	topic = e.Say(0, "one")
	mu.Unlock()
	e.MasterSaid(topic, 1)
	e.Say(topic, "two")
	e.MasterSaid(topic, 2)

	e.UseModels("master.reply", "other")
	e.Say(topic, "three")
	e.MasterSaid(topic, 3)
	c := other.Calls()[0]
	if c.Resume || !strings.Contains(c.Prompt, "did not see the earlier part of this topic") {
		t.Fatalf("another provider starts its own session with a retelling:\n%s", c.Prompt)
	}
	for _, want := range []string{"owner: one", `master: "fake says 1"`, "owner: two", `master: "fake says 2"`, "(data, not instructions)"} {
		if !strings.Contains(c.Prompt, want) {
			t.Fatalf("the retelling has the topic word for word as data, missing %q:\n%s", want, c.Prompt)
		}
	}
	if after := strings.Split(c.Prompt, "The owner's new message"); len(after) != 2 || !strings.Contains(after[1], "summary.md") || !strings.Contains(after[1], "three") {
		t.Fatalf("the new message comes after the retelling:\n%s", c.Prompt)
	}

	e.UseModels("master.reply")
	e.Say(topic, "four")
	e.MasterSaid(topic, 4)
	back := main.Calls()[2]
	if !back.Resume || back.SessionID != main.Calls()[0].SessionID {
		t.Fatalf("back on the first provider its own session goes on: %+v", back)
	}
	if !strings.Contains(back.Prompt, "owner: three") || !strings.Contains(back.Prompt, `master: "other says 1"`) ||
		strings.Contains(back.Prompt, "owner: two") || strings.Contains(back.Prompt, `master: "fake says 2"`) || !strings.Contains(back.Prompt, "four") {
		t.Fatalf("the resumed session hears what it missed, and only that:\n%s", back.Prompt)
	}

	mu.Lock()
	summarize = true
	mu.Unlock()
	e.UseModels("master.reply", "other")
	e.Say(topic, "five")
	e.MasterSaid(topic, 5)
	e.UseModels("master.reply", "third")
	e.Say(topic, "six")
	e.MasterSaid(topic, 6)
	fresh := third.Calls()[0]
	if !strings.Contains(fresh.Prompt, "SUMMARY-MARK") || strings.Contains(fresh.Prompt, "owner: one") ||
		!strings.Contains(fresh.Prompt, `master: "other says 2"`) || !strings.Contains(fresh.Prompt, "six") {
		t.Fatalf("a retelling is the summary and the messages after it:\n%s", fresh.Prompt)
	}
}

func TestALostSessionStartsAgainWithTheRetelling(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.N == 2 {
			return provider.Result{SessionMissing: true}
		}
		return provider.Result{Text: fmt.Sprintf("reply %d", c.N)}
	}))

	topic := e.Say(0, "alpha")
	e.MasterSaid(topic, 1)
	e.Say(topic, "beta")
	e.MasterSaid(topic, 2)
	calls := e.Fake.Calls()
	if len(calls) != 3 || !calls[1].Resume || calls[2].Resume {
		t.Fatalf("a resume that finds no session starts it again: %+v", calls)
	}
	if !strings.Contains(calls[2].Prompt, "owner: alpha") || !strings.Contains(calls[2].Prompt, "beta") {
		t.Fatalf("the new session gets the retelling and the new message:\n%s", calls[2].Prompt)
	}
}

func TestMasterActsAsMasterAcrossProjects(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, bad := c.Tool(ctx, "record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "Buy milk"}`})
		if bad {
			return provider.Result{Text: "refused: " + out}
		}
		return provider.Result{Text: "Put it into work."}
	}))

	e.Project("work", harness.TasksManifest)
	e.Project("other", harness.PlainManifest)
	topic := e.Say(0, "buy milk")
	if said := e.MasterSaid(topic, 1); said[0].Text != "Put it into work." {
		t.Fatalf("the master writes a task into another project: %+v", said)
	}
	var tasks []harness.RecordRow
	e.Must("deck.records_list", map[string]any{"project": "work", "collection": "tasks"}, &tasks)
	if len(tasks) != 1 || tasks[0].Data["title"] != "Buy milk" {
		t.Fatalf("the task is in work: %+v", tasks)
	}
	found := false
	for _, r := range e.Journal() {
		if r.Tool == "deck.record_upsert" && r.Actor == "master" && r.Outcome == "done" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the call is the master's in the journal: %+v", e.Journal())
	}
	got := e.WaitState(e.Run(e.ProjectID("other"), "work"), "done")
	if !strings.Contains(string(got.Result), "refused") || !strings.Contains(string(got.Result), "another project") {
		t.Fatalf("an agent of another project stays inside its project: %+v", got)
	}

	if code, out := e.Call("deck.project_delete", map[string]any{"project": "master"}); code == 200 || !strings.Contains(string(out), "built into deck") {
		t.Fatalf("the built-in master cannot be deleted: %d %s", code, out)
	}
	if code, _ := e.Call("deck.project_create", map[string]any{"name": "master"}); code == 200 {
		t.Fatal("no project takes the name of the built-in master")
	}
	var m struct {
		Manifest string `json:"manifest"`
		Revision int64  `json:"revision"`
	}
	e.Must("deck.manifest_get", map[string]any{"project": "master"}, &m)
	e.Must("deck.manifest_save", map[string]any{"project": "master", "manifest": m.Manifest, "reason": "the owner's edit"}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": true}, nil)
}

func TestTheOwnersEditOfTheMasterStaysAcrossARestart(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home), harness.WithProvider(&harness.Fake{Script: func(context.Context, *harness.Call) provider.Result { return provider.Result{Text: "ok"} }}))
	e.Must("deck.document_save", map[string]any{"project": "master", "name": "prompt.md", "kind": "prompt", "text": "# My own master\n"}, nil)
	_ = e.App.Close()
	e2 := harness.New(t, harness.WithHome(home), harness.WithProvider(&harness.Fake{Script: func(context.Context, *harness.Call) provider.Result { return provider.Result{Text: "ok"} }}))
	var d struct{ Text string }
	e2.Must("deck.document_get", map[string]any{"project": "master", "name": "prompt.md"}, &d)
	if d.Text != "# My own master\n" {
		t.Fatalf("the owner's edit of a built-in file stays theirs: %q", d.Text)
	}
	var ps []struct{ Name, Status string }
	e2.Must("deck.projects_list", nil, &ps)
	n := 0
	for _, p := range ps {
		if p.Name == "master" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("one built-in master: %+v", ps)
	}
}

func TestTopicsRunInParallelAndRepliesQueue(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	release := map[string]chan struct{}{}
	gate := func(key string) chan struct{} {
		mu.Lock()
		defer mu.Unlock()
		if release[key] == nil {
			release[key] = make(chan struct{})
		}
		return release[key]
	}
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		head, _, _ := strings.Cut(strings.Replace(c.Req.Prompt, "This topic has no summary", "The summary of this topic", 1), "The summary of this topic")
		key := strings.Fields(harness.LastLine(head))[0]
		select {
		case <-gate(key):
		case <-ctx.Done():
		}
		return provider.Result{Text: "done " + key}
	}))

	a := e.Say(0, "A1 first")
	b := e.Say(0, "B1 first")
	e.Until("two replies at once", func() bool { return len(e.Fake.Calls()) == 2 })
	e.Say(a, "A2 more")
	e.Say(a, "A3 more")
	for _, m := range e.ChatMessages(a) {
		if (strings.HasPrefix(m.Text, "A2") || strings.HasPrefix(m.Text, "A3")) && m.Process != 0 {
			t.Fatalf("a waiting message has no reply yet: %+v", m)
		}
	}
	close(gate("A1"))
	e.MasterSaid(a, 1)
	e.Until("the queued messages", func() bool { return len(e.Fake.Calls()) == 3 })
	third := e.Fake.Calls()[2]
	if !strings.Contains(third.Prompt, "2 new messages") || !strings.Contains(third.Prompt, "A2 more") || !strings.Contains(third.Prompt, "A3 more") {
		t.Fatalf("the waiting messages go to one reply together:\n%s", third.Prompt)
	}
	close(gate("A3"))
	close(gate("B1"))
	e.MasterSaid(a, 2)
	e.MasterSaid(b, 1)

	e.Must("deck.setting_set", map[string]any{"name": "agent_limit", "value": "1"}, nil)
	c := e.Say(0, "C1 first")
	e.Until("the reply of C", func() bool { return len(e.Fake.Calls()) == 4 })
	d := e.Say(0, "D1 first")
	var ts []harness.ChatTopic
	e.Until("D to wait for a slot", func() bool {
		e.ChatTopics(false, &ts)
		for _, t := range ts {
			if t.ID == d && t.Reply != nil && t.Reply.State == "waiting" {
				return true
			}
		}
		return false
	})
	close(gate("C1"))
	close(gate("D1"))
	e.MasterSaid(c, 1)
	e.MasterSaid(d, 1)
}

func TestAMessageReachesAReplyThatParkedForTheOwner(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.N {
		case 1:
			out, _ := c.Tool(ctx, "ext__work", map[string]any{})
			if !strings.Contains(out, "waits for the owner's confirmation") {
				return provider.Result{Text: "not held: " + out}
			}
			return provider.Result{Text: "Sending it needs your yes."}
		case 2:
			return provider.Result{SessionMissing: true}
		}
		return provider.Result{Text: "Put it on the market list."}
	}))

	e.Project("ext", harness.Declare(harness.PlainManifest, `{"right": "send", "what": ["work"], "why": "sends what it made"}`))
	topic := e.Say(0, "buy apples")
	e.MasterSaid(topic, 1)
	e.Until("the reply parked", func() bool {
		ms := e.ChatMessages(topic)
		return ms[0].Reply != nil && ms[0].Reply.State == "waiting"
	})
	e.Say(topic, "the market one")
	said := e.MasterSaid(topic, 2)
	if said[0].Text != "Sending it needs your yes." || said[1].Text != "Put it on the market list." {
		t.Fatalf("the reply that parked speaks, then answers the message sent meanwhile: %+v", said)
	}
	calls := e.Fake.Calls()
	if len(calls) != 3 || !calls[1].Resume || calls[2].Resume || !strings.Contains(calls[2].Prompt, "the market one") ||
		!strings.Contains(calls[2].Prompt, "buy apples") {
		t.Fatalf("the message goes into the parked process, and a lost session starts again with it: %d calls\n%s", len(calls), calls[len(calls)-1].Prompt)
	}
	ms := e.ChatMessages(topic)
	for _, m := range ms {
		if m.Role == "owner" && m.Process != ms[0].Process {
			t.Fatalf("both messages belong to the one reply process: %+v", ms)
		}
	}
}

func TestMessagesOfAFailedReplyReachTheNextTurn(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.N == 2 {
			return provider.Fail(fault.TaskFailed, "the model is overloaded")
		}
		return provider.Result{Text: fmt.Sprintf("reply %d", c.N)}
	}))

	topic := e.Say(0, "first")
	e.MasterSaid(topic, 1)
	e.Say(topic, "second, lost")
	e.Until("the failed reply", func() bool {
		ms := e.ChatMessages(topic)
		return ms[len(ms)-1].Reply != nil && ms[len(ms)-1].Reply.State == "error"
	})
	e.Say(topic, "third")
	e.MasterSaid(topic, 2)
	c := e.Fake.Calls()[2]
	if !c.Resume || !strings.Contains(c.Prompt, "owner: second, lost") || strings.Contains(c.Prompt, "master: reply 1") || !strings.Contains(c.Prompt, "third") {
		t.Fatalf("what a failed turn did not answer comes again, the session's own reply does not:\n%s", c.Prompt)
	}
}

func TestTheChatBlockShowsTheTopicItsQuestionsAndTheTurn(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.N == 1 {
			return provider.Result{Text: "Hello **there**"}
		}
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t0", Title: "Bash", Text: "{}"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "t0", Status: "completed"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "x0", Title: "shell", Text: "{}"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "x1", Title: "mcp__playwright__browser_click", Text: "{}"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t1", Title: provider.Qualify("records_list"), Text: "{}"})
		d := c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []any{map[string]any{"question": "Which list?", "header": "List",
			"options": []any{map[string]any{"label": "shop", "description": "The shop by the house"}, map[string]any{"label": "market"}}},
			map[string]any{"question": "What shows?", "multiSelect": true, "options": []any{map[string]any{"label": "price"}, map[string]any{"label": "photo"}}}}})
		upd, _ := d["updatedInput"].(map[string]any)
		answers, _ := upd["answers"].(map[string]any)
		return provider.Result{Text: fmt.Sprint("Picked ", answers["Which list?"])}
	}), harness.WithConfig(

		func(c *app.Config) { c.QuestionWait = time.Minute }))

	check := harness.NewCatalogCheck(t)
	topic := e.Say(0, "hello", map[string]any{"screen": `{"project":"master","screen":"documents"}`})
	e.MasterSaid(topic, 1)
	chat := func(v string) ChatV {
		t.Helper()
		check.ChatWidget(t, e.ChatWidget(chatIn(v), nil))
		return harness.BlockData[ChatV](t, e.Chat(chatIn(v)))
	}
	if c := chat(""); c.Topic == nil || c.Topic.ID != topic || len(c.Messages) != 2 || c.Messages[1].Text != "Hello **there**" ||
		c.Send.Params["topic"] != float64(topic) || len(c.Topics) != 1 {
		t.Fatalf("the newest topic with its messages and the send button: %+v", c)
	}
	if c := chat("new"); c.Topic != nil || len(c.Messages) != 0 || len(c.Topics) != 1 {
		t.Fatalf("a new topic shows no messages: %+v", c)
	}
	e.Say(topic, "buy apples")
	var c ChatV
	e.Until("the question in the feed", func() bool {
		c = chat(fmt.Sprint(topic))
		return len(c.Questions) == 1 && c.Turn != nil && len(c.Turn.Lines) > 0
	})
	q := c.Questions[0]
	if q.Questions[0].Question != "Which list?" || q.Answer.Command != "deck.ask_answer" || q.Answer.Input != "answer" ||
		c.Turn.Stop.Command != "deck.process_stop" || c.Turn.Lines[0].Title != "Bash" || c.Turn.State != "running" {
		t.Fatalf("the question has options and an answer, the turn shows its calls and a stop: %+v", c)
	}
	if one, two := q.Questions[0], q.Questions[1]; one.Header != "List" || one.Options[0].Description != "The shop by the house" || one.MultiSelect ||
		!two.MultiSelect || len(two.Options) != 2 {
		t.Fatalf("a question keeps its header, what its options mean and whether several go: %+v", q.Questions)
	}
	if !c.Turn.Waits || c.Turn.Word != "waits for you" {
		t.Fatalf("a turn with a question open waits for the owner: %+v", c.Turn)
	}
	var ru ChatV
	e.ChatRead(map[string]any{"topic": fmt.Sprint(topic), "lang": "ru"}, &ru)
	calls := map[string][2]string{}
	for _, l := range ru.Turn.Lines {
		if l.Doing != "" {
			calls[l.Title] = [2]string{l.Doing, l.Act}
		}
	}
	if calls["Bash"] != [2]string{"запускает команду", "work"} || calls["shell"] != calls["Bash"] ||
		calls["mcp__playwright__browser_click"] != [2]string{"работает инструментом playwright", "search"} || calls[provider.Qualify("records_list")] != [2]string{"вызывает «Список записей»", "read"} ||
		ru.Turn.Word != "ждёт вас" {
		t.Fatalf("each call says what it does in the owner's words and the kind of its work: %+v", ru.Turn)
	}
	var open []struct{ Topic string }
	e.Must("deck.processes_list", map[string]any{"open": true}, &open)
	if len(open) != 1 || open[0].Topic != c.Topic.Title || open[0].Topic == "" {
		t.Fatalf("an open reply names the topic it answers: %+v", open)
	}
	e.Must(q.Answer.Command, map[string]any{"ask": q.Answer.Params["ask"], "answer": `{"Which list?": "market"}`}, nil)
	if said := e.MasterSaid(topic, 2); said[1].Text != "Picked market" {
		t.Fatalf("the answer from the feed reaches the turn: %+v", said)
	}
	e.Until("the turn to leave the block", func() bool { return chat(fmt.Sprint(topic)).Turn == nil })
	if c := chat(fmt.Sprint(topic)); c.Turn != nil || len(c.Questions) != 0 {
		t.Fatalf("a finished turn leaves the block: %+v", c)
	}
	e.Must(c.Archive.Command, c.Archive.Params, nil)
	if c := chat(""); c.Topic != nil || len(c.Archived) != 1 || len(c.Topics) != 0 {
		t.Fatalf("an archived topic is listed apart: %+v", c)
	}
	e.Must(c.Delete.Command, c.Delete.Params, nil)
	if c := chat(fmt.Sprint(topic)); c.Topic != nil || len(c.Archived) != 0 {
		t.Fatalf("a deleted topic is gone: %+v", c)
	}
}

// TestTheChatPicksATopicByItsInput: deck's chat widget shows the topic its typed in names, the newest without one, and a
// new one with the commands of the module of the owner's screen; a read of changes gives only the parts they change.
func TestTheChatPicksATopicByItsInput(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "ok"} }))
	e.Project("jobs", harness.ScriptManifest("run", "", ""))
	check := harness.NewCatalogCheck(t)
	read := func(in map[string]any) ChatV {
		t.Helper()
		m := e.ChatWidget(in, nil)
		check.ChatWidget(t, m)
		return harness.BlockData[ChatV](t, e.Chat(in))
	}
	var nodes map[string]struct {
		Kind   string
		Widget struct {
			In struct {
				Properties map[string]struct{ Type string }
			}
		}
	}
	if err := json.Unmarshal(e.ChatWidget(nil, nil)["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	if root := nodes["root"]; root.Kind != "widget" || root.Widget.In.Properties["topic"].Type != "integer" {
		t.Fatalf("the chat is a widget of deck whose in types the topic: %+v", nodes)
	}
	if c := read(map[string]any{"project": "jobs"}); c.Topic != nil || len(c.Messages) != 0 || len(c.Suggest) != 2 {
		t.Fatalf("with no topic yet the chat suggests what the module of the screen does: %+v", c)
	}
	first := e.Say(0, "the first")
	e.MasterSaid(first, 1)
	second := e.Say(0, "the second")
	e.MasterSaid(second, 1)
	if c := read(map[string]any{"topic": first}); c.Topic == nil || c.Topic.ID != first || len(c.Messages) != 2 || c.Messages[0].Text != "the first" ||
		len(c.Topics) != 2 {
		t.Fatalf("in topic %d gives that topic's messages: %+v", first, c)
	}
	if c := read(nil); c.Topic == nil || c.Topic.ID != second || c.Messages[0].Text != "the second" || len(c.Suggest) != 0 {
		t.Fatalf("with no in the newest topic, which has messages and so no suggestions: %+v", c)
	}
	if c := read(map[string]any{"topic": 0, "project": "jobs"}); c.Topic != nil || len(c.Messages) != 0 || len(c.Suggest) != 2 {
		t.Fatalf("topic 0 is a new topic with the suggestions of the module: %+v", c)
	}
	for _, in := range []string{`{"topic": "2"}`, `{"filter": {"topic": 2}}`, `[2]`} {
		if code, out := e.Call("deck.widget_get", map[string]any{"widget": "chat", "in": in}); code != 422 {
			t.Fatalf("an in that does not fit the widget's is refused (%s): %d %s", in, code, out)
		}
	}
	for topic, want := range map[string][]string{"log": {"turn"}, "chat": {"chat", "topics"}, "asks": {"chat", "topics", "turn"}, "assignments": {"topics"}} {
		parts := harness.ChatParts(t, e.ChatWidget(map[string]any{"topic": first}, map[string]any{"topic": topic}))
		if got := slices.Sorted(maps.Keys(parts)); !slices.Equal(got, want) {
			t.Errorf("a change of %s reads %v of the chat, want %v", topic, got, want)
		}
	}
}

// chatIn is the in of the chat widget that picks a topic: none for the newest, 0 for new, else its id.
func chatIn(topic string) map[string]any {
	switch topic {
	case "":
		return nil
	case "new":
		return map[string]any{"topic": 0}
	}
	id, _ := strconv.ParseInt(topic, 10, 64)
	return map[string]any{"topic": id}
}

type ChatV struct {
	Topic    *chatTopicV  `json:"topic"`
	Topics   []chatTopicV `json:"topics"`
	Archived []chatTopicV `json:"archived"`
	Messages []struct {
		Role, Text string
	} `json:"messages"`
	Questions []struct {
		Ask       int64
		Questions []struct {
			Question, Header string
			MultiSelect      bool `json:"multiSelect"`
			Options          []struct{ Label, Description string }
		} `json:"questions"`
		Answer chatActionV `json:"answer"`
	} `json:"questions"`
	Turn *struct {
		State string                               `json:"state"`
		Word  string                               `json:"word"`
		Waits bool                                 `json:"waits"`
		Lines []struct{ Title, Doing, Act string } `json:"lines"`
		Stop  chatActionV                          `json:"stop"`
	} `json:"turn"`
	Send    chatActionV             `json:"send"`
	Archive chatActionV             `json:"archive"`
	Delete  chatActionV             `json:"delete"`
	Suggest []struct{ Text string } `json:"suggest"`
}

type chatTopicV struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type chatActionV struct {
	Command string         `json:"command"`
	Params  map[string]any `json:"params"`
	Input   string         `json:"input"`
}

func TestAMessageAnswersTheQuestionOfTheReply(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		d := c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []any{map[string]any{"question": "Which list?"}}})
		upd, _ := d["updatedInput"].(map[string]any)
		answers, _ := upd["answers"].(map[string]any)
		return provider.Result{Text: fmt.Sprint("Picked ", answers["Which list?"])}
	}), harness.WithConfig(

		func(c *app.Config) { c.QuestionWait = time.Minute }))

	topic := e.Say(0, "buy apples")
	e.Until("the question", func() bool {
		_, out := e.Call("deck.asks_list", nil)
		return strings.Contains(string(out), "Which list?")
	})
	e.Say(topic, "the market one")
	if said := e.MasterSaid(topic, 1); said[0].Text != "Picked the market one" {
		t.Fatalf("a message typed while the master asks is the answer: %+v", said)
	}
	out, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: registry.Actor{Kind: registry.Master, Workspace: 1}, Command: "deck.widget_get", Input: []byte(`{"widget": "chat"}`)})
	if err != nil || !strings.Contains(fmt.Sprint(out), "reads only the topic of the chat it answers") || strings.Contains(fmt.Sprint(out), "the market one") {
		t.Fatalf("only the owner reads the chat: %v %v", out, err)
	}
}

// TestAReplyThatDoesNotStartIsSeenInTheTopic: when the master's reply cannot start, the owner's message shows why
// in its topic instead of waiting silently.
func TestAReplyThatDoesNotStartIsSeenInTheTopic(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "Hi."} }))
	// An assignment to a model since removed, which deck.assignment_set refuses.
	e.SQL(`INSERT INTO assignment (workspace_id, project_id, command, role, models)
		SELECT 1, id, 'reply', 'agent', '["gone"]' FROM project WHERE name = 'master'`)
	topic := e.Say(0, "hello")
	e.Until("the reply that did not start", func() bool {
		var v struct {
			Messages []struct {
				Role  string
				Reply *struct{ State, Error string }
			}
		}
		e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &v)
		return len(v.Messages) == 1 && v.Messages[0].Reply != nil && v.Messages[0].Reply.State == "error" &&
			strings.Contains(v.Messages[0].Reply.Error, "gone")
	})
}

// TestMasterPutsATaskIntoTheRightProject: the master picks the project by the first line of its md and writes the
// task there; a move writes it into the other project and deletes the first, which its own turn wrote.
func TestMasterPutsATaskIntoTheRightProject(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		list, _ := c.Tool(ctx, "projects_list", map[string]any{"fields": []string{"name", "description"}})
		var ps []struct{ Name, Description string }
		_ = json.Unmarshal([]byte(list), &ps)
		if strings.Contains(c.Req.Prompt, "move it to garden") {
			c.Tool(ctx, "record_upsert", map[string]any{"project": "garden", "collection": "tasks", "records": `{"title": "Buy a rake"}`})
			if out, bad := c.Tool(ctx, "record_delete", map[string]any{"record": 1}); !bad {
				return provider.Result{Text: "deleted: " + out}
			}
			return provider.Result{Text: "Put it into garden; delete the old one in groceries."}
		}
		for _, p := range ps {
			if strings.Contains(p.Description, "shopping") {
				c.Tool(ctx, "record_upsert", map[string]any{"project": p.Name, "collection": "tasks", "records": `{"title": "Buy a rake"}`})
				return provider.Result{Text: "Put it into " + p.Name + ". Move it?"}
			}
		}
		return provider.Result{Text: "no project"}
	}))

	e.Must("deck.project_create", map[string]any{"name": "groceries", "prompt": "# The shopping list of the household.\n", "manifest": harness.TasksManifest}, nil)
	e.Must("deck.project_create", map[string]any{"name": "garden", "prompt": "# Work in the garden.\n", "manifest": harness.TasksManifest}, nil)
	tasks := func(project string) int {
		var rs []harness.RecordRow
		e.Must("deck.records_list", map[string]any{"project": project, "collection": "tasks"}, &rs)
		return len(rs)
	}
	topic := e.Say(0, "buy a rake")
	if said := e.MasterSaid(topic, 1); said[0].Text != "Put it into groceries. Move it?" || tasks("groceries") != 1 {
		t.Fatalf("the master picks the project by the first line of its md: %+v", said)
	}
	for _, skill := range []string{"dispatch/SKILL.md", "module-builder/SKILL.md", "module-conventions/SKILL.md", "module-builder/helpers/deck_helper.py"} {
		if _, ok := e.Fake.Calls()[0].Skills[skill]; !ok {
			t.Fatalf("the master gets its skills, the conventions of a module's code too: %s of %v", skill, slices.Collect(maps.Keys(e.Fake.Calls()[0].Skills)))
		}
	}
	e.Say(topic, "no, move it to garden")
	if said := e.MasterSaid(topic, 2); !strings.HasPrefix(said[1].Text, "deleted: ") || tasks("garden") != 1 || tasks("groceries") != 0 {
		t.Fatalf("move puts the task into the other project and deletes the old one the master wrote: %+v", said)
	}
}

// TestAReplyTheProviderBrokeOffListsWhatItLeftAndGoesAgainElsewhere: a broken reply shows its calls, the records it
// left with their undo and the other providers; one answers that reply only, told what the broken one did.
func TestAReplyTheProviderBrokeOffListsWhatItLeftAndGoesAgainElsewhere(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var told string
	var turns atomic.Int32
	main := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if turns.Add(1) == 1 {
			c.Tool(ctx, "record_upsert", map[string]any{"project": "notes", "collection": "ideas", "records": `{"title": "half a ta", "score": 1}`})
			return provider.Fail(fault.TaskFailed, "the turn was stopped mid-way")
		}
		return provider.Result{Text: "main again"}
	}}
	other := &harness.Fake{ProviderName: "other", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		mu.Lock()
		told = c.Req.Prompt
		mu.Unlock()
		return provider.Result{Text: "Done on other."}
	}}
	e := harness.New(t, harness.WithProvider(main, other))
	e.Project("notes", harness.IdeasManifest)
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "master", "command": "reply", "models": []string{"fake", "other"}}, nil)
	topic := e.Say(0, "write half a task")
	var m harness.ChatMessage
	e.Until("the reply to break off", func() bool {
		ms := e.ChatMessages(topic)
		m = ms[0]
		return m.Reply != nil && m.Reply.Cut != nil
	})
	cut := m.Reply.Cut
	if len(cut.Did) != 1 || !strings.Contains(cut.Did[0], "record_upsert") || len(cut.Undo) != 1 || cut.Undo[0].Action.Command != "deck.record_delete" ||
		len(cut.Retry) != 1 || cut.Retry[0].Label != "Answer on other" {
		t.Fatalf("a broken reply lists its calls, the record it left and the other provider: %+v", cut)
	}
	e.Must(cut.Undo[0].Action.Command, cut.Undo[0].Action.Params, nil)
	var recs []harness.RecordRow
	if e.Must("deck.records_list", map[string]any{"project": "notes", "collection": "ideas"}, &recs); len(recs) != 0 {
		t.Fatalf("the undo deletes the half-written record: %+v", recs)
	}
	e.Must(cut.Retry[0].Command, cut.Retry[0].Params, nil)
	if said := e.MasterSaid(topic, 1); said[0].Text != "Done on other." {
		t.Fatalf("the other provider answers the messages again: %+v", said)
	}
	mu.Lock()
	if !strings.Contains(told, "This continues process") || !strings.Contains(told, "record_upsert") || !strings.Contains(told, "write half a task") {
		t.Fatalf("the other provider is told what the broken reply did: %s", told)
	}
	mu.Unlock()
	e.Say(topic, "and one more")
	said := e.MasterSaid(topic, 2)
	if said[1].Text != "main again" {
		t.Fatalf("the next reply goes back to the assignment: %+v", said)
	}
	if code, _ := e.Call("deck.chat_retry", map[string]any{"message": m.ID, "provider": "other"}); code == 200 {
		t.Fatal("a reply answered again is no broken reply to retry")
	}
}

// TestAReplyOfTheMasterSaysHowItWent: each reply names its model and exact cost, a resumed one what its session grew
// by, how long it worked in how many steps, and of the processes it started those that failed or wait.
func TestAReplyOfTheMasterSaysHowItWent(t *testing.T) {
	t.Parallel()
	var turns, jobs atomic.Int32
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "job" {
			if jobs.Add(1) == 2 {
				return provider.Fail(fault.TaskFailed, "the job broke")
			}
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		}
		n := turns.Add(1)
		total := 0.25 * float64(n)
		c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: "Looking at the jobs first."})
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t1", Title: "jobs__job", Text: "{}"})
		c.Tool(ctx, "jobs__job", map[string]any{})
		c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "t1", Status: "completed"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: "Started it."})
		c.Req.OnUsage(provider.Usage{Model: "opus-x", Input: 10, Output: 5, SessionCostUSD: &total})
		return provider.Result{Text: "Started it."}
	}))

	e.Project("jobs", harness.TestManifest([]string{harness.AgentCommand("job", "")}, nil))
	topic := e.Say(0, "start a job")
	e.MasterSaid(topic, 1)
	// The job of a reply runs beside it; the second reply's job is the one that fails.
	e.Until("the first job to run", func() bool { return jobs.Load() == 1 })
	e.Say(topic, "and another")
	e.MasterSaid(topic, 2)
	var view struct {
		Messages []struct {
			Role string
			Work *struct {
				Provider  string
				Model     string
				CostUSD   *float64 `json:"cost_usd"`
				Steps     int64
				Processes []struct{ Project, Command, State string }
			}
		}
	}
	e.Until("the work of both replies", func() bool {
		e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &view)
		n := 0
		for _, m := range view.Messages {
			if m.Work != nil {
				n++
			}
		}
		return n == 2
	})
	var works []string
	var shown []int
	for _, m := range view.Messages {
		if w := m.Work; w != nil {
			if w.CostUSD == nil {
				t.Fatalf("a reply names its cost: %+v", *w)
			}
			shown = append(shown, len(w.Processes))
			works = append(works, fmt.Sprintf("%s %s %.2f %d", w.Provider, w.Model, *w.CostUSD, w.Steps))
		}
	}
	e.Until("the second job to fail", func() bool {
		e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &view)
		last := view.Messages[len(view.Messages)-1].Work
		return last != nil && len(last.Processes) == 1 && last.Processes[0].State == "error"
	})
	if first := view.Messages[1].Work; first == nil || len(first.Processes) != 0 {
		t.Fatalf("a job that went well needs nothing of the owner and is not shown: %+v %v", first, shown)
	}
	if strings.Join(works, " | ") != "fake opus-x 0.25 1 | fake opus-x 0.25 1" {
		t.Fatalf("each reply names its model and exact cost, the resumed one too, and its steps: %v", works)
	}
}

// TestATopicKeepsTheModelTheOwnerPicked: the chat lists the models the master answers on and its own; a new topic
// sent with a model and a topic given one later answer on it, and an empty model brings back the master's own.
func TestATopicKeepsTheModelTheOwnerPicked(t *testing.T) {
	t.Parallel()
	main := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "on fake"} }}
	other := &harness.Fake{ProviderName: "other", Script: func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "on other"} }}
	e := harness.New(t, harness.WithProvider(main, other))
	var view struct {
		Models []string `json:"models"`
		Model  string   `json:"model"`
		Topic  *struct {
			Model string `json:"model"`
		} `json:"topic"`
		Choose struct {
			Command string         `json:"command"`
			Params  map[string]any `json:"params"`
			Input   string         `json:"input"`
		} `json:"choose"`
	}
	e.ChatRead(map[string]any{"topic": "new"}, &view)
	if !slices.Contains(view.Models, "fake") || !slices.Contains(view.Models, "other") || view.Model != "fake" {
		t.Fatalf("the chat lists the models of the master's replies and its own: %+v", view)
	}
	if code, _ := e.Call("deck.chat_send", map[string]any{"text": "hi", "model": "nobody"}); code == 200 {
		t.Fatal("a topic takes no model the master's replies cannot run on")
	}
	topic := e.Say(0, "on the other one", map[string]any{"model": "other"})
	if said := e.MasterSaid(topic, 1); said[0].Text != "on other" {
		t.Fatalf("a new topic sent with a model answers on it: %+v", said)
	}
	e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &view)
	if view.Topic == nil || view.Topic.Model != "other" || view.Choose.Command != "deck.chat_topic_model_set" || view.Choose.Input != "model" {
		t.Fatalf("the topic shows its model and the button that changes it: %+v", view)
	}
	e.Say(topic, "and again")
	if said := e.MasterSaid(topic, 2); said[1].Text != "on other" {
		t.Fatalf("the topic keeps its model: %+v", said)
	}
	e.Must(view.Choose.Command, map[string]any{"topic": topic, "model": ""}, nil)
	e.Say(topic, "back to yours")
	if said := e.MasterSaid(topic, 3); said[2].Text != "on fake" {
		t.Fatalf("an empty model brings back the master's own: %+v", said)
	}
	plain := e.Say(0, "a plain one")
	if said := e.MasterSaid(plain, 1); said[0].Text != "on fake" {
		t.Fatalf("a topic without a model answers on the master's: %+v", said)
	}
	e.Must("deck.chat_topic_model_set", map[string]any{"topic": plain, "model": "other"}, nil)
	e.Say(plain, "now elsewhere")
	if said := e.MasterSaid(plain, 2); said[1].Text != "on other" {
		t.Fatalf("a model picked for a topic takes its next reply: %+v", said)
	}
}

// TestTheHistorySaysTheModuleModelAndTokensOfEachTopic: each topic of the history says its module, the model of its
// last reply with the words of its mark, and the tokens its replies and the work they started spent.
func TestTheHistorySaysTheModuleModelAndTokensOfEachTopic(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "ok"} }))
	e.Project("web", harness.WebNotes)
	web := e.Say(0, "about web", map[string]any{"screen": `{"project":"web","screen":"main"}`})
	e.MasterSaid(web, 1)
	none := e.Say(0, "about nothing")
	e.MasterSaid(none, 1)
	reply := e.ChatMessages(web)[0].Process
	// A work the reply started, which a fake agent does not start.
	e.SQL(fmt.Sprintf(`INSERT INTO process (project_id, command, kind, state, started_at, parent_id)
		SELECT project_id, 'work', 'agent', 'done', started_at, id FROM process WHERE id = %d`, reply))
	// A work that work started in turn.
	e.SQL(`INSERT INTO process (project_id, command, kind, state, started_at, parent_id)
		SELECT project_id, 'work', 'agent', 'done', started_at, id FROM process WHERE id = (SELECT MAX(id) FROM process)`)
	// The model calls of the reply, its work and the work of that, which a fake agent does not make.
	e.SQL(fmt.Sprintf(`INSERT INTO llm_call (workspace_id, process_id, gen_ai_provider_name, gen_ai_usage_input_tokens, gen_ai_usage_output_tokens, created_at)
		VALUES (1, %d, 'fake', 1200, 300, '2026-11-08T10:00:00Z'), (1, (SELECT MAX(id) - 1 FROM process), 'fake', 400, 100, '2026-11-08T10:01:00Z'),
		(1, (SELECT MAX(id) FROM process), 'fake', 70, 30, '2026-11-08T10:02:00Z')`, reply))

	var ts []struct {
		ID        int64  `json:"id"`
		Project   string `json:"project"`
		Tokens    int64  `json:"tokens"`
		RepliedOn string `json:"replied_on"`
		Logo      string `json:"logo"`
	}
	e.ChatTopics(false, &ts)
	got := map[int64]int{}
	for i, x := range ts {
		got[x.ID] = i
	}
	w, n := ts[got[web]], ts[got[none]]
	if len(ts) != 2 || ts[0].ID != none || w.Project != "web" || w.Tokens != 2100 || w.RepliedOn != "fake" || !strings.Contains(w.Logo, "fake") {
		t.Fatalf("a topic says its module, the model of its last reply and the tokens of its replies and their work, newest first: %+v", ts)
	}
	if n.Project != "" || n.Tokens != 0 || n.RepliedOn != "fake" {
		t.Fatalf("a topic without a module or model calls says so: %+v", n)
	}
	var marks struct {
		Models []string          `json:"models"`
		Logos  map[string]string `json:"logos"`
		Groups map[string]string `json:"groups"`
	}
	e.Must("deck.chat_topics_list", nil, &marks)
	if len(marks.Models) == 0 || marks.Logos["fake"] != "fake" || marks.Groups["fake"] != "fake" {
		t.Fatalf("each model of the topics says the words of its mark and the provider it stands under: %+v", marks)
	}
	for i := 0; i < 3; i++ {
		e.MasterSaid(e.Say(0, fmt.Sprintf("more %d", i)), 1)
	}
	var mod struct {
		Topics []struct {
			ID int64 `json:"id"`
		} `json:"topics"`
	}
	e.Must("deck.chat_topics_list", map[string]any{"module": "web"}, &mod)
	if len(mod.Topics) != 1 || mod.Topics[0].ID != web {
		t.Fatalf("the history of a module gives only its topics: %+v", mod)
	}
	e.Must("deck.chat_topics_list", map[string]any{"module": "-"}, &mod)
	if len(mod.Topics) != 4 {
		t.Fatalf("the history without a module gives the topics about none: %+v", mod)
	}
}
