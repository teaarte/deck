package providers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/app"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/provider/acp"
	"deck2/internal/provider/remote"
	"deck2/tests/harness"
)

// reachOnNode fetches the URL of its input through the door of its box and says the status it got.
const reachOnNode = harness.PythonLib + `
inp = json.load(sys.stdin)
print(json.dumps({"status": fetch(inp["use"])}))
`

// networkOf is a right to the network of hosts.
func networkOf(hosts ...string) string {
	q, _ := json.Marshal(hosts)
	return fmt.Sprintf(`{"right": "network", "what": %s, "why": "reaches them"}`, q)
}

// TestANodeReachesNoHostBeyondItsList: a node refuses a script or a turn deck sends it with a host that is not public,
// naming it, but its own loopback at a port its list allows.
func TestANodeReachesNoHostBeyondItsList(t *testing.T) {
	data := folderOf(t, "blue 101")
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("hello")) })
	hostport := strings.TrimPrefix(svc.URL, "http://")
	own, onNode, llm := harness.NewACP(t), harness.NewACP(t), harness.AcpLLM(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	e := harness.New(t, harness.WithACP(own, llm), harness.WithConfig(func(c *app.Config) { c.NodeWait = time.Minute }))
	n := e.PairNode("Mac")
	n.RunScripts()
	var agentDir atomic.Value
	n.RunAgents(func(spec remote.Spec, home string, api func(provider.ModelHooks) http.Handler) provider.Provider {
		agentDir.Store(deckhome.Layout(home).ACP())
		a, err := acp.New(acp.Config{Name: spec.Name, Agent: spec.Agent, Binary: filepath.Join(onNode.Dir, "goose"), Model: spec.Model,
			CallLimit: spec.CallLimit, API: api, Home: deckhome.Layout(home), Sandbox: harness.FakeBox(home, onNode.Dir)})
		if err != nil {
			t.Fatal(err)
		}
		return a
	})
	n.Allow("goose", data, svc.URL)
	n.Start()
	e.Until("acp@Mac among the agents", func() bool { return hasModel(e, "acp@Mac") })
	script := func(project string, hosts ...string) {
		e.Project(project, harness.Declared(harness.Declare(harness.OnLogin(harness.ScriptManifest("read", "", "")), networkOf(hosts...))))
		e.SaveScript(project, "scripts/main.py", reachOnNode)
		e.Must("deck.folder_add", map[string]any{"project": project, "path": data, "name": "data", "node": "Mac"}, nil)
	}

	script("lan", "127.0.0.1", "192.168.0.0/16")
	id := e.Start("lan", "read", map[string]any{"use": svc.URL})
	e.WaitState(id, "done", "error")
	if p := failure(e, id); p.State != "error" || !strings.Contains(p.Error, "did not allow 127.0.0.1, 192.168.0.0/16") {
		t.Fatalf("the node refuses a script with hosts not public, naming them: %+v %v", p, e.Log(id))
	}
	if len(svc.Requests()) != 0 {
		t.Fatalf("the refused script reached nothing: %d", len(svc.Requests()))
	}

	script("loop", hostport)
	p := e.WaitState(e.Start("loop", "read", map[string]any{"use": svc.URL}), "done", "error")
	var got struct{ Status any }
	_ = json.Unmarshal(p.Result, &got)
	if p.State != "done" || got.Status != float64(200) || len(svc.Requests()) != 1 {
		t.Fatalf("a script reaches the node's loopback at a port its list allows: %+v %s %v", p, p.Result, e.Log(p.ID))
	}

	agent := strings.Replace(networkOf("192.168.0.0/16"), `"right": "network",`, `"right": "network", "who": "agent",`, 1)
	plain := e.Project("plain", harness.Declare(harness.PlainManifest, agent))
	e.UseModels("plain.work", "acp@Mac")
	id = e.Run(plain, "work")
	e.WaitState(id, "done", "error")
	if f := e.Fault(id); !strings.Contains(f.Error, "node Mac refused the turn") || !strings.Contains(f.Error, "did not allow 192.168.0.0/16") {
		t.Fatalf("the node refuses a turn with a host not public, naming it: %+v %v", f, e.Log(id))
	}
	// The refusal breaks the provider, whose self-check may then run on the node, in the agent's own folder.
	dir, _ := agentDir.Load().(string)
	dir, _ = filepath.EvalSymlinks(dir)
	for i := 1; i <= onNode.Calls(); i++ {
		var cwd string
		e.Until("the folder of a call of the node's agent", func() bool { cwd = onNode.Call(i).Cwd; return cwd != "" })
		if dir == "" || !deckhome.Within(dir, cwd) {
			t.Fatalf("the agent of the node takes no turn it refused: call %d in %s", i, cwd)
		}
	}

	n.Allow("goose", data)
	id = e.Start("loop", "read", map[string]any{"use": svc.URL})
	e.WaitState(id, "done", "error")
	if p := failure(e, id); p.State != "error" || !strings.Contains(p.Error, "did not allow "+hostport) {
		t.Fatalf("a port taken off the node's list refuses the script: %+v", p)
	}
}
