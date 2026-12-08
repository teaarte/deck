package upgrade

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/pressly/goose/v3"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// format18 raises the stored manifests and those of open asks to format 18: the views of a card become one widget;
// and the stored themes: their surfaces become materials of their tokens.
var format18 = goose.NewGoMigration(101, &goose.GoFunc{RunTx: toFormat18}, nil)

func toFormat18(ctx context.Context, tx *sql.Tx) error {
	revs, err := manifestRevisions(ctx, tx)
	if err != nil {
		return err
	}
	themes, err := themeRevisions(ctx, tx)
	if err != nil {
		return err
	}
	err = renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
		if themes[id] {
			return theme18(v)
		}
		if _, ok := revs[id]; !ok {
			return v
		}
		return manifest18(v)
	})
	if err != nil {
		return err
	}
	return raiseAsks(ctx, tx, manifest18)
}

// view17 is a view of the card of a module in format 17: the blocks it shows from the least size it fits.
type view17 struct {
	Min    string                       `json:"min"`
	Blocks []map[string]json.RawMessage `json:"blocks"`
}

// manifest18 is a manifest of format 17 in format 18, its views laid into one widget by widget18; any other text as
// it is.
func manifest18(text string) string {
	top, ok := members([]byte(text))
	if !ok || !slices.ContainsFunc(top, func(m member) bool { return m.key == "version" && string(m.val) == "17" }) {
		return text
	}
	pages := map[string]bool{}
	for _, m := range top {
		if m.key != "screens" {
			continue
		}
		var screens []struct{ Name, Record string }
		_ = json.Unmarshal(m.val, &screens)
		for _, s := range screens {
			pages[s.Name] = s.Record != ""
		}
	}
	out := make([]member, 0, len(top))
	for _, m := range top {
		switch m.key {
		case "version":
			m.val = json.RawMessage("18")
		case "widgets":
			w, ok := widget18(m.val, pages)
			if !ok {
				continue
			}
			m = member{"widget", w}
		}
		out = append(out, m)
	}
	var buf bytes.Buffer
	if json.Indent(&buf, object(out), "", "  ") != nil {
		return text
	}
	return buf.String()
}

// widget18 is the widget of the views of format 17: the fields of their stat, list and chart blocks its out by the size
// of their views, smallest first, the buttons that need no item its actions; false when it has nothing to show.
func widget18(raw json.RawMessage, pages map[string]bool) (json.RawMessage, bool) {
	var views []view17
	if json.Unmarshal(raw, &views) != nil {
		return nil, false
	}
	area := func(v view17) int {
		var w, h int
		_, _ = fmt.Sscanf(v.Min, "%dx%d", &w, &h)
		return w * h
	}
	slices.SortStableFunc(views, func(a, b view17) int { return area(a) - area(b) })
	var sizes []string
	var outs, actions []json.RawMessage
	names, seen, pressed := map[string]bool{}, map[string]bool{}, map[string]bool{}
	add := func(name string, ms []member) {
		key := string(object(ms))
		if seen[key] {
			return
		}
		seen[key] = true
		outs = append(outs, object(append([]member{{"name", quote(uniqueName(name, names))}}, ms...)))
	}
	for _, v := range views {
		if !slices.Contains(sizes, v.Min) {
			sizes = append(sizes, v.Min)
		}
		for _, b := range v.Blocks {
			var typ, title string
			_ = json.Unmarshal(b["type"], &typ)
			_ = json.Unmarshal(b["title"], &title)
			if b["source"] == nil {
				continue
			}
			titled := func(t string, ms ...member) []member {
				if t != "" {
					ms = append([]member{{"title", quote(t)}}, ms...)
				}
				return ms
			}
			switch typ {
			case "stat":
				ms := titled(title, member{"type", quote("number")}, member{"source", b["source"]})
				if b["value"] != nil {
					ms = append(ms, member{"value", b["value"]})
				}
				add(cmp.Or(title, "stat"), ms)
			case "list":
				var item struct{ Title string }
				_ = json.Unmarshal(b["item"], &item)
				add(cmp.Or(title, "list"), titled(title, member{"type", quote("array")}, member{"items", json.RawMessage(`{"type":"string"}`)},
					member{"source", b["source"]}, member{"value", quote(item.Title)}))
			case "chart":
				var series []struct{ Label, Y string }
				_ = json.Unmarshal(b["series"], &series)
				for _, s := range series {
					add(cmp.Or(s.Label, "series"), titled(s.Label, member{"series", json.RawMessage("true")}, member{"source", b["source"]},
						member{"value", quote(s.Y)}))
				}
			default:
				continue
			}
			for _, k := range []string{"actions", "head"} {
				var as []json.RawMessage
				_ = json.Unmarshal(b[k], &as)
				for _, a := range as {
					if c := compact(a); itemless(a, pages) && !pressed[c] {
						pressed[c] = true
						actions = append(actions, a)
					}
				}
			}
		}
	}
	if len(outs) == 0 {
		return nil, false
	}
	ms := []member{{"name", quote("card")}, {"sizes", mustJSON(sizes)}, {"out", array(outs)}}
	if len(actions) > 0 {
		ms = append(ms, member{"actions", array(actions)})
	}
	return object(ms), true
}

// itemless says a button of format 17 presses with no item: it reads no field, opens no record page and deletes no
// record.
func itemless(raw json.RawMessage, pages map[string]bool) bool {
	var a map[string]any
	if json.Unmarshal(raw, &a) != nil {
		return false
	}
	for _, k := range []string{"when", "record", "from_block"} {
		if _, ok := a[k]; ok {
			return false
		}
	}
	screen, _ := a["screen"].(string)
	command, _ := a["command"].(string)
	return !pages[screen] && command != deck+"record_delete" && !readsItem(a)
}

// readsItem says a value holds an expression, a text "=<expression>", anywhere in it.
func readsItem(v any) bool {
	switch v := v.(type) {
	case string:
		return strings.HasPrefix(v, "=")
	case map[string]any:
		for _, x := range v {
			if readsItem(x) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, readsItem)
	}
	return false
}

// uniqueName is a name of the format from a title, apart from the names taken.
func uniqueName(title string, taken map[string]bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9' && b.Len() > 0:
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	base := strings.TrimSuffix(b.String(), "_")
	if base == "" {
		base = "out"
	}
	base = base[:min(len(base), 36)]
	name := base
	for n := 2; taken[name]; n++ {
		name = fmt.Sprintf("%s_%d", base, n)
	}
	taken[name] = true
	return name
}

func compact(raw json.RawMessage) string {
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return string(raw)
	}
	return buf.String()
}

// themeRevisions are the revisions of the stored themes.
func themeRevisions(ctx context.Context, tx *sql.Tx) (map[int64]bool, error) {
	out := map[int64]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT r.id FROM document_revision r JOIN "document" d ON d.id = r.document_id WHERE d.kind = 'theme'`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Close()
}

// materials18 are the classes of the surfaces of a theme before the engine and the tokens of their material: the
// fill, the corners, the shadow and the blur; empty for what it has no place for.
var materials18 = map[string][4]string{
	"block": {"block", "block-radius", "block-shadow", ""}, "panel": {"panel", "panel-radius", "panel-shadow", "panel-blur"},
	"main": {"panel", "panel-radius", "panel-shadow", "panel-blur"}, "chat": {"panel", "panel-radius", "panel-shadow", "panel-blur"},
	"chat-phone": {"panel", "", "", ""}, "tile": {"tile", "tile-radius", "tile-shadow", ""}, "today": {"cockpit", "", "", ""},
	"widget": {"widget-card", "", "", ""}, "dialog": {"dialog", "dialog-radius", "dialog-shadow", ""},
	"sheet": {"dialog", "dialog-radius", "dialog-shadow", ""}, "tabs": {"tabs", "tabs-radius", "tabs-shadow", "tabs-blur"},
	"nav": {"tabs", "tabs-radius", "tabs-shadow", "tabs-blur"}, "phone-bar": {"tabs", "tabs-radius", "tabs-shadow", "tabs-blur"},
}

// partClass18 are the parts that became surfaces, by the class of their surface.
var partClass18 = map[string]string{"card": "block", "island": "panel", "tile": "tile", "widget": "widget", "dialog": "dialog"}

var (
	drawn18    = regexp.MustCompile(`(?i)\b(blur|(repeating-)?(linear|radial|conic)-gradient)\(`)
	renamed18  = strings.NewReplacer("--island-radius", "--panel-radius", "--card-radius", "--block-radius", "--island", "--panel")
	themeVar18 = regexp.MustCompile(`var\(\s*(--theme-[a-z0-9-]+)\s*(?:,[^()]*)?\)`)
	blur18     = regexp.MustCompile(`blur\(\s*([^()]+?)\s*\)`)
	border18   = regexp.MustCompile(`^(\S+)\s+solid\s+(.+)$`)
	surface18  = regexp.MustCompile(`^(background(-color|-image)?|box-shadow|border-radius|(-webkit-)?backdrop-filter)$`)
	corner18   = regexp.MustCompile(`^border(-[a-z]+)+-radius$`)
)

// scheme18 is one of the tokens, light and dark of a theme: its names in their order and their values.
type scheme18 struct {
	keys []string
	vals map[string]string
}

func (s *scheme18) set(k, v string) {
	if _, ok := s.vals[k]; !ok {
		s.keys = append(s.keys, k)
	}
	s.vals[k] = v
}

type theme18Doc struct {
	schemes map[string]*scheme18
	parts   map[string]map[string]string
	css     string
	changed bool
}

func (d *theme18Doc) scheme(name string) *scheme18 {
	if d.schemes[name] == nil {
		d.schemes[name] = &scheme18{vals: map[string]string{}}
	}
	return d.schemes[name]
}

// readTheme is a stored theme's tokens by scheme, its parts and its CSS; false when one of them reads as no theme.
func readTheme(top []member) (*theme18Doc, bool) {
	d := &theme18Doc{schemes: map[string]*scheme18{}}
	for _, m := range top {
		switch m.key {
		case "tokens", "light", "dark":
			ms, ok := members(m.val)
			if !ok {
				return nil, false
			}
			s := d.scheme(m.key)
			for _, x := range ms {
				var v string
				if json.Unmarshal(x.val, &v) != nil {
					return nil, false
				}
				s.set(x.key, v)
			}
		case "parts":
			if json.Unmarshal(m.val, &d.parts) != nil {
				return nil, false
			}
		case "css":
			if json.Unmarshal(m.val, &d.css) != nil {
				return nil, false
			}
		}
	}
	return d, true
}

// theme18 is a theme of before the engine with island as panel and its surface parts and CSS as the tokens of their
// materials, its CSS without gradient and blur; any other text as it is.
func theme18(text string) string {
	top, ok := members([]byte(text))
	if !ok {
		return text
	}
	d, ok := readTheme(top)
	if !ok {
		return text
	}
	for _, s := range d.schemes {
		if v, ok := s.vals["island"]; ok {
			s.keys = slices.DeleteFunc(s.keys, func(k string) bool { return k == "island" })
			delete(s.vals, "island")
			if _, has := s.vals["panel"]; !has {
				s.set("panel", v)
			}
			d.changed = true
		}
	}
	rules := d.lift()
	if css, ok := d.rewrite(); ok {
		d.css = css
	}
	if len(rules) > 0 {
		d.css = strings.TrimLeft(strings.TrimRight(d.css, "\n")+"\n"+strings.Join(rules, "\n")+"\n", "\n")
	}
	if !d.changed {
		return text
	}
	return d.write(top, text)
}

// lift moves the parts that are surfaces into the tokens of their material, their text into rules of their class.
func (d *theme18Doc) lift() []string {
	var rules []string
	for _, p := range slices.Sorted(maps.Keys(d.parts)) {
		props := d.parts[p]
		if p == "tabs" {
			mat := materials18["tabs"]
			for i, k := range []string{"background", "radius", "shadow"} {
				if v, ok := props[k]; ok {
					d.scheme("tokens").set(mat[i], v)
					delete(props, k)
					d.changed = true
				}
			}
			if len(props) == 0 {
				delete(d.parts, p)
			}
			continue
		}
		class, ok := partClass18[p]
		if !ok {
			continue
		}
		mat := materials18[class]
		shadow := props["shadow"]
		if r := border18.FindStringSubmatch(props["border"]); r != nil {
			shadow = strings.Trim("inset 0 0 0 "+r[1]+" "+r[2]+", "+shadow, ", ")
		}
		for i, v := range []string{props["background"], props["radius"], shadow} {
			if v != "" && mat[i] != "" {
				d.scheme("tokens").set(mat[i], v)
			}
		}
		var text []string
		for _, k := range []string{"transform", "weight", "spacing"} {
			if v := props[k]; v != "" {
				text = append(text, map[string]string{"transform": "text-transform", "weight": "font-weight", "spacing": "letter-spacing"}[k]+": "+v)
			}
		}
		if len(text) > 0 {
			rules = append(rules, fmt.Sprintf(".%s { %s; }", class, strings.Join(text, "; ")))
		}
		delete(d.parts, p)
		d.changed = true
	}
	return rules
}

// css18 is a rule of a theme's CSS, or an at-rule with the rules in it.
type css18 struct {
	at     string
	pieces [][]css.Token
	decls  [][2]string
	kids   []*css18
}

// rewrite is the CSS with the surface properties of its surfaces moved into the tokens, without gradients, blur and
// the classes that are gone; false when it reads no CSS.
func (d *theme18Doc) rewrite() (string, bool) {
	if strings.TrimSpace(d.css) == "" {
		return "", false
	}
	root, dropped, ok := tree18(d.css)
	if !ok {
		return "", false
	}
	d.changed = d.changed || dropped
	return d.emit(root), true
}

// tree18 is the CSS as rules; dropped says it left out an at-rule without rules; false when it does not parse.
func tree18(src string) (root *css18, dropped, ok bool) {
	root = &css18{}
	stack := []*css18{root}
	p := css.NewParser(parse.NewInputString(src), false)
	for {
		g, _, data := p.Next()
		top := stack[len(stack)-1]
		switch g {
		case css.ErrorGrammar:
			if !errors.Is(p.Err(), io.EOF) || len(stack) > 1 {
				return nil, false, false
			}
			return root, dropped, true
		case css.BeginAtRuleGrammar:
			n := &css18{at: strings.TrimSpace(string(data) + " " + tokens18(p.Values()))}
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case css.BeginRulesetGrammar:
			n := &css18{}
			var piece []css.Token
			for _, t := range p.Values() {
				if t.TokenType == css.CommaToken {
					n.pieces, piece = append(n.pieces, piece), nil
					continue
				}
				piece = append(piece, css.Token{TokenType: t.TokenType, Data: slices.Clone(t.Data)})
			}
			n.pieces = append(n.pieces, piece)
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case css.EndAtRuleGrammar, css.EndRulesetGrammar:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case css.DeclarationGrammar:
			top.decls = append(top.decls, [2]string{strings.ToLower(string(data)), tokens18(p.Values())})
		case css.CustomPropertyGrammar:
			top.decls = append(top.decls, [2]string{string(data), strings.TrimSpace(tokens18(p.Values()))})
		case css.AtRuleGrammar:
			dropped = true
		}
	}
}

// tokens18 writes tokens of a value back as text, with the spaces the parser leaves out after a comma or a colon
// and around a slash.
func tokens18(ts []css.Token) string { return text18(ts, true) }

func text18(ts []css.Token, value bool) string {
	var b strings.Builder
	for i, t := range ts {
		d := string(t.Data)
		switch {
		case t.TokenType == css.DelimToken && d == "!":
			b.WriteString(" !")
		case t.TokenType == css.DelimToken && !value && strings.Contains(">+~", d):
			b.WriteString(" " + d + " ")
		case t.TokenType == css.DelimToken && value && d == "/":
			if !strings.HasSuffix(b.String(), " ") {
				b.WriteByte(' ')
			}
			b.WriteByte('/')
			if i+1 < len(ts) && ts[i+1].TokenType != css.WhitespaceToken {
				b.WriteByte(' ')
			}
		default:
			b.WriteString(d)
		}
		if value && (t.TokenType == css.CommaToken || t.TokenType == css.ColonToken) && i+1 < len(ts) && ts[i+1].TokenType != css.WhitespaceToken {
			b.WriteByte(' ')
		}
	}
	if !value {
		return strings.Join(strings.Fields(b.String()), " ")
	}
	return strings.TrimSpace(b.String())
}

// classes18 are the classes a piece of a selector names, in order.
func classes18(piece []css.Token) []string {
	var out []string
	for i := 0; i+1 < len(piece); i++ {
		if piece[i].TokenType == css.DelimToken && string(piece[i].Data) == "." && piece[i+1].TokenType == css.IdentToken {
			out = append(out, string(piece[i+1].Data))
		}
	}
	return out
}

// plain18 is the scheme and class of a piece that is a surface alone, with .root, .light or .dark before it or not.
func plain18(piece []css.Token) (string, string, bool) {
	var words []string
	for _, t := range piece {
		if t.TokenType != css.WhitespaceToken {
			words = append(words, string(t.Data))
		}
	}
	switch {
	case len(words) == 2 && words[0] == ".":
		return "tokens", words[1], true
	case len(words) == 4 && words[0] == "." && words[2] == "." && slices.Contains([]string{"root", "light", "dark"}, words[1]):
		return map[string]string{"root": "tokens", "light": "light", "dark": "dark"}[words[1]], words[3], true
	}
	return "", "", false
}

// vars18 are the custom properties of the page by scheme: light and dark over those of .root.
func vars18(root *css18) map[string]map[string]string {
	out := map[string]map[string]string{"root": {}, "light": {}, "dark": {}}
	for _, n := range root.kids {
		if n.at != "" || len(n.pieces) != 1 {
			continue
		}
		cs := classes18(n.pieces[0])
		if len(cs) != 1 || out[cs[0]] == nil {
			continue
		}
		for _, dc := range n.decls {
			if strings.HasPrefix(dc[0], "--") {
				out[cs[0]][dc[0]] = dc[1]
			}
		}
	}
	for _, s := range []string{"light", "dark"} {
		for k, v := range out["root"] {
			if _, ok := out[s][k]; !ok {
				out[s][k] = v
			}
		}
	}
	return out
}

// inline puts in a value the custom properties of the theme it reads.
func inline18(v string, vars map[string]string) string {
	for range 8 {
		w := themeVar18.ReplaceAllStringFunc(v, func(m string) string {
			if x, ok := vars[themeVar18.FindStringSubmatch(m)[1]]; ok {
				return x
			}
			return m
		})
		if w == v {
			break
		}
		v = w
	}
	return v
}

// layer18 is the last layer of a background, the one under the others.
func layer18(v string) string {
	depth, from := 0, 0
	for i, r := range v {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				from = i + 1
			}
		}
	}
	return strings.TrimSpace(v[from:])
}

// material sets a surface property of a surface into its token by scheme.
func (d *theme18Doc) material(scheme, class, prop, value string, vars map[string]map[string]string) {
	mat := materials18[class]
	i := map[string]int{"background": 0, "background-color": 0, "background-image": 0, "border-radius": 1, "box-shadow": 2,
		"backdrop-filter": 3, "-webkit-backdrop-filter": 3}[prop]
	if mat[i] == "" {
		return
	}
	of := func(s string) string {
		v := strings.TrimSpace(strings.TrimSuffix(inline18(value, vars[s]), "!important"))
		switch i {
		case 0:
			v = layer18(v)
		case 3:
			m := blur18.FindStringSubmatch(v)
			if m == nil {
				return ""
			}
			v = m[1]
		}
		return v
	}
	l, dk := of("light"), of("dark")
	if l == "" || dk == "" {
		return
	}
	switch {
	case scheme == "tokens" && l == dk:
		d.scheme("tokens").set(mat[i], l)
	case scheme == "tokens":
		d.scheme("light").set(mat[i], l)
		d.scheme("dark").set(mat[i], dk)
	case scheme == "light":
		d.scheme("light").set(mat[i], l)
	default:
		d.scheme("dark").set(mat[i], dk)
	}
}

// emit writes the CSS of the rules, the surface properties of the surfaces set aside as materials.
func (d *theme18Doc) emit(root *css18) string {
	vars := vars18(root)
	// gone are the custom properties of a gradient or blur, which the CSS keeps no more; what reads them goes too.
	gone := map[string]bool{}
	for _, s := range vars {
		for k, v := range s {
			if drawn18.MatchString(v) {
				gone[k] = true
			}
		}
	}
	reads := func(v string) bool {
		for _, m := range themeVar18.FindAllStringSubmatch(v, -1) {
			if gone[m[1]] {
				return true
			}
		}
		return false
	}
	var walk func(ns []*css18, nested bool) string
	walk = func(ns []*css18, nested bool) string {
		var b strings.Builder
		for _, n := range ns {
			if n.at != "" {
				if in := walk(n.kids, true); in != "" {
					b.WriteString(n.at + " {\n" + in + "}\n")
				} else {
					d.changed = true
				}
				continue
			}
			var keep, surfaces []string
			for _, piece := range n.pieces {
				cs := classes18(piece)
				for i, t := range piece {
					if i > 0 && t.TokenType == css.IdentToken && string(t.Data) == "island" && string(piece[i-1].Data) == "." {
						piece[i].Data = []byte("panel")
						d.changed = true
					}
				}
				if slices.Contains(cs, "backdrop") || slices.Contains(cs, "meadow") {
					d.changed = true
					continue
				}
				sel := text18(piece, false)
				subject := ""
				if len(cs) > 0 {
					subject = renamed18.Replace("--" + cs[len(cs)-1])[2:]
				}
				if _, ok := materials18[subject]; !ok {
					keep = append(keep, sel)
					continue
				}
				surfaces = append(surfaces, sel)
				if scheme, class, ok := plain18(piece); ok && !nested {
					for _, dc := range n.decls {
						if surface18.MatchString(dc[0]) {
							d.material(scheme, renamed18.Replace("--" + class)[2:], dc[0], dc[1], vars)
						}
					}
				}
			}
			var all, text []string
			drops := false
			for _, dc := range n.decls {
				name, v := renamed18.Replace(dc[0]), renamed18.Replace(dc[1])
				if name != dc[0] || v != dc[1] {
					d.changed = true
				}
				if drawn18.MatchString(v) || reads(v) || strings.HasSuffix(name, "backdrop-filter") {
					drops = true
					d.changed = true
					continue
				}
				all = append(all, "  "+name+": "+v+";\n")
				if surface18.MatchString(name) || corner18.MatchString(name) {
					d.changed = true
					continue
				}
				text = append(text, "  "+name+": "+v+";\n")
			}
			if drops {
				clear := func(ds []string) []string {
					return slices.DeleteFunc(ds, func(s string) bool {
						return strings.Contains(s, "background-clip:") || strings.Contains(s, "color: transparent;")
					})
				}
				all, text = clear(all), clear(text)
			}
			if len(keep) > 0 && len(all) > 0 {
				b.WriteString(strings.Join(keep, ", ") + " {\n" + strings.Join(all, "") + "}\n")
			}
			if len(surfaces) > 0 && len(text) > 0 {
				b.WriteString(strings.Join(surfaces, ", ") + " {\n" + strings.Join(text, "") + "}\n")
			}
			if len(keep)+len(surfaces) == 0 || len(all) == 0 {
				d.changed = true
			}
		}
		return b.String()
	}
	return walk(root.kids, false)
}

// write is the theme with its tokens, parts and CSS as they are now, the members in their order.
func (d *theme18Doc) write(top []member, text string) string {
	str := func(v string) json.RawMessage { b, _ := json.Marshal(v); return b }
	scheme := func(k string) (json.RawMessage, bool) {
		s := d.schemes[k]
		if s == nil || len(s.keys) == 0 {
			return nil, false
		}
		ms := make([]member, 0, len(s.keys))
		for _, x := range s.keys {
			ms = append(ms, member{x, str(s.vals[x])})
		}
		return object(ms), true
	}
	done := map[string]bool{}
	var out []member
	put := func(k string) {
		done[k] = true
		switch k {
		case "tokens", "light", "dark":
			if v, ok := scheme(k); ok {
				out = append(out, member{k, v})
			}
		case "parts":
			if len(d.parts) > 0 {
				out = append(out, member{k, mustJSON(d.parts)})
			}
		case "css":
			if strings.TrimSpace(d.css) != "" {
				out = append(out, member{k, str(d.css)})
			}
		}
	}
	for _, m := range top {
		switch m.key {
		case "tokens", "light", "dark", "parts", "css":
			put(m.key)
		default:
			out = append(out, m)
		}
	}
	for _, k := range []string{"tokens", "light", "dark", "parts", "css"} {
		if !done[k] {
			put(k)
		}
	}
	var buf bytes.Buffer
	if json.Indent(&buf, object(out), "", "  ") != nil {
		return text
	}
	return buf.String()
}
