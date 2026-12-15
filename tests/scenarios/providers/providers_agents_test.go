package providers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/health"
	"deck2/tests/harness"
)

// TestAgentsAreFoundWithTheirVersion: deck finds the ACP agents installed with their version, one health row each.
func TestAgentsAreFoundWithTheirVersion(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	if err := os.WriteFile(filepath.Join(f.Dir, "version"), []byte(" 1.53.0"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))

	e.App.Providers.Checks(t.Context(), time.Now())
	if h := e.WaitHealth("agent:goose", "ok"); h.Version != "goose 1.53.0" {
		t.Fatalf("an agent is found with its version: %+v", h)
	}
	found := func(e *harness.Env) string {
		var m harness.ModelsOut
		e.Must("deck.models_list", nil, &m)
		for _, a := range m.Agents {
			if a.Name == "goose" {
				return a.Version + "|" + a.Status
			}
		}
		return ""
	}
	if got := found(e); got != "goose 1.53.0|ok" {
		t.Fatalf("the models list shows the agent with its version: %s", got)
	}
	gone := harness.New(t, harness.WithConfig(func(c *app.Config) { c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "no-goose")} }))
	gone.App.Providers.Checks(t.Context(), time.Now())
	if _, err := health.Get(t.Context(), gone.App.Store.Q, health.Of{}, "agent:goose"); err == nil {
		t.Fatal("an agent that is not installed has no health row")
	}
	if got := found(gone); got != "|missing" {
		t.Fatalf("the models list shows an agent that is not installed: %s", got)
	}
	if accounts := harness.BlockData[[]harness.ListItem](t, gone.SettingsBlock("Models, where they come from", nil)["items"]); strings.Contains(fmt.Sprint(accounts), "not installed") {
		t.Fatalf("the accounts hide an agent that is not installed: %+v", accounts)
	}
}

// TestTheModelsAndConnectionsTabsShowWhatRunsTheModels: spec: MDL-045, DMDL-029. models_list says who does what; the
// models show an error in a line and in full on demand, the accounts by maker, their agents in their details.
func TestTheModelsAndConnectionsTabsShowWhatRunsTheModels(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	if err := os.WriteFile(filepath.Join(f.Dir, "versionfails"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	llm := harness.AcpLLM(t)
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))

	e.App.Providers.Checks(t.Context(), time.Now())
	e.WaitHealth("agent:goose", "error")
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": llm.URL + "/v1", "key": "sk-router"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "x/pic", "kind": "image", "call_usd": 0.04}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "m", "name": "acp", "agent": "goose"}, nil)
	e.WaitHealth("provider:acp", "error")
	e.Must("deck.assignment_set", map[string]any{"role": "image", "models": []string{"router/x/pic"}}, nil)
	var kept struct {
		Kind    string
		CallUSD float64 `json:"call_usd"`
	}
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "x/pic"}, &kept)
	if kept.Kind != "image" || kept.CallUSD != 0.04 {
		t.Fatalf("a model changed without its kind and price keeps them: %+v", kept)
	}

	type workRow struct {
		Kind, Role, Project, Label, Price, Logo string
		Own                                     bool
		Choices                                 []string
		ChoiceGroups                            []string `json:"choice_groups"`
	}
	var work struct{ Work []workRow }
	e.Must("deck.models_list", nil, &work)
	i := slices.IndexFunc(work.Work, func(w workRow) bool { return w.Kind == "default" && w.Role == "image" })
	if i < 0 || work.Work[i].Label != "router/x/pic" || work.Work[i].Price != "$0.04 a call" || work.Work[i].Logo != "x/pic router" || !work.Work[i].Own {
		t.Fatalf("the assignments say which models do which work and which one does it now: %+v", work.Work)
	}
	if w := work.Work[i]; fmt.Sprint(w.Choices) != "[router/x/pic]" || fmt.Sprint(w.ChoiceGroups) != "[router · paid]" {
		t.Fatalf("the models a work picks from stand under their provider: %+v", w)
	}
	var acp *harness.ListItem
	models := e.AllModels(nil)
	for i, r := range models {
		if r.Title == "acp" {
			acp = &models[i]
		}
	}
	if acp == nil || models[0].Title != "fake" || acp.Group != "router" || acp.Logo != "m router goose" {
		t.Fatalf("the models are the built-in providers and the models of connections, by provider: %+v", models)
	}
	whole := acp.Details
	if !strings.Contains(whole, "--version") || !harness.HasVerb(acp.Actions, "check") {
		t.Fatalf("the error of a model is in full on demand, and its check runs again: %+v", acp)
	}
	accounts := map[string]harness.ListItem{}
	var order, groups []string
	for _, it := range harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Models, where they come from", nil)["items"]) {
		accounts[it.Title], order, groups = it, append(order, it.Title), append(groups, it.Group)
	}
	if d := accounts["router"].Details; !strings.Contains(d, "Runs in goose") || !strings.Contains(d, "goose --version") {
		t.Fatalf("the account whose model runs in an agent says so in its details, and why the agent gives no version: %+v", accounts)
	}
	if !slices.Equal(groups, []string{"router", "Services", "Services"}) {
		t.Fatalf("an address of no maker deck knows stands under its name, deck's search and whisper under Services: %v", groups)
	}
	if !slices.Equal(order, []string{"router", "Search the web", "Speech to text"}) ||
		fmt.Sprint(harness.Verb(t, accounts["Speech to text"].Actions, "edit")["params"].(map[string]any)["local"]) != "true" {
		t.Fatalf("the accounts list the connections, the search and whisper of deck too, no card of the agent, and edit each as it is: %+v", order)
	}
	if !strings.HasSuffix(accounts["router"].Text, "Key set") || !strings.HasSuffix(accounts["Speech to text"].Text, "No key") ||
		!strings.HasPrefix(accounts["router"].Text, "deck reaches it itself") {
		t.Fatalf("a connection shows where its models run and whether deck keeps a key of it, never the key: %+v", accounts)
	}
}

// TestAnAgentWhoseVersionFailsSaysSo: an agent whose --version fails is red with that error and no version.
func TestAnAgentWhoseVersionFailsSaysSo(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	if err := os.WriteFile(filepath.Join(f.Dir, "versionfails"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))

	e.App.Providers.Checks(t.Context(), time.Now())
	if h := e.WaitHealth("agent:goose", "error"); h.Version != "" || !strings.Contains(h.Error, "--version") {
		t.Fatalf("a failing --version is the error it is: %+v", h)
	}
}

// TestAModelInNoAgentRunsNoCommand: a text model without an agent is not assigned to a command, and a command
// assigned to it anyway refuses with the agents to set it in.
func TestAModelInNoAgentRunsNoCommand(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "x/free", "name": "free", "kind": "text"}, nil)
	e.Project("plain", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))
	if code, out := e.Call("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "command": "work", "models": []string{"free"}}); code != 422 || !strings.Contains(string(out), "goose") {
		t.Fatalf("a model in no agent is not assigned: %d %s", code, out)
	}
	// An assignment an older deck took of a model in no agent, which assignment_set now refuses.
	e.SQL(`INSERT INTO assignment (workspace_id, project_id, command, role, models) SELECT 1, id, 'work', 'agent', '["free"]' FROM project WHERE name = 'plain'`)
	if code, out := e.Call("plain.work", map[string]any{}); code == 200 || !strings.Contains(string(out), "goose") {
		t.Fatalf("a command on it refuses with the reason: %d %s", code, out)
	}
}

// TestAModelThatGetsAnAgentLosesTheHealthOfItsCalls: the health of a model in an agent is its self-check's; a red row
// of its calls from before does not keep it out of its assignment.
func TestAModelThatGetsAnAgentLosesTheHealthOfItsCalls(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	llm := harness.AcpLLM(t)
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))

	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": llm.URL + "/v1", "key": "sk-router"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "m", "name": "qwen", "kind": "text"}, nil)
	// The red row failed calls of the model left before it ran in an agent.
	e.SQL(`INSERT INTO health (subject, workspace_id, status, error) VALUES ('model:qwen', 1, 'error', 'did not answer')`)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "m", "name": "qwen", "agent": "goose"}, nil)
	if e.HealthRowOf("model:qwen") != nil {
		t.Fatal("the red row of the calls of the model goes once it runs in an agent")
	}
}

// TestAModelOfAnAgentNotInstalledSaysSo: a model of goose on a machine without goose, as deck's image was before it
// had goose, is not installed in the models list and in its check, and no red self-check of "an unknown version".
func TestAModelOfAnAgentNotInstalledSaysSo(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	llm := harness.AcpLLM(t)
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))
	e.MustAgentModel(map[string]any{"name": "acp", "url": llm.URL + "/v1", "model": "m", "agent": "goose"})
	e.Until("the first check ends", func() bool {
		h, err := health.Get(t.Context(), e.App.Store.Q, health.Of{}, "provider:acp")
		return f.Calls() >= 1 && err == nil && h.Status != "checking"
	})
	if err := os.Remove(filepath.Join(f.Dir, "goose")); err != nil {
		t.Fatal(err)
	}
	e.App.Providers.Checks(t.Context(), time.Now())
	e.Until("the model of goose is not installed", func() bool {
		var m struct {
			Models []struct{ Name, Status string }
		}
		e.Must("deck.models_list", nil, &m)
		for _, x := range m.Models {
			if x.Name == "acp" {
				return x.Status == "missing"
			}
		}
		return false
	})
	for _, h := range e.Health() {
		if strings.Contains(h.Error, "an unknown version") || h.Subject == "provider:acp" && h.Status == "error" {
			t.Fatalf("a model of an agent not installed has a red self-check: %+v", h)
		}
	}
	if code, out := e.Call("deck.provider_check", map[string]any{"provider": "acp"}); code == 200 || !strings.Contains(string(out), "is not installed here") {
		t.Fatalf("the owner's check of a model not installed says so: %d %s", code, out)
	}
}

// TestTheOwnerAddsAnAgentInTheSettings: the form of Settings adds the owner's ACP agent by its command and the template
// of its environment, models_list offers it, its remove button deletes it; a shipped agent has no remove button.
func TestTheOwnerAddsAnAgentInTheSettings(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	// The wizard of an account opens the form of an ACP agent.
	open := e.Button("", "settings", map[string]any{"tab": "Models", "dialog": "account"}, "", map[string]any{"dialog": "agent", "create": "agent"})
	at, _ := json.Marshal(map[string]any{"create": open["params"].(map[string]any)["create"]})
	var form harness.FormV
	for _, d := range e.Screen("", "settings", map[string]any{"tab": "Models", "dialog": "agent", "params": string(at)}) {
		if strings.Contains(string(d["value"]), `"name":"deck.agent_set"`) {
			form = harness.BlockData[harness.FormV](t, d["value"])
		}
	}
	if len(form.Commands) != 1 {
		t.Fatal("the wizard opens the form of an ACP agent")
	}
	send := func(env ...string) map[string]any {
		return harness.Merge(form.Values, map[string]any{"name": "my-agent", "command": []string{"my-agent", "acp"}, "env": env})
	}
	e.Refused(form.Commands[0].Name, send("HOME=/tmp/x"), 422, "HOME is set by deck")
	e.Must(form.Commands[0].Name, send("MY_URL={model_url}", "MY_KEY={key}"), nil)

	offered := func() bool {
		var m harness.ModelsOut
		e.Must("deck.models_list", nil, &m)
		for _, a := range m.Agents {
			if a.Name == "my-agent" {
				return true
			}
		}
		return false
	}
	if !offered() {
		t.Fatal("models_list offers the agent the form added")
	}
	rows := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Models, where they come from", nil)["items"])
	var remove map[string]any
	for _, r := range rows {
		switch r.Title {
		case "goose":
			if remove := harness.Verb(t, r.Actions, "remove"); remove["command"] != "deck.account_delete" {
				t.Fatalf("a shipped agent is removed as every account is: %+v", r.Actions)
			}
		case "my-agent":
			remove = harness.Verb(t, r.Actions, "remove")
		}
	}
	if remove == nil || remove["command"] != "deck.account_delete" {
		t.Fatalf("the owner's agent has a remove button of account_delete: %+v", rows)
	}
	if code, out := e.Press(remove); code != 200 {
		t.Fatalf("the remove press deletes the agent: %d %s", code, out)
	}
	if offered() {
		t.Fatal("a removed agent is offered no more")
	}
}

// TestEveryAccountWhoseModelsRunInAnAgentSaysSo: two accounts whose models run in one agent each say it in their
// details, and the agent has no card of its own. spec: MDL-045, DMDL-029
func TestEveryAccountWhoseModelsRunInAnAgentSaysSo(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	llm := harness.AcpLLM(t)
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))
	for _, c := range []string{"router", "second"} {
		e.Must("deck.connection_set", map[string]any{"name": c, "api": "openai", "url": llm.URL + "/v1", "key": "sk-" + c}, nil)
		e.Must("deck.model_set", map[string]any{"connection": c, "model": "m", "name": c + "-acp", "agent": "goose"}, nil)
	}
	accounts := map[string]harness.ListItem{}
	for _, it := range harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Models, where they come from", nil)["items"]) {
		accounts[it.Title] = it
	}
	if !strings.Contains(accounts["router"].Details, "Runs in goose") || !strings.Contains(accounts["second"].Details, "Runs in goose") {
		t.Fatalf("each account whose models run in goose says so: %+v", accounts)
	}
	if _, ok := accounts["goose"]; ok {
		t.Fatalf("the agent has no card of its own: %+v", accounts)
	}
}

// TestAModelInAnAgentLeftUnnamedTakesANameItRunsBy: spec: MDL-045, QUA-019. deck's own default name of a model in an
// agent is one it takes: lower case, digits and '-', at most 40, of an API id with upper case, '/', '.' and ':'.
func TestAModelInAnAgentLeftUnnamedTakesANameItRunsBy(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	llm := harness.AcpLLM(t)
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))

	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": llm.URL + "/v1", "key": "sk-router"}, nil)
	var got struct{ Name, Agent string }
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "Meta-Llama/Llama-3.3-70B-Instruct:free", "agent": "goose"}, &got)
	if got.Name != "router-meta-llama-llama-3-3-70b-instruct" || got.Agent != "goose" {
		t.Fatalf("a model in an agent left unnamed takes a provider's name: %+v", got)
	}
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "qwen/qwen3-coder:free"}, &got)
	if got.Name != "router/qwen/qwen3-coder:free" {
		t.Fatalf("a model called alone keeps connection/model: %+v", got)
	}
}
