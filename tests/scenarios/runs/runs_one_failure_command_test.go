package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/store"
	"deck2/internal/upgrade"
	"deck2/tests/harness"
)

// The master has one command for a failure of any kind, on_error with the kind in its input.

// TestAnIncidentAndAFailureReachTheOneCommand: a failed process and an incident around one each start on_error with
// its kind; the master has no command of incidents of its own. spec: MOD-009, MST-026
func TestAnIncidentAndAFailureReachTheOneCommand(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "job" || c.Command() == "next" {
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		}
		return harness.MasterScript(ctx, c)
	}))
	e.MasterAwake()
	var m struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "master", "name": "manifest.json"}, &m)
	if strings.Contains(m.Text, "on_incident") || strings.Contains(m.Text, `"on": "incident"`) {
		t.Fatal("the master's manifest has no command or trigger of incidents")
	}
	kinds := func() map[string]float64 {
		out := map[string]float64{}
		for _, r := range e.RunsOf("master", "on_error") {
			in := harness.ProcessInput(t, e, r.ID)
			out[fmt.Sprint(in["kind"])] = in["process"].(float64)
		}
		return out
	}

	p := e.Project("work", harness.Declared(harness.PlainManifest))
	failed := e.WaitState(e.Run(p, "work"), "error")
	missing := `{"name": "refused", "title": "Refused", "description": "Labels.", "input": ` + harness.ProcessField + `,
     "executor": {"type": "script", "script": "label"}}`
	man := harness.TestManifest([]string{harness.AgentCommand("job", ""), harness.AgentCommand("next", harness.ProcessField), missing},
		[]string{`{"command": "next", "after": "job"}`, `{"command": "refused", "after": "job"}`})
	chain := e.Project("chain", strings.Replace(man, `"triggers": [`, `"scripts": [{"name": "label", "file": "scripts/label.py", "runtime": "python"}], "triggers": [`, 1))
	job := e.WaitState(e.Run(chain, "job"), "done")
	e.Until("on_error of the failure and of the incident", func() bool { return len(kinds()) == 2 })
	if k := kinds(); k["failed"] != float64(failed.ID) || k["incident"] != float64(job.ID) {
		t.Fatalf("each kind starts on_error with its process: %v", k)
	}
}

// TestAFailureWhileTheRunIsOpenReachesIt: a new error of a project and command within the hour of the master's open run
// reaches that run as deck's message and starts no other; a repeat of an error it knows adds nothing. spec: MOD-009
func TestAFailureWhileTheRunIsOpenReachesIt(t *testing.T) {
	t.Parallel()
	hold, held := make(chan struct{}), make(chan struct{}, 1)
	var mu sync.Mutex
	var resumed []string
	var works atomic.Int32
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "work":
			if works.Add(1)%2 == 0 {
				return provider.Fail(fault.TaskFailed, "the site moved")
			}
			return provider.Fail(fault.TaskFailed, "the site is down")
		case "on_error":
			held <- struct{}{}
			select {
			case <-hold:
			case <-ctx.Done():
			}
			return provider.Result{Text: "looked"}
		case "":
			mu.Lock()
			resumed = append(resumed, c.Req.Prompt)
			mu.Unlock()
		}
		return harness.MasterScript(ctx, c)
	}), harness.WithClock())
	e.MasterAwake()
	p := e.Project("work", harness.Declared(harness.PlainManifest))
	first := e.WaitState(e.Run(p, "work"), "error")
	e.Until("on_error of the first failure", func() bool { return len(e.RunsOf("master", "on_error")) == 1 })
	open := e.RunsOf("master", "on_error")[0]
	<-held
	e.Clock.Add(10 * time.Minute)
	second := e.WaitState(e.Run(p, "work"), "error")
	told := func() int {
		var n int
		// deck's messages of failures to the open run, which the run reads only in its turn.
		e.SQLRow(`SELECT count(*) FROM process_remark WHERE process_id = ? AND author = 'deck'`, open.ID).Scan(&n)
		return n
	}
	e.Until("the open run to hold the second failure", func() bool { return told() == 1 })
	// The first error again, then the second again.
	again := []int64{e.WaitState(e.Run(p, "work"), "error").ID, e.WaitState(e.Run(p, "work"), "error").ID}
	e.Until("the repeats to be heard", func() bool {
		// The hooks of a closed process, which deck runs once its row of the outbox goes.
		return e.NoRow(`SELECT 1 FROM outbox WHERE kind = 'closed' AND ref IN (?, ?)`, again[0], again[1])
	})
	if n := told(); n != 1 {
		t.Fatalf("a repeat of an error the run knows adds no message: %d", n)
	}
	close(hold)
	e.Until("the open run to hear it", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return slices.ContainsFunc(resumed, func(s string) bool {
			return strings.Contains(s, fmt.Sprintf("another failure of the same project and command came while you work, of process %d", second.ID)) &&
				strings.Contains(s, "the site moved")
		})
	})
	e.Settle()
	if runs := e.RunsOf("master", "on_error"); len(runs) != 1 || harness.ProcessInput(t, e, open.ID)["process"] != float64(first.ID) {
		t.Fatalf("the second failure joins the open run and starts no other: %+v", runs)
	}
}

// TestAFailureOfAPausedModuleDoesNotReachTheOpenRun: once the owner pauses a module, its new error does not reach the
// master's open run of its key. spec: CMD-021, MOD-009
func TestAFailureOfAPausedModuleDoesNotReachTheOpenRun(t *testing.T) {
	t.Parallel()
	hold, held := make(chan struct{}), make(chan struct{}, 1)
	var works atomic.Int32
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "work":
			if works.Add(1) == 1 {
				return provider.Fail(fault.TaskFailed, "the site is down")
			}
			return provider.Fail(fault.TaskFailed, "the site moved")
		case "on_error":
			held <- struct{}{}
			select {
			case <-hold:
			case <-ctx.Done():
			}
			return provider.Result{Text: "looked"}
		}
		return harness.MasterScript(ctx, c)
	}), harness.WithClock())
	defer close(hold)
	e.MasterAwake()
	p := e.Project("work", harness.Declared(harness.PlainManifest))
	e.WaitState(e.Run(p, "work"), "error")
	e.Until("on_error of the first failure", func() bool { return len(e.RunsOf("master", "on_error")) == 1 })
	open := e.RunsOf("master", "on_error")[0]
	<-held
	e.Must("deck.project_pause", map[string]any{"project": "work", "paused": true}, nil)
	e.Clock.Add(10 * time.Minute)
	second := e.WaitState(e.Run(p, "work"), "error").ID
	e.Until("the failure to be heard", func() bool {
		// The hooks of a closed process, which deck runs once its row of the outbox goes.
		return e.NoRow(`SELECT 1 FROM outbox WHERE kind = 'closed' AND ref = ?`, second)
	})
	var told int
	// deck's messages of failures to the open run, which the run reads only in its turn.
	e.SQLRow(`SELECT count(*) FROM process_remark WHERE process_id = ? AND author = 'deck'`, open.ID).Scan(&told)
	if runs := e.RunsOf("master", "on_error"); told != 0 || len(runs) != 1 {
		t.Fatalf("a paused module's failure reaches no run of the master: %d messages, %d runs", told, len(runs))
	}
}

// TestAnIncidentTriggerWarnsOnReadAndIsRefusedOnSave: a trigger on incident an older deck saved still reads, with a
// warning, and a save refuses it. spec: MST-026
func TestAnIncidentTriggerWarnsOnReadAndIsRefusedOnSave(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var m struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "master", "name": "manifest.json"}, &m)
	trigger := `"triggers": [{"command": "on_error", "on": "incident"}, `
	withIncident := strings.Replace(m.Text, `"triggers": [`, trigger, 1)
	if withIncident == m.Text {
		t.Fatal("the master's manifest lost its triggers")
	}
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "master", "manifest": withIncident}); code != 422 || !strings.Contains(string(out), "on incident is gone") {
		t.Fatalf("a save refuses a trigger on incident: %d %s", code, out)
	}
	// A manifest an older deck saved with a trigger on incident.
	e.PlantRevision("master", "manifest.json", withIncident)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "master"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "on incident is gone") }) {
		t.Fatalf("a stored trigger on incident is a warning on read: %v", read.Warnings)
	}
}

// TestTheOwnersModelsOfOnIncidentMoveToOnError: the update moves the owner's assignment of on_incident to on_error
// where on_error has none of that role, and drops the rest. spec: MST-026
func TestTheOwnersModelsOfOnIncidentMoveToOnError(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "deck.db")
	st, err := store.Open(path, time.Now, upgrade.Migrations, store.SyncOff)
	if err != nil {
		t.Fatal(err)
	}
	// The master and the owner's assignments before the update: on_incident of two roles, on_error of one of them.
	for _, q := range []string{`INSERT INTO project (workspace_id, name, builtin) VALUES (1, 'master', 1)`,
		`INSERT INTO assignment (workspace_id, project_id, command, role, models) SELECT 1, id, 'on_incident', 'agent', '["quiet"]' FROM project WHERE builtin = 1`,
		`INSERT INTO assignment (workspace_id, project_id, command, role, models) SELECT 1, id, 'on_incident', 'chat', '["cheap"]' FROM project WHERE builtin = 1`,
		`INSERT INTO assignment (workspace_id, project_id, command, role, models) SELECT 1, id, 'on_error', 'chat', '["kept"]' FROM project WHERE builtin = 1`,
		`DELETE FROM goose_db_version WHERE version_id >= 106`, `ALTER TABLE project DROP COLUMN paused_until`, `ALTER TABLE "trigger" DROP COLUMN paused_until`,
		`ALTER TABLE right_grant ADD COLUMN local INTEGER NOT NULL DEFAULT 0`, `ALTER TABLE right_grant DROP COLUMN addrs`, `ALTER TABLE llm_call DROP COLUMN refused`,
		`ALTER TABLE "trigger" DROP COLUMN empty_runs`, `ALTER TABLE "trigger" DROP COLUMN empty_last`, `ALTER TABLE automation_token DROP COLUMN off`,
		`ALTER TABLE process DROP COLUMN run_now`, `ALTER TABLE process DROP COLUMN failed`} {
		if _, err := st.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	st.Close()
	if st, err = store.Open(path, time.Now, upgrade.Migrations, store.SyncOff); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// The assignments of the master after the update.
	rows, err := st.DB.Query(`SELECT a.command, a.role, a.models FROM assignment a JOIN project j ON j.id = a.project_id WHERE j.builtin = 1 ORDER BY a.command, a.role`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var command, role, models string
		if err := rows.Scan(&command, &role, &models); err != nil {
			t.Fatal(err)
		}
		got = append(got, command+" "+role+" "+models)
	}
	if want := []string{`on_error agent ["quiet"]`, `on_error chat ["kept"]`}; !slices.Equal(got, want) {
		t.Fatalf("the owner's models of on_incident move to on_error where it has none: %v", got)
	}
}
