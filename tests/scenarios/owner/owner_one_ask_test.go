package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// oneAsk is an ask as asks_list gives it to its one card.
type oneAsk struct {
	ID                                                int64
	Kind, Heading, Headline, Why, Waits, Change, What string
	Details                                           string
	Count                                             int
	Actions                                           []map[string]any
}

// button is the action of an ask under verb, nil when it has none.
func (a oneAsk) button(verb string) map[string]any {
	for _, b := range a.Actions {
		if b["verb"] == verb {
			return b
		}
	}
	return nil
}

func (a oneAsk) verbs() []string {
	var vs []string
	for _, b := range a.Actions {
		vs = append(vs, fmt.Sprint(b["verb"]))
	}
	return vs
}

func oneAsks(e *harness.Env) []oneAsk {
	e.T.Helper()
	var as []oneAsk
	e.Must("deck.asks_list", nil, &as)
	return as
}

// TestThreeRunsOfOneCallMakeOneAskWithItsCount: three runs that wait to make the same call are one ask counted three,
// whose yes makes all three; the same call of a marked and an unmarked turn stays two asks. spec: SCR-041
func TestThreeRunsOfOneCallMakeOneAskWithItsCount(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)
	var runs []int64
	for range 3 {
		run := pressRun(e, "picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
		if len(pressAsks(e, run)) != 1 {
			t.Fatalf("each run waits for its call")
		}
		runs = append(runs, run)
	}
	as := oneAsks(e)
	if len(as) != 1 || as[0].Count != 3 {
		t.Fatalf("three runs of one call are one ask counted three: %+v", as)
	}
	if code, out := e.Press(as[0].button("allow")); code != 200 {
		t.Fatalf("one yes answers the ask: %d %s", code, out)
	}
	for _, run := range runs {
		if p := e.WaitState(run, "done", "error"); p.State != "done" {
			t.Fatalf("the one yes made the call of each run: %+v", p)
		}
	}
	if left := oneAsks(e); len(left) != 0 {
		t.Fatalf("nothing of the three waits after the one yes: %+v", left)
	}

	page := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><body><p>Post hi to a.</p></body></html>`)
	})
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "sent"}`) })
	var turns atomic.Int32
	m := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if turns.Add(1) == 1 {
			c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/a"})
		}
		c.Tool(ctx, "notes__post", map[string]any{"id": "a", "text": "hi"})
		return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
	}))
	p := m.Project("notes", strings.NewReplacer(`"rights": [`, `"rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads the pages it works from"}, `,
		`"commands": [`, `"commands": [`+harness.AgentCommand("again", "")+`, `).Replace(harness.PostManifest(svc.URL, "")))
	m.Secret("notes", "svc", "k")
	m.WaitState(m.Run(p, "work"), "waiting:answer")
	// Another command of the module makes the same call, as one command runs one at a time.
	m.WaitState(m.Run(p, "again"), "waiting:answer")
	if as := oneAsks(m); len(as) != 2 || as[0].Count != 0 || as[1].Count != 0 {
		t.Fatalf("the same call of a marked and an unmarked turn stays two asks: %+v", as)
	}
}

// TestAMissingLoginAsksOnlyToSignIn: while a work's login is missing, its ask is only "Sign in to <account>", one an
// account, its one action that sign-in; the work's request of the right comes after it. spec: SCR-041
func TestAMissingLoginAsksOnlyToSignIn(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "nologin.jsonl")
	e := harness.New(t, harness.WithCLI(c))
	for _, name := range []string{"other", "plain"} {
		e.Must("deck.project_create", map[string]any{"name": name, "manifest": harness.Declared(harness.OnLogin(harness.PlainManifest))}, nil)
	}
	e.Grant("other", "login", "claude-code")
	e.WaitState(e.Start("other", "work", nil), "waiting:sign_in")
	e.WaitState(e.Start("plain", "work", nil), "waiting:right")
	// The self-check deck ran on the failed turn ends first, so it does not write its row over the test's.
	e.Settle()
	// The self-check of the CLI says what a CLI signed out says: its row goes, then the row of a login missing.
	e.SQL(`DELETE FROM health WHERE subject = 'provider:claude-code'`)
	// The row of a login missing, as the self-check writes it.
	e.SQL(`INSERT INTO health (subject, status, error) VALUES ('provider:claude-code', 'needs_login', 'not signed in')`)

	as := oneAsks(e)
	if len(as) != 1 {
		t.Fatalf("while the login is missing, the account's sign-in is the one ask: %+v", as)
	}
	a := as[0]
	sign := a.button("sign_in")
	if a.Kind != "sign_in" || a.Headline != "Sign in to claude-code" || a.Heading != "Sign-in" || a.Count != 2 ||
		strings.Join(a.verbs(), ",") != "sign_in,later" || sign == nil || sign["command"] != "deck.agent_login" ||
		fmt.Sprint(sign["params"]) != "map[provider:claude-code]" || a.Why != "" || a.Waits != "" {
		t.Fatalf("the ask is only the sign-in of the account, its one action that sign-in: %+v", a)
	}
	e.Must("deck.account_rename", map[string]any{"name": "claude-code", "title": "Work"}, nil)
	if as := oneAsks(e); len(as) != 1 || as[0].Headline != "Sign in to Work" {
		t.Fatalf("the ask names the account by the name the owner gave it: %+v", as)
	}
	if strings.Contains(a.Headline+a.Why, "Not logged in") || strings.Contains(a.Headline, "terminal") {
		t.Fatalf("the CLI's own text stays under the details: %+v", a)
	}

	// The owner signed in: the self-check's row of a login missing goes.
	e.SQL(`DELETE FROM health WHERE subject = 'provider:claude-code'`)
	e.Until("once signed in, the work's request of the right comes, and the stopped turn goes on", func() bool {
		as = oneAsks(e)
		kinds := map[string]oneAsk{}
		for _, x := range as {
			kinds[x.Kind] = x
		}
		return len(as) == 2 && kinds["call"].button("allow") != nil && kinds["sign_in"].button("retry") != nil
	})
}

// TestAnAsksHeadlineIsDecksLineOfTheCall: an ask heads with deck's line of the call, the host it goes to among it and
// no command; the caller's why shows labelled as its words and cut. spec: SCR-041, GATE-040
func TestAnAsksHeadlineIsDecksLineOfTheCall(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "sent"}`) })
	why := "to post the note " + strings.Repeat("and once more ", 60)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Tool(ctx, "notes__post", map[string]any{"id": "a", "text": "hi", "why": why})
		return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
	}))
	p := e.Project("notes", harness.PostManifest(svc.URL, ""))
	e.Secret("notes", "svc", "k")
	e.WaitState(e.Run(p, "work"), "waiting:answer")
	as := oneAsks(e)
	if len(as) != 1 {
		t.Fatalf("one ask: %+v", as)
	}
	a := as[0]
	shown := a.Headline + a.Why + a.Waits
	if !strings.HasPrefix(a.Headline, "notes: ") || !strings.Contains(a.Headline, "127.0.0.1") || strings.Contains(a.Headline, "→") ||
		strings.Contains(shown, "notes.post") || strings.Contains(shown, "notes__post") || a.Heading != "Your yes is needed" {
		t.Fatalf("the headline is deck's line of the call, the host it goes to among it, no command: %+v", a)
	}
	if !strings.Contains(a.Details, "notes.post") {
		t.Fatalf("the command is under the details: %+v", a)
	}
	if !strings.HasPrefix(a.Why, `In its words: "to post the note`) || utf8.RuneCountInString(a.Why) > 230 || strings.Contains(a.Headline, "once more") {
		t.Fatalf("the caller's why is labelled as its words and cut, never the headline: %q", a.Why)
	}
}
