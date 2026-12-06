package egress

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"deck2/internal/sandbox"
	"deck2/tests/harness"
)

func TestScriptInstallsItsPackagesThroughTheProxyAndMissingProgramShowsInHealth(t *testing.T) {
	t.Parallel()
	if _, err := sandbox.Find("uv"); err != nil {
		t.Skip("uv is not installed")
	}
	whl := harness.Wheel(t, "deckfixture")
	var mu sync.Mutex
	hits := map[string]int{}
	index := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		switch r.URL.Path {
		case "/simple/deckfixture/":
			fmt.Fprintf(w, `<a href="/files/%s">%s</a>`, filepath.Base(whl), filepath.Base(whl))
		case "/files/" + filepath.Base(whl):
			http.ServeFile(w, r, whl)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(index.Close)
	host := strings.TrimPrefix(index.URL, "http://")
	src := fmt.Sprintf(packageScript, index.URL)
	manifest := func(extra string) string {
		m := strings.Replace(harness.ScriptManifest("use", "", extra), `"scripts/main.py", "runtime": "python"`,
			`"scripts/main.py", "runtime": "exec", "programs": ["uv"]`, 1)
		return m
	}
	e := harness.New(t)
	e.Project("pkgs", manifest(fmt.Sprintf(`, "rights": [{"right": "network", "what": [%q], "why": "reads it"}]`, host)))
	e.SaveScript("pkgs", "scripts/main.py", src)
	var downloads []int
	for i := range 2 {
		p := e.WaitState(e.Start("pkgs", "use", nil), "done", "error")
		if p.State != "done" || !strings.Contains(string(p.Result), "42") {
			t.Fatalf("run %d: the script installs its package from the index in domains.read: %+v", i, p)
		}
		mu.Lock()
		downloads = append(downloads, hits["/files/"+filepath.Base(whl)])
		mu.Unlock()
	}
	if downloads[0] == 0 || downloads[1] != downloads[0] {
		t.Fatalf("the second run takes the package from the cache in the data folder, downloads: %v", downloads)
	}

	e.Project("closed", manifest(""))
	e.SaveScript("closed", "scripts/main.py", src)
	mu.Lock()
	clear(hits)
	mu.Unlock()
	if p := e.WaitState(e.Start("closed", "use", nil), "done", "error"); p.State != "error" || !strings.Contains(p.Error, "403") ||
		!strings.Contains(p.Error, "deck: the proxy refused: ") || !strings.Contains(p.Error, "under network in rights") {
		t.Fatalf("an index outside the network of the module is refused, and the error says which and where it is declared: %+v", p)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(hits) != 0 {
		t.Fatalf("nothing reaches an index outside the network of the module: %v", hits)
	}

	m := strings.Replace(harness.ScriptManifest("use", "", ""), `"runtime": "python"`, `"runtime": "python", "programs": ["deck-no-such-program"]`, 1)
	e.Project("progs", m)
	e.SaveScript("progs", "scripts/main.py", "print('null')\n")
	h := e.WaitHealth("command:progs.use", "error")
	if !strings.Contains(h.Error, "deck-no-such-program") {
		t.Fatalf("the health names the missing program: %+v", h)
	}
	if p := e.WaitState(e.Start("progs", "use", nil), "done", "error"); p.State != "error" || !strings.Contains(p.Error, "deck-no-such-program") {
		t.Fatalf("a script without its program does not run: %+v", p)
	}
}

func TestTheProxyOfAScriptDropsHeadersThatAreOnlyForTheHop(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Keep-Alive", "timeout=5")
		_, _ = w.Write([]byte("ok"))
	})
	host := strings.TrimPrefix(svc.URL, "http://")
	e := harness.New(t)
	e.Project("hops", harness.ScriptManifest("go", "", fmt.Sprintf(`, "rights": [{"right": "network", "what": [%q], "why": "reads it"}]`, host)))
	e.SaveScript("hops", "scripts/main.py", `import base64, json, os, socket, urllib.parse
p = urllib.parse.urlparse(os.environ["HTTP_PROXY"])
auth = base64.b64encode((p.username + ":" + p.password).encode()).decode()
s = socket.create_connection((p.hostname, p.port))
s.sendall(("GET `+svc.URL+`/x HTTP/1.1\r\nHost: `+host+`\r\nProxy-Authorization: Basic " + auth +
    "\r\nConnection: close, X-Up\r\nX-Up: hop\r\n\r\n").encode())
got = b""
while True:
    b = s.recv(65536)
    if not b:
        break
    got += b
print(json.dumps({"down": "keep-alive: timeout" in got.decode().lower(), "ok": got.endswith(b"ok")}))
`)
	p := e.WaitState(e.Start("hops", "go", nil), "done", "error")
	seen := svc.Requests()
	if p.State != "done" || !harness.SameJSON(p.Result, `{"down":false,"ok":true}`) || len(seen) != 1 || seen[0].Header.Get("X-Up") != "" {
		t.Fatalf("headers of the hop go no further than the proxy, either way: %+v %+v", p, seen)
	}
}

// TestScriptWildcardDomainIsOnlyThePublicInternet: "*" does not open loopback, the local network or a tailnet
// to a script; a local service is reached by naming its host:port.
func TestScriptWildcardDomainIsOnlyThePublicInternet(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	named, local := harness.Served(t), harness.Served(t)
	host := strings.TrimPrefix(named.URL, "http://")
	e.Project("tools", harness.ScriptManifest("collect", "", fmt.Sprintf(`, "rights": [{"right": "network", "what": ["*", %q], "why": "reads it"}]`, host)))
	e.SaveScript("tools", "scripts/main.py", harness.PythonLib+`
inp = json.load(sys.stdin)
print(json.dumps({"named": fetch(inp["allowed"]), "local": fetch(inp["other"]), "tailnet": fetch("http://100.100.100.100/")}))
`)
	p := e.WaitState(e.Start("tools", "collect", map[string]any{"allowed": named.URL, "other": local.URL}), "done", "error")
	var got struct{ Named, Local, Tailnet any }
	_ = json.Unmarshal(p.Result, &got)
	if p.State != "done" || got.Named != float64(200) || got.Local != float64(403) || got.Tailnet != float64(403) {
		t.Fatalf("a named host:port is reached, a local or tailnet address by \"*\" is not: %+v %s", p, p.Result)
	}
}

// TestADomainIsAHostThatResolvesOnceToWhereItMayGo: a host of a network is bare; "*.x" is x, a public suffix or a URL
// is refused on save; a name that resolves to the owner's machine is refused, one that does not resolve is not reached.
func TestADomainIsAHostThatResolvesOnceToWhereItMayGo(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	for domain, says := range map[string]string{"https://hf.co/models": "a host", "co.uk": "public suffix", "com": "public suffix"} {
		code, out := e.Call("deck.project_create", map[string]any{"name": "bad", "manifest": harness.ScriptManifest("collect", "", fmt.Sprintf(`, "rights": [{"right": "network", "what": [%q], "why": "reads it"}]`, domain))})
		if code != 422 || !strings.Contains(string(out), says) {
			t.Errorf("%s is refused on save naming %q: %d %s", domain, says, code, out)
		}
	}
	_, tok := e.Token("terminal", "deck.*")
	e.As(tok).Call("deck.project_create", map[string]any{"name": "masks", "manifest": harness.ScriptManifest("collect", "", `, "rights": [{"right": "network", "what": ["*.hf.co"], "why": "reads it"}]`)})
	if r := e.ProjectRow("masks").Rights; len(r) != 1 || r[0] != "its programs reach hf.co and may send its data there" {
		t.Fatalf("*.hf.co is hf.co with its subdomains: %v", r)
	}

	local := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("hello")) })
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(local.URL, "http://"))
	e.Project("tools", harness.ScriptManifest("collect", "", fmt.Sprintf(`, "rights": [{"right": "network", "what": ["localhost:%s", "nowhere.invalid"], "why": "reads it"}]`, port)))
	e.SaveScript("tools", "scripts/main.py", harness.PythonLib+`
inp = json.load(sys.stdin)
print(json.dumps({"local": fetch(inp["allowed"]), "nowhere": fetch("http://nowhere.invalid/")}))
`)
	p := e.WaitState(e.Start("tools", "collect", map[string]any{"allowed": "http://localhost:" + port + "/"}), "done", "error")
	var got struct{ Local, Nowhere any }
	_ = json.Unmarshal(p.Result, &got)
	if got.Local != float64(403) || got.Nowhere != float64(502) || len(local.Requests()) != 0 {
		t.Fatalf("a name of the owner's machine is refused, a name that does not resolve is a bad gateway: %s", p.Result)
	}
}

// TestANodeScriptFetchesThroughTheProxyOfDeck: fetch of Node goes through deck's proxy as Python's urllib does, so a
// host outside the domains of the project is deck's refusal, not a failed connection, and deck itself answers.
func TestANodeScriptFetchesThroughTheProxyOfDeck(t *testing.T) {
	t.Parallel()
	if _, err := sandbox.Find("node"); err != nil {
		t.Skip("node is not installed")
	}
	e := harness.New(t)
	e.Project("tools", strings.Replace(harness.ScriptManifest("collect", "", ""), `"scripts/main.py", "runtime": "python"`, `"scripts/main.mjs", "runtime": "node"`, 1))
	e.SaveScript("tools", "scripts/main.mjs", `const deck = await fetch(process.env.DECK_URL + "/commands/deck.records_list", {method: "POST",
  headers: {Authorization: "Bearer " + process.env.DECK_TOKEN, "Content-Type": "application/json"}, body: JSON.stringify({collection: "items"})});
let outside;
try { outside = (await fetch("http://example.com/")).status; } catch (e) { outside = String(e.cause?.cause?.message || e.cause?.code || e); }
console.log(JSON.stringify({deck: deck.status, outside}));
`)
	p := e.WaitState(e.Start("tools", "collect", nil), "done", "error")
	if p.State != "done" || !strings.Contains(string(p.Result), `"deck":200`) || !strings.Contains(string(p.Result), `(403)`) {
		t.Fatalf("fetch of a node script reaches deck and asks deck's proxy for the rest: %+v %s", p, p.Result)
	}
}

// packageScript installs its package itself: uv reads the PEP 723 block and goes to the index through the proxy.
const packageScript = `#!/usr/bin/env -S uv run --script
# /// script
# dependencies = ["deckfixture"]
# [tool.uv]
# index-url = "%s/simple"
# ///
import json, deckfixture
print(json.dumps({"value": deckfixture.VALUE}))
`
