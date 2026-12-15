package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/internal/events"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheSpanOfAModuleBlockReachesTheScreen: a block of a module's manifest takes the cells its span says.
func TestTheSpanOfAModuleBlockReachesTheScreen(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", strings.Replace(harness.WebNotes, `{"name": "main", "title": "Web", "blocks": [`, `{"name": "main", "title": "Web", "blocks": [
      {"type": "stat", "title": "Two", "span": 2, "source": {"collection": "notes"}, "value": "len(rows)"},
      {"type": "stat", "title": "Whole", "span": "full", "source": {"collection": "notes"}, "value": "len(rows)"},`, 1))
	v := e.Read("web", "main", nil)
	if two, whole := v.Block("Two").Fields["span"], v.Block("Whole").Fields["span"]; two != float64(2) || whole != "full" {
		t.Fatalf("a block takes the span of its manifest: %v %v", two, whole)
	}
}

// TestAParamOfASourceTakesTheTypeOfItsField: a number from the address reaches a read as a number, and an
// empty one is left out.
func TestAParamOfASourceTakesTheTypeOfItsField(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", strings.Replace(harness.WebNotes, `{"name": "main", "title": "Web", "blocks": [`, `{"name": "main", "title": "Web", "params": {"n": "integer"}, "blocks": [
      {"type": "list", "title": "Latest", "source": {"from": "deck.feed_list", "input": {"limit": "=param.n ?? 5"}}, "item": {"title": "text"}},
      {"type": "stat", "title": "Many", "when": "(param.n ?? 0) > 1", "source": {"from": "deck.probe_list"}},
      {"type": "list", "title": "Exact", "source": {"from": "deck.feed_list", "input": {"limit": "=param.n"}}, "item": {"title": "text"}},`, 1))
	for _, params := range []map[string]any{{"params": `{"n": "2"}`}, nil} {
		drawn, _ := json.Marshal(e.Screen("web", "main", params)["b0"])
		if !strings.Contains(string(drawn), `"state":"empty"`) {
			t.Fatalf("the source reads with %v: %s", params, drawn)
		}
	}
	if drawn, _ := json.Marshal(e.Screen("web", "main", nil)["b2"]); !strings.Contains(string(drawn), `"state":"error"`) {
		t.Fatalf("a param left out with no default is an error of the block, not a read without it: %s", drawn)
	}
	many := func(params map[string]any) bool {
		return e.Read("web", "main", params).Find("Many") != nil
	}
	if !many(map[string]any{"params": `{"n": "2"}`}) || many(map[string]any{"params": `{"n": "1"}`}) || many(nil) {
		t.Fatal("a when reads the parameters of the screen in their type")
	}
}

// TestEachSourceOfAScreenIsReadOnce: blocks that read the same command with the same input share one read.
func TestEachSourceOfAScreenIsReadOnce(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", strings.Replace(harness.WebNotes, `{"name": "main", "title": "Web", "blocks": [`, `{"name": "main", "title": "Web", "blocks": [
      {"type": "stat", "title": "Today", "source": {"from": "deck.probe_list", "input": {"days": 1}}},
      {"type": "stat", "title": "Today again", "source": {"from": "deck.probe_list", "input": {"days": 1}}, "value": "len(rows) * 2"},
      {"type": "table", "title": "All", "source": {"from": "deck.probe_list", "sort": "-name"}, "columns": [{"label": "Name", "bind": "name"}]},
      {"type": "stat", "title": "Some", "source": {"from": "deck.probe_list", "where": "name == 'a'"}},`, 1))
	e.Probes.Store(0)
	data := e.Screen("web", "main", nil)
	if n := e.Probes.Load(); n != 2 {
		t.Fatalf("two sources, two reads: %d", n)
	}
	if string(data["b2"]["rows"]) == "" || !strings.Contains(string(data["b2"]["rows"]), `["b"]`) || string(data["b3"]["value"]) != "1" || string(data["b1"]["value"]) != "4" {
		t.Fatalf("each block still shapes the read its own way: %v", data)
	}
}

// TestAnEventReadsNoBlockItDoesNotChange: after an event the when of a block that does not follow its topic is
// not read again.
func TestAnEventReadsNoBlockItDoesNotChange(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", strings.Replace(harness.WebNotes, `{"name": "main", "title": "Web", "blocks": [`, `{"name": "main", "title": "Web", "blocks": [
      {"type": "stat", "title": "Some", "when": "len(rows) > 0", "source": {"from": "deck.probe_list"}},`, 1))
	e.Probes.Store(0)
	e.Read("web", "main", map[string]any{"topic": "asks"})
	if n := e.Probes.Load(); n != 0 {
		t.Fatalf("an event of asks reads no probe: %d", n)
	}
}

// TestAParamReachesEveryExpressionOfAScreen: the series of a chart and the tone of a stat read the parameters
// of the screen like any other expression.
func TestAParamReachesEveryExpressionOfAScreen(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", strings.Replace(harness.WebNotes, `{"name": "main", "title": "Web", "blocks": [`, `{"name": "main", "title": "Web", "params": {"k": "integer"}, "blocks": [
      {"type": "chart", "title": "Scaled", "source": {"from": "deck.probe_list"}, "x": "name", "series": [{"label": "N", "y": "id * param.k"}]},
      {"type": "stat", "title": "Toned", "source": {"from": "deck.probe_list"}, "tone": "param.k > 1 ? 'warn' : 'ok'"},`, 1))
	data := e.Screen("web", "main", map[string]any{"params": `{"k": "3"}`})
	chart, _ := json.Marshal(data["b0"])
	if !strings.Contains(string(chart), `"values":[3,6]`) || string(data["b1"]["tone"]) != `"warn"` {
		t.Fatalf("the chart and the tone read param: %s %s", chart, data["b1"]["tone"])
	}
}

// TestAScreenNamesTheTopicsItFollows: a whole screen names the topics of the reads of its blocks, after which its
// client reads it again, and no other.
func TestAScreenNamesTheTopicsItFollows(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.WebNotes)
	topics := func(project, screen string) []string {
		return e.Read(project, screen, nil).Topics
	}
	if got := topics("", "cockpit"); !slices.Contains(got, "asks") || !slices.Contains(got, "feed") || slices.Contains(got, "chat") {
		t.Fatalf("the cockpit follows what it shows: %v", got)
	}
	if got := topics("web", "main"); !slices.Contains(got, "collection") || !slices.Contains(got, "projects") || slices.Contains(got, "asks") {
		t.Fatalf("a project screen follows its collections and its project: %v", got)
	}
	if got := topics("web", "main"); !slices.Contains(got, "documents") {
		t.Fatalf("a custom block follows the document of its HTML: %v", got)
	}
}

// TestAScreenThatDrawsAgainIsHealthy: a block that failed on the data is red in health until the screen draws
// without errors; one in a dialog turns red once the dialog is read and green once a read draws it again.
func TestAScreenThatDrawsAgainIsHealthy(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	m := strings.Replace(harness.BoardManifest, `"item": {"title": "title"}`, `"item": {"title": "title + note"}`, 1)
	m = strings.Replace(m, `"status": {"type": "string", "enum": ["todo", "doing", "done"]}}}}]`, `"status": {"type": "string", "enum": ["todo", "doing", "done"]}, "note": {"type": "string"}}}}]`, 1)
	e.Project("work", m)
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a", "status": "doing"}`}, nil)
	e.Screen("work", "board", nil)
	e.WaitHealth("screen:work.board", "error")
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a", "status": "doing", "note": "!"}`}, nil)
	e.Screen("work", "board", nil)
	for _, h := range e.Health() {
		if h.Subject == "screen:work.board" {
			t.Fatalf("a screen that draws again is healthy: %+v", h)
		}
	}
	e.Project("dialogs", strings.Replace(strings.Replace(m, `"item": {"title": "title + note"}`, `"item": {"title": "title"}`, 1), `"blocks": [
    {"type": "list"`, `"blocks": [
    {"type": "dialog", "name": "more", "title": "More", "blocks": [{"type": "table", "title": "Broken", "source": {"collection": "tasks"}, "columns": [{"label": "X", "bind": "title + note"}]}]},
    {"type": "list"`, 1))
	e.Must("deck.record_upsert", map[string]any{"project": "dialogs", "collection": "tasks", "records": `{"title": "a", "status": "doing"}`}, nil)
	more := e.Read("dialogs", "board", map[string]any{"dialog": "more"}).Dialogs()[0].ID
	e.Read("dialogs", "board", map[string]any{"dialog": "more", "block": more})
	e.WaitHealth("screen:dialogs.board", "error")
	e.Screen("dialogs", "board", nil)
	red := false
	for _, h := range e.Health() {
		red = red || h.Subject == "screen:dialogs.board"
	}
	if !red {
		t.Fatal("a draw that left the dialog unread does not say the screen is healthy")
	}
	e.Must("deck.record_upsert", map[string]any{"project": "dialogs", "collection": "tasks", "records": `{"title": "a", "status": "doing", "note": "!"}`}, nil)
	e.Read("dialogs", "board", map[string]any{"dialog": "more", "block": more})
	for _, h := range e.Health() {
		if h.Subject == "screen:dialogs.board" {
			t.Fatalf("a read of the dialog that draws its block again is healthy: %+v", h)
		}
	}
}

// TestScreenBlocksFollowTheCatalog: a screen resolves into components of the catalog with data by its schema:
// containers, an aggregate, tabs, a record page and moves to it.
func TestScreenBlocksFollowTheCatalog(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebAgent()))
	check := harness.NewCatalogCheck(t)
	e.Project("notes", harness.WebManifest("http://127.0.0.1:1"))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "alpha", "score": 1}, map[string]any{"title": "beta", "score": 7},
			map[string]any{"title": "gamma", "score": 5})}, nil)

	main := e.View("notes", "main", nil)
	check.View(t, main)
	notes, score := main.Block("Notes").Data["value"], main.Block("Score").Data["value"]
	if string(notes) != "3" || string(score) != "12" {
		t.Fatalf("a stat counts the rows, or sums them by its expression: %s %s", notes, score)
	}
	rows := main.Block("All notes").Rows()
	if len(rows) != 3 || rows[0].Cells[0] != "beta" {
		t.Fatalf("a table inside a tab sorts by score: %+v", rows)
	}
	open := rows[0].Actions[0]
	if open["screen"] != "note" || open["project"] != "notes" || open["record"] != rows[0].ID {
		t.Fatalf("a row moves to the record page with its id: %v", open)
	}
	if p := rows[0].Actions[1]["params"].(map[string]any); p["note"] != rows[0].ID || rows[0].Actions[1]["command"] != "notes.touch" {
		t.Fatalf("a row command takes the record id: %v", rows[0].Actions[1])
	}
	top := main.Block("Views").Tabs[1].Blocks[0].Items()
	if len(top) != 2 || top[0].Meta != "score 7" {
		t.Fatalf("a list binds its lines: %+v", top)
	}
	if s := main.Block("Waiting here").State(); s != "empty" {
		t.Fatalf("a source without items is empty: %s", s)
	}

	id := int64(rows[0].ID.(float64))
	page := e.View("notes", "note", map[string]any{"record": id})
	check.View(t, page)
	if page.Title != "Note: beta" {
		t.Fatalf("a record page is titled with the record: %q", page.Title)
	}
	pd := page.Data
	card := harness.BlockData[struct {
		Fields []struct {
			Label string
			Value any
		}
		Actions []map[string]any
	}](t, pd["b0"]["value"])
	if len(card.Fields) != 2 || card.Fields[1].Value != float64(7) || card.Actions[0]["params"].(map[string]any)["note"] != float64(id) {
		t.Fatalf("a card shows the record of the page and its buttons take its id: %+v", card)
	}
	if better := harness.BlockData[[]harness.ListItem](t, pd["b1"]["items"]); len(better) != 0 {
		t.Fatalf("where reads the record of the page: %+v", better)
	}
	if code, out := e.Call("deck.screen_get", map[string]any{"project": "notes", "screen": "note"}); code != 404 || !strings.Contains(string(out), "record id") {
		t.Fatalf("a record page needs its record: %d %s", code, out)
	}
	if code, out := e.Call("deck.screen_get", map[string]any{"project": "notes", "screen": "note", "record": 999}); code != 404 {
		t.Fatalf("a record of another collection or none is not shown: %d %s", code, out)
	}

	var menu []struct {
		Project string
		Screens []struct{ Name string }
		Extra   []struct{ Name string }
	}
	e.MenuOf(&menu)
	if len(menu) != 2 || menu[0].Project != "" || menu[0].Screens[0].Name != "schedule" || menu[1].Project != "notes" ||
		len(menu[1].Screens) != 1 || menu[1].Screens[0].Name != "main" || len(menu[1].Extra) != 2 || menu[1].Extra[0].Name != "documents" || menu[1].Extra[1].Name != "settings" {
		t.Fatalf("the menu has deck's screens, then the project menu with its documents and settings apart: %+v", menu)
	}
	for _, name := range []string{"cockpit", "schedule", "files", "settings"} {
		check.View(t, e.Read("", name, nil))
	}

	// A custom block, a document and a list whose details an expression gives as an object follow the catalog, read by
	// the owner and, without their bodies, by anyone else.
	e.Project("pages", harness.Manifest(`{"collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "score": {"type": "integer"}}, "required": ["title"]}}],
  "screens": [{"name": "main", "title": "Pages", "blocks": [
    {"type": "custom", "title": "Chart", "document": "custom/chart.html", "source": {"collection": "notes"}},
    {"type": "document", "title": "Guide", "document": "docs/guide.md"},
    {"type": "list", "title": "Scored", "source": {"collection": "notes"}, "item": {"title": "title", "details": "{'score': score}"}}]}],
  "menu": ["main"]}`))
	e.Must("deck.record_upsert", map[string]any{"project": "pages", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha", "score": 1})}, nil)
	e.Must("deck.document_save", map[string]any{"project": "pages", "name": "custom/chart.html", "kind": "custom", "text": "<p>chart</p>"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "pages", "name": "docs/guide.md", "kind": "doc", "text": "# Guide"}, nil)
	pages := e.View("pages", "main", nil)
	if d := pages.Block("Scored").Items(); len(d) != 1 || !strings.Contains(d[0].Details, `"score": 1`) {
		t.Fatalf("details an expression gives as an object are its JSON text: %+v", d)
	}
	_, tok := e.Token("reader", "deck.screen_get", "deck.document_get", "deck.records_list")
	var raw json.RawMessage
	e.As(tok).Must("deck.screen_get", map[string]any{"project": "pages", "screen": "main"}, &raw)
	brief := e.ViewOf(raw)
	check.View(t, brief)
	for _, title := range []string{"Chart", "Guide"} {
		if v := string(brief.Block(title).Data["value"]); !strings.Contains(v, `"size"`) || !strings.Contains(v, `"whole"`) {
			t.Fatalf("a read by anyone but the owner gives the body of %s by its size and the read of it whole: %s", title, v)
		}
	}
}

// TestInvalidScreenIsRefusedWithItsReason: a screen outside the catalog or with broken references is refused on save.
func TestInvalidScreenIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	good := harness.WebManifest("http://127.0.0.1:1")
	e.Project("notes", good)
	for _, tc := range []struct{ from, to, want string }{
		{`{"type": "stat", "title": "Notes", "source": {"collection": "notes"}}`, `{"type": "hologram"}`,
			`value must be one of 'actions', 'card', 'chart', 'columns', 'custom', 'diagram', 'dialog', 'document', 'filter', 'form', 'list', 'log', 'media', 'stat', 'table', 'tabs'`},
		{`"value": "sum(rows, .score)"`, `"value": "sum(items, .score)"`, `value: unknown field "items"`},
		{`{"type": "list", "title": "Waiting here", "source": {"from": "deck.asks_list"}, "item": {"title": "what"}}`,
			`{"type": "list", "source": {"from": "deck.asks_list"}, "item": {"title": "whom"}}`, `unknown field "whom"`},
		{`{"type": "list", "title": "Waiting here", "source": {"from": "deck.asks_list"}, "item": {"title": "what"}}`,
			`{"type": "log", "source": {"from": "deck.process_chat_get", "input": {"process": "=_id"}}}`, `source: the log is read on a page of a process`},
		{`{"type": "list", "title": "Waiting here", "source": {"from": "deck.asks_list"}, "item": {"title": "what"}}`,
			`{"type": "table", "source": {"from": "deck.project_delete"}, "columns": [{"label": "N", "bind": "name"}]}`, `source: deck.project_delete is not a deck command that only reads`},
		{`{"type": "list", "title": "Waiting here", "source": {"from": "deck.asks_list"}, "item": {"title": "what"}}`,
			`{"type": "table", "source": {"from": "deck.models_list"}, "columns": [{"label": "N", "bind": "name"}]}`, `deck.models_list gives no list of objects`},
		{`{"type": "actions", "title": "Run", "actions": [{"label": "Work", "command": "work"}]}`,
			`{"type": "card", "fields": [{"label": "T", "bind": "title"}]}`, `a card shows the record of its page`},
		{`{"type": "actions", "title": "Run", "actions": [{"label": "Work", "command": "work"}]}`,
			`{"type": "actions", "actions": [{"label": "Open", "screen": "note"}]}`, `screen "note" shows a record of notes`},
		{`"record": "notes"`, `"record": "papers"`, `record: unknown collection "papers"`},
		{`"where": "score > record.score"`, `"where": "score > rec.score"`, `unknown field "rec"`},
		{`{"label": "Open", "screen": "note"}`, `{"label": "Open", "screen": "nowhere"}`, `unknown screen "nowhere"`},
		{`{"label": "Open", "screen": "note"}`, `{"label": "Open"}`, `a button has a command, a screen or a url`},
		{`{"label": "Open", "screen": "note"}`, `{"label": "Open", "screen": "note", "when": "scor > 1"}`, `when: unknown field "scor"`},
		{`"item": {"title": "title", "meta": "'score ' + string(score)"}`, `"title": "x"`, `missing property 'item'`},
		{`{"type": "tabs", "title": "Views", "tabs": [`, `{"type": "tabs", "blocks": [{"type": "stat", "source": {"collection": "notes"}}], "tabs": [`, `additional properties 'blocks' not allowed`},
		{`{"type": "columns", "blocks": [`, `{"type": "columns", "tabs": [{"title": "x", "blocks": []}], "blocks": [`, `additional properties 'tabs' not allowed`},
		{`"menu": ["main"]`, `"menu": ["main", "note"]`, `menu: screen "note" is a record page`},
	} {
		if !strings.Contains(good, tc.from) {
			t.Fatalf("fixture lacks %s", tc.from)
		}
		bad := strings.Replace(good, tc.from, tc.to, 1)
		code, out := e.Call("deck.manifest_save", map[string]any{"project": "notes", "manifest": bad})
		if code != 422 || !strings.Contains(string(out), tc.want) {
			t.Fatalf("%s is refused with %q: %d %s", tc.to, tc.want, code, out)
		}
	}
}

// TestScreenTopicReadsOnlyTheBlocksItChanges: after an event the client reads only the blocks of its topic.
func TestScreenTopicReadsOnlyTheBlocksItChanges(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebAgent()))
	e.Project("notes", harness.WebManifest("http://127.0.0.1:1"))
	// paths are the blocks a topic reads, with the tab and dialog of extra shown, or with each tab shown in turn.
	paths := func(project, screen, topic string, extra ...string) []string {
		var reads []*harness.View
		switch {
		case len(extra) > 1:
			reads = append(reads, e.Read(project, screen, map[string]any{"topic": topic, "tab": extra[0], "dialog": extra[1]}))
		case len(extra) > 0:
			reads = append(reads, e.Read(project, screen, map[string]any{"topic": topic, "tab": extra[0]}))
		default:
			for _, tab := range e.Read(project, screen, nil).Tabs() {
				reads = append(reads, e.Read(project, screen, map[string]any{"topic": topic, "tab": tab.Key}))
			}
			if len(reads) == 0 {
				reads = append(reads, e.Read(project, screen, map[string]any{"topic": topic}))
			}
		}
		var out []string
		for _, v := range reads {
			if v.Whole || v.Title != "" || len(v.Blocks) != 0 {
				t.Fatalf("a topic gives only data: %+v", v)
			}
			for _, p := range v.Paths() {
				if !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
		}
		slices.Sort(out)
		return out
	}
	// of names the blocks of a screen by their titles, a tab's untitled block by its tab, so no index id is held.
	of := func(project, screen string, titles ...string) []string {
		v := e.Read(project, screen, nil)
		var ids []string
		for _, title := range titles {
			b := v.Find(title)
			for _, tab := range v.Tabs() {
				if b == nil && tab.Key == title {
					b = tab.Blocks[0]
				}
			}
			if b == nil {
				t.Fatalf("%s has no block %q", screen, title)
			}
			ids = append(ids, b.ID)
		}
		slices.Sort(ids)
		return ids
	}
	if got := paths("notes", "main", "collection", ""); !slices.Equal(got, of("notes", "main", "Notes", "Score", "All notes", "Run")) {
		t.Fatalf("collection reads the blocks of collections, of the tab shown: %v", got)
	}
	if got := paths("notes", "main", "collection", "Top"); !slices.Equal(got, of("notes", "main", "Notes", "Score", "Top", "Run")) {
		t.Fatalf("the tab shown is the one asked for: %v", got)
	}
	if got := paths("notes", "main", "asks"); !slices.Equal(got, of("notes", "main", "Waiting here")) {
		t.Fatalf("asks reads the asks block: %v", got)
	}
	// Today's lists show only while they have a row, so a topic that changes one draws Today whole.
	for _, topic := range []string{"feed", "asks", "processes"} {
		if v := e.Read("", "cockpit", map[string]any{"topic": topic}); !v.Whole {
			t.Fatalf("%s draws Today whole, as its lists come and go: %+v", topic, v)
		}
	}
	// at names a settings block by its title, so a block added before it moves no id the test holds.
	settings := e.Shown("", "settings")
	at := func(titles ...string) []string {
		var ids []string
		for _, title := range titles {
			id, _ := settings.Find(title)
			if id == "" {
				t.Fatalf("settings has no block %q", title)
			}
			ids = append(ids, id)
		}
		return ids
	}
	// The lessons of the memory wait in their closed dialog; its kinds share the map's one read.
	memory := at("Kinds of memory", "What feeds what")
	for _, topic := range []string{"health", "models"} {
		want := slices.Concat(at("Waiting for you", "Models, where they come from", "Modules", "Broken now", "Modules failing now", "Checks that pass"), memory, at("deck"))
		if topic == "health" {
			want = append(want, at("deck takes", "Space on the disk")...)
		}
		slices.Sort(want)
		if got := paths("", "settings", topic); !slices.Equal(got, want) {
			t.Fatalf("%s reads what is broken and passes, the accounts, the modules, the memory, the version and on health the space: %v", topic, got)
		}
		if got := paths("", "settings", topic, "Health", "checks"); !slices.Contains(got, at("Everything deck checks")[0]) {
			t.Fatalf("%s reads every check in its open dialog: %v", topic, got)
		}
		models := at("Models")[0]
		if shown := e.Read("", "settings", map[string]any{"topic": topic, "tab": "Models", "dialog": "models"}).Paths(); !slices.Contains(shown, models) {
			t.Fatalf("%s reads the models once their tab is shown: %v", topic, shown)
		}
	}
	if got := paths("", "settings", "documents"); !slices.Contains(got, at("Modules")[0]) {
		t.Fatalf("documents reads the projects, whose descriptions are their prompts: %v", got)
	}
	for _, topic := range []string{"projects", "spaceship"} {
		if v := e.Read("notes", "main", map[string]any{"topic": topic}); !v.Whole || len(v.Data) != 5 {
			t.Fatalf("a topic no block reads gives the whole screen with its data but of the tab not shown: %s, %v", topic, v.Paths())
		}
	}
}

// TestProcessPageShowsItsLogInTheWordsOfACP: the log of an open process is on its page, each tool call tied to its
// update, and a new line sends the log topic.
func TestProcessPageShowsItsLogInTheWordsOfACP(t *testing.T) {
	t.Parallel()
	more := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Req.OnEvent(provider.Event{Kind: provider.EventThought, Text: "plan"})
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "t1", Title: "Read", Text: `{"path": "a"}`})
		c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "t1", Status: "failed", Text: "no such file"})
		<-more
		c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: strings.Repeat("x", 5000)})
		<-ctx.Done()
		return provider.Result{}
	}))

	p := e.Project("quiet", harness.TestManifest([]string{harness.AgentCommand("job", "")}, nil))
	id := e.Run(p, "job")
	e.Until("three lines", func() bool {
		l := e.Log(id)
		if len(l) > 3 {
			t.Fatalf("more lines than the turn wrote: %v %+v", l, e.Proc(id))
		}
		return len(l) == 3
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := e.Events(ctx)
	close(more)
	harness.WaitEvent(t, stream, events.Event{Topic: "log"})
	e.Until("four lines", func() bool { return len(e.Log(id)) == 4 })

	harness.NewCatalogCheck(t).View(t, e.Read("", "process", map[string]any{"record": id}))
	data := e.Screen("", "process", map[string]any{"record": id})
	lines := harness.BlockData[[]map[string]string](t, data["b2"]["lines"])
	if len(lines) != 4 || lines[3]["kind"] != "thought" || lines[2]["kind"] != "tool" || lines[2]["id"] != "t1" || lines[2]["title"] != "Read" ||
		lines[1]["kind"] != "tool_update" || lines[1]["id"] != "t1" || lines[1]["status"] != "failed" || len(lines[0]["text"]) != 5000 {
		t.Fatalf("the log keeps the words of ACP, newest first, and keeps a message whole: %v", lines)
	}
	card := harness.BlockData[struct {
		Fields []struct {
			Label string
			Value any
		}
		Actions []map[string]any
	}](t, data["b0"]["value"])
	say := harness.BlockData[map[string]any](t, data["b2"]["say"])
	if len(card.Actions) != 1 || card.Actions[0]["verb"] != "stop" || say["command"] != "deck.process_tell" || say["input"] != "text" ||
		harness.BlockData[string](t, data["b2"]["since"]) == "" {
		t.Fatalf("the page of a running process offers stop, and its log a message to it and how long it runs: %+v %v", card, say)
	}
	e.Must("deck.process_tell", map[string]any{"process": id, "text": "look at b too"}, nil)
	data = e.Screen("", "process", map[string]any{"record": id})
	owner := harness.BlockData[[]map[string]any](t, data["b2"]["lines"])[0]
	del, _ := owner["delete"].(map[string]any)
	if owner["kind"] != "owner" || owner["text"] != "look at b too" || owner["status"] != "waiting" || del == nil {
		t.Fatalf("the owner's message is the newest line, waiting with its delete: %v", owner)
	}
	e.Must(del["command"].(string), del["params"].(map[string]any), nil)
	if first := harness.BlockData[[]map[string]any](t, e.Screen("", "process", map[string]any{"record": id})["b2"]["lines"])[0]; first["kind"] == "owner" {
		t.Fatalf("a message the agent did not take is deleted: %v", first)
	}
	running := e.CockpitRunning()
	if len(running) != 1 || running[0].Title != "job" || running[0].Meta != "quiet" || running[0].Actions[0]["screen"] != "process" {
		t.Fatalf("the cockpit lists the running process with a move to its page: %+v", running)
	}
	e.Must("deck.process_stop", map[string]any{"process": id}, nil)
	e.WaitState(id, "stopped")
	if running := e.CockpitRunning(); len(running) != 0 {
		t.Fatalf("a stopped process is not running: %+v", running)
	}
}

// TestAValueIsFixedTextOrAnExpression: a value from the item is the expression =<field>, =_id the id of the record;
// a value written as $record.<field> is refused with the expression to write.
func TestAValueIsFixedTextOrAnExpression(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	m := harness.Manifest(`{"collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "id": {"type": "string"}}, "required": ["title"]}}],
  "commands": [{"name": "touch", "title": "Touch", "description": "Touches a note.", "result": {"type": "object"},
    "input": {"type": "object", "properties": {"score": {"type": "string"}, "note": {"type": "integer", "format": "record"}}, "required": ["note"]},
    "executor": {"type": "agent", "prompt": "Touch."}}],
  "screens": [{"name": "main", "title": "Notes", "blocks": [{"type": "table", "title": "Notes", "source": {"collection": "notes"},
    "columns": [{"label": "Title", "bind": "title"}],
    "actions": [{"label": "Touch", "command": "touch", "params": {"note": "%[1]s", "score": "%[2]s"}}, {"label": "Open", "screen": "note"}]}]},
    {"name": "note", "title": "Note", "record": "notes", "blocks": [{"type": "form", "title": "Again", "command": "touch",
      "values": {"note": "%[1]s", "score": "%[2]s"}}]}]}`)
	e.Project("notes", fmt.Sprintf(m, "=_id", "=title"))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "a", "id": "mine"})}, nil)
	rows := harness.BlockData[[]harness.ScreenRow](t, e.Screen("notes", "main", nil)["b0"]["rows"])
	params, _ := rows[0].Actions[0]["params"].(map[string]any)
	if len(rows) != 1 || params["note"] != rows[0].ID || params["score"] != "a" {
		t.Fatalf("a button takes the id of the record and its field: %+v", rows)
	}
	var form struct{ Values map[string]any }
	_ = json.Unmarshal(e.Screen("notes", "note", map[string]any{"record": rows[0].ID})["b0"]["value"], &form)
	if form.Values["note"] != rows[0].ID || form.Values["score"] != "a" {
		t.Fatalf("a form takes the record of the page: %+v", form)
	}
	code, out := e.Call("deck.project_create", map[string]any{"name": "new", "manifest": fmt.Sprintf(m, "$record.id", "$record.title")})
	if code != 422 || !strings.Contains(string(out), "=_id") {
		t.Fatalf("a value from the item is written as =<expression>: %d %s", code, out)
	}
}

// TestAnExpressionReadsARowOfDeckAndAFieldWithNoNameOfItsOwn: =_id on a block that reads a deck command and
// =$env["<field>"] for a field whose name is no name of an expression give their values.
func TestAnExpressionReadsARowOfDeckAndAFieldWithNoNameOfItsOwn(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	pid := e.Project("notes", harness.Manifest(`{"collections": [{"name": "notes", "description": "Notes", "key": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "first-name": {"type": "string"}, "in": {"type": "string"}}, "required": ["title"]}}],
  "commands": [{"name": "touch", "title": "Touch", "description": "Touches.", "result": {"type": "object"},
    "input": {"type": "object", "properties": {"process": {"type": "integer"}, "who": {"type": "string"}}},
    "executor": {"type": "agent", "prompt": "Touch."}}],
  "screens": [{"name": "main", "title": "Main", "blocks": [
    {"type": "table", "title": "Runs", "source": {"from": "deck.processes_list"}, "columns": [{"label": "Command", "bind": "command"}],
      "actions": [{"label": "Touch", "command": "touch", "params": {"process": "=_id"}}]},
    {"type": "table", "title": "Notes", "source": {"collection": "notes"}, "columns": [{"label": "Title", "bind": "title"}],
      "actions": [{"label": "Who", "command": "touch", "params": {"who": "=$env[\"first-name\"]"}}, {"label": "Where", "command": "touch", "params": {"who": "=$env[\"in\"]"}}]}]}]}`))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "a", "first-name": "Ann", "in": "Oslo"})}, nil)
	e.Run(pid, "touch")
	data := e.Screen("notes", "main", nil)
	runs := harness.BlockData[[]harness.ScreenRow](t, data["b0"]["rows"])
	notes := harness.BlockData[[]harness.ScreenRow](t, data["b1"]["rows"])
	p, _ := runs[0].Actions[0]["params"].(map[string]any)
	n, _ := notes[0].Actions[0]["params"].(map[string]any)
	w, _ := notes[0].Actions[1]["params"].(map[string]any)
	if len(runs) != 1 || p["process"] != runs[0].ID || n["who"] != "Ann" || w["who"] != "Oslo" {
		t.Fatalf("the buttons give the id of the run and the field: %+v / %+v", runs, notes)
	}
}

// TestATextThatMentionsAnOldParamIsNoParam: only a value written as $param.<name> is the old form; a label or a
// description that mentions it is text.
func TestATextThatMentionsAnOldParamIsNoParam(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	m := harness.Manifest(`{"commands": [{"name": "touch", "title": "Touch", "description": "Touches.",
    "result": {"type": "object"}, "input": {"type": "object", "properties": {"n": {"type": "string"}}}, "executor": {"type": "agent", "prompt": "Touch."}}],
  "screens": [{"name": "main", "title": "Main", "blocks": [{"type": "actions", "title": "Runs",
    "description": "Old screens wrote $param.n", "actions": [{"label": "Touch", "command": "touch", "params": {"n": "%s"}}]}]}]}`)
	e.Project("notes", fmt.Sprintf(m, "7"))
	if code, out := e.Call("deck.project_create", map[string]any{"name": "old", "manifest": fmt.Sprintf(m, "$param.n")}); code != 422 || !strings.Contains(string(out), "=param.n") {
		t.Fatalf("a value of the old form is refused with the new one: %d %s", code, out)
	}
}

func TestScreenSortsNumbersAndResolvesRowParams(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	p := e.Project("items", numbersManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "items", "collection": "items",
		"records": harness.Jsonl(map[string]any{"id": 1, "name": "nine", "score": 9}, map[string]any{"id": 2, "name": "hundred", "score": 100},
			map[string]any{"id": 3, "name": "twenty", "score": 20})}, nil)
	rows := e.ScreenRows(p, "main")
	if len(rows) != 1 || rows[0].Cells[0] != "hundred" {
		t.Fatalf("descending numeric sort must put 100 first, got %v", rows)
	}
	params, _ := rows[0].Actions[0]["params"].(map[string]any)
	if params["name"] != "hundred" || params["why"] != "best" || params["item"] == nil {
		t.Fatalf("row action params must be resolved from the record, got %v", rows[0])
	}
}

// TestNewBlocksAreRefusedWithTheirReason: a form, custom block or filter that cannot work is refused on save.
func TestNewBlocksAreRefusedWithTheirReason(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("web", harness.WebNotes)
	for _, tc := range []struct{ from, to, want string }{
		{`{"type": "form", "title": "Score a title", "command": "score"}`, `{"type": "board", "title": "Work"}`, "/screens/0/blocks/1/type"},
		{`"command": "score"}`, `"keep_open": true}`, "missing property 'command'"},
		{`"command": "score"}`, `"command": "launch"}`, `unknown command "launch"`},
		{`"command": "score"}`, `"command": "deck.record_update"}`, "edits the record of its page"},
		{`"command": "score"}`, `"command": "score", "save": "papers"}`, "additional properties 'save' not allowed"},
		{`"command": "score"}`, `"command": "score", "actions": [{"label": "x", "command": "touch"}]}`, "additional properties 'actions' not allowed"},
		{`"command": "score"}`, `"source": {"collection": "notes"}}`, "missing property 'from'"},
		{`"document": "custom/chart.html", `, ``, "missing property 'document'"},
		{`"filter": ["source"]`, `"filter": ["origin"]`, `filter: unknown field "origin"`},
		{`{"label": "Mark", "command": "mark"}`, `{"label": "Go", "screen": "main"}`, "/actions/0': missing property 'command'"},
		{`{"label": "Mark", "command": "mark"}`, `{"label": "Draw", "command": "deck.model_call"}`, "a button calls a command of its module"},
		{`{"type": "form", "title": "Score a title", "command": "score"}`, `{"type": "stat", "source": {"collection": "notes"}, "filter": ["title"]}`, "additional properties 'filter' not allowed"},
		{`{"type": "form", "title": "Score a title", "command": "score"}`, `{"type": "list", "source": {"from": "deck.projects_list"}, "item": {"title": "names"}}`, `unknown field "names"`},
		{`{"type": "form", "title": "Score a title", "command": "score"}`, `{"type": "list", "source": {"from": "nowhere"}, "item": {"title": "name"}}`, "nowhere is not a deck command that only reads"},
		{`{"type": "form", "title": "Score a title", "command": "score"}`, `{"type": "stat", "source": {"collection": "notes"}, "item": {"title": "title"}}`, "additional properties 'item' not allowed"},
	} {
		if !strings.Contains(harness.WebNotes, tc.from) {
			t.Fatalf("fixture lacks %s", tc.from)
		}
		bad := strings.Replace(harness.WebNotes, tc.from, tc.to, 1)
		code, out := e.Call("deck.manifest_save", map[string]any{"project": "web", "manifest": bad})
		if code != 422 || !strings.Contains(string(out), tc.want) {
			t.Fatalf("%s is refused with %q: %d %s", tc.to, tc.want, code, out)
		}
	}
}

// TestABlockOfACommandDeckNoLongerHasTurnsOffOnlyThatBlock: a saved screen that reads a deck command deck no longer
// has still loads, as a module of before; only that block is an error, and a save with it is refused.
func TestABlockOfACommandDeckNoLongerHasTurnsOffOnlyThatBlock(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	m := harness.Manifest(`{"screens": [{"name": "main", "title": "Main", "blocks": [
    {"type": "list", "source": {"from": "deck.projects_list"}, "item": {"title": "name"}},
    {"type": "list", "source": {"from": "deck.models_list", "rows": "models"}, "item": {"title": "name"}}]}]}`)
	e.Project("old", m)
	// A screen saved when deck still had deck.providers_list.
	e.PlantRevision("old", "manifest.json", strings.ReplaceAll(m, "deck.models_list", "deck.providers_list"))
	var ps []struct {
		Name          string
		ManifestError string `json:"manifest_error"`
	}
	e.Must("deck.projects_list", nil, &ps)
	if i := slices.IndexFunc(ps, func(p struct {
		Name          string
		ManifestError string `json:"manifest_error"`
	}) bool {
		return p.Name == "old"
	}); i < 0 || ps[i].ManifestError != "" {
		t.Fatalf("the module still loads: %+v", ps)
	}
	data := e.Screen("old", "main", nil)
	if string(data["b0"]["state"]) == `"error"` || !strings.Contains(string(data["b1"]["error"]), "providers_list") {
		t.Fatalf("only the block of the command that is gone is an error: %v", data)
	}
	code, out := e.Call("deck.manifest_save", map[string]any{"project": "old", "manifest": strings.Replace(m, "deck.models_list", "deck.providers_list", 1)})
	if code == 200 || !strings.Contains(string(out), "providers_list") {
		t.Fatalf("a save with the command that is gone is refused: %d %s", code, out)
	}
}

// TestTheMasterSettingsShowWhatItDoesOnSchedule: the settings of a project list what its commands do by themselves,
// leave out the empty tools, tokens and secrets; the documents of the master are files.
func TestTheMasterSettingsShowWhatItDoesOnSchedule(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	check := harness.NewCatalogCheck(t)
	settings := e.View("master", "settings", nil)
	check.View(t, settings)
	data := e.View("master", "settings", map[string]any{"tab": "Runs by itself"}).Data
	// The master's schedules stand paused in the tests: what is paused lists them.
	var sched []harness.ListItem
	for id, d := range data {
		if strings.Contains(string(d["items"]), "30 10 * * *") {
			sched = harness.BlockData[[]harness.ListItem](t, data[id]["items"])
		}
	}
	if len(sched) == 0 {
		t.Fatalf("the settings of the master list its runs on schedule: %v", settings.Paths())
	}
	for _, gone := range []string{"Tools", "Tokens with access", "Secrets"} {
		if settings.Find(gone) != nil {
			t.Fatalf("an empty block is left out of the settings of the master: %s", gone)
		}
	}
	docs := harness.BlockData[[]map[string]any](t, e.ScreenBlock("", "files", "Modules", map[string]any{"params": `{"path": "master/documents"}`})["files"])
	if len(docs) == 0 {
		t.Fatalf("the documents of the master are a folder of files")
	}
}

var ocrManifest = harness.Manifest(`{
  "collections": [{"name": "docs", "description": "Recognized files", "key": "key", "display": "name", "schema": {"type": "object", "required": ["key", "name"],
    "properties": {"key": {"type": "string"}, "name": {"type": "string"}, "status": {"type": "string"}, "text": {"type": "string"}, "private": {"type": "string"}}}}],
  "screens": [{"name": "docs", "title": "OCR", "blocks": [
    {"type": "table", "title": "Files", "source": {"collection": "docs", "sort": "name"},
      "columns": [{"label": "File", "bind": "name"}, {"label": "Status", "bind": "status", "format": "tag"}, {"label": "Text", "bind": "(text ?? '')[:160]"}],
      "actions": [{"label": "Open", "screen": "doc"}]},
    {"type": "list", "title": "Recent", "source": {"collection": "docs"}, "item": {"title": "name", "meta": "status"}},
    {"type": "media", "title": "Shelf", "source": {"collection": "docs"}, "item": {"title": "name", "icon": "'file-text'"}}
  ]}, {"name": "doc", "title": "File", "record": "docs", "blocks": [{"type": "card", "fields": [{"label": "Text", "bind": "text"}]}]}],
  "menu": ["docs"]
}`)

// TestATableSendsOnlyWhatItsColumnsShow: a table, a list and a media block send the values their columns and items
// show, never the record: a long recognized text goes only as far as its column cuts it, a field no block shows not at all.
func TestATableSendsOnlyWhatItsColumnsShow(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	id := e.Project("ocr", ocrManifest)
	text := strings.Repeat("recognized ", 400) + "THE-TAIL"
	e.Must("deck.record_upsert", map[string]any{"project": "ocr", "collection": "docs", "records": harness.Jsonl(
		map[string]any{"key": "a", "name": "scan.pdf", "status": "done", "text": text, "private": "NOT-SHOWN"})}, nil)
	var raw []json.RawMessage
	e.Must("deck.screen_get", map[string]any{"project": "ocr", "screen": "docs"}, &raw)
	all := ""
	for _, m := range raw {
		all += string(m)
	}
	if strings.Contains(all, "THE-TAIL") || strings.Contains(all, "NOT-SHOWN") || !strings.Contains(all, text[:160]) || strings.Contains(all, text[:161]) {
		t.Fatalf("the screen sends what the blocks show and nothing more of the record: %d bytes", len(all))
	}
	rows := e.ScreenRows(id, "docs")
	if len(rows) != 1 || len(rows[0].Cells) != 3 || len(rows[0].Actions) != 1 {
		t.Fatalf("the table row is its three cells and its button: %+v", rows)
	}
	if rows[0].Actions[0]["record"] == nil {
		t.Fatalf("the button keeps the record it opens: %+v", rows[0].Actions[0])
	}
}

// TestATabsWhenIsDecksOwn: a tab hidden by when stands only on deck's own screens; a module's manifest with one is
// refused on save and warned on read, as an older deck saved it. spec: SCR-025
func TestATabsWhenIsDecksOwn(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	tabbed := strings.Replace(harness.SideManifest, `"blocks": [`, `"blocks": [{"type": "tabs", "tabs": [{"title": "Trades", "blocks": [`, 1)
	tabbed = strings.Replace(tabbed, `"bind": "title"}]}]}]}`, `"bind": "title"}]}]}]}]}]}`, 1)
	e.Project("tabbed", tabbed)
	when := strings.Replace(tabbed, `{"title": "Trades", "blocks"`, `{"title": "Trades", "when": "!project.builtin", "blocks"`, 1)
	if when == tabbed {
		t.Fatal("the fixture lost its tab")
	}
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "tabbed", "manifest": when}); code != 422 ||
		!strings.Contains(string(out), "only on deck's own screens") || !strings.Contains(string(out), "when") {
		t.Fatalf("a save refuses a module's tab with when: %d %s", code, out)
	}
	// A tab with when an older deck saved before a save refused it.
	e.PlantRevision("tabbed", "manifest.json", when)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "tabbed"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool {
		return strings.Contains(w, "only on deck's own screens") && strings.Contains(w, "when")
	}) {
		t.Fatalf("a stored tab with when is a warning on read: %v", read.Warnings)
	}
}
