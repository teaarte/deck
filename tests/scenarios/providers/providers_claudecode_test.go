package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/sandbox"
	"deck2/internal/store"
	"deck2/tests/harness"
)

func TestCLIGetsOnlyAllowlistedEnvironment(t *testing.T) {
	for k, v := range map[string]string{"ANTHROPIC_API_KEY": "sk-leak", "ANTHROPIC_BASE_URL": "http://leak", "CLAUDE_CODE_OAUTH_TOKEN": "leak",
		"CLAUDE_CODE_USE_BEDROCK": "leak", "DECK_HOME": "/leak", "AWS_SECRET_ACCESS_KEY": "leak", "LC_ALL": "C", "NODE_OPTIONS": "--no-warnings"} {
		t.Setenv(k, v)
	}
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	home := e.Home
	p := e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest)))
	id := e.Run(p, "work")
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("want done, got %+v", got)
	}
	call := c.Call(1)
	for k, v := range call.Env {
		if strings.Contains(v, "leak") {
			t.Errorf("%s reached the CLI", k)
		}
	}
	kept := []string{"PATH", "HOME", "LC_ALL", "MCP_TOOL_TIMEOUT", "MCP_TIMEOUT"}
	if !sandbox.Homed() {
		kept = append(kept, "NODE_OPTIONS")
	}
	for _, k := range kept {
		if _, ok := call.Env[k]; !ok {
			t.Errorf("%s must reach the CLI", k)
		}
	}
	if sid, ok := harness.Flag(call.Args, "--session-id"); !ok || sid != e.Session(id) {
		t.Fatalf("the CLI must run the session deck assigned: %q vs %q", sid, e.Session(id))
	}
	if _, ok := harness.Flag(call.Args, "--resume"); ok {
		t.Fatal("a new process must not resume")
	}
	if src, ok := harness.Flag(call.Args, "--setting-sources"); !ok || src != "" {
		t.Fatalf("a command agent loads no settings of the user, those its home keeps neither: %q", src)
	}
	cfg, _ := harness.Flag(call.Args, "--mcp-config")
	cwd, _ := filepath.EvalSymlinks(call.Cwd)
	realCfg, _ := filepath.EvalSymlinks(filepath.Dir(cfg))
	if strings.HasPrefix(realCfg, cwd) || strings.HasPrefix(cfg, filepath.Join(deckhome.Layout(home).Work(), "runs")) {
		t.Fatalf("the MCP config %s must be outside the agent folder %s", cfg, cwd)
	}
	if call.McpMode != "-rw-------" || !strings.Contains(call.Mcp, "/mcp/") {
		t.Fatalf("the MCP config must be 600 and point at the gateway: %s %s", call.McpMode, call.Mcp)
	}
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatalf("the MCP config must be removed after the turn: %v", err)
	}
	var set struct {
		Env          map[string]string
		APIKeyHelper *string `json:"apiKeyHelper"`
	}
	if err := json.Unmarshal([]byte(call.Settings), &set); err != nil {
		t.Fatal(err)
	}
	if call.SettingsMode != "-rw-------" || set.APIKeyHelper == nil || *set.APIKeyHelper != "" || set.Env["ANTHROPIC_API_KEY"] != "" ||
		set.Env["CLAUDE_CODE_USE_BEDROCK"] != "" {
		t.Fatalf("deck settings must blank out the key helper and API variables: %s %s", call.SettingsMode, call.Settings)
	}
	if f, _ := harness.Flag(call.Args, "--settings"); f == "" || !strings.HasPrefix(f, filepath.Join(home, "agents", "claude")+string(os.PathSeparator)) {
		t.Fatalf("settings are a file of deck in the home of the CLI: %q", f)
	}
}

func TestLargeValuesAreNotArguments(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	desc := strings.Repeat("d", 200*1024)
	m := strings.Replace(harness.IdeasManifest, `"properties": {"written": {"type": "integer"}}`,
		`"properties": {"written": {"type": "integer", "description": "`+desc+`"}}`, 1)
	p := e.Project("ideas", harness.Declared(harness.OnLogin(m)))
	e.WaitState(e.Run(p, "collect"), "done", "error")
	call := c.Call(1)
	for _, a := range call.Args {
		if len(a) > 8*1024 {
			t.Fatalf("an argument of %d bytes: %.80s", len(a), a)
		}
	}
	if !strings.Contains(call.Stdin, `"subtype":"initialize"`) || !strings.Contains(call.Stdin, desc) || !strings.Contains(call.Stdin, "Write three ideas") {
		t.Fatalf("the schema and the prompt must come by stdin: %.300s", call.Stdin)
	}
}

func TestFakeCLIRejectsUnknownFlags(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	out, err := exec.Command(filepath.Join(c.Dir, "claude"), "-p", "--json-schema", "{}").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "unknown option '--json-schema'") {
		t.Fatalf("the fake must reject flags the adapter is not known to pass: %v %s", err, out)
	}
}

// A child the CLI leaves is known by the lock it holds, not by a pid: in a sandbox with a pid namespace of its own
// the pid it sees is not one of the machine.
func TestCLIThatDoesNotExitAfterItsResultIsKilled(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ out, after string }{
		"hangs":        {"", "wait"},
		"leaves child": {" >/dev/null 2>&1", ""},
	} {
		t.Run(name, func(t *testing.T) {
			c := harness.NewCLI(t)
			c.Stream(0, "ok.jsonl")
			c.Before(fmt.Sprintf(`DECK_FAKE_MCP=hold '%s' "$c/alive"%s &
until [ -e "$c/alive.held" ]; do sleep 0.05; done`, harness.Fakes, tc.out))
			// The CLI marks when its stream, the result in it, is out.
			c.After(`: > "$c/streamed"; ` + tc.after)
			e := harness.New(t, harness.WithCLI(c))
			p := e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest)))
			got := e.WaitState(e.Run(p, "work"), "done", "error")
			if got.State != "done" || !strings.Contains(string(got.Result), "ok") {
				t.Fatalf("the result must be kept, got %+v", got)
			}
			// From the result to the end of the run: the linger and the kill, which a loaded machine does not stretch.
			streamed, err := os.Stat(filepath.Join(c.Dir, "calls", "1", "streamed"))
			if err != nil {
				t.Fatal(err)
			}
			if end, err := store.ParseTime(got.FinishedAt); err != nil || end.Sub(streamed.ModTime()) > harness.Within(2*time.Second) {
				t.Fatalf("the run ends %v after the result (%v)", end.Sub(streamed.ModTime()), err)
			}
			f, err := os.Open(filepath.Join(c.Dir, "calls", "1", "alive"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			e.Until("the child of the CLI to exit", func() bool { return harness.Stopped(f) })
		})
	}
}

func TestTurnSucceedsOnlyStrictly(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("x", 512*1024)
	for _, tc := range []struct {
		name, fixture, after string
		skipStdin            bool
		prompt               string
		want, kind           string
	}{
		{name: "foreign session", fixture: "foreign_session.jsonl", want: "instead of"},
		{name: "result without session", fixture: "no_session.jsonl", want: "without an id"},
		{name: "error result", fixture: "error.jsonl", want: "API Error: 500", kind: fault.ModelUnavailable},
		{name: "no result", after: "exit 1", want: "without a result"},
		{name: "prompt not read", fixture: "ok.jsonl", skipStdin: true, prompt: big, want: "did not reach"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := harness.NewCLI(t)
			if tc.fixture != "" {
				c.Stream(0, tc.fixture)
			}
			if tc.after != "" {
				c.After(tc.after)
			}
			if tc.skipStdin {
				c.SkipStdin()
			}
			m := harness.PlainManifest
			if tc.prompt != "" {
				m = strings.Replace(m, "Do the work.", tc.prompt, 1)
			}
			e := harness.New(t, harness.WithCLI(c))
			p := e.Project("plain", harness.Declared(harness.OnLogin(m)))
			id := e.Run(p, "work")
			got := e.WaitState(id, "done", "error")
			if got.State != "error" || !strings.Contains(got.Error, tc.want) {
				t.Fatalf("want error with %q, got %+v", tc.want, got)
			}
			if f := e.Fault(id); tc.kind != "" && f.ErrorType != tc.kind {
				t.Fatalf("want the failure typed %s, got %+v", tc.kind, f)
			}
		})
	}
}

func TestPromptMentionsOnlyConnectedTools(t *testing.T) {
	t.Parallel()
	for _, noQuestions := range []bool{false, true} {
		fake := &harness.Fake{NoQuestions: noQuestions, Script: func(context.Context, *harness.Call) provider.Result {
			return provider.Result{Structured: json.RawMessage(`{"written": 0}`)}
		}}
		e := harness.New(t, harness.WithProvider(fake))
		p := e.Project("ideas", harness.Declared(harness.OnLogin(harness.IdeasManifest)))
		e.WaitState(e.Run(p, "collect"), "done")
		prompt := fake.Calls()[0].Prompt
		if strings.Contains(prompt, "AskUserQuestion") == noQuestions || !strings.Contains(prompt, "record_upsert") {
			t.Fatalf("question tool present=%v, prompt:\n%s", !noQuestions, prompt)
		}
	}
}

func TestSkillsReachTheCLIAsAPluginOutsideTheAgentFolder(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	home := e.Home
	skilled := strings.Replace(harness.PlainManifest, `"prompt": "Do the work."}`, `"prompt": "Do the work.", "skills": ["reader"]}`, 1)
	p := e.Project("plain", harness.Declared(harness.OnLogin(skilled)))
	skill := "---\nname: reader\ndescription: Reads.\n---\nRead.\n"
	e.Must("deck.document_save", map[string]any{"project": "plain", "name": "skills/reader/SKILL.md", "kind": "skill", "text": skill}, nil)
	if got := e.WaitState(e.Run(p, "work"), "done", "error"); got.State != "done" {
		t.Fatalf("want done, got %+v", got)
	}
	call := c.Call(1)
	dir, ok := harness.Flag(call.Args, "--plugin-dir")
	if !ok || strings.HasPrefix(dir, filepath.Join(deckhome.Layout(home).Work(), "runs")) {
		t.Fatalf("skills go to a plugin folder outside the agent's folders: %q", dir)
	}
	copied := filepath.Join(c.Dir, "calls", "1", "plugin")
	if b, _ := os.ReadFile(filepath.Join(copied, "skills", "reader", "SKILL.md")); string(b) != skill {
		t.Fatalf("the plugin holds the skill: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(copied, ".claude-plugin", "plugin.json")); !strings.Contains(string(b), `"deck"`) {
		t.Fatalf("the plugin has its manifest: %q", b)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the plugin folder stays at its path for the next turn of the session: %v", err)
	}

	e.Project("bare", harness.Declared(harness.OnLogin(harness.PlainManifest)))
	e.WaitState(e.Start("bare", "work", nil), "done")
	if _, ok := harness.Flag(c.Call(2).Args, "--plugin-dir"); ok {
		t.Fatal("a command without skills gets no plugin")
	}
}

func TestModelCallsCountTokensFromTheTurnResult(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	p := e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest)))
	id := e.Run(p, "work")
	e.WaitState(id, "done")
	var calls []map[string]any
	e.ModelCalls("", id, &calls)
	if len(calls) != 1 {
		t.Fatalf("one turn of one model is one call: %v", calls)
	}
	want := map[string]any{"gen_ai.provider.name": "claude-code", "gen_ai.response.model": "claude-opus-5-5[1m]",
		"gen_ai.usage.input_tokens": 2.0, "gen_ai.usage.output_tokens": 4.0, "gen_ai.usage.cache_read.input_tokens": 10704.0,
		"gen_ai.usage.cache_creation.input_tokens": 4987.0, "duration_ms": 2244.0, "cost_usd": 0.042124800000000004}
	for k, v := range want {
		if calls[0][k] != v {
			t.Fatalf("%s is %v, want %v from the result of the turn: %v", k, calls[0][k], v, calls[0])
		}
	}
}

func TestClaudeCodeLimitPausesUntilItsReset(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(1, "ratelimit_rejected.jsonl")
	c.Stream(0, "ok.jsonl")
	e := harness.ClockCLIEnv(t, c)
	e.Clock.Add(time.Unix(1790379000, 0).Add(-2 * time.Hour).Sub(e.Clock.Now()))
	p := e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest)))
	id := e.Run(p, "work")
	e.WaitState(id, "waiting:limit")
	pp, _ := e.App.Store.Q.GetProcess(context.Background(), id)
	if pp.WaitUntilMs.Int64 != 1790379000*1000 {
		t.Fatalf("the next try is the reset time of the refusal: %d", pp.WaitUntilMs.Int64)
	}
	e.Clock.Add(time.Unix(1790379000, 1).Sub(e.Clock.Now()))
	e.Tick()
	if got := e.WaitState(id, "done", "error"); got.State != "done" || !slices.Contains(c.Call(2).Args, "--resume") {
		t.Fatalf("after the reset the session is resumed: %+v %v", got, c.Call(2).Args)
	}
}

// TestClaudeCodeReadsInItsFoldersAndShowsWhatItRefused: auto mode is told the folders of the agent, and reading in
// them only, keeping its own rules; a call the CLI refused is a line of the process log with why.
func TestClaudeCodeReadsInItsFoldersAndShowsWhatItRefused(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "denied.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	id := e.Run(e.Project("ideas", harness.Declared(harness.OnLogin(harness.IdeasManifest))), "collect")
	e.WaitState(id, "done", "error")
	call := c.Call(c.Calls())
	var set struct {
		AutoMode struct{ Environment, Allow []string } `json:"autoMode"`
	}
	if err := json.Unmarshal([]byte(call.Settings), &set); err != nil {
		t.Fatal(err)
	}
	folders := []string{call.Cwd}
	for i, a := range call.Args {
		if a == "--add-dir" {
			folders = append(folders, call.Args[i+1])
		}
	}
	env, allow := strings.Join(set.AutoMode.Environment, "\n"), strings.Join(set.AutoMode.Allow, "\n")
	if sandbox.Homed() {
		// In a box of its own the CLI runs without its auto mode: the box bounds its tools.
		folders = nil
		if env != "" || allow != "" {
			t.Fatalf("in its box the CLI is told no rules of auto mode: %s", call.Settings)
		}
	} else if len(folders) < 2 || !slices.Contains(set.AutoMode.Environment, "$defaults") || !slices.Contains(set.AutoMode.Allow, "$defaults") ||
		!strings.Contains(allow, "inside the agent folders") {
		t.Fatalf("auto mode keeps its rules and allows reads in the folders of the agent: %d folders, %s", len(folders), call.Settings)
	}
	for _, f := range folders {
		if !strings.Contains(env, f) {
			t.Fatalf("auto mode is told the folder %s: %s", f, env)
		}
	}
	for _, l := range e.Log(id) {
		if l["kind"] == "denied" && l["title"] == "Bash" && strings.Contains(fmt.Sprint(l["text"]), "has been denied") {
			return
		}
	}
	t.Fatalf("the refused call is a line of the log: %+v", e.Log(id))
}

// An agent a signal from outside deck killed mid-turn goes on once in the same session and keeps what it did.
func TestAnAgentKilledFromOutsideGoesOnInItsSession(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	c.Before(`if [ "$n" = 1 ]; then sed "s/{{session}}/$session/g" "$d/stream" | head -2; exit 143; fi`)
	e := harness.New(t, harness.WithCLI(c))
	p := e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest)))
	id := e.Run(p, "work")
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("the killed turn goes on in its session: %+v", got)
	}
	if args := c.Call(2).Args; !slices.Contains(args, "--resume") || !slices.Contains(args, e.Session(id)) {
		t.Fatalf("the second start resumes the session: %v", args)
	}
	if stdin := c.Call(2).Stdin; !strings.Contains(stdin, "signal") {
		t.Fatalf("the agent is told its turn was killed: %s", stdin)
	}
}

// An agent killed again after it went on fails, and says which signal killed it and that deck did not send it.
func TestAnAgentKilledTwiceSaysWhoKilledIt(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	c.Before(`sed "s/{{session}}/$session/g" "$d/stream" | head -2; kill -TERM $$`)
	e := harness.New(t, harness.WithCLI(c))
	p := e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest)))
	got := e.WaitState(e.Run(p, "work"), "done", "error")
	if got.State != "error" || c.Calls() != 2 || !strings.Contains(got.Error, "SIGTERM") || !strings.Contains(got.Error, "not deck") {
		t.Fatalf("a turn killed twice fails once, naming the signal and that it came from outside deck: %d calls, %+v", c.Calls(), got)
	}
}

// TestATopicOnTheCLIFindsItsSkillsAtTheSamePath: the next turn of a chat topic resumes its session with the plugin of
// skills at the path of the turn before.
func TestATopicOnTheCLIFindsItsSkillsAtTheSamePath(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	topic := e.Say(0, "hello")
	e.MasterSaid(topic, 1)
	e.Say(topic, "again")
	e.MasterSaid(topic, 2)
	first, _ := harness.Flag(c.Call(1).Args, "--plugin-dir")
	second, _ := harness.Flag(c.Call(2).Args, "--plugin-dir")
	if _, resumed := harness.Flag(c.Call(2).Args, "--resume"); first == "" || first != second || !resumed {
		t.Fatalf("the resumed session finds its skills at the same path: %q %q", first, second)
	}
}
