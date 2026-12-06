package egress

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"deck2/internal/egress"
	"deck2/tests/harness"
)

// TestAGrantOfALocalNameSaysItLeadsIntoTheLocalNetwork: the start request shows a name's addresses and says a LAN one;
// always keeps the grant local only then, and a name whose side changed since the card is refused and asked again.
func TestAGrantOfALocalNameSaysItLeadsIntoTheLocalNetwork(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	page := func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("ok")) }
	lan := harness.NewService(t, page, harness.Private())
	pub := harness.NewService(t, page)
	egress.AsLocal(t, "nas.test", lan.Listener.Addr().String())
	egress.AsLocal(t, "web.local-names.test", pub.Listener.Addr().String())
	egress.AsLocal(t, "moves.local-names.test", pub.Listener.Addr().String())

	start := func(project, host string) harness.Ask {
		t.Helper()
		var p struct{ ID int64 }
		e.Must("deck.project_create", map[string]any{"name": project, "manifest": harness.ScriptManifest("collect", "",
			`, "rights": [{"right": "network", "what": ["`+host+`"], "why": "reads it"}]`)}, &p)
		e.Names[p.ID] = project
		e.SaveScript(project, "scripts/main.py", "print('{}')\n")
		e.Must("deck.right_set", map[string]any{"project": project, "right": "network", "subject": host, "answer": "revoke"}, nil)
		id := e.Run(p.ID, "collect")
		var got harness.Ask
		e.Until("the start request of "+project, func() bool {
			for _, a := range e.Asks() {
				if a.Process == id && strings.Contains(a.Text, "wants to start") {
					got = a
					return true
				}
			}
			return false
		})
		return got
	}
	local := func(subject string) int {
		var n int
		// Whether a grant is local deck shows nowhere but in the words of its row.
		e.SQLRow(`SELECT local FROM right_grant WHERE subject = ? AND answer = 'always'`, subject).Scan(&n)
		return n
	}

	a := start("nasreader", "nas.test:8080")
	if !strings.Contains(a.Text, "nas.test:8080 (127.0.0.1)") || !strings.Contains(a.Text, "on your local network") {
		t.Fatalf("the card shows the address the name resolves to and says the local network: %q", a.Text)
	}
	e.Answer(a.ID, "allow_always")
	if local("nas.test:8080") != 1 {
		t.Fatal("the owner's always to a name of a LAN address keeps the grant local")
	}
	e.Must("deck.right_set", map[string]any{"project": "nasreader", "right": "network", "subject": "nas.test:8080", "answer": "always"}, nil)
	if local("nas.test:8080") != 1 {
		t.Fatal("an always again on the Rights screen keeps the grant local")
	}

	a = start("webreader", "web.local-names.test:8080")
	if !strings.Contains(a.Text, "(127.0.0.1)") || strings.Contains(a.Text, "local network") {
		t.Fatalf("the card of a public name shows its address and no local network: %q", a.Text)
	}
	e.Answer(a.ID, "allow_always")
	if local("web.local-names.test:8080") != 0 {
		t.Fatal("a name of a public address is granted not local")
	}

	a = start("mover", "moves.local-names.test:8080")
	if strings.Contains(a.Text, "local network") {
		t.Fatalf("the name is public when the card is drawn: %q", a.Text)
	}
	egress.AsLocal(t, "moves.local-names.test", lan.Listener.Addr().String())
	code, out := e.Call("deck.ask_answer", map[string]any{"ask": a.ID, "answer": "allow_always"})
	if code < 400 || !strings.Contains(string(out), "drew request") {
		t.Fatalf("an always to a name that turned local since the card is refused: %d %s", code, out)
	}
	var n int
	// A grant kept by mistake would show only as a row with no local words, so the table is read.
	e.SQLRow(`SELECT count(*) FROM right_grant WHERE subject = 'moves.local-names.test:8080'`).Scan(&n)
	if n != 0 {
		t.Fatal("a refused always keeps no grant")
	}
	again := false
	for _, x := range e.Asks() {
		again = again || x.ID == a.ID && strings.Contains(x.Text, "on your local network")
	}
	if !again {
		t.Fatalf("the owner is asked again with a card of where the name leads now: %+v", e.Asks())
	}

	var rows []struct {
		Project string `json:"project"`
		Right   string `json:"right"`
		Says    string `json:"says"`
	}
	e.Must("deck.rights_list", nil, &rows)
	says := map[string]string{}
	for _, r := range rows {
		if r.Right == "network" {
			says[r.Project] = r.Says
		}
	}
	if !strings.Contains(says["nasreader"], "local network") || strings.Contains(says["webreader"], "local network") ||
		strings.Contains(says["mover"], "local network") {
		t.Fatalf("the Rights row says the local network only of the name granted local: %v", says)
	}
}

// TestAGrantedLocalNameReachesItsService: a name granted as one of the local network reaches its LAN service from an
// HTTP tool and a script's box; its subdomain, a module that holds it not local and a script on a node do not.
func TestAGrantedLocalNameReachesItsService(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	lan := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("nas ok")) }, harness.Private())
	_, port, _ := net.SplitHostPort(lan.Listener.Addr().String())
	egress.AsLocal(t, "nas.reach.test", lan.Listener.Addr().String())
	egress.AsLocal(t, "sub.nas.reach.test", lan.Listener.Addr().String())
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	n := e.PairNode("Mac")
	n.RunScripts()
	n.Allow(data)
	n.Start()
	e.Until("the node to connect", func() bool { return e.App.Nodes.State(n.Joined.Device).Online })

	manifest := harness.ScriptManifest("collect", "", fmt.Sprintf(`, "tools": {"http": [{"name": "page", "description": "Reads the NAS.",
  "method": "GET", "url": "http://nas.reach.test:%s/page", "input": {"type": "object", "properties": {}}}]},
  "rights": [{"right": "network", "what": ["nas.reach.test"], "why": "reads it"}]`, port))
	script := harness.PythonLib + fmt.Sprintf(`
print(json.dumps({"name": fetch("http://nas.reach.test:%[1]s/"), "sub": fetch("http://sub.nas.reach.test:%[1]s/")}))
`, port)
	type reached struct{ Name, Sub any }
	// module is a module of the manifest; local grants its network by the owner's always to the start request.
	module := func(project string, local bool, before func()) reached {
		t.Helper()
		e.Project(project, manifest)
		e.SaveScript(project, "scripts/main.py", script)
		answer := "always"
		if local {
			answer = "revoke"
		}
		e.Must("deck.right_set", map[string]any{"project": project, "right": "network", "subject": "nas.reach.test", "answer": answer}, nil)
		if before != nil {
			before()
		}
		id := e.Start(project, "collect", nil)
		if local {
			var ask harness.Ask
			e.Until("the start request of "+project, func() bool {
				for _, a := range e.Asks() {
					if a.Process == id && strings.Contains(a.Text, "on your local network") {
						ask = a
						return true
					}
				}
				return false
			})
			e.Answer(ask.ID, "allow_always")
		}
		p := e.WaitState(id, "done", "error")
		var got reached
		_ = json.Unmarshal(p.Result, &got)
		return got
	}

	if got := module("nasreader", true, nil); got.Name != float64(200) || got.Sub != float64(403) {
		t.Fatalf("a script reaches the granted local name and not its subdomain: %+v", got)
	}
	if code, out := e.Call("nasreader.page", map[string]any{}); code != 200 || !strings.Contains(string(out), "nas ok") {
		t.Fatalf("an HTTP tool reaches the granted local name: %d %s", code, out)
	}
	seen := len(lan.Requests())
	if got := module("plain", false, nil); got.Name != float64(403) {
		t.Fatalf("a module that holds the name not local does not reach its LAN address: %+v", got)
	}
	if code, out := e.Call("plain.page", map[string]any{}); code == 200 || strings.Contains(string(out), "nas ok") {
		t.Fatalf("an HTTP tool of a name held not local is refused: %d %s", code, out)
	}
	got := module("nodal", true, func() {
		e.Must("deck.folder_add", map[string]any{"project": "nodal", "path": data, "name": "data", "node": "Mac"}, nil)
	})
	if got.Name != float64(403) || len(lan.Requests()) != seen {
		t.Fatalf("a script on a node is never sent the local names, so its door refuses the name: %+v", got)
	}
}
