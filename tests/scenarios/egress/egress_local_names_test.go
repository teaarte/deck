package egress

import (
	"net/http"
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
