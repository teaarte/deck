package egress

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"deck2/internal/egress"
	"deck2/tests/harness"
)

// startAsk waits for the request of the start of process id that shows the address its name leads to.
func startAsk(e *harness.Env, id int64, address string) harness.Ask {
	e.T.Helper()
	var got harness.Ask
	e.Until("the start request of the local name", func() bool {
		for _, a := range e.Asks() {
			if a.Process == id && strings.Contains(a.Text, "("+address+")") {
				got = a
				return true
			}
		}
		return false
	})
	return got
}

// TestALocalGrantHoldsItsAddresses: a name granted at enabling reaches its LAN address only by an always to a request
// that showed it; the grant keeps it, and the name moved elsewhere asks again and is refused there. spec: EXT-008, DEXT-009
func TestALocalGrantHoldsItsAddresses(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	lan := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("nas ok")) }, harness.Private())
	_, port, _ := net.SplitHostPort(lan.Listener.Addr().String())
	egress.AsLocal(t, "nas.grant.test", lan.Listener.Addr().String())
	e.Project("keeper", harness.ScriptManifest("collect", "", `, "rights": [{"right": "network", "what": ["nas.grant.test"], "why": "reads it"}]`))
	e.SaveScript("keeper", "scripts/main.py", harness.PythonLib+fmt.Sprintf(`
print(json.dumps({"code": fetch("http://nas.grant.test:%s/")}))
`, port))
	addrs := func() string {
		var s string
		// Where a grant leads deck shows only in the words of a request, so the row is read.
		e.SQLRow(`SELECT addrs FROM right_grant WHERE subject = 'nas.grant.test' AND answer = 'always'`).Scan(&s)
		return s
	}
	code := func(id int64) any {
		t.Helper()
		p := e.WaitState(id, "done", "error")
		var got struct{ Code any }
		_ = json.Unmarshal(p.Result, &got)
		return got.Code
	}

	if addrs() != "" {
		t.Fatalf("enabling grants the name without an address: %q", addrs())
	}
	id := e.Start("keeper", "collect", nil)
	a := startAsk(e, id, "127.0.0.1")
	if len(lan.Requests()) != 0 || !strings.Contains(a.Text, "on your local network") {
		t.Fatalf("a name granted at enabling does not reach its LAN address before the owner saw it: %q", a.Text)
	}
	e.Answer(a.ID, "allow_always")
	if got := code(id); got != float64(200) || addrs() != "127.0.0.1" {
		t.Fatalf("the always keeps the address shown and the script reaches it: %v %q", got, addrs())
	}
	e.Must("deck.right_set", map[string]any{"project": "keeper", "right": "network", "subject": "nas.grant.test", "answer": "always"}, nil)
	if addrs() != "127.0.0.1" {
		t.Fatalf("an always again on the Rights screen keeps the address: %q", addrs())
	}
	if got := code(e.Start("keeper", "collect", nil)); got != float64(200) {
		t.Fatalf("a run of the name at its kept address asks nothing: %v", got)
	}

	seen := len(lan.Requests())
	egress.AsLocal(t, "nas.grant.test", "127.0.0.2:"+port)
	id = e.Start("keeper", "collect", nil)
	if a = startAsk(e, id, "127.0.0.2"); !strings.Contains(a.Text, "on your local network") {
		t.Fatalf("the request again says the local network: %q", a.Text)
	}
	e.Answer(a.ID, "deny")
	if got := code(id); got != float64(403) || len(lan.Requests()) != seen || addrs() != "127.0.0.1" {
		t.Fatalf("the name moved to another LAN address asks again, and without a yes its call is refused: %v %q", got, addrs())
	}
}

// TestAShellReachesAGrantedLocalName: the shell of an agent reaches a name of its module's agents granted as one of the
// local network through the Door, at the address the owner's always kept. spec: EXT-008, DEXT-009
func TestAShellReachesAGrantedLocalName(t *testing.T) {
	t.Parallel()
	lan := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("nas ok")) }, harness.Private())
	_, port, _ := net.SplitHostPort(lan.Listener.Addr().String())
	egress.AsLocal(t, "nas.shell.test", lan.Listener.Addr().String())
	f := harness.NewACP(t)
	f.StreamText(4, harness.AcpStream(harness.AcpInit, `{"reply": "session/new", "result": {"sessionId": "s-1"}}`, `{"reply": "session/prompt"}`,
		`{"shell": "curl -s -m 10 --noproxy '' --proxy \"$HTTP_PROXY\" http://nas.shell.test:`+port+`/"}`,
		`{"mcp": {"tool": "result_submit", "arguments": {"result": {"read": true}}}}`, `{"end": "end_turn"}`))
	e := harness.New(t, harness.WithACP(f, harness.AcpLLM(t)))
	p := e.AcpProject("nas", harness.ManifestWith(harness.NoNetworkManifest,
		`"rights": [{"right": "network", "who": "agent", "what": ["nas.shell.test"], "why": "reads the NAS"}]`))
	id := e.Run(p, "work")
	e.Answer(startAsk(e, id, "127.0.0.1").ID, "allow_always")
	if got := e.WaitState(id, "done", "error"); got.State != "done" {
		t.Fatalf("the agent's turn ends: %+v", got)
	}
	if out := f.Call(4).Shell[0]["out"]; out != "nas ok" || len(lan.Requests()) != 1 {
		t.Fatalf("the agent's shell reaches the granted local name through the Door: %q", out)
	}
}
