package egress

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"deck2/tests/harness"
)

// loginManifest is a module whose login tool posts the login and password of the secret svc, and whose stats tool
// signs with the token of its answer; auth is the stats tool's auth.
func loginManifest(url, auth string) string {
	return harness.Manifest(fmt.Sprintf(`{"commands": [{"name": "report", "title": "Report", "description": "Reads stats.",
    "result": {"type": "object"}, "executor": {"type": "script", "script": "main"}}],
  "scripts": [{"name": "main", "file": "scripts/main.py", "runtime": "python"}],
  "tools": {"http": [
    {"name": "login", "description": "Signs in", "method": "POST", "url": "%[1]s/auth",
     "body": {"identity": "$secret.svc.login", "password": "$secret.svc.password"}},
    {"name": "stats", "description": "Reads stats", "method": "GET", "url": "%[1]s/stats", "auth": %[2]s}]}}`, url, auth))
}

// TestALoginToolsTokenSignsAnotherTool: deck signs a tool by the token its login tool answers, which no script, log or
// journal holds, and signs in once more on a 401.
func TestALoginToolsTokenSignsAnotherTool(t *testing.T) {
	t.Parallel()
	const login, password = "owner@example.test", "pa55-w0rd-of-owner"
	var mu sync.Mutex
	logins, current, refuseAll := 0, "", false
	var seen []string
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/auth":
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b["identity"] != login || b["password"] != password {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			logins++
			current = fmt.Sprintf("tok-%d-0123456789abcdef", logins)
			harness.JsonReply(w, fmt.Sprintf(`{"token": %q, "record": {"email": %q}}`, current, login))
		case "/stats":
			got := r.Header.Get("Authorization")
			seen = append(seen, got)
			if tok, ok := strings.CutPrefix(got, "Bearer "); refuseAll || !ok || tok != current {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			harness.JsonReply(w, fmt.Sprintf(`{"cpu": 42, "echo": %q}`, got))
		}
	})
	e := harness.New(t)
	e.Project("acct", harness.Declared(loginManifest(svc.URL, `{"type": "login", "tool": "login", "token": "token"}`)))
	e.Grant("acct", "send", "stats")
	creds, _ := json.Marshal(map[string]string{"login": login, "password": password})
	e.Secret("acct", "svc", string(creds))
	e.SaveScript("acct", "scripts/main.py", `import json, os, sys, urllib.request
req = urllib.request.Request(os.environ["DECK_URL"] + "/commands/acct.stats", data=b"{}",
    headers={"Authorization": "Bearer " + os.environ["DECK_TOKEN"], "Content-Type": "application/json"})
with urllib.request.urlopen(req, timeout=60) as r:
    out = r.read().decode()
print("answer: " + out, file=sys.stderr)
print(json.dumps({"answer": json.loads(out)}))
`)

	id := e.Start("acct", "report", nil)
	pr := e.WaitState(id, "done", "error")
	mu.Lock()
	token, first := current, append([]string(nil), seen...)
	mu.Unlock()
	if pr.State != "done" || !strings.Contains(string(pr.Result), `"cpu":42`) && !strings.Contains(string(pr.Result), `"cpu": 42`) {
		t.Fatalf("the script reads the stats the signed tool brings: %+v", pr)
	}
	if len(first) != 1 || !strings.HasPrefix(first[0], "Bearer ") || strings.TrimPrefix(first[0], "Bearer ") != token || logins != 1 {
		t.Fatalf("the service gets Authorization: Bearer <token> after one sign-in: %v (%d sign-ins)", first, logins)
	}
	logged, _ := json.Marshal(e.Log(id))
	leaks := func(s string) bool {
		return strings.Contains(s, token) || strings.Contains(s, password) || strings.Contains(s, "tok-1")
	}
	if leaks(string(pr.Result)) || leaks(string(logged)) || leaks(e.Calls(id)) || !strings.Contains(string(pr.Result), "[secret]") {
		t.Fatalf("neither the script's answer, its log nor the journal holds the token or the password:\n%s\n%s\n%s", pr.Result, logged, e.Calls(id))
	}
	if code, out := e.Call("acct.login", map[string]any{}); code != 404 || leaks(string(out)) {
		t.Fatalf("the login tool is no command of the module: %d %s", code, out)
	}
	var listed []map[string]any
	e.Must("deck.secrets_list", map[string]any{"project": "acct"}, &listed)
	if b, _ := json.Marshal(listed); leaks(string(b)) {
		t.Fatalf("the list of secrets holds no token: %s", b)
	}
	if kept, _ := e.App.Secrets.Read(1, "acct", "login_token"); kept != token {
		t.Fatalf("deck keeps the token as a secret of the module: %q", kept)
	}

	mu.Lock()
	current = "rotated-by-the-service"
	mu.Unlock()
	if code, out := e.Call("acct.stats", map[string]any{}); code != 200 || leaks(string(out)) {
		t.Fatalf("a refused token gets one more sign-in and the call goes through: %d %s", code, out)
	}
	mu.Lock()
	if logins != 2 {
		t.Fatalf("a 401 makes deck sign in once more: %d sign-ins", logins)
	}
	refuseAll, seen = true, nil
	mu.Unlock()
	code, out := e.Call("acct.stats", map[string]any{})
	mu.Lock()
	tries, n := len(seen), logins
	mu.Unlock()
	if code == 200 || !strings.Contains(string(out), "sign-in of the login tool acct.login") || tries != 2 || n != 3 || leaks(string(out)) {
		t.Fatalf("a second 401 fails the call as a sign-in to redo, after one more sign-in: %d %s (%d calls, %d sign-ins)", code, out, tries, n)
	}
	e.WaitHealth("tool:acct.stats", "needs_login")

	for _, bad := range []struct{ auth, says string }{
		{`{"type": "login", "tool": "nope", "token": "token"}`, `"nope" is not an HTTP tool of this module`},
		{`{"type": "login", "tool": "login", "token": ""}`, "name in token the field"},
	} {
		code, out := e.Call("deck.project_create", map[string]any{"name": "bad", "manifest": loginManifest(svc.URL, bad.auth)})
		if code != 422 || !strings.Contains(string(out), bad.says) {
			t.Fatalf("a login auth %s is refused on save with the reason: %d %s", bad.auth, code, out)
		}
	}
}

// TestALoginToolIsAskedForAsTheToolItSigns: a tool signed by a POST login sends in the owner's name, so the owner is
// asked for it; a changed login asks again, and a module that declares less is refused on save.
func TestALoginToolIsAskedForAsTheToolItSigns(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	logins := map[string]int{}
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/auth", "/elsewhere":
			logins[r.URL.Path]++
			harness.JsonReply(w, `{"token": "tok-0123456789abcdef"}`)
		case "/stats":
			harness.JsonReply(w, `{"cpu": 42}`)
		}
	})
	signins := func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return logins[path]
	}
	e := harness.New(t)
	_, tok := e.Token("terminal", "deck.*", "acct.*")
	m := harness.Declared(loginManifest(svc.URL, `{"type": "login", "tool": "login", "token": "token"}`))
	e.Project("acct", m)
	e.Secret("acct", "svc", `{"login": "owner@example.test", "password": "pa55-w0rd-of-owner"}`)
	stats := func() int64 {
		code, out := e.As(tok).Call("acct.stats", map[string]any{})
		var w struct{ Waiting int64 }
		_ = json.Unmarshal(out, &w)
		if code != 200 {
			t.Fatalf("acct.stats: %d %s", code, out)
		}
		return w.Waiting
	}
	ask := stats()
	if ask == 0 || signins("/auth") != 0 {
		t.Fatalf("the first call asks the owner before the login posts the password: ask %d, %d sign-ins", ask, signins("/auth"))
	}
	e.Must("deck.ask_answer", map[string]any{"ask": ask, "answer": "allow_always"}, nil)
	if signins("/auth") != 1 {
		t.Fatalf("allowing signs in and makes the call: %d sign-ins", signins("/auth"))
	}
	if ask := stats(); ask != 0 {
		t.Fatalf("always lets the same call through: ask %d", ask)
	}
	moved := strings.Replace(m, svc.URL+"/auth", svc.URL+"/elsewhere", 1)
	if code, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "acct", "manifest": moved}); code != 200 || strings.Contains(string(out), "waiting") {
		t.Fatalf("a change of the login saves at once: %d %s", code, out)
	}
	e.Must("deck.secret_delete", map[string]any{"project": "acct", "name": "login_token"}, nil)
	if ask := stats(); ask == 0 || signins("/elsewhere") != 0 {
		t.Fatalf("a changed login URL asks again, as always held to the login it was given to: ask %d, %d sign-ins", ask, signins("/elsewhere"))
	}

	less := strings.Replace(loginManifest(svc.URL, `{"type": "login", "tool": "login", "token": "token"}`), `"tools": {`,
		`"rights": [{"right": "data", "what": ["stats"], "why": "reads stats"}], "tools": {`, 1)
	code, out := e.Call("deck.project_create", map[string]any{"name": "less", "manifest": less})
	if code != 422 || !strings.Contains(string(out), `http tool "stats": it needs the right send on stats`) {
		t.Fatalf("a module that declares less than its login sends is refused on save: %d %s", code, out)
	}
}
