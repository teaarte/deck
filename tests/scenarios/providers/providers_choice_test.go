package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/internal/app"
	"deck2/internal/events"
	"deck2/internal/health"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

func TestNoCloudCommandDoesNotTakeACloudProvider(t *testing.T) {
	t.Parallel()
	cloud, local := harness.NewACP(t), harness.NewACP(t)
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithACPPair(cloud, local))
	e.SetACP(cloud, 1, "cloud", "goose", harness.AcpLLM(t), false)
	p := e.Project("notes", harness.NotesManifest)
	if code, body := e.Call("notes.collect", map[string]any{}); code == 200 || !strings.Contains(string(body), "no provider fits") ||
		!strings.Contains(string(body), "add a model that has it in Settings → Models") {
		t.Fatalf("with no provider on own hardware the command does not start, and the owner reads where to add one: %d %s", code, body)
	}
	if code, body := e.Call("deck.assignment_set", map[string]any{"role": "agent", "project": "notes", "command": "collect", "models": []string{"cloud"}}); code == 200 ||
		!strings.Contains(string(body), "no_cloud") {
		t.Fatalf("a cloud provider is not picked for a command that stays off the cloud: %d %s", code, body)
	}
	e.SetACP(local, 1, "local", "goose", harness.AcpLLM(t), true)
	var list []struct {
		Name, Model string
		Choices     []string
	}
	e.Must("deck.commands_list", map[string]any{"project": "notes", "fields": []string{"name", "model", "choices"}}, &list)
	if list[0].Name != "notes.collect" || list[0].Model != "local" || !slices.Equal(list[0].Choices, []string{"local"}) {
		t.Fatalf("only the provider on own hardware fits: %+v", list)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "notes", "models": []string{"cloud"}}, nil)
	e.Refused("notes.collect", map[string]any{}, 422, "in the settings of the module: local")
	e.UseModels("notes.collect", "local")
	local.StreamText(4, harness.AcpTurn(`{"written": 0}`))
	if got := e.WaitState(e.Run(p, "collect"), "done", "error"); got.State != "done" || local.Calls() != 4 {
		t.Fatalf("the command runs on the chosen provider: %+v", got)
	}
	e.SetACP(local, 5, "local", "goose", harness.AcpLLM(t), false)
	if code, body := e.Call("notes.collect", map[string]any{}); code == 200 || !strings.Contains(string(body), "no_cloud") {
		t.Fatalf("a chosen provider that moved to the cloud is refused at the start: %d %s", code, body)
	}
	if n := cloud.Calls(); n != 3 {
		t.Fatalf("nothing but its self-check reached the cloud provider: %d calls", n)
	}
}

func TestProviderThatLeftTheOwnersHardwareStopsTheNextTurn(t *testing.T) {
	t.Parallel()
	local := harness.NewACP(t)
	e := harness.New(t, harness.WithACPPair(local, harness.NewACP(t)))
	e.SetACP(local, 1, "acp", "goose", harness.AcpLLM(t), true)
	local.StreamText(4, harness.AcpTurn(`{"written": 1}`))
	id := e.Run(e.AcpProject("notes", harness.NotesManifest), "collect")
	e.WaitState(id, "done")
	e.SetACP(local, 5, "acp", "goose", harness.AcpLLM(t), false)
	e.Must("deck.process_rework", map[string]any{"process": id, "remark": "one more"}, nil)
	got := e.WaitState(id, "error", "done")
	if got.State != "error" || !strings.Contains(got.Error, "no longer fits") || local.Calls() != 7 {
		t.Fatalf("a session that must stay off the cloud does not go on once its provider moved there: %+v, %d calls", got, local.Calls())
	}
}

func TestProviderIsSwitchedWithoutARestart(t *testing.T) {
	t.Parallel()
	api := harness.NewACP(t)
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result {
		return provider.Result{Text: "from the main provider"}
	}), harness.WithACPPair(api, harness.NewACP(t)))
	api.StreamText(0, harness.AcpTurn(`"from the API"`))
	e.SetACP(api, 1, "api", "goose", harness.AcpLLM(t), false)
	p := e.Project("plain", harness.PlainManifest)
	if got := e.WaitState(e.Run(p, "work"), "done"); string(got.Result) != `"from the main provider"` {
		t.Fatalf("without a setting the main provider runs: %+v", got)
	}
	e.UseModels("plain.work", "api")
	if got := e.WaitState(e.Run(p, "work"), "done"); string(got.Result) != `"from the API"` {
		t.Fatalf("the setting takes effect at the next start: %+v", got)
	}
	var list []struct{ Name, Model string }
	e.Must("deck.commands_list", map[string]any{"project": "plain", "fields": []string{"name", "model"}}, &list)
	e.UseModels("plain.work")
	if got := e.WaitState(e.Run(p, "work"), "done"); list[0].Model != "api" || string(got.Result) != `"from the main provider"` {
		t.Fatalf("an empty setting goes back to the default: %+v %+v", list, got)
	}
	if code, _ := e.Call("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "command": "nothing", "models": []string{"api"}}); code == 200 {
		t.Fatal("only agent commands take a provider")
	}
	suggests := strings.Replace(harness.PlainManifest, `"executor": {`, `"provider": "api", "executor": {`, 1)
	s := e.Project("suggests", suggests)
	if got := e.WaitState(e.Run(s, "work"), "done"); string(got.Result) != `"from the API"` {
		t.Fatalf("without a setting the provider the manifest suggests runs: %+v", got)
	}
}

func TestProviderWithoutAKeySendsNone(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-from-the-environment-of-deck")
	local := harness.NewACP(t)
	e := harness.New(t, harness.WithACPPair(local, harness.NewACP(t)))
	local.SelfCheck()
	local.StreamText(4, harness.AcpTurn(`"ok"`))
	llm := harness.AcpLLM(t)
	e.MustAgentModel(map[string]any{"name": "acp", "url": llm.URL + "/v1", "model": "m", "agent": "goose", "no_cloud": true})
	e.Until("the self-check", func() bool {
		h, err := health.Get(t.Context(), e.App.Store.Q, health.Of{}, "provider:acp")
		return err == nil && h.Status == "ok"
	})
	e.WaitState(e.Run(e.AcpProject("plain", harness.PlainManifest), "work"), "done")
	for _, r := range llm.Chats() {
		if r.Auth != "" {
			t.Fatalf("deck's own OPENAI_API_KEY never reaches a provider: %q", r.Auth)
		}
	}
}

func TestResultSubmitGetsOneRebuild(t *testing.T) {
	t.Parallel()
	local := harness.NewACP(t)
	e := harness.New(t, harness.WithACPPair(local, harness.NewACP(t)))
	e.SetACP(local, 1, "acp", "goose", harness.AcpLLM(t), true)
	local.StreamText(4, harness.AcpStream(harness.AcpInit, `{"reply": "session/new", "result": {"sessionId": "s-1"}}`, `{"reply": "session/prompt"}`,
		`{"mcp": {"tool": "result_submit", "arguments": {"result": {"written": "one"}}}}`,
		`{"mcp": {"tool": "result_submit", "arguments": {"result": {"written": "still one"}}}}`,
		`{"mcp": {"tool": "result_submit", "arguments": {"result": {"written": 3}}}}`, `{"end": "end_turn"}`))
	got := e.WaitState(e.Run(e.AcpProject("notes", harness.NotesManifest), "collect"), "done", "error")
	if got.State != "done" || !got.NotBySchema || string(got.Result) != `{"written":"still one"}` {
		t.Fatalf("one rebuild, then the result stays marked as off the schema and nothing more is taken: %+v", got)
	}
}

func TestProviderURLCarriesNoKey(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}), harness.WithConfig(

		func(c *app.Config) { c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")} }))

	for _, u := range []string{"https://me:sk-1@openrouter.example/api/v1", "https://api.example/v1?key=sk-1"} {
		code, out := e.AgentModel(map[string]any{"name": "cloud", "url": u, "model": "m", "agent": "goose"})
		if code == 200 || !strings.Contains(string(out), "give the key in key") {
			t.Fatalf("a connection URL with a key in it is refused and points to the key field: %s → %d %s", u, code, out)
		}
	}
	e.MustAgentModel(map[string]any{"name": "cloud", "url": "https://api.example/v1", "model": "m", "key": "k", "agent": "goose"})
	// A connection an older deck stored with the key in its URL, which a save now refuses.
	e.SQL(`INSERT INTO connection (workspace_id, name, url) VALUES (1, 'old', 'https://api.example/v1?key=sk-stored');
		INSERT INTO model (workspace_id, connection_id, name, model, agent) SELECT 1, id, 'old', 'm', 'goose' FROM connection WHERE name = 'old'`)
	var list map[string]any
	e.Must("deck.models_list", nil, &list)
	if strings.Contains(fmt.Sprint(list), "sk-stored") {
		t.Fatalf("a provider stored with a key in its url is neither shown nor used: %v", list)
	}
	srv := harness.Manifest(`{"tools": {"mcp": {"servers": {"far": {"url": "https://mcp.example/mcp?key=sk-1"}}}}}`)
	if code, out := e.Call("deck.project_create", map[string]any{"name": "far", "manifest": srv}); code == 200 || !strings.Contains(string(out), "secret") {
		t.Fatalf("an MCP server url with a key in it is refused: %d %s", code, out)
	}
}

// TestTheModelColumnFollowsAssignmentSet: a model assigned to a command is heard live and redraws the
// commands of the project's settings.
func TestTheModelColumnFollowsAssignmentSet(t *testing.T) {
	t.Parallel()
	api := harness.NewACP(t)
	e := harness.New(t, harness.WithACPPair(api, harness.NewACP(t)))
	e.SetACP(api, 1, "api", "goose", harness.AcpLLM(t), false)
	e.Project("plain", harness.PlainManifest)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	phone := e.Events(ctx)
	e.UseModels("plain.work", "api")
	harness.WaitEvent(t, phone, events.Event{Topic: "assignments"})
	read := e.Read("plain", "settings", map[string]any{"topic": "assignments", "changed": "plain", "tab": "Models"})
	picked := false
	for _, b := range read.All() {
		if b.Data["items"] != nil {
			picked = picked || slices.ContainsFunc(b.Items(), func(it harness.ListItem) bool {
				return it.Title == "Work" && it.Text == "api · unknown" && it.Meta == "chosen here"
			})
		}
	}
	if !picked {
		t.Fatalf("the commands of the project are read again with the provider picked: %v", read.Paths())
	}
}

// TestTheCommandsOfAProjectOfferOnlyProvidersThatFit: the commands of a project list only the providers an
// assignment of the command would take.
func TestTheCommandsOfAProjectOfferOnlyProvidersThatFit(t *testing.T) {
	t.Parallel()
	cloud, local := harness.NewACP(t), harness.NewACP(t)
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithACPPair(cloud, local))
	e.SetACP(cloud, 1, "cloud", "goose", harness.AcpLLM(t), false)
	e.SetACP(local, 1, "local", "goose", harness.AcpLLM(t), true)
	e.Project("notes", harness.NotesManifest)
	var rows []struct {
		Name    string   `json:"name"`
		Model   string   `json:"model"`
		Choices []string `json:"choices"`
	}
	e.Must("deck.commands_list", map[string]any{"project": "notes", "fields": []string{"name", "model", "choices"}}, &rows)
	for _, r := range rows {
		if r.Name == "notes.collect" {
			if r.Model != "local" || !slices.Equal(r.Choices, []string{"local"}) {
				t.Fatalf("only the provider on own hardware is offered: %+v", r)
			}
			return
		}
	}
	t.Fatalf("no notes.collect: %+v", rows)
}

// TestAPickedModelKeepsTheOneTheCommandRanOnAsItsFallback: a command with no assignment of its own runs on the model
// deck picks; a model picked in its row goes first and that one stays after it.
func TestAPickedModelKeepsTheOneTheCommandRanOnAsItsFallback(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("plain", harness.PlainManifest)
	var list []struct{ Name, Model string }
	e.Must("deck.commands_list", map[string]any{"project": "plain", "fields": []string{"name", "model"}}, &list)
	if len(list) != 1 || list[0].Model == "" || list[0].Model == "quiet" {
		t.Fatalf("the command runs on a model deck picks: %+v", list)
	}
	ran := list[0].Model
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "command": "work", "model": "quiet"}, nil)
	var m struct {
		Assignments []struct {
			Project, Command string
			Models           []string
		}
	}
	e.Must("deck.models_list", nil, &m)
	got := ""
	for _, a := range m.Assignments {
		if a.Project == "plain" && a.Command == "work" {
			got = fmt.Sprint(a.Models)
		}
	}
	if got != "[quiet "+ran+"]" {
		t.Fatalf("the picked model goes first and the one it ran on stays its fallback: %+v", m.Assignments)
	}
}

// TestTheOwnersListOfCommandsIsWholeAndTheModelsOfOneAreAskedFor: the owner's commands_list gives a row whole, the
// models of its work too, and by fields only those; command_describe gives them whole; a field no row has is refused.
func TestTheOwnersListOfCommandsIsWholeAndTheModelsOfOneAreAskedFor(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("plain", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))
	var whole []map[string]any
	e.Must("deck.commands_list", map[string]any{"project": "plain"}, &whole)
	if len(whole) != 1 || whole[0]["name"] != "plain.work" || whole[0]["executor"] != "agent" || whole[0]["choices"] == nil || whole[0]["model"] == nil {
		t.Fatalf("the owner's list names the command, what runs it and its models: %+v", whole)
	}
	var asked []struct {
		Name    string
		Choices []string
	}
	e.Must("deck.commands_list", map[string]any{"project": "plain", "fields": []string{"name", "choices"}}, &asked)
	if len(asked) != 1 || len(asked[0].Choices) == 0 {
		t.Fatalf("the models of a command come when asked for: %+v", asked)
	}
	var spec struct {
		Executor, Model string
		Choices         []string
	}
	e.Must("deck.command_describe", map[string]any{"command": "plain.work"}, &spec)
	if spec.Executor != "agent" || spec.Model == "" || !slices.Equal(spec.Choices, asked[0].Choices) {
		t.Fatalf("the description of a command gives its models whole: %+v", spec)
	}
	e.Refused("deck.commands_list", map[string]any{"project": "plain", "fields": []string{"name", "started", "lines"}}, 422,
		"has no field started, lines; its fields are")
	e.Must("deck.processes_list", map[string]any{"fields": []string{"nope"}}, nil)
	e.Start("plain", "work", nil)
	e.Refused("deck.processes_list", map[string]any{"fields": []string{"state", "nope"}}, 422, "has no field nope")
}

// TestAddAModelOffersOnlyValidChoices: adding a model goes by steps of a dialog, each offering only the valid choices
// of model_choices_list: no CLI for OpenRouter, only text in its own CLI for a login (MDL-045).
func TestAddAModelOffersOnlyValidChoices(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c))
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "http://127.0.0.1:1/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "claude-code-2", "api": "cli", "agent": "claude-code"}, nil)
	type choices struct {
		Kinds  []struct{ Kind string }
		Agents []struct{ Name string }
	}
	read := func(in map[string]any) (kinds, agents []string) {
		t.Helper()
		var got choices
		e.Must("deck.model_choices_list", in, &got)
		for _, k := range got.Kinds {
			kinds = append(kinds, k.Kind)
		}
		for _, a := range got.Agents {
			agents = append(agents, a.Name)
		}
		return kinds, agents
	}
	kinds, agents := read(map[string]any{"connection": "openrouter", "kind": "text"})
	if !slices.Contains(kinds, "image") || slices.Contains(agents, "claude-code") || slices.Contains(agents, "codex") {
		t.Fatalf("a model of OpenRouter takes any kind and no CLI runs it: %v %v", kinds, agents)
	}
	if _, agents := read(map[string]any{"connection": "openrouter", "kind": "image"}); len(agents) != 0 {
		t.Fatalf("no agent runs a picture model: %v", agents)
	}
	if kinds, agents := read(map[string]any{"connection": "claude-code-2", "kind": "text"}); !slices.Equal(kinds, []string{"text"}) || !slices.Equal(agents, []string{"claude-code"}) {
		t.Fatalf("a login of a CLI makes text in its own CLI alone: %v %v", kinds, agents)
	}
	e.Refused("deck.model_choices_list", map[string]any{"connection": "nowhere"}, 404, "no connection")

	// next are the screen and params the Continue of a step opens, by the title of its item.
	next := func(params string) map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		for _, d := range e.Screen("", "settings", map[string]any{"params": params, "dialog": "model"}) {
			var items []harness.ListItem
			if json.Unmarshal(d["items"], &items) != nil {
				continue
			}
			for _, it := range items {
				for _, a := range it.Actions {
					if a["verb"] == "continue" && a["screen"] == "settings" {
						out[it.Title], _ = a["params"].(map[string]any)
					}
				}
			}
		}
		return out
	}
	if p := next(`{}`)["openrouter"]; p["dialog"] != "model" || p["connection"] != "openrouter" {
		t.Fatalf("the first step picks the connection and opens the next: %v", p)
	}
	steps := next(`{"connection": "claude-code-2"}`)
	if p := steps["text"]; len(steps) != 1 || p["dialog"] != "model" || p["connection"] != "claude-code-2" || p["kind"] != "text" {
		t.Fatalf("the second step offers a login of a CLI only text: %v", steps)
	}
	var form struct {
		Fixed   map[string]any              `json:"fixed"`
		Choices map[string][]map[string]any `json:"choices"`
	}
	for _, d := range e.Screen("", "settings", map[string]any{"params": `{"connection": "claude-code-2", "kind": "text"}`, "dialog": "model"}) {
		if strings.Contains(string(d["value"]), `"name":"deck.model_set"`) {
			_ = json.Unmarshal(d["value"], &form)
		}
	}
	if form.Fixed["connection"] != "claude-code-2" || form.Fixed["kind"] != "text" || len(form.Choices["agent"]) != 1 || form.Choices["agent"][0]["value"] != "claude-code" {
		t.Fatalf("the last step is the form of the picks, its agent only the login's CLI: %+v", form)
	}
}

// TestChoicesOfferOnlyWhatModelSetTakes: every agent model_choices_list offers for an OpenAI-compatible connection,
// the shipped ACP agent and the owner's one, and for a login of a CLI, model_set takes. spec: MDL-045, DMDL-029
func TestChoicesOfferOnlyWhatModelSetTakes(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	goose, err := os.ReadFile(filepath.Join(f.Dir, "goose"))
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(f.Dir, "helper-agent")
	if err := harness.WriteProgram(program, goose); err != nil {
		t.Fatal(err)
	}
	c := harness.NewCLI(t)
	c.ChecksPass()
	c.Models("models.jsonl")
	e := harness.New(t, harness.WithCLI(c), harness.WithACP(f, nil))
	e.Must("deck.agent_set", map[string]any{"name": "helper", "command": []string{program, "acp"}}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "http://127.0.0.1:1/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "claude-code-2", "api": "cli", "agent": "claude-code"}, nil)
	for connection, want := range map[string][]string{"openrouter": {"goose", "helper"}, "claude-code-2": {"claude-code"}} {
		var got struct{ Agents []struct{ Name string } }
		e.Must("deck.model_choices_list", map[string]any{"connection": connection, "kind": "text"}, &got)
		var agents []string
		for _, a := range got.Agents {
			agents = append(agents, a.Name)
		}
		if !slices.Equal(agents, want) {
			t.Fatalf("the agents of %s are those model_set takes: %v, want %v", connection, agents, want)
		}
		for _, a := range agents {
			model := "m-" + a
			if connection == "claude-code-2" {
				model = "opus"
			}
			in := map[string]any{"connection": connection, "model": model, "name": connection + "-" + a, "agent": a}
			if code, out := e.Call("deck.model_set", in); code != 200 {
				t.Fatalf("model_set takes the choice %s of %s: %d %s", a, connection, code, out)
			}
		}
	}
}
