package modules

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// freeWriter is a module whose agent asks @text once a turn, on a connection with a free model and a paid one, with
// what the agent's calls answered.
type freeWriter struct {
	*harness.Env
	api   *harness.FakeModels
	mu    sync.Mutex
	said  []string
	wrong []bool
}

const freeWriterManifest = `{"rights": [{"right": "money", "what": ["@text"], "run_usd": 0.05, "why": "writes with a model"}],
  "commands": [{"name": "write", "title": "Write", "description": "Writes.", "executor": {"type": "agent", "prompt": "Write."}}]}`

// newFreeWriter makes the module a draft by a token and enables it with models on @text, the free one first.
func newFreeWriter(t *testing.T, models ...string) *freeWriter {
	w := &freeWriter{api: harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("hi")
		},
	})}
	w.Env = harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, bad := c.Tool(ctx, "model_call", map[string]any{"kind": "text", "prompt": "hi"})
		w.mu.Lock()
		w.said, w.wrong = append(w.said, out), append(w.wrong, bad)
		w.mu.Unlock()
		return provider.Result{Text: "done"}
	}))
	w.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": w.api.URL + "/v1"}, nil)
	w.Must("deck.model_set", map[string]any{"connection": "router", "model": "lite", "kind": "text", "free": true}, nil)
	w.Must("deck.model_set", map[string]any{"connection": "router", "model": "pro", "kind": "text", "call_usd": 0.01}, nil)
	w.assign(models...)
	_, tok := w.Token("terminal", "deck.*")
	if code, out := w.As(tok).Call("deck.project_create", map[string]any{"name": "writer", "manifest": harness.Manifest(freeWriterManifest)}); code != 200 {
		t.Fatalf("project_create: %d %s", code, out)
	}
	w.Must("deck.project_enable", map[string]any{"project": "writer", "revision": w.ProjectRow("writer").Revision}, nil)
	return w
}

func (w *freeWriter) assign(models ...string) {
	w.Must("deck.assignment_set", map[string]any{"role": "text", "models": models}, nil)
}

// write runs one turn of the module and gives what its call of the model answered.
func (w *freeWriter) write() (string, bool) {
	w.T.Helper()
	w.mu.Lock()
	n := len(w.said)
	w.mu.Unlock()
	w.Start("writer", "write", map[string]any{})
	var out string
	var bad bool
	w.Until("the turn called the model", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		if len(w.said) > n {
			out, bad = w.said[n], w.wrong[n]
			return true
		}
		return false
	})
	return out, bad
}

// called counts the calls of the model the service took.
func (w *freeWriter) called() int {
	return len(slices.DeleteFunc(w.api.Calls(), func(c harness.ModelCall) bool { return c.Path != "/v1/chat/completions" }))
}

// grant is deck's answer to the module's money on @text: answer, print and whether a device of the owner gave it.
func (w *freeWriter) grant() (answer, print string, device bool) {
	w.T.Helper()
	// deck shows nowhere a grant's print or the device that gave it.
	w.SQLRow(`SELECT coalesce(max(answer), ''), coalesce(max(print), ''), coalesce(max(device_id IS NOT NULL), 0) FROM right_grant g
	  JOIN project p ON p.id = g.project_id WHERE p.name = 'writer' AND g.name = 'money' AND g.subject = '@text'`).Scan(&answer, &print, &device)
	return answer, print, device
}

// TestMoneyOnFreeModelsIsGrantedByItself: enabling a module whose @text stands only on a free model grants its money
// there by deck, with no passkey, said as free models only; its agent's call goes with no ask.
func TestMoneyOnFreeModelsIsGrantedByItself(t *testing.T) {
	t.Parallel()
	// spec: MDL-041, MOD-014, DMOD-014
	w := newFreeWriter(t, "router/lite")
	if a, p, dev := w.grant(); a != "always" || p != "free" || dev {
		t.Fatalf("enabling grants money on free models by deck, on the print free: %q %q %v", a, p, dev)
	}
	var rows []struct{ Right, Subject, Answer, State string }
	w.Must("deck.rights_list", map[string]any{"project": "writer"}, &rows)
	i := slices.IndexFunc(rows, func(r struct{ Right, Subject, Answer, State string }) bool { return r.Right == "money" })
	if i < 0 || rows[i].Answer != "always" || !strings.HasPrefix(rows[i].State, "free models only") {
		t.Fatalf("the Rights row says free models only: %+v", rows)
	}
	before := w.called()
	if out, bad := w.write(); bad || w.called() != before+1 {
		t.Fatalf("the agent's call of a free model goes: %v %s", bad, out)
	}
	if asks := w.Asks(); len(asks) != 0 {
		t.Fatalf("money on free models asks nothing: %+v", asks)
	}
	var lines []struct{ Tool string }
	w.Must("deck.calls_list", map[string]any{"project": "writer"}, &lines)
	if slices.ContainsFunc(lines, func(l struct{ Tool string }) bool { return l.Tool == "deck.right_set" }) {
		t.Fatalf("enabling grants as its other grants, with no line in the journal: %+v", lines)
	}
}

// TestAPaidModelOnAFreeRoleAsks: a paid model put first on a role granted on free models asks money at the next call;
// after the owner's no nothing is granted by itself again, though the role is free once more.
func TestAPaidModelOnAFreeRoleAsks(t *testing.T) {
	t.Parallel()
	// spec: MDL-041, DGATE-029
	w := newFreeWriter(t, "router/lite")
	w.assign("router/pro", "router/lite")
	before := w.called()
	w.mu.Lock()
	n := len(w.said)
	w.mu.Unlock()
	w.Start("writer", "write", map[string]any{})
	a := w.WaitAsk()
	if w.called() != before || !strings.Contains(a.Headline+a.Text, "@text") {
		t.Fatalf("a call that may reach a paid model waits for the owner: %+v", a)
	}
	w.Answer(a.ID, "deny")
	w.Until("the turn heard the no", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return len(w.said) > n
	})
	if ans, _, _ := w.grant(); ans != "no" {
		t.Fatalf("the owner's no is kept: %q", ans)
	}
	w.assign("router/lite")
	if out, bad := w.write(); !bad || w.called() != before {
		t.Fatalf("after a no a free call is refused, not granted by itself: %v %s", bad, out)
	}
	if ans, p, _ := w.grant(); ans != "no" || p == "free" {
		t.Fatalf("a no stays: %q %q", ans, p)
	}
	if asks := w.Asks(); len(asks) != 0 {
		t.Fatalf("a no is not asked again: %+v", asks)
	}
}

// TestAnEnabledModuleGetsFreeMoneyAtItsCall: a module enabled while its role had a paid model holds no money; once the
// role stands only on free models its agent's call goes, granted by deck with a line of deck's in the journal.
func TestAnEnabledModuleGetsFreeMoneyAtItsCall(t *testing.T) {
	t.Parallel()
	// spec: MDL-041, DGATE-029
	w := newFreeWriter(t, "router/pro")
	if a, _, _ := w.grant(); a != "" {
		t.Fatalf("a role with a paid model is not granted at enabling: %q", a)
	}
	w.assign("router/lite")
	before := w.called()
	if out, bad := w.write(); bad || w.called() != before+1 {
		t.Fatalf("a call of free models only goes: %v %s", bad, out)
	}
	if a, p, dev := w.grant(); a != "always" || p != "free" || dev {
		t.Fatalf("deck granted the money on free models at the call: %q %q %v", a, p, dev)
	}
	type callLine struct {
		Tool, Actor, Need, Subject, Outcome, Params string
		Process                                     int64
	}
	var lines []callLine
	w.Must("deck.calls_list", map[string]any{"project": "writer"}, &lines)
	if !slices.ContainsFunc(lines, func(l callLine) bool {
		return l.Actor == "deck" && l.Tool == "deck.right_set" && l.Need == "money" && l.Subject == "@text" && l.Process != 0 &&
			strings.Contains(l.Params, `"print":"free"`)
	}) {
		t.Fatalf("the grant is a line of deck's in the journal of the call's process: %+v", lines)
	}
	if asks := w.Asks(); len(asks) != 0 {
		t.Fatalf("nothing asked: %+v", asks)
	}
}

// TestExplainingAFreeCallGrantsNothing: call_explain on a call of free models says it goes, yet grants nothing and
// writes no line; only the call made does. spec: MDL-041, DGATE-029
func TestExplainingAFreeCallGrantsNothing(t *testing.T) {
	t.Parallel()
	w := newFreeWriter(t, "router/pro")
	id := w.Start("writer", "write", map[string]any{})
	w.WaitAsk()
	w.assign("router/lite")
	var v struct{ Row, Does string }
	w.Must("deck.call_explain", map[string]any{"command": "deck.model_call", "process": id, "input": `{"kind": "text", "prompt": "hi"}`}, &v)
	if v.Row != "always" || v.Does != "run" {
		t.Fatalf("call_explain says the call of free models goes: %+v", v)
	}
	if a, _, _ := w.grant(); a != "" {
		t.Fatalf("an explained call grants nothing: %q", a)
	}
	var lines []struct{ Tool, Actor string }
	w.Must("deck.calls_list", map[string]any{"project": "writer"}, &lines)
	if slices.ContainsFunc(lines, func(l struct{ Tool, Actor string }) bool { return l.Tool == "deck.right_set" }) {
		t.Fatalf("an explained call writes no line: %+v", lines)
	}
}
