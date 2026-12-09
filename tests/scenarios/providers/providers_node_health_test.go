package providers

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/app/owners"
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
	if why != "codex · на Mac: его узел Mac не в сети" {
		t.Fatalf("the work says its node is away: %q", why)
	}
	if code, out := e.Call("deck.provider_check", map[string]any{"provider": "codex@Mac"}); code == 200 || !strings.Contains(string(out), "is away") {
		t.Fatalf("the owner's check of a model on a node away says so: %d %s", code, out)
	}
}

// TestATurnAndACallAgreeOnAModelThatIsDown: a model on a node away is passed over by an agent turn and by an @role
// call alike, a model red for 11 minutes is up for both again, and the why of each names the node or the failure.
func TestATurnAndACallAgreeOnAModelThatIsDown(t *testing.T) {
	t.Parallel()
	answer := func(int, map[string]any) (int, string, string) {
		return 200, "application/json", harness.ChatText(`{"verdict": "true", "confidence": 0.9}`)
	}
	down := true
	local := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){"/v1/chat/completions": answer})
	cloud := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(n int, body map[string]any) (int, string, string) {
			if body["model"] == "first" && down {
				return 503, "application/json", `{"error": {"message": "overloaded"}}`
			}
			return answer(n, body)
		},
	})
	e := harness.New(t, harness.WithCodex(harness.NewCodex(t)), harness.WithClock())
	n := codexNode(t, e, "codex", local.URL)
	e.Until("codex@Mac among the agents", func() bool { return hasModel(e, "codex@Mac") })
	e.Must("deck.connection_set", map[string]any{"name": "lan", "api": "openai", "url": local.URL + "/v1", "local": true, "node": "Mac"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "api": "openai", "url": cloud.URL + "/v1", "key": "gsk-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "lan", "model": "small", "name": "small", "kind": "text"}, nil)
	for _, m := range []string{"first", "second"} {
		e.Must("deck.model_set", map[string]any{"connection": "groq", "model": m, "name": m, "kind": "text"}, nil)
	}
	e.Project("paint", harness.OnLogin(harness.ColorManifest))
	e.Project("films", harness.Declared(harness.ModelManifest))
	e.UseModels("paint.work", "codex@Mac", "codex")
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"small", "second"}}, nil)
	assigned := func(project, role string) harness.AssignmentOut {
		var out harness.ModelsOut
		e.Must("deck.models_list", nil, &out)
		for _, a := range out.Assignments {
			if a.Project == project && a.Role == role {
				return a
			}
		}
		return harness.AssignmentOut{}
	}
	call := func(claim string) {
		t.Helper()
		if got := e.WaitState(e.Start("films", "factcheck", map[string]any{"claim": claim}), "done", "error"); got.State != "done" {
			t.Fatalf("the call is done: %+v %+v", got, e.Fault(got.ID))
		}
	}
	n.Stop()
	e.WaitHealth("node:Mac", "warning")
	id := e.Start("paint", "work", nil)
	e.Until("the turn to pick its model", func() bool { return e.Proc(id).Provider != "" })
	if got := e.Proc(id).Provider; got != "codex" {
		t.Fatalf("a turn passes over the model of a node away: %q", got)
	}
	call("node away")
	turn, text := assigned("paint", "agent"), assigned("", "text")
	if turn.Why != "codex · on Mac: its node Mac is offline" || text.Using != "second" || text.Why != "small: its node Mac is offline" {
		t.Fatalf("a turn and a call say alike that a node is away: %+v %+v", turn, text)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"first", "second"}}, nil)
	call("first fails")
	if text := assigned("", "text"); text.Using != "second" || text.Why != "first: answered HTTP 503; second takes its work" {
		t.Fatalf("a red model is down for both, its why names its failure: %+v", text)
	}
	down = false
	e.Clock.Add(11 * time.Minute)
	before := callsOf(cloud, "first")
	call("first again")
	if text := assigned("", "text"); callsOf(cloud, "first") != before+1 || text.Using != "first" || text.Why != "" {
		t.Fatalf("a model red for 11 minutes is up for a call and for the pick alike: %+v %+v", text, made(cloud))
	}
}

// heldProbe holds deck's next probe of a node, once armed, after the node answered and until released.
type heldProbe struct {
	owners.Nodes
	mu      sync.Mutex
	armed   bool
	entered chan struct{}
	release chan struct{}
}

func (p *heldProbe) arm() {
	p.mu.Lock()
	p.armed, p.entered, p.release = true, make(chan struct{}), make(chan struct{})
	p.mu.Unlock()
}

// free lets the held probe go on, once.
func (p *heldProbe) free() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.release == nil {
		return
	}
	select {
	case <-p.release:
	default:
		close(p.release)
	}
}

func (p *heldProbe) Probe(ctx context.Context, device int64, addresses, paths []string) (node.Probed, error) {
	got, err := p.Nodes.Probe(ctx, device, addresses, paths)
	p.mu.Lock()
	armed, entered, release := p.armed, p.entered, p.release
	p.armed = false
	p.mu.Unlock()
	if armed {
		close(entered)
		<-release
	}
	return got, err
}

// TestANodeThatLeavesDuringItsProbeStaysOffline: a node that disconnects after it answered deck's probe, before deck
// wrote what it answered, says offline, every time; a node that stays through a slow probe says online.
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
	slow := &heldProbe{}
	e := harness.New(t, harness.WithNodes(func(n owners.Nodes) owners.Nodes { slow.Nodes = n; return slow }))
	t.Cleanup(slow.free)
	n := e.PairNode("Mac")
	n.RunScripts()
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
	// A probe as after the node refused a call, outside the followers whose catching up each call of the owner waits for.
	probe := func() {
		slow.arm()
		e.App.Nodes.Denied(n.Joined.Device)
		select {
		case <-slow.entered:
		case <-time.After(harness.Within(2 * time.Minute)):
			t.Fatal("deck did not probe the node")
		}
	}
	for i := range 5 {
		probe()
		n.Stop()
		e.WaitHealth("node:Mac", "warning")
		slow.free()
		e.Settle()
		if h := row(); h.Status != "warning" || !strings.Contains(h.Error, "is offline since") {
			t.Fatalf("round %d: a node that left during its probe says offline: %+v", i, h)
		}
		n.Start()
		online()
	}
	probe()
	slow.free()
	e.Settle()
	if h := row(); !strings.Contains(h.Text+h.Error, "node Mac is online since") {
		t.Fatalf("a node that stays through a slow probe says online: %+v", h)
	}
}
