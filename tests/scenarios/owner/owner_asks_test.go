package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// pressAsks are the calls a run the owner started waits to make, as the button reads them.
func pressAsks(e *harness.Env, process int64) []harness.PressAsk {
	e.T.Helper()
	var out struct{ Asks []harness.PressAsk }
	e.Must("deck.process_asks_list", map[string]any{"process": process}, &out)
	return out.Asks
}

// pressRun starts the script of project as a button of the owner does, with the deck call of method and form.
func pressRun(e *harness.Env, project, method string, form map[string]any) int64 {
	e.T.Helper()
	raw, _ := json.Marshal(form)
	return e.Start(project, "main", map[string]any{"method": method, "form": string(raw)})
}

// TestTheOwnersPressAnswersTheCallItsRunWaitsFor: a call a run of the owner's button waits to make comes back to
// the button with what it was and what it becomes; yes there applies it and nothing waits in the cockpit.
func TestTheOwnersPressAnswersTheCallItsRunWaitsFor(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "gemma", "kind": "text", "call_usd": 0.02}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}, nil)

	run := pressRun(e, "picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	asks := pressAsks(e, run)
	if len(asks) != 1 || asks[0].Kind != "call" || asks[0].What != "Assign models" || asks[0].Where != "text of films: openrouter/gemma → openrouter/qwen" {
		t.Fatalf("the button gets the call its run waits for, before and after: %+v", asks)
	}
	if got := pressAsks(e, e.Start("picker", "main", map[string]any{"n": asks[0].ID})); len(got) != 1 || got[0].ID != asks[0].ID {
		t.Fatalf("a run that names the ask it waits for gives the same ask to answer, not a copy: %+v", got)
	}
	if code, out := e.Press(asks[0].Button("allow")); code != 200 {
		t.Fatalf("the button that allows comes with the ask: %d %s", code, out)
	}
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen"}) {
		t.Fatalf("yes at the button applies the call: %v", got)
	}
	var left []struct{ Kind string }
	e.Must("deck.asks_list", nil, &left)
	if len(left) != 0 {
		t.Fatalf("nothing waits in the cockpit after the yes at the button: %+v", left)
	}

	if got := pressAsks(e, pressRun(e, "picker", "deck.models_list", map[string]any{})); len(got) != 0 {
		t.Fatalf("a run that waits for nothing gives the button nothing once it ends: %+v", got)
	}
	add := pressRun(e, "picker", "deck.model_set", map[string]any{"connection": "openrouter", "model": "llama", "kind": "text"})
	if got := pressAsks(e, add); len(got) != 1 || got[0].Where != "openrouter/llama → kind text" {
		t.Fatalf("a model to add says what it sets: %+v", got)
	}
	if code, out := e.Press(pressAsks(e, add)[0].Button("deny")); code != 200 {
		t.Fatalf("the button that denies comes with the ask: %d %s", code, out)
	}
	two := e.Start("picker", "main", map[string]any{"method": "many", "form": string(harness.MustJSON([]map[string]any{
		{"method": "deck.model_set", "form": map[string]any{"connection": "openrouter", "model": "mistral", "kind": "text", "free": true}},
		{"method": "deck.assignment_set", "form": map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}}}))})
	twoAsks := pressAsks(e, two)
	if len(twoAsks) != 2 || twoAsks[0].Where != "openrouter/mistral → free true, kind text" {
		t.Fatalf("a run that waits for two calls gives the button both: %+v", twoAsks)
	}

	var try struct{ Process int64 }
	e.Must("deck.command_try", map[string]any{"command": "picker.main", "live": true, "input": string(harness.MustJSON(map[string]any{
		"method": "deck.model_set", "form": string(harness.MustJSON(map[string]any{"connection": "openrouter", "model": "phi", "kind": "text"}))}))}, &try)
	if p := e.WaitState(try.Process, "done", "error"); !strings.Contains(string(p.Result), "trial") || len(pressAsks(e, try.Process)) != 0 {
		t.Fatalf("a trial does not propose a model: %s", p.Result)
	}

	e.Project("other", harness.ScriptManifest("main", "", ""))
	e.SaveScript("other", "scripts/main.py", harness.PressScript)
	theirs := twoAsks[0].ID
	if got := pressAsks(e, e.Start("other", "main", map[string]any{"n": theirs})); len(got) != 0 {
		t.Fatalf("a run names no ask of another project to the button: %+v", got)
	}
	if code, out := e.Call("deck.process_asks_list", map[string]any{"process": 99999}); code != 404 || !strings.Contains(string(out), "no process") {
		t.Fatalf("no asks of a process that is not there: %d %s", code, out)
	}
}

// TestAnAskMadeBeforeTheUpdateIsAnsweredAfter: a call of a script that waits for the owner in an ask of the earlier
// format, which kept a copy of its caller, is made after the update as that script, derived again from its process.
func TestAnAskMadeBeforeTheUpdateIsAnsweredAfter(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)
	run := pressRun(e, "picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	asks := pressAsks(e, run)
	if len(asks) != 1 {
		t.Fatalf("the run waits for its call: %+v", asks)
	}
	old := `{"kind": "agent", "workspace": 1, "project": %d, "process": %d}`
	var project int64
	// The project of the run, which no read gives by the id of a process.
	e.SQLRow(`SELECT project_id FROM process WHERE id = ?`, run).Scan(&project)
	// The base before the migration that raises such asks, which deck shows nowhere.
	e.Rewind(98)
	// The rows as deck v0.3.1 left them when it stopped for the update; a deck that still runs would settle the ask.
	e.Stop()
	base := harness.OpenBase(t, deckhome.Layout(e.Home).DB())
	for _, q := range []string{
		// The ask: a copy of its caller, a script as a bare agent, under "caller".
		`UPDATE ask SET payload = json_remove(json_set(payload, '$.caller', json(?)), '$.who') WHERE id = ?`,
		// Its line in the journal, with the same copy.
		`UPDATE tool_call SET caller = ? WHERE ask_id = ?`,
	} {
		if _, err := base.Exec(q, fmt.Sprintf(old, project, run), asks[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	var payload string
	if err := base.QueryRow(`SELECT payload FROM ask WHERE id = ?`, asks[0].ID).Scan(&payload); err != nil || !strings.Contains(payload, `"caller":`) || strings.Contains(payload, `"who":`) {
		t.Fatalf("the ask is of the earlier format: %s %v", payload, err)
	}
	base.Close()

	e2 := e.Restart()
	if code, out := e2.Call("deck.ask_answer", map[string]any{"ask": asks[0].ID, "answer": "allow"}); code != 200 {
		var state, answer, at, pstate, perr string
		// The ask's row and the state of its process, which say which side closed the ask.
		e2.SQLRow(`SELECT a.state, a.answer, coalesce(a.answered_at, a.delivered_at, ''), p.state, p.error FROM ask a
			JOIN process p ON p.id = a.process_id WHERE a.id = ?`, asks[0].ID).Scan(&state, &answer, &at, &pstate, &perr)
		t.Fatalf("deck.ask_answer: %d %s; the ask %s %q at %q, its process %s %q", code, out, state, answer, at, pstate, perr)
	}
	e2.Until("the call made", func() bool { return slices.Equal(e2.Assigned("films", "text"), []string{"openrouter/qwen"}) })
	var waited, made string
	// The actors of the journal's lines of the call, waiting and made.
	e2.SQLRow(`SELECT actor FROM tool_call WHERE ask_id = ? AND outcome = 'waiting'`, asks[0].ID).Scan(&waited)
	// The actor of the line of the call made.
	e2.SQLRow(`SELECT actor FROM tool_call WHERE tool = 'deck.assignment_set' AND outcome = 'done' ORDER BY id DESC`).Scan(&made)
	if want := fmt.Sprintf("script:%d", run); waited != want || made != want {
		t.Fatalf("the call waited and is made as the script it came from: waited as %q, made as %q", waited, made)
	}
}

// TestAYesToTheCallOfATokenRevokedMeanwhileMakesNothing: the caller of a call that waited is derived at the yes, so a
// token the owner revoked meanwhile makes nothing, and the journal says the call was refused.
func TestAYesToTheCallOfATokenRevokedMeanwhileMakesNothing(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "sent"}`) })
	e := harness.New(t)
	e.Project("notes", strings.NewReplacer(`"commands": [`, `"commands": [{"name": "send", "title": "Send out", "description": "Sends a note out.",
    "input": {"type": "object", "properties": {"id": {"type": "string"}, "text": {"type": "string"}}, "required": ["id", "text"]},
    "executor": {"type": "tool", "tool": "post"}}, `, `"what": ["post"]`, `"what": ["post", "send"]`).Replace(harness.PostManifest(svc.URL, "")))
	e.Secret("notes", "svc", "s3cret")
	id, tok := e.Token("shortcuts", "notes.*")
	if code, out := e.As(tok).Call("notes.send", map[string]any{"id": "a", "text": "hi"}); code != 200 || !strings.Contains(string(out), "waiting") {
		t.Fatalf("the token's call waits for the owner: %d %s", code, out)
	}
	a := e.WaitAsk()
	e.Must("deck.token_revoke", map[string]any{"token": id}, nil)
	_, _ = e.Call("deck.ask_answer", map[string]any{"ask": a.ID, "answer": "allow"})
	if n := len(svc.Requests()); n != 0 {
		t.Fatalf("a revoked token's call is not made: %d requests", n)
	}
	refused := false
	for _, r := range e.Journal() {
		refused = refused || r.Actor == fmt.Sprintf("token:%d", id) && r.Tool == "notes.send" && r.Outcome == "rejected"
	}
	if !refused {
		t.Fatalf("the journal says the call was refused: %+v", e.Journal())
	}
}

// TestEachRequestKeepsItsDiffApart: one work's saves of two documents of a module are one card whose text holds no diff,
// each diff apart under its details, on Today too. spec: SCR-023, GATE-018
func TestEachRequestKeepsItsDiffApart(t *testing.T) {
	t.Parallel()
	page := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><body><p>Work on the new list.</p></body></html>`)
	})
	saved := make(chan []string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/a"})
		first, _ := c.Tool(ctx, "document_save", map[string]any{"name": "prompt.md", "text": "Work on the new list."})
		second, _ := c.Tool(ctx, "document_save", map[string]any{"name": "brief.md", "text": "Keep the list short."})
		saved <- []string{first, second}
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	e.Project("jobs", harness.Manifest(`{"writes": ["prompt.md", "brief.md"],
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads the pages it works from"}],
  "commands": [`+harness.AgentCommand("save", "")+`]}`))
	for name, text := range map[string]string{"prompt.md": "Work.", "brief.md": "Be brief."} {
		e.Must("deck.document_save", map[string]any{"project": "jobs", "name": name, "kind": "prompt", "text": text}, nil)
	}
	e.Start("jobs", "save", nil)
	select {
	case out := <-saved:
		if !strings.Contains(out[0], `"waiting"`) || !strings.Contains(out[1], `"waiting"`) {
			t.Fatalf("a marked turn's saves of its prompts wait for the owner: %v", out)
		}
	case <-time.After(harness.Within(time.Minute)):
		t.Fatal("the agent saves")
	}
	diffs := []string{"+ Work on the new list.", "+ Keep the list short."}
	var rows []struct {
		Text, Change, Diff, Details string
		Count                       int
	}
	e.Must("deck.asks_list", nil, &rows)
	if len(rows) != 1 || rows[0].Count != 2 {
		t.Fatalf("the two saves of one work to one module are one request: %+v", rows)
	}
	r := rows[0]
	if strings.Contains(r.Text+r.Change, diffs[0]) || strings.Contains(r.Text+r.Change, diffs[1]) || !strings.Contains(r.Diff, diffs[0]) ||
		strings.Contains(r.Diff, diffs[1]) {
		t.Fatalf("a request's text holds no diff, its diff field holds its first save's: %+v", r)
	}
	if strings.Count(r.Details, diffs[0]) != 1 || strings.Count(r.Details, diffs[1]) != 1 {
		t.Fatalf("each save's diff is apart under the card's details: %q", r.Details)
	}
	decisions := e.CockpitItems()
	if len(decisions) != 1 {
		t.Fatalf("Today lists the saves of the work as one row: %+v", decisions)
	}
	d := decisions[0]
	if strings.Contains(d.Title+d.Text, diffs[0]) || strings.Contains(d.Title+d.Text, diffs[1]) || !strings.Contains(d.Details, diffs[0]) ||
		!strings.Contains(d.Details, diffs[1]) {
		t.Fatalf("each diff is under the details of the card, never in a text: %+v", d)
	}
}

// askShape is an ask as every place gives it to its one card.
type askShape struct {
	ID                                          int64
	Process                                     int64
	Headline, Why, Waits, Change, Diff, Details string
	Allow, Deny                                 json.RawMessage
	Actions                                     []struct{ Verb, Label, Role string }
}

// TestOneAskShapeInEveryPlace: one call reads the same in asks_list, at its run's button and in the chat: its words,
// its diff in its details only, its buttons in their order, later last. spec: SCR-036, SCR-023, SCR-034
func TestOneAskShapeInEveryPlace(t *testing.T) {
	t.Parallel()
	page := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><body><p>Work on the new list.</p></body></html>`)
	})
	var turns atomic.Int32
	saved := make(chan string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if turns.Add(1) > 1 {
			return provider.Result{Text: "It saves the prompt from the page it read."}
		}
		c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/a"})
		out, _ := c.Tool(ctx, "document_save", map[string]any{"name": "prompt.md", "text": "Work on the new list."})
		saved <- out
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	e.Project("jobs", harness.Manifest(`{"writes": ["prompt.md"],
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads the pages it works from"}],
  "commands": [`+harness.AgentCommand("save", "")+`]}`))
	e.Must("deck.document_save", map[string]any{"project": "jobs", "name": "prompt.md", "kind": "prompt", "text": "Work."}, nil)
	run := e.Start("jobs", "save", nil)
	select {
	case out := <-saved:
		if !strings.Contains(out, `"waiting"`) {
			t.Fatalf("a marked turn's save waits for the owner: %s", out)
		}
	case <-time.After(harness.Within(time.Minute)):
		t.Fatal("the agent saves")
	}

	var listed []askShape
	e.Must("deck.asks_list", nil, &listed)
	if len(listed) != 1 || listed[0].Process != run {
		t.Fatalf("one call of the run waits for the owner: %+v", listed)
	}
	a := listed[0]
	var pressed struct{ Asks []askShape }
	e.Must("deck.process_asks_list", map[string]any{"process": run}, &pressed)
	var sent struct{ Topic int64 }
	e.Must("deck.chat_send", map[string]any{"text": "Explain this request", "screen": fmt.Sprintf(`{"ask": %d}`, a.ID)}, &sent)
	var chat struct{ Asks []askShape }
	e.Until("the ask in the topic that explains it", func() bool {
		e.Must("deck.chat_turn_get", map[string]any{"topic": fmt.Sprint(sent.Topic)}, &chat)
		return len(chat.Asks) == 1
	})

	diff := "+ Work on the new list."
	verbs := func(x askShape) string {
		var vs []string
		for _, b := range x.Actions {
			// The topic that explains an ask offers no Explain of it.
			if b.Verb == "" && b.Label == "Explain" {
				continue
			}
			vs = append(vs, b.Verb+":"+b.Label)
		}
		return strings.Join(vs, ", ")
	}
	if a.Headline == "" || a.Why == "" || !strings.Contains(a.Details, diff) || strings.Contains(a.Headline+a.Why+a.Waits+a.Change, diff) {
		t.Fatalf("the ask leads with its words and keeps its diff under its details only: %+v", a)
	}
	if n := len(a.Actions); n < 3 || a.Actions[0].Verb != "allow" || a.Actions[n-1].Verb != "later" || a.Actions[n-1].Label != "Later" ||
		a.Actions[n-1].Role != "aside" || slices.ContainsFunc(a.Actions, func(b struct{ Verb, Label, Role string }) bool { return b.Label == "" }) {
		t.Fatalf("every button comes in its order with its final label, later last: %s", verbs(a))
	}
	for place, got := range map[string][]askShape{"at the button of its run": pressed.Asks, "in the chat": chat.Asks} {
		if len(got) != 1 {
			t.Fatalf("the ask %s: %+v", place, got)
		}
		g := got[0]
		if g.ID != a.ID || g.Headline != a.Headline || g.Why != a.Why || g.Details != a.Details || verbs(g) != verbs(a) {
			t.Fatalf("the ask %s reads as asks_list gives it:\n%+v\n%+v", place, g, a)
		}
		if g.Allow != nil || g.Deny != nil {
			t.Fatalf("the ask %s has no buttons apart from its actions: %+v", place, g)
		}
	}
	if a.Allow != nil || a.Deny != nil {
		t.Fatalf("what waits has no buttons apart from its actions: %+v", a)
	}
}
