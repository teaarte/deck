package manifest

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	xcurrency "golang.org/x/text/currency"

	"deck2/internal/registry"
	"deck2/schemas"
)

// RecordUpdate is the command a form on a record page edits its record with.
var RecordUpdate = registry.Deck("record_update")

// RecordDelete is the command a button of the owner deletes the record of its row or page with.
var RecordDelete = registry.Deck("record_delete")

// RecordParts lists what RecordDelete takes, before the owner says yes.
var RecordParts = registry.Deck("record_parts_list")

// SearchKey is the key of the words the owner looks for among the filters a block's search sends.
const SearchKey = "~"

// DeckRecord is the record of a page among the screens deck ships: a process; DocumentRecord is a document
// of the project a screen deck ships for every project shows.
const (
	DeckRecord     = "process"
	DocumentRecord = "document"
)

func (m *Manifest) checkScreens(d *Deck, fail func(string, ...any)) {
	m.checkScreenList(d, false, fail)
	m.checkWidget(d, fail)
	for _, name := range m.Menu {
		switch s := m.Screen(name); {
		case s == nil:
			fail("menu: unknown screen %q", name)
		case s.Record != "":
			fail("menu: screen %q is a record page; open it from a row of %s", name, s.Record)
		}
	}
}

type screenCheck struct {
	m    *Manifest
	deck bool
	// catalog is what deck declares that the screen is checked against; nil leaves its reads and screens to a save.
	catalog *Deck
	screen  *Screen
	fail    func(string, ...any)
	warn    func(string, ...any)
	dialogs map[string]bool
	tabs    map[string]bool
}

func (m *Manifest) checkScreenList(d *Deck, deck bool, fail func(string, ...any)) {
	seen := map[string]bool{}
	for i := range m.Screens {
		s := &m.Screens[i]
		if seen[s.Name] {
			fail("screen %q: duplicate", s.Name)
		}
		seen[s.Name] = true
		switch {
		case s.Record == "":
		case deck && s.Record != DeckRecord && s.Record != DocumentRecord:
			fail("screen %q: a deck screen shows a record of %s or %s", s.Name, DeckRecord, DocumentRecord)
		case !deck && m.collections[s.Record] == nil:
			fail("screen %q record: unknown collection %q", s.Name, s.Record)
		}
		c := &screenCheck{m: m, deck: deck, catalog: d, screen: s, fail: fail, dialogs: map[string]bool{}, tabs: map[string]bool{}}
		c.warn = func(format string, a ...any) { m.warnings = append(m.warnings, fmt.Sprintf(format, a...)) }
		c.params()
		c.blocks(fmt.Sprintf("screen %q /screens/%d/blocks", s.Name, i), s.Blocks, true)
		for j, b := range s.Side {
			c.side(fmt.Sprintf("screen %q /screens/%d/side/%d", s.Name, i, j), b)
		}
	}
}

// blocks checks a list of blocks; a filter stands only in the first ones of a screen or a tab, top.
func (c *screenCheck) blocks(where string, bs []Block, top bool) {
	for j, b := range bs {
		at := fmt.Sprintf("%s/%d", where, j)
		if b.Type != "filter" {
			top = false
			c.block(at, b)
			continue
		}
		if !top {
			c.fail("%s: a filter stands at the top of its screen or tab, before its other blocks", at)
		}
		c.filter(at, b)
	}
}

// side checks a block of the side panel: buttons or a small block; a filter there is read and stands at the top.
func (c *screenCheck) side(where string, b Block) {
	if b.Type != "filter" {
		if !slices.Contains(SideBlocks, b.Type) {
			c.fail("%s: the side panel holds %s blocks, not %s", where, strings.Join(SideBlocks, ", "), b.Type)
			return
		}
		c.block(where, b)
		return
	}
	c.warn("%s: a filter stands at the top of the blocks of its screen, not in side; move it there", where)
	c.filter(where, b)
}

// filter checks a filter: a param of the screen and its options.
func (c *screenCheck) filter(where string, b Block) {
	if b.When != "" {
		c.when(where, b)
	}
	if slices.Contains(ClientParams, b.Param) {
		c.fail("%s: %s is a param only the client reads; name the param of the filter otherwise", where, b.Param)
	}
	if _, ok := c.screen.Params[b.Param]; !ok {
		c.fail("%s: the filter sets param %q; declare it in params of the screen", where, b.Param)
	}
	switch {
	case len(b.Options) > 0 && (b.Source != nil || b.Field != ""):
		c.fail("%s: a filter offers options or the values of field in source, not both", where)
	case len(b.Options) == 0 && (b.Source == nil || b.Field == ""):
		c.fail("%s: a filter needs options, or source and field whose values it offers", where)
	case b.Source != nil:
		fields, ok := c.source(where, b.Type, *b.Source)
		for _, f := range []string{b.Field, b.Label} {
			if ok && fields != nil && f != "" && !slices.Contains(fields, f) {
				c.fail("%s field: %q is no field of its source", where, f)
			}
		}
	}
	if b.Label != "" && b.Source == nil {
		c.fail("%s label: a filter names its options by a field of its source; options are shown as they are", where)
	}
}

var (
	oldParam = regexp.MustCompile(`"\$param\.([A-Za-z_][A-Za-z0-9_]*)"`)
	paramRef = regexp.MustCompile(`(?:^|[^$\w.])param\.([A-Za-z_][A-Za-z0-9_]*)`)
)

// params checks that the expressions of a screen read only the parameters it declares, as param.<name>.
func (c *screenCheck) params() {
	raw, _ := json.Marshal(c.screen.All())
	text := string(raw)
	for _, m := range oldParam.FindAllStringSubmatch(text, -1) {
		c.fail("screen %q: $param.%s is now =param.%s, with %s declared in params of the screen", c.screen.Name, m[1], m[1], m[1])
	}
	for _, m := range paramRef.FindAllStringSubmatch(text, -1) {
		if _, ok := c.screen.Params[m[1]]; !ok {
			c.warn("screen %q: no param %q; declare it in params of the screen", c.screen.Name, m[1])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.screen.Params)) {
		p := c.screen.Params[name]
		if p.Default == nil {
			continue
		}
		switch v := p.Default.(type) {
		case string, json.Number, bool:
			_, text := Typed(fmt.Sprint(v), p.Type).(string)
			if _, isText := v.(string); text != (p.Type == "string") || p.Type == "string" && !isText {
				c.warn("screen %q params.%s: the default %v is no %s", c.screen.Name, name, v, p.Type)
			}
		default:
			c.warn("screen %q params.%s: the default is one value of its type, not %v", c.screen.Name, name, v)
		}
	}
}

// withParam adds param to the names an expression of the screen reads when the screen declares parameters.
func (c *screenCheck) withParam(fields []string) []string {
	if fields == nil || len(c.screen.Params) == 0 {
		return fields
	}
	return append(slices.Clone(fields), "param")
}

// recordFields are the fields of the record of the page; nil when any name is a field.
func (c *screenCheck) recordFields() []string {
	col := c.m.collections[c.screen.Record]
	if col == nil || col.fields == nil {
		return nil
	}
	return c.withParam(append(slices.Clone(col.fields), "_id", "_updated"))
}

// pageFields are the names an expression over the page reads: the fields of its record and param, nil when any.
func (c *screenCheck) pageFields() []string {
	if c.screen.Record == "" {
		return c.withParam([]string{})
	}
	return c.recordFields()
}

func (c *screenCheck) block(where string, b Block) {
	if b.When != "" {
		c.when(where, b)
	}
	if b.Type == "dialog" && b.Name != "" {
		if c.dialogs[b.Name] {
			c.fail("%s dialog %q: duplicate", where, b.Name)
		}
		c.dialogs[b.Name] = true
	}
	for _, t := range b.Tabs {
		if c.tabs[t.Title] {
			c.fail("%s tab %q: duplicate; the tabs of a screen have their own titles, the names of the address", where, t.Title)
		}
		c.tabs[t.Title] = true
		if _, err := compileField(t.When, c.withParam([]string{"project"})); t.When != "" && err != nil {
			c.fail("%s tab %q when: %v", where, t.Title, err)
		}
	}
	var fields []string
	switch b.Type {
	case "filter":
		c.fail("%s: a filter stands at the top of its screen or tab, before its other blocks", where)
		return
	case "columns", "tabs", "dialog":
		c.blocks(where+"/blocks", b.Blocks, false)
		for j, t := range b.Tabs {
			c.blocks(fmt.Sprintf("%s/tabs/%d/blocks", where, j), t.Blocks, true)
		}
	case "actions":
		fields = c.recordFields()
	case "card":
		// A card of deck may read its own source instead of the record of its page; a module's card shows its record.
		if b.Source != nil {
			if !c.deck {
				c.fail("%s: a card of a module shows the record of its page and takes no source", where)
			}
			return
		}
		if c.screen.Record == "" {
			c.fail("%s: a card shows the record of its page; the screen needs record", where)
			return
		}
		fields = c.recordFields()
		for _, f := range b.Fields {
			if _, err := compileField(f.Bind, fields); err != nil {
				c.fail("%s field %q: %v", where, f.Label, err)
			}
			if f.Markdown && (f.Format != "" || f.Tone != "") {
				c.fail("%s field %q: a markdown field shows its text as markdown and takes no format or tone", where, f.Label)
			}
			c.format(fmt.Sprintf("%s field %q", where, f.Label), f.Format, f.Currency)
			c.tone(fmt.Sprintf("%s field %q", where, f.Label), f.Tone, fields)
		}
	case "form":
		c.form(where, b)
		return
	case "document":
		switch {
		case c.screen.Record == DocumentRecord && b.Document != "":
			c.fail("%s: a document page shows its own document; take out document", where)
		case c.screen.Record != DocumentRecord && b.Document == "":
			c.fail("%s: a document block names the document it shows", where)
		}
		return
	case "custom":
		if b.Source != nil {
			if _, ok := c.source(where, b.Type, *b.Source); !ok {
				return
			}
		}
		fields = c.recordFields()
		for _, name := range slices.Sorted(maps.Keys(b.Params)) {
			if e, ok := strings.CutPrefix(b.Params[name], "="); ok {
				if _, err := compileField(e, c.pageFields()); err != nil {
					c.fail("%s params %q: %v", where, name, err)
				}
			}
		}
	case "table", "list", "diagram", "stat", "log", "chart", "media":
		var ok bool
		switch {
		case b.Type == "media" && b.Source == nil && c.screen.Record != "":
			fields = c.recordFields()
		case b.Source == nil:
			c.fail("%s: needs a source", where)
			return
		default:
			if fields, ok = c.source(where, b.Type, *b.Source); !ok {
				return
			}
		}
		for _, col := range b.Columns {
			if _, err := compileField(col.Bind, fields); err != nil {
				c.fail("%s column %q: %v", where, col.Label, err)
			}
			c.format(fmt.Sprintf("%s column %q", where, col.Label), col.Format, col.Currency)
			c.tone(fmt.Sprintf("%s column %q", where, col.Label), col.Tone, fields)
			for k, e := range map[string]string{"details": col.Details, "logo": col.Logo} {
				if _, err := compileField(e, fields); e != "" && err != nil {
					c.fail("%s column %q %s: %v", where, col.Label, k, err)
				}
			}
			if col.Pick != "" {
				i := slices.IndexFunc(b.Actions, func(a Action) bool { return a.Verb == col.Pick || a.Label == col.Pick })
				if i < 0 || b.Actions[i].Input == "" || b.Actions[i].Options == "" {
					c.fail("%s column %q: pick %q needs a button of the row with that verb or label, an input and options", where, col.Label, col.Pick)
				}
			}
		}
		c.format(where, b.Format, b.Currency)
		if b.X != "" {
			if _, err := compileField(b.X, fields); err != nil {
				c.fail("%s x: %v", where, err)
			}
		}
		for _, s := range b.Series {
			if _, err := compileField(s.Y, fields); err != nil {
				c.fail("%s series %q: %v", where, s.Label, err)
			}
		}
		if b.Item != nil {
			for _, p := range []struct{ name, e string }{{"title", b.Item.Title}, {"text", b.Item.Text}, {"meta", b.Item.Meta},
				{"since", b.Item.Since}, {"icon", b.Item.Icon}, {"details", b.Item.Details}, {"questions", b.Item.Questions},
				{"tone", b.Item.Tone}, {"file", b.Item.File}, {"kind", b.Item.Kind}, {"group", b.Item.Group}, {"cover", b.Item.Cover}, {"actions", b.Item.Actions}, {"marks", b.Item.Marks}, {"links", b.Item.Links}, {"cron", b.Item.Cron}, {"logos", b.Item.Logos}} {
				if _, err := compileField(p.e, fields); p.e != "" && err != nil {
					c.fail("%s item %s: %v", where, p.name, err)
				}
			}
			if b.Item.Parts != "" {
				c.warn("%s item parts: gone, deck draws no parts of an item; save the manifest without it", where)
			}
			if b.Item.Group != "" && (b.Type != "list" || b.Focus || b.Board != "") {
				c.warn("%s item group: groups stand in a list of lines or cards, not in a board, a focus list or a %s", where, b.Type)
			}
			if b.Type == "media" && b.Item.File == "" && b.Item.Icon == "" {
				c.fail("%s item: a media line needs file, or icon for a line that is no file", where)
			}
		}
		if b.Value != "" {
			if _, err := compileExpr(b.Value, c.withParam([]string{"rows"})); err != nil {
				c.fail("%s value: %v", where, err)
			}
		}
		if b.Tone != "" {
			if _, err := compileExpr(b.Tone, c.withParam([]string{"rows"})); err != nil {
				c.fail("%s tone: %v", where, err)
			}
		}
		if b.Compare != nil {
			if _, err := compileExpr(b.Compare.Previous, c.withParam([]string{"rows"})); err != nil {
				c.fail("%s compare previous: %v", where, err)
			}
		}
	}
	if b.Cards && b.Board != "" {
		c.fail("%s cards: lays out the items of a list that is no board", where)
	}
	if b.Focus && (b.Cards || b.Board != "") {
		c.fail("%s focus: shows the items one at a time, not as cards or a board", where)
	}
	if b.Entity && (b.Cards || b.Board != "" || b.Focus) {
		// deck's own screens hold to it; a module's entity is deck_only and warned already.
		say := c.warn
		if c.deck {
			say = c.fail
		}
		say("%s entity: draws each item as the card of an entity, not with cards, a board or focus; drop those", where)
	}
	if b.Board != "" {
		var col *Collection
		if b.Source != nil && b.Source.From == "" {
			col = c.m.Collection(b.Source.Collection)
		}
		switch {
		case col == nil:
			c.fail("%s board: lays out a collection of the module", where)
		case len(ObjectOf(col.Schema).Properties[b.Board].Values()) == 0:
			c.fail("%s board: %s is not an enum field of %s", where, b.Board, col.Name)
		case !slices.ContainsFunc(b.Actions, func(a Action) bool { return a.Command != "" && a.Input == b.Board }):
			c.fail(`%s board: a board moves an item by its button with input %q; add {"label": "Move", "command": "<command>", "params": {"id": "=_id"}, "input": %q}`, where, b.Board, b.Board)
		}
	}
	for _, f := range append(slices.Clone(b.Filter), b.Search...) {
		if fields != nil && !slices.Contains(fields, f) {
			c.fail("%s filter: unknown field %q; the fields are %s", where, f, strings.Join(slices.Sorted(slices.Values(fields)), ", "))
		}
	}
	if b.Type == "stat" && slices.ContainsFunc(b.Actions, func(a Action) bool { return a.Screen == "" }) {
		c.warn("%s: a stat opens a screen when pressed; a button that calls a command goes on an actions block", where)
	}
	for i, a := range b.Actions {
		if err := c.action(b, a, fields); err != nil {
			c.fail("%s/actions/%d %q: %v", where, i, cmp.Or(a.Label, a.Verb), err)
		}
		c.chatOnly(fmt.Sprintf("%s/actions/%d", where, i), a)
	}
	for i, a := range b.Head {
		if err := c.action(b, a, []string{"rows"}); err != nil {
			c.fail("%s/head/%d %q: %v", where, i, cmp.Or(a.Label, a.Verb), err)
		}
		c.chatOnly(fmt.Sprintf("%s/head/%d", where, i), a)
	}
}

// format checks that money names its currency and only money does.
func (c *screenCheck) format(where, format, currency string) {
	switch {
	case format == "money" && currency == "":
		c.fail("%s: format money needs currency, an ISO 4217 code such as USD", where)
	case format != "money" && currency != "":
		c.fail("%s: currency goes with format money", where)
	case currency != "":
		if _, err := xcurrency.ParseISO(currency); err != nil {
			c.fail("%s: currency %q is not an ISO 4217 code", where, currency)
		}
	}
}

// when checks the condition of a block: it reads the fields of the record of the page and rows of its source.
func (c *screenCheck) when(where string, b Block) {
	env := []string{"project"}
	if c.screen.Record != "" {
		env = c.recordFields()
	}
	if env != nil && b.Source != nil && b.Source.From != LogSource {
		env = append(env, "rows")
	}
	env = c.withParam(env)
	if _, err := compileField(b.When, env); err != nil {
		c.fail("%s when: %v", where, err)
	}
}

func (c *screenCheck) tone(where, tone string, fields []string) {
	if _, err := compileField(tone, fields); tone != "" && err != nil {
		c.fail("%s tone: %v", where, err)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// chatOnly warns of a button that only opens the chat with nothing in its input, as the button of Deki does.
func (c *screenCheck) chatOnly(where string, a Action) {
	if a.Chat && a.Command == "" && a.Screen == "" && a.Draft == "" {
		c.warn("%s %q: a button that only opens the chat repeats the button of Deki, which opens it with this screen in its context; remove it", where, cmp.Or(a.Label, a.Verb))
	}
}

// checkWidget checks the card of a project as a screen of its blocks; a block that shows values without a title warns.
func (m *Manifest) checkWidget(d *Deck, fail func(string, ...any)) {
	w := m.Widget
	if w == nil {
		return
	}
	c := &screenCheck{m: m, catalog: d, screen: &Screen{Name: "widget", Blocks: w.Blocks}, fail: fail, dialogs: map[string]bool{}, tabs: map[string]bool{}}
	c.warn = func(format string, a ...any) { m.warnings = append(m.warnings, fmt.Sprintf(format, a...)) }
	c.params()
	for i, b := range w.Blocks {
		where := fmt.Sprintf("widget /blocks/%d", i)
		// spec: SCR-026
		if b.Title == "" && slices.Contains([]string{"stat", "list", "chart"}, b.Type) {
			c.warn("%s %s: needs a title, the words the card shows beside it in the owner's language", where, b.Type)
		}
		c.block(where, b)
	}
}

// checkOwnWidget checks a widget of deck: each out typed and read by its source as a block reads one, an object the
// answer of a read of deck whole, its in of App Intents types, its buttons as a screen's with no item.
func checkOwnWidget(d *Deck, w OwnWidget, fail func(string, ...any)) {
	m := &Manifest{collections: map[string]*Collection{}, commands: map[string]*Command{}}
	c := &screenCheck{m: m, catalog: d, screen: &Screen{Name: "widget"}, fail: fail, dialogs: map[string]bool{}, tabs: map[string]bool{}, deck: true}
	c.warn = fail
	seen := map[string]bool{}
	for i, o := range w.Out {
		where := fmt.Sprintf("widget out %q", o.Name)
		if seen[o.Name] {
			fail("%s: duplicate", where)
		}
		seen[o.Name] = true
		if o.Type == "object" {
			objectOut(d, where, o, fail)
			continue
		}
		if err := o.OutType.check(); err != nil {
			fail("%s: %v", where, err)
		}
		fields, ok := c.source(fmt.Sprintf("widget /out/%d", i), "stat", o.Source)
		switch {
		case !ok:
		case o.Type == "array":
			if o.Value == "" {
				fail("%s: an array needs value, an expression over each item", where)
			} else if _, err := compileField(o.Value, fields); err != nil {
				fail("%s value: %v", where, err)
			}
		case o.Value != "":
			if _, err := compileExpr(o.Value, []string{"rows"}); err != nil {
				fail("%s value: %v", where, err)
			}
		}
	}
	if len(w.In) > 0 {
		if err := schemas.CheckInput(w.In); err != nil {
			fail("widget in: fields must use App Intents types: %v", err)
		} else if _, err := compileSchema("widget-in", w.In); err != nil {
			fail("widget in: %v", err)
		}
	}
	for i, a := range w.Actions {
		if err := c.action(Block{Type: "actions"}, a, []string{}); err != nil {
			fail("widget /actions/%d %q: %v", i, cmp.Or(a.Label, a.Verb), err)
		}
	}
}

// objectOut checks an out of deck's own widget that is the answer of a read of deck whole, such as the chat.
func objectOut(d *Deck, where string, o Out, fail func(string, ...any)) {
	src := o.Source
	_, read := d.Read(src.From)
	switch {
	case !read:
		fail("%s source: %s is not a deck command that only reads", where, src.From)
	case o.Value != "" || o.Items != nil || o.Format != "" || o.Enum != nil || o.ContentMediaType != "":
		fail("%s: an object is the answer of its read whole and takes nothing but its source", where)
	case src.Rows != "" || src.Where != "" || src.Sort != "" || src.Limit < 0 || len(src.Fields) > 0:
		fail("%s source: an object reads the answer whole, with no rows, where, sort or fields; a limit cuts a list", where)
	}
}

// check refuses a type outside deck's subset: a series alone, an array of one plain type, a format or an image only
// of a string, an enum of its type.
func (t OutType) check() error {
	switch {
	case t.Type == "":
		return errors.New("needs a type: number, string, boolean or array")
	case (t.Type == "array") != (t.Items != nil):
		return errors.New("items type an array, and only an array")
	case (t.Format != "" || t.ContentMediaType != "") && t.Type != "string":
		return fmt.Errorf("format and contentMediaType are of a string, not of a %s", t.Type)
	case t.Format != "" && t.ContentMediaType != "":
		return errors.New("a string is a time or an image, not both")
	}
	for _, v := range t.Enum {
		_, num := v.(json.Number)
		_, str := v.(string)
		if t.Type == "number" && !num || t.Type == "string" && !str || t.Type != "number" && t.Type != "string" {
			return fmt.Errorf("enum value %v is no %s", v, t.Type)
		}
	}
	if t.Items != nil {
		if t.Items.Type == "array" {
			return errors.New("an array holds numbers, strings or booleans, not arrays")
		}
		if err := t.Items.check(); err != nil {
			return fmt.Errorf("items: %w", err)
		}
	}
	return nil
}
