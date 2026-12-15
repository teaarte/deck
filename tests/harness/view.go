package harness

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

// View is a resolved screen as the owner sees it, read through deck.screen_get; it names no word of the protocol
// that carries the screen, so a test reads blocks, tabs and dialogs and the protocol stays in screen.go.
type View struct {
	Title string
	Icon  string
	// Topics are the topics after which the client reads the screen again.
	Topics []string
	// Empty is set on a widget none of whose blocks has anything to show.
	Empty bool
	// Whole is set when a read drew the screen, not only the data of some of its blocks (a topic or a block read).
	Whole bool
	// Blocks are the blocks of the screen in their order, its dialogs after them; Side those of its side panel.
	Blocks []*Block
	Side   []*Block
	// Data is what the reads gave, by the path of each block that read it: its id, or its id and a part of it.
	Data map[string]Data
	t    testing.TB
	// reads are the protocol's answers the view was made of, for the catalog check.
	reads [][]map[string]json.RawMessage
}

// Block is one block of a screen: a block of a manifest by its type, or a container (columns, tabs, dialog).
type Block struct {
	ID string
	// Kind is the type of the block in a manifest: stat, table, list, chart, …, columns, tabs or dialog.
	Kind  string
	Title string
	// Fields are what the block says of itself but its id, kind, title, data and the blocks it holds: collapsed,
	// span, a chart's currency and kind, a table's columns, a dialog's name, a tabs block's description, …
	Fields map[string]any
	// Data is the block's data in this read, nil when the read left it unread.
	Data Data
	// Blocks are those inside columns or a dialog; Tabs those of a tabs block.
	Blocks []*Block
	Tabs   []*Tab
	// In are the inputs of deck.screen_get that show the block: the tab, sub tab and dialog it is in.
	In map[string]any
	// path is where its data is; parts the paths of the parts it reads besides, as a chat its messages.
	path  string
	parts map[string]string
	view  *View
}

// Tab is one tab of a tabs block.
type Tab struct {
	ID string
	// Key is the tab's title as the manifest writes it, the tab or sub of deck.screen_get; Title is as shown.
	Key, Title string
	Icon       string
	// Count is the count of deck shown beside the title, such as failures.
	Count  string
	Blocks []*Block
	// In are the inputs of deck.screen_get that show the tab.
	In map[string]any
}

// Data is the data of a block by its fields, such as state, value, rows or items.
type Data map[string]json.RawMessage

// String is the string field key of the data, "" when it is no string.
func (d Data) String(key string) string {
	var s string
	_ = json.Unmarshal(d[key], &s)
	return s
}

// Read reads a screen once, as the client draws it: its collapsed blocks are read open, unless extra says which are
// open or reads one block.
func (e *Env) Read(project, screen string, extra map[string]any) *View {
	e.T.Helper()
	return e.view(e.screenMessages(project, screen, extra))
}

// View reads a screen with every tab read as the client does when the owner shows it, each by its block; a read of a
// topic or a block is read once.
func (e *Env) View(project, screen string, extra map[string]any) *View {
	e.T.Helper()
	v := e.Read(project, screen, extra)
	if extra["topic"] != nil || extra["block"] != nil {
		return v
	}
	for _, tab := range v.Tabs() {
		v.merge(e.Read(project, screen, Merge(extra, map[string]any{"block": tab.ID, "tab": tab.Key})))
	}
	return v
}

// TabViews are the reads of a screen with each of its outermost tabs shown, the first as it is.
func (e *Env) TabViews(project, screen string, extra map[string]any) []*View {
	e.T.Helper()
	first := e.Read(project, screen, extra)
	out := []*View{first}
	for _, tab := range first.Tabs()[min(1, len(first.Tabs())):] {
		out = append(out, e.Read(project, screen, Merge(extra, map[string]any{"tab": tab.Key})))
	}
	return out
}

// merge takes the data of another read of the same screen.
func (v *View) merge(o *View) {
	maps.Copy(v.Data, o.Data)
	v.reads = append(v.reads, o.reads...)
	v.link()
}

// link gives each block its data.
func (v *View) link() {
	for _, b := range v.All() {
		b.Data = v.Data[b.path]
	}
}

// All are every block of the screen, those inside columns, tabs and dialogs and those of the side, in their order.
func (v *View) All() []*Block {
	var out []*Block
	var walk func(bs []*Block)
	walk = func(bs []*Block) {
		for _, b := range bs {
			out = append(out, b)
			walk(b.Blocks)
			for _, t := range b.Tabs {
				walk(t.Blocks)
			}
		}
	}
	walk(v.Blocks)
	walk(v.Side)
	return out
}

// Find is the first block with this title, a block of a manifest before a container; nil when there is none.
func (v *View) Find(title string) *Block {
	all := v.All()
	for _, b := range all {
		if b.Title == title && b.Kind != "columns" && b.Kind != "tabs" && b.Kind != "dialog" {
			return b
		}
	}
	for _, b := range all {
		if b.Title == title {
			return b
		}
	}
	// A block without a title of its own in a tab of this title stands for the tab.
	for _, b := range all {
		for _, t := range b.Tabs {
			if t.Key != title && t.Title != title {
				continue
			}
			for _, in := range (&View{Blocks: t.Blocks}).All() {
				if in.Title == "" && in.Kind != "columns" && in.Kind != "tabs" && in.Kind != "dialog" {
					return in
				}
			}
		}
	}
	return nil
}

// Block is the first block with this title, as Find; the test fails when there is none.
func (v *View) Block(title string) *Block {
	v.t.Helper()
	b := v.Find(title)
	if b == nil {
		v.t.Fatalf("screen %q has no block %q", v.Title, title)
	}
	return b
}

// ByID is the block of this id, nil when there is none.
func (v *View) ByID(id string) *Block {
	for _, b := range v.All() {
		if b.ID == id {
			return b
		}
	}
	return nil
}

// Kind are the blocks of this kind, in their order.
func (v *View) Kind(kind string) []*Block {
	var out []*Block
	for _, b := range v.All() {
		if b.Kind == kind {
			out = append(out, b)
		}
	}
	return out
}

// Tabs are the tabs of the outermost tabs blocks of the screen, outside dialogs.
func (v *View) Tabs() []*Tab {
	var out []*Tab
	var walk func(bs []*Block)
	walk = func(bs []*Block) {
		for _, b := range bs {
			switch b.Kind {
			case "tabs":
				out = append(out, b.Tabs...)
			case "columns":
				walk(b.Blocks)
			}
		}
	}
	walk(v.Blocks)
	return out
}

// everyTab are every tab of the screen, those inside other tabs and dialogs too.
func (v *View) everyTab() []*Tab {
	var out []*Tab
	for _, b := range v.All() {
		out = append(out, b.Tabs...)
	}
	return out
}

// Dialogs are every dialog of the screen, those inside tabs too.
func (v *View) Dialogs() []*Block {
	return v.Kind("dialog")
}

// Paths are the paths the reads gave data at, sorted.
func (v *View) Paths() []string {
	return slices.Sorted(maps.Keys(v.Data))
}

// ReadOf are what this read gave of block b, which may come from another read: "" for its own data, then its parts.
func (v *View) ReadOf(b *Block) []string {
	var out []string
	if _, ok := v.Data[b.path]; ok && b.path != "" {
		out = append(out, "")
	}
	for _, name := range slices.Sorted(maps.Keys(b.parts)) {
		if _, ok := v.Data[b.parts[name]]; ok {
			out = append(out, name)
		}
	}
	return out
}

// Shows says whether some text of the view holds text: its title, a block's title or field, a tab or a datum.
func (v *View) Shows(text string) bool {
	type tab struct{ Key, Title, Icon, Count string }
	type block struct {
		ID, Kind, Title string
		Fields          map[string]any
		Tabs            []tab
	}
	seen := struct {
		Title, Icon string
		Topics      []string
		Blocks      []block
		Data        map[string]Data
	}{Title: v.Title, Icon: v.Icon, Topics: v.Topics, Data: v.Data}
	for _, b := range v.All() {
		x := block{ID: b.ID, Kind: b.Kind, Title: b.Title, Fields: b.Fields}
		for _, t := range b.Tabs {
			x.Tabs = append(x.Tabs, tab{t.Key, t.Title, t.Icon, t.Count})
		}
		seen.Blocks = append(seen.Blocks, x)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(seen); err != nil {
		v.t.Fatalf("the view of %q: %v", v.Title, err)
	}
	return strings.Contains(buf.String(), text)
}

// Part is the data of a part the block reads besides its own, as a chat its messages; nil when unread.
func (b *Block) Part(name string) Data {
	return b.view.Data[b.parts[name]]
}

// State is the state of the block's data: ready, empty, error, …; "" when unread.
func (b *Block) State() string {
	return b.Data.String("state")
}

// Rows are the rows of the block's data, as a table gives them.
func (b *Block) Rows() []ScreenRow {
	b.view.t.Helper()
	return field[[]ScreenRow](b, "rows")
}

// Items are the items of the block's data, as a list gives them.
func (b *Block) Items() []ListItem {
	b.view.t.Helper()
	return field[[]ListItem](b, "items")
}

// field is the field key of a block's data in its Go type, its zero value when the data lacks it.
func field[T any](b *Block, key string) T {
	b.view.t.Helper()
	var out T
	if raw, ok := b.Data[key]; ok {
		if err := json.Unmarshal(raw, &out); err != nil {
			b.view.t.Fatalf("the %s of block %s: %v", key, b.ID, err)
		}
	}
	return out
}

// Actions are the buttons of the block's data, its own and those of its rows, items and value, in their order.
func (b *Block) Actions() []map[string]any {
	var out []map[string]any
	var walk func(x any, under bool)
	walk = func(x any, under bool) {
		switch x := x.(type) {
		case map[string]any:
			if under {
				out = append(out, x)
			}
			for _, k := range slices.Sorted(maps.Keys(x)) {
				walk(x[k], k == "actions")
			}
		case []any:
			for _, y := range x {
				walk(y, under)
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(b.Data)) {
		var x any
		_ = json.Unmarshal(b.Data[k], &x)
		walk(x, k == "actions")
	}
	return out
}
