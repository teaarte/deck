package owner

import (
	"testing"
	"time"

	"deck2/tests/harness"
)

// TestLaterOnASignInRowSetsAsideTheAsksOfEveryModule: a sign-in row merged from the asks of two modules goes aside
// whole by one Later, until its time, and comes back as the one row. spec: SCR-036, SCR-041
func TestLaterOnASignInRowSetsAsideTheAsksOfEveryModule(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.Stream(0, "nologin.jsonl")
	e := harness.New(t, harness.WithCLI(c), harness.WithClock())
	for _, name := range []string{"other", "plain"} {
		e.Must("deck.project_create", map[string]any{"name": name, "manifest": harness.Declared(harness.OnLogin(harness.PlainManifest))}, nil)
	}
	e.Grant("other", "login", "claude-code")
	e.WaitState(e.Start("other", "work", nil), "waiting:sign_in")
	e.WaitState(e.Start("plain", "work", nil), "waiting:right")
	// The self-check of the CLI says what a CLI signed out says: its row goes, then the row of a login missing.
	e.SQL(`DELETE FROM health WHERE subject = 'provider:claude-code'`)
	// The row of a login missing, as the self-check writes it.
	e.SQL(`INSERT INTO health (subject, status, error) VALUES ('provider:claude-code', 'needs_login', 'not signed in')`)

	as := oneAsks(e)
	if len(as) != 1 || as[0].Kind != "sign_in" || as[0].Count != 2 {
		t.Fatalf("the asks of both modules are one sign-in row: %+v", as)
	}
	var set struct {
		LaterUntil string `json:"later_until"`
	}
	e.Must("deck.ask_later", map[string]any{"ask": as[0].ID, "until": "hour"}, &set)
	if left := oneAsks(e); len(left) != 0 {
		t.Fatalf("Later on the row sets aside the asks of every module in it: %+v", left)
	}
	var aside []laterRow
	e.Must("deck.asks_list", map[string]any{"later": true}, &aside)
	if len(aside) != 1 || !aside[0].Later || aside[0].LaterUntil != set.LaterUntil {
		t.Fatalf("a read of those set aside gives the one row, until its time: %+v", aside)
	}
	e.Clock.Add(time.Hour + time.Minute)
	e.Tick()
	if back := oneAsks(e); len(back) != 1 || back[0].Count != 2 {
		t.Fatalf("at its time the row comes back whole: %+v", back)
	}
}
