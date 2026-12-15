package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// callAsk is the open ask of a call of command, with where it goes as the owner reads it.
func callAsk(e *harness.Env, command string) (int64, string) {
	e.T.Helper()
	var as []struct {
		ID      int64  `json:"id"`
		Kind    string `json:"kind"`
		Command string `json:"command"`
		Where   string `json:"where"`
		Who     string `json:"who"`
	}
	e.Must("deck.asks_list", nil, &as)
	for _, a := range as {
		if a.Kind == "call" && a.Command == command {
			return a.ID, a.Who + ": " + a.Where
		}
	}
	e.T.Fatalf("no call of %s waits for the owner: %+v", command, as)
	return 0, ""
}

// TestAModuleProposesAnAssignmentOfAnotherProject: a script's deck.assignment_set for another project waits for the
// owner, who sees it before and after; yes applies it, no leaves it, a yes after a change is refused.
func TestAModuleProposesAnAssignmentOfAnotherProject(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "gemma", "kind": "text", "call_usd": 0.02}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.DeckCallScript)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}, nil)
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/gemma"}) {
		t.Fatalf("the owner's call applies at once: %v", got)
	}

	propose := map[string]any{"role": "text", "project": "films", "model": "openrouter/qwen"}
	if c := e.ScriptCall("picker", "deck.assignment_set", propose); c.Status != 202 || !strings.Contains(c.Body, "waits for the owner") {
		t.Fatalf("the proposal waits for the owner: %+v", c)
	}
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/gemma"}) {
		t.Fatalf("nothing changes before the owner's yes: %v", got)
	}
	ask, where := callAsk(e, "deck.assignment_set")
	if !strings.Contains(where, "text of films: openrouter/gemma → openrouter/qwen, openrouter/gemma") {
		t.Fatalf("the owner sees what the assignment was and what it becomes: %s", where)
	}
	e.Answer(ask, "allow")
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen", "openrouter/gemma"}) {
		t.Fatalf("the owner's yes applies the assignment as asked: %v", got)
	}

	only := map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}
	if c := e.ScriptCall("picker", "deck.assignment_set", only); c.Status != 202 {
		t.Fatalf("a second proposal waits too: %+v", c)
	}
	ask, _ = callAsk(e, "deck.assignment_set")
	e.Answer(ask, "deny")
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen", "openrouter/gemma"}) {
		t.Fatalf("the owner's no leaves the assignment: %v", got)
	}

	if c := e.ScriptCall("picker", "deck.assignment_set", only); c.Status != 202 {
		t.Fatalf("a third proposal waits too: %+v", c)
	}
	ask, _ = callAsk(e, "deck.assignment_set")
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}, nil)
	e.Until("the owner's own assignment to close the proposal for the same place", func() bool { return e.AskState(ask) == "answered" })
	if code, out := e.In("ru").Call("deck.ask_answer", map[string]any{"ask": ask, "answer": "allow"}); code != 410 || !strings.Contains(string(out), "на этот запрос уже ответили") {
		t.Fatalf("a yes to an assignment that changed meanwhile is refused in the owner's words: %d %s", code, out)
	}
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen"}) {
		t.Fatalf("the refused yes changes nothing: %v", got)
	}

	pin := map[string]any{"role": "text", "project": "films", "command": "cut", "models": []string{"openrouter/qwen"}}
	for _, same := range []map[string]any{{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}, pin} {
		if c := e.ScriptCall("picker", "deck.assignment_set", same); c.Status != 200 || !strings.Contains(c.Body, `"unchanged":true`) {
			t.Fatalf("a proposal of the models a place has, in force or inherited, asks the owner nothing: %+v", c)
		}
	}
	var left []harness.Ask
	if e.Must("deck.asks_list", nil, &left); len(left) != 0 {
		t.Fatalf("nothing waits for the owner: %+v", left)
	}

	if c := e.ScriptCall("picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"nope"}}); c.Status != 404 {
		t.Fatalf("a proposal deck cannot apply is refused at once, not held: %+v", c)
	}
}

// TestNoCallerAppliesAnAssignmentPastTheOwner: a token and an agent of a module wait for the owner too, and a trial
// is refused.
func TestNoCallerAppliesAnAssignmentPastTheOwner(t *testing.T) {
	t.Parallel()
	var said string
	var bad bool
	turns := 0
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if turns++; turns > 1 {
			return provider.Result{Text: "done"}
		}
		said, bad = c.Tool(ctx, "assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
		return provider.Result{Text: "proposed"}
	}))

	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	films := e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.DeckCallScript)

	id := e.Run(films, "work")
	e.WaitState(id, "waiting:answer")
	if got := e.Assigned("films", "text"); got != nil {
		t.Fatalf("an agent's call does not apply before the owner's yes: %v", got)
	}
	if bad || !strings.Contains(said, "waits for the owner") {
		t.Fatalf("the agent is told its call waits for the owner: %v %s", bad, said)
	}
	ask, _ := callAsk(e, "deck.assignment_set")
	e.Answer(ask, "deny")
	e.WaitState(id, "done")

	_, tok := e.Token("terminal", "deck.assignment_set")
	s, err := e.Terminal(tok)
	if err != nil {
		t.Fatal(err)
	}
	if out, failed := harness.Use(s, "assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}); failed || !strings.Contains(out, "waits for the owner") {
		t.Fatalf("a token's call waits for the owner: %v %s", failed, out)
	}
	if got := e.Assigned("films", "text"); got != nil {
		t.Fatalf("a token's call does not apply before the owner's yes: %v", got)
	}

	raw, _ := json.Marshal(map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	var try struct{ Process int64 }
	e.Must("deck.command_try", map[string]any{"command": "picker.main", "live": true,
		"input": string(harness.MustJSON(map[string]any{"method": "deck.assignment_set", "form": string(raw)}))}, &try)
	p := e.WaitState(try.Process, "done", "error")
	var c harness.Called
	_ = json.Unmarshal(p.Result, &c)
	if c.Status != 403 || !strings.Contains(c.Body, "trial or a draft") {
		t.Fatalf("a trial does not propose an assignment: %+v", p)
	}
	if got := e.Assigned("films", "text"); got != nil {
		t.Fatalf("nothing applied past the owner: %v", got)
	}
	ask, who := callAsk(e, "deck.assignment_set")
	if !strings.HasPrefix(who, "token #") {
		t.Fatalf("the owner sees who asks: %s", who)
	}
	e.Answer(ask, "allow")
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen"}) {
		t.Fatalf("the owner's yes applies the token's proposal: %v", got)
	}
}

// TestAToolCommandOfAModuleDoesNotClearAnAssignment: a command of a module whose one call is deck.assignment_set,
// allowed to run without asking, still leaves the assignment to the owner's button.
func TestAToolCommandOfAModuleDoesNotClearAnAssignment(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.Manifest(`{"commands": [{"name": "propose", "title": "Propose", "description": "Proposes an assignment.",
    "input": {"type": "object", "properties": {"role": {"type": "string"}, "project": {"type": "string"}, "models": {"type": "array", "items": {"type": "string"}}}, "required": ["role"]},
    "executor": {"type": "tool", "tool": "deck.assignment_set"}}],
  "rights": [{"right": "send", "what": ["propose"], "why": "proposes assignments"}]}`))
	e.Grant("picker", "send", "propose")
	_, tok := e.Token("terminal", "picker.*")
	var r struct{ Process int64 }
	if code, out := e.As(tok).Call("picker.propose", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}); code != 200 || json.Unmarshal(out, &r) != nil {
		t.Fatalf("the command runs: %d %s", code, out)
	}
	e.WaitAsk()
	ask, where := callAsk(e, "deck.assignment_set")
	if got := e.Assigned("films", "text"); got != nil || !strings.Contains(where, "text of films: deck's default → openrouter/qwen") {
		t.Fatalf("its call of deck.assignment_set waits for the owner: %v %s", got, where)
	}
	e.Answer(ask, "allow")
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen"}) {
		t.Fatalf("the owner's yes applies it: %v", got)
	}
}

// TestAModelsReadOfAProjectOpensNoDataOfIt: data on films:models reads the models of films and
// not its records; dropping models for a read of the project asks the owner again.
func TestAModelsReadOfAProjectOpensNoDataOfIt(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("films", harness.ScriptManifest("main", "", ""))
	module := harness.ScriptManifest("main", "", "")
	e.Project("watcher", harness.Declare(module, `{"right": "data", "what": ["films:models"], "why": "reads it"}`))
	e.SaveScript("watcher", "scripts/main.py", harness.DeckCallScript)
	if c := e.ScriptCall("watcher", "deck.models_list", map[string]any{"project": "films", "fields": []string{"work"}}); c.Status != 200 || !strings.Contains(c.Body, `"command":"publish"`) {
		t.Fatalf("the module reads the models of films: %+v", c)
	}
	if c := e.ScriptCall("watcher", "deck.records_list", map[string]any{"project": "films", "collection": "items"}); c.Status != 403 {
		t.Fatalf("it reads no records of films: %+v", c)
	}
	_, tok := e.Token("terminal", "deck.*")
	_, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "watcher",
		"manifest": harness.Declare(module, `{"right": "data", "what": ["films"], "why": "reads it"}`)})
	var saved struct{ Ungranted []string }
	_ = json.Unmarshal(out, &saved)
	if !slices.Contains(saved.Ungranted, "it reads your data: films") {
		t.Fatalf("a read of the project in place of its models waits for the owner's grant: %s", out)
	}
	if c := e.ScriptCall("watcher", "deck.records_list", map[string]any{"project": "films", "collection": "items"}); c.Status != 403 {
		t.Fatalf("it reads no records of films before the owner grants it: %+v", c)
	}
}

// TestAModuleReadsTheModelsOfEveryProjectByARight: data on *:models, granted by the owner, lets
// scripts and agents read the models of another project, never a key; an assignment still waits for the owner.
func TestAModuleReadsTheModelsOfEveryProjectByARight(t *testing.T) {
	t.Parallel()
	var heard string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		heard, _ = c.Tool(ctx, "models_list", map[string]any{"project": "films", "fields": []string{"work"}})
		return provider.Result{Text: "read"}
	}))

	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "sk-or-hidden"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}, nil)
	module := harness.ScriptManifest("main", "", "")
	watcher := e.Project("watcher", module)
	e.SaveScript("watcher", "scripts/main.py", harness.DeckCallScript)

	read := map[string]any{"project": "films"}
	if c := e.ScriptCall("watcher", "deck.models_list", read); c.Status != 403 || !strings.Contains(c.Body, "does not read films:models") {
		t.Fatalf("without the right a module does not read the models of another project: %+v", c)
	}

	_, tok := e.Token("terminal", "deck.*")
	wider := harness.Declare(module, `{"right": "data", "what": ["*:models"], "why": "reads it"}`)
	_, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "watcher", "manifest": wider})
	var saved struct{ Ungranted []string }
	_ = json.Unmarshal(out, &saved)
	if !slices.Contains(saved.Ungranted, "it reads your data: *:models") {
		t.Fatalf("the right waits for the owner's grant, named plainly: %s", out)
	}
	if c := e.ScriptCall("watcher", "deck.models_list", read); c.Status != 403 {
		t.Fatalf("the right is not in force before the owner's yes: %+v", c)
	}
	e.Grant("watcher", "data", "*:models")

	c := e.ScriptCall("watcher", "deck.models_list", map[string]any{"project": "films", "fields": []string{"assignments", "work", "connections"}})
	var m struct {
		harness.ModelsOut
		Work []struct {
			Project string `json:"project"`
			Command string `json:"command"`
		} `json:"work"`
	}
	if err := json.Unmarshal([]byte(c.Body), &m); c.Status != 200 || err != nil {
		t.Fatalf("with the right a script reads the models of another project: %+v", c)
	}
	if len(m.Assignments) != 1 || m.Assignments[0].Project != "films" || len(m.Work) == 0 || m.Work[0].Project != "films" || m.Work[0].Command != "work" {
		t.Fatalf("it reads the assignments and the work of that project: %s", c.Body)
	}
	if strings.Contains(c.Body, "sk-or-hidden") || strings.Contains(c.Body, "key_secret") {
		t.Fatalf("the right gives no key: %s", c.Body)
	}

	e.WaitState(e.Run(watcher, "publish"), "done")
	if !strings.Contains(heard, `"project":"films"`) || !strings.Contains(heard, `"command":"work"`) {
		t.Fatalf("an agent of the module reads it too: %s", heard)
	}

	if c := e.ScriptCall("watcher", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{}}); c.Status != 202 {
		t.Fatalf("the right reads only; an assignment still waits for the owner: %+v", c)
	}
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen"}) {
		t.Fatalf("nothing changes by the right: %v", got)
	}
	data := harness.Declare(module, `{"right": "data", "what": ["*.items"], "why": "reads it"}`)
	e.Refused("deck.manifest_save", map[string]any{"project": "watcher", "manifest": data}, 422, "which only the master reads")
}

// TestAModuleReadsTheRunsOfAnotherProjectInBriefByARight: data on *:runs, granted by the owner,
// lists the runs of another project: what ran, how it ended, on which model; never input, result or log.
func TestAModuleReadsTheRunsOfAnotherProjectInBriefByARight(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`), Text: "secret result"}
	}))

	plain := e.Project("plain", harness.TestManifest([]string{harness.AgentCommand("work", `{"type": "object", "properties": {"q": {"type": "string"}}}`)}, nil))
	id := e.Run(plain, "work")
	e.WaitState(id, "done")
	module := harness.ScriptManifest("main", "", "")
	e.Project("watcher", module)
	e.SaveScript("watcher", "scripts/main.py", harness.DeckCallScript)
	list := map[string]any{"project": "plain"}
	if c := e.ScriptCall("watcher", "deck.processes_list", list); c.Status != 403 || !strings.Contains(c.Body, "the right data in its manifest") {
		t.Fatalf("without the right a module does not list the runs of another project, and is told what gives it: %+v", c)
	}
	_, tok := e.Token("terminal", "deck.*")
	_, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "watcher",
		"manifest": harness.Declare(module, `{"right": "data", "what": ["*:runs"], "why": "reads it"}`)})
	var saved struct{ Ungranted []string }
	_ = json.Unmarshal(out, &saved)
	if !slices.Contains(saved.Ungranted, "it reads your data: *:runs") {
		t.Fatalf("the right waits for the owner's grant, named plainly: %s", out)
	}
	e.Grant("watcher", "data", "*:runs")
	c := e.ScriptCall("watcher", "deck.processes_list", map[string]any{"project": "plain",
		"fields": []string{"command", "state", "provider", "started_at", "result", "input", "session_id"}})
	var runs []map[string]any
	if c.Status != 200 || json.Unmarshal([]byte(c.Body), &runs) != nil || len(runs) != 1 {
		t.Fatalf("with the right the module lists the runs of plain: %+v", c)
	}
	if r := runs[0]; r["command"] != "work" || r["state"] != "done" || r["provider"] != "fake" || r["result"] != nil || r["input"] != nil ||
		r["session_id"] != nil || r["started_at"] == nil {
		t.Fatalf("a run of another project is brief: %v", r)
	}
	if c := e.ScriptCall("watcher", "deck.records_list", map[string]any{"project": "plain", "collection": "items"}); c.Status != 403 {
		t.Fatalf("the runs open no data of the project: %+v", c)
	}
	if c := e.ScriptCall("watcher", "deck.processes_list", map[string]any{"project": "master"}); c.Status != 403 {
		t.Fatalf("every project is not the master, whose runs hold the owner's topics: %+v", c)
	}
}

// TestAModuleProposesSeveralAssignmentsWithOneButton: deck.assignment_set with assignments waits for one yes of the
// owner, who sees each place before and after; each is checked as its own call, and the link of the ask is the ask.
func TestAModuleProposesSeveralAssignmentsWithOneButton(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "gemma", "kind": "text", "call_usd": 0.02}, nil)
	for _, p := range []string{"films", "books", "songs"} {
		e.Project(p, harness.PlainManifest)
	}
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.DeckCallScript)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}, nil)

	several := func(list ...map[string]any) map[string]any {
		raw, _ := json.Marshal(list)
		return map[string]any{"assignments": string(raw)}
	}
	bad := several(map[string]any{"role": "text", "project": "books", "models": []string{"openrouter/qwen"}},
		map[string]any{"role": "text", "project": "songs", "models": []string{"nope"}})
	if c := e.ScriptCall("picker", "deck.assignment_set", bad); c.Status != 404 {
		t.Fatalf("one assignment deck cannot apply refuses them all at once: %+v", c)
	}
	if c := e.ScriptCall("picker", "deck.assignment_set", several(map[string]any{"role": "text", "project": "books", "models": []string{"openrouter/qwen"}},
		map[string]any{"role": "text", "project": "books", "model": "openrouter/gemma"})); c.Status != 422 {
		t.Fatalf("a place named twice is refused: %+v", c)
	}

	c := e.ScriptCall("picker", "deck.assignment_set", several(
		map[string]any{"role": "text", "project": "films", "model": "openrouter/qwen"},
		map[string]any{"role": "text", "project": "books", "models": []string{"openrouter/qwen"}},
		map[string]any{"role": "text", "project": "songs", "models": []string{"openrouter/gemma", "openrouter/qwen"}}))
	var waiting struct {
		Waiting int64
		Link    string
	}
	if c.Status != 202 || json.Unmarshal([]byte(c.Body), &waiting) != nil || waiting.Waiting == 0 {
		t.Fatalf("the assignments wait for the owner: %+v", c)
	}
	var as []struct {
		ID    int64
		Where string
		Link  string
	}
	e.Must("deck.asks_list", nil, &as)
	if len(as) != 1 || as[0].ID != waiting.Waiting {
		t.Fatalf("three assignments wait for one ask: %+v", as)
	}
	for _, line := range []string{"text of films: openrouter/gemma → openrouter/qwen, openrouter/gemma",
		"text of books: deck's default → openrouter/qwen", "text of songs: deck's default → openrouter/gemma, openrouter/qwen"} {
		if !strings.Contains(as[0].Where, line) {
			t.Fatalf("the owner sees each place before and after: %s", as[0].Where)
		}
	}
	_, raw := e.In("ru").Call("deck.asks_list", nil)
	var ru []struct{ Where string }
	if err := json.Unmarshal(raw, &ru); err != nil || len(ru) != 1 {
		t.Fatalf("one ask in Russian too: %s", raw)
	}
	lines := strings.Split(ru[0].Where, "\n")
	for _, l := range lines {
		if !strings.HasPrefix(l, "текст для ") || strings.Contains(l, "deck's default") {
			t.Fatalf("every assignment of the ask reads in Russian: %q", ru[0].Where)
		}
	}
	if len(lines) != 3 || !strings.Contains(ru[0].Where, "по умолчанию deck → openrouter/qwen") {
		t.Fatalf("each assignment on its line: %q", ru[0].Where)
	}
	if want := "#/deck/cockpit?focus=" + strconv.FormatInt(as[0].ID, 10); as[0].Link != want || waiting.Link != want {
		t.Fatalf("the link of the ask opens the ask itself: %q %q", as[0].Link, waiting.Link)
	}
	if got := e.Assigned("books", "text"); got != nil {
		t.Fatalf("nothing changes before the owner's yes: %v", got)
	}
	e.Answer(as[0].ID, "allow")
	for p, want := range map[string][]string{"films": {"openrouter/qwen", "openrouter/gemma"}, "books": {"openrouter/qwen"}, "songs": {"openrouter/gemma", "openrouter/qwen"}} {
		if got := e.Assigned(p, "text"); !slices.Equal(got, want) {
			t.Fatalf("one yes applies every assignment: %s %v", p, got)
		}
	}

	var out struct{ Assignments []struct{ Project string } }
	e.Must("deck.assignment_set", several(map[string]any{"role": "text", "project": "books", "models": []string{}},
		map[string]any{"role": "text", "project": "songs", "models": []string{"openrouter/qwen"}}), &out)
	if len(out.Assignments) != 2 || e.Assigned("books", "text") != nil || !slices.Equal(e.Assigned("songs", "text"), []string{"openrouter/qwen"}) {
		t.Fatalf("the owner's call of several applies at once: %+v", out)
	}
	e.Refused("deck.assignment_set", map[string]any{"role": "text", "assignments": "[]"}, 422, "instead of")
	e.Refused("deck.assignment_set", map[string]any{}, 422, "give role")
}

// TestFallbacksFormPicksFromLists: both fallbacks forms pick the command and models from lists, hold one ordered
// list and keep the module they open from; the owner's order from a module holds at once (MDL-045, MDL-044).
func TestFallbacksFormPicksFromLists(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "gemma", "kind": "text", "call_usd": 0.02}, nil)
	e.Project("films", harness.ModelManifest)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "command": "factcheck", "models": []string{"openrouter/qwen", "openrouter/gemma"}}, nil)

	type form struct {
		Commands []struct {
			Input struct {
				Properties map[string]any `json:"properties"`
			} `json:"input"`
		} `json:"commands"`
		Values   map[string]any              `json:"values"`
		Fixed    map[string]any              `json:"fixed"`
		Readonly []string                    `json:"readonly"`
		Choices  map[string][]map[string]any `json:"choices"`
	}
	read := func(project string, params map[string]any) form {
		t.Helper()
		raw, _ := json.Marshal(params)
		for _, d := range e.Screen(project, "settings", map[string]any{"params": string(raw), "dialog": "assign"}) {
			var f form
			if strings.Contains(string(d["value"]), `"name":"deck.assignment_set"`) && json.Unmarshal(d["value"], &f) == nil && len(f.Commands) == 1 {
				return f
			}
		}
		t.Fatalf("no fallbacks form on %s settings with %v", project, params)
		return form{}
	}
	picks := func(f form, field string) []any {
		var out []any
		for _, o := range f.Choices[field] {
			out = append(out, o["value"])
		}
		return out
	}
	check := func(where string, f form) {
		t.Helper()
		props := f.Commands[0].Input.Properties
		if props["model"] != nil || props["assignments"] != nil || props["models"] == nil {
			t.Fatalf("%s: one ordered list of models, no model beside it: %v", where, slices.Collect(maps.Keys(props)))
		}
		if !slices.Contains(picks(f, "command"), any("factcheck")) || slices.Contains(picks(f, "command"), any("films.factcheck")) {
			t.Fatalf("%s: the command is picked from the module's commands by its name: %v", where, f.Choices["command"])
		}
		if m := picks(f, "models"); !slices.Contains(m, any("openrouter/qwen")) || !slices.Contains(m, any("openrouter/gemma")) {
			t.Fatalf("%s: the models are picked from the list of models: %v", where, f.Choices["models"])
		}
	}
	check("the Models tab", read("", map[string]any{"tab": "Models", "role": "text"}))
	if f := read("", map[string]any{"tab": "Models", "role": "text", "project": "films", "command": "factcheck"}); f.Fixed["project"] != "films" {
		t.Fatalf("opened from a module's work, the form keeps its module: %+v", f)
	}

	open := e.Button("films", "settings", nil, "", map[string]any{"dialog": "assign", "command": "factcheck"})
	params, _ := open["params"].(map[string]any)
	if params["role"] != "text" || params["models"] != "openrouter/qwen,openrouter/gemma" {
		t.Fatalf("a command's card in the module's settings opens its fallbacks: %v", open)
	}
	f := read("films", params)
	check("the module's settings", f)
	if f.Fixed["project"] != "films" || f.Commands[0].Input.Properties["project"] != nil {
		t.Fatalf("the module's form keeps its module unseen: %+v", f)
	}
	if got := f.Values["models"]; fmt.Sprint(got) != "[openrouter/qwen openrouter/gemma]" {
		t.Fatalf("the form holds the order in force: %v", got)
	}

	in := maps.Clone(f.Values)
	maps.Copy(in, f.Fixed)
	in["models"] = []string{"openrouter/gemma", "openrouter/qwen"}
	e.Must("deck.assignment_set", in, nil)
	var left []harness.Ask
	if e.Must("deck.asks_list", nil, &left); len(left) != 0 {
		t.Fatalf("the owner's press asks nothing more: %+v", left)
	}
	var m harness.ModelsOut
	e.Must("deck.models_list", map[string]any{"project": "films"}, &m)
	i := slices.IndexFunc(m.Assignments, func(a harness.AssignmentOut) bool { return a.Command == "factcheck" && a.Role == "text" })
	if i < 0 || !slices.Equal(m.Assignments[i].Models, []string{"openrouter/gemma", "openrouter/qwen"}) {
		t.Fatalf("the new order of the fallbacks holds: %+v", m.Assignments)
	}
}
