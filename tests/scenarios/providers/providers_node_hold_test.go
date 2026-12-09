package providers

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	deckhome "deck2/internal/home"
	"deck2/tests/harness"
)

// TestANodeTurnsFilesSurviveARestartOfDeck: deck restarts while a turn waits for its node; once the node is back the
// turn goes on in its session, and what it did on the node before it went away comes to deck.
func TestANodeTurnsFilesSurviveARestartOfDeck(t *testing.T) {
	t.Parallel()
	e, own, onNode, n := claudeOnNode(t, 2*time.Second, harness.WithClock())
	onNode.Before(`[ "$n" = 1 ] && { echo cut > before-the-cut.txt; sleep 60; }`)
	p := e.Project("plain", harness.OnLogin(harness.PlainManifest))
	e.UseModels("plain.work", "claude-code@Mac")
	id := e.Run(p, "work")
	cut := filepath.Join(deckhome.Layout(n.Home).Mirror(e.Session(id)), "work", "runs", harness.Itoa(id), "work", "before-the-cut.txt")
	e.Until("the turn on the node to write its first file", func() bool { _, err := os.Stat(cut); return err == nil })
	n.Stop()
	e.WaitState(id, "waiting:provider")

	e = e.Restart()
	n.Joined.Deck = e.URL
	n.Start()
	e.Until("the turn to go on once its node is back", func() bool {
		e.Tick()
		return e.Proc(id).State == "done"
	})
	if onNode.Calls() != 2 || own.Calls() != 0 {
		t.Fatalf("the turn went on on the node, not on deck: %d %d", onNode.Calls(), own.Calls())
	}
	if s, ok := harness.Flag(onNode.Call(2).Args, "--resume"); !ok || s != e.Session(id) {
		t.Fatalf("the turn goes on in its session: %v", onNode.Call(2).Args)
	}
	if b, err := os.ReadFile(filepath.Join(deckhome.Layout(e.Home).RunWork(id), "before-the-cut.txt")); err != nil || string(b) != "cut\n" {
		t.Fatalf("what the turn did on the node before deck restarted comes to deck: %q %v %v", b, err, e.Log(id))
	}
	if left, _ := os.ReadDir(deckhome.Layout(e.Home).NodeLeft()); len(left) != 0 {
		t.Fatalf("deck keeps no files of a session that went on: %v", left)
	}
}

// TestARefusedHostIsInTheNodesHealth: a host the node refused a script is named in the node's health row until its
// owner allows it.
func TestARefusedHostIsInTheNodesHealth(t *testing.T) {
	t.Parallel()
	data := folderOf(t, "blue 101")
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { _, _ = w.Write([]byte("hello")) })
	hostport := strings.TrimPrefix(svc.URL, "http://")
	e, _, _, n := claudeOnNode(t, time.Minute)
	n.Allow("claude-code", data)
	e.Project("loop", harness.Declared(harness.Declare(harness.OnLogin(harness.ScriptManifest("read", "", "")), networkOf(hostport))))
	e.SaveScript("loop", "scripts/main.py", reachOnNode)
	e.Must("deck.folder_add", map[string]any{"project": "loop", "path": data, "name": "data", "node": "Mac"}, nil)
	id := e.Start("loop", "read", map[string]any{"use": svc.URL})
	e.WaitState(id, "done", "error")
	if p := failure(e, id); p.State != "error" || !strings.Contains(p.Error, "did not allow "+hostport) {
		t.Fatalf("the node refuses a script with a port of its loopback it does not allow: %+v %v", p, e.Log(id))
	}
	if h := e.WaitHealth("node:Mac", "warning"); !strings.Contains(h.Error, "it refused "+hostport) {
		t.Fatalf("the node's health names the host it refused: %+v", h)
	}

	n.Allow("claude-code", data, svc.URL)
	n.Stop()
	n.Start()
	if h := e.WaitHealth("node:Mac", "ok"); strings.Contains(h.Error, hostport) {
		t.Fatalf("a host the owner allowed since leaves the node's health: %+v", h)
	}
}
