package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"deck2/internal/app"
	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

func TestAutomationTokenCallsOnlyAllowedCommands(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("notes", harness.PlainManifest)
	id, tok := e.Token("terminal", "deck.projects_list", "deck.manifest_get", "deck.token_create", "deck.project_enable", "notes.*")

	s, err := e.Terminal(tok)
	if err != nil {
		t.Fatal(err)
	}
	names := harness.ToolNames(s)
	for _, want := range []string{"projects_list", "manifest_get", "notes__work"} {
		if !slices.Contains(names, want) {
			t.Fatalf("tool %s must be offered, got %v", want, names)
		}
	}
	for _, not := range []string{"document_save", "token_create", "project_enable", "approve"} {
		if slices.Contains(names, not) {
			t.Fatalf("tool %s must not be offered to this token, got %v", not, names)
		}
	}
	if out, failed := harness.Use(s, "projects_list", map[string]any{}); failed || !strings.Contains(out, `"notes"`) {
		t.Fatalf("an allowed command runs: %s", out)
	}
	if out, failed := harness.Use(s, "document_save", map[string]any{"name": "a.md", "kind": "doc", "text": "x"}); !failed {
		t.Fatalf("a command outside the list is refused over MCP: %s", out)
	}

	if code, out := e.As(tok).Call("deck.manifest_get", map[string]any{"project": "notes"}); code != 200 {
		t.Fatalf("an allowed command runs over the HTTP API: %d %s", code, out)
	}
	if code, out := e.As(tok).Call("deck.document_save", map[string]any{"name": "a.md", "kind": "doc", "text": "x"}); code != 403 || !strings.Contains(string(out), "may not call deck.document_save") {
		t.Fatalf("a command outside the list is refused over the API: %d %s", code, out)
	}
	for _, owners := range []string{"deck.token_create", "deck.project_enable"} {
		if code, out := e.As(tok).Call(owners, map[string]any{"name": "x", "commands": []string{"*"}, "project": "notes"}); code != 403 || !strings.Contains(string(out), "cannot be called by token") {
			t.Fatalf("%s stays the owner's even when listed: %d %s", owners, code, out)
		}
	}
	if code, _ := e.As(tok).Call("deck.screen_get", map[string]any{"screen": "cockpit"}); code != 403 {
		t.Fatalf("a token calls deck.screen_get only when it is listed: %d", code)
	}

	actor := fmt.Sprintf("token:%d", id)
	var mine []harness.JournalRow
	for _, r := range e.Journal() {
		if r.Actor == actor {
			mine = append(mine, r)
		}
	}
	want := []harness.JournalRow{
		{Actor: actor, Tool: "deck.projects_list", Outcome: "done"},
		{Actor: actor, Tool: "deck.manifest_get", Outcome: "done"}, {Actor: actor, Tool: "deck.document_save", Outcome: "rejected"},
		{Actor: actor, Tool: "deck.token_create", Outcome: "rejected"}, {Actor: actor, Tool: "deck.project_enable", Outcome: "rejected"},
		{Actor: actor, Tool: "deck.screen_get", Outcome: "rejected"},
	}
	if !slices.Equal(mine, want) {
		t.Fatalf("every call of the token is in the journal with its actor:\n got %v\nwant %v", mine, want)
	}

	e.Must("deck.token_revoke", map[string]any{"token": id}, nil)
	if out, failed := harness.Use(s, "projects_list", map[string]any{}); !failed {
		t.Fatalf("a revoked token is refused in a live MCP session: %s", out)
	}
	if code, _ := e.As(tok).Call("deck.projects_list", map[string]any{}); code != 401 {
		t.Fatalf("a revoked token is refused over the API: %d", code)
	}
	if _, err := e.Terminal(tok); err == nil {
		t.Fatal("a revoked token cannot open a new MCP session")
	}
	var list []struct {
		ID      int64
		Revoked bool
	}
	e.Must("deck.tokens_list", nil, &list)
	if len(list) != 1 || !list[0].Revoked {
		t.Fatalf("tokens_list shows the revoked token: %+v", list)
	}
	if strings.Contains(fmt.Sprint(e.TokenRows()), tok) {
		t.Fatal("deck stores only a hash of the token")
	}
}

func TestMasterManifestEditIsUndoneFromTheFeed(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("notes", harness.PlainManifest)
	_, tok := e.Token("terminal", "deck.*")
	s, err := e.Terminal(tok)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(harness.PlainManifest, `"title": "Work"`, `"title": "Work hard"`, 1)
	out, failed := harness.Use(s, "manifest_save", map[string]any{"project": "notes", "manifest": edited, "reason": "clearer title"})
	if failed || !strings.Contains(out, `"revision":2`) {
		t.Fatalf("a change that widens nothing applies at once: %s", out)
	}

	var feed []struct {
		ID      int64
		Author  string
		Text    string
		CanUndo bool `json:"can_undo"`
		Undone  bool
	}
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) != 1 || !feed[0].CanUndo || !strings.HasPrefix(feed[0].Author, "token:") ||
		!strings.Contains(feed[0].Text, "changed the manifest of notes: clearer title") {
		t.Fatalf("the change is in done without you: %+v", feed)
	}
	if code, _ := e.As(tok).Call("deck.feed_undo", map[string]any{"entry": feed[0].ID}); code != 403 {
		t.Fatalf("only the owner undoes: %d", code)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": feed[0].ID}, nil)
	var cur struct {
		Manifest string
		Revision int64
	}
	e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
	if cur.Revision != 3 || strings.Contains(cur.Manifest, "Work hard") {
		t.Fatalf("undo returns the manifest as it was, as a new revision: %+v", cur)
	}
	if code, out := e.Call("deck.feed_undo", map[string]any{"entry": feed[0].ID}); code != 409 || !strings.Contains(string(out), "already undone") {
		t.Fatalf("an undone change is not undone twice: %d %s", code, out)
	}

	// A change by the token, found in the feed by its reason.
	change := func(m, reason string) int64 {
		t.Helper()
		if out, failed := harness.Use(s, "manifest_save", map[string]any{"project": "notes", "manifest": m, "reason": reason}); failed {
			t.Fatalf("manifest_save: %s", out)
		}
		e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
		for _, f := range feed {
			if strings.Contains(f.Text, ": "+reason) {
				return f.ID
			}
		}
		t.Fatalf("the change %q is a line: %+v", reason, feed)
		return 0
	}
	well := strings.Replace(harness.PlainManifest, `"Does work"`, `"Does work well"`, 1)
	described := strings.Replace(well, `"title": "Work"`, `"title": "Work hard"`, 1)
	title := change(edited, "title again")
	change(described, "better description")
	e.Must("deck.feed_undo", map[string]any{"entry": title}, nil)
	e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
	if strings.Contains(cur.Manifest, "Work hard") || !strings.Contains(cur.Manifest, "Does work well") {
		t.Fatalf("undo of a change a later change of another part followed takes back only its own part: %s", cur.Manifest)
	}

	harder := strings.Replace(well, `"title": "Work"`, `"title": "Work harder"`, 1)
	title = change(described, "title once more")
	change(harder, "title harder")
	if code, out := e.Call("deck.feed_undo", map[string]any{"entry": title}); code != 409 || !strings.Contains(string(out), "changed after") {
		t.Fatalf("undo of a change whose part changed after is refused: %d %s", code, out)
	}

	n := len(feed)
	e.Must("deck.manifest_save", map[string]any{"project": "notes", "manifest": edited}, nil)
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) != n {
		t.Fatalf("the owner's own changes are not listed: %+v", feed)
	}
}

func TestMasterScriptEditIsUndoneFromTheFeed(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tools", harness.ScriptManifest("run", "", ""))
	e.SaveScript("tools", "scripts/main.py", "print('{}')\n")
	_, tok := e.Token("terminal", "deck.*")
	save := func(name, text string) {
		t.Helper()
		if code, out := e.As(tok).Call("deck.document_save", map[string]any{"project": "tools", "name": name, "kind": "script", "text": text, "reason": "faster"}); code != 200 {
			t.Fatalf("document_save: %d %s", code, out)
		}
	}
	save("scripts/main.py", "print('{\"fast\": true}')\n")
	save("scripts/extra.py", "print('{}')\n")
	var feed []struct {
		ID      int64
		Text    string
		CanUndo bool `json:"can_undo"`
	}
	e.Must("deck.feed_list", map[string]any{"project": "tools", "kind": "change"}, &feed)
	if len(feed) != 2 || feed[0].CanUndo || !feed[1].CanUndo || !strings.Contains(feed[1].Text, "changed script scripts/main.py: faster") {
		t.Fatalf("script changes are listed; a new script has no earlier version: %+v", feed)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": feed[1].ID}, nil)
	var doc struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "tools", "name": "scripts/main.py"}, &doc)
	if doc.Text != "print('{}')\n" {
		t.Fatalf("undo returns the script as it was: %q", doc.Text)
	}
	if code, _ := e.Call("deck.feed_undo", map[string]any{"entry": feed[0].ID}); code != 422 {
		t.Fatalf("a change without an earlier version cannot be undone: %d", code)
	}
	var d struct{ ID int64 }
	e.Must("deck.document_get", map[string]any{"project": "tools", "name": "scripts/main.py"}, &d)
	if code, out := e.As(tok).Call("deck.document_revert", map[string]any{"document": d.ID, "revision": 2}); code != 200 {
		t.Fatalf("document_revert: %d %s", code, out)
	}
	if code, _ := e.As(tok).Call("deck.document_revert", map[string]any{"document": d.ID, "revision": 1, "if_revision": 3}); code != 409 {
		t.Fatalf("if_revision guards a revert: %d", code)
	}
	e.Must("deck.feed_list", map[string]any{"project": "tools", "kind": "change"}, &feed)
	if len(feed) != 3 || !feed[0].CanUndo || !strings.Contains(feed[0].Text, "revert to revision 2") {
		t.Fatalf("a revert by the master is listed too: %+v", feed)
	}
}

func TestEmptyTokenDoesNotOpenTheAPI(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	req, _ := http.NewRequest("POST", e.URL+"/api/commands/deck.projects_list", nil)
	harness.Bearer("")(req)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("empty token must refuse every request, got %d", resp.StatusCode)
	}
}

// TestAChangeWithoutTheOwnerReachesTheBell: a line of the feed written by a change of an agent is heard live.
func TestAChangeWithoutTheOwnerReachesTheBell(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tools", harness.ScriptManifest("run", "", ""))
	e.SaveScript("tools", "scripts/main.py", "print('{}')\n")
	_, tok := e.Token("terminal", "deck.*")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	phone := e.Events(ctx)
	if code, out := e.As(tok).Call("deck.document_save", map[string]any{"project": "tools", "name": "scripts/main.py", "kind": "script", "text": "print(1)\n"}); code != 200 {
		t.Fatalf("document_save: %d %s", code, out)
	}
	harness.WaitEvent(t, phone, events.Event{Topic: "feed"})
	var d struct{ ID int64 }
	e.Must("deck.document_get", map[string]any{"project": "tools", "name": "scripts/main.py"}, &d)
	if code, out := e.As(tok).Call("deck.document_revert", map[string]any{"document": d.ID, "revision": 1}); code != 200 {
		t.Fatalf("document_revert: %d %s", code, out)
	}
	harness.WaitEvent(t, phone, events.Event{Topic: "feed"})
	var m struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "tools"}, &m)
	if code, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "tools", "manifest": strings.Replace(m.Manifest, `An item.`, `An item of the list.`, 1)}); code != 200 {
		t.Fatalf("manifest_save: %d %s", code, out)
	}
	harness.WaitEvent(t, phone, events.Event{Topic: "feed"})
}

// TestASaveOfTheSameTextChangesNothing: saving the text a document has keeps its revision, and a manifest or a
// script saved again without the owner puts no line in the feed.
func TestASaveOfTheSameTextChangesNothing(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("tools", harness.ScriptManifest("run", "", ""))
	e.SaveScript("tools", "scripts/main.py", "print('{}')\n")
	_, tok := e.Token("terminal", "deck.*")
	var before struct{ Revision int64 }
	e.Must("deck.document_get", map[string]any{"project": "tools", "name": "scripts/main.py"}, &before)
	var saved struct{ Revision int64 }
	code, out := e.As(tok).Call("deck.document_save", map[string]any{"project": "tools", "name": "scripts/main.py", "kind": "script", "text": "print('{}')\n"})
	_ = json.Unmarshal(out, &saved)
	if code != 200 || saved.Revision != before.Revision {
		t.Fatalf("the same text keeps the revision %d: %d %s", before.Revision, code, out)
	}
	var m struct {
		Manifest string
		Revision int64
	}
	e.Must("deck.manifest_get", map[string]any{"project": "tools"}, &m)
	if code, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "tools", "manifest": m.Manifest}); code != 200 || !strings.Contains(string(out), fmt.Sprintf(`"revision":%d`, m.Revision)) {
		t.Fatalf("the same manifest keeps revision %d: %d %s", m.Revision, code, out)
	}
	var feed []map[string]any
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) != 0 {
		t.Fatalf("no change is listed: %+v", feed)
	}
}

// TestACallOfATokenThatWaitsForTheOwnerIsKept: an external builtin a token calls waits for the owner like any
// other call, though no project made it, and the owner's yes makes it.
func TestACallOfATokenThatWaitsForTheOwnerIsKept(t *testing.T) {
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
	if code != 200 || json.Unmarshal(body, &held) != nil || held.Waiting == 0 || sent.Load() != 0 {
		t.Fatalf("the call waits for the owner: %d %s", code, body)
	}
	e.Answer(held.Waiting, "allow")
	if sent.Load() != 1 {
		t.Fatal("the owner's yes makes the call")
	}
}

// TestAClearedCallDoesNotClearTheCallsItMakes: the owner's yes clears one call; a command that calls another
// with its own caller does not pass the class rules of the other on that yes: the inner call waits for its own.
func TestAClearedCallDoesNotClearTheCallsItMakes(t *testing.T) {
	t.Parallel()
	var inner atomic.Int64
	var nested registry.Result
	var e *harness.Env
	in := harness.Sends(registry.Def("inner_send", "Send inside", "Sends something outside deck.", registry.OwnerSide,
		func(context.Context, registry.Actor, struct{}) (any, error) {
			inner.Add(1)
			return map[string]any{"sent": true}, nil
		}))
	out := harness.Sends(registry.Def("outer_send", "Send", "Sends and sends again.", registry.OwnerSide,
		func(ctx context.Context, act registry.Actor, _ struct{}) (any, error) {
			nested, _ = e.App.Gateway.Call(ctx, gateway.Call{Who: act, Command: "deck.inner_send", Input: json.RawMessage(`{}`)})
			return map[string]any{"sent": true}, nil
		}))
	e = harness.New(t, harness.WithConfig(func(c *app.Config) { c.Commands = append(c.Commands, in, out) }))
	_, tok := e.Token("terminal", "deck.*")
	code, body := e.As(tok).Call("deck.outer_send", map[string]any{})
	var held struct{ Waiting int64 }
	if code != 200 || json.Unmarshal(body, &held) != nil || held.Waiting == 0 {
		t.Fatalf("the outer call waits for the owner: %d %s", code, body)
	}
	e.Answer(held.Waiting, "allow")
	if inner.Load() != 0 || nested.Effect != registry.Waiting || nested.Ask == held.Waiting {
		t.Fatalf("the yes to the outer call does not make the inner one, which waits for its own: %d calls, %v", inner.Load(), nested)
	}
}

// TestAnAutomationTokenDoesNotListSecretsOrTokens: a token that lists the secrets and tokens of the workspace, or all
// of deck, is refused them; the owner reads them.
func TestAnAutomationTokenDoesNotListSecretsOrTokens(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("mail", harness.PostManifest("https://api.example", ""))
	_, tok := e.Token("terminal", "deck.secrets_list", "deck.tokens_list", "deck.*")
	for name, in := range map[string]map[string]any{"deck.secrets_list": {"project": "mail"}, "deck.tokens_list": {}} {
		e.As(tok).Refused(name, in, 403, "not open to automation tokens")
		e.Must(name, in, nil)
	}
	s, err := e.Terminal(tok)
	if err != nil {
		t.Fatal(err)
	}
	if names := harness.ToolNames(s); slices.Contains(names, "secrets_list") || slices.Contains(names, "tokens_list") || !slices.Contains(names, "projects_list") {
		t.Fatalf("a token is not offered the secrets and tokens: %v", names)
	}
}

// TestARevokedTokenCanBeDeleted: only a revoked token is deleted; the journal keeps its calls, a process its remark
// marked stays marked, and Settings offers the delete button only on the revoked row.
func TestARevokedTokenCanBeDeleted(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("notes", harness.IdeasManifest)
	pid := e.Start("notes", "collect", nil)
	e.WaitState(pid, "done")
	id, tok := e.Token("board", "deck.process_rework")
	if code, out := e.As(tok).Call("deck.process_rework", map[string]any{"process": pid, "remark": "do it as the page says"}); code != 200 {
		t.Fatalf("the token sends the process back: %d %s", code, out)
	}
	var p struct{ Read string }
	e.Must("deck.process_get", map[string]any{"process": pid}, &p)
	if !strings.Contains(p.Read, "a remark of automation token board") {
		t.Fatalf("the token's remark marks the process: %q", p.Read)
	}
	live, _ := e.Token("live", "deck.projects_list")

	e.Refused("deck.token_delete", map[string]any{"token": id}, 409, "revoke it first")
	e.Must("deck.token_revoke", map[string]any{"token": id}, nil)
	cards := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Automation tokens", nil)["items"])
	if len(cards) != 2 || cards[0].Title != "live" || harness.HasVerb(cards[0].Actions, "delete") || cards[1].Title != "board" {
		t.Fatalf("a live token has no delete button: %+v", cards)
	}
	del := harness.Verb(t, cards[1].Actions, "delete")
	if del["confirm"] != true || del["command"] != "deck.token_delete" {
		t.Fatalf("a revoked token is deleted by its button after a yes: %+v", del)
	}
	e.Must(del["command"].(string), del["params"], nil)

	var list []struct{ ID int64 }
	e.Must("deck.tokens_list", nil, &list)
	if len(list) != 1 || list[0].ID != live {
		t.Fatalf("the deleted token leaves the list, the live one stays: %+v", list)
	}
	e.Refused("deck.token_delete", map[string]any{"token": id}, 404, "no token")
	actor := fmt.Sprintf("token:%d", id)
	if !slices.ContainsFunc(e.Journal(), func(r harness.JournalRow) bool { return r.Actor == actor && r.Tool == "deck.process_rework" }) {
		t.Fatalf("the journal keeps the calls of the deleted token: %v", e.Journal())
	}
	e.Must("deck.process_get", map[string]any{"process": pid}, &p)
	if !strings.Contains(p.Read, "a remark of automation token board") {
		t.Fatalf("the process stays marked by the deleted token's name: %q", p.Read)
	}
}
