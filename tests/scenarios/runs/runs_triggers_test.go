package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

// TestADraftsScheduleSaysItDoesNotRun: a trigger of a draft has no next run and says why.
func TestADraftsScheduleSaysItDoesNotRun(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	draft := strings.Replace(harness.PlainManifest, `"triggers": []`, `"triggers": [{"command": "work", "cron": "30 * * * *"}]`, 1)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.project_import", map[string]any{"folder": dir, "name": "bench"}, nil)
	var ts []struct {
		Project   string
		NextRunAt string `json:"next_at"`
		Draft     bool
	}
	e.Must("deck.triggers_list", map[string]any{"project": "bench"}, &ts)
	if len(ts) != 1 || !ts[0].Draft || ts[0].NextRunAt != "" {
		t.Fatalf("a draft's trigger shows no next run: %+v", ts)
	}
}

func TestANewModuleWithoutCode(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "collect":
			harness.WriteIdeas(ctx, c, "x")
			return provider.Result{Structured: json.RawMessage(`{"written": 3}`)}
		default:
			var in struct{ Process int64 }
			_ = json.Unmarshal([]byte(harness.InputOf.FindStringSubmatch(c.Req.Prompt)[1]), &in)
			out, _ := c.Tool(ctx, "process_get", map[string]any{"process": in.Process})
			var p struct{ Result struct{ Written int } }
			_ = json.Unmarshal([]byte(out), &p)
			return provider.Result{Structured: json.RawMessage(fmt.Sprintf(`{"seen": %d}`, p.Result.Written))}
		}
	}), harness.WithClock())

	m := strings.Replace(harness.IdeasManifest, `"triggers": [{"command": "collect", "cron": "0 9 * * *"}]`,
		`"triggers": [{"command": "collect", "cron": "0 9 * * *"}, {"command": "digest", "after": "collect"}]`, 1)
	m = strings.Replace(m, `"commands": [{`, `"commands": [{"name": "digest", "title": "Digest", "description": "Sums up a collection run",
    "input": `+harness.ProcessField+`, "executor": {"type": "agent", "prompt": "Sum up."},
    "result": {"type": "object", "properties": {"seen": {"type": "integer"}}, "required": ["seen"]}}, {`, 1)
	p := e.Project("ideas", m)
	e.Clock.Add(time.Hour)
	e.Schedule()
	var digest harness.Proc
	e.Until("the digest after the scheduled collection to end", func() bool {
		for _, pr := range e.Procs() {
			if pr.Command == "digest" {
				digest = pr
			}
		}
		return e.CountOf("digest") == 1 && (digest.State == "done" || digest.State == "error")
	})
	collect := e.Proc(digest.Parent)
	if digest.State != "done" || string(digest.Result) != `{"seen":3}` || collect.Command != "collect" || collect.Trigger == 0 || digest.Depth != 2 {
		t.Fatalf("the finish of collect must start digest with the finished process: %+v %+v", digest, collect)
	}
	if rows := e.ScreenRows(p, "main"); len(rows) != 2 {
		t.Fatalf("the screen shows the written records, got %v", rows)
	}
	e.WaitState(e.Run(p, "collect"), "done")
	e.Until("the second digest after the button", func() bool { return e.CountOf("digest") == 2 })
}

func TestTriggerChainStopsAtNinthStep(t *testing.T) {
	t.Parallel()
	var cmds, trigs []string
	for i := 1; i <= 9; i++ {
		in := harness.ProcessField
		if i == 1 {
			in = ""
		} else {
			trigs = append(trigs, fmt.Sprintf(`{"command": "c%d", "after": "c%d"}`, i, i-1))
		}
		cmds = append(cmds, harness.AgentCommand(fmt.Sprintf("c%d", i), in))
	}
	e := harness.New(t, harness.WithAgent(harness.Ok))
	p := e.Project("chain", harness.TestManifest(cmds, trigs))
	e.Run(p, "c1")
	n := e.WaitNote("chain.c9")
	e.Settle()
	if !n.CanRead || !strings.Contains(n.Text, "c1 → c2 → c3 → c4 → c5 → c6 → c7 → c8") {
		t.Fatalf("the ninth step is refused with a note naming the chain, which the owner marks read: %+v", n)
	}
	var as []harness.Ask
	if e.Must("deck.asks_list", nil, &as); len(as) != 0 {
		t.Fatalf("a warning waits for no answer, so it is not among the asks: %+v", as)
	}
	ps := e.Procs()
	if len(ps) != 8 || e.CountOf("c9") != 0 {
		t.Fatalf("eight steps run, the ninth does not: %+v", ps)
	}
	for _, pr := range ps {
		if want := int64(pr.Command[1] - '0'); pr.Depth != want || pr.State != "done" {
			t.Fatalf("depth of %s must be %d: %+v", pr.Command, want, pr)
		}
	}
	e.Must("deck.feed_mark_read", map[string]any{"entry": n.ID}, nil)
	if e.Warnings("chain.c9") != 0 {
		t.Fatalf("a note marked read stays read: %+v", e.Notes())
	}
}

func TestScheduledRunDoesNotOverlapItsPrevious(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		<-release
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}), harness.WithClock())

	e.Project("daily", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	e.Clock.Add(time.Hour)
	e.Schedule()
	e.Until("the first run", func() bool { return e.CountOf("job") == 1 })
	e.Clock.Add(24 * time.Hour)
	e.Schedule()
	if n := e.CountOf("job"); n != 1 {
		t.Fatalf("a trigger does not start while its previous run goes on, got %d runs", n)
	}
	close(release)
	e.Settle()
	e.Clock.Add(24 * time.Hour)
	e.Schedule()
	e.Until("the next run once the previous finished", func() bool { return e.CountOf("job") == 2 })
}

func TestEmptyResultStartsNothingAndIsPurgedAfterADay(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Structured: json.RawMessage(`null`)}
	}), harness.WithClock())

	p := e.Project("quiet", harness.Nullable(harness.TestManifest([]string{harness.AgentCommand("check", ""), harness.AgentCommand("notify", harness.ProcessField)},
		[]string{`{"command": "notify", "after": "check"}`})))
	id := e.Run(p, "check")
	e.WaitState(id, "done")
	e.Settle()
	if got := e.Proc(id); !got.Empty || string(got.Result) != "null" || e.CountOf("notify") != 0 {
		t.Fatalf("an empty result is done, collapsed and starts no after trigger: %+v, %d", got, e.CountOf("notify"))
	}
	e.Clock.Add(23 * time.Hour)
	e.Tick()
	if e.Proc(id).ID != id {
		t.Fatal("an empty process stays for a day")
	}
	e.Clock.Add(2 * time.Hour)
	e.Tick()
	e.Refused("deck.process_get", map[string]any{"process": id}, 404, "no process")
	if _, err := os.Stat(filepath.Join(deckhome.Layout(e.App.Cfg.Home).Work(), "runs", fmt.Sprint(id))); !os.IsNotExist(err) {
		t.Fatalf("the folder of a purged process goes with it: %v", err)
	}
	kept := e.Run(p, "check")
	e.WaitState(kept, "done")
	e.Settle()
	e.Clock.Add(8 * 24 * time.Hour)
	e.Tick()
	if _, err := os.Stat(filepath.Join(deckhome.Layout(e.App.Cfg.Home).Work(), "runs", fmt.Sprint(kept))); !os.IsNotExist(err) {
		t.Fatalf("the run folder and log of a process finished a week ago are cleared: %v", err)
	}
}

func TestMissedRunsAreSpreadAfterSleep(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("many", harness.TestManifest([]string{harness.AgentCommand("a", ""), harness.AgentCommand("b", ""), harness.AgentCommand("c", ""), harness.AgentCommand("d", "")},
		[]string{`{"command": "a", "cron": "0 9 * * *"}`, `{"command": "b", "cron": "0 9 * * *"}`, `{"command": "c", "cron": "0 9 * * *"}`,
			`{"command": "d", "cron": "0 9 * * *", "skip_missed": true}`}))
	wake := e.Clock.Add(72 * time.Hour)
	e.Schedule()
	e.Settle()
	if n := len(e.Procs()); n != 1 {
		t.Fatalf("after a sleep the missed runs start one at a time, got %d", n)
	}
	next := map[string]string{}
	for _, tr := range e.Triggers() {
		next[tr.Command] = tr.NextRunAt
	}
	slot := func(d time.Duration) string { return wake.Add(d).UTC().Format("2006-01-02T15:04:05.000Z") }
	if next["b"] != slot(time.Minute) || next["c"] != slot(2*time.Minute) || next["d"] != slot(time.Hour) {
		t.Fatalf("missed runs get slots a minute apart; a trigger that skips missed runs moves on: %v", next)
	}
	for i := 2; i <= 3; i++ {
		e.Clock.Add(time.Minute)
		e.Schedule()
		e.Settle()
		if n := len(e.Procs()); n != i {
			t.Fatalf("slot %d: want %d runs, got %d", i, i, n)
		}
	}
	e.Schedule()
	if e.CountOf("d") != 0 || len(e.Procs()) != 3 {
		t.Fatal("each missed trigger runs exactly once, a skipping one not at all")
	}
}

func TestPausedTriggersAndProjectsDoNotRun(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	m := harness.TestManifest([]string{harness.AgentCommand("job", ""), harness.AgentCommand("other", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`})
	e.Project("paused", m)
	tr := e.Triggers()[0]
	e.Must("deck.trigger_pause", map[string]any{"trigger": tr.ID, "paused": true}, nil)
	e.Clock.Add(4 * time.Hour)
	e.Schedule()
	e.Must("deck.trigger_pause", map[string]any{"trigger": tr.ID, "paused": false}, nil)
	e.Schedule()
	if e.CountOf("job") != 0 {
		t.Fatal("a paused trigger does not run, and resuming it does not catch up the pause")
	}
	if tomorrow := e.Triggers()[0].NextRunAt; tomorrow != time.Date(2026, 9, 26, 9, 0, 0, 0, time.Local).UTC().Format("2006-01-02T15:04:05.000Z") {
		t.Fatalf("a resumed trigger waits for its next slot: %s", tomorrow)
	}
	e.Must("deck.project_pause", map[string]any{"project": "paused", "paused": true}, nil)
	e.Must("deck.manifest_save", map[string]any{"project": "paused", "manifest": strings.Replace(m, `"triggers": [`,
		`"triggers": [{"command": "other", "cron": "0 9 * * *"}, `, 1)}, nil)
	e.Clock.Add(24 * time.Hour)
	e.Schedule()
	if ts := e.Triggers(); len(e.Procs()) != 0 || len(ts) != 2 || !ts[0].Paused || !ts[1].Paused {
		t.Fatalf("a paused project runs no trigger, also one added later: %+v", ts)
	}
	e.Must("deck.project_pause", map[string]any{"project": "paused", "paused": false}, nil)
	e.Clock.Add(21 * time.Hour)
	e.Schedule()
	e.Until("both triggers after the project goes on", func() bool { return len(e.Procs()) == 2 })
}

func TestPausedTriggersStartNoAfterTriggers(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	p := e.Project("chain", harness.TestManifest([]string{harness.AgentCommand("a", ""), harness.AgentCommand("b", harness.ProcessField)}, []string{`{"command": "b", "after": "a"}`}))
	for _, tr := range e.Triggers() {
		if tr.Command == "b" {
			e.Must("deck.trigger_pause", map[string]any{"trigger": tr.ID, "paused": true}, nil)
		}
	}
	e.WaitState(e.Run(p, "a"), "done")
	e.Settle()
	if e.CountOf("b") != 0 {
		t.Fatal("a paused after trigger starts nothing")
	}
}

func TestTriggerIdentityAndReservedRetryKey(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	code, out := e.Call("deck.project_create", map[string]any{"name": "twice", "manifest": harness.TestManifest(
		[]string{harness.AgentCommand("pack", `{"type": "object", "properties": {"tone": {"type": "string"}}}`)},
		[]string{`{"command": "pack", "cron": "0 9 * * *", "params": {"tone": "short"}}`, `{"command": "pack", "cron": "0 9 * * *", "params": {"tone": "long"}}`})})
	if code != 422 || !strings.Contains(string(out), `same cron "0 9 * * *"`) {
		t.Fatalf("one command has one trigger per schedule: %d %s", code, out)
	}
	code, out = e.Call("deck.project_create", map[string]any{"name": "keyed", "manifest": harness.TestManifest([]string{
		harness.AgentCommand("job", `{"type": "object", "properties": {"retry_key": {"type": "string"}}}`)}, nil)})
	if code != 422 || !strings.Contains(string(out), "reserved") {
		t.Fatalf("retry_key is reserved: %d %s", code, out)
	}
	e.Project("jobs", harness.TestManifest([]string{harness.AgentCommand("job", `{"type": "object", "properties": {}, "additionalProperties": false}`)}, nil))
	var job harness.CommandView
	e.Must("deck.command_describe", map[string]any{"command": "jobs.job"}, &job)
	if !strings.Contains(string(job.Input), `"retry_key"`) {
		t.Fatalf("every project command takes a retry key: %s", job.Input)
	}
}

func TestPauseBetweenReadingAndFiringATriggerHolds(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	pid := e.Project("race", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	rows, err := e.App.Store.Q.ListProjectTriggers(context.Background(), pid)
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	e.Must("deck.project_pause", map[string]any{"project": "race", "paused": true}, nil)
	if _, err := e.App.Triggers.Fire(context.Background(), rows[0], map[string]any{}); err == nil || !strings.Contains(err.Error(), "paused") {
		t.Fatalf("a trigger read before its project paused does not start: %v", err)
	}
	e.Must("deck.project_pause", map[string]any{"project": "race", "paused": false}, nil)
	e.Must("deck.trigger_pause", map[string]any{"trigger": rows[0].ID, "paused": true}, nil)
	if _, err := e.App.Triggers.Fire(context.Background(), rows[0], map[string]any{}); err == nil {
		t.Fatal("a trigger read before it paused does not start")
	}
	if n := e.CountOf("job"); n != 0 {
		t.Fatalf("no process started: %d", n)
	}
}

func TestAScheduledCallTheOwnerAllowedIsTheLastRunOfItsTrigger(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}), harness.WithClock())

	defer close(release)
	e.Project("daily", harness.Declare(harness.TestManifest([]string{harness.AgentCommand("publish", "")}, []string{`{"command": "publish", "cron": "0 9 * * *"}`}),
		`{"right": "send", "what": ["publish"], "why": "publishes outside"}`))
	e.Clock.Add(time.Hour)
	e.Schedule()
	a := e.WaitAsk()
	if a.Kind != "call" || e.CountOf("publish") != 0 {
		t.Fatalf("an external command of a schedule waits for the owner: %+v", a)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := e.Events(ctx)
	e.Must("deck.ask_answer", map[string]any{"ask": a.ID, "answer": "allow"}, nil)
	harness.WaitEvent(t, stream, events.Event{Topic: "triggers"})
	e.Until("the allowed run", func() bool { return e.CountOf("publish") == 1 })
	ps := e.Procs()
	if ts := e.Triggers(); len(ts) != 1 || ts[0].Last == 0 || ts[0].Last != ps[0].ID {
		t.Fatalf("the run the owner allowed is the last run of its trigger: %+v %+v", ts, ps)
	}
}

func TestAnAfterTriggerCallTheOwnerAllowedKeepsItsParent(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	pub := harness.AgentCommand("publish", `{"type": "object", "properties": {"process": {"type": "integer"}}}`)
	e.Project("chain", harness.Declare(harness.TestManifest([]string{harness.AgentCommand("first", ""), pub}, []string{`{"command": "publish", "after": "first"}`}),
		`{"right": "send", "what": ["publish"], "why": "publishes outside"}`))
	first := e.Start("chain", "first", nil)
	e.WaitState(first, "done")
	a := e.WaitAsk()
	e.Must("deck.ask_answer", map[string]any{"ask": a.ID, "answer": "allow"}, nil)
	e.Until("the allowed run", func() bool { return e.CountOf("publish") == 1 })
	for _, p := range e.Procs() {
		if p.Command == "publish" && (p.Parent != first || p.Depth != 2) {
			t.Fatalf("the run the owner allowed is the child of the run that fired it: %+v", p)
		}
	}
}

// TestScheduleShowsEveryTriggerRunsOneNowAndPausesAProject: the schedule lists the triggers of all projects;
// run now starts one and keeps its slot; a paused project runs nothing on schedule; the history filters.
func TestScheduleShowsEveryTriggerRunsOneNowAndPausesAProject(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	check := harness.NewCatalogCheck(t)
	e.Project("alpha", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	e.Project("beta", harness.TestManifest([]string{harness.AgentCommand("sync", "")}, []string{`{"command": "sync", "cron": "0 10 * * *"}`}))
	check.View(t, e.Read("", "schedule", nil))
	// Next is a row a chain, its buttons acting on it; a paused one stands in Paused and drafts.
	type line struct {
		ID           any
		What, Meta   string
		When         any
		Actions      []map[string]any
		Next, Paused bool
	}
	block := func() []line {
		v := e.View("", "schedule", nil)
		var out []line
		for _, r := range v.Block("Next runs").Rows() {
			out = append(out, line{ID: r.ID, What: fmt.Sprint(r.Cells[1]), When: r.Cells[0], Actions: r.Actions, Next: true})
		}
		if p := v.Find("Paused and drafts"); p != nil && p.Data != nil {
			for _, it := range p.Items() {
				out = append(out, line{ID: it.ID, What: it.Title, Meta: it.Meta, Actions: it.Actions, Paused: true})
			}
		}
		return out
	}
	find := func(project string) line {
		t.Helper()
		var ts []struct{ ID int64 }
		e.Must("deck.triggers_list", map[string]any{"project": project}, &ts)
		items := block()
		for _, it := range items {
			if fmt.Sprint(it.ID) == fmt.Sprint(ts[0].ID) {
				return it
			}
		}
		t.Fatalf("no trigger of %s in %+v", project, items)
		return line{}
	}
	state := func(project string) (word, last, next string) {
		var ts []struct {
			Word      string `json:"word"`
			LastWord  string `json:"last_word"`
			NextRunAt string `json:"next_at"`
		}
		e.Must("deck.triggers_list", map[string]any{"project": project}, &ts)
		return ts[0].Word, ts[0].LastWord, ts[0].NextRunAt
	}
	button := func(it line, verb string) map[string]any {
		t.Helper()
		for _, a := range it.Actions {
			if a["verb"] == verb || a["label"] == verb {
				return a
			}
		}
		t.Fatalf("the line has no %s: %+v", verb, it.Actions)
		return nil
	}
	press := func(a map[string]any, out any) {
		t.Helper()
		code, body := e.Press(a)
		if code != 200 || out != nil && json.Unmarshal(body, out) != nil {
			t.Fatalf("%s: %d %s", a["command"], code, body)
		}
	}
	job := find("alpha")
	if beta := find("beta"); !job.Next || !beta.Next || job.What != "job" || job.When == nil {
		t.Fatalf("every trigger of every project with what it runs and when next: %+v", block())
	}
	if model := button(job, "Change the model"); model["command"] != "deck.assignment_set" || model["input"] != "model" {
		t.Fatalf("the model of a trigger is picked in its line: %+v", model)
	}
	_, _, next := state("alpha")

	var started struct{ Process int64 }
	press(button(job, "run_now"), &started)
	e.WaitState(started.Process, "done")
	if _, last, now := state("alpha"); !strings.HasPrefix(last, "done · ") || now != next {
		t.Fatalf("run now starts the command, keeps its slot and says when it ran: %s %s", last, now)
	}
	if open := button(find("alpha"), "open"); fmt.Sprint(open["record"]) != fmt.Sprint(started.Process) {
		t.Fatalf("the trigger links its last run: %+v", open)
	}

	e.Must("deck.project_pause", map[string]any{"project": "alpha", "paused": true}, nil)
	if word, _, _ := state("alpha"); word != "module paused" || !find("alpha").Paused || !strings.Contains(find("alpha").Meta, "module paused") || button(find("alpha"), "resume")["command"] != "deck.project_pause" {
		t.Fatalf("a paused project's triggers say why: %s %+v", word, find("alpha"))
	}
	e.Clock.Add(26 * time.Hour)
	e.Schedule()
	e.Until("beta on its schedule", func() bool { return e.CountOf("sync") >= 1 })
	e.Settle()
	if n := e.CountOf("job"); n != 1 {
		t.Fatalf("a paused project runs nothing on schedule, only what the owner ran: %d", n)
	}
	e.Must("deck.project_pause", map[string]any{"project": "alpha", "paused": false}, nil)
	if pause := button(find("alpha"), "pause"); pause["screen"] != "schedule" {
		t.Fatalf("pause opens the dialog of its term: %+v", pause)
	}
	var alpha []struct{ ID int64 }
	e.Must("deck.triggers_list", map[string]any{"project": "alpha"}, &alpha)
	press(map[string]any{"command": "deck.trigger_pause", "params": map[string]any{"trigger": alpha[0].ID, "paused": true}}, nil)
	if word, _, _ := state("alpha"); word != "paused" {
		t.Fatalf("a trigger pauses alone: %s", word)
	}
	press(button(find("alpha"), "resume"), nil)
	if word, _, _ := state("alpha"); word != "on" {
		t.Fatalf("a trigger resumes: %s", word)
	}

	history := e.ScreenBlock("", "schedule", "History", map[string]any{"tab": "Runs", "params": `{"project": "alpha"}`})
	hrows := harness.BlockData[[]harness.ScreenRow](t, history["rows"])
	if len(hrows) != 1 || !slices.Contains(hrows[0].Cells, "alpha") {
		t.Fatalf("the history filters by project: %+v", hrows)
	}
	if states := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("", "schedule", "History", map[string]any{"tab": "Runs", "params": `{"state": "error"}`})["rows"]); len(states) != 0 {
		t.Fatalf("the history filters by state: %+v", states)
	}
	e.Refused("deck.trigger_run", map[string]any{"trigger": 999}, 404, "no trigger")
}

// TestRunNowReturnsTheRunStillGoing: a second run now while the first goes gives that run.
func TestRunNowReturnsTheRunStillGoing(t *testing.T) {
	t.Parallel()
	gate := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "job" {
			select {
			case <-gate:
			case <-ctx.Done():
			}
		}
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}), harness.WithClock())

	e.Project("alpha", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	job := e.Triggers()[0].ID
	var first, second struct{ Process int64 }
	e.Must("deck.trigger_run", map[string]any{"trigger": job}, &first)
	e.Must("deck.trigger_run", map[string]any{"trigger": job}, &second)
	if first.Process == 0 || second.Process != first.Process || e.CountOf("job") != 1 {
		t.Fatalf("run now while the run goes gives that run: %d %d", first.Process, second.Process)
	}
	for _, tr := range e.Triggers() {
		if tr.ID == job && tr.Last != first.Process {
			t.Fatalf("a run now is the last run of its trigger: %+v", tr)
		}
	}
	close(gate)
	e.WaitState(first.Process, "done")
}

// TestRunNowTakesACommandOnlyTriggersCallAndTheScheduleHearsAboutRuns: run now has the trigger's rights, and
// a run of a trigger tells the schedule to read its next run and last result again.
func TestRunNowTakesACommandOnlyTriggersCallAndTheScheduleHearsAboutRuns(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	own := strings.Replace(harness.AgentCommand("digest", ""), `"executor": {`, `"callers": ["trigger"], "executor": {`, 1)
	e.Project("alpha", harness.TestManifest([]string{own}, []string{`{"command": "digest", "cron": "0 9 * * *"}`}))
	tr := e.Triggers()[0]
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := e.Events(ctx)
	var started struct{ Process int64 }
	e.Must("deck.trigger_run", map[string]any{"trigger": tr.ID}, &started)
	e.WaitState(started.Process, "done")
	harness.WaitEvent(t, stream, events.Event{Topic: "triggers"})
	e.Clock.Add(2 * time.Hour)
	e.Schedule()
	e.Until("the scheduled run", func() bool { return e.CountOf("digest") == 2 })
	harness.WaitEvent(t, stream, events.Event{Topic: "triggers"})
}

func TestTriggerParamsKeepLargeIntegers(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle), harness.WithClock())
	m := strings.Replace(harness.CalcManifest, `"executor": {"type": "agent", "prompt": "OLD PROMPT"}}]`,
		`"executor": {"type": "agent", "prompt": "OLD PROMPT"}}],
  "triggers": [{"command": "calc", "cron": "0 9 * * *", "params": {"n": 9007199254740993}}]`, 1)
	e.Project("nums", m)
	e.Clock.Add(48 * time.Hour)
	e.App.Scheduler.Tick(context.Background())
	e.App.Runner.Wait()
	ps := e.Procs()
	if len(ps) != 1 || ps[0].Project != "nums" {
		t.Fatalf("trigger params reach the command exactly: %+v", ps)
	}
	if got, _ := e.App.Store.Q.GetProcess(context.Background(), ps[0].ID); !strings.Contains(got.Input, "9007199254740993") {
		t.Fatalf("trigger params reach the command exactly: %s", got.Input)
	}
}

// TestAScheduledRunThatFailsToStartSaysWhy: a cron trigger whose start fails shows the reason in the health of its
// project until a run of it starts.
func TestAScheduledRunThatFailsToStartSaysWhy(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	text := strings.Replace(harness.TestManifest([]string{harness.AgentCommand("remind", "")}, []string{`{"command": "remind", "cron": "0 * * * *"}`}),
		`"prompt": "Do remind."`, `"prompt_file": "prompts/remind.md"`, 1)
	e.Project("later", text)
	e.Clock.Add(time.Hour)
	e.Schedule()
	if h := e.WaitHealth("trigger:later.remind", "error"); !strings.Contains(h.Error, "prompts/remind.md") || e.CountOf("remind") != 0 {
		t.Fatalf("the health of the project says why it did not start: %+v", h)
	}
	e.Must("deck.document_save", map[string]any{"project": "later", "name": "prompts/remind.md", "kind": "prompt", "text": "Remind."}, nil)
	e.Clock.Add(time.Hour)
	e.Schedule()
	e.Until("the run once it starts", func() bool { return e.CountOf("remind") == 1 })
	for _, h := range e.Health() {
		if h.Subject == "trigger:later.remind" {
			t.Fatalf("the health row goes once it starts: %+v", h)
		}
	}
}

// TestEnablingADraftClearsWhyItsTriggersDidNotStart: a schedule of a draft does not start and says why in health;
// once the owner enables the project the reason is gone, and so is the red row.
func TestEnablingADraftClearsWhyItsTriggersDidNotStart(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	_, tok := e.Token("terminal", "deck.*")
	m := harness.TestManifest([]string{harness.AgentCommand("remind", "")}, []string{`{"command": "remind", "cron": "0 * * * *"}`})
	if code, out := e.As(tok).Call("deck.project_create", map[string]any{"name": "later", "manifest": m}); code != 200 {
		t.Fatalf("project_create: %d %s", code, out)
	}
	e.Clock.Add(time.Hour)
	e.Schedule()
	if h := e.WaitHealth("trigger:later.remind", "error"); !strings.Contains(h.Error, "draft") {
		t.Fatalf("a schedule of a draft says why it did not start: %+v", h)
	}
	e.Must("deck.project_enable", map[string]any{"project": "later", "revision": e.ProjectRow("later").Revision}, nil)
	for _, h := range e.Health() {
		if h.Subject == "trigger:later.remind" {
			t.Fatalf("enabling the project clears why its schedule did not start: %+v", h)
		}
	}
}

// TestAHungToolIsSeenAndStopsAtItsCeiling: a tool call that does not answer holds a ceiling like a script; a cron slot
// it swallows is a warning in health until a run starts, and the stop at the ceiling is an error.
func TestAHungToolIsSeenAndStopsAtItsCeiling(t *testing.T) {
	t.Parallel()
	slow := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { <-r.Context().Done() })
	e := harness.New(t, harness.WithClock())
	e.Project("feed", harness.Declared(harness.Manifest(fmt.Sprintf(`{"commands": [{"name": "fetch", "title": "Fetch", "description": "Fetches the feed.",
	  "executor": {"type": "tool", "tool": "pull"}}],
	  "tools": {"http": [{"name": "pull", "description": "Pulls the feed", "method": "GET", "url": "%s/feed"}]},
	  "triggers": [{"command": "fetch", "cron": "0 9 * * *"}]}`, slow.URL))))
	e.Clock.Add(time.Hour)
	e.Schedule()
	e.Until("the first run", func() bool { return e.CountOf("fetch") == 1 })
	id := e.Procs()[0].ID
	e.Until("the call at the service", func() bool { return len(slow.Requests()) == 1 })
	if e.Proc(id).Deadline == "" {
		t.Fatalf("a tool call holds a ceiling: %+v", e.Proc(id))
	}
	e.Clock.Add(24 * time.Hour)
	e.Schedule()
	if h := e.WaitHealth("trigger:feed.fetch", "warning"); !strings.Contains(h.Error, fmt.Sprint(id)) || e.CountOf("fetch") != 1 {
		t.Fatalf("a slot the run still going swallowed is a warning naming that run: %+v", h)
	}
	e.Tick()
	if got := e.WaitState(id, "error"); !strings.Contains(got.Error, "ceiling") {
		t.Fatalf("a stop at the ceiling is an error, not a stop of the owner: %+v", got)
	}
	e.Clock.Add(24 * time.Hour)
	e.Schedule()
	e.Until("the next run", func() bool { return e.CountOf("fetch") == 2 })
	for _, h := range e.Health() {
		if h.Subject == "trigger:feed.fetch" {
			t.Fatalf("the warning goes once a run starts: %+v", h)
		}
	}
}

// TestRunNowKeepsTheRightsOfItsCaller: a token runs now only a command it may call itself, and only the owner
// runs a command of a paused project now.
func TestRunNowKeepsTheRightsOfItsCaller(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("alpha", harness.TestManifest([]string{harness.AgentCommand("c1", "")}, []string{`{"command": "c1", "cron": "0 9 * * *"}`}))
	job := e.Triggers()[0].ID
	_, narrow := e.TokenWith(map[string]any{"name": "narrow", "commands": []string{"deck.trigger_run"}})
	if code, out := e.As(narrow).Call("deck.trigger_run", map[string]any{"trigger": job}); code != 403 || e.CountOf("c1") != 0 {
		t.Fatalf("a token that may not call the command does not run it now: %d %s, %d runs", code, out, e.CountOf("c1"))
	}
	_, wide := e.Token("wide", "deck.trigger_run", "alpha.*")
	if code, out := e.As(wide).Call("deck.trigger_run", map[string]any{"trigger": job}); code != 200 || e.CountOf("c1") != 1 {
		t.Fatalf("a token that may call the command runs it now: %d %s", code, out)
	}
	e.Must("deck.project_pause", map[string]any{"project": "alpha", "paused": true}, nil)
	master := registry.Actor{Kind: registry.Master, Workspace: 1}
	if _, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: master, Command: "deck.trigger_run", Input: []byte(fmt.Sprintf(`{"trigger": %d}`, job))}); err == nil ||
		!strings.Contains(err.Error(), "paused") || e.CountOf("c1") != 1 {
		t.Fatalf("the master does not run a command of a paused project now: %v, %d runs", err, e.CountOf("c1"))
	}
	e.Settle()
	var started struct{ Process int64 }
	e.Must("deck.trigger_run", map[string]any{"trigger": job}, &started)
	if e.WaitState(started.Process, "done"); e.CountOf("c1") != 2 {
		t.Fatalf("the owner runs it now in a pause: %d runs", e.CountOf("c1"))
	}
}

// TestAScheduleThatFailedIsFixedByALaterRunOfTheSameWork: the last run of a trigger that failed stops being red once
// a run of the same command with the same input works, as in the cockpit.
func TestAScheduleThatFailedIsFixedByALaterRunOfTheSameWork(t *testing.T) {
	t.Parallel()
	var fail atomic.Bool
	fail.Store(true)
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result {
		if fail.Load() {
			return provider.Fail(fault.TaskFailed, "down")
		}
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}), harness.WithClock())

	p := e.Project("alpha", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	last := func() (string, string) {
		var ts []struct {
			LastWord string `json:"last_word"`
			LastTone string `json:"last_tone"`
		}
		e.Must("deck.triggers_list", map[string]any{"project": "alpha"}, &ts)
		return ts[0].LastWord, ts[0].LastTone
	}
	var started struct{ Process int64 }
	e.Must("deck.trigger_run", map[string]any{"trigger": e.Triggers()[0].ID}, &started)
	e.WaitState(started.Process, "error")
	if _, tone := last(); tone != "error" {
		t.Fatalf("a schedule whose last run failed is red: %s", tone)
	}
	fail.Store(false)
	e.WaitState(e.Run(p, "job"), "done")
	if word, tone := last(); tone != "muted" || !strings.HasPrefix(word, "failed, fixed since · ") {
		t.Fatalf("a later run of the same work that went well fixes the schedule too: %s %s", word, tone)
	}
}

// TestTheScheduleReadsInTheOrderOfADay: what runs by itself stands by its next run under the heading of its day, each
// command followed by the commands that run after it, in their order; what is paused at the end.
func TestTheScheduleReadsInTheOrderOfADay(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("day", harness.TestManifest(
		[]string{harness.AgentCommand("late", ""), harness.AgentCommand("early", ""), harness.AgentCommand("then", harness.ProcessField), harness.AgentCommand("last", harness.ProcessField),
			harness.AgentCommand("aside", harness.ProcessField), harness.AgentCommand("night", ""), harness.AgentCommand("after_night", harness.ProcessField)},
		[]string{`{"command": "late", "cron": "0 18 * * *"}`, `{"command": "early", "cron": "0 7 * * *"}`, `{"command": "early", "cron": "0 20 * * *"}`,
			`{"command": "last", "after": "then"}`, `{"command": "then", "after": "early"}`, `{"command": "aside", "after": "early"}`,
			`{"command": "night", "cron": "0 23 * * *"}`, `{"command": "after_night", "after": "night"}`}))
	type row struct {
		ID           int64
		Command, Day string
		Order        string
		Step         int
		Paused, Held bool
	}
	var ts []row
	e.Must("deck.triggers_list", map[string]any{"project": "day"}, &ts)
	for _, tr := range ts {
		if tr.Command == "night" {
			e.Must("deck.trigger_pause", map[string]any{"trigger": tr.ID, "paused": true}, nil)
		}
	}
	e.Must("deck.triggers_list", map[string]any{"project": "day"}, &ts)
	slices.SortStableFunc(ts, func(a, b row) int { return strings.Compare(a.Order, b.Order) })
	var got []string
	for _, tr := range ts {
		name := tr.Command
		if tr.Step > 0 {
			name = strings.Repeat("\u00a0\u00a0", tr.Step-1) + "↳ " + name
		}
		got = append(got, tr.Day+": "+name)
	}
	// The clock stands at 08:00: early runs at 20:00 today before 07:00 tomorrow, its chain under the run that comes first.
	want := []string{"Today: late", "Today: early", "Today: ↳ aside", "Today: ↳ then", "Today: \u00a0\u00a0↳ last", "Tomorrow: early",
		"Paused or a draft: night", "Paused or a draft: ↳ after_night"}
	if !slices.Equal(got, want) {
		t.Fatalf("the schedule goes by the next run under its day, a chain under its first schedule, what is paused last: %q, not %q", got, want)
	}
}

// TestASlotOfATriggerStartsOnce: a slot a trigger ran is not run again when its trigger comes to that slot again, as
// when its row is put back to it; the next slot runs.
func TestASlotOfATriggerStartsOnce(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("daily", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	e.Clock.Add(25 * time.Hour)
	var slot string
	// The slot the trigger runs now, which deck shows nowhere.
	e.SQLRow(`SELECT next_run_at FROM "trigger" WHERE command = 'job'`).Scan(&slot)
	e.Schedule()
	e.Until("the run of the slot", func() bool { return e.CountOf("job") == 1 })
	e.Settle()
	// The trigger at the slot it ran, as a base put back to before that run had it.
	e.SQL(`UPDATE "trigger" SET next_run_at = ? WHERE command = 'job'`, slot)
	e.Schedule()
	e.Settle()
	if n := e.CountOf("job"); n != 1 {
		t.Fatalf("the slot that ran starts no second run: %d runs", n)
	}
	e.Clock.Add(24 * time.Hour)
	e.Schedule()
	e.Until("the run of the next slot", func() bool { return e.CountOf("job") == 2 })
}

// TestTheOwnersZoneSetsTheClockOfSchedules: a schedule runs by the wall clock of the zone the owner set, moved there
// once it is set; a name that is no zone is refused.
func TestTheOwnersZoneSetsTheClockOfSchedules(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("daily", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	e.Refused("deck.setting_set", map[string]any{"name": "time_zone", "value": "Mars/Base"}, 422, "time zone")
	e.Must("deck.setting_set", map[string]any{"name": "time_zone", "value": "Pacific/Kiritimati"}, nil)
	zone, _ := time.LoadLocation("Pacific/Kiritimati")
	var next string
	// The next slot of the schedule, which the schedule screen shows by the time of day alone.
	e.SQLRow(`SELECT next_run_at FROM "trigger" WHERE command = 'job'`).Scan(&next)
	at, err := time.Parse(time.RFC3339Nano, next)
	if err != nil || at.In(zone).Hour() != 9 || at.In(zone).Minute() != 0 || !at.After(e.Clock.Now()) {
		t.Fatalf("the schedule runs at 9:00 in the owner's zone: %s %v", next, err)
	}
	e.Clock.Add(at.Sub(e.Clock.Now()) + time.Minute)
	e.Schedule()
	e.Until("the run at 9:00 in the zone", func() bool { return e.CountOf("job") == 1 })
}

// TestAScheduleThatWaitsForTheOwnerSaysSo: a cron trigger whose call waits for the owner's yes tells it in the health
// of its project, naming the request, rather than as a run that started nothing; the yes makes the call.
func TestAScheduleThatWaitsForTheOwnerSaysSo(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "n"}`) })
	e := harness.New(t, harness.WithClock())
	e.Project("feed", harness.Manifest(fmt.Sprintf(`{"commands": [
    {"name": "send", "title": "Send", "description": "Sends out.", "executor": {"type": "tool", "tool": "note"}}],
  "triggers": [{"command": "send", "cron": "0 9 * * *"}],
  "tools": {"http": [{"name": "note", "description": "d", "method": "POST", "url": "%s/n"}]},
  "rights": [{"right": "send", "what": ["send", "note"], "why": "sends notes"}]}`, svc.URL)))
	e.Clock.Add(25 * time.Hour)
	e.Schedule()
	a := e.WaitAsk()
	h := e.WaitHealth("trigger:feed.send", "warning")
	if want := fmt.Sprintf("waits for your answer to request #%d", a.ID); !strings.Contains(h.Error, want) || len(svc.Requests()) != 0 {
		t.Fatalf("the schedule's health names the request it waits on (%q): %+v, %d requests", want, h, len(svc.Requests()))
	}
	e.Answer(a.ID, "allow")
	e.Until("the call the yes makes", func() bool { return len(svc.Requests()) == 1 })
	if h := e.HealthRowOf("trigger:feed.send"); h != nil {
		t.Fatalf("the run the yes started takes the warning away: %+v", h)
	}
}

// TestRunsSaysARunOfRunNowByRunNow: a run Run now started, also one the owner's yes made, is by Run now in Runs; a
// slot of the schedule, also one the owner said yes to, is by schedule. spec: SCR-024, DSCR-020
func TestRunsSaysARunOfRunNowByRunNow(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "n"}`) })
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithClock())
	e.Project("daily", harness.TestManifest([]string{harness.AgentCommand("job", "")}, []string{`{"command": "job", "cron": "0 9 * * *"}`}))
	e.Project("feed", harness.Manifest(fmt.Sprintf(`{"commands": [
    {"name": "send", "title": "Send", "description": "Sends out.", "executor": {"type": "tool", "tool": "note"}}],
  "triggers": [{"command": "send", "cron": "0 9 * * *"}],
  "tools": {"http": [{"name": "note", "description": "d", "method": "POST", "url": "%s/n"}]},
  "rights": [{"right": "send", "what": ["send", "note"], "why": "sends notes"}]}`, svc.URL)))
	trigger := func(project string) int64 {
		var ts []struct{ ID int64 }
		e.Must("deck.triggers_list", map[string]any{"project": project}, &ts)
		return ts[0].ID
	}
	sent := func(n int) {
		e.Until(fmt.Sprintf("%d notes sent", n), func() bool {
			var asks []harness.Ask
			e.Must("deck.asks_list", nil, &asks)
			for _, a := range asks {
				e.Answer(a.ID, "allow")
			}
			return len(svc.Requests()) == n
		})
	}

	now := map[int64]bool{}
	var res struct{ Process int64 }
	e.Must("deck.trigger_run", map[string]any{"trigger": trigger("daily")}, &res)
	e.WaitState(res.Process, "done")
	now[res.Process] = true
	e.Clock.Add(25 * time.Hour)
	e.Schedule()
	e.Until("the slot of the schedule", func() bool { return e.CountOf("job") == 2 })
	// Slots missed together start a minute apart.
	e.Clock.Add(time.Minute)
	e.Schedule()
	sent(1)
	e.Must("deck.trigger_run", map[string]any{"trigger": trigger("feed")}, nil)
	sent(2)
	e.Settle()

	var procs []struct {
		ID      int64
		Command string
		RunNow  bool `json:"run_now"`
	}
	e.Must("deck.processes_list", nil, &procs)
	var sends []int64
	for _, p := range procs {
		if p.Command == "send" {
			sends = append(sends, p.ID)
		}
	}
	if len(procs) != 4 || len(sends) != 2 {
		t.Fatalf("two runs of each trigger: %+v", procs)
	}
	// The run of Run now came after the slot's.
	now[slices.Max(sends)] = true
	var labels []string
	cols, _ := e.Read("", "schedule", map[string]any{"tab": "Runs"}).Block("History").Fields["columns"].([]any)
	for _, col := range cols {
		labels = append(labels, fmt.Sprint(col.(map[string]any)["label"]))
	}
	by := slices.Index(labels, "By")
	rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("", "schedule", "History", map[string]any{"tab": "Runs"})["rows"])
	if by < 0 || len(rows) != 4 {
		t.Fatalf("History has a By column and the four runs: %v %+v", labels, rows)
	}
	for _, p := range procs {
		want := map[bool]string{true: "by Run now", false: "by schedule"}[now[p.ID]]
		i := slices.IndexFunc(rows, func(r harness.ScreenRow) bool { return fmt.Sprint(r.ID) == fmt.Sprint(p.ID) })
		if p.RunNow != now[p.ID] || i < 0 || rows[i].Cells[by] != want {
			t.Fatalf("run #%d of %s is %q, run_now %v: %+v", p.ID, p.Command, want, p.RunNow, rows)
		}
	}
}
