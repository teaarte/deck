package providers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	deckhome "deck2/internal/home"
	"deck2/tests/harness"
)

// TestALimitAsksNoSignIn: spec: MDL-012, DMDL-010. The first login at its limit, a second one no check has seen: the
// work waits for the reset and nothing asks to sign in.
func TestALimitAsksNoSignIn(t *testing.T) {
	t.Parallel()
	c := harness.NewCLI(t)
	c.ChecksPass()
	raw, err := os.ReadFile(harness.Testdata("claude/ratelimit_rejected.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	limit := strings.ReplaceAll(string(raw), "1790379000", fmt.Sprint(time.Now().Add(5*time.Hour).Unix()))
	nologin, err := os.ReadFile(harness.Testdata("claude/nologin.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	// The first login's turns meet its limit; a login with no sign-in answers that it needs one.
	for name, text := range map[string]string{"stream.login.good-code-1": limit, "stream.login.": string(nologin)} {
		if err := os.WriteFile(filepath.Join(c.Dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := harness.New(t, harness.WithCLI(c))
	h := deckhome.Layout(e.App.Cfg.Home)
	if err := os.MkdirAll(h.Login("claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.Login("claude"), ".credentials.json"), []byte("good-code-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.connection_set", map[string]any{"name": "claude-code-2", "api": "cli", "agent": "claude-code"}, nil)
	e.Until("the check of the added login to end", func() bool {
		r := e.HealthRowOf("provider:claude-code-2")
		return r != nil && r["status"] != "checking"
	})
	// The added login as no check has seen it yet: no row of its health.
	e.SQL(`DELETE FROM health WHERE subject = 'provider:claude-code-2'`)
	e.Project("plain", harness.Declare(harness.PlainManifest, bothLogins))
	e.UseModels("plain.work", "claude-code", "claude-code-2")

	id := e.Start("plain", "work", nil)
	got := e.WaitState(id, "waiting:limit", "waiting:sign_in", "error", "done")
	if got.State == "error" {
		if next := e.Fault(id).FollowedBy; len(next) == 1 {
			got = e.WaitState(next[0], "waiting:limit", "waiting:sign_in", "error", "done")
		}
	}
	if got.State != "waiting:limit" && (got.State != "done" || lastLogin(c) == "") {
		t.Fatalf("a limit pauses the work until its reset or runs it on a signed-in login: %+v", got)
	}
	for _, a := range e.Asks() {
		if a.Kind == "sign_in" {
			t.Fatalf("a limit asks no sign-in of a login the owner did not lose: %+v", a)
		}
	}
	var today []struct{ Kind, Title, Text string }
	e.Must("deck.today_get", nil, &today)
	for _, l := range today {
		if strings.Contains(l.Title+" "+l.Text, "Sign in") {
			t.Fatalf("Today has no line to sign in: %+v", today)
		}
	}
}
