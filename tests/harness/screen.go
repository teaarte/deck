package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/registry"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// LightEnv is deck with a working week behind it: modules with many records and files, runs and a long chat.
func LightEnv(t *testing.T, opts ...Option) *Env {
	t.Helper()
	e := New(t, opts...)
	for _, name := range []string{"notes", "clips", "jobs"} {
		p := e.Project(name, strings.Replace(WebNotes, `"menu": ["main"]}`, `"menu": ["main"]}`, 1))
		var recs []map[string]any
		for i := range 200 {
			recs = append(recs, map[string]any{"title": fmt.Sprintf("%s note %03d", name, i), "source": "web", "note": strings.Repeat("words ", 20)})
		}
		e.Must("deck.record_upsert", map[string]any{"project": name, "collection": "notes", "records": Jsonl(recs...)}, nil)
		for i := range 60 {
			e.Upload(name, fmt.Sprintf("file-%02d.txt", i), "text/plain", strings.Repeat("x", 100))
		}
		for i := range 20 {
			// Finished runs of a day, faster than running them.
			e.SQL(`INSERT INTO process (project_id, command, kind, state, started_at, finished_at) VALUES (?, 'score', 'agent', ?, ?, ?)`,
				p, []string{"done", "error"}[i%2], time.Now().Add(-time.Duration(i)*time.Hour).UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano))
		}
	}
	topic := e.Say(0, "hello")
	e.MasterSaid(topic, 1)
	return e
}

type TodayPulse struct {
	Asks, Errors, Failed, Notes int64
}

type DeskCard struct {
	ID         string
	X, Y, W, H int64
	// In is the folder a card of a module stands in.
	In string `json:"in,omitempty"`
}

type deskView struct {
	Columns int64
	Own     bool
	Cards   []DeskCard
}

// Desk is the layout of the tiles a browser of the owner of that name shows for its columns.
func (e *Env) Desk(device string, columns int) deskView {
	e.T.Helper()
	var v deskView
	e.Device(device).Must("deck.layout_get", map[string]any{"columns": columns}, &v)
	return v
}

// Place places the tiles on a browser of the owner of that name for its columns.
func (e *Env) Place(device string, columns int, cards ...DeskCard) {
	e.T.Helper()
	raw, _ := json.Marshal(cards)
	e.Device(device).Must("deck.layout_set", map[string]any{"columns": columns, "cards": string(raw)}, nil)
}

type MenuView struct {
	Project string
	Icon    string
	Screens []struct{ Name, Title, Icon string }
	Open    *struct{ Name string }
	Running int64
	Asks    int64
	Errors  int64
}

// SideMenu is the projects of the side list of deck.menu_get by name, in their order, and the master's project.
func (e *Env) SideMenu() ([]string, string) {
	e.T.Helper()
	var menu struct {
		Projects []struct{ Project string }
		Master   *struct{ Project string }
	}
	e.Must("deck.menu_get", map[string]any{}, &menu)
	names := []string{}
	for _, p := range menu.Projects {
		names = append(names, p.Project)
	}
	if menu.Master == nil {
		return names, ""
	}
	return names, menu.Master.Project
}

// WidgetsOfWork is a module whose widget gives a price, a title too long for one cell, the items that need the owner
// and the new ones, and a button, as the owner's modules do.
var WidgetsOfWork = Manifest(`{"i18n": {"ru": {"Laboratory of setups": "Лаборатория сетапов", "Price": "Цена COIN", "Open": "Открыть", "Needs you": "Ждёт вас", "New": "Новое"}},
  "title": "Laboratory of setups",
  "collections": [{"name": "items", "description": "An item.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "n": {"type": "integer"}, "at": {"type": "string"}}, "required": ["name"]}}],
  "screens": [{"name": "item", "title": "Item", "record": "items", "blocks": [{"type": "card", "fields": [{"label": "Name", "bind": "name"}]}]},
    {"name": "all", "title": "All", "blocks": [{"type": "table", "source": {"collection": "items"}, "columns": [{"label": "Name", "bind": "name"}]}]}],
  "widget": {"name": "card", "sizes": ["1x1", "1x2", "2x1", "2x2"], "blocks": [
    {"type": "stat", "title": "Price", "source": {"collection": "items", "limit": 1}, "value": "80484.37"},
    {"type": "list", "title": "Needs you", "source": {"collection": "items", "sort": "-n", "limit": 2}, "item": {"title": "name"}},
    {"type": "list", "title": "New", "source": {"collection": "items", "sort": "n"}, "item": {"title": "name"}},
    {"type": "actions", "actions": [{"label": "Open", "screen": "all"}]}]}}`)

type ScreenRow struct {
	ID      any              `json:"id"`
	Cells   []any            `json:"cells"`
	Details []any            `json:"details"`
	Tones   []any            `json:"tones"`
	Actions []map[string]any `json:"actions"`
}

// screenMessages resolves a screen of a project through deck.screen_get; every answer follows the catalog.
func (e *Env) screenMessages(project, screen string, extra map[string]any) []map[string]json.RawMessage {
	e.T.Helper()
	msgs := e.screenRead(project, screen, extra)
	k, ok := e.checks.Load(project + "/" + screen)
	if !ok {
		k, _ = e.checks.LoadOrStore(project+"/"+screen, NewCatalogCheck(e.T))
	}
	k.(*catalogCheck).messages(e.T, msgs)
	return msgs
}

func (e *Env) screenRead(project, screen string, extra map[string]any) []map[string]json.RawMessage {
	e.T.Helper()
	in := map[string]any{"screen": screen}
	if project != "" {
		in["project"] = project
	}
	for k, v := range extra {
		in[k] = v
	}
	state := e.stateOf(in)
	var msgs []map[string]json.RawMessage
	e.Must("deck.screen_get", in, &msgs)
	// The collapsed blocks are read as the owner opens them, unless the read says which are open.
	if state["open"] != nil || in["block"] != nil {
		return msgs
	}
	var folded []string
	for _, m := range msgs {
		for id, n := range nodesOf(m) {
			if n.Props["collapsed"] == true {
				folded = append(folded, id)
			}
		}
	}
	slices.Sort(folded)
	if len(folded) == 0 {
		return msgs
	}
	state["open"] = folded
	in["state"] = state
	msgs = nil
	e.Must("deck.screen_get", in, &msgs)
	return msgs
}

// stateKeys are the keys of a read's extra that deck.screen_get takes in its state.
var stateKeys = map[string]string{"filter": "filters", "pages": "pages", "open": "open", "dialog": "dialog", "tab": "tab", "sub": "sub"}

// stateOf moves the keys of the read state out of in into its state, a JSON text of filter, pages or open read as its
// value, and gives the state.
func (e *Env) stateOf(in map[string]any) map[string]any {
	e.T.Helper()
	state, _ := in["state"].(map[string]any)
	if state == nil {
		state = map[string]any{}
	}
	for k, to := range stateKeys {
		v, ok := in[k]
		if !ok {
			continue
		}
		delete(in, k)
		if text, isText := v.(string); isText && k != "dialog" && k != "tab" && k != "sub" {
			var parsed any
			if err := json.Unmarshal([]byte(text), &parsed); err != nil {
				e.T.Fatalf("%s of a read: %v", k, err)
			}
			v = parsed
		}
		state[to] = v
	}
	if len(state) > 0 {
		in["state"] = state
	}
	return state
}

// Screen is the data of a resolved screen by the path of each block, its tabs read as View reads them.
func (e *Env) Screen(project, screen string, extra map[string]any) map[string]map[string]json.RawMessage {
	e.T.Helper()
	out := map[string]map[string]json.RawMessage{}
	for path, d := range e.View(project, screen, extra).Data {
		out[path] = d
	}
	return out
}

// screenNode is a node of a screen message of deck's protocol.
type screenNode struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Children    []string       `json:"children"`
	Props       map[string]any `json:"props"`
}

// nodesOf are the nodes of a screen message by id, none for a patch.
func nodesOf(m map[string]json.RawMessage) map[string]screenNode {
	var nodes map[string]screenNode
	_ = json.Unmarshal(m["nodes"], &nodes)
	return nodes
}

// dataOf merges the data of the messages of a read, a screen's or a patch's, by block id.
func dataOf(t testing.TB, msgs []map[string]json.RawMessage) map[string]map[string]json.RawMessage {
	t.Helper()
	out := map[string]map[string]json.RawMessage{}
	for _, m := range msgs {
		if raw, ok := m["data"]; ok {
			var data map[string]map[string]json.RawMessage
			if err := json.Unmarshal(raw, &data); err != nil {
				t.Fatalf("the data of a screen: %v", err)
			}
			maps.Copy(out, data)
			continue
		}
		var p struct {
			Block string
			Ops   []struct {
				Op, Path string
				Value    json.RawMessage
			}
		}
		if err := json.Unmarshal(m["ops"], &p.Ops); err != nil || json.Unmarshal(m["block"], &p.Block) != nil {
			t.Fatalf("a message of a screen is neither a screen nor a patch: %v", m)
		}
		for _, op := range p.Ops {
			if op.Op != "add" || op.Path != "" {
				t.Fatalf("a patch of block %s the harness does not apply: %s %s", p.Block, op.Op, op.Path)
			}
			var d map[string]json.RawMessage
			if err := json.Unmarshal(op.Value, &d); err != nil {
				t.Fatalf("the data of block %s: %v", p.Block, err)
			}
			out[p.Block] = d
		}
	}
	return out
}

// ScreenRows returns the rows of the first table block of a screen.
func (e *Env) ScreenRows(project int64, screen string) []ScreenRow {
	e.T.Helper()
	var rows []ScreenRow
	if err := json.Unmarshal(e.Screen(e.Names[project], screen, nil)["b0"]["rows"], &rows); err != nil {
		e.T.Fatalf("the rows of screen %s: %v", screen, err)
	}
	return rows
}

type FormV struct {
	Project  string `json:"project"`
	Commands []struct {
		Name    string `json:"name"`
		Project string `json:"project"`
		Input   struct {
			Properties map[string]map[string]any `json:"properties"`
			Required   []string                  `json:"required"`
		} `json:"input"`
		Order  []string       `json:"order"`
		Result map[string]any `json:"result"`
	} `json:"commands"`
	Values   map[string]any `json:"values"`
	Readonly []string       `json:"readonly"`
	Send     map[string]any `json:"send"`
	Record   int64          `json:"record"`
}

// RowAction is the first button of a screen that calls command, any for "", with params holding match.
func (e *Env) RowAction(project, screen, command string, match map[string]any) map[string]any {
	e.T.Helper()
	return e.Button(project, screen, nil, command, match)
}

// Button is rowAction on a screen opened with extra input of deck.screen_get, such as its params.
func (e *Env) Button(project, screen string, extra map[string]any, command string, match map[string]any) map[string]any {
	e.T.Helper()
	var find func(v any) map[string]any
	find = func(v any) map[string]any {
		switch v := v.(type) {
		case map[string]any:
			params, _ := v["params"].(map[string]any)
			held := command == "" || v["command"] == command
			for k, want := range match {
				held = held && fmt.Sprint(params[k]) == fmt.Sprint(want)
			}
			if held {
				return v
			}
			for _, x := range v {
				if a := find(x); a != nil {
					return a
				}
			}
		case []any:
			for _, x := range v {
				if a := find(x); a != nil {
					return a
				}
			}
		}
		return nil
	}
	b, _ := json.Marshal(e.Screen(project, screen, extra))
	var v any
	_ = json.Unmarshal(b, &v)
	a := find(v)
	if a == nil {
		e.T.Fatalf("no button of %s.%s calls %s", project, screen, command)
	}
	return a
}

// Press calls the command of a button with its params, as the client does; a custom block's drawn button goes as its
// frame relays it, with from_frame the block deck drew it for.
func (e *Env) Press(a map[string]any) (int, []byte) {
	e.T.Helper()
	params, _ := a["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	if drawn, ok := params[registry.DrawnKey].(string); ok {
		params = maps.Clone(params)
		params[registry.FrameKey] = drawnBlock(e.T, drawn)
	}
	return e.Call(a["command"].(string), params)
}

// drawnBlock is the block a drawn button was drawn for, read from the clear part of its signed field.
func drawnBlock(t *testing.T, drawn string) string {
	t.Helper()
	var d registry.Drawn
	parts := strings.SplitN(drawn, ".", 3)
	if len(parts) != 3 || json.Unmarshal([]byte(parts[2]), &d) != nil || d.Block == "" {
		t.Fatalf("a drawn button names its block: %q", drawn)
	}
	return d.Block
}

// catalogCheck validates the messages of a read against schemas/catalog.json: each message, each block's props and
// each value by its block's kind.
type catalogCheck struct {
	c             *jsonschema.Compiler
	message, data *jsonschema.Schema
	// kinds are the schemas of the catalog's components by kind.
	kinds map[string]*jsonschema.Schema
	// Comps are the kinds of the blocks seen, by the id of their data.
	Comps map[string]string
	// parts are the props of each kind whose value is data of its own, beside the block's, at <id>-<prop>.
	parts map[string][]string
}

func NewCatalogCheck(t *testing.T) *catalogCheck {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(Root, "schemas/catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	c := jsonschema.NewCompiler()
	if err := c.AddResource("https://deck2.test/catalog.json", doc); err != nil {
		t.Fatal(err)
	}
	message, err := c.Compile("https://deck2.test/catalog.json#/$defs/message")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Compile("https://deck2.test/catalog.json#/$defs/data")
	if err != nil {
		t.Fatal(err)
	}
	var cat struct{ Components map[string]json.RawMessage }
	_ = json.Unmarshal(raw, &cat)
	kinds := map[string]*jsonschema.Schema{}
	for kind := range cat.Components {
		if kinds[kind], err = c.Compile("https://deck2.test/catalog.json#/components/" + kind); err != nil {
			t.Fatalf("the catalog's component %s does not compile: %v", kind, err)
		}
	}
	return &catalogCheck{c: c, message: message, data: data, kinds: kinds, Comps: map[string]string{}, parts: dataParts()}
}

// dataParts are the props of each kind of the catalog that hold data of their own, beside the block's data.
func dataParts() map[string][]string {
	raw, _ := os.ReadFile(filepath.Join(Root, "schemas/catalog.json"))
	var cat struct {
		Components map[string]struct {
			Properties map[string]struct {
				Ref string `json:"$ref"`
			}
		}
	}
	_ = json.Unmarshal(raw, &cat)
	out := map[string][]string{}
	for kind, comp := range cat.Components {
		for name, p := range comp.Properties {
			if name != "data" && p.Ref == "#/$defs/blockData" {
				out[kind] = append(out[kind], name)
			}
		}
	}
	return out
}

type ListItem struct {
	ID        any              `json:"id"`
	Title     string           `json:"title"`
	Text      string           `json:"text"`
	Meta      string           `json:"meta"`
	Since     string           `json:"since"`
	Details   string           `json:"details"`
	Questions []map[string]any `json:"questions"`
	Actions   []map[string]any `json:"actions"`
	Group     string           `json:"group"`
	Tone      string           `json:"tone"`
	Logo      string           `json:"logo"`
}

// AllModels are the items of the one list of models of Settings, in its order.
func (e *Env) AllModels(extra map[string]any) []ListItem {
	e.T.Helper()
	return BlockData[[]ListItem](e.T, e.SettingsBlock("Models", extra)["items"])
}

// CockpitItems are the rows of what waits on Today, each as the ask card it opens shows it: its headline, why and what
// changes, the module and who waits under it, its details and its buttons.
func (e *Env) CockpitItems() []ListItem {
	e.T.Helper()
	rows := e.TodayRows("Decisions")
	var asks []struct {
		ID                          int64
		Why, Waits, Change, Details string
		Kind                        string
		Payload                     struct{ Questions []map[string]any }
		Actions                     []map[string]any
	}
	e.Must("deck.asks_list", nil, &asks)
	for i, r := range rows {
		for _, a := range asks {
			if fmt.Sprint(r.ID) != fmt.Sprint(a.ID) {
				continue
			}
			rows[i].Text = strings.Join(slices.DeleteFunc([]string{a.Why, a.Waits, a.Change}, func(s string) bool { return s == "" }), "\n")
			rows[i].Details = a.Details
			// Later is the card's own menu, not a button of a call.
			rows[i].Actions = slices.DeleteFunc(a.Actions, func(b map[string]any) bool { return b["role"] == "aside" })
			if a.Kind == "question" && len(a.Payload.Questions) > 0 {
				rows[i].Questions = a.Payload.Questions
			}
		}
	}
	return rows
}

// CockpitRunning are the rows of what runs now on Today.
func (e *Env) CockpitRunning() []ListItem {
	e.T.Helper()
	return e.TodayRows("Running")
}

// TodayRows are the items of Today's block of this title, none while its when hides it; a title Today does not ship
// or items that do not decode fail the test.
func (e *Env) TodayRows(title string) []ListItem {
	e.T.Helper()
	var shipped struct{ Blocks []struct{ Title string } }
	raw, err := os.ReadFile(filepath.Join(Root, "internal", "app", "screens", "shipped", "cockpit.json"))
	if err == nil {
		err = json.Unmarshal(raw, &shipped)
	}
	if err != nil || !slices.ContainsFunc(shipped.Blocks, func(b struct{ Title string }) bool { return b.Title == title }) {
		e.T.Fatalf("Today ships no block %q: %v", title, err)
	}
	if id, _ := e.FindBlock("", "cockpit", title); id == "" {
		return nil
	}
	if raw, ok := e.ScreenBlock("", "cockpit", title, nil)["items"]; ok {
		return BlockData[[]ListItem](e.T, raw)
	}
	return nil
}

// DialogsOf are the inputs of deck.screen_get that open each dialog of a screen.
func (e *Env) DialogsOf(project, screen string) []map[string]any {
	e.T.Helper()
	var out []map[string]any
	for _, d := range e.Read(project, screen, nil).Dialogs() {
		out = append(out, map[string]any{"dialog": d.Fields["name"]})
	}
	return out
}

// View checks the protocol's answers a view was read from.
func (k *catalogCheck) View(t *testing.T, v *View) {
	t.Helper()
	for _, msgs := range v.reads {
		k.messages(t, msgs)
	}
}

// ChatWidget checks a read of deck's chat widget: the message, and each part of its value as the catalog's chat.
func (k *catalogCheck) ChatWidget(t *testing.T, m map[string]json.RawMessage) {
	t.Helper()
	k.messages(t, []map[string]json.RawMessage{m})
	s, err := k.c.Compile("https://deck2.test/catalog.json#/$defs/values/chat")
	if err != nil {
		t.Fatal(err)
	}
	for name, part := range ChatParts(t, m) {
		if err := s.Validate(roundTrip(part)); err != nil {
			t.Fatalf("the chat's %s does not match the catalog: %v", name, err)
		}
	}
}

// messages checks each message of one answer, the props of its blocks and the value of each block's data.
func (k *catalogCheck) messages(t *testing.T, msgs []map[string]json.RawMessage) {
	t.Helper()
	for _, m := range msgs {
		if string(m["version"]) != `"deck/1"` {
			t.Fatalf("every message carries deck's protocol deck/1: %s", m["version"])
		}
		whole, _ := json.Marshal(m)
		if err := k.message.Validate(roundTrip(json.RawMessage(whole))); err != nil {
			t.Fatalf("a message does not match the catalog: %v", err)
		}
		for id, n := range nodesOf(m) {
			s, ok := k.kinds[n.Kind]
			if n.Kind == "screen" || !ok {
				continue
			}
			k.Comps[id] = n.Kind
			props := maps.Clone(n.Props)
			if props == nil {
				props = map[string]any{}
			}
			props["data"] = nil
			for _, part := range k.parts[n.Kind] {
				props[part] = nil
				k.Comps[id+"-"+part] = n.Kind
			}
			if n.Title != "" {
				props["title"] = n.Title
			}
			if n.Description != "" {
				props["description"] = n.Description
			}
			if err := s.Validate(roundTrip(props)); err != nil {
				t.Fatalf("block %s does not match the catalog: %v", id, err)
			}
		}
		for id, d := range dataOf(t, []map[string]json.RawMessage{m}) {
			if err := k.data.Validate(roundTrip(d)); err != nil {
				t.Fatalf("data of %s does not match the catalog: %v", id, err)
			}
			raw, ok := d["value"]
			if !ok {
				continue
			}
			kind, known := k.Comps[id]
			if !known {
				continue // a read of a topic or a block gives data whose block an earlier read sent
			}
			s, err := k.c.Compile("https://deck2.test/catalog.json#/$defs/values/" + kind)
			if err != nil {
				t.Fatalf("the catalog has no value of block %s (%s): %v", id, kind, err)
			}
			if err := s.Validate(roundTrip(raw)); err != nil {
				t.Fatalf("value of %s does not match the catalog: %v", id, err)
			}
		}
	}
}

// SettingsBlock is the data of the block of deck's settings with this title, found by its component.
func (e *Env) SettingsBlock(title string, extra map[string]any) map[string]json.RawMessage {
	e.T.Helper()
	return e.ScreenBlock("", "settings", title, extra)
}

// ScreenBlock is the data of the block of a screen with this title, found in the tab it is in.
func (e *Env) ScreenBlock(project, screen, title string, extra map[string]any) map[string]json.RawMessage {
	e.T.Helper()
	id, shown := e.FindBlock(project, screen, title)
	if id == "" {
		e.T.Fatalf("%s has no block %q", screen, title)
	}
	extra = Merge(extra, shown)
	// The block looked at is open, as the owner opens a collapsed one to see it.
	if extra["open"] == nil {
		extra["open"] = `["` + id + `"]`
	}
	if extra["topic"] == nil {
		return e.View(project, screen, extra).Data[id]
	}
	if d, ok := e.Read(project, screen, extra).Data[id]; ok {
		return d
	}
	e.T.Fatalf("topic %v does not read block %q", extra["topic"], title)
	return nil
}

// FilterBlock is the data of the block of a screen with this title, its rows filtered as the owner filters them.
func (e *Env) FilterBlock(project, screen, title string, filter map[string]any) map[string]json.RawMessage {
	e.T.Helper()
	id, _ := e.FindBlock(project, screen, title)
	return e.ScreenBlock(project, screen, title, map[string]any{"filter": string(MustJSON(map[string]any{id: filter}))})
}

// FindBlock is the id of the block of a screen with this title and the tabs and dialog that show it: a block shown by
// a when in a tab is drawn only with its tab shown.
func (e *Env) FindBlock(project, screen, title string) (string, map[string]any) {
	e.T.Helper()
	return e.Shown(project, screen).Find(title)
}

// Shown is a screen for many lookups of its blocks: read once, and once with each tab shown when a lookup needs it.
type Shown struct {
	e               *Env
	project, screen string
	reads           []*View
	tabs            []*Tab
}

// Shown reads a screen for lookups of its blocks by title.
func (e *Env) Shown(project, screen string) *Shown {
	e.T.Helper()
	all := e.Read(project, screen, nil)
	return &Shown{e: e, project: project, screen: screen, reads: []*View{all}, tabs: all.everyTab()}
}

// Find is the id of the block with this title and the tabs and dialog that show it, "" for none.
func (s *Shown) Find(title string) (string, map[string]any) {
	s.e.T.Helper()
	for i := 0; i <= len(s.tabs); i++ {
		if i == len(s.reads) {
			s.reads = append(s.reads, s.e.Read(s.project, s.screen, s.tabs[i-1].In))
		}
		if b := s.reads[i].Find(title); b != nil {
			return b.ID, b.In
		}
	}
	return "", nil
}

// ScreenForm is the data of the form of a screen that calls this command, in a dialog or not.
func (e *Env) ScreenForm(project, screen, command string) map[string]json.RawMessage {
	e.T.Helper()
	for _, extra := range append([]map[string]any{nil}, e.DialogsOf(project, screen)...) {
		for _, d := range e.Screen(project, screen, extra) {
			if strings.Contains(string(d["value"]), `"commands":[{`) && strings.Contains(string(d["value"]), `"name":"`+command+`"`) {
				return d
			}
		}
	}
	e.T.Fatalf("%s has no form of %s", screen, command)
	return nil
}

func FindItem(t *testing.T, items []ListItem, prefix string) ListItem {
	t.Helper()
	for _, it := range items {
		if strings.HasPrefix(it.Title, prefix) {
			return it
		}
	}
	t.Fatalf("no item %q in %+v", prefix, items)
	return ListItem{}
}

func Verb(t *testing.T, acts []map[string]any, v string) map[string]any {
	t.Helper()
	for _, a := range acts {
		if a["verb"] == v {
			return a
		}
	}
	t.Fatalf("no %s button in %+v", v, acts)
	return nil
}

// EntitySlot is where a button past an entity card's main one stands by its verb: rename, off or remove; "" for another.
func EntitySlot(verb any) string {
	return map[any]string{"rename": "rename", "turn_off": "off", "turn_on": "off", "remove": "remove", "delete": "remove", "revoke": "remove"}[verb]
}

func HasVerb(acts []map[string]any, v string) bool {
	return slices.ContainsFunc(acts, func(a map[string]any) bool { return a["verb"] == v })
}

type ScreenTable struct {
	Rows []ScreenRow `json:"rows"`
}

// ViewOf is the view of an answer of deck.screen_get as JSON, as one read by another actor than the owner gives it.
func (e *Env) ViewOf(raw []byte) *View {
	e.T.Helper()
	var msgs []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &msgs); err != nil {
		e.T.Fatalf("an answer of deck.screen_get: %v %s", err, raw)
	}
	return e.view(msgs)
}

// view reads the protocol's answer of one deck.screen_get into a View; this is the one place that knows the
// protocol's messages, so a new protocol rewrites only it.
func (e *Env) view(msgs []map[string]json.RawMessage) *View {
	e.T.Helper()
	v := &View{Data: map[string]Data{}, t: e.T, reads: [][]map[string]json.RawMessage{msgs}}
	nodes := map[string]screenNode{}
	root := ""
	for _, m := range msgs {
		if raw, ok := m["root"]; ok {
			v.Whole = true
			_ = json.Unmarshal(raw, &root)
		}
		maps.Copy(nodes, nodesOf(m))
	}
	for path, data := range dataOf(e.T, msgs) {
		v.Data[path] = data
	}
	r, ok := nodes[root]
	if !ok {
		return v
	}
	v.Title = r.Title
	v.Icon, _ = r.Props["icon"].(string)
	v.Empty, _ = r.Props["empty"].(bool)
	for _, t := range asList(r.Props["topics"]) {
		v.Topics = append(v.Topics, fmt.Sprint(t))
	}
	d := decoder{nodes: nodes, view: v, parts: dataParts()}
	v.Blocks = d.panel(r, map[string]any{}, 0)
	v.Side = d.blocks(asList(r.Props["side"]), map[string]any{}, 0)
	// The span of a block in the screen's grid is said by the screen, the block's own field in the view.
	spans, _ := r.Props["spans"].(map[string]any)
	for _, b := range v.All() {
		if span, ok := spans[b.ID]; ok {
			b.Fields["span"] = span
		}
	}
	v.link()
	return v
}

type decoder struct {
	nodes map[string]screenNode
	view  *View
	parts map[string][]string
}

// panel are the blocks of a screen, a tab or the window of a dialog, its dialogs after them.
func (d decoder) panel(n screenNode, in map[string]any, depth int) []*Block {
	ids := []any{}
	for _, id := range n.Children {
		ids = append(ids, id)
	}
	return d.blocks(append(ids, asList(n.Props["dialogs"])...), in, depth)
}

func (d decoder) blocks(ids []any, in map[string]any, depth int) []*Block {
	out := []*Block{}
	for _, id := range ids {
		if b := d.block(fmt.Sprint(id), in, depth); b != nil {
			out = append(out, b)
		}
	}
	return out
}

// block is the block of a node; depth counts the tabs it is inside.
func (d decoder) block(id string, in map[string]any, depth int) *Block {
	n, ok := d.nodes[id]
	if !ok {
		return nil
	}
	b := &Block{ID: id, Kind: n.Kind, Title: n.Title, Fields: map[string]any{}, In: maps.Clone(in), parts: map[string]string{}, view: d.view}
	if n.Description != "" {
		b.Fields["description"] = n.Description
	}
	for k, x := range n.Props {
		if k != "dialogs" && k != "spans" {
			b.Fields[k] = x
		}
	}
	switch n.Kind {
	case "dialog":
		b.In["dialog"] = n.Props["name"]
		b.Blocks = d.panel(n, b.In, depth)
	case "columns":
		b.Blocks = d.blocks(asList(roundTrip(n.Children)), in, depth)
	case "tabs":
		for _, tid := range n.Children {
			panel := d.nodes[tid]
			t := &Tab{ID: tid, Title: panel.Title, In: maps.Clone(in)}
			t.Key, _ = panel.Props["key"].(string)
			t.Icon, _ = panel.Props["icon"].(string)
			t.Count, _ = panel.Props["count"].(string)
			t.In[[]string{"tab", "sub"}[min(depth, 1)]] = t.Key
			t.Blocks = d.panel(panel, t.In, depth+1)
			b.Tabs = append(b.Tabs, t)
		}
	default:
		b.path = id
		for _, part := range d.parts[n.Kind] {
			b.parts[part] = id + "-" + part
		}
	}
	return b
}

func asList(x any) []any {
	l, _ := x.([]any)
	return l
}
