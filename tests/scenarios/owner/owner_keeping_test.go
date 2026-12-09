package owner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/store"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestOneMechanismKeepsEachGroupByItsTerm: each group goes by its term, a module's own first; the first pass after the
// update only lists in Today. spec: OPS-018, DOPS-017
func TestOneMechanismKeepsEachGroupByItsTerm(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	id := e.Project("ideas", harness.IdeasManifest)
	e.Must("deck.project_pause", map[string]any{"project": "ideas", "paused": true}, nil)
	// The module keeps one run of each trigger, the workspace a hundred.
	e.Must("deck.setting_set", map[string]any{"name": "keep_trigger_runs", "value": "1", "project": "ideas"}, nil)
	var terms []struct {
		Name           string
		Value, Default any
	}
	e.Must("deck.settings_list", map[string]any{"project": "ideas"}, &terms)
	for _, r := range terms {
		if r.Name == "keep_trigger_runs" && (fmt.Sprint(r.Value) != "1" || fmt.Sprint(r.Default) != "100") {
			t.Fatalf("a module's term shows over the workspace's: %+v", r)
		}
	}
	now := e.Clock.Now()
	ago := func(d time.Duration) string { return store.Time(now.Add(-d)) }
	const day = 24 * time.Hour
	var ws, master, trigger int64
	// The ids of rows deck shows nowhere.
	e.SQLRow(`SELECT workspace_id, (SELECT m.id FROM project m WHERE m.builtin = 1 AND m.workspace_id = p.workspace_id),
		(SELECT r.id FROM "trigger" r WHERE r.project_id = p.id) FROM project p WHERE p.id = ?`, id).Scan(&ws, &master, &trigger)
	// insertID plants a row of the past, as months of use leave it, and gives its id.
	insertID := func(query string, args ...any) int64 {
		t.Helper()
		// A row of the past, as months of use leave it.
		e.SQL(query, args...)
		var n int64
		// Its id, which deck shows nowhere.
		e.SQLRow(`SELECT last_insert_rowid()`).Scan(&n)
		return n
	}

	change := func(text string, at time.Duration) int64 {
		return insertID(`INSERT INTO feed (workspace_id, project_id, kind, author, text, command, params, created_at)
			VALUES (?, ?, 'change', 'agent', ?, 'deck.document_revert', '{"document": 1, "revision": 1}', ?)`, ws, id, text, ago(at))
	}
	oldChange, newChange := change("an old change", 10*day), change("a new change", 2*day)
	run := func(state string, at time.Duration) int64 {
		return insertID(`INSERT INTO process (project_id, command, kind, state, trigger_id, started_at, finished_at)
			VALUES (?, 'collect', 'agent', ?, ?, ?, ?)`, id, state, trigger, ago(at), ago(at))
	}
	runs := []int64{run("done", 4*day), run("error", 3*day), run("done", 2*day), run("done", day)}
	// A note an old run of the trigger left.
	e.SQL(`INSERT INTO feed (workspace_id, project_id, kind, author, text, process_id, created_at, read_at)
		VALUES (?, ?, 'note', 'ideas', 'the line of a run', ?, ?, ?)`, ws, id, runs[0], ago(4*day), ago(4*day))
	doc := func(name string, deleted time.Duration) {
		d := insertID(`INSERT INTO document (workspace_id, project_id, kind, name, current, deleted_at) VALUES (?, ?, 'doc', ?, 1, ?)`,
			ws, id, name, ago(deleted))
		// Its revision.
		e.SQL(`INSERT INTO document_revision (document_id, n, text, author) VALUES (?, 1, 'text', 'owner')`, d)
	}
	doc("long gone.md", 40*day)
	doc("lately gone.md", 5*day)
	old := insertID(`INSERT INTO process (project_id, command, kind, state, input, started_at, finished_at) VALUES (?, 'collect', 'agent', 'done', ?, ?, ?)`,
		id, fmt.Sprintf(`{"text": %q}`, strings.Repeat("a", 2000)), ago(200*day), ago(200*day))
	closed := insertID(`INSERT INTO ask (workspace_id, project_id, process_id, kind, text, payload, state) VALUES (?, ?, ?, 'confirm', 'closed', '{"x": 1}', 'answered')`,
		ws, id, old)
	open := insertID(`INSERT INTO ask (workspace_id, project_id, process_id, kind, text, payload, state) VALUES (?, ?, ?, 'confirm', 'open', '{"y": 1}', 'open')`,
		ws, id, old)
	topic := insertID(`INSERT INTO chat_topic (workspace_id, title, updated_at) VALUES (?, 'an old talk', ?)`, ws, ago(400*day))
	// A message of a talk of long ago, answered by the old run.
	e.SQL(`INSERT INTO chat_message (topic_id, role, text, process_id) VALUES (?, 'owner', 'hello', ?)`, topic, old)
	// The talk untouched since.
	e.SQL(`UPDATE chat_topic SET updated_at = ? WHERE id = ?`, ago(400*day), topic)
	summary := insertID(`INSERT INTO document (workspace_id, project_id, kind, name, current) VALUES (?, ?, 'doc', ?, 1)`,
		ws, master, fmt.Sprintf("topics/%d/summary.md", topic))
	// The summary the master wrote of it.
	e.SQL(`INSERT INTO document_revision (document_id, n, text, author) VALUES (?, 1, 'what was said', 'master')`, summary)
	// A run going on in a session of the CLI.
	e.SQL(`INSERT INTO process (project_id, command, kind, state, session_id) VALUES (?, 'collect', 'agent', 'running', 'held')`, id)
	sessions := filepath.Join(deckhome.Layout(e.App.Cfg.Home).Agent("claude", id), "projects", "-work")
	for name, at := range map[string]time.Time{"gone.jsonl": now.Add(-40 * day), "gone/tool.txt": now.Add(-40 * day),
		"held.jsonl": now.Add(-40 * day), "fresh.jsonl": now} {
		p := filepath.Join(sessions, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{p, filepath.Dir(p)} {
			if err := os.Chtimes(f, at, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The folders of the runs of the trigger, two of which go by its term.
	folders := deckhome.Layout(e.App.Cfg.Home).Runs()
	for _, r := range runs {
		if err := os.MkdirAll(filepath.Join(folders, fmt.Sprint(r)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	state := func() string {
		t.Helper()
		var undo, docs, kept, messages, archived, cut int64
		var closedPayload, openPayload string
		// What each group keeps, which deck shows nowhere whole.
		e.SQLRow(`SELECT (SELECT COUNT(*) FROM feed WHERE command != '' AND id IN (?, ?)),
			(SELECT COUNT(*) FROM document WHERE project_id = ? AND deleted_at IS NOT NULL),
			(SELECT COUNT(*) FROM process WHERE trigger_id = ?), (SELECT COUNT(*) FROM chat_message WHERE topic_id = ?),
			(SELECT archived FROM chat_topic WHERE id = ?), (SELECT payload FROM ask WHERE id = ?), (SELECT payload FROM ask WHERE id = ?),
			(SELECT input LIKE '{"cut":%' FROM process WHERE id = ?)`,
			oldChange, newChange, id, trigger, topic, topic, closed, open, old).Scan(&undo, &docs, &kept, &messages, &archived, &closedPayload, &openPayload, &cut)
		files, _ := filepath.Glob(filepath.Join(sessions, "*"))
		for i, f := range files {
			files[i] = filepath.Base(f)
		}
		dirs, _ := os.ReadDir(folders)
		return fmt.Sprintf("undo %d, deleted %d, trigger runs %d, run folders %d, cut %d, messages %d, archived %d, closed %s, open %s, transcripts %v",
			undo, docs, kept, len(dirs), cut, messages, archived, closedPayload, openPayload, files)
	}
	whole := `undo 2, deleted 2, trigger runs 4, run folders 4, cut 0, messages 1, archived 0, closed {"x": 1}, open {"y": 1}, transcripts [fresh.jsonl gone gone.jsonl held.jsonl]`
	if got := state(); got != whole {
		t.Fatalf("the past as it was: %s", got)
	}

	// The update: this deck never listed what its terms remove.
	e.SQL(`DELETE FROM mark WHERE name = 'keeping_listed'`)
	e.Clock.Add(day + time.Hour)
	e.Tick()
	if got := state(); got != whole {
		t.Fatalf("the first pass after the update only lists: %s", got)
	}
	list := "From tomorrow the terms of keeping remove: 1 copies to undo changes made without you, 2 runs of triggers, " +
		"1 old runs kept as their summaries, 1 deleted documents, 1 chat topics kept as their summaries, 1 payloads of closed asks, 1 transcripts of agents"
	if notes := e.Notes(); len(notes) == 0 || !strings.HasPrefix(notes[0].Text, list) || notes[0].Read {
		t.Fatalf("Today lists what the terms remove, unread: %+v", notes)
	}
	ru := e.In("ru")
	var notes []harness.Note
	ru.Must("deck.feed_list", map[string]any{"kind": "note"}, &notes)
	var phrase string
	for k, v := range words.In("ru") {
		if strings.HasPrefix(k, "From tomorrow the terms of keeping remove") {
			phrase, _, _ = strings.Cut(v, "%")
		}
	}
	if phrase == "" || !strings.HasPrefix(notes[0].Text, phrase) {
		t.Fatalf("the list is in the owner's words: %+v", notes[0])
	}

	e.Clock.Add(day + time.Hour)
	e.Tick()
	want := `undo 1, deleted 1, trigger runs 2, run folders 2, cut 1, messages 0, archived 1, closed {}, open {"y": 1}, transcripts [fresh.jsonl held.jsonl]`
	if got := state(); got != want {
		t.Fatalf("each group goes by its term the next day:\n got %s\nwant %s", got, want)
	}
	if e.NoRow(`SELECT 1 FROM process WHERE id = ?`, runs[1]) || e.NoRow(`SELECT 1 FROM process WHERE id = ?`, runs[3]) ||
		!e.NoRow(`SELECT 1 FROM process WHERE id = ?`, runs[2]) {
		t.Fatal("a trigger keeps its newest run and every failed one")
	}
	if e.NoRow(`SELECT 1 FROM feed WHERE process_id = ? AND text = 'the line of a run'`, runs[0]) {
		t.Fatal("the line of a run gone stays")
	}
	if code, out := e.Call("deck.feed_undo", map[string]any{"entry": oldChange}); code == 200 || !strings.Contains(string(out), "no earlier version") {
		t.Fatalf("the undo of a change past its term is refused: %d %s", code, out)
	}
	if e.NoRow(`SELECT 1 FROM document WHERE id = ?`, summary) {
		t.Fatal("a topic kept as its summary keeps the summary")
	}
}

// TestOnlyTheOwnerSetsATermOfKeeping: a turn of the master cannot set a term of keeping, for the workspace or a
// module; a module takes only terms of keeping. spec: OPS-018
func TestOnlyTheOwnerSetsATermOfKeeping(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	said := []string{}
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		for _, in := range []map[string]any{{"name": "keep_runs_days", "value": "1"}, {"name": "keep_runs_days", "value": "1", "project": "ideas"}} {
			out, bad := c.Tool(ctx, "setting_set", in)
			mu.Lock()
			said = append(said, fmt.Sprint(bad, " ", out))
			mu.Unlock()
		}
		return provider.Result{Text: "tried"}
	}))
	e.Project("ideas", harness.IdeasManifest)
	e.Must("deck.chat_send", map[string]any{"text": "Keep runs for a day"}, nil)
	e.Until("the master's turn tried both terms", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(said) == 2
	})
	for _, s := range said {
		if !strings.HasPrefix(s, "true ") {
			t.Fatalf("the master's call is refused: %v", said)
		}
	}
	var terms []struct {
		Name  string
		Value any
	}
	e.Must("deck.settings_list", map[string]any{"project": "ideas"}, &terms)
	for _, r := range terms {
		if r.Name == "keep_runs_days" && fmt.Sprint(r.Value) != "180" {
			t.Fatalf("no term changed: %+v", r)
		}
	}
	e.Refused("deck.setting_set", map[string]any{"name": "agent_limit", "value": "2", "project": "ideas"}, 422, "only its terms of keeping")
}

// TestKeepingRemovesNoTranscriptThroughALink: a link an agent planted in the home of its CLI, at `projects` or at a
// folder of sessions, leads the removal of old transcripts nowhere. spec: OPS-018, DOPS-018
func TestKeepingRemovesNoTranscriptThroughALink(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	id := e.Project("ideas", harness.IdeasManifest)
	e.Must("deck.project_pause", map[string]any{"project": "ideas", "paused": true}, nil)
	old := e.Clock.Now().Add(-40 * 24 * time.Hour)
	plant := func(p string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	link := func(to, at string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	// Elsewhere: another module's home or deck's own folder.
	outside := t.TempDir()
	plant(filepath.Join(outside, "-elsewhere", "theirs.jsonl"))
	plant(filepath.Join(outside, "mine.jsonl"))
	agents := deckhome.Layout(e.App.Cfg.Home)
	own := filepath.Join(agents.Agent("claude", id), "projects", "-work", "old.jsonl")
	plant(own)
	link(outside, filepath.Join(agents.Agent("claude", id), "projects", "-away"))
	link(outside, filepath.Join(agents.Agent("claude.second", id), "projects"))
	for range 2 {
		e.Clock.Add(25 * time.Hour)
		e.Tick()
	}
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Fatalf("the module's own old transcript goes by its term: %v", err)
	}
	for _, f := range []string{"-elsewhere/theirs.jsonl", "mine.jsonl"} {
		if _, err := os.Stat(filepath.Join(outside, f)); err != nil {
			t.Fatalf("a transcript past a planted link stays: %v", err)
		}
	}
}

// TestTheJournalNotesAndDeletedTopicsKeepByTheOwnersTerms: the journal of calls and spend and the feed's notes go by
// the workspace's keep_runs_days, deleted chat topics by its keep_deleted_days, never by a term of the code. spec: OPS-018
func TestTheJournalNotesAndDeletedTopicsKeepByTheOwnersTerms(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	id := e.Project("ideas", harness.IdeasManifest)
	e.Must("deck.setting_set", map[string]any{"name": "keep_runs_days", "value": "365"}, nil)
	e.Must("deck.setting_set", map[string]any{"name": "keep_deleted_days", "value": "60"}, nil)
	now := e.Clock.Now()
	const day = 24 * time.Hour
	ago := func(d time.Duration) string { return store.Time(now.Add(-d)) }
	var ws int64
	// The workspace of the module, which deck shows nowhere.
	e.SQLRow(`SELECT workspace_id FROM project WHERE id = ?`, id).Scan(&ws)
	for _, at := range []time.Duration{200 * day, 400 * day} {
		// A call, a spend and a read note of the past, as months of use leave them.
		e.SQL(`INSERT INTO tool_call (workspace_id, project_id, tool, need, outcome, created_at) VALUES (?, ?, 'deck.records_list', 'read', 'ok', ?)`,
			ws, id, ago(at))
		// Its spend.
		e.SQL(`INSERT INTO llm_call (workspace_id, project_id, gen_ai_provider_name, created_at) VALUES (?, ?, 'openai', ?)`, ws, id, ago(at))
		// Its note.
		e.SQL(`INSERT INTO feed (workspace_id, project_id, kind, author, text, created_at, read_at) VALUES (?, ?, 'note', 'ideas', 'a line', ?, ?)`,
			ws, id, ago(at), ago(at))
	}
	for _, at := range []time.Duration{50 * day, 70 * day} {
		// A chat topic deleted then.
		e.SQL(`INSERT INTO chat_topic (workspace_id, title, updated_at, deleted_at) VALUES (?, 'a talk', ?, ?)`, ws, ago(at), ago(at))
	}
	e.Clock.Add(day + time.Hour)
	e.Tick()
	var calls, spend, notes, topics int64
	// What the journal, the feed and the chat keep, which deck shows nowhere whole.
	e.SQLRow(`SELECT (SELECT COUNT(*) FROM tool_call WHERE tool = 'deck.records_list' AND need = 'read'),
		(SELECT COUNT(*) FROM llm_call WHERE gen_ai_provider_name = 'openai'),
		(SELECT COUNT(*) FROM feed WHERE kind = 'note' AND text = 'a line'),
		(SELECT COUNT(*) FROM chat_topic WHERE deleted_at IS NOT NULL)`).Scan(&calls, &spend, &notes, &topics)
	if got := fmt.Sprintf("calls %d, spend %d, notes %d, deleted topics %d", calls, spend, notes, topics); got != "calls 1, spend 1, notes 1, deleted topics 1" {
		t.Fatalf("each keeps by the owner's term, the older row gone: %s", got)
	}
}
