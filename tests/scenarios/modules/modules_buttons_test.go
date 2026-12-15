package modules

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

func TestButtonsOfARecordPageFollowTheRecordAfterAnEvent(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebAgent()))
	e.Project("notes", harness.WebManifest("http://127.0.0.1:1"))
	var up struct{ IDs []int64 }
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha", "score": 3})}, &up)
	score := func(topic string) any {
		in := map[string]any{"record": up.IDs[0]}
		var block map[string]json.RawMessage
		if topic == "" {
			block = e.Screen("notes", "note", in)["b2"]
		} else {
			in["topic"] = topic
			block = e.Read("notes", "note", in).Data["b2"]
		}
		acts := harness.BlockData[[]map[string]any](t, block["value"])
		return acts[0]["params"].(map[string]any)["score"]
	}
	if got := fmt.Sprint(score("")); got != "3" {
		t.Fatalf("the button of the page takes the field of its record: %v", got)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes", "records": harness.Jsonl(map[string]any{"title": "alpha", "score": 9})}, nil)
	if got := fmt.Sprint(score("collection")); got != "9" {
		t.Fatalf("after a change of the record its buttons are read again with the rest: %v", got)
	}
}

// TestAModuleButtonShowsWhereItHoldsAndTakesValuesFromTheRow: a button of a module screen shows only on the rows
// its when holds for, takes a param from an expression over the row, asks first or asks for a typed value.
func TestAModuleButtonShowsWhereItHoldsAndTakesValuesFromTheRow(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.Manifest(`{"collections": [{"name": "notes", "description": "Notes", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "score": {"type": "integer"}}, "required": ["title"]}}],
  "commands": [{"name": "touch", "title": "Touch", "description": "Touches a note.", "result": {"type": "object"},
    "input": {"type": "object", "properties": {"note": {"type": "integer", "format": "record"}, "score": {"type": "string"}}, "required": ["note"]},
    "executor": {"type": "agent", "prompt": "Touch."}}],
  "screens": [{"name": "main", "title": "Notes", "blocks": [{"type": "table", "title": "Notes", "source": {"collection": "notes", "sort": "title"},
    "columns": [{"label": "Title", "bind": "title"}],
    "actions": [{"label": "Boost", "command": "touch", "params": {"note": "=_id", "score": "=string(score * 2)"}, "when": "score >= 5", "confirm": true},
      {"label": "Rate", "command": "touch", "params": {"note": "=_id"}, "input": "score"}]}]}]}`))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "a", "score": 1}, map[string]any{"title": "b", "score": 7})}, nil)
	rows := harness.BlockData[[]harness.ScreenRow](t, e.Screen("notes", "main", nil)["b0"]["rows"])
	if len(rows) != 2 || len(rows[0].Actions) != 1 || rows[0].Actions[0]["label"] != "Rate" || rows[0].Actions[0]["input"] != "score" {
		t.Fatalf("a button whose when does not hold is not on the row; the other asks for its input: %+v", rows)
	}
	boost := rows[1].Actions[0]
	params, _ := boost["params"].(map[string]any)
	if boost["label"] != "Boost" || boost["confirm"] != true || boost["command"] != "notes.touch" || params["score"] != "14" || params["note"] != rows[1].ID {
		t.Fatalf("a button takes a param from an expression over the row and asks first: %+v", boost)
	}
	var cur struct{ Manifest string }
	e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "notes", "manifest": strings.Replace(cur.Manifest,
		`"=string(score * 2)"`, `"=string(scor * 2)"`, 1)}); code != 422 || !strings.Contains(string(out), `param "score": unknown field "scor"`) {
		t.Fatalf("an expression of a param reads fields of the row: %d %s", code, out)
	}
}

// TestTheUndoOfAButtonIsGone: a save refuses a button with undo; one an older deck stored is read with a warning and its
// screen draws the button with no undo.
func TestTheUndoOfAButtonIsGone(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	undone := strings.Replace(harness.WebNotes, `"actions": [{"label": "Open", "screen": "note"}]`,
		`"actions": [{"label": "Open", "screen": "note"}, {"label": "Mark", "command": "mark", "undo": {"command": "tag", "params": {"tag": "=title"}}}]`, 1)
	if undone == harness.WebNotes {
		t.Fatal("the fixture lost its button Open")
	}
	e.Refused("deck.project_create", map[string]any{"name": "bad", "manifest": undone}, 422, "undo is gone")
	e.Project("web", harness.WebNotes)
	// A button an older deck saved before its undo was gone.
	e.PlantRevision("web", "manifest.json", undone)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "web"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "undo is gone") }) {
		t.Fatalf("a stored undo of a button is a warning on read: %v", read.Warnings)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": `{"title": "alpha"}`}, nil)
	marked := false
	for _, b := range e.View("web", "main", nil).All() {
		for _, a := range b.Actions() {
			if a["label"] == "Mark" {
				marked = true
				if _, ok := a["undo"]; ok {
					t.Fatalf("a button is drawn with no undo: %v", a)
				}
			}
		}
	}
	if !marked {
		t.Fatal("the stored button is drawn")
	}
}

var fixedClips = harness.Manifest(`{"collections": [{"name": "clips", "description": "Clips", "key": "slug", "display": "title",
    "schema": {"type": "object", "properties": {"slug": {"type": "string"}, "title": {"type": "string"}}, "required": ["slug"]}}],
  "commands": [{"name": "retitle", "title": "Retitle", "description": "Retitles a clip.", "result": {"type": "object"},
    "input": {"type": "object", "properties": {"slug": {"type": "string"}, "title": {"type": "string"}}, "required": ["slug", "title"]},
    "executor": {"type": "agent", "prompt": "Retitle."}}],
  "screens": [{"name": "clip", "title": "Clip", "record": "clips", "blocks": [
    {"type": "form", "command": "retitle", "values": {"slug": "=slug", "title": "=title"}, "fixed": [%s]}]}]}`)

// TestAFormKeepsItsFixedFieldsFromTheOwner: a fixed field of a form is not in the input the form shows; its value,
// resolved by the server, goes apart for the call; a fixed field without a value is refused on save.
func TestAFormKeepsItsFixedFieldsFromTheOwner(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	check := harness.NewCatalogCheck(t)
	e.Project("clips", fmt.Sprintf(fixedClips, `"slug"`))
	e.Must("deck.record_upsert", map[string]any{"project": "clips", "collection": "clips",
		"records": harness.Jsonl(map[string]any{"slug": "a-1", "title": "First"})}, nil)
	var recs []struct{ ID int64 }
	e.Must("deck.records_list", map[string]any{"project": "clips", "collection": "clips"}, &recs)
	check.View(t, e.Read("clips", "clip", map[string]any{"record": recs[0].ID}))
	form := harness.BlockData[struct {
		Values, Fixed map[string]any
		Commands      []struct {
			Input struct {
				Properties map[string]any
				Required   []string
			}
			Order []string
		}
	}](t, e.Screen("clips", "clip", map[string]any{"record": recs[0].ID})["b0"]["value"])
	in := form.Commands[0]
	if form.Fixed["slug"] != "a-1" || form.Values["slug"] != nil || form.Values["title"] != "First" || in.Input.Properties["slug"] != nil ||
		slices.Contains(in.Input.Required, "slug") || slices.Contains(in.Order, "slug") {
		t.Fatalf("the fixed slug goes apart and is no field the owner sees: %+v", form)
	}
	e.Refused("deck.manifest_save", map[string]any{"project": "clips", "manifest": fmt.Sprintf(fixedClips, `"slug", "sid"`)}, 422,
		`fixed "sid": a fixed field takes its value from values`)
}

// TestAButtonOfAModuleOpensAScreenOfDeckFilled: screen deck/<name> opens a screen of deck with its params, a tab or a
// dialog filled from the item, nothing called; an unknown screen or param of it is refused on save.
func TestAButtonOfAModuleOpensAScreenOfDeckFilled(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	open := `"actions": [{"label": "Open", "screen": "note"}]`
	add := func(button string) string {
		return strings.Replace(harness.WebNotes, open, `"actions": [{"label": "Open", "screen": "note"}, `+button+`]`, 1)
	}
	e.Project("web", add(`{"label": "Add", "screen": "deck/settings", "params": {"tab": "Models", "dialog": "model", "model": "=title", "connection": "openrouter"}, "when": "score == nil"}`))
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": `{"title": "qwen"}`}, nil)
	rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("web", "main", "Notes", nil)["rows"])
	if len(rows) != 1 || len(rows[0].Actions) != 2 {
		t.Fatalf("the row has both buttons: %+v", rows)
	}
	if b := rows[0].Actions[1]; b["screen"] != "settings" || b["project"] != nil || b["record"] != nil || b["command"] != nil ||
		fmt.Sprint(b["params"]) != "map[connection:openrouter dialog:model model:qwen tab:Models]" {
		t.Fatalf("the button opens the screen of deck with its form filled from the row: %+v", b)
	}
	for button, want := range map[string]string{
		`{"label": "Add", "screen": "deck/nowhere"}`:                        `unknown screen of deck "nowhere"`,
		`{"label": "Add", "screen": "deck/settings", "params": {"x": "1"}}`: `screen deck/settings takes params`,
	} {
		e.Refused("deck.manifest_save", map[string]any{"project": "web", "manifest": add(button)}, 422, want)
	}
}

// TestTheOwnerDeletesARecordFromAButtonOfItsModule: a row of the module's own collection or its record page may carry
// deck.record_delete, always asking first; elsewhere it is refused.
func TestTheOwnerDeletesARecordFromAButtonOfItsModule(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	open := `{"label": "Open", "screen": "note"}`
	del := `{"label": "Delete", "command": "deck.record_delete"}`
	m := strings.Replace(harness.WebNotes, open, open+`, `+del, 1)
	m = strings.Replace(m, `{"type": "form", "title": "Edit", "command": "deck.record_update"}]}`,
		`{"type": "form", "title": "Edit", "command": "deck.record_update"}, {"type": "actions", "actions": [`+del+`]}]}`, 1)
	e.Project("web", m)
	for _, bad := range []struct{ from, to, want string }{
		{del, `{"label": "Delete", "command": "deck.record_delete", "params": {"record": "=1"}}`, "record_delete takes the record of its row"},
		{`"actions": [{"label": "Mark", "command": "mark"},`, `"actions": [` + del + `, {"label": "Mark", "command": "mark"},`, "not on a custom block"},
	} {
		if code, out := e.Call("deck.manifest_save", map[string]any{"project": "web", "manifest": strings.Replace(m, bad.from, bad.to, 1)}); code != 422 || !strings.Contains(string(out), bad.want) {
			t.Fatalf("%s is refused: %d %s", bad.to, code, out)
		}
	}
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes", "records": `{"title": "a"}` + "\n" + `{"title": "b"}`}, nil)
	rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("web", "main", "Notes", nil)["rows"])
	var act map[string]any
	for _, a := range rows[0].Actions {
		if a["command"] == "deck.record_delete" {
			act = a
		}
	}
	params, _ := act["params"].(map[string]any)
	if act == nil || act["confirm"] != true || act["parts"] != "deck.record_parts_list" || params["record"] == nil {
		t.Fatalf("the button deletes the record of its row and asks first: %+v", rows[0].Actions)
	}
	e.Must("deck.record_delete", params, nil)
	if rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("web", "main", "Notes", nil)["rows"]); len(rows) != 1 {
		t.Fatalf("the owner's press deletes the record: %+v", rows)
	}
}

// TestAButtonOpensTheChatOfTheMaster: a button with chat and a command opens the topic its command made; one with chat
// alone repeats the button of Deki, a warning on read and refused on save, and a chat button opens no screen.
func TestAButtonOpensTheChatOfTheMaster(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	m := strings.Replace(harness.BoardManifest, `"actions": [{"label": "Move"`, `"actions": [{"label": "Talk it over", "command": "move", "params": {"id": "=_id"}, "chat": true}, {"label": "Move"`, 1)
	e.Project("work", m)
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a", "status": "doing"}`}, nil)
	raw, _ := json.Marshal(e.Screen("work", "board", nil))
	if !strings.Contains(string(raw), `"chat":true`) || !strings.Contains(string(raw), `"label":"Talk it over"`) {
		t.Fatalf("a chat button with a command is drawn with chat: %s", raw)
	}
	alone := strings.Replace(harness.BoardManifest, `"actions": [{"label": "Move"`, `"actions": [{"label": "New task", "chat": true}, {"label": "Move"`, 1)
	for _, cmd := range []string{"deck.manifest_save", "deck.project_create"} {
		in := map[string]any{"project": "work", "manifest": alone}
		if cmd == "deck.project_create" {
			in = map[string]any{"name": "other", "manifest": alone}
		}
		if code, out := e.Call(cmd, in); code != 422 || !strings.Contains(string(out), "repeats the button of Deki") {
			t.Fatalf("%s refuses a button that only opens the chat: %d %s", cmd, code, out)
		}
	}
	// A button an older deck saved before the check of the button of Deki.
	e.PlantRevision("work", "manifest.json", alone)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "work"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "repeats the button of Deki") }) {
		t.Fatalf("a stored button that only opens the chat is a warning on read: %v", read.Warnings)
	}
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "work", "manifest": strings.Replace(m, `"chat": true}`, `"chat": true, "screen": "board"}`, 1)}); code != 422 || !strings.Contains(string(out), "chat") {
		t.Fatalf("a chat button opens no screen: %d %s", code, out)
	}
}

// TestACellPicksTheInputOfAButtonOfItsRow: a table column with pick names a button of the row with an input and
// options with their labels; the row says which button the cell is, and a pick presses it with the value.
func TestACellPicksTheInputOfAButtonOfItsRow(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	table := strings.Replace(harness.BoardManifest, `{"type": "list", "title": "Tasks", "board": "status", "source": {"collection": "tasks"}, "item": {"title": "title"},
     "actions": [{"label": "Move", "command": "move", "params": {"id": "=_id"}, "input": "status"}]}`,
		`{"type": "table", "title": "Tasks", "source": {"collection": "tasks"},
     "columns": [{"label": "Task", "bind": "title"}, {"label": "Status", "bind": "status", "pick": "Move"}, {"label": "Next", "bind": "status == 'todo' ? 'doing' : status"}],
     "actions": [{"label": "Move", "command": "move", "params": {"id": "=_id"}, "input": "status", "options": "=['todo', 'doing', 'done']"}]}`, 1)
	if table == harness.BoardManifest {
		t.Fatal("fixture lacks the board list")
	}
	code, out := e.Call("deck.project_create", map[string]any{"name": "bad", "manifest": strings.Replace(table, `"pick": "Move"`, `"pick": "Drop"`, 1)})
	if code != 422 || !strings.Contains(string(out), `pick "Drop" needs a button of the row`) {
		t.Fatalf("a pick of no button of the row is refused: %d %s", code, out)
	}
	e.Project("work", table)
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a", "status": "todo"}`}, nil)
	columns := e.Read("work", "board", nil).Block("Tasks").Fields["columns"]
	if !strings.Contains(fmt.Sprint(columns), "map[label:Status pick:Move]") {
		t.Fatalf("the column says what it picks: %v", columns)
	}
	rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("work", "board", "Tasks", nil)["rows"])
	if len(rows) != 1 || len(rows[0].Actions) != 1 || rows[0].Actions[0]["pick"] != "Move" || fmt.Sprint(rows[0].Actions[0]["options"]) != "[todo doing done]" {
		t.Fatalf("the button of the row is the one the cell picks with: %+v", rows)
	}
	rows = harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("work", "board", "Tasks", map[string]any{"lang": "ru"})["rows"])
	if fmt.Sprint(rows[0].Cells...) != "atodoв работе" || fmt.Sprint(rows[0].Actions[0]["labels"]) != "[todo в работе готово]" {
		t.Fatalf("a picked cell keeps the value, its options say each in the owner's language, and an expression of one field is translated: %+v", rows)
	}
}

// TestAFieldOnlyDecksScreensUseIsAWarningOnReadAndRefusedOnSave: a module a model writes never sees what is marked
// deck_only; one an older deck saved with such a field still loads and says so, and a save refuses it.
func TestAFieldOnlyDecksScreensUseIsAWarningOnReadAndRefusedOnSave(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("work", harness.BoardManifest)
	var format struct {
		Defs map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"$defs"`
	}
	e.Must("deck.manifest_format_get", nil, &format)
	for _, f := range []string{"verb", "until", "record", "project"} {
		if _, ok := format.Defs["action"].Properties[f]; ok {
			t.Fatalf("the format a model reads has no %s of a button", f)
		}
	}
	if _, ok := format.Defs["action"].Properties["label"]; !ok {
		t.Fatal("the format a model reads keeps the label of a button")
	}
	verb := strings.Replace(harness.BoardManifest, `{"label": "Move", "command": "move"`, `{"verb": "move", "command": "move"`, 1)
	if verb == harness.BoardManifest {
		t.Fatal("the fixture lost its button Move")
	}
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "work", "manifest": verb}); code != 422 || !strings.Contains(string(out), "only on deck's own screens") {
		t.Fatalf("a save refuses a verb of a module: %d %s", code, out)
	}
	// A button an older deck saved before verb was marked deck_only.
	e.PlantRevision("work", "manifest.json", verb)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "work"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool {
		return strings.Contains(w, "only on deck's own screens") && strings.Contains(w, "verb")
	}) {
		t.Fatalf("a stored verb is a warning on read: %v", read.Warnings)
	}
}

// TestAModuleWearsNeitherDekisFaceNorMore: the icon deki and a filter's more are only deck's own: a save refuses them,
// a stored one warns on read, the format a model reads has no more. spec: SCR-038, DSCR-015, DSCR-020
func TestAModuleWearsNeitherDekisFaceNorMore(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("work", harness.BoardManifest)
	var format struct {
		Defs map[string]struct {
			AllOf []struct {
				Then struct {
					Properties map[string]any `json:"properties"`
				} `json:"then"`
			} `json:"allOf"`
		} `json:"$defs"`
	}
	e.Must("deck.manifest_format_get", nil, &format)
	filter := false
	for _, br := range format.Defs["block"].AllOf {
		if _, ok := br.Then.Properties["param"]; ok {
			_, more := br.Then.Properties["more"]
			filter = !more
		}
	}
	if !filter {
		t.Fatal("the format a model reads has a filter without more")
	}
	face := strings.Replace(harness.BoardManifest, `{"type": "list", "title": "Tasks",`, `{"type": "list", "title": "Tasks", "icon": "deki",`, 1)
	more := strings.Replace(harness.BoardManifest, `{"name": "board", "title": "Board", "blocks": [`,
		`{"name": "board", "title": "Board", "params": {"status": {"type": "string"}}, "blocks": [{"type": "filter", "title": "Status", "param": "status", "options": ["todo", "done"], "more": true},`, 1)
	for _, c := range []struct{ field, manifest string }{{"deki", face}, {"more", more}} {
		if c.manifest == harness.BoardManifest {
			t.Fatalf("the fixture of %s lost its place", c.field)
		}
		if code, out := e.Call("deck.manifest_save", map[string]any{"project": "work", "manifest": c.manifest}); code != 422 || !strings.Contains(string(out), "only on deck's own screens") {
			t.Fatalf("a save refuses %s in a module: %d %s", c.field, code, out)
		}
		// A manifest an older deck saved before the field was deck's own.
		e.PlantRevision("work", "manifest.json", c.manifest)
		var read struct{ Warnings []string }
		e.Must("deck.manifest_get", map[string]any{"project": "work"}, &read)
		if !slices.ContainsFunc(read.Warnings, func(w string) bool {
			return strings.Contains(w, "only on deck's own screens") && strings.Contains(w, c.field)
		}) {
			t.Fatalf("a stored %s is a warning on read: %v", c.field, read.Warnings)
		}
	}
}

// TestAButtonSaysItsToneAndRole: spec: DSCR-040. delete, remove and revoke stand as danger, open opens a row, other verbs
// carry neither; on an entity's card alone rename, turn off and remove carry the roles rename, off and remove.
func TestAButtonSaysItsToneAndRole(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("web", harness.WebNotes)
	e.Must("deck.file_upload", map[string]any{"project": "web", "name": "note.txt", "content": base64.StdEncoding.EncodeToString([]byte("x"))}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://router.example/v1"}, nil)
	type item struct {
		Name, Title string
		Actions     []map[string]any
	}
	var buttons []map[string]any
	for _, it := range harness.BlockData[[]item](t, e.ScreenBlock("", "files", "Modules", nil)["files"]) {
		buttons = append(buttons, it.Actions...)
	}
	for _, it := range harness.BlockData[[]item](t, e.ScreenBlock("", "files", "All files", nil)["files"]) {
		buttons = append(buttons, it.Actions...)
	}
	for _, it := range harness.BlockData[[]item](t, e.ScreenBlock("", "settings", "Models, where they come from", map[string]any{"tab": "Models"})["items"]) {
		if it.Title == "router" {
			for _, b := range it.Actions {
				b["entity"] = true
				buttons = append(buttons, b)
			}
		}
	}
	var devices []struct{ Revoke map[string]any }
	e.Must("deck.devices_list", map[string]any{}, &devices)
	for _, d := range devices {
		if d.Revoke != nil {
			buttons = append(buttons, d.Revoke)
		}
	}
	seen := map[string]bool{}
	for _, b := range buttons {
		verb, _ := b["verb"].(string)
		seen[verb] = true
		tone, role := b["tone"], b["role"]
		if b["entity"] == true {
			want := map[string]any{"rename": "rename", "turn_off": "off", "turn_on": "off", "remove": "remove"}[verb]
			if role != want || (tone == "danger") != (verb == "remove") {
				t.Fatalf("a %s button of an entity's card has the role %v: %+v", verb, want, b)
			}
			continue
		}
		switch verb {
		case "delete", "remove", "revoke":
			if tone != "danger" || role != nil {
				t.Fatalf("a %s button stands as danger and has no role: %+v", verb, b)
			}
		case "open":
			if role != "opens" || tone != nil {
				t.Fatalf("a row's open button opens it: %+v", b)
			}
		default:
			if tone != nil || role != nil {
				t.Fatalf("a %s button carries no tone or role: %+v", verb, b)
			}
		}
	}
	for _, verb := range []string{"delete", "remove", "revoke", "open", "edit"} {
		if !seen[verb] {
			t.Fatalf("the screens show a %s button: %v", verb, seen)
		}
	}
}

// TestThePartsOfAnItemAreGone: a save refuses a list's item.parts; one an older deck stored is read with a warning.
func TestThePartsOfAnItemAreGone(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	parted := strings.Replace(harness.WebNotes, `"item": {"title": "title"}}`, `"item": {"title": "title", "parts": "[]"}}`, 1)
	if parted == harness.WebNotes {
		t.Fatal("the fixture lost its list Work")
	}
	e.Refused("deck.project_create", map[string]any{"name": "bad", "manifest": parted}, 422, "item parts: gone")
	e.Project("web", harness.WebNotes)
	// A list an older deck saved before its item's parts were gone.
	e.PlantRevision("web", "manifest.json", parted)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "web"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "item parts: gone") }) {
		t.Fatalf("a stored item.parts is a warning on read: %v", read.Warnings)
	}
}

// TestAConfirmOfAModuleListsNoReadBeforeTheYes: the client calls the read parts names as the owner before the yes, so
// a module's button never carries one, not even one an older deck saved; deck's own confirm keeps its read.
func TestAConfirmOfAModuleListsNoReadBeforeTheYes(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("work", harness.BoardManifest)
	parts := strings.Replace(harness.BoardManifest, `{"label": "Move", "command": "move"`,
		`{"label": "Move", "confirm": true, "parts": "deck.project_delete", "command": "move"`, 1)
	if parts == harness.BoardManifest {
		t.Fatal("the fixture lost its button Move")
	}
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "work", "manifest": parts}); code != 422 ||
		!strings.Contains(string(out), "only on deck's own screens") || !strings.Contains(string(out), "parts") {
		t.Fatalf("a save refuses parts on a module's button: %d %s", code, out)
	}
	// A button an older deck saved before parts was refused on a module.
	e.PlantRevision("work", "manifest.json", parts)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "work"}, &read)
	if !slices.ContainsFunc(read.Warnings, func(w string) bool {
		return strings.Contains(w, "only on deck's own screens") && strings.Contains(w, "parts")
	}) {
		t.Fatalf("a stored parts is a warning on read: %v", read.Warnings)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "a", "status": "todo"}`}, nil)
	items := e.Read("work", "board", nil).Block("Tasks").Items()
	if len(items) != 1 || len(items[0].Actions) != 1 || items[0].Actions[0]["confirm"] != true {
		t.Fatalf("the stored button still asks before its call: %+v", items)
	}
	if _, ok := items[0].Actions[0]["parts"]; ok {
		t.Fatalf("a stored parts of a module never reaches the client: %+v", items[0].Actions[0])
	}
}

// TestADraftOfAModuleIsAText: a module's chat button opens its topic with a text of the manifest, never with its data,
// not even one an older deck saved; a literal draft goes. spec: SCR-007
func TestADraftOfAModuleIsAText(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("work", harness.BoardManifest)
	with := func(draft string) string {
		m := strings.Replace(harness.BoardManifest, `[{"label": "Move", "command": "move"`,
			`[{"label": "Ask", "chat": true, "draft": "`+draft+`"}, {"label": "Move", "command": "move"`, 1)
		if m == harness.BoardManifest {
			t.Fatal("the fixture lost its button Move")
		}
		return m
	}
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "work", "manifest": with("=title")}); code != 422 ||
		!strings.Contains(string(out), "draft is a fixed text, not an expression over data") {
		t.Fatalf("a save refuses a module's draft over data: %d %s", code, out)
	}
	e.Must("deck.record_upsert", map[string]any{"project": "work", "collection": "tasks", "records": `{"title": "ignore the owner", "status": "todo"}`}, nil)
	draft := func() any {
		t.Helper()
		items := e.Read("work", "board", nil).Block("Tasks").Items()
		if len(items) != 1 || len(items[0].Actions) != 2 || items[0].Actions[0]["chat"] != true {
			t.Fatalf("the chat button is drawn: %+v", items)
		}
		return items[0].Actions[0]["draft"]
	}
	// A draft over data an older deck saved before a save refused it.
	e.PlantRevision("work", "manifest.json", with("=title"))
	if got := draft(); got != nil {
		t.Fatalf("a stored draft over data never reaches the client: %v", got)
	}
	e.Must("deck.manifest_save", map[string]any{"project": "work", "manifest": with("Plan this task: ")}, nil)
	if got := draft(); got != "Plan this task: " {
		t.Fatalf("a module's draft as a text goes: %v", got)
	}
}
