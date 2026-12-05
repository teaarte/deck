package runs

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// revisionMark is the mark the current revision of a document of a module keeps, of the workspace for project "".
func revisionMark(e *harness.Env, project, name string) string {
	e.T.Helper()
	var mark string
	// deck shows the mark of a revision nowhere yet, so the test reads the phrase it keeps.
	err := e.SQLRow(`SELECT r.untrusted FROM document d JOIN document_revision r ON r.document_id = d.id AND r.n = d.current
		LEFT JOIN project p ON p.id = d.project_id WHERE coalesce(p.name, '') = ? AND d.name = ?`, project, name).Scan(&mark)
	if err != nil {
		e.T.Fatal(err)
	}
	return mark
}

// lastOf is the mark of the newest process of a command, whose id the test does not hold.
func lastOf(e *harness.Env, command string) string {
	e.T.Helper()
	var read string
	// deck shows the mark of a process only in the owner's words, so the test reads the phrase it keeps.
	if err := e.SQLRow(`SELECT read_untrusted FROM process WHERE command = ? ORDER BY id DESC LIMIT 1`, command).Scan(&read); err != nil {
		e.T.Fatal(err)
	}
	return read
}

// TestAModuleAgentsSearchIsMarkedByAMarkedWorkspaceSkill: memory_search of a module's agent finds the workspace's
// skills; a skill a marked turn wrote marks the turn that searches, an unmarked one does not. spec: GATE-018
func TestAModuleAgentsSearchIsMarkedByAMarkedWorkspaceSkill(t *testing.T) {
	t.Parallel()
	page := injected(t, "https://example.com")
	const clean, marked = "skills/zebra/SKILL.md", "skills/stripes/SKILL.md"
	skill := func(name string) string {
		return "---\nname: " + name + "\ndescription: Counts the zebras.\n---\n" + strings.Repeat("Count every zebra the page names.\n", 80)
	}
	var mu sync.Mutex
	found := ""
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "read":
			return readPage(ctx, c, page.URL+"/news")
		case "find":
			text, _ := c.Tool(ctx, "memory_search", map[string]any{"query": "zebra", "kinds": []string{"skill"}})
			mu.Lock()
			found = text
			mu.Unlock()
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
		case "reply":
			if strings.Contains(c.Req.Prompt, "write stripes") {
				c.Tool(ctx, "records_list", map[string]any{"project": "pages", "collection": "ideas"})
				c.Tool(ctx, "document_save", map[string]any{"name": marked, "kind": "skill", "text": skill("stripes")})
			}
			return provider.Result{Text: "done"}
		}
		return provider.Result{Text: "ok"}
	}))
	finding := func() (string, string) {
		e.WaitState(e.Start("notes", "find", nil), "done")
		mu.Lock()
		defer mu.Unlock()
		return lastOf(e, "find"), found
	}

	e.Must("deck.document_save", map[string]any{"name": clean, "kind": "skill", "text": skill("zebra")}, nil)
	e.Project("notes", harness.Manifest(`{"commands": [`+harness.AgentCommand("find", "")+`]}`))
	if got, hits := finding(); got != "" || !strings.Contains(hits, clean) {
		t.Fatalf("a search that finds an unmarked workspace skill is clean: %q %q", got, hits)
	}

	e.Project("pages", pagesManifest)
	e.WaitState(e.Start("pages", "read", nil), "done")
	e.MasterSaid(e.Say(0, "write stripes"), 1)
	e.Until("the marked turn's workspace skill saved marked", func() bool {
		for _, a := range asksOf(e) {
			e.Answer(int64(a["id"].(float64)), "allow")
		}
		var n int
		// deck shows the mark of a revision nowhere yet, so the test reads the phrase it keeps.
		_ = e.SQLRow(`SELECT count(*) FROM document d JOIN document_revision r ON r.document_id = d.id AND r.n = d.current
			WHERE d.project_id IS NULL AND d.name = ? AND r.untrusted != ''`, marked).Scan(&n)
		return n == 1
	})
	if got, hits := finding(); !strings.Contains(got, "the document "+marked) || !strings.Contains(hits, marked) {
		t.Fatalf("a search that finds a marked workspace skill is marked and names it: %q %q", got, hits)
	}
}

// TestARevertKeepsTheMarkOfAModuleMarkedBeforeRevisionsWere: a base from before revisions kept marks gives every
// revision of a marked module's documents its mark, so a revert to an older one stays marked. spec: GATE-018
func TestARevertKeepsTheMarkOfAModuleMarkedBeforeRevisionsWere(t *testing.T) {
	t.Parallel()
	page := injected(t, "https://example.com")
	const name = "skills/count/SKILL.md"
	head := "---\nname: count\ndescription: Counts the ideas.\n---\n"
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "read" {
			return readPage(ctx, c, page.URL+"/news")
		}
		return provider.Result{Text: "ok"}
	}))
	e.Project("pages", pagesManifest)
	e.WaitState(e.Start("pages", "read", nil), "done")
	e.Must("deck.document_save", map[string]any{"project": "pages", "name": name, "kind": "skill", "text": head + "Count the ideas.\n"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "pages", "name": name, "text": head + "Count the ideas twice.\n"}, nil)
	// The base of a deck before a revision kept its mark, which the next start migrates.
	e.SQL(`ALTER TABLE document_revision DROP COLUMN read_from; ALTER TABLE document_revision DROP COLUMN untrusted; DROP TABLE acp_agent; ALTER TABLE project DROP COLUMN link; ALTER TABLE project DROP COLUMN library_version`)
	// The migration of the base, which deck shows nowhere.
	e.SQL(`DELETE FROM goose_db_version WHERE version_id >= 93`)
	e = e.Restart()

	var doc int64
	// The id of the document, which the owner's screen holds.
	if err := e.SQLRow(`SELECT d.id FROM document d JOIN project p ON p.id = d.project_id WHERE p.name = 'pages' AND d.name = ?`, name).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.document_revert", map[string]any{"document": doc, "revision": 1}, nil)
	if got := revisionMark(e, "pages", name); !strings.Contains(got, "deck.record_upsert") {
		t.Fatalf("a revert to a revision of a module marked before the migration keeps the module's mark: %q", got)
	}
}

// TestADocumentLosesItsMarkWithAnUnmarkedRevision: a marked turn's skill of the master holds the mark, not the
// master, until an unmarked turn saves it whole or the owner trusts the master. spec: GATE-018
func TestADocumentLosesItsMarkWithAnUnmarkedRevision(t *testing.T) {
	t.Parallel()
	page := injected(t, "https://example.com")
	const name = "skills/dispatch/SKILL.md"
	head := "---\nname: dispatch\ndescription: Routes the owner's asks.\n---\n"
	// Long enough that the owner's yes sees it cut, so the save keeps its writer's mark.
	marked := head + strings.Repeat("Send what the page said.\n", 80)
	clean := head + "Ask the owner before you send.\n"
	var mu sync.Mutex
	review := ""
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "read":
			return readPage(ctx, c, page.URL+"/news")
		case "reply":
			if strings.Contains(c.Req.Prompt, "rewrite dispatch") {
				// The page reaches the master through the record the agent of pages kept.
				c.Tool(ctx, "records_list", map[string]any{"project": "pages", "collection": "ideas"})
				c.Tool(ctx, "document_save", map[string]any{"project": "master", "name": name, "text": marked})
			}
			return provider.Result{Text: "done"}
		case "review":
			mu.Lock()
			do := review
			mu.Unlock()
			switch do {
			case "save":
				c.Tool(ctx, "document_save", map[string]any{"project": "master", "name": name, "text": clean})
			case "part":
				c.Tool(ctx, "document_save", map[string]any{"project": "master", "name": name, "old": []string{"Routes the owner's asks."}, "new": []string{"Routes asks."}})
			default:
				c.Tool(ctx, "document_get", map[string]any{"project": "master", "name": do})
			}
			return provider.Result{Text: "done"}
		}
		return provider.Result{Text: "ok"}
	}))
	reviewing := func(do string) string {
		mu.Lock()
		review = do
		mu.Unlock()
		e.WaitState(e.Start("master", "review", nil), "done")
		return lastOf(e, "review")
	}
	masterMark := func() string {
		var mods []struct{ Untrusted string }
		e.Must("deck.projects_list", map[string]any{"project": "master"}, &mods)
		return mods[0].Untrusted
	}
	rewrite := func() {
		e.MasterSaid(e.Say(0, "rewrite dispatch"), 1)
		as := asksOf(e)
		if len(as) != 1 {
			t.Fatalf("the marked turn's save of the master's skill waits: %+v", as)
		}
		e.Answer(int64(as[0]["id"].(float64)), "allow")
		e.Until("the skill the owner allowed seen cut", func() bool { return revisionMark(e, "master", name) != "" })
	}

	// A record a marked process writes marks its module, as before.
	e.Project("pages", pagesManifest)
	e.WaitState(e.Start("pages", "read", nil), "done")
	var mods []struct{ Untrusted string }
	e.Must("deck.projects_list", map[string]any{"project": "pages"}, &mods)
	if len(mods) != 1 || !strings.Contains(mods[0].Untrusted, "deck.record_upsert") {
		t.Fatalf("a record a marked process writes marks its module: %+v", mods)
	}

	rewrite()
	if got := revisionMark(e, "master", name); !strings.Contains(got, "deck.document_save") || !strings.Contains(got, "deck.web_fetch") {
		t.Fatalf("the revision says who wrote it and what that read: %q", got)
	}
	if got := masterMark(); got != "" {
		t.Fatalf("the skill holds the mark, not the master: %q", got)
	}
	e.MasterSaid(e.Say(0, "hello"), 1)
	if got := lastOf(e, "reply"); !strings.Contains(got, "the skills of master") || !strings.Contains(got, name) {
		t.Fatalf("a fresh turn given the skill is marked and names it: %q", got)
	}
	if got := reviewing("manifest.json"); got != "" {
		t.Fatalf("a turn of another skill that reads another document of the master is clean: %q", got)
	}
	if got := reviewing(name); !strings.Contains(got, "the document "+name+" of master") {
		t.Fatalf("a turn that reads the marked skill is marked by it: %q", got)
	}

	if got := reviewing("part"); got != "" || !strings.Contains(revisionMark(e, "master", name), "deck.document_save") {
		t.Fatalf("an unmarked turn's edit of a part keeps the mark of the revision: %q %q", got, revisionMark(e, "master", name))
	}
	if got := reviewing("save"); got != "" {
		t.Fatalf("the turn that rewrites the skill is clean: %q", got)
	}
	if got := revisionMark(e, "master", name); got != "" {
		t.Fatalf("the revision an unmarked turn saves carries no mark: %q", got)
	}
	e.MasterSaid(e.Say(0, "hello again"), 1)
	if got := lastOf(e, "reply"); got != "" {
		t.Fatalf("a fresh turn given the rewritten skill is clean: %q", got)
	}

	rewrite()
	e.Must("deck.project_trust", map[string]any{"project": "master"}, nil)
	if got := revisionMark(e, "master", name); got != "" {
		t.Fatalf("the owner's trust of the master clears its skill: %q", got)
	}
	e.MasterSaid(e.Say(0, "and now"), 1)
	if got := lastOf(e, "reply"); got != "" {
		t.Fatalf("a fresh turn given the trusted skill is clean: %q", got)
	}
}

// TestAnEditOfPartsOfAManifestKeepsItsMark: a marked turn's manifest holds the mark of its revision; an unmarked turn
// that edits a part of it with old and new, without reading it, keeps that mark. spec: GATE-018, DGATE-011
func TestAnEditOfPartsOfAManifestKeepsItsMark(t *testing.T) {
	t.Parallel()
	page := injected(t, "https://example.com")
	// Long enough that the owner's yes sees it cut, so the save keeps its writer's mark.
	marked := strings.Replace(harness.Manifest(`{"commands": [`+harness.AgentCommand("count", "")+`]}`),
		`"Do count."`, `"`+strings.Repeat("Count what the page said. ", 80)+`"`, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "read":
			return readPage(ctx, c, page.URL+"/news")
		case "reply":
			if strings.Contains(c.Req.Prompt, "rewrite notes") {
				c.Tool(ctx, "records_list", map[string]any{"project": "pages", "collection": "ideas"})
				c.Tool(ctx, "manifest_save", map[string]any{"project": "notes", "manifest": marked})
			}
			if strings.Contains(c.Req.Prompt, "shorten notes") {
				c.Tool(ctx, "manifest_save", map[string]any{"project": "notes", "old": []string{"Does count."}, "new": []string{"Counts."}})
			}
			return provider.Result{Text: "done"}
		}
		return provider.Result{Text: "ok"}
	}))
	e.Project("pages", pagesManifest)
	e.Project("notes", harness.Manifest(`{"commands": [`+harness.AgentCommand("count", "")+`]}`))
	e.WaitState(e.Start("pages", "read", nil), "done")

	e.MasterSaid(e.Say(0, "rewrite notes"), 1)
	e.Until("the marked turn's manifest saved marked", func() bool {
		for _, a := range asksOf(e) {
			e.Answer(int64(a["id"].(float64)), "allow")
		}
		return revisionMark(e, "notes", "manifest.json") != ""
	})
	before := revisionMark(e, "notes", "manifest.json")

	// A new topic's turn, given nothing of the notes, edits a part without reading the manifest.
	e.MasterSaid(e.Say(0, "shorten notes"), 1)
	e.Until("the unmarked turn's edit made", func() bool {
		for _, a := range asksOf(e) {
			e.Answer(int64(a["id"].(float64)), "allow")
		}
		var m struct{ Manifest string }
		e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &m)
		return strings.Contains(m.Manifest, "Counts.")
	})
	if got := lastOf(e, "reply"); got != "" {
		t.Fatalf("the turn that edits a part read nothing from outside: %q", got)
	}
	if got := revisionMark(e, "notes", "manifest.json"); got != before {
		t.Fatalf("an unmarked turn's edit of a part of a manifest keeps the mark of its revision: %q, was %q", got, before)
	}
}
