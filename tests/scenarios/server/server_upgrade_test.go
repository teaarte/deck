package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/app"
	deckhome "deck2/internal/home"
	"deck2/internal/registry"
	"deck2/internal/upgrade"
	"deck2/tests/harness"
)

// olderBase takes the base of e back to an older deck's, which the next start migrates.
func olderBase(e *harness.Env) {
	e.T.Helper()
	// The base of a deck before where untrusted text came from was data, to be migrated.
	e.Rewind(92)
}

// TestAnUpdateKeepsTheBaseItMigrates: a start that migrates the base first keeps it in a snapshot of its own, and the
// steps of docs/install.md, "Restoring a snapshot", put that base back for the deck it was of.
func TestAnUpdateKeepsTheBaseItMigrates(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	h := deckhome.Layout(e.App.Cfg.Home)
	e.Project("kept", harness.PlainManifest)
	olderBase(e)
	var older int64
	// The migration of the base, which deck shows nowhere.
	e.SQLRow(`SELECT max(version_id) FROM goose_db_version`).Scan(&older)
	e = e.Restart()
	var list []struct{ Name, Path string }
	e.Must("deck.snapshots_list", nil, &list)
	if len(list) != 1 || !strings.HasPrefix(list[0].Name, "update-") {
		t.Fatalf("the start that migrated the base kept it first, as update-<time>: %+v", list)
	}
	e.Project("after", harness.PlainManifest)
	e = e.Restart()
	if e.Must("deck.snapshots_list", nil, &list); len(list) != 1 {
		t.Fatalf("a start with nothing to migrate keeps no snapshot: %+v", list)
	}
	// As after a migration failed halfway, the same deck starts on a base to migrate again.
	olderBase(e)
	e = e.Restart()
	if e.Must("deck.snapshots_list", nil, &list); len(list) != 1 {
		t.Fatalf("the same deck starting again keeps the snapshot of the base before its first start: %+v", list)
	}
	e.Stop()

	// docs/install.md, "Restoring a snapshot": deck stopped, its base and journal files go, the base of the snapshot
	// comes in their place.
	for _, f := range []string{"deck.db", "deck.db-wal", "deck.db-shm"} {
		if err := os.Remove(filepath.Join(filepath.Dir(h.DB()), f)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("tar", "-xzf", list[0].Path, "-C", string(h), "state/deck.db").CombinedOutput(); err != nil {
		t.Fatalf("the snapshot holds state/deck.db: %v %s", err, out)
	}
	back := harness.OpenBase(t, h.DB())
	var version int64
	if err := back.QueryRow(`SELECT max(version_id) FROM goose_db_version`).Scan(&version); err != nil || version != older {
		t.Fatalf("the snapshot holds the base before the update, at %d: %d %v", older, version, err)
	}
	var names []string
	rows, err := back.Query(`SELECT name FROM project WHERE name IN ('kept', 'after') ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		names = append(names, n)
	}
	rows.Close()
	back.Close()
	if strings.Join(names, ",") != "kept" {
		t.Fatalf("the base is as it was before the update: %v", names)
	}
}

// TestAnOlderDeckStartsNotOnABaseANewerOneMigrated: a deck whose base a newer deck migrated refuses to start and says
// what to do, rather than run on a schema and manifests it does not know.
func TestAnOlderDeckStartsNotOnABaseANewerOneMigrated(t *testing.T) {
	t.Parallel()
	bin := buildDeck(t)
	e := harness.New(t)
	// A migration of a newer deck.
	e.SQL(`INSERT INTO goose_db_version (version_id, is_applied) VALUES ((SELECT max(version_id) + 1 FROM goose_db_version), 1)`)
	e.Stop()
	// A deck that starts serves until the minute is out.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-addr", "127.0.0.1:0")
	cmd.Env = append(os.Environ(), "DECK_HOME="+e.Home)
	out, err := cmd.CombinedOutput()
	if err == nil || ctx.Err() != nil {
		t.Fatalf("deck refuses to start on a base a newer deck migrated: %v\n%s", err, out)
	}
	for _, want := range []string{"a newer deck", "update-", "Restoring a snapshot"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("the refusal says what happened and what to do (%q):\n%s", want, out)
		}
	}
	t.Logf("%s", out)
}

// TestABaseOfADeckBeforeV032DoesNotStart: deck updates from v0.3.2 on; a base of v0.3.2 opens, one of v0.3.1 is
// refused before it is touched, with the way through v0.3.2, and keeps no snapshot. spec: OPS-014, DOPS-013
func TestABaseOfADeckBeforeV032DoesNotStart(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	home := e.App.Cfg.Home
	// The base of v0.3.2: its last migration is 90.
	e.Rewind(91)
	e = e.Restart()
	// The migrations of a base v0.3.1 left, its last 80, which deck shows nowhere.
	e.SQL(`DELETE FROM goose_db_version WHERE version_id > 80`)
	// The last migrations of v0.3.1 as its base lists them.
	e.SQL(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (79, 1), (80, 1)`)
	e.Stop()
	_, err := app.New(app.Config{Home: home}, &harness.Fake{})
	if err == nil || !strings.Contains(err.Error(), "before v0.3.2 (migration 80)") || !strings.Contains(err.Error(), "update it to v0.3.2 first") {
		t.Fatalf("a base of v0.3.1 is refused with the way through v0.3.2: %v", err)
	}
	snaps, _ := filepath.Glob(filepath.Join(deckhome.Layout(home).State(), "backups", "update-*"))
	if len(snaps) != 1 {
		t.Fatalf("the base of v0.3.2 was kept once as it opened, the refused one not: %v", snaps)
	}
}

// oldWhy is a why format 17 of v0.3.2 wrote for a right it carried over from format 16.
const oldWhy = "its domains in format 16"

// TestAStartRewritesWhatV032Wrote: a message of deck that named its ask or run in its key keeps them in its state, and a
// why of v0.3.2's format 17 becomes the one deck writes now. spec: OPS-014, MOD-004
func TestAStartRewritesWhatV032Wrote(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("old", harness.Manifest(`{"rights": [{"right": "network", "what": ["example.com"], "why": "`+oldWhy+`"}]}`))
	// A topic and the messages of deck v0.3.2 wrote in it, which deck shows nowhere.
	e.SQL(`INSERT INTO chat_topic (id, workspace_id, title) VALUES (900, 1, 'older')`)
	// The messages with their ask and run in their keys, as v0.3.2 wrote them.
	e.SQL(`INSERT INTO chat_message (topic_id, role, text, context, process_id, retry_key) VALUES
		(900, 'deck', 'waits', '{"state":"waiting"}', 7, 'deck:7:ask:12'),
		(900, 'deck', 'done', '', 7, 'deck:7:end:2026-11-01T00:00:00.000Z')`)
	// The base before the migration that rewrites them.
	e.Rewind(108)
	e = e.Restart()
	var ask int64
	var state, run string
	// The state of the messages, which deck shows nowhere.
	e.SQLRow(`SELECT json_extract(context, '$.ask'), json_extract(context, '$.state') FROM chat_message WHERE text = 'waits'`).Scan(&ask, &state)
	// The state of the message of the end, which deck shows nowhere.
	e.SQLRow(`SELECT json_extract(context, '$.run') FROM chat_message WHERE text = 'done'`).Scan(&run)
	if ask != 12 || state != "waiting" || run != "2026-11-01T00:00:00.000Z" {
		t.Fatalf("the ask and the run of the key are in the state: %d %q %q", ask, state, run)
	}
	var doc struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "old", "name": "manifest.json"}, &doc)
	if strings.Contains(doc.Text, oldWhy) || !strings.Contains(doc.Text, upgrade.Carried) {
		t.Fatalf("the why of v0.3.2 is the one deck writes now: %s", doc.Text)
	}
}

// TestAnImportOfV032GetsTheWhysDeckWritesNow: a module exported by v0.3.2 in format 17 imports with the why deck writes
// for a right carried over, not the one v0.3.2 wrote. spec: MOD-004, DMOD-004
func TestAnImportOfV032GetsTheWhysDeckWritesNow(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	dir := t.TempDir()
	m := `{"version": 17, "rights": [{"right": "network", "what": ["example.com"], "why": "` + oldWhy + `"}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(m), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.project_import", map[string]any{"folder": dir, "name": "exported"}, nil)
	var doc struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "exported", "name": "manifest.json"}, &doc)
	if strings.Contains(doc.Text, oldWhy) || !strings.Contains(doc.Text, upgrade.Carried) {
		t.Fatalf("the module of v0.3.2 is stored with the why deck writes now: %s", doc.Text)
	}
}

// TestAnAskFrozenByAnOlderDeckStillAnswers: an ask frozen with "caller" and a key kept with its data alone are raised
// by the start: the owner's yes makes the call once, the key answers as done.
func TestAnAskFrozenByAnOlderDeckStillAnswers(t *testing.T) {
	t.Parallel()
	var sent atomic.Int64
	out := harness.Sends(registry.Def("send_out", "Send out", "Sends something outside deck.", registry.OwnerSide,
		func(context.Context, registry.Actor, struct{}) (any, error) {
			sent.Add(1)
			return map[string]any{"sent": true}, nil
		}))
	e := harness.New(t, harness.WithConfig(func(c *app.Config) { c.Commands = append(c.Commands, out) }))
	_, tok := e.Token("terminal", "deck.*")
	code, body := e.As(tok).Call("deck.send_out", map[string]any{})
	var held struct{ Waiting int64 }
	if code != 200 || json.Unmarshal(body, &held) != nil || held.Waiting == 0 {
		t.Fatalf("the call waits for the owner: %d %s", code, body)
	}
	e.Pressing("older").Must("deck.send_out", map[string]any{}, nil)
	// The ask as a deck before v0.3.2 wrote it.
	e.SQL(`UPDATE ask SET payload = json_remove(json_set(payload, '$.caller', json(json_extract(payload, '$.who'))), '$.who') WHERE id = ?`, held.Waiting)
	// The key as a deck before v0.3.2 kept it.
	e.SQL(`UPDATE call_key SET result = json_extract(result, '$.data') WHERE key = 'older'`)
	// The base before the migration that raises them, which deck shows nowhere.
	e.Rewind(98)
	e = e.Restart()
	var effect string
	// The key as the start left it, which deck shows nowhere.
	e.SQLRow(`SELECT json_extract(result, '$.effect') FROM call_key WHERE key = 'older'`).Scan(&effect)
	if effect != "done" {
		t.Fatalf("the start gives the key the effect done: %q", effect)
	}
	e.Answer(held.Waiting, "allow")
	if n := sent.Load(); n != 2 {
		t.Fatalf("the owner's yes makes the call once, beside the owner's own call: %d", n)
	}
	code, body = e.Pressing("older").Call("deck.send_out", map[string]any{})
	if code != 200 || !strings.Contains(string(body), `"sent":true`) || sent.Load() != 2 {
		t.Fatalf("the key answers with what its call gave, not made again: %d %s, %d calls", code, body, sent.Load())
	}
}

// TestSecretsSetAsideByV02StayAndAreNamed: a secrets/<ws>/~before folder a v0.2.0 deck left is neither moved nor
// removed; one health row names it with how the owner removes it, and goes once it is gone. spec: OPS-014, DOPS-013
func TestSecretsSetAsideByV02StayAndAreNamed(t *testing.T) {
	home := t.TempDir()
	e := harness.New(t, harness.WithHome(home))
	before := filepath.Join(deckhome.Layout(home).Secrets(1), "~before")
	left := filepath.Join(before, "films", "svc")
	if err := os.MkdirAll(filepath.Dir(left), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(left, []byte("value-set-aside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e = e.Restart()

	row := e.HealthRowOf("secrets:before")
	text := fmt.Sprint(row["error"], row["text"])
	if row == nil || row["status"] != "warning" || !strings.Contains(text, "rm -r "+before) {
		t.Fatalf("a health row names the ~before folder and how the owner removes it: %v", row)
	}
	e = e.Restart()
	if b, err := os.ReadFile(left); err != nil || string(b) != "value-set-aside\n" {
		t.Fatalf("the ~before folder stays as it was: %v %q", err, b)
	}
	if e.HealthRowOf("secrets:before") == nil {
		t.Fatal("the row stays while the folder does")
	}

	if err := os.RemoveAll(before); err != nil {
		t.Fatal(err)
	}
	e = e.Restart()
	if row := e.HealthRowOf("secrets:before"); row != nil {
		t.Fatalf("the row goes with the folder: %v", row)
	}
}
