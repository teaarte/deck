package screen

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
	"deck2/master"
)

// kind is what the server knows of a type of block: its data without a source to read (own, handled false to read
// the rows of its source), what it makes of those rows (shape), the field its items go in, and more.
type kind struct {
	own   func(r *renderer, id string, b manifest.Block) (protocol.Data, bool, error)
	shape func(r *renderer, b manifest.Block, items []map[string]any, out protocol.Data) (protocol.Data, error)
	items protocol.List
	// paged counts the items its limit left out; counts shows a value of no rows too; lined takes a line of a widget
	// an item; parted reads the parts of a chat each by its topics; inside holds its title in what it takes.
	paged, counts, lined, parted, inside bool
	// topics are those of the reads it makes, nil for those of its source or of the record of the page.
	topics func(d *manifest.Deck, b manifest.Block, deck bool) []string
	// least is what it takes of a widget at the fewest under its title; props adds what its component says.
	least int
	props func(b manifest.Block, comp map[string]any)
}

// kindOf is the one place a type of block is told apart from another.
func kindOf(t string) kind {
	switch t {
	case "form":
		return kind{own: ownOf((*renderer).form), least: widget.Line,
			topics: func(d *manifest.Deck, b manifest.Block, _ bool) []string { return pageOrSource(d, b, false) }}
	case "custom":
		return kind{own: func(r *renderer, id string, b manifest.Block) (protocol.Data, bool, error) {
			out, err := r.custom(id, b)
			return r.briefed(id, out), true, err
		}, least: widget.Line, topics: func(d *manifest.Deck, b manifest.Block, _ bool) []string {
			if b.Source != nil {
				return union(readTopics(d, documentRead), sourceTopics(d, *b.Source))
			}
			return readTopics(d, documentRead)
		}}
	case "actions":
		return kind{own: func(r *renderer, _ string, b manifest.Block) (protocol.Data, bool, error) {
			acts, err := r.actions(b.Actions, r.req.Record, r.record)
			if err != nil {
				return nil, true, err
			}
			return protocol.Value(acts), true, nil
		}, least: widget.Line, topics: func(d *manifest.Deck, b manifest.Block, deck bool) []string {
			if deck {
				return nil
			}
			return pageOrSource(d, b, deck)
		}}
	case "appearance":
		return kind{own: func(r *renderer, _ string, b manifest.Block) (protocol.Data, bool, error) {
			acts, err := r.actions(b.Actions, r.req.Record, r.record)
			if err != nil {
				return nil, true, err
			}
			return protocol.Ready().Actions(acts), true, nil
		}, least: widget.Line, topics: func(*manifest.Deck, manifest.Block, bool) []string { return nil }}
	case "filter":
		return kind{own: ownOf((*renderer).filter), least: widget.Line}
	case "log":
		return kind{own: (*renderer).log, items: protocol.ListLines, least: widget.Line}
	case "document":
		return kind{own: (*renderer).documentData, least: widget.Line,
			topics: func(d *manifest.Deck, _ manifest.Block, _ bool) []string { return readTopics(d, documentRead) }}
	case "card":
		return kind{own: (*renderer).card, least: widget.Line}
	case "media":
		return kind{own: func(r *renderer, _ string, b manifest.Block) (protocol.Data, bool, error) {
			if b.Source != nil {
				return nil, false, nil
			}
			return protocol.Ready().Files([]protocol.File{r.file(b, r.record)}), true, nil
		}, shape: (*renderer).media, items: protocol.ListFiles, least: widget.Line}
	case "stat":
		return kind{shape: (*renderer).stat, counts: true, inside: true, least: widget.Stat,
			props: func(b manifest.Block, comp map[string]any) { shown(comp, b.Format, b.Currency) }}
	case "chart":
		return kind{shape: func(r *renderer, b manifest.Block, items []map[string]any, out protocol.Data) (protocol.Data, error) {
			v, err := r.chart(b, items)
			if err != nil {
				return nil, err
			}
			return out.Value(v), nil
		}, least: widget.Chart, props: func(b manifest.Block, comp map[string]any) {
			shown(comp, b.Format, b.Currency)
			comp["kind"] = cmp.Or(b.Kind, "line")
		}}
	case "table":
		return kind{shape: (*renderer).table, items: protocol.ListRows, paged: true, least: widget.Line, props: func(b manifest.Block, comp map[string]any) {
			cols := make([]protocol.Column, 0, len(b.Columns))
			for _, c := range b.Columns {
				cols = append(cols, protocol.Column{Label: c.Label, Format: c.Format, Currency: c.Currency, Pick: c.Pick})
			}
			comp["columns"] = cols
		}}
	case "list":
		return kind{shape: (*renderer).list, items: protocol.ListItems, paged: true, lined: true, least: widget.Line}
	case "chat":
		return kind{parted: true, least: widget.Line, topics: func(d *manifest.Deck, b manifest.Block, deck bool) []string {
			if b.Source == nil {
				return pageOrSource(d, b, deck)
			}
			out := sourceTopics(d, *b.Source)
			for _, part := range slices.Sorted(maps.Values(manifest.ChatParts)) {
				out = union(out, readTopics(d, part))
			}
			return out
		}}
	}
	return kind{least: widget.Line}
}

// ownOf is the data of a block made by one function of it alone.
func ownOf(f func(*renderer, manifest.Block) (protocol.Data, error)) func(*renderer, string, manifest.Block) (protocol.Data, bool, error) {
	return func(r *renderer, _ string, b manifest.Block) (protocol.Data, bool, error) {
		out, err := f(r, b)
		return out, true, err
	}
}

// pageOrSource are the topics of the record of the page of a block without a source, else of its source.
func pageOrSource(d *manifest.Deck, b manifest.Block, deck bool) []string {
	if b.Source == nil {
		return readTopics(d, pageRead(deck, ""))
	}
	return sourceTopics(d, *b.Source)
}

// empty is the data of a block without items, with the text it shows then.
func empty(out protocol.Data, b manifest.Block) protocol.Data {
	return out.Empty(b.Empty, kindOf(b.Type).items)
}

// shown adds to the properties of a value how the client shows it.
func shown(props map[string]any, format, currency string) map[string]any {
	if format != "" {
		props["format"] = format
	}
	if currency != "" {
		props["currency"] = currency
	}
	return props
}

// tone is the tone of a value by its expression; a value that is not a tone, or an expression that fails over this
// item, is none.
func (r *renderer) tone(expr string, env map[string]any) string {
	if expr == "" {
		return ""
	}
	v, _ := r.eval(expr, env)
	if t, ok := v.(string); ok && slices.Contains([]string{"ok", "warn", "error", "muted"}, t) {
		return t
	}
	return ""
}

func (r *renderer) resolve(id string, b manifest.Block) (protocol.Data, error) {
	k := kindOf(b.Type)
	if k.own != nil {
		if out, handled, err := k.own(r, id, b); handled || err != nil {
			return out, err
		}
	}
	items, filters, more, err := r.rows(id, b, r.req.Filter[id])
	if err != nil {
		return nil, err
	}
	out := protocol.Ready()
	if len(filters) > 0 {
		out.Filters(filters)
	}
	if more > 0 && k.paged {
		out.More(more)
	}
	if len(b.Head) > 0 {
		head, err := r.actions(b.Head, 0, map[string]any{"rows": items})
		if err != nil {
			return nil, fmt.Errorf("head: %w", err)
		}
		if len(head) > 0 {
			out.Head(head)
		}
	}
	if len(items) == 0 && (!k.counts || b.Empty != "") && b.Board == "" {
		// An empty folder of a file manager keeps its steps back.
		if c := r.crumbs(b); k.items == protocol.ListFiles && len(c) > 1 {
			out.Crumbs(c)
		}
		return empty(out, b), nil
	}
	if k.shape == nil {
		return out, nil
	}
	return k.shape(r, b, items, out)
}

func (r *renderer) log(id string, b manifest.Block) (protocol.Data, bool, error) {
	scope := r.scope
	scope.Filter = r.req.Filter[id]
	input, err := r.input(b.Source.Input)
	if err != nil {
		return nil, true, err
	}
	v, err := r.src.Read(r.ctx, b.Source.From, input, scope)
	if err != nil {
		return nil, true, err
	}
	var page map[string]any
	raw, _ := json.Marshal(v)
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, true, err
	}
	out := protocol.Log(page["lines"], page["since"], page["say"], page["attach"])
	if lines, _ := page["lines"].([]any); len(lines) == 0 && page["since"] == nil && page["say"] == nil {
		return empty(out, b), true, nil
	}
	return out, true, nil
}

func (r *renderer) documentData(id string, b manifest.Block) (protocol.Data, bool, error) {
	var record, doc int64
	switch r.req.Screen.Record {
	case manifest.DocumentRecord:
		doc = r.req.Record
	case "":
	default:
		record = r.req.Record
	}
	v, err := r.document(record, doc, b.Document)
	if err != nil {
		return nil, true, err
	}
	return r.briefed(id, protocol.Value(v)), true, nil
}

func (r *renderer) card(id string, b manifest.Block) (protocol.Data, bool, error) {
	rec, recID := r.record, r.req.Record
	// A card of deck may show a read of deck instead of the record of its page.
	if b.Source != nil {
		items, _, _, err := r.rows(id, b, nil)
		if err != nil {
			return nil, true, err
		}
		if len(items) == 0 {
			return empty(protocol.Ready(), b), true, nil
		}
		rec = items[0]
		switch n := items[0]["id"].(type) {
		case float64:
			recID = int64(n)
		case int64:
			recID = n
		case json.Number:
			recID, _ = n.Int64()
		}
	}
	fields := make([]protocol.Field, 0, len(b.Fields))
	for _, f := range b.Fields {
		v, err := r.eval(f.Bind, rec)
		if err != nil {
			return nil, true, fmt.Errorf("field %q: %w", f.Label, err)
		}
		v = r.phrased(f.Bind, r.word(among(r.fieldEnum(r.req.Screen.Record, f.Bind)), v))
		if v == nil || v == "" {
			continue
		}
		fields = append(fields, protocol.Field{Label: f.Label, Value: v, Format: f.Format, Currency: f.Currency, Markdown: f.Markdown, Tone: r.tone(f.Tone, rec)})
	}
	acts, err := r.actions(b.Actions, recID, rec)
	if err != nil {
		return nil, true, err
	}
	return protocol.Value(&protocol.Card{Fields: fields, Actions: acts}), true, nil
}

func (r *renderer) stat(b manifest.Block, items []map[string]any, out protocol.Data) (protocol.Data, error) {
	expr := b.Value
	if expr == "" {
		expr = "len(rows)"
	}
	v, err := r.eval(expr, map[string]any{"rows": items})
	if err != nil {
		return nil, fmt.Errorf("value: %w", err)
	}
	if v == nil {
		return empty(out, b), nil
	}
	out.Value(v).Tone(r.tone(b.Tone, map[string]any{"rows": items}))
	acts, err := r.actions(b.Actions, r.req.Record, r.record)
	if err != nil {
		return nil, err
	}
	if len(acts) > 0 {
		out.Actions(acts)
	}
	return out, nil
}

func (r *renderer) media(b manifest.Block, items []map[string]any, out protocol.Data) (protocol.Data, error) {
	files := make([]protocol.File, 0, len(items))
	for _, it := range items {
		files = append(files, r.file(b, it))
	}
	out.Files(files)
	if c := r.crumbs(b); len(c) > 1 {
		out.Crumbs(c)
	}
	return out, nil
}

func (r *renderer) table(b manifest.Block, items []map[string]any, out protocol.Data) (protocol.Data, error) {
	rows := make([]protocol.Row, 0, len(items))
	for _, it := range items {
		cells, tones, toned := make([]any, 0, len(b.Columns)), make([]any, len(b.Columns)), false
		details, detailed := make([]any, len(b.Columns)), false
		icons, iconed := make([]any, len(b.Columns)), false
		logos, logoed := make([]any, len(b.Columns)), false
		for j, c := range b.Columns {
			if c.Icon != "" {
				if ic, err := r.eval(c.Icon, it); err == nil && ic != nil && ic != "" {
					icons[j], iconed = fmt.Sprint(ic), true
				}
			}
			if c.Logo != "" {
				if l, err := r.eval(c.Logo, it); err == nil && l != nil && strings.TrimSpace(fmt.Sprint(l)) != "" {
					logos[j], logoed = strings.TrimSpace(fmt.Sprint(l)), true
				}
			}
			v, err := r.eval(c.Bind, it)
			if err != nil {
				return nil, fmt.Errorf("column %q: %w", c.Label, err)
			}
			if c.Pick == "" {
				v = r.phrased(c.Bind, r.word(r.worded(b.Source, c.Bind, b.Filter), v))
			}
			cells = append(cells, v)
			if t := r.tone(c.Tone, it); t != "" {
				tones[j], toned = t, true
			}
			if c.Details == "" {
				continue
			}
			d, err := r.eval(c.Details, it)
			if err != nil {
				return nil, fmt.Errorf("column %q details: %w", c.Label, err)
			}
			d = r.phrased(c.Details, r.word(r.worded(b.Source, c.Details, b.Filter), d))
			// Details that say what the cell says are left out.
			if d != nil && d != "" && fmt.Sprint(d) != fmt.Sprint(v) {
				details[j], detailed = fmt.Sprint(d), true
			}
		}
		row := protocol.Row{ID: it["_id"], Cells: cells, Actions: r.rowActions(b, it)}
		if toned {
			row.Tones = tones
		}
		if detailed {
			row.Details = details
		}
		if iconed {
			row.Icons = icons
		}
		if logoed {
			row.Logos = logos
		}
		rows = append(rows, row)
	}
	return out.Rows(rows), nil
}

func (r *renderer) list(b manifest.Block, items []map[string]any, out protocol.Data) (protocol.Data, error) {
	lines := make([]protocol.Item, 0, len(items))
	var values, labels []string
	if b.Board != "" {
		lanes := []protocol.Lane{}
		for _, v := range r.lanes(b) {
			lanes = append(lanes, protocol.Lane{Value: v, Label: r.tr(v)})
			values, labels = append(values, v), append(labels, r.tr(v))
		}
		out.Board(protocol.Board{Field: b.Board, Lanes: lanes})
	}
	for _, it := range items {
		acts := []any{}
		// The button that moves a card picks its lane among those of the board.
		for _, a := range r.rowActions(b, it) {
			if b.Board != "" && a.Input == b.Board && a.Options == nil {
				a.Options, a.Labels = values, labels
			}
			acts = append(acts, a)
		}
		if b.Item.Actions != "" && r.deck() {
			if v, err := r.eval(b.Item.Actions, it); err == nil {
				acts = append(acts, given(v)...)
			}
		}
		line := protocol.Item{ID: it["_id"], Actions: acts}
		for _, m := range []struct {
			key, e string
			at     *any
		}{{"marks", b.Item.Marks, &line.Marks}, {"parts", b.Item.Parts, &line.Parts}} {
			if m.e == "" || !r.deck() {
				continue
			}
			if v, err := r.eval(m.e, it); err == nil && v != nil {
				*m.at = r.markWords(m.key, m.e, v)
			}
		}
		line.Cover = r.cover(b, it)
		if v, ok := it[b.Board]; b.Board != "" && ok && v != nil {
			line.Lane = fmt.Sprint(v)
		}
		line.Tone = r.tone(b.Item.Tone, it)
		said := map[string]*string{"title": &line.Title, "text": &line.Text, "meta": &line.Meta, "since": &line.Since, "icon": &line.Icon,
			"kind": &line.Kind, "group": &line.Group, "logo": &line.Logo}
		for key, e := range map[string]string{"title": b.Item.Title, "text": b.Item.Text, "meta": b.Item.Meta, "since": b.Item.Since,
			"icon": b.Item.Icon, "details": b.Item.Details, "questions": b.Item.Questions, "kind": b.Item.Kind, "group": b.Item.Group, "logo": b.Item.Logo} {
			if e == "" {
				continue
			}
			v, err := r.eval(e, it)
			if err != nil {
				return nil, fmt.Errorf("item %s: %w", key, err)
			}
			_, isText := v.(string)
			switch {
			case v == nil || v == "":
			case key == "questions":
				line.Questions = v
			case key == "details" && !isText:
				b, _ := json.MarshalIndent(v, "", "  ")
				line.Details = string(b)
			default:
				t := fmt.Sprint(r.phrased(e, r.word(r.worded(b.Source, e, b.Filter), v)))
				if key == "details" {
					line.Details = t
				} else {
					*said[key] = t
				}
			}
		}
		lines = append(lines, line)
	}
	if b.Item.Group != "" && !b.Focus && b.Board == "" {
		first := map[string]int{}
		for i, l := range lines {
			if _, ok := first[l.Group]; !ok {
				first[l.Group] = i
			}
		}
		slices.SortStableFunc(lines, func(x, y protocol.Item) int { return first[x.Group] - first[y.Group] })
	}
	return out.Items(lines), nil
}

// markWords says the texts of the marks an item's expression writes in the owner's language.
func (r *renderer) markWords(key, expr string, v any) any {
	list, ok := v.([]any)
	if key != "marks" || !ok {
		return v
	}
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			if t, ok := m["text"].(string); ok {
				m["text"] = r.phrased(expr, t)
			}
		}
	}
	return v
}

// given are the buttons a read of deck wrote for an item, as they go to the client.
func given(v any) []any {
	list, _ := v.([]any)
	out := make([]any, 0, len(list))
	for _, x := range list {
		if a, ok := x.(map[string]any); ok && (a["command"] != nil || a["screen"] != nil) {
			out = append(out, a)
		}
	}
	return out
}

// lanes are the values a board offers: the options of its move button when it names them, else the enum of its field.
func (r *renderer) lanes(b manifest.Block) []string {
	for _, a := range b.Actions {
		if a.Input != b.Board || a.Options == "" {
			continue
		}
		if v, err := manifest.Resolve(a.Options, "", r.withParam(nil)); err == nil {
			if list, ok := v.([]any); ok {
				out := make([]string, 0, len(list))
				for _, x := range list {
					out = append(out, fmt.Sprint(x))
				}
				return out
			}
		}
	}
	if col := r.req.Manifest.Collection(b.Source.Collection); col != nil {
		return manifest.ObjectOf(col.Schema).Properties[b.Board].Values()
	}
	return nil
}

// bare is an expression that is a field alone.
var bare = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// fieldEnum are the values of the enum field an expression of the module's collection reads; none for another.
func (r *renderer) fieldEnum(collection, expr string) []string {
	field := expr
	if !bare.MatchString(expr) {
		field = manifest.OneField(expr)
	}
	if r.req.Manifest == nil || field == "" {
		return nil
	}
	if col := r.req.Manifest.Collection(collection); col != nil {
		return manifest.ObjectOf(col.Schema).Enum(field)
	}
	return nil
}

// worded says which values of an expression are words of the owner's language: of the enums of the fields it reads,
// the texts it writes, and the module's words for a field of a collection its block filters by.
func (r *renderer) worded(src *manifest.Source, expr string, filters []string) func(string) bool {
	values := manifest.Literals(expr)
	var own map[string]string
	if src != nil {
		fields := []string{expr}
		if !bare.MatchString(expr) {
			fields = manifest.Fields(expr)
		}
		for _, f := range fields {
			values = slices.Concat(values, r.fieldEnum(src.Collection, f), r.resultEnum(*src, f))
			if src.Collection != "" && r.req.Manifest != nil && slices.Contains(filters, f) {
				own = r.req.Manifest.I18n[r.req.Lang]
			}
		}
	}
	return func(s string) bool { return slices.Contains(values, s) || own[s] != "" }
}

// phrased is v with each phrase the expression writes itself, a text of more than one word, in the owner's language
// where it stands between the separators the expression writes, or at an end.
func (r *renderer) phrased(expr string, v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	lits := manifest.Literals(expr)
	bound := func(rest string, at func(string, string) bool) bool {
		return rest == "" || slices.ContainsFunc(lits, func(l string) bool { return l != "" && !letter.MatchString(l) && at(rest, l) })
	}
	for _, l := range lits {
		t := r.tr(l)
		if !strings.Contains(l, " ") || t == l {
			continue
		}
		var b strings.Builder
		for rest := s; ; {
			i := strings.Index(rest, l)
			if i < 0 {
				b.WriteString(rest)
				break
			}
			before, after := s[:len(s)-len(rest)+i], rest[i+len(l):]
			b.WriteString(rest[:i])
			if bound(before, strings.HasSuffix) && bound(after, strings.HasPrefix) {
				b.WriteString(t)
			} else {
				b.WriteString(l)
			}
			rest = after
		}
		s = b.String()
	}
	return s
}

// letter is a letter of any language.
var letter = regexp.MustCompile(`\pL`)

// resultEnum are the values of the enum of the field an expression reads in the rows of a command of deck.
func (r *renderer) resultEnum(src manifest.Source, expr string) []string {
	field := expr
	if !bare.MatchString(expr) {
		field = manifest.OneField(expr)
	}
	if field == "" || !registry.IsBuiltin(src.From) {
		return nil
	}
	raw, ok := r.results[src.From]
	if !ok {
		c, _ := r.src.Command(r.ctx, r.scope.Workspace, src.From)
		raw, _ = c["result"].(json.RawMessage)
		if r.results == nil {
			r.results = map[string]json.RawMessage{}
		}
		r.results[src.From] = raw
	}
	var schema struct {
		Type       string
		Items      json.RawMessage
		Properties map[string]struct{ Items json.RawMessage }
	}
	if json.Unmarshal(raw, &schema) != nil {
		return nil
	}
	rows := schema.Items
	if src.Rows != "" {
		rows = schema.Properties[src.Rows].Items
	}
	return manifest.ObjectOf(rows).Enum(field)
}

func among(values []string) func(string) bool {
	return func(s string) bool { return slices.Contains(values, s) }
}

// word is v, or each value of a list v, in the owner's language where it is a word; else as it is.
func (r *renderer) word(known func(string) bool, v any) any {
	one := func(x any) any {
		if s, ok := x.(string); ok && known(s) {
			return r.tr(s)
		}
		return x
	}
	if list, ok := v.([]any); ok {
		out := make([]any, len(list))
		for i, x := range list {
			out[i] = one(x)
		}
		return out
	}
	return one(v)
}

// chat reads the parts of a chat block, each by its own topics: the topic picked with its messages, the topics, and
// the turn going on, which a line of a log changes only when it is of the master.
func (r *renderer) chat(id string, b manifest.Block) {
	parts := map[string]string{"": b.Source.From}
	maps.Copy(parts, manifest.ChatParts)
	for _, part := range slices.Sorted(maps.Keys(parts)) {
		from := parts[part]
		if len(r.req.Topics) > 0 && !slices.ContainsFunc(r.req.Topics, func(t string) bool {
			return slices.Contains(readTopics(r.req.Deck, from), t) && (t != events.Log || r.req.Changed == "" || r.req.Changed == master.Name)
		}) {
			continue
		}
		path := strings.TrimSuffix(id+"-"+part, "-")
		scope := r.scope
		scope.Filter = r.req.Filter[id]
		input, err := r.input(b.Source.Input)
		var v any
		if err == nil {
			v, err = r.src.Read(r.ctx, from, input, scope)
		}
		if errors.Is(err, OwnerOnly) {
			r.data[path] = protocol.Empty(r.tr(OwnerOnly.Error()))
			continue
		}
		if err != nil {
			r.data[path] = protocol.Error(err.Error())
			r.errs = append(r.errs, fmt.Sprintf("chat block %q: %v", id, err))
			continue
		}
		r.data[path] = protocol.Value(v)
	}
	r.good = append(r.good, fmt.Sprintf("chat block %q", id))
}
