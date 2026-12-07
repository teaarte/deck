package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAChainAskedInTheChatCountsAsTheOwnersButton: what the master starts counts as the owner's start; a model
// command an agent calls of its project is within its step, an agent command the next step.
func TestAChainAskedInTheChatCountsAsTheOwnersButton(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("a still")
		},
	})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "direct":
			c.Tool(ctx, "studio__media", map[string]any{"scene": "a knight"})
			c.Tool(ctx, "studio__board", map[string]any{})
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		case "board":
			return provider.Result{Structured: json.RawMessage(`{"n": 2}`)}
		}
		if out, bad := c.Tool(ctx, "studio__direct", map[string]any{}); bad {
			return provider.Result{Text: "refused: " + out}
		}
		return provider.Result{Text: "Started the video."}
	}))

	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": api.URL + "/v1", "key": "gsk-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "still", "name": "still", "kind": "text", "free": true}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"still"}}, nil)
	media := `{"name": "media", "title": "Media", "description": "Makes a still.",
	  "input": {"type": "object", "properties": {"scene": {"type": "string"}}},
	  "executor": {"type": "model", "kind": "text", "prompt": "Describe a still."}}`
	e.Project("studio", harness.Declared(harness.TestManifest([]string{harness.AgentCommand("direct", ""), harness.AgentCommand("board", ""), media}, nil)))
	topic := e.Say(0, "make the video")
	if said := e.MasterSaid(topic, 1); said[0].Text != "Started the video." {
		t.Fatalf("the master starts the command: %+v", said)
	}
	depth := map[string]int64{}
	e.Until("the steps of the chain", func() bool {
		for _, p := range e.Procs() {
			if p.Project == "studio" && (p.State == "done" || p.State == "error") {
				depth[p.Command] = p.Depth
			}
		}
		return len(depth) == 3
	})
	if depth["direct"] != 1 || depth["media"] != 1 || depth["board"] != 2 {
		t.Fatalf("a start of the master is the owner's, a model command is within the step, an agent one the next step: %v", depth)
	}
	for _, n := range e.Notes() {
		if strings.Contains(n.Text, "deck stopped a chain") {
			t.Fatalf("no chain was stopped: %+v", n)
		}
	}
}

// TestTheMasterReadsTheFieldsOfAFormOnlyTheOwnerFillsIn: command_describe gives the master the schema of a
// command closed to it, and a call that misses a field says which one in plain words.
func TestTheMasterReadsTheFieldsOfAFormOnlyTheOwnerFillsIn(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	_, tok := e.Token("helper", "deck.command_describe", "deck.connection_set")
	code, out := e.As(tok).Call("deck.command_describe", map[string]any{"command": "deck.connection_set"})
	var spec struct {
		Name    string
		Callers []string
		Input   struct {
			Properties map[string]struct{ Enum []string }
			Required   []string
		}
	}
	if code != 200 || json.Unmarshal(out, &spec) != nil {
		t.Fatalf("command_describe: %d %s", code, out)
	}
	if spec.Name != "deck.connection_set" || len(spec.Callers) != 1 || spec.Callers[0] != "owner" ||
		strings.Join(spec.Input.Properties["api"].Enum, ",") != "openai,google,anthropic,raw,cli" {
		t.Fatalf("the master sees the fields of the connection form and the APIs to pick: %s", out)
	}
	if code, out := e.As(tok).Call("deck.connection_set", map[string]any{"name": "x", "api": "openai", "url": "https://x.example/v1"}); code != 403 {
		t.Fatalf("describing a command does not open it: %d %s", code, out)
	}
	e.Refused("deck.model_set", map[string]any{"connection": "x"}, 422,
		"input of deck.model_set: missing property 'model'; deck.command_describe gives its parameters")
	e.Refused("deck.model_set", map[string]any{"connection": "x", "model": "m", "kind": "foo"}, 422,
		"kind: value must be one of")
}

// TestTheChangesOfARunAreOneLine: what a run of a module deleted is one line of done without you with how many, in
// the owner's words, and its undo writes every record back at once; another run is another line.
func TestTheChangesOfARunAreOneLine(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		list, _ := c.Tool(ctx, "records_list", map[string]any{"project": "notes", "collection": "ideas"})
		var recs []struct{ ID int64 }
		_ = json.Unmarshal([]byte(list), &recs)
		for _, r := range recs[:min(3, len(recs))] {
			c.Tool(ctx, "record_delete", map[string]any{"record": r.ID})
		}
		return provider.Result{Structured: json.RawMessage(`{"written": 0}`)}
	}))

	e.Project("notes", harness.Declared(harness.IdeasManifest))
	for i := range 4 {
		e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "ideas", "records": harness.Jsonl(map[string]any{"title": fmt.Sprint("idea ", i), "score": i})}, nil)
	}
	e.WaitState(e.Start("notes", "collect", nil), "done")
	e.WaitState(e.Start("notes", "collect", nil), "done")
	type line struct {
		ID      int64
		Text    string
		CanUndo bool `json:"can_undo"`
	}
	var feed []line
	e.Must("deck.feed_list", map[string]any{"kind": "change", "lang": "ru"}, &feed)
	if len(feed) != 2 || feed[1].Text != "удалено записей из ideas: 3" || !feed[1].CanUndo || !strings.HasPrefix(feed[0].Text, "удалено idea") {
		t.Fatalf("a run is one line with how many in the owner's words: %+v", feed)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": feed[1].ID}, nil)
	var recs []struct{ ID int64 }
	e.Must("deck.records_list", map[string]any{"project": "notes", "collection": "ideas"}, &recs)
	if len(recs) != 3 {
		t.Fatalf("the undo of the line writes back all it deleted: %+v", recs)
	}
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if feed[1].CanUndo || !feed[0].CanUndo {
		t.Fatalf("the line is undone, the other one not: %+v", feed)
	}
}

// TestAManifestCheckOfAProjectAloneChecksItsCurrentManifest: manifest_check with only a project checks the manifest
// in force; data, tickers, numbers and signs want no translation, and words its filters and expressions show are used.
func TestAManifestCheckOfAProjectAloneChecksItsCurrentManifest(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	m := strings.Replace(harness.IdeasManifest, `"screens": [{
    "name": "main", "title": "Ideas",`, `"i18n": {"ru": {"Ideas": "Идеи", "Best ideas": "Лучшие идеи", "Idea": "Идея", "Score": "Оценка", "Again": "Ещё раз",
      "Collect ideas": "Собрать идеи", "Writes ideas": "Пишет идеи", "Short ideas": "Короткие идеи", "title": "название", "score": "оценка",
      "topic": "тема", "written": "записано", "fresh": "свежая", "high": "высокая", "Level": "Уровень", "rare": "редко"}},
  "screens": [{
    "name": "main", "title": "Ideas", "params": {"level": "string", "topic": "string"},
    "side": [{"type": "filter", "title": "Level", "param": "level", "options": ["high", "COIN"]},
      {"type": "filter", "param": "topic", "source": {"collection": "ideas"}, "field": "topic"}],`, 1)
	m = strings.Replace(m, `{"label": "Score", "bind": "score"}`, `{"label": "Score", "bind": "score > 8 ? 'fresh' : '$0'", "format": "tag"}, {"label": "R:R", "bind": "score"}`, 1)
	e.Project("notes", harness.Declared(m))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "ideas", "records": harness.Jsonl(map[string]any{"title": "a", "score": 9, "topic": "Биткоин"}, map[string]any{"title": "b", "score": 1, "topic": "ETH"}, map[string]any{"title": "c", "score": 2, "topic": "rare"})}, nil)
	var c struct {
		Ok           bool
		Refused      []string
		Unused       []string `json:"unused_i18n"`
		Untranslated []string
	}
	e.Must("deck.manifest_check", map[string]any{"project": "notes"}, &c)
	if !c.Ok || len(c.Untranslated) != 0 || !slices.Equal(c.Unused, []string{}) {
		t.Fatalf("a check of the current manifest says nothing false of its words: %+v", c)
	}
}

// TestNoSchemaAnAgentSeesHasAllows: the field a press of the owner gives the calls its button allows in is in no input
// schema of a command, and only the owner's press of a button deck drew gives it.
func TestNoSchemaAnAgentSeesHasAllows(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.Declared(harness.IdeasManifest))
	var d struct{ Input json.RawMessage }
	e.Must("deck.command_describe", map[string]any{"command": "notes.collect"}, &d)
	if strings.Contains(string(d.Input), "allows") || !strings.Contains(string(d.Input), "retry_key") {
		t.Fatalf("the schema of a command does not name allows: %s", d.Input)
	}
	_, tok := e.Token("terminal", "notes.*")
	if code, out := e.As(tok).Call("notes.collect", map[string]any{"allows": "[]"}); code != 422 || !strings.Contains(string(out), "allows") {
		t.Fatalf("allows from another than the owner is refused: %d %s", code, out)
	}
	if code, out := e.Call("notes.collect", map[string]any{"allows": `[{"command": "deck.owner_notify", "params": {}}]`}); code != 403 || !strings.Contains(string(out), "button deck drew") {
		t.Fatalf("the owner's call gives allows only from a button deck drew: %d %s", code, out)
	}
}

// TestAManifestTheMasterChangedTwiceInARunGoesBackOnce: two saves of a manifest in one reply of the master are one
// line, undone to the manifest before the first; the owner's change between them stays.
func TestAManifestTheMasterChangedTwiceInARunGoesBackOnce(t *testing.T) {
	t.Parallel()
	plans, mid, on := make(chan bool, 1), make(chan bool), make(chan bool)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		var owner bool
		select {
		case owner = <-plans:
		default:
			return provider.Result{Text: "ok"}
		}
		for _, edit := range [][2]string{{`"title": "Work"`, `"title": "Work hard"`}, {`"title": "Work hard"`, `"title": "Work harder"`}} {
			c.Tool(ctx, "manifest_save", map[string]any{"project": "notes", "old": []string{edit[0]}, "new": []string{edit[1]}})
			if owner && edit[1] == `"title": "Work hard"` {
				mid <- true
				<-on
			}
		}
		return provider.Result{Text: "Saved."}
	}))

	e.Project("notes", harness.Declared(harness.PlainManifest))
	var feed []struct {
		ID   int64
		Text string
	}
	title := func() string {
		var cur struct{ Manifest string }
		e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
		var m struct{ Commands []struct{ Title string } }
		_ = json.Unmarshal([]byte(cur.Manifest), &m)
		return m.Commands[0].Title
	}

	plans <- false
	e.MasterSaid(e.Say(0, "retitle the work"), 1)
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) != 1 || feed[0].Text != "changed the manifest of notes ×2" {
		t.Fatalf("two saves of a run are one line: %+v", feed)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": feed[0].ID}, nil)
	if got := title(); got != "Work" {
		t.Fatalf("the undo goes back to before the first save: %q", got)
	}

	plans <- true
	topic := e.Say(0, "retitle the work again")
	<-mid
	e.Must("deck.manifest_save", map[string]any{"project": "notes", "old": []string{`"description": "Does work"`}, "new": []string{`"description": "Does the owner's work"`}}, nil)
	on <- true
	e.MasterSaid(topic, 1)
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	e.Must("deck.feed_undo", map[string]any{"entry": feed[0].ID}, nil)
	var cur struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
	if got := title(); got != "Work" || !strings.Contains(cur.Manifest, "Does the owner's work") {
		t.Fatalf("the undo takes back the master's saves and keeps the owner's: %q %s", got, cur.Manifest)
	}
}

func TestReviewRunsOnItsSchedule(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.MasterScript), harness.WithClock())
	e.MasterAwake()
	e.Project("work", harness.Declared(harness.PlainManifest))
	e.Clock.Add(2*time.Hour + 29*time.Minute)
	e.Schedule()
	if n := len(e.RunsOf("master", "review")); n != 0 {
		t.Fatalf("not before 10:30: %d", n)
	}
	e.Clock.Add(2 * time.Minute)
	e.Schedule()
	e.Until("the review", func() bool { rs := e.RunsOf("master", "review"); return len(rs) == 1 && rs[0].State == "done" })
	e.Until("the note of the review", func() bool {
		for _, n := range e.Notes() {
			if strings.Contains(n.Text, "The queue has not moved") {
				return true
			}
		}
		return false
	})
	var ts []struct{ Command, Spec string }
	e.Must("deck.triggers_list", map[string]any{"project": "master"}, &ts)
	found := false
	for _, tr := range ts {
		found = found || tr.Command == "review" && tr.Spec == "30 10 * * *"
	}
	if !found {
		t.Fatalf("the review is a trigger of the schedule screen: %+v", ts)
	}
}

// TestAFailureReachesTheMasterOnceAnHour: a failure of each kind reaches the master in one shape, once an hour a
// project and command; the feed and attention say the master is on it while its run goes.
func TestAFailureReachesTheMasterOnceAnHour(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "collect":
			c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{
				{"question": "Which voice?", "options": []map[string]any{{"label": "calm"}}}}})
			return provider.Result{Structured: json.RawMessage(`null`)}
		case "job", "next":
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		case "on_error":
			select {
			case <-hold:
			case <-ctx.Done():
			}
			return provider.Result{Text: "looked"}
		}
		return harness.MasterScript(ctx, c)
	}), harness.WithClock())
	e.MasterAwake()
	e.UseModels("master.on_error")
	e.UseModels("master.on_incident", "quiet")
	of := func(cmd, kind, command string) []map[string]any {
		var out []map[string]any
		for _, r := range e.RunsOf("master", cmd) {
			if in := harness.ProcessInput(t, e, r.ID); in["kind"] == kind && (command == "" || in["command"] == command) {
				out = append(out, in)
			}
		}
		return out
	}

	p := e.Project("work", harness.Declared(harness.PlainManifest))
	failed := e.WaitState(e.Run(p, "work"), "error")
	e.Until("on_error of the failed process", func() bool { return len(of("on_error", "failed", "work")) == 1 })
	if in := of("on_error", "failed", "work")[0]; in["process"] != float64(failed.ID) || in["project"] != "work" || in["type"] != "task.failed" {
		t.Fatalf("the master gets the process, its project, command and type: %v", in)
	}
	onIt := func() (feed bool, n int64) {
		var fs []struct {
			Process int64
			OnIt    bool `json:"on_it"`
			Hint    string
		}
		e.Must("deck.feed_list", map[string]any{"kind": "failure"}, &fs)
		for _, f := range fs {
			feed = feed || f.Process == failed.ID && f.OnIt && f.Hint == "Deki is on it"
		}
		var v struct {
			Items []struct {
				State, Project string
				OnIt           int64 `json:"on_it"`
			}
		}
		e.Must("deck.attention_get", map[string]any{}, &v)
		for _, it := range v.Items {
			if it.State == "error" && it.Project == "work" {
				n += it.OnIt
			}
		}
		return feed, n
	}
	e.Until("the feed and attention say the master is on it", func() bool { feed, n := onIt(); return feed && n == 1 })
	close(hold)
	e.Until("and stop once its run ended", func() bool { feed, n := onIt(); return !feed && n == 0 })
	e.WaitState(e.Run(p, "work"), "error")
	e.App.Runner.Wait()
	if n := len(of("on_error", "failed", "work")); n != 1 {
		t.Fatalf("once an hour a project and command: %d", n)
	}

	e.Project("other", harness.ScriptManifest("run", "", ""))
	e.SaveScript("other", "scripts/main.py", "import sys\nprint('no', file=sys.stderr)\nsys.exit(3)\n")
	for range 3 {
		e.WaitState(e.Start("other", "run", nil), "error")
	}
	e.Until("on_error of the script's third error", func() bool { return len(of("on_error", "failed", "run")) == 1 })
	if in := of("on_error", "failed", "run")[0]; in["project"] != "other" || in["type"] != "script.failed" {
		t.Fatalf("the script's failure in the one shape: %v", in)
	}

	broken := strings.Replace(harness.WebNotes, `"columns": [{"label": "Title", "bind": "title"}`, `"columns": [{"label": "Title", "bind": "title"}, {"label": "Score", "bind": "score > 0 ? score : nil"}`, 1)
	e.Project("web", harness.Declared(broken))
	e.Must("deck.document_save", map[string]any{"project": "web", "name": "custom/chart.html", "kind": "custom", "text": "<p>x</p>"}, nil)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "b"})}, nil)
	e.Read("web", "main", nil)
	e.Until("on_error of the block", func() bool { return len(of("on_error", "screen", "")) == 1 })
	if in := of("on_error", "screen", "")[0]; in["project"] != "web" || in["screen"] != "main" || !strings.Contains(fmt.Sprint(in["text"]), "Score") {
		t.Fatalf("the block's failure in the one shape: %v", in)
	}

	ideas := e.Project("ideas", harness.Nullable(harness.IdeasManifest))
	asked := e.Run(ideas, "collect")
	e.Answer(e.WaitAsk().ID, `{"Which voice?":"the calm one"}`)
	e.WaitState(asked, "done")
	e.Until("on_error of the unheard answer", func() bool { return len(of("on_error", "unheard", "collect")) == 1 })
	if in := of("on_error", "unheard", "collect")[0]; in["process"] != float64(asked) || !strings.Contains(fmt.Sprint(in["text"]), "the calm one") {
		t.Fatalf("the unheard answer in the one shape: %v", in)
	}

	missing := `{"name": "refused", "title": "Refused", "description": "Labels.", "input": ` + harness.ProcessField + `,
     "executor": {"type": "script", "script": "label"}}`
	m := harness.TestManifest([]string{harness.AgentCommand("job", ""), harness.AgentCommand("next", harness.ProcessField), missing},
		[]string{`{"command": "next", "after": "job"}`, `{"command": "refused", "after": "job"}`})
	chain := e.Project("chain", strings.Replace(m, `"triggers": [`, `"scripts": [{"name": "label", "file": "scripts/label.py", "runtime": "python"}], "triggers": [`, 1))
	job := e.WaitState(e.Run(chain, "job"), "done")
	e.Until("on_incident of the step after that did not start", func() bool { return len(of("on_incident", "incident", "job")) == 1 })
	if in := of("on_incident", "incident", "job")[0]; in["process"] != float64(job.ID) || in["type"] != "after_not_started" || in["project"] != "chain" {
		t.Fatalf("the incident in the one shape: %v", in)
	}
	if r := e.RunsOf("master", "on_incident")[0]; e.Proc(r.ID).Provider != "quiet" {
		t.Fatalf("on_incident runs on the model the owner assigned: %+v", e.Proc(r.ID))
	}

	e.Clock.Add(61 * time.Minute)
	e.WaitState(e.Run(p, "work"), "error")
	e.Until("an hour later", func() bool { return len(of("on_error", "failed", "work")) == 2 })
}

// TestTheMastersOwnFailuresReachItButNotItsHandler: a failed run of the master's work reaches on_error; a failure of
// on_error or on_incident is a note of deck in the owner's feed.
func TestTheMastersOwnFailuresReachItButNotItsHandler(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "work", "on_error", "on_incident":
			return provider.Fail(fault.TaskFailed, "the model is overloaded")
		case "reply":
			var in struct{ Topic int64 }
			if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
				_ = json.Unmarshal([]byte(m[1]), &in)
			}
			if out, bad := c.Tool(ctx, "master__work", map[string]any{"task": "tidy the notes", "topic": in.Topic}); bad {
				return provider.Result{Text: "refused: " + out}
			}
		}
		return provider.Result{Text: "ok"}
	}))
	e.MasterAwake()
	e.UseModels("master.on_error")
	e.Say(0, "tidy the notes")
	e.Until("the master's work", func() bool { return len(e.RunsOf("master", "work")) == 1 })
	work := e.WaitState(e.RunsOf("master", "work")[0].ID, "error")
	e.Until("on_error of the master's own work", func() bool { return len(e.RunsOf("master", "on_error")) == 1 })
	onError := e.RunsOf("master", "on_error")[0]
	if in := harness.ProcessInput(t, e, onError.ID); in["kind"] != "failed" || in["project"] != "master" || in["command"] != "work" ||
		in["process"] != float64(work.ID) {
		t.Fatalf("the master gets its own failed work: %v", in)
	}
	e.WaitState(onError.ID, "error")
	if n := e.WaitNote("The master's command on_error failed"); !strings.Contains(n.Text, "the model is overloaded") {
		t.Fatalf("a failed on_error is a note of deck: %+v", n)
	}
	incident := e.Start("master", "on_incident", map[string]any{"kind": "incident", "project": "master", "process": work.ID, "type": "result_not_done"})
	e.WaitState(incident, "error")
	e.WaitNote("The master's command on_incident failed")
	e.App.Runner.Wait()
	if a, b := len(e.RunsOf("master", "on_error")), len(e.RunsOf("master", "on_incident")); a != 1 || b != 1 {
		t.Fatalf("the handler's failure does not reach itself: on_error %d, on_incident %d", a, b)
	}
}

// TestAModelsLimitPastTheChainReachesTheMaster: a run that fails at the limit of the last model of its chain reaches
// on_error once an hour with type model.limit; a run handed on to the next model of its chain does not.
func TestAModelsLimitPastTheChainReachesTheMaster(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 429, "application/json", `{"error": {"message": "rate limited"}}`
		},
	})
	main := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "work" {
			return provider.Fail(fault.ModelUnavailable, "API Error: 529 overloaded")
		}
		return harness.MasterScript(ctx, c)
	}}
	backup := &harness.Fake{ProviderName: "backup", Script: func(context.Context, *harness.Call) provider.Result {
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}}
	e := harness.New(t, harness.WithProvider(main, backup), harness.WithClock())
	e.MasterAwake()
	e.UseModels("master.on_error", "fake")
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": api.URL + "/v1", "key": "gsk-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "fact-model", "kind": "text"}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"groq/fact-model"}}, nil)
	e.Project("films", harness.Declared(harness.ModelManifest))
	first := e.WaitState(e.Start("films", "factcheck", map[string]any{"claim": "one"}), "done", "error")
	if got := e.Fault(first.ID); got.ErrorType != fault.ModelLimit {
		t.Fatalf("the last model at its limit fails the run: %+v", got)
	}
	e.Until("on_error of the limit", func() bool { return len(e.RunsOf("master", "on_error")) == 1 })
	e.WaitState(e.Start("films", "factcheck", map[string]any{"claim": "two"}), "done", "error")
	p := e.Project("plain", harness.TestManifest([]string{harness.AgentCommand("work", `{"type": "object", "properties": {"n": {"type": "integer"}}}`)}, nil))
	e.UseModels("plain.work", "fake", "backup")
	handed := e.WaitState(e.Run(p, "work"), "error")
	if got := e.WaitState(e.Following(handed.ID), "done", "error"); got.State != "done" || e.Fault(handed.ID).ErrorType != fault.ModelUnavailable {
		t.Fatalf("the work goes on on the next model: %+v", got)
	}
	e.App.Runner.Wait()
	runs := e.RunsOf("master", "on_error")
	if len(runs) != 1 {
		t.Fatalf("one hand-over an hour a command, none of a run handed on: %+v", runs)
	}
	if in := harness.ProcessInput(t, e, runs[0].ID); in["type"] != fault.ModelLimit || in["process"] != float64(first.ID) ||
		in["command"] != "factcheck" || in["kind"] != "failed" {
		t.Fatalf("on_error gets the run, its command and the model's limit: %v", in)
	}
}

// failureOf is the input deck gave a turn of on_error.
func failureOf(c *harness.Call) (in struct {
	Process int64
	Type    string
}) {
	if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
		_ = json.Unmarshal([]byte(m[1]), &in)
	}
	return in
}

// TestTheMasterRetriesAFailedRunOnAnotherModel: on_error, told of a limit, runs the failed work again on the next model
// of its command's assignment and tells it in one line; a model outside that assignment is refused.
func TestTheMasterRetriesAFailedRunOnAnotherModel(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var outside, retried string
	var outsideBad, retriedBad bool
	e, _, p := harness.TwoModels(t, func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "work":
			return provider.Fail(fault.TaskFailed, "the site did not answer")
		case "on_error":
			in := failureOf(c)
			if in.Type != fault.ModelLimit {
				return provider.Result{Text: "looked"}
			}
			o, ob := c.Tool(ctx, "process_retry", map[string]any{"process": in.Process, "model": "quiet"})
			r, rb := c.Tool(ctx, "process_retry", map[string]any{"process": in.Process, "model": "backup"})
			mu.Lock()
			outside, outsideBad, retried, retriedBad = o, ob, r, rb
			mu.Unlock()
			c.Tool(ctx, "owner_notify", map[string]any{"project": "plain", "text": "Ran work again on backup after its model's limit."})
			return provider.Result{Text: "retried"}
		}
		return harness.MasterScript(ctx, c)
	}, harness.Ok)
	e.MasterAwake()
	failed := e.WaitState(e.Run(p, "work"), "error")
	e.UseModels("master.on_error", "fake")
	r := e.Start("master", "on_error", map[string]any{"kind": "failed", "process": failed.ID, "project": "plain", "command": "work",
		"type": fault.ModelLimit, "text": "fake reached its usage limit"})
	e.WaitState(r, "done")
	mu.Lock()
	defer mu.Unlock()
	if !outsideBad || !strings.Contains(outside, "not in the assignment") {
		t.Fatalf("a model outside the command's assignment is refused: %v %s", outsideBad, outside)
	}
	if retriedBad {
		t.Fatalf("the retry on the next model of the chain: %s", retried)
	}
	runs := e.RunsOf("plain", "work")
	if len(runs) != 2 {
		t.Fatalf("one retry: %+v", runs)
	}
	again := runs[0]
	if again.ID == failed.ID {
		again = runs[1]
	}
	again = e.WaitState(again.ID, "done")
	if again.Provider != "backup" || again.Follows != failed.ID {
		t.Fatalf("the retry runs on the model named and follows the failed run: %+v", again)
	}
	lines := 0
	for _, n := range e.Notes() {
		if n.Author != "deck" && strings.Contains(n.Text, "Ran work again on backup") {
			lines++
		}
	}
	if lines != 1 {
		t.Fatalf("the feed has one line of the act: %+v", e.Notes())
	}
}

// TestTheMasterRetriesOnlyOnAModelThatCanTakeIt: a retry on a model of the chain paused by its limit is refused with
// when it resets, and no run starts.
func TestTheMasterRetriesOnlyOnAModelThatCanTakeIt(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var out string
	var bad bool
	e, _, p := harness.TwoModels(t, func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "work":
			return provider.Fail(fault.TaskFailed, "the site did not answer")
		case "on_error":
			o, b := c.Tool(ctx, "process_retry", map[string]any{"process": failureOf(c).Process, "model": "backup"})
			mu.Lock()
			out, bad = o, b
			mu.Unlock()
			return provider.Result{Text: "looked"}
		}
		return harness.MasterScript(ctx, c)
	}, func(ctx context.Context, c *harness.Call) provider.Result {
		return harness.Limited(harness.T0.Add(2 * time.Hour))
	}, harness.WithClock())
	side := e.Project("side", harness.TestManifest([]string{harness.AgentCommand("hold", "")}, nil))
	e.UseModels("side.hold", "backup")
	e.WaitState(e.Run(side, "hold"), "waiting:limit")
	e.MasterAwake()
	failed := e.WaitState(e.Run(p, "work"), "error")
	e.UseModels("master.on_error", "fake")
	r := e.Start("master", "on_error", map[string]any{"kind": "failed", "process": failed.ID, "project": "plain", "command": "work",
		"type": fault.TaskFailed, "text": "the site did not answer"})
	e.WaitState(r, "done")
	mu.Lock()
	defer mu.Unlock()
	if !bad || !strings.Contains(out, "cannot take the retry until") {
		t.Fatalf("a model paused by its limit is refused with its reset: %v %s", bad, out)
	}
	if runs := e.RunsOf("plain", "work"); len(runs) != 1 {
		t.Fatalf("no run starts: %+v", runs)
	}
}

// TestTheMasterNeverRetriesAnUnknownOutcome: a retry of a process with a call of unknown outcome is refused and the
// owner's choice stays; without its right modules on the module the master's retry is refused.
func TestTheMasterNeverRetriesAnUnknownOutcome(t *testing.T) {
	t.Parallel()
	svc, release := harness.HangingService(t, 1)
	defer release(0)
	home := t.TempDir()
	clock := &harness.Clock{At: time.Date(2026, 9, 25, 8, 0, 0, 0, time.Local)}
	e := harness.New(t, harness.WithHome(home), harness.WithProvider(&harness.Fake{}), harness.WithClock(clock))
	e.Project("clips", harness.GenerateManifest(svc.URL))
	e.Grant("clips", "send", "generate", "make")
	clock.Add(time.Hour + time.Minute)
	e.App.Scheduler.Tick(context.Background())
	e.Until("the call reaches the service", func() bool { return len(svc.Requests()) == 1 })

	var mu sync.Mutex
	var refusals []string
	master := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() != "on_error" {
			return harness.MasterScript(ctx, c)
		}
		out, bad := c.Tool(ctx, "process_retry", map[string]any{"process": failureOf(c).Process})
		mu.Lock()
		if bad {
			refusals = append(refusals, out)
		} else {
			refusals = append(refusals, "made: "+out)
		}
		mu.Unlock()
		return provider.Result{Text: "looked"}
	}}
	e2 := e.Restart(harness.WithProvider(master))
	var unknown int64
	e2.Until("the unknown outcome", func() bool {
		for _, a := range e2.Asks() {
			if a.Kind == "unknown" {
				unknown = a.ID
			}
		}
		return unknown != 0
	})
	lost := e2.RunsOf("clips", "make")[0]
	e2.MasterAwake()
	e2.UseModels("master.on_error", "fake")
	look := func() string {
		e2.T.Helper()
		r := e2.Start("master", "on_error", map[string]any{"kind": "failed", "process": lost.ID, "project": "clips", "command": "make",
			"type": fault.DeckRestart})
		e2.WaitState(r, "done")
		mu.Lock()
		defer mu.Unlock()
		return refusals[len(refusals)-1]
	}
	if out := look(); !strings.Contains(out, "unknown outcome") {
		t.Fatalf("a retry of a call of unknown outcome is refused: %s", out)
	}
	if !slices.ContainsFunc(e2.Asks(), func(a harness.Ask) bool { return a.ID == unknown && a.Kind == "unknown" }) {
		t.Fatalf("the owner's retry or consider done stays: %+v", e2.Asks())
	}
	if n := len(e2.RunsOf("clips", "make")); n != 1 || len(svc.Requests()) != 1 {
		t.Fatalf("nothing ran again: %d runs, %d requests", n, len(svc.Requests()))
	}
	// The owner cannot take the master's grants away; the row stands for a master without the right modules.
	e2.SQL(`DELETE FROM right_grant WHERE name = 'modules' AND project_id = (SELECT id FROM project WHERE name = 'master')`)
	if out := look(); !strings.Contains(out, "holds no right modules") {
		t.Fatalf("the master without its right modules on the module is refused: %s", out)
	}
}

// TestReviewCallsOnlyWhatItsCommandLists: the daily review reads, adapts a module's manifest and tells the owner;
// deleting a project is not among its tools, and a call by name is refused.
func TestReviewCallsOnlyWhatItsCommandLists(t *testing.T) {
	t.Parallel()
	var tools []string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		tools = c.Req.AllowedTools
		out, bad := c.Tool(ctx, "project_delete", map[string]any{"project": "work"})
		return provider.Result{Text: fmt.Sprintf("%v %s", bad, out)}
	}))

	e.MasterAwake()
	e.Project("work", harness.Declared(harness.PlainManifest))
	var r struct{ Process int64 }
	e.Must("master.review", map[string]any{}, &r)
	got := e.WaitState(r.Process, "done", "error")
	if !strings.HasPrefix(string(got.Result), `"true`) || !slices.Contains(tools, "mcp__deck__owner_notify") || !slices.Contains(tools, "mcp__deck__health_list") || slices.Contains(tools, "mcp__deck__suggest") ||
		!slices.Contains(tools, "mcp__deck__manifest_save") || !slices.Contains(tools, "mcp__deck__module_use_list") ||
		slices.Contains(tools, "mcp__deck__project_delete") || slices.Contains(tools, "mcp__deck__record_delete") {
		t.Fatalf("the review gets the tools it lists and no other: %s %v", got.Result, tools)
	}
}

// TestADeletedProjectTakesItsErrorDayWithIt: a new project under the name of a deleted one does not inherit its
// day of silence towards the master.
func TestADeletedProjectTakesItsErrorDayWithIt(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.MasterScript), harness.WithClock())
	e.MasterAwake()
	e.WaitState(e.Run(e.Project("work", harness.Declared(harness.PlainManifest)), "work"), "error")
	e.Until("on_error", func() bool { rs := e.RunsOf("master", "on_error"); return len(rs) == 1 && rs[0].State == "done" })
	e.Must("deck.project_delete", map[string]any{"project": "work"}, nil)
	e.WaitState(e.Run(e.Project("work", harness.Declared(harness.PlainManifest)), "work"), "error")
	e.Until("on_error of the new project", func() bool { return len(e.RunsOf("master", "on_error")) == 2 })
}

// TestABlockThatFailsOnAScreenReachesTheMaster: a block of a module screen that fails on the records there are
// is in the health of the module and goes to the master once per block and revision of the manifest.
func TestABlockThatFailsOnAScreenReachesTheMaster(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.MasterScript))
	e.MasterAwake()
	broken := strings.Replace(harness.WebNotes, `"columns": [{"label": "Title", "bind": "title"}`, `"columns": [{"label": "Title", "bind": "title"}, {"label": "Score", "bind": "score > 0 ? score : nil"}`, 1)
	if broken == harness.WebNotes {
		t.Fatal("fixture replacement did not apply")
	}
	for _, name := range []string{"web", "web2"} {
		e.Project(name, harness.Declared(broken))
		e.Must("deck.document_save", map[string]any{"project": name, "name": "custom/chart.html", "kind": "custom", "text": "<p>x</p>"}, nil)
		e.Must("deck.record_upsert", map[string]any{"project": name, "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "b"})}, nil)
	}
	e.Read("web", "main", nil)
	e.Until("on_error", func() bool { return len(e.RunsOf("master", "on_error")) == 1 })
	got, _ := e.App.Store.Q.GetProcess(context.Background(), e.RunsOf("master", "on_error")[0].ID)
	if !strings.Contains(got.Input, `"screen":"main"`) || !strings.Contains(got.Input, `"project":"web"`) || !strings.Contains(got.Input, "Score") {
		t.Fatalf("the master gets the screen, the block and the error: %s", got.Input)
	}
	e.Read("web2", "main", nil)
	e.WaitHealth("screen:web2.main", "error")
	hs := e.Health("web")
	found := false
	for _, h := range hs {
		found = found || h.Subject == "screen:web.main" && h.Status == "error"
	}
	if !found {
		t.Fatalf("the health of the module names the screen: %+v", hs)
	}
	e.Read("web", "main", nil)
	if n := len(e.RunsOf("master", "on_error")); n != 2 {
		t.Fatalf("once per block and revision of each module: %d", n)
	}
	e.Must("deck.manifest_save", map[string]any{"project": "web", "manifest": harness.WebNotes}, nil)
	hs = e.Health("web")
	for _, h := range hs {
		if h.Subject == "screen:web.main" {
			t.Fatalf("a new revision starts the screen over: %+v", hs)
		}
	}
}

// TestABlockThatFailsIsInTheHealthOfItsModule: a failing block is in the health of its module, which a read of other
// blocks after an event does not clear.
func TestABlockThatFailsIsInTheHealthOfItsModule(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.MasterScript))
	e.MasterAwake()
	broken := strings.Replace(harness.WebNotes, `"columns": [{"label": "Title", "bind": "title"}`, `"columns": [{"label": "Title", "bind": "title"}, {"label": "Score", "bind": "score > 0 ? score : nil"}`, 1)
	e.Project("web", harness.Declared(broken))
	e.Must("deck.document_save", map[string]any{"project": "web", "name": "custom/chart.html", "kind": "custom", "text": "<p>x</p>"}, nil)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "b"})}, nil)
	e.Read("web", "main", nil)
	e.Read("web", "main", map[string]any{"topic": "asks"})
	hs := e.Health("web")
	if !slices.ContainsFunc(hs, func(h harness.HealthRow) bool {
		return h.Subject == "screen:web.main" && h.Status == "error"
	}) {
		t.Fatalf("the health of the module names the screen, and a read of some of its blocks keeps it: %+v", hs)
	}
}

// TestADocumentDeckNoLongerShipsLeavesTheMaster: a document deck wrote into project master that it ships no more
// goes on the next start; one the owner changed stays his.
func TestADocumentDeckNoLongerShipsLeavesTheMaster(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home), harness.WithProvider(&harness.Fake{}))
	for _, q := range []string{
		`INSERT INTO document (workspace_id, project_id, kind, name, current) SELECT 1, id, 'skill', 'skills/old/SKILL.md', 1 FROM project WHERE name = 'master'`,
		`INSERT INTO document_revision (document_id, n, text, author) SELECT id, 1, 'old', 'deck' FROM document WHERE name = 'skills/old/SKILL.md'`,
		`INSERT INTO document (workspace_id, project_id, kind, name, current) SELECT 1, id, 'skill', 'skills/kept/SKILL.md', 2 FROM project WHERE name = 'master'`,
		`INSERT INTO document_revision (document_id, n, text, author) SELECT id, 1, 'kept', 'deck' FROM document WHERE name = 'skills/kept/SKILL.md'`,
		`INSERT INTO document_revision (document_id, n, text, author) SELECT id, 2, 'mine', 'owner' FROM document WHERE name = 'skills/kept/SKILL.md'`,
	} {
		// Skills an older deck wrote into the master, past the checks of a save.
		e.SQL(q)
	}
	_ = e.App.Close()
	e = harness.New(t, harness.WithHome(home), harness.WithProvider(&harness.Fake{}))
	var ds []struct {
		Name    string
		Deleted bool
	}
	e.Must("deck.documents_list", map[string]any{"project": "master", "with_deleted": true}, &ds)
	deleted := map[string]bool{}
	for _, d := range ds {
		deleted[d.Name] = d.Deleted
	}
	for name, gone := range map[string]bool{"skills/old/SKILL.md": true, "skills/kept/SKILL.md": false, "prompts/reply.md": false} {
		if was, ok := deleted[name]; !ok || was != gone {
			t.Fatalf("%s: deleted %v, want %v (listed %v)", name, was, gone, ok)
		}
	}
}

// TestOnErrorCallsOnlyWhatItsCommandLists: the agent that reads the output of failed processes reads and tells the
// owner; deleting a project is not among its tools, and a call by name is refused with the project left in place.
func TestOnErrorCallsOnlyWhatItsCommandLists(t *testing.T) {
	t.Parallel()
	var tools []string
	var listed, deleted string
	var listedBad, deletedBad bool
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		tools = c.Req.AllowedTools
		listed, listedBad = c.Tool(ctx, "projects_list", map[string]any{})
		deleted, deletedBad = c.Tool(ctx, "project_delete", map[string]any{"project": "work"})
		return provider.Result{Text: "looked"}
	}))

	e.MasterAwake()
	e.Project("work", harness.Declared(harness.PlainManifest))
	var r struct{ Process int64 }
	e.Must("master.on_error", map[string]any{"project": "work", "screen": "main", "error": "b0: broken"}, &r)
	e.WaitState(r.Process, "done")
	if listedBad || !strings.Contains(listed, `"work"`) || !slices.Contains(tools, "mcp__deck__projects_list") {
		t.Fatalf("on_error calls what its command lists: %v %s %v", listedBad, listed, tools)
	}
	if !deletedBad || slices.Contains(tools, "mcp__deck__project_delete") {
		t.Fatalf("on_error may not delete a project: %v %s %v", deletedBad, deleted, tools)
	}
	var ps []struct{ Name string }
	e.Must("deck.projects_list", nil, &ps)
	if !slices.ContainsFunc(ps, func(p struct{ Name string }) bool { return p.Name == "work" }) {
		t.Fatalf("the project stays: %+v", ps)
	}
}
