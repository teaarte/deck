package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/internal/store"
	"deck2/tests/harness"
)

// emptyRuns starts a module of two scheduled commands: idle always ends empty, busy ends empty but for its run
// number withResult; the master takes failures.
func emptyRuns(t *testing.T, cron string, withResult int64) *harness.Env {
	var busy atomic.Int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "idle":
			return provider.Result{Structured: json.RawMessage(`null`)}
		case "busy":
			if busy.Add(1) == withResult {
				return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
			}
			return provider.Result{Structured: json.RawMessage(`null`)}
		}
		return provider.Result{Text: "ok"}
	}), harness.WithClock())
	e.Project("feeds", harness.Nullable(harness.TestManifest(
		[]string{harness.AgentCommand("idle", ""), harness.AgentCommand("busy", "")},
		[]string{`{"command": "idle", "cron": "` + cron + `"}`, `{"command": "busy", "cron": "` + cron + `"}`})))
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": false}, nil)
	return e
}

// runEmpty moves the clock by step and runs what the schedule has due, n times.
func runEmpty(e *harness.Env, step time.Duration, n int) {
	for range n {
		e.Clock.Add(step)
		e.Schedule()
		e.Settle()
	}
}

// emptyIncidents are the master's on_error runs of incident runs_empty of a command of feeds.
func emptyIncidents(t *testing.T, e *harness.Env, command string) int {
	n := 0
	for _, p := range e.RunsOf("master", "on_error") {
		in := harness.ProcessInput(t, e, p.ID)
		if in["kind"] == "incident" && in["type"] == "runs_empty" && in["project"] == "feeds" && in["command"] == command {
			n++
		}
	}
	return n
}

// TestAScheduledCommandEmptySevenTimesReachesTheMaster: a daily command that ends empty seven runs in a row is handed
// to the master once a streak; one that has a result on its seventh run is not.
func TestAScheduledCommandEmptySevenTimesReachesTheMaster(t *testing.T) {
	t.Parallel()
	e := emptyRuns(t, "0 9 * * *", 7)
	e.Clock.Add(time.Hour)
	e.Schedule()
	e.Settle()
	runEmpty(e, 24*time.Hour, 5)
	if n := e.CountOf("idle"); n != 6 || emptyIncidents(t, e, "idle") != 0 {
		t.Fatalf("six empty runs of a daily command are no incident: %d runs, %d incidents", n, emptyIncidents(t, e, "idle"))
	}
	runEmpty(e, 24*time.Hour, 1)
	e.Until("the seventh empty run reaches the master", func() bool { return emptyIncidents(t, e, "idle") == 1 })
	runEmpty(e, 24*time.Hour, 1)
	if n, m := e.CountOf("idle"), emptyIncidents(t, e, "idle"); n != 8 || m != 1 {
		t.Fatalf("an eighth empty run adds no incident to its streak: %d runs, %d incidents", n, m)
	}
	if n := emptyIncidents(t, e, "busy"); n != 0 {
		t.Fatalf("a run with a result ends the streak of six: %d incidents", n)
	}
}

// TestAnHourlyCommandEmptyThreeTimesReachesTheMaster: a command that runs every hour is handed over at its third
// empty run in a row.
func TestAnHourlyCommandEmptyThreeTimesReachesTheMaster(t *testing.T) {
	t.Parallel()
	e := emptyRuns(t, "0 * * * *", 3)
	runEmpty(e, time.Hour, 2)
	if n := emptyIncidents(t, e, "idle"); n != 0 || e.CountOf("idle") != 2 {
		t.Fatalf("two empty runs of an hourly command are no incident: %d runs, %d incidents", e.CountOf("idle"), n)
	}
	runEmpty(e, time.Hour, 1)
	e.Until("the third empty run reaches the master", func() bool { return emptyIncidents(t, e, "idle") == 1 })
	runEmpty(e, time.Hour, 2)
	if n, m := e.CountOf("idle"), emptyIncidents(t, e, "idle"); n != 5 || m != 1 || emptyIncidents(t, e, "busy") != 0 {
		t.Fatalf("one incident a streak, none for a command whose third run had a result: %d runs, %d and %d incidents",
			n, m, emptyIncidents(t, e, "busy"))
	}
}

// TestAnEmptyStreakReachesTheMasterInTheHourOfAnotherIncident: another incident of the same command handed to the
// master within the hour does not swallow the streak of empty runs.
func TestAnEmptyStreakReachesTheMasterInTheHourOfAnotherIncident(t *testing.T) {
	t.Parallel()
	e := emptyRuns(t, "0 * * * *", 3)
	runEmpty(e, time.Hour, 2)
	// The row deck leaves when it hands the master, half an hour before the third run, an incident of idle that still
	// ran after its result.
	e.SQL(`INSERT INTO master_handover (workspace_id, key, project_id, command, kind, type, about, state, at)
		VALUES (1, ?, ?, 'idle', 'incident', 'result_running', (SELECT MAX(id) FROM process WHERE command = 'idle'), 'noted', ?)`,
		fmt.Sprintf("%d.incident.idle", e.ProjectID("feeds")), e.ProjectID("feeds"), store.Time(e.Clock.Now().Add(30*time.Minute)))
	runEmpty(e, time.Hour, 1)
	e.Until("the third empty run reaches the master", func() bool { return emptyIncidents(t, e, "idle") == 1 })
}
