package providers

import (
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/node"
	"deck2/internal/provider"
	"deck2/internal/provider/remote"
	"deck2/tests/harness"
)

// codexNode is the node Mac that runs the agents its owner allows on a fake Codex; allow comes before the start,
// since a node tells its agents when it connects.
func codexNode(t *testing.T, e *harness.Env, allow ...string) *harness.Node {
	onNode := harness.NewCodex(t)
	n := e.PairNode("Mac")
	n.RunAgents(func(spec remote.Spec, home string, _ func(provider.ModelHooks) http.Handler) provider.Provider {
		return onNode.Adapter(home)
	})
	n.Allow(allow...)
	n.Start()
	return n
}

// TestAnAgentOnANodeIsAModelDeckHas: codex@Mac is refused while the node does not run codex; allowed, it is a model
// deck has while its node is named Mac; renamed, health says deck has no such model, named Mac again, the row goes.
func TestAnAgentOnANodeIsAModelDeckHas(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithCodex(harness.NewCodex(t)))
	n := codexNode(t, e)
	e.Project("paint", harness.OnLogin(harness.ColorManifest))
	e.Until("the node online", func() bool { return e.HealthRowOf("node:Mac") != nil })
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "paint", "command": "work", "models": []string{"codex@Mac"}},
		422, "node Mac does not run the agent codex")
	n.Allow("codex")
	n.Stop()
	n.Start()
	e.Until("codex@Mac among the agents", func() bool { return hasModel(e, "codex@Mac") })
	e.UseModels("paint.work", "codex@Mac")
	derive := func(name string) { e.Project(name, harness.OnLogin(harness.PlainManifest)) }
	e.Must("deck.device_rename", map[string]any{"device": n.Joined.Device, "name": "Mini"}, nil)
	derive("first")
	if h := e.WaitHealth("model:codex@Mac", "warning"); !strings.Contains(h.Error, "deck has no such model") {
		t.Fatalf("an agent on a node deck has none of is no model: %+v", h)
	}
	e.Must("deck.device_rename", map[string]any{"device": n.Joined.Device, "name": "Mac"}, nil)
	derive("second")
	e.Until("the row of codex@Mac to go", func() bool { return e.HealthRowOf("model:codex@Mac") == nil })
}

// TestWorkWhoseNodeIsAwaySaysSo: work whose first model is on a node that went away says, in the owner's words, why
// it goes to the next one.
func TestWorkWhoseNodeIsAwaySaysSo(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithCodex(harness.NewCodex(t)))
	n := codexNode(t, e, "codex")
	e.Until("codex@Mac among the agents", func() bool { return hasModel(e, "codex@Mac") })
	e.Project("paint", harness.OnLogin(harness.ColorManifest))
	e.UseModels("paint.work", "codex@Mac", "codex")
	n.Stop()
	var why string
	e.Until("the work to say its node is away", func() bool {
		var out struct {
			Assignments []struct{ Project, Why string }
		}
		e.Must("deck.models_list", map[string]any{"lang": "ru"}, &out)
		for _, a := range out.Assignments {
			if a.Project == "paint" {
				why = a.Why
			}
		}
		return why != ""
	})
	if why != "codex@Mac: его узел Mac не в сети" {
		t.Fatalf("the work says its node is away: %q", why)
	}
}

// probing is whether the node reads what its owner allows to answer deck's probe.
func probing() bool {
	pcs := make([]uintptr, 32)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	for f, more := frames.Next(); more; f, more = frames.Next() {
		if strings.HasSuffix(f.Function, "node.answerProbe") {
			return true
		}
	}
	return false
}

// slowProbe holds the node's next answer to deck's probe, once armed, until released.
type slowProbe struct {
	mu      sync.Mutex
	armed   bool
	entered chan struct{}
	release chan struct{}
}

func (p *slowProbe) arm() {
	p.mu.Lock()
	p.armed, p.entered, p.release = true, make(chan struct{}), make(chan struct{})
	p.mu.Unlock()
}

func (p *slowProbe) wrap(allowed func() node.Allowed) func() node.Allowed {
	return func() node.Allowed {
		p.mu.Lock()
		armed, entered, release := p.armed && probing(), p.entered, p.release
		if armed {
			p.armed = false
			close(entered)
		}
		p.mu.Unlock()
		if armed {
			<-release
		}
		return allowed()
	}
}

// TestANodeThatLeavesDuringItsProbeStaysOffline: a node that disconnects while deck probes it says offline after the
// probe ends, every time; a node that stays through a slow probe says online.
func TestANodeThatLeavesDuringItsProbeStaysOffline(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("ok")
		},
	})
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := harness.New(t)
	n := e.PairNode("Mac")
	n.RunScripts()
	slow := &slowProbe{}
	n.Serving.Allowed = slow.wrap(n.Serving.Allowed)
	n.Allow(data)
	n.Start()
	e.Until("the node to connect", func() bool { return e.App.Nodes.State(n.Joined.Device).Online })
	e.Project("lab", harness.OnLogin(harness.PlainManifest))
	e.Must("deck.folder_add", map[string]any{"project": "lab", "path": data, "name": "data", "node": "Mac"}, nil)
	row := func() harness.HealthRow {
		for _, h := range e.Health() {
			if h.Subject == "node:Mac" {
				return h
			}
		}
		return harness.HealthRow{}
	}
	online := func() {
		e.Until("the node to hold its folder", func() bool {
			h := row()
			return h.Status == "ok" && strings.Contains(h.Text, "holds the folders lab data")
		})
	}
	e.Must("deck.connection_set", map[string]any{"name": "first", "api": "openai", "url": api.URL + "/v1", "local": true}, nil)
	online()
	// Each probe follows a change of deck's models: a connection of deck's own machine, which never calls the node.
	probe := func(name string) {
		slow.arm()
		e.Must("deck.connection_set", map[string]any{"name": name, "api": "openai", "url": api.URL + "/v1", "local": true}, nil)
		select {
		case <-slow.entered:
		case <-time.After(harness.Within(2 * time.Minute)):
			t.Fatal("deck did not probe the node")
		}
	}
	for i := range 5 {
		probe(fmt.Sprintf("leave%d", i))
		n.Stop()
		e.WaitHealth("node:Mac", "warning")
		close(slow.release)
		e.Settle()
		if h := row(); h.Status != "warning" || !strings.Contains(h.Error, "is offline since") {
			t.Fatalf("round %d: a node that left during its probe says offline: %+v", i, h)
		}
		n.Start()
		online()
	}
	probe("stay")
	close(slow.release)
	e.Settle()
	if h := row(); !strings.Contains(h.Text+h.Error, "node Mac is online since") {
		t.Fatalf("a node that stays through a slow probe says online: %+v", h)
	}
}
