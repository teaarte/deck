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
	"time"

	"deck2/internal/fault"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// Rights of a module on the logins of Claude Code: both, or the first only.
const (
	bothLogins = `{"right": "login", "what": ["claude-code", "claude-code-2"], "why": "its agents work on either login"}`
	firstLogin = `{"right": "login", "what": ["claude-code"], "why": "its agents work on the first login"}`
)

// secondLogin adds the login claude-code-2 of the fake CLI and signs it in from deck with code.
func secondLogin(e *harness.Env, code string) {
	e.T.Helper()
	e.Must("deck.connection_set", map[string]any{"name": "claude-code-2", "api": "cli", "agent": "claude-code"}, nil)
	e.Must("deck.agent_login", map[string]any{"provider": "claude-code-2"}, nil)
	e.Must("deck.agent_login_finish", map[string]any{"provider": "claude-code-2", "code": code}, nil)
	e.Until("the sign-in of the second login to end", func() bool { return len(signIns(e)) == 0 })
	e.WaitHealth("provider:claude-code-2", "ok")
}

// lastLogin is the sign-in the last call of the fake CLI ran on, empty for none of deck's.
func lastLogin(c *harness.FakeCLI) string {
	return strings.TrimSpace(c.Files(c.Calls())("login"))
}

// TestASecondLoginOfACLIIsAConnectionOfItsOwn: another login of Claude Code is a connection with its own sign-in, homes
// and model; its turns run on its sign-in, the first's on the first's; the module's right on the CLI holds for both.
func TestASecondLoginOfACLIIsAConnectionOfItsOwn(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	h := deckhome.Layout(e.App.Cfg.Home)
	e.Refused("deck.connection_set", map[string]any{"name": "claude-code", "api": "cli", "agent": "claude-code"}, 422, "built-in provider")
	e.Refused("deck.connection_set", map[string]any{"name": "cc2", "api": "cli", "agent": "claude-code", "url": "https://example.com"}, 422, "takes no url")
	e.Refused("deck.connection_set", map[string]any{"name": "cc2", "api": "cli"}, 422, "names its agent")
	secondLogin(e, "good-code-2")

	if b, err := os.ReadFile(filepath.Join(h.Login("claude.claude-code-2"), ".credentials.json")); err != nil || strings.TrimSpace(string(b)) != "good-code-2" {
		t.Fatalf("the second login keeps its sign-in in a folder of its own: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(h.Login("claude"), ".credentials.json")); err == nil {
		t.Fatal("signing in the second login leaves the first login's file alone")
	}
	var list struct {
		Connections []struct{ Name, API string }
		Models      []struct{ Name, Connection, Agent string }
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	conn, model := false, false
	for _, k := range list.Connections {
		conn = conn || k.Name == "claude-code-2" && k.API == "cli"
	}
	for _, m := range list.Models {
		model = model || m.Name == "claude-code-2" && m.Connection == "claude-code-2" && m.Agent == "claude-code"
	}
	if !conn || !model {
		t.Fatalf("the login is a connection of api cli and a model of its name in the CLI: %+v", list)
	}

	e.Must("deck.project_create", map[string]any{"name": "plain", "manifest": harness.Declared(harness.Declare(harness.PlainManifest, bothLogins))}, nil)
	e.UseModels("plain.work", "claude-code")
	first := e.Start("plain", "work", nil)
	e.WaitState(first, "waiting:right")
	e.Answer(e.WaitAsk().ID, "allow_always")
	if p := e.WaitState(first, "done", "error"); p.State != "done" || lastLogin(c) == "good-code-2" {
		t.Fatalf("a turn of the first login runs on the first login's sign-in: %+v %q", p, lastLogin(c))
	}
	e.UseModels("plain.work", "claude-code-2")
	second := e.Start("plain", "work", nil)
	if p := e.WaitState(second, "waiting:right", "done", "error"); p.State != "done" || lastLogin(c) != "good-code-2" {
		t.Fatalf("the CLI's login given always holds for its added login, whose turn runs on its own sign-in: %+v %q", p, lastLogin(c))
	}
	if env := c.Call(c.Calls()).Env["CLAUDE_CONFIG_DIR"]; !strings.Contains(env, "claude.claude-code-2") {
		t.Fatalf("the second login runs in a home of its own: %q", env)
	}

	e.Project("one", harness.Declare(harness.PlainManifest, firstLogin))
	e.UseModels("one.work", "claude-code-2")
	if p := e.WaitState(e.Start("one", "work", nil), "waiting:right", "done", "error"); p.State != "done" || p.Provider != "claude-code-2" {
		t.Fatalf("a module that declares the CLI's login works on its added login: %+v", p)
	}
}

// TestALimitOfTheFirstLoginHandsTheWorkToTheSecond: the first login at the limit of its subscription pauses itself
// only; the work goes to the second login, whose own quota and pause are its own row, for each module of the CLI's right.
func TestALimitOfTheFirstLoginHandsTheWorkToTheSecond(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	raw, _ := os.ReadFile(harness.Testdata("claude/ratelimit_rejected.jsonl"))
	reset := time.Now().Add(5 * time.Hour).Unix()
	c.StreamText(0, strings.ReplaceAll(string(raw), "1790379000", fmt.Sprint(reset)))
	if err := os.WriteFile(filepath.Join(c.Dir, "stream.login.good-code-2"), []byte(withQuota(t, "allowed", 0.3, 0.2)), 0o644); err != nil {
		t.Fatal(err)
	}
	e := harness.New(t, harness.WithCLI(c))
	secondLogin(e, "good-code-2")
	e.Project("plain", harness.Declare(harness.PlainManifest, bothLogins))
	e.Project("one", harness.Declare(harness.PlainManifest, firstLogin))
	e.UseModels("plain.work", "claude-code", "claude-code-2")
	e.UseModels("one.work", "claude-code", "claude-code-2")

	id := e.Start("plain", "work", nil)
	if got := e.WaitState(id, "error", "done", "waiting:limit"); got.State != "error" || e.Fault(id).ErrorType != "model.limit" {
		t.Fatalf("the first login at its limit fails as the model's: %+v %+v", got, e.Fault(id))
	}
	next := e.Following(id)
	if got := e.WaitState(next, "done", "error"); got.State != "done" || got.Provider != "claude-code-2" || lastLogin(c) != "good-code-2" {
		t.Fatalf("the work goes on on the second login: %+v %q", got, lastLogin(c))
	}
	if h := e.HealthRowOf("limit:claude-code"); h == nil || h["status"] != "paused" {
		t.Fatalf("the limit pauses the first login: %v", h)
	}
	if h := e.HealthRowOf("limit:claude-code-2"); h == nil || h["status"] != "ok" || !strings.Contains(fmt.Sprint(h["text"]), "30 percent") {
		t.Fatalf("the second login has its own row of its quota, not paused: %v", h)
	}
	calls := c.Calls()
	again := e.Start("plain", "work", nil)
	if got := e.WaitState(again, "done", "error"); got.State != "done" || got.Provider != "claude-code-2" || c.Calls() != calls+1 {
		t.Fatalf("a new turn goes straight to the second login while the first is paused: %+v", got)
	}
	held := e.Start("one", "work", nil)
	if p := e.WaitState(held, "waiting:limit", "waiting:provider", "done", "error"); p.Provider != "claude-code-2" || p.State != "done" {
		t.Fatalf("a module with the right on the CLI goes on its added login too: %+v", p)
	}
}

// TestRemovingASecondLoginLeavesTheFirst: removing the second login takes its model, its assignments and its sign-in
// folder; the first login, its file and its turns stay as they were.
func TestRemovingASecondLoginLeavesTheFirst(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	h := deckhome.Layout(e.App.Cfg.Home)
	if err := os.MkdirAll(h.Login("claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(h.Login("claude"), ".credentials.json")
	if err := os.WriteFile(first, []byte("the owner's login\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	secondLogin(e, "good-code-2")
	e.Project("plain", harness.Declare(harness.PlainManifest, bothLogins))
	e.UseModels("plain.work", "claude-code-2", "claude-code")
	e.Refused("deck.model_delete", map[string]any{"name": "claude-code-2"}, 422, "connection_delete")
	e.Refused("deck.model_set", map[string]any{"connection": "claude-code", "model": "opus", "name": "claude-code-2"}, 422, "stays on its own connection")
	e.Refused("deck.connection_delete", map[string]any{"name": "claude-code"}, 422, "deck keeps itself")
	e.Must("deck.account_delete", map[string]any{"name": "claude-code-2"}, nil)

	if _, err := os.Stat(filepath.Join(e.App.Cfg.Home, "agents", "claude.claude-code-2")); !os.IsNotExist(err) {
		t.Fatalf("removing the login removes its sign-in and homes: %v", err)
	}
	if b, err := os.ReadFile(first); err != nil || string(b) != "the owner's login\n" {
		t.Fatalf("the first login's file stays: %q %v", b, err)
	}
	var list struct {
		Connections []struct{ Name string }
		Models      []struct{ Name string }
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	for _, k := range list.Connections {
		if k.Name == "claude-code-2" {
			t.Fatalf("the connection is gone: %+v", list.Connections)
		}
	}
	for _, m := range list.Models {
		if m.Name == "claude-code-2" {
			t.Fatalf("the login's model is gone: %+v", list.Models)
		}
	}
	id := e.Start("plain", "work", nil)
	if p := e.WaitState(id, "done", "error"); p.State != "done" || p.Provider != "claude-code" {
		t.Fatalf("the work goes to the first login, as before: %+v", p)
	}
	// A login added again is a login of the CLI the module holds the right of.
	secondLogin(e, "good-code-3")
	e.UseModels("plain.work", "claude-code-2")
	again := e.Start("plain", "work", nil)
	if p := e.WaitState(again, "waiting:right", "done", "error"); p.State != "done" || lastLogin(c) != "good-code-3" {
		t.Fatalf("a login added again runs on its own sign-in by the module's right on the CLI: %+v %q", p, lastLogin(c))
	}
}

// workOf is the work card of a command in models_list.
func workOf(e *harness.Env, project, command string) (w struct {
	Project, Command, Model, Why string
	Choices                      []string
	LeftOut                      string `json:"left_out"`
}) {
	e.T.Helper()
	var list struct{ Work []json.RawMessage }
	e.Must("deck.models_list", map[string]any{}, &list)
	for _, raw := range list.Work {
		if err := json.Unmarshal(raw, &w); err == nil && w.Project == project && w.Command == command {
			return w
		}
	}
	e.T.Fatalf("no work card of %s.%s", project, command)
	return w
}

// TestAnAddedLoginTakesTheMastersWork: spec: MDL-047, MDL-044. A login added beside Claude Code's own and assigned
// first takes the master's work, named or not, by the master's right on the CLI; the work card shows it.
func TestAnAddedLoginTakesTheMastersWork(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	c.Stream(0, "ok.jsonl")
	reply := &harness.Fake{Script: func(ctx context.Context, call *harness.Call) provider.Result {
		in := map[string]any{"task": "WORK"}
		if strings.Contains(call.Req.Prompt, "named") {
			in["model"] = "claude-code-2"
		}
		if out, bad := call.Tool(ctx, "master__work", in); bad {
			return provider.Result{Text: "refused: " + out}
		}
		return provider.Result{Text: "handed over"}
	}}
	e := harness.New(t, harness.WithCLI(c), harness.WithProvider(reply))
	secondLogin(e, "good-code-2")
	e.GiveAtUse("master")
	e.UseModels("master.reply", "fake")
	e.UseModels("master.work", "claude-code-2", "claude-code")
	if w := workOf(e, "master", "work"); w.Model != "claude-code-2" || w.Why != "" || !slices.Contains(w.Choices, "claude-code-2") {
		t.Fatalf("the work card shows the added login that does the work: %+v", w)
	}
	for i, say := range []string{"do it named", "do it"} {
		e.MasterSaid(e.Say(0, say), 1)
		var id int64
		e.Until("the work", func() bool {
			runs := e.RunsOf("master", "work")
			for _, r := range runs {
				id = max(id, r.ID)
			}
			return len(runs) == i+1
		})
		if p := e.WaitState(id, "done", "error", "waiting:right"); p.State != "done" || p.Provider != "claude-code-2" || lastLogin(c) != "good-code-2" {
			t.Fatalf("%s: the master's work runs on the added login: %+v %q", say, p, lastLogin(c))
		}
	}
}

// TestAModelThatDoesNotFitIsRefusedWithItsWhy: spec: MDL-047, MDL-044. An assignment to a login the module may not
// work on is refused with why, the picker leaves it out and says why; the owner's no on the login does the same.
func TestAModelThatDoesNotFitIsRefusedWithItsWhy(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	e := harness.New(t, harness.WithCLI(c), harness.WithProvider(&harness.Fake{}))
	e.Project("bare", harness.PlainManifest)
	undeclared := "claude-code is a subscription login, which module bare does not declare"
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "bare", "command": "work", "models": []string{"claude-code"}}, 422, undeclared)
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "bare", "command": "work", "model": "claude-code"}, 422, undeclared)
	if w := workOf(e, "bare", "work"); slices.Contains(w.Choices, "claude-code") || !slices.Contains(w.Choices, "fake") || !strings.Contains(w.LeftOut, undeclared) {
		t.Fatalf("the picker offers what fits and says why the login is left out: %+v", w)
	}

	e.Project("held", harness.OnLogin(harness.PlainManifest))
	e.UseModels("held.work", "claude-code")
	e.Must("deck.right_set", map[string]any{"project": "held", "right": "login", "subject": "claude-code", "answer": "no"}, nil)
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "held", "command": "work", "models": []string{"claude-code"}}, 422,
		"the owner said no to for module held")
	if w := workOf(e, "held", "work"); w.Model == "claude-code" || !strings.Contains(w.Why, "the owner said no to") {
		t.Fatalf("the card names why the work does not go to the first model: %+v", w)
	}
}

// TestAnUndeclaredLoginIsHeldAtNoDoor: spec: MDL-047, GATE-001. A module that declares no login right never works on a
// subscription login: a start, a trigger's start, a hand-on, model_replace and a chat topic are refused or pass it by.
func TestAnUndeclaredLoginIsHeldAtNoDoor(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	c.Stream(0, "ok.jsonl")
	down := &harness.Fake{Script: func(ctx context.Context, call *harness.Call) provider.Result {
		if call.Command() == "work" {
			return provider.Fail(fault.ModelUnavailable, "API Error: Can't reach the API server (ENOTFOUND)")
		}
		return provider.Result{Text: "ok"}
	}}
	e := harness.New(t, harness.WithCLI(c), harness.WithProvider(down))
	e.Project("lone", strings.Replace(harness.PlainManifest, `"triggers": []`, `"triggers": [{"command": "work", "cron": "30 * * * *"}]`, 1))
	undeclared := "which module lone does not declare"
	// An assignment of the project to the login is refused; one of the workspace saves, and no door lets the work on it.
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "lone", "models": []string{"claude-code"}}, 422, undeclared)
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "models": []string{"claude-code"}}, nil)
	e.Refused("lone.work", map[string]any{}, 403, undeclared)
	ts := e.Triggers()
	if len(ts) != 1 {
		t.Fatalf("the trigger of the module: %+v", ts)
	}
	e.Refused("deck.trigger_run", map[string]any{"trigger": ts[0].ID}, 403, undeclared)

	e.Must("deck.assignment_set", map[string]any{"role": "agent", "models": []string{"fake", "claude-code"}}, nil)
	id := e.Start("lone", "work", nil)
	if p := e.WaitState(id, "error", "done", "waiting:provider"); p.State == "done" || p.Provider != "fake" {
		t.Fatalf("the work starts on the model that fits: %+v", p)
	}
	e.Tick()
	if runs := e.RunsOf("lone", "work"); len(runs) != 1 || c.Calls() != 0 {
		t.Fatalf("a failed turn hands on to no login the module did not declare: %+v %d", runs, c.Calls())
	}

	e.UseModels("lone.work", "fake")
	e.Refused("deck.model_replace", map[string]any{"model": "fake", "role": "agent", "to": "claude-code"}, 422, undeclared)

	var m struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "master"}, &m)
	var man map[string]any
	if err := json.Unmarshal([]byte(m.Manifest), &man); err != nil {
		t.Fatal(err)
	}
	rights, _ := man["rights"].([]any)
	man["rights"] = slices.DeleteFunc(rights, func(r any) bool { return r.(map[string]any)["right"] == "login" })
	e.Must("deck.manifest_save", map[string]any{"project": "master", "manifest": string(harness.MustJSON(man)), "reason": "the owner's edit"}, nil)
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": false}, nil)
	e.Refused("deck.chat_send", map[string]any{"text": "hi", "model": "claude-code"}, 422, "do not run on")
	if c.Calls() != 0 {
		t.Fatalf("the CLI never ran: %d", c.Calls())
	}
}

// accountRows are the accounts of models_list by name, and the names Add an account offers back.
func accountRows(e *harness.Env) (map[string]provider.Account, []string) {
	e.T.Helper()
	var list struct {
		Accounts []provider.Account
		Adds     []provider.AccountAdd
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	out := map[string]provider.Account{}
	for _, a := range list.Accounts {
		out[a.Name] = a
	}
	var back []string
	for _, a := range list.Adds {
		if a.Back {
			back = append(back, a.Name)
		}
	}
	return out, back
}

// TestEveryAccountTurnsOffAndIsRemovedAlike: spec: MDL-045, MDL-047. Every kind of account turns off, its work going on,
// and is removed alike; the built-in and a node's login stay away until on again, a key in a work is refused.
func TestEveryAccountTurnsOffAndIsRemovedAlike(t *testing.T) {
	t.Parallel()
	e, own, onNode, n := claudeOnNode(t, time.Minute)
	own.ChecksPass()
	onNode.ChecksPass()
	secondLogin(e, "good-code-2")
	h := deckhome.Layout(e.App.Cfg.Home)
	signIn := filepath.Join(h.Login("claude"), ".credentials.json")
	if err := os.MkdirAll(h.Login("claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signIn, []byte("the owner's login\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": "https://api.groq.com/openai/v1", "key": "gsk-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "fast", "kind": "text"}, nil)
	e.Must("deck.agent_set", map[string]any{"name": "mine", "command": []string{"mine-agent", "acp"}}, nil)
	p := e.Project("plain", harness.Declare(harness.PlainManifest, bothLogins))
	accounts := []string{"claude-code@Mac", "claude-code-2", "claude-code", "groq", "mine"}

	// A key is reached from deck's machine, so off it stops its model on a node too.
	e.Must("deck.model_set", map[string]any{"connection": "groq", "model": "slow", "name": "slow", "kind": "text"}, nil)
	// An agent model whose agent only the node runs, which model_set refuses on deck's machine.
	e.SQL(`UPDATE model SET agent = 'goose' WHERE name = 'slow'`)
	n.Stop()
	n.Allow("claude-code", "goose")
	n.Start()
	e.Until("claude-code@Mac among the agents again", func() bool { return hasModel(e, "claude-code@Mac") })
	e.UseModels("plain.work", "slow@Mac", "claude-code")
	e.Must("deck.account_switch", map[string]any{"name": "groq", "off": true}, nil)
	if got := e.WaitState(e.Run(p, "work"), "done", "error"); got.State != "done" || got.Provider != "claude-code" {
		t.Fatalf("with the key off its model on a node takes no work: %+v", got)
	}
	e.Must("deck.account_switch", map[string]any{"name": "groq", "off": false}, nil)
	e.Must("deck.model_delete", map[string]any{"name": "slow"}, nil)
	e.UseModels("plain.work", "claude-code@Mac", "claude-code-2", "claude-code")

	for i, next := range []string{"claude-code-2", "claude-code"} {
		e.Must("deck.account_switch", map[string]any{"name": accounts[i], "off": true}, nil)
		if got := e.WaitState(e.Run(p, "work"), "done", "error"); got.State != "done" || got.Provider != next {
			t.Fatalf("with %s off the work goes on on %s: %+v", accounts[i], next, got)
		}
	}
	for _, name := range accounts[2:] {
		e.Must("deck.account_switch", map[string]any{"name": name, "off": true}, nil)
	}
	rows, _ := accountRows(e)
	for _, name := range accounts {
		if rows[name].Status != "off" {
			t.Fatalf("an account turned off reads off: %s %+v", name, rows[name])
		}
	}
	e.Refused("deck.account_switch", map[string]any{"name": "nope", "off": true}, 404, "no account")
	for _, name := range accounts {
		e.Must("deck.account_switch", map[string]any{"name": name, "off": false}, nil)
	}
	e.Until("every account on again", func() bool {
		rows, _ := accountRows(e)
		for _, name := range accounts {
			if a, ok := rows[name]; !ok || a.Status == "off" {
				return false
			}
		}
		return true
	})

	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"groq/fast"}}, nil)
	e.Refused("deck.account_delete", map[string]any{"name": "groq"}, 422, "does the work text")
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{}}, nil)
	for _, name := range accounts {
		e.Must("deck.account_delete", map[string]any{"name": name}, nil)
	}
	rows, back := accountRows(e)
	for _, name := range accounts {
		if _, ok := rows[name]; ok {
			t.Fatalf("a removed account has no row: %s %+v", name, rows[name])
		}
	}
	slices.Sort(back)
	if !slices.Equal(back, []string{"claude-code", "claude-code@Mac"}) {
		t.Fatalf("Add an account offers back what deck keeps itself, and nothing the owner added: %v", back)
	}
	if _, err := os.Stat(signIn); !os.IsNotExist(err) {
		t.Fatalf("removing the built-in login signs it out: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.App.Cfg.Home, "agents", "claude.claude-code-2")); !os.IsNotExist(err) {
		t.Fatalf("removing an added login removes its sign-in and homes: %v", err)
	}
	e.Must("deck.account_switch", map[string]any{"name": "claude-code@Mac", "off": false}, nil)
	if rows, back := accountRows(e); rows["claude-code@Mac"].Name == "" || slices.Contains(back, "claude-code@Mac") {
		t.Fatalf("turned on, a removed account is back: %+v %v", rows, back)
	}
	if got := e.WaitState(e.Run(p, "work"), "done", "error"); got.State != "done" || got.Provider != "claude-code@Mac" {
		t.Fatalf("the work runs on the account brought back: %+v", got)
	}
}
