package providers

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/fault"
	deckhome "deck2/internal/home"
	"deck2/tests/harness"
)

func TestCodexRetryResumesTheThreadOfTheSession(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "nosubmit.jsonl")
	c.Stream(2, "resume.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	id := e.Run(p, "work")
	got := e.WaitState(id, "done", "error")
	first, second := c.Call(1), c.Call(2)
	resume := second.Request("thread/resume")
	if got.State != "done" || string(got.Result) != `{"color":"blue"}` || string(resume["threadId"]) != `"01a0e033-872e-7e12-ad56-5fb4f01528ec"` {
		t.Fatalf("the retry resumes the thread Codex started for the session: %+v %v", got, resume)
	}
	if v, _ := first.Config("features.memories"); v != "false" {
		t.Fatalf("Codex runs without its own memory, deck keeps the one memory: %v", first.Args)
	}
	if first.Request("thread/resume") != nil || second.Request("thread/start") != nil {
		t.Fatal("the first turn starts the thread, the retry resumes it")
	}
	var input []struct{ Text string }
	_ = json.Unmarshal(second.Request("turn/start")["input"], &input)
	if len(input) != 1 || !strings.Contains(input[0].Text, "result_submit") {
		t.Fatalf("the retry asks for result_submit: %v", input)
	}
}

func TestCodexLostThreadStartsTheSessionOver(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "nosubmit.jsonl")
	c.Stream(2, "norollout.jsonl")
	c.Stream(3, "ok.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	id := e.Run(p, "work")
	got := e.WaitState(id, "done", "error")
	if got.State != "done" || c.Calls() != 3 || c.Call(3).Request("thread/start") == nil {
		t.Fatalf("a thread Codex lost starts over: %+v, %d calls", got, c.Calls())
	}
}

func TestCodexLostLoginAndLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ fixture, state string }{
		{"nologin.jsonl", "waiting:sign_in"}, {"unauthorized.jsonl", "waiting:sign_in"}, {"ratelimit.jsonl", "waiting:limit"},
	} {
		c := harness.NewCodex(t)
		c.Stream(1, tc.fixture)
		e := harness.New(t, harness.WithCodex(c))
		p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
		id := e.Run(p, "work")
		e.WaitState(id, tc.state)
		if tc.state == "waiting:limit" {
			pp, _ := e.App.Store.Q.GetProcess(t.Context(), id)
			if pp.WaitUntilMs.Int64 != 1790481864*1000 {
				t.Fatalf("the pause lasts until the spent window resets: %d", pp.WaitUntilMs.Int64)
			}
		}
	}
}

// TestCodexOutOfCreditsEndsItsTurn: a limit codex reports reached mid-turn, while it waits without ending the turn,
// ends the turn as the model's limit at once instead of leaving the process hanging.
func TestCodexOutOfCreditsEndsItsTurn(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "credits.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	id := e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work")
	if got := e.WaitState(id, "waiting:limit", "error", "done"); got.State != "waiting:limit" {
		t.Fatalf("the process waits for the limit, its turn ended: %+v", got)
	}
	if h := e.WaitHealth("limit:codex", "paused"); !strings.Contains(h.Error, "workspace_member_credits_depleted") {
		t.Fatalf("health says which limit: %+v", h)
	}
}

func TestCodexTurnSucceedsOnlyStrictly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ fixture, want string }{
		{"two_completions.jsonl", "completions of one turn"}, {"nocompletion.jsonl", "without finishing the turn"},
	} {
		c := harness.NewCodex(t)
		raw, err := os.ReadFile(harness.Testdata("codex/" + tc.fixture))
		if err != nil {
			t.Fatal(err)
		}
		// Without a result handed in, which would make the turn done whatever its end.
		var lines []string
		for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if !strings.Contains(l, `"result_submit"`) {
				lines = append(lines, l)
			}
		}
		c.StreamText(1, strings.Join(lines, "\n"))
		e := harness.New(t, harness.WithCodex(c))
		p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
		id := e.Run(p, "work")
		if got := e.WaitState(id, "done", "error"); got.State != "error" || !strings.Contains(got.Error, tc.want) {
			t.Fatalf("%s: want an error with %q: %+v", tc.fixture, tc.want, got)
		}
	}
}

func TestCodexSubAgentEventsAreNotProcessEvents(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "subagent.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	id := e.Run(p, "work")
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("a completed turn of another thread or an earlier turn does not end the turn: %+v", got)
	}
	var calls []map[string]any
	e.ModelCalls("", id, &calls)
	for _, call := range calls {
		if call["gen_ai.usage.input_tokens"] == 800.0 || call["gen_ai.usage.input_tokens"] == 700.0 {
			t.Fatalf("model calls of another thread or an earlier turn are not the turn's: %v", calls)
		}
	}
	if len(calls) != 3 {
		t.Fatalf("only the calls of the thread count: %d", len(calls))
	}
}

func TestCodexThatDoesNotExitAfterItsTurnIsKilled(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "hang.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	id := e.Run(p, "work")
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("the turn of an app-server that stays after it counts: %+v", got)
	}
	alive, err := os.Open(filepath.Join(c.Dir, "calls", "1", "alive"))
	if err != nil {
		t.Fatal(err)
	}
	defer alive.Close()
	e.Until("deck to end the app-server that stays", func() bool { return harness.Stopped(alive) })
}

// TestCodexThatClosesItsOutputButStaysIsKilled: an app-server that ends its output, stays and does not take a TERM is
// killed with its group, and the turn counts.
func TestCodexThatClosesItsOutputButStaysIsKilled(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	raw, err := os.ReadFile(harness.Testdata("codex/hang.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	c.StreamText(1, strings.Replace(string(raw), `{"hang": true}`, `{"deaf": true}`, 1))
	e := harness.New(t, harness.WithCodex(c))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	start := time.Now()
	id := e.Run(p, "work")
	if got := e.WaitState(id, "done", "error"); got.State != "done" || time.Since(start) > 15*time.Second {
		t.Fatalf("the app-server is killed and the turn counts: %+v in %s", got, time.Since(start))
	}
}

// TestCodexLimitReachedAfterItsTurnLeavesTheResult: a limit the last call of a completed turn reached does not undo
// the turn's result.
func TestCodexLimitReachedAfterItsTurnLeavesTheResult(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "spent_after.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	if got := e.WaitState(e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work"), "done", "error", "waiting:limit"); got.State != "done" {
		t.Fatalf("the completed turn counts: %+v", got)
	}
}

func TestFakeCodexRejectsWhatTheSchemaLacks(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(0, "ok.jsonl")
	for _, tc := range []struct {
		args  []string
		input string
		want  string
	}{
		{[]string{"app-server", "--full-auto"}, "", "unexpected argument"},
		{[]string{"app-server", "-c", "model=\"o3\""}, "", "unexpected argument"},
		{[]string{"app-server"}, `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"x","version":"0"},"bogus":1}}` + "\n", "unknown field bogus"},
		{[]string{"app-server"}, `{"id":1,"method":"no/such","params":{}}` + "\n", "unknown method"},
		{[]string{"app-server"}, `{"id":1,"method":"initialize","params":{}}` + "\n", "do not match the schema"},
		{[]string{"app-server"}, `{"id":1,"method":"turn/start","params":{"threadId":7,"input":[]}}` + "\n", "do not match the schema"},
	} {
		cmd := exec.Command(filepath.Join(c.Dir, "codex"), tc.args...)
		cmd.Stdin = strings.NewReader(tc.input)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.want) {
			t.Fatalf("%v: want a refusal with %q: %v %s", tc.args, tc.want, err, out)
		}
	}
}

// TestCodexResumeAfterALateAnswerAsksForTheResultAgain parks a process whose question was not answered in time;
// the resume with the owner's answer asks for the whole result again, since each turn hands in its own.
func TestCodexResumeAfterALateAnswerAsksForTheResultAgain(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "ask.jsonl")
	c.Stream(2, "resume.jsonl")
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home), harness.WithProvider(c.Adapter(home)), harness.WithConfig(func(cfg *app.Config) { cfg.QuestionWait = 200 * time.Millisecond }))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	id := e.Run(p, "work")
	e.WaitState(id, "waiting:answer")
	if m := c.Call(1).Mcp; len(m) == 0 || m[0]["is_error"] != true || !strings.Contains(m[0]["text"].(string), "not answered yet") {
		t.Fatalf("an unanswered ask tells the agent to stop and wait: %v", m)
	}
	e.Answer(e.WaitAsk().ID, "blue")
	got := e.WaitState(id, "done", "error")
	var input []struct{ Text string }
	_ = json.Unmarshal(c.Call(2).Request("turn/start")["input"], &input)
	if got.State != "done" || len(input) != 1 || !strings.Contains(input[0].Text, "blue") ||
		!strings.Contains(input[0].Text, "hand in the whole final result with the result_submit tool") {
		t.Fatalf("the resume carries the answer and asks for the result again: %+v %v", got, input)
	}
}

func TestCodexSessionWithoutItsThreadStartsOver(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "ask.jsonl")
	c.Stream(2, "ok.jsonl")
	c.Stream(3, "resume.jsonl")
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home), harness.WithProvider(c.Adapter(home)), harness.WithConfig(func(cfg *app.Config) { cfg.QuestionWait = 200 * time.Millisecond }))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	id := e.Run(p, "work")
	e.WaitState(id, "waiting:answer")
	if err := os.RemoveAll(filepath.Join(deckhome.Layout(home).State(), "codex", "sessions")); err != nil {
		t.Fatal(err)
	}
	e.Answer(e.WaitAsk().ID, "blue")
	if got := e.WaitState(id, "done", "error"); got.State != "done" || c.Call(2).Request("thread/start") == nil {
		t.Fatalf("a session whose thread deck no longer knows starts a new thread: %+v", got)
	}
}

func TestCodexApprovalOfAnotherTurnIsDeclinedWithoutAsking(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "escalation_staleturn.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	p := e.Project("outside", harness.OnLogin(outsideManifest))
	id := e.Run(p, "work")
	got := e.WaitState(id, "done", "error")
	var asks []harness.Ask
	_, out := e.Call("deck.asks_list", nil)
	_ = json.Unmarshal(out, &asks)
	if cc := c.Call(1); got.State != "done" || len(asks) != 0 || len(cc.Answers) != 1 || !strings.Contains(string(harness.MustJSON(cc.Answers[0])), `"decline"`) {
		t.Fatalf("a request that is not of the running turn is declined without the owner: %+v %v %v", got, asks, cc.Answers)
	}
}

func TestCodexOwnerServerNamedDeckIsAnError(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(1, "deckserver.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	p := e.Project("paint", harness.OnLogin(harness.ColorManifest))
	id := e.Run(p, "work")
	if got := e.WaitState(id, "done", "error"); got.State != "error" || !strings.Contains(got.Error, "MCP server named deck") {
		t.Fatalf("an MCP server of the owner named deck stops the turn with a clear error: %+v", got)
	}
}

func TestCodexTurnGoesOnWhenTheAppServerStopsReadingWhileItWrites(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	b, _ := os.ReadFile(harness.Testdata("codex/ok.jsonl"))
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, `{"reply": "initialize"`) {
			out = append(out, `{"deafAfter": "thread/start"}`)
		}
		out = append(out, l)
		if strings.HasPrefix(l, `{"reply": "thread/start"`) {
			out = append(out, `{"flood": 6000}`)
		}
	}
	c.StreamText(0, strings.Join(out, "\n")+"\n")
	e := harness.New(t, harness.WithCodex(c))
	m := strings.Replace(harness.ColorManifest, "Ask the owner which color the report should use.", strings.Repeat("Pick blue. ", 30000), 1)
	p := e.Project("paint", harness.OnLogin(m))
	if got := e.WaitState(e.Run(p, "work"), "done", "error"); got.State != "done" || string(got.Result) != `{"color":"blue"}` {
		t.Fatalf("deck reads the output while its long input waits for the app-server: %+v", got)
	}
}

func TestTheFinalAnswerOfCodexIsTheTextOfItsTurn(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.Stream(0, "reply.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	topic := e.Say(0, "We are out of oat milk.")
	if said := e.MasterSaid(topic, 1); said[0].Text != "Put it into groceries." {
		t.Fatalf("the final answer of a Codex turn is its text: %+v", said)
	}
}

// codexKilled is a turn of Codex that starts its thread and a signal from outside kills mid-turn.
func codexKilled(t *testing.T) string {
	raw, err := os.ReadFile(harness.Testdata("codex/nocompletion.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	return strings.Join(append(lines[:7], `{"shell": "kill -TERM $PPID; sleep 5"}`), "\n")
}

// TestCodexKilledFromOutsideGoesOnInItsThread: an app-server a signal deck did not send killed mid-turn goes on once
// in the same thread, told its turn was killed.
func TestCodexKilledFromOutsideGoesOnInItsThread(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.StreamText(1, codexKilled(t))
	c.Stream(2, "resume.jsonl")
	e := harness.New(t, harness.WithCodex(c))
	id := e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work")
	if got := e.WaitState(id, "done", "error"); got.State != "done" || string(got.Result) != `{"color":"blue"}` {
		t.Fatalf("the killed turn goes on in its thread: %+v", got)
	}
	if string(c.Call(2).Request("thread/resume")["threadId"]) != `"01a0e033-872e-7e12-ad56-5fb4f01528ec"` {
		t.Fatal("the second start resumes the thread")
	}
	if input := string(c.Call(2).Request("turn/start")["input"]); !strings.Contains(input, "signal") {
		t.Fatalf("Codex is told its turn was killed: %s", input)
	}
}

// TestCodexKilledTwiceSaysWhoKilledIt: an app-server killed again after it went on fails, naming the signal and that
// deck did not send it.
func TestCodexKilledTwiceSaysWhoKilledIt(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	c.StreamText(1, codexKilled(t))
	raw, _ := os.ReadFile(harness.Testdata("codex/resume.jsonl"))
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	c.StreamText(2, strings.Join(append(lines[:7], `{"shell": "kill -TERM $PPID; sleep 5"}`), "\n"))
	e := harness.New(t, harness.WithCodex(c))
	got := e.WaitState(e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work"), "done", "error")
	if got.State != "error" || c.Calls() != 2 || !strings.Contains(got.Error, "SIGTERM") || !strings.Contains(got.Error, "not deck") {
		t.Fatalf("a turn killed twice fails once, naming the signal and that it came from outside deck: %d calls, %+v", c.Calls(), got)
	}
}

// codexLines are the lines of a recorded stream of Codex.
func codexLines(t *testing.T, fixture string) []string {
	raw, err := os.ReadFile(harness.Testdata("codex/" + fixture))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

// TestCodexHighUsageWithoutAReachedLimitIsNoLimit: a window near its end that codex does not call reached is a
// warning, and the turn goes on to its result.
func TestCodexHighUsageWithoutAReachedLimitIsNoLimit(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	lines, high := codexLines(t, "ok.jsonl"), 0
	for i, l := range lines {
		if strings.Contains(l, "account/rateLimits/updated") && strings.Contains(l, `"usedPercent": 18`) {
			lines[i], high = strings.Replace(l, `"usedPercent": 18`, `"usedPercent": 97`, 1), high+1
		}
	}
	if high == 0 {
		t.Fatal("ok.jsonl has no rate-limit update to raise")
	}
	c.StreamText(1, strings.Join(lines, "\n"))
	e := harness.New(t, harness.WithCodex(c))
	got := e.WaitState(e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work"), "done", "error", "waiting:limit")
	if got.State != "done" || string(got.Result) != `{"color":"blue"}` {
		t.Fatalf("want done with the result though the window is at 97%%: %+v", got)
	}
}

// TestCodexFailureOfItsModelOrTaskIsTyped: a failed turn whose model was overloaded is the model's, any other error
// without a 401 is the task's.
func TestCodexFailureOfItsModelOrTaskIsTyped(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ info, kind string }{{"serverOverloaded", fault.ModelUnavailable}, {"other", fault.TaskFailed}} {
		t.Run(tc.info, func(t *testing.T) {
			t.Parallel()
			lines := codexLines(t, "ratelimit.jsonl")
			// Without the reached window, the failure is the turn's error alone.
			lines = append(lines[:6], lines[7:]...)
			text := strings.ReplaceAll(strings.Join(lines, "\n"), `"usageLimitExceeded"`, `"`+tc.info+`"`)
			text = strings.ReplaceAll(text, "You've hit your usage limit. Try again later.", "The turn failed.")
			c := harness.NewCodex(t)
			c.StreamText(1, text)
			e := harness.New(t, harness.WithCodex(c))
			id := e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work")
			got := e.WaitState(id, "done", "error", "waiting:limit", "waiting:sign_in")
			if f := e.Fault(id); got.State != "error" || f.ErrorType != tc.kind {
				t.Fatalf("want an error typed %s: %+v %+v", tc.kind, got, f)
			}
		})
	}
}

// TestCodexResultHandedInBeatsAnUnfinishedTurn: a turn that handed in its result is done though it then ended
// without its completion or with two.
func TestCodexResultHandedInBeatsAnUnfinishedTurn(t *testing.T) {
	t.Parallel()
	for _, fixture := range []string{"nocompletion.jsonl", "two_completions.jsonl"} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()
			c := harness.NewCodex(t)
			c.Stream(1, fixture)
			e := harness.New(t, harness.WithCodex(c))
			got := e.WaitState(e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work"), "done", "error")
			if got.State != "done" || string(got.Result) != `{"color":"blue"}` {
				t.Fatalf("want done with the result handed in: %+v", got)
			}
		})
	}
}

// TestCodexStopInterruptsTheTurn: the owner's stop sends turn/interrupt, even before codex answered turn/start, the
// app-server ends and the process is stopped.
func TestCodexStopInterruptsTheTurn(t *testing.T) {
	t.Parallel()
	c := harness.NewCodex(t)
	lines := codexLines(t, "ok.jsonl")
	end := strings.Replace(lines[len(lines)-1], `"status": "completed"`, `"status": "interrupted"`, 1)
	// The stop comes while codex has the prompt and has not yet said the id of its turn: codex holds its answer until
	// deck has taken the stop.
	stopped := filepath.Join(c.Dir, "stopped")
	slow := append(slices.Clone(lines[:5]), `{"shell": "until [ -f `+stopped+` ]; do sleep 0.05; done"}`, lines[5])
	c.StreamText(1, strings.Join(append(slow, `{"reply": "turn/interrupt", "result": {}}`, end), "\n"))
	e := harness.New(t, harness.WithCodex(c))
	id := e.Run(e.Project("paint", harness.OnLogin(harness.ColorManifest)), "work")
	e.Until("deck to send the prompt", func() bool {
		return e.Proc(id).State == "running" && c.Calls() >= 1 && c.Call(1).Request("turn/start") != nil
	})
	e.Must("deck.process_stop", map[string]any{"process": id}, nil)
	if err := os.WriteFile(stopped, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := e.WaitState(id, "stopped", "done", "error"); got.State != "stopped" {
		t.Fatalf("want the process stopped: %+v", got)
	}
	e.Until("the turn to be interrupted", func() bool { return c.Call(1).Request("turn/interrupt") != nil })
	alive, err := os.Open(filepath.Join(c.Dir, "calls", "1", "alive"))
	if err != nil {
		t.Fatal(err)
	}
	defer alive.Close()
	e.Until("the app-server to end on the stop", func() bool { return harness.Stopped(alive) })
}
