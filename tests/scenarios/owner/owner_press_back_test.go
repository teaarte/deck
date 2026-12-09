package owner

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"deck2/tests/harness"
)

const postTwice = harness.PythonLib + `
calls = [deck("notes.post", {"id": "a", "text": "hi"})[0] for _ in range(2)]
print(json.dumps({"calls": calls}))
`

// TestAPressWhoseCallFailsIsGivenBackForAnotherTry: the call a press names spends the press; when it fails the press
// comes back, so the run's next try of that very call goes without asking. spec: DGATE-009
func TestAPressWhoseCallFailsIsGivenBackForAnotherTry(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		harness.JsonReply(w, `{"ok": true}`)
	})
	e := harness.New(t)
	m := strings.NewReplacer(`"commands": [`, `"commands": [{"name": "apply", "title": "Apply", "description": "Posts the note.",
    "result": {"type": "object"}, "executor": {"type": "script", "script": "apply"}}, `,
		`"tools": {`, `"scripts": [{"name": "apply", "file": "scripts/apply.py", "runtime": "python"}],
  "screens": [{"name": "main", "title": "Notes", "blocks": [{"type": "actions", "title": "Note", "actions": [{"label": "Post", "command": "apply",
    "allows": [{"command": "post", "params": {"id": "a", "text": "hi"}}]}]}]}], "menu": ["main"], "tools": {`).Replace(harness.PostManifest(svc.URL, ""))
	// A press stands for no tool with a key: this post sends none.
	m = strings.Replace(m, `"headers": {"X-Key": "$secret.svc"}, `, "", 1)
	e.Project("notes", m)
	e.SaveScript("notes", "scripts/apply.py", postTwice)

	code, out := e.Press(e.RowAction("notes", "main", "notes.apply", nil))
	var run struct{ Process int64 }
	if code != 200 || json.Unmarshal(out, &run) != nil {
		t.Fatalf("the press starts apply: %d %s", code, out)
	}
	p := e.WaitState(run.Process, "done", "error")
	var res struct{ Calls []int }
	if json.Unmarshal(p.Result, &res) != nil || len(res.Calls) != 2 || res.Calls[0] == 200 || res.Calls[1] != 200 {
		t.Fatalf("the failed call gives the press back and the next try is made: %+v %s", p, p.Result)
	}
	if n := len(svc.Requests()); n != 2 {
		t.Fatalf("both tries reached the service: %d", n)
	}
	var asks []harness.Ask
	e.Must("deck.asks_list", nil, &asks)
	if len(asks) != 0 {
		t.Fatalf("no try waits for the owner: %+v", asks)
	}
}
