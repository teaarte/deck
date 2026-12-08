package owner

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// approval is a row of asks_list in deck's one shape of an ask.
type approval struct {
	ID       int64
	Kind     string
	Project  string
	Headline string
	What     string
	Why      string
	Change   string
	Details  string
	Payload  json.RawMessage
	Actions  []map[string]any
}

// approvals are what asks_list gives now.
func approvals(e *harness.Env) []approval {
	e.T.Helper()
	var out []approval
	e.Must("deck.asks_list", nil, &out)
	return out
}

// waitsAsOneAsk waits for the one ask of kind, checks its shape, a headline or what it is with its actions, and the
// attention it makes, and returns it.
func waitsAsOneAsk(e *harness.Env, kind string) approval {
	e.T.Helper()
	var got []approval
	e.Until("an ask of kind "+kind, func() bool {
		got = approvals(e)
		return slices.ContainsFunc(got, func(a approval) bool { return a.Kind == kind })
	})
	if len(got) != 1 {
		e.T.Fatalf("one row waits for the owner: %+v", got)
	}
	a := got[0]
	if a.Headline == "" && a.What == "" || len(a.Actions) < 2 || a.Actions[len(a.Actions)-1]["verb"] != "later" {
		e.T.Fatalf("the ask has deck's one shape, a headline and its actions, later last: %+v", a)
	}
	for _, b := range a.Actions[:len(a.Actions)-1] {
		if b["label"] == nil || b["command"] == nil && b["screen"] == nil {
			e.T.Fatalf("each action of the ask is a labelled button that calls or opens: %+v", a.Actions)
		}
	}
	e.Until("the attention says one ask", func() bool {
		var at struct {
			State       string
			Count, Asks int64
		}
		e.Must("deck.attention_get", nil, &at)
		return at.State == "ask" && at.Count == 1 && at.Asks == 1
	})
	return a
}

// button is the action of a verb of an ask.
func (a approval) button(verb string) map[string]any {
	for _, b := range a.Actions {
		if b["verb"] == verb {
			return b
		}
	}
	return nil
}

// TestEveryApprovalIsAnAsk: every kind of what waits for the owner's yes is one row of asks_list in the one shape,
// with its actions, and makes the attention an ask, so it waits in the island and in Today. spec: SCR-041, GATE-036
func TestEveryApprovalIsAnAsk(t *testing.T) {
	t.Parallel()
	t.Run("a call that needs a right", func(t *testing.T) {
		t.Parallel()
		svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "sent"}`) })
		e := harness.New(t)
		e.Project("notes", harness.PostManifest(svc.URL, ""))
		e.Secret("notes", "svc", "k")
		_, tok := e.Token("shortcuts", "notes.*")
		if code, out := e.As(tok).Call("notes.post", map[string]any{"id": "a", "text": "hi"}); code != 200 {
			t.Fatalf("the token's call waits for the owner: %d %s", code, out)
		}
		if a := waitsAsOneAsk(e, "call"); a.button("allow") == nil {
			t.Fatalf("a call is allowed from its ask: %+v", a.Actions)
		}
	})
	t.Run("a right asked when first used", func(t *testing.T) {
		t.Parallel()
		svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "sent"}`) })
		e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
			c.Tool(ctx, "notes__post", map[string]any{"id": "a", "text": "hi"})
			return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
		}))
		p := e.Project("notes", harness.PostManifest(svc.URL, ""))
		e.Secret("notes", "svc", "k")
		e.WaitState(e.Run(p, "work"), "waiting:answer")
		if a := waitsAsOneAsk(e, "call"); a.button("allow") == nil {
			t.Fatalf("a right asked at its first use is allowed from its ask: %+v", a.Actions)
		}
	})
	t.Run("a blocking question", func(t *testing.T) {
		t.Parallel()
		e := harness.New(t, harness.WithConfig(func(c *app.Config) { c.QuestionWait = 2 * time.Minute }),
			harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
				c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{
					{"question": "Which topic?", "header": "Topic", "options": []map[string]any{{"label": "go"}, {"label": "rust"}}}}})
				return provider.Fail(fault.TaskFailed, "no answer")
			}))
		e.Run(e.Project("ideas", harness.IdeasManifest), "collect")
		if a := waitsAsOneAsk(e, "question"); a.button("answer") == nil {
			t.Fatalf("a question is answered from its ask: %+v", a.Actions)
		}
	})
	t.Run("an unknown outcome", func(t *testing.T) {
		t.Parallel()
		svc, release := harness.HangingService(t, 1)
		defer release(0)
		e := harness.New(t, harness.WithHome(t.TempDir()), harness.WithProvider(&harness.Fake{}), harness.WithClock(&harness.Clock{At: harness.T0}))
		e.Project("clips", harness.GenerateManifest(svc.URL))
		e.Grant("clips", "send", "generate", "make")
		_, tok := e.Token("shortcuts", "clips.*")
		go func() {
			req, _ := http.NewRequest("POST", e.URL+"/api/commands/clips.generate", strings.NewReader(`{"topic": "owls"}`))
			harness.Bearer(tok)(req)
			if r, err := http.DefaultClient.Do(req); err == nil {
				r.Body.Close()
			}
		}()
		e.Until("the call reaches the service", func() bool { return len(svc.Requests()) == 1 })
		e2 := e.Restart(harness.WithProvider(&harness.Fake{}))
		if a := waitsAsOneAsk(e2, "unknown"); a.button("retry") == nil || a.button("mark_done") == nil {
			t.Fatalf("an unknown outcome is retried or counted as done from its ask: %+v", a.Actions)
		}
	})
	t.Run("a sign-in", func(t *testing.T) {
		t.Parallel()
		ag := &harness.SeqAgent{}
		e := harness.New(t, harness.WithAgent(ag.Script))
		e.Project("web", harness.BrowserManifest(`{"read": ["mail.example"]}`))
		e.WaitState(e.Start("web", "browse", harness.Steps(harness.Nav("https://mail.example/inbox"),
			harness.Step{Tool: "browser_login_request", Args: map[string]any{"url": "https://mail.example/login", "why": "the inbox shows a sign-in form"}})),
			"waiting:answer")
		if a := waitsAsOneAsk(e, "sign_in"); a.button("sign_in") == nil {
			t.Fatalf("a sign-in starts from its ask: %+v", a.Actions)
		}
	})
	t.Run("a press whose call waits for a yes", func(t *testing.T) {
		t.Parallel()
		e := harness.New(t)
		e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
		e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
		e.Project("films", harness.PlainManifest)
		e.Project("picker", harness.ScriptManifest("main", "", ""))
		e.SaveScript("picker", "scripts/main.py", harness.PressScript)
		run := pressRun(e, "picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
		pressed := pressAsks(e, run)
		a := waitsAsOneAsk(e, "call")
		if len(pressed) != 1 || pressed[0].ID != a.ID || a.button("allow") == nil {
			t.Fatalf("the ask the press window shows is the one of asks_list: %+v %+v", pressed, a)
		}
	})
	t.Run("an imported draft", func(t *testing.T) {
		t.Parallel()
		testADraftWaitsAsAnAsk(t)
	})
}

// testADraftWaitsAsAnAsk: an imported starter waits as an ask a new revision replaces; Enable takes the fresh passkey,
// grants the declared rights and closes it; a deleted draft's ask goes.
func testADraftWaitsAsAnAsk(t *testing.T) {
	e := harness.New(t, harness.WithClock())
	e.Must("deck.project_import", map[string]any{"starter": "free-models"}, nil)
	first := waitsAsOneAsk(e, "enable")
	if first.Project != "free-models" || !strings.Contains(first.Headline, "Enable") || first.Why == "" ||
		!strings.Contains(first.Change, "openrouter.ai") || first.button("review")["screen"] != "draft" {
		t.Fatalf("a draft's ask is headed Enable, says why by its description, what enabling grants and opens its review: %+v", first)
	}
	if code, out := e.Call("deck.ask_answer", map[string]any{"ask": first.ID, "answer": "allow"}); code == 200 {
		t.Fatalf("no answer enables a draft: %s", out)
	}
	e.Must("deck.manifest_save", map[string]any{"project": "free-models",
		"old": []string{`"why": "reads the lists of free models and loads the chart library"`},
		"new": []string{`"why": "reads the lists of free models, and loads the chart library"`}}, nil)
	var m struct{ Revision int64 }
	e.Must("deck.manifest_get", map[string]any{"project": "free-models"}, &m)
	var a approval
	e.Until("the new revision's ask", func() bool {
		as := approvals(e)
		if len(as) == 1 && as[0].ID != first.ID {
			a = as[0]
			return true
		}
		return false
	})
	enable := a.button("enable")
	params, _ := enable["params"].(map[string]any)
	if enable["command"] != "deck.project_enable" || params["project"] != "free-models" || params["revision"] != float64(m.Revision) {
		t.Fatalf("a new revision replaces the ask, whose Enable is of that revision: %+v", a)
	}

	var link struct{ Code string }
	e.Must("deck.pair_link", map[string]any{"name": "phone"}, &link)
	phone := harness.NewPasskey()
	if _, err := phone.Pair(e.URL, e.Https(), link.Code, "phone"); err != nil {
		t.Fatal(err)
	}
	cookie, err := phone.Login(e.URL, e.Https())
	if err != nil {
		t.Fatal(err)
	}
	e.Clock.Add(6 * time.Minute)
	if code, out := e.Signed(cookie).Call("deck.project_enable", params); code != http.StatusPreconditionRequired || !strings.Contains(string(out), "passkey") {
		t.Fatalf("Enable without a fresh passkey is refused for the touch: %d %s", code, out)
	}
	again, err := phone.Login(e.URL, e.Https())
	if err != nil {
		t.Fatal(err)
	}
	if code, out := e.Signed(again).Call("deck.project_enable", params); code != 200 {
		t.Fatalf("Enable with a fresh passkey enables the module: %d %s", code, out)
	}
	var rights []struct{ Right, Subject, Answer string }
	e.Must("deck.rights_list", map[string]any{"project": "free-models"}, &rights)
	if !slices.ContainsFunc(rights, func(r struct{ Right, Subject, Answer string }) bool {
		return r.Right == "network" && r.Subject == "openrouter.ai" && r.Answer == "always"
	}) {
		t.Fatalf("enabling grants the rights the draft declares: %+v", rights)
	}
	if as := approvals(e); len(as) != 0 {
		t.Fatalf("enabling closes the draft's ask: %+v", as)
	}

	_, tok := e.Token("terminal", "deck.project_create")
	if code, out := e.As(tok).Call("deck.project_create", map[string]any{"name": "built", "manifest": harness.PlainManifest}); code != 200 {
		t.Fatalf("a token makes a draft: %d %s", code, out)
	}
	waitsAsOneAsk(e, "enable")
	e.Must("deck.project_delete", map[string]any{"project": "built"}, nil)
	if as := approvals(e); len(as) != 0 {
		t.Fatalf("deleting a draft closes its ask: %+v", as)
	}
}
