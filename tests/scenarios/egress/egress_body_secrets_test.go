package egress

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

var savedFile = regexp.MustCompile(`"file":\s*"([^"]+)"`)

// TestASecretAndItsFieldGoIntoAToolsBody: a JSON body names the fields of a secret that holds a login and a password;
// deck sends them and cuts them out of every answer, saved file and error, and refuses a binary answer holding one.
func TestASecretAndItsFieldGoIntoAToolsBody(t *testing.T) {
	t.Parallel()
	const login, password = "owner@example.test", `pa ss/w"rd&1+x=`
	var mu sync.Mutex
	var sent []map[string]string
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		sent = append(sent, b)
		mu.Unlock()
		pw := b["password"]
		switch r.URL.Path {
		case "/json":
			out, _ := json.Marshal(b)
			harness.JsonReply(w, string(out))
		case "/form":
			w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
			fmt.Fprint(w, url.Values{"login": {b["login"]}, "password": {pw}}.Encode())
		case "/xml":
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprintf(w, "<echo><login>%s</login><password>%s</password></echo>", b["login"], pw)
		case "/b64":
			harness.JsonReply(w, fmt.Sprintf(`{"token": %q}`, base64.StdEncoding.EncodeToString([]byte(pw))))
		case "/png":
			w.Header().Set("Content-Type", "image/png")
			fmt.Fprint(w, "\x89PNG\r\n\x1a\n"+strings.Repeat("\x00", 40000)+pw+"\x00IEND")
		case "/bin":
			w.Header().Set("Content-Type", "application/octet-stream")
			fmt.Fprint(w, "head "+b["login"]+" tail")
		default:
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, "bad login "+b["login"]+" with "+pw)
		}
	})
	paths := []string{"json", "form", "xml", "b64", "png", "bin", "fail"}
	var outs = map[string]string{}
	var kept = map[string]string{}
	var leftover []string
	turn := 0
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		results := filepath.Join(c.Req.Cwd, "..", "results")
		mu.Lock()
		if turn == len(paths) {
			mu.Unlock()
			return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
		}
		p := paths[turn]
		turn++
		mu.Unlock()
		out, _ := c.Tool(ctx, "acct__login", map[string]any{"path": p})
		mu.Lock()
		defer mu.Unlock()
		outs[p] = out
		if m := savedFile.FindStringSubmatch(out); m != nil {
			b, _ := os.ReadFile(filepath.Join(results, m[1]))
			kept[p] = string(b)
		}
		entries, _ := os.ReadDir(results)
		for _, d := range entries {
			leftover = append(leftover, d.Name())
		}
		return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
	}))
	m := harness.Manifest(fmt.Sprintf(`{"commands": [{"name": "work", "title": "Work", "description": "Signs in.",
    "result": {"type": "object"}, "executor": {"type": "agent", "prompt": "Sign in."}}],
  "tools": {"http": [{"name": "login", "description": "Signs in", "method": "POST", "url": "%s/{path}", "right": "data",
    "body": {"login": "$secret.svc.login", "password": "$secret.svc.password", "path": "{path}"},
    "input": {"type": "object", "properties": {"path": {"type": "string"}}, "required": ["path"]}}]}}`, svc.URL))
	p := e.Project("acct", harness.Declared(m))
	e.Grant("acct", "data", "login")
	creds, _ := json.Marshal(map[string]string{"login": login, "password": password})
	e.Secret("acct", "svc", string(creds))
	var listed []map[string]any
	e.Must("deck.secrets_list", map[string]any{"project": "acct"}, &listed)
	if len(listed) != 2 || listed[0]["set"] != true || listed[1]["set"] != true {
		t.Fatalf("the fields a manifest names are set by the secret that holds them: %v", listed)
	}
	// A turn that read the service's answer calls again only by the owner's yes: each call is a run of its own.
	var ids []int64
	for range paths {
		id := e.Run(p, "work")
		if pr := e.WaitState(id, "done", "error"); pr.State != "done" {
			t.Fatalf("a run of one call ends: %+v", pr)
		}
		ids = append(ids, id)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sent) != len(paths) || sent[0]["login"] != login || sent[0]["password"] != password || sent[0]["path"] != "json" {
		t.Fatalf("the service gets the login and password the secret holds: %v", sent)
	}
	forms := []string{password, url.QueryEscape(password), base64.StdEncoding.EncodeToString([]byte(password))[:20], login}
	leaks := func(s string) bool {
		for _, f := range forms {
			if strings.Contains(s, f) || strings.Contains(s, strings.ReplaceAll(f, `"`, `\"`)) {
				return true
			}
		}
		return false
	}
	if o := outs["json"]; leaks(o) || !strings.Contains(o, "[secret]") {
		t.Fatalf("a JSON echo reaches the agent without the secret: %s", o)
	}
	for _, f := range []string{"form", "xml"} {
		if k := kept[f]; k == "" || leaks(k) || !strings.Contains(k, "[secret]") {
			t.Fatalf("a %s echo saved as a file is cut of the secret: %q (%s)", f, k, outs[f])
		}
	}
	if o := outs["b64"]; leaks(o) || !strings.Contains(o, "[secret]") {
		t.Fatalf("an echo in base64 is cut too: %s", o)
	}
	for _, f := range []string{"png", "bin"} {
		if o := outs[f]; !strings.Contains(o, "holds a secret of the call") || kept[f] != "" || leaks(o) {
			t.Fatalf("a binary answer holding a secret is refused with the reason: %s", o)
		}
	}
	if len(leftover) != 2 {
		t.Fatalf("only the two textual answers are kept as files: %v", leftover)
	}
	if o := outs["fail"]; !strings.Contains(o, "500") || leaks(o) {
		t.Fatalf("the error of a 500 keeps the secret out: %s", o)
	}
	var hs []map[string]any
	e.Must("deck.health_list", nil, &hs)
	for _, id := range ids {
		logged, _ := json.Marshal(e.Log(id))
		if j := e.Calls(id); leaks(j) || leaks(string(logged)) || leaks(fmt.Sprint(hs)) {
			t.Fatalf("neither the journal, the process log nor health holds the secret:\n%s\n%s", j, logged)
		}
	}

	mu.Unlock()
	e.Secret("acct", "svc.login", "whole-name")
	e.Must("acct.login", map[string]any{"path": "json"}, nil)
	mu.Lock()
	if last := sent[len(sent)-1]; last["login"] != "whole-name" || last["password"] != password {
		t.Fatalf("a secret of the whole name wins over the field: %v", last)
	}

	for _, bad := range []string{
		fmt.Sprintf(`"url": "%s/x?k=$secret.svc.login"`, svc.URL),
		fmt.Sprintf(`"url": "%s/x", "body": {"multipart": {"p": "$secret.svc.password"}}`, svc.URL),
	} {
		code, out := e.Call("deck.project_create", map[string]any{"name": "bad", "manifest": harness.Manifest(`{"tools": {"http": [{"name": "t",
      "description": "d", "method": "POST", ` + bad + `}]}}`)})
		if code != 422 || !strings.Contains(string(out), "$secret") {
			t.Fatalf("a secret in a URL or a multipart body is refused on save: %d %s", code, out)
		}
	}
}
