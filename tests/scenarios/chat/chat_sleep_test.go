package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestSleepTurnsAFailedEpisodeIntoALessonWithItsSource: a run of a module fails; the master's sleep reads the
// episodes and writes a lesson of that command with the failed process as its source, which its next run gets.
func TestSleepTurnsAFailedEpisodeIntoALessonWithItsSource(t *testing.T) {
	t.Parallel()
	var failed sync.Map
	var said sync.Map
	var prompts sync.Map
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "collect":
			pid := processOf.FindStringSubmatch(c.Req.Prompt)[1]
			if _, first := failed.LoadOrStore("collect", pid); !first {
				return provider.Fail(fault.TaskFailed, "the site answered 503")
			}
			prompts.Store("collect", c.Req.Prompt)
			return harness.Ok(ctx, c)
		case "sleep":
			out, bad := c.Tool(ctx, "episodes_list", map[string]any{"since": "2020-01-01T00:00:00Z",
				"fields": []string{"processes", "incidents", "messages", "summaries", "more"}})
			said.Store("episodes", fmt.Sprint(bad, " ", out))
			pid, _ := failed.Load("collect")
			out, bad = c.Tool(ctx, "document_save", map[string]any{"project": "shop", "name": "memory/site-503.md", "kind": "memory",
				"text": lesson("site-503", fmt.Sprint("process:", pid), "collect", "", "SITE-503 the site answers 503 at night; run it again later")})
			said.Store("save", fmt.Sprint(bad, " ", out))
			return provider.Result{Text: "one lesson written"}
		}
		return provider.Result{Text: "ok"}
	}))
	p := e.Project("shop", harness.TestManifest([]string{harness.AgentCommand("collect", "")}, nil))
	first := e.Run(p, "collect")
	if got := e.WaitState(first, "error"); got.State != "error" {
		t.Fatalf("the first run fails: %+v", got)
	}
	var r struct{ Process int64 }
	e.Must("master.sleep", map[string]any{}, &r)
	e.WaitState(r.Process, "done")
	v, _ := said.Load("episodes")
	ep, ok := strings.CutPrefix(fmt.Sprint(v), "false ")
	type episode struct {
		ID                      int64
		Project, Command, State string
		ErrorType               string `json:"error_type"`
	}
	var episodes struct{ Processes []episode }
	if !ok || json.Unmarshal([]byte(ep), &episodes) != nil || !slices.ContainsFunc(episodes.Processes, func(p episode) bool {
		return p.ID == first && p.Project == "shop" && p.Command == "collect" && p.State == "error" && p.ErrorType == "task.failed"
	}) {
		t.Fatalf("sleep reads the failed run among the episodes: %v", v)
	}
	if v, _ := said.Load("save"); !strings.HasPrefix(fmt.Sprint(v), "false ") {
		t.Fatalf("sleep writes a lesson in the project of the failed command: %v", v)
	}
	var got struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "shop", "name": "memory/site-503.md"}, &got)
	if !strings.Contains(got.Text, fmt.Sprintf("source: process:%d", first)) || !strings.Contains(got.Text, "command: collect") {
		t.Fatalf("the lesson names the failed process and its command: %q", got.Text)
	}
	e.WaitState(e.Run(p, "collect"), "done")
	if v, _ := prompts.Load("collect"); !strings.Contains(fmt.Sprint(v), "SITE-503") {
		t.Fatalf("the next run of the command gets the lesson:\n%v", v)
	}
}

// TestSleepStartsOnAFreeModelFirst: sleep suggests the free models; with one it starts there, without one on the
// first model as any command.
func TestSleepStartsOnAFreeModelFirst(t *testing.T) {
	t.Parallel()
	idle := func(context.Context, *harness.Call) provider.Result { return provider.Result{Text: "ok"} }
	main, backup := &harness.Fake{Script: idle}, &harness.Fake{ProviderName: "backup", Script: idle}
	e := harness.New(t, harness.WithProvider(main, backup))
	e.MasterAwake()
	sleep := func() string {
		var r struct{ Process int64 }
		e.Must("master.sleep", map[string]any{}, &r)
		e.WaitState(r.Process, "done")
		var got struct{ Provider string }
		e.Must("deck.process_get", map[string]any{"process": r.Process}, &got)
		return got.Provider
	}
	if got := sleep(); got != "fake" {
		t.Fatalf("without a free model sleep starts on the first one: %s", got)
	}
	// The backup model marked free, as the owner marks a model of a connection that costs nothing.
	e.SQL(`INSERT INTO connection (workspace_id, name, url) VALUES (1, 'gratis', 'http://localhost:1/v1');
		INSERT INTO model (workspace_id, connection_id, name, model, free) SELECT 1, id, 'backup', 'm', 1 FROM connection WHERE name = 'gratis'`)
	if got := sleep(); got != "backup" {
		t.Fatalf("a free model goes first: %s", got)
	}
	e.UseModels("master.sleep", "fake")
	if got := sleep(); got != "fake" {
		t.Fatalf("the owner's assignment of sleep stands over the free one: %s", got)
	}
}

// TestMemoryMapCountsFactsAndLessons: the memory of a project counts its facts, lessons and index lines; failures
// are not memory, so the map has no node of them. spec: MST-022
func TestMemoryMapCountsFactsAndLessons(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("shop", harness.TestManifest([]string{harness.AgentCommand("collect", "")}, nil))
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/tone.md", "kind": "memory",
		"text": harness.Fact("tone", "feedback", "Plain reports")}, nil)
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/site.md", "kind": "memory",
		"text": lesson("site", "process:1", "collect", "", "Wait for the site")}, nil)
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/MEMORY.md", "kind": "memory",
		"text": "- [Tone](tone.md) — reports\n\n## Lessons\n- [Site](site.md) — collect\n"}, nil)
	var o struct {
		Projects []struct {
			Project        string
			Facts, Lessons int
			IndexLines     int `json:"index_lines"`
			IndexLimit     int `json:"index_limit"`
			Changed        string
		}
	}
	e.Must("deck.memory_map", nil, &o)
	var shop bool
	for _, row := range o.Projects {
		if row.Project == "shop" {
			shop = row.Facts == 1 && row.Lessons == 1 && row.IndexLines == 4 && row.IndexLimit == 150 && row.Changed != ""
		}
	}
	if !shop {
		t.Fatalf("the memory of the project is counted: %+v", o.Projects)
	}
}
