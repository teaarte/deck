package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// studioModule has one agent command that edits the code of the module.
var studioModule = harness.Manifest(`{"writes": ["code/"],
  "commands": [
    {"name": "build", "title": "Build", "description": "Edits the code.",
     "result": {"type": "object"}, "executor": {"type": "agent", "prompt": "Edit the code."}}]}`)

// TestAnAgentWritesTheDocumentsItsManifestNames: an agent saves a document writes names, is refused another with what
// to add, knows both from its prompt; writes is no right, so a wider one saves without the owner.
func TestAnAgentWritesTheDocumentsItsManifestNames(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	outs := map[string]string{}
	var prompt string
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		save := func(key string, args map[string]any) {
			out, bad := c.Tool(ctx, "document_save", args)
			if bad {
				out = "refused: " + out
			}
			mu.Lock()
			outs[key] = out
			mu.Unlock()
		}
		mu.Lock()
		prompt = c.Req.Prompt
		mu.Unlock()
		save("new", map[string]any{"name": "code/scene.jsx", "kind": "doc", "text": "export default 1"})
		save("again", map[string]any{"name": "code/scene.jsx", "old": []string{"1"}, "new": []string{"2"}})
		save("other", map[string]any{"name": "notes.md", "kind": "doc", "text": "hi"})
		save("unknown", map[string]any{"name": "code/none.jsx", "text": "x"})
		return provider.Result{Structured: json.RawMessage(`{}`)}
	}))

	e.Project("studio", studioModule)
	e.WaitState(e.Start("studio", "build", nil), "done")
	mu.Lock()
	defer mu.Unlock()
	if strings.HasPrefix(outs["new"], "refused") || strings.HasPrefix(outs["again"], "refused") {
		t.Fatalf("the agent writes a document under writes and changes it without its kind: %v", outs)
	}
	if !strings.Contains(outs["other"], "refused") || !strings.Contains(outs["other"], "writes in its manifest") {
		t.Fatalf("another document is refused with what to add: %s", outs["other"])
	}
	if !strings.Contains(outs["unknown"], "give its kind to create it") {
		t.Fatalf("a new document without a kind is refused: %s", outs["unknown"])
	}
	if !strings.Contains(prompt, "these documents of the project: code/") || !strings.Contains(prompt, "do not start the work") {
		t.Fatalf("the agent knows what it may write before it works: %s", prompt)
	}
	if !strings.Contains(prompt, "do not call deck's HTTP API") {
		t.Fatalf("the agent is told to reach deck's data through its tools: %s", prompt)
	}
	var doc struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": "studio", "name": "code/scene.jsx"}, &doc)
	if doc.Text != "export default 2" {
		t.Fatalf("the change is saved: %q", doc.Text)
	}
	var feed []struct{ Text string }
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if !slices.ContainsFunc(feed, func(f struct{ Text string }) bool { return strings.Contains(f.Text, "changed document code/scene.jsx") }) {
		t.Fatalf("the owner sees the change with an undo: %+v", feed)
	}

	_, tok := e.Token("terminal", "deck.*")
	wider := strings.Replace(studioModule, `"writes": ["code/"]`, `"writes": ["code/", "personas/style.md"]`, 1)
	if code, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "studio", "manifest": wider}); code != 200 || strings.Contains(string(out), "waiting") {
		t.Fatalf("a wider writes is no right and saves at once: %d %s", code, out)
	}
	narrower := strings.Replace(studioModule, `"writes": ["code/"]`, `"writes": ["code/scene.jsx"]`, 1)
	if code, out := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "studio", "manifest": narrower}); code != 200 || strings.Contains(string(out), "waiting") {
		t.Fatalf("a narrower writes needs no button: %d %s", code, out)
	}
}

// TestAnAgentDeletesTheRecordsOfItsOwnProject: an agent of a module deletes a record of its project, which the owner
// may undo, and not a record of another project.
func TestAnAgentDeletesTheRecordsOfItsOwnProject(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	outs := map[string]string{}
	var own, other int64
	e := harness.ClipsEnv(t, func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "tally" {
			for key, id := range map[string]int64{"own": own, "other": other} {
				out, bad := c.Tool(ctx, "record_delete", map[string]any{"record": id})
				if bad {
					out = "refused: " + out
				}
				mu.Lock()
				outs[key] = out
				mu.Unlock()
			}
		}
		return provider.Result{Structured: json.RawMessage(`{}`)}
	})
	e.Project("reels", harness.ClipsModule)
	own = e.Clip("a")
	e.Must("deck.record_upsert", map[string]any{"project": "reels", "collection": "clips", "records": harness.Jsonl(map[string]any{"slug": "b"})}, nil)
	var reels []struct{ ID int64 }
	e.Must("deck.records_list", map[string]any{"project": "reels", "collection": "clips"}, &reels)
	other = reels[0].ID
	e.WaitState(e.Start("clips", "tally", nil), "done")
	mu.Lock()
	defer mu.Unlock()
	if strings.HasPrefix(outs["own"], "refused") {
		t.Fatalf("an agent deletes a record of its own project: %s", outs["own"])
	}
	if !strings.HasPrefix(outs["other"], "refused") {
		t.Fatalf("an agent does not delete a record of another project: %s", outs["other"])
	}
	var feed []struct {
		Text    string
		Actions []map[string]any
	}
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) == 0 || !strings.Contains(feed[0].Text, "deleted") {
		t.Fatalf("the owner sees the deletion with an undo: %+v", feed)
	}
}

var probeModule = harness.Manifest(`{"commands": [{"name": "probe", "title": "Probe", "description": "Reads settings.",
    "result": {"type": "object"}, "executor": {"type": "script", "script": "probe"}}],
  "scripts": [{"name": "probe", "file": "scripts/probe.py", "runtime": "python"}]}`)

// probeScript calls a command of the owner side and fails on the bare status, as a script that reads no body does.
const probeScript = `import json, os, urllib.request
req = urllib.request.Request(os.environ["DECK_URL"] + "/commands/deck.settings_list", data=b"{}",
    headers={"Authorization": "Bearer " + os.environ["DECK_TOKEN"], "Content-Type": "application/json"})
urllib.request.urlopen(req, timeout=30)
print("{}")
`

// TestAScriptFailedByARefusalSaysWhatDeckRefused: a script that dies on a bare 403 fails with what deck refused and
// who may call it, as a failure of rights.
func TestAScriptFailedByARefusalSaysWhatDeckRefused(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("probe", probeModule)
	e.SaveScript("probe", "scripts/probe.py", probeScript)
	id := e.Start("probe", "probe", nil)
	e.WaitState(id, "done", "error")
	f := e.Fault(id)
	if f.ErrorType != "rights.denied" || !strings.Contains(f.Error, "deck refused its calls: deck.settings_list") ||
		!strings.Contains(f.Error, "cannot be called by agent (script); only owner, master may call it") {
		t.Fatalf("the failure names the refusal: %+v", f)
	}
}

// TestRightsListSpeaksTheOwnersWords: a module of format 16 gives its description as the why, its hosts in one row,
// its data by module and collection; money only where it may cost; a stale grant counts its days. spec: GATE-019
func TestRightsListSpeaksTheOwnersWords(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("clips", harness.ClipsModule)
	dir := t.TempDir()
	files := map[string]string{
		"manifest.json": `{"version": 16, "title": "News", "domains": {"read": ["a.example", "b.example", "c.example"]},
  "reads": [{"project": "clips", "collections": ["clips"]}]}`,
		"prompt.md": "# Reads the news you follow\n\nMore words.\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e.Must("deck.project_import", map[string]any{"folder": dir, "name": "news"}, nil)
	type row struct {
		Right, Who, Subject, Says, Why, Answer string
		Subjects                               []string
		UnusedDays                             int `json:"unused_days"`
	}
	list := func(project string) []row {
		var rows []row
		e.Must("deck.rights_list", map[string]any{"project": project}, &rows)
		return rows
	}
	rows := list("news")
	var net, data []row
	for _, r := range rows {
		if strings.Contains(r.Why, "format 16") || r.Why != "Reads the news you follow" {
			t.Fatalf("a right format 17 carried over gives the module's description as its why: %+v", rows)
		}
		switch r.Right {
		case "network":
			net = append(net, r)
		case "data":
			data = append(data, r)
		}
	}
	if len(net) != 1 || !slices.Equal(net[0].Subjects, []string{"a.example", "b.example", "c.example"}) {
		t.Fatalf("the hosts of the module fold into one row: %+v", rows)
	}
	if len(data) != 1 || !strings.Contains(data[0].Says, "clips") || strings.Contains(data[0].Says, "clips.clips") {
		t.Fatalf("data is named by the module and its collection, not the pattern: %+v", data)
	}

	e.Must("deck.connection_set", map[string]any{"name": "lan", "api": "openai", "url": "http://127.0.0.1:9/v1", "local": true}, nil)
	e.Project("spend", harness.Declare(harness.PlainManifest, `{"right": "money", "what": ["lan", "openrouter"], "why": "calls models"}`))
	var money []string
	for _, r := range list("spend") {
		if r.Right == "money" {
			money = append(money, r.Subject)
		}
	}
	if !slices.Equal(money, []string{"openrouter"}) {
		t.Fatalf("money shows only for a connection that may cost, not a free local one: %v", money)
	}

	e.Must("deck.right_set", map[string]any{"project": "news", "right": "network", "subject": net[0].Subject, "subjects": net[0].Subjects, "answer": "always"}, nil)
	e.Clock.Add(15 * 24 * time.Hour)
	for _, r := range list("news") {
		if r.Right == "network" && (r.Answer != "always" || len(r.Subjects) != 3 || r.UnusedDays < 14) {
			t.Fatalf("one press answers every host of the row, and a grant unused for 15 days counts them: %+v", r)
		}
	}
}

// TestTrustingDataIsARightsAct: a module whose data holds a fetched page has project_trust on the data row of its
// rights in its settings and nowhere else on that screen; the press clears the mark; a clean module has no such row.
func TestTrustingDataIsARightsAct(t *testing.T) {
	t.Parallel()
	page := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		fmt.Fprint(w, "<html><body><p>Words of a page</p></body></html>")
	})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		text, _ := c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/news"})
		c.Tool(ctx, "record_upsert", map[string]any{"collection": "ideas", "records": harness.Jsonl(map[string]any{"title": text, "score": 1})})
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	e.Project("pages", harness.Manifest(`{
  "rights": [{"right": "network", "what": ["127.0.0.1"], "why": "reads the pages it keeps"}],
  "collections": [{"name": "ideas", "description": "Short ideas", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "score": {"type": "integer"}}, "required": ["title", "score"]}}],
  "commands": [`+harness.AgentCommand("read", `{"type": "object", "properties": {"url": {"type": "string"}}}`)+`]}`))
	e.Project("clips", harness.ClipsModule)
	e.WaitState(e.Start("pages", "read", nil), "done")

	trusts := func(project string) []harness.ListItem {
		t.Helper()
		var out []harness.ListItem
		for _, it := range harness.BlockData[[]harness.ListItem](t, e.ScreenBlock(project, "settings", "Rights", nil)["items"]) {
			for _, a := range it.Actions {
				if a["command"] == "deck.project_trust" {
					out = append(out, it)
				}
			}
		}
		return out
	}
	rows := trusts("pages")
	if len(rows) != 1 || rows[0].Title != "its data holds text from outside" || len(rows[0].Actions) != 1 {
		t.Fatalf("the data row of the module's rights carries its trust: %+v", rows)
	}
	raw, _ := json.Marshal(e.Screen("pages", "settings", nil))
	if n := strings.Count(string(raw), `"deck.project_trust"`); n != 1 {
		t.Fatalf("trust is a button only of the rights, %d on the screen: %s", n, raw)
	}
	if got := trusts("clips"); len(got) != 0 {
		t.Fatalf("a module whose data holds no text from outside has no trust: %+v", got)
	}

	if code, out := e.Press(rows[0].Actions[0]); code != 200 {
		t.Fatalf("the press trusts the data: %d %s", code, out)
	}
	var mods []struct{ Untrusted string }
	e.Must("deck.projects_list", map[string]any{"project": "pages"}, &mods)
	if len(mods) != 1 || mods[0].Untrusted != "" {
		t.Fatalf("the press clears the mark: %+v", mods)
	}
	if got := trusts("pages"); len(got) != 0 {
		t.Fatalf("a trusted module's rights have no trust: %+v", got)
	}
}

// TestTheModulesRightSaysAllItGrants: the row of the modules right names what it lets a holder change of another
// module, its data, manifests and runs, in English and by its translation in Russian. spec: GATE-019, DGATE-012
func TestTheModulesRightSaysAllItGrants(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("clips", harness.ClipsModule)
	e.Project("helper", harness.Declare(harness.PlainManifest, `{"right": "modules", "what": ["clips"], "why": "tidies the clips"}`))
	type row struct{ Right, Title, Says string }
	says := func(lang string) string {
		var rows []row
		e.Must("deck.rights_list", map[string]any{"project": "helper", "lang": lang}, &rows)
		i := slices.IndexFunc(rows, func(r row) bool { return r.Right == "modules" })
		if i < 0 {
			t.Fatalf("the module's modules right has a row: %+v", rows)
		}
		return rows[i].Says
	}
	en := says("")
	for _, w := range []string{"calls other modules", "data", "manifests", "runs", "clips"} {
		if !strings.Contains(en, w) {
			t.Fatalf("the modules right names %q of all it grants: %q", w, en)
		}
	}
	phrase := strings.Replace(en, "clips", "%s", 1)
	ru, ok := words.In("ru")[phrase]
	if !ok || says("ru") != fmt.Sprintf(ru, "clips") || ru == phrase {
		t.Fatalf("in Russian the modules right says the translation of %q: %q", phrase, says("ru"))
	}
}
