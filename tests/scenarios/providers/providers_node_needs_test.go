package providers

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"deck2/tests/harness"
)

type moduleNeed struct {
	Name     string   `json:"name"`
	Missing  []string `json:"missing"`
	WaitsFor string   `json:"waits_for"`
	Meta     string   `json:"meta"`
}

// needOf is what projects_list says a module needs of the nodes.
func needOf(e *harness.Env, project string) moduleNeed {
	e.T.Helper()
	var out []moduleNeed
	e.Must("deck.projects_list", map[string]any{"project": project}, &out)
	if len(out) != 1 {
		e.T.Fatalf("one project %s: %+v", project, out)
	}
	return out[0]
}

// onAgent is PlainManifest whose command names the agent agent.
func onAgent(agent string) string {
	return strings.Replace(harness.PlainManifest, `"executor": {"type": "agent"`, `"provider": "`+agent+`", "executor": {"type": "agent"`, 1)
}

// TestAModuleSaysWhatNoNodeHas: a module naming the agent of a node waits for it while it is off; one naming an agent
// no node has says it is missing and is not offered on the first run. spec: OPS-015
func TestAModuleSaysWhatNoNodeHas(t *testing.T) {
	t.Parallel()
	e, _, _, n := claudeOnNode(t, time.Minute)
	e.Project("lab", onAgent("claude-code@Mac"))
	if got := needOf(e, "lab"); got.WaitsFor != "" || len(got.Missing) != 0 {
		t.Fatalf("a module whose node is on needs nothing: %+v", got)
	}
	n.Stop()
	e.Until("the module to wait for its node", func() bool { return needOf(e, "lab").WaitsFor == "Mac" })
	if en := needOf(e, "lab").Meta; !strings.Contains(en, "waits for node Mac") {
		t.Fatalf("the line of a module says the node it waits for: %q", en)
	}
	var ru []moduleNeed
	e.Must("deck.projects_list", map[string]any{"project": "lab", "lang": "ru"}, &ru)
	if len(ru) != 1 || !strings.Contains(ru[0].Meta, "Mac") || strings.Contains(ru[0].Meta, "waits for") ||
		!strings.ContainsFunc(ru[0].Meta, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
		t.Fatalf("the line of a module says the node it waits for in Russian: %+v", ru)
	}
	n.Start()
	e.Until("the module to need nothing", func() bool { return needOf(e, "lab").WaitsFor == "" })

	e.Project("far", onAgent("claude-code@Studio"))
	if got := needOf(e, "far"); !slices.Equal(got.Missing, []string{"claude-code@Studio"}) || got.WaitsFor != "" {
		t.Fatalf("a module whose agent no node has says it is missing: %+v", got)
	}
	e.Project("other", onAgent("codex@Mac"))
	if got := needOf(e, "other"); !slices.Equal(got.Missing, []string{"codex@Mac"}) {
		t.Fatalf("an agent the node does not run is missing: %+v", got)
	}
	e.Project("ghost", onAgent("ghost/model-x"))
	if got := needOf(e, "ghost"); !slices.Equal(got.Missing, []string{"ghost/model-x"}) {
		t.Fatalf("a model no connection has is missing: %+v", got)
	}

	fresh := harness.New(t)
	fresh.Must("deck.project_import", map[string]any{"starter": "free-models"}, nil)
	if ss := starters(fresh); len(ss) != 1 {
		t.Fatalf("the draft of the starter is offered: %+v", ss)
	}
	fresh.Must("deck.manifest_save", map[string]any{"project": "free-models",
		"old": []string{`"provider": "claude-code"`}, "new": []string{`"provider": "claude-code@Studio"`}}, nil)
	if ss := starters(fresh); len(ss) != 0 {
		t.Fatalf("a starter whose agent no node has is not offered on the first run: %+v", ss)
	}
	fresh.Must("deck.manifest_save", map[string]any{"project": "free-models",
		"old": []string{`"provider": "claude-code@Studio"`}, "new": []string{`"provider": "ghost/model-x"`}}, nil)
	if ss := starters(fresh); len(ss) != 0 {
		t.Fatalf("a starter naming a model no connection has is not offered on the first run: %+v", ss)
	}
}

func starters(e *harness.Env) []harness.StarterView {
	e.T.Helper()
	var out []harness.StarterView
	e.Must("deck.starters_list", map[string]any{}, &out)
	return out
}

// TestARunWaitsForItsNode: a script whose folders only a node off holds waits for it past a turn's wait for a node,
// and runs once it is back. spec: OPS-015
func TestARunWaitsForItsNode(t *testing.T) {
	t.Parallel()
	data := folderOf(t, "blue 101")
	wait := harness.Within(2 * time.Second)
	e, n := scriptsOnNode(t, wait, data)
	e.Must("deck.folder_add", map[string]any{"project": "lab", "path": data, "name": "data", "node": "Mac"}, nil)
	n.Stop()
	if h := e.WaitHealth("node:Mac", "warning"); !strings.Contains(h.Error, "the turns and scripts of its folders wait for it") {
		t.Fatalf("the health of a node away says its folders wait: %+v", h)
	}
	if got := needOf(e, "lab"); got.WaitsFor != "Mac" || len(got.Missing) != 0 {
		t.Fatalf("a module whose folders only the node off holds waits for it: %+v", got)
	}
	id := e.Start("lab", "read", map[string]any{"allowed": data})
	waits := func() bool {
		var p struct {
			State string
			Wait  *struct{ Reason, On string }
		}
		e.Must("deck.process_get", map[string]any{"process": id}, &p)
		return p.State == "waiting" && p.Wait != nil && p.Wait.Reason == "node" && p.Wait.On == "Mac"
	}
	e.Until("the run to wait for its node", waits)
	time.Sleep(2 * wait)
	if !waits() {
		t.Fatalf("the run still waits for its node past the wait of a turn: %+v", failure(e, id))
	}
	n.Start()
	if p := e.WaitState(id, "done", "error"); p.State != "done" {
		t.Fatalf("the run starts on the node once it is back: %+v %v", p, e.Log(id))
	}

	// Folders on two machines: a fault of the setup, not a lack of the nodes; the list and the run say alike that its
	// scripts have no one machine, and the card stays. spec: SCR-026
	e.Must("deck.folder_add", map[string]any{"project": "lab", "path": folderOf(t, "green 7"), "name": "local"}, nil)
	if got := needOf(e, "lab"); got.WaitsFor != "" || len(got.Missing) != 0 || !strings.Contains(got.Meta, "different machines") {
		t.Fatalf("a module whose folders are on two machines says so in its meta, lacking nothing: %+v", got)
	}
	if _, ok := cardOf(e, "lab"); !ok {
		t.Fatal("a module whose folders are on two machines keeps its card")
	}
	n.Stop()
	e.WaitHealth("node:Mac", "warning")
	if got := needOf(e, "lab"); got.WaitsFor != "" || len(got.Missing) != 0 || !strings.Contains(got.Meta, "different machines") {
		t.Fatalf("with the node off it waits for nothing the run would not: %+v", got)
	}
	if p := e.WaitState(e.Start("lab", "read", map[string]any{"allowed": data}), "done", "error"); p.State != "error" ||
		!strings.Contains(p.Error, "different machines") {
		t.Fatalf("the run is refused as the list says: %+v", p)
	}
}
