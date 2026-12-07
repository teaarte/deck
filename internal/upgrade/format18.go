package upgrade

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/pressly/goose/v3"
)

// format18 raises the stored manifests and those of open asks to format 18: the views of a card become one widget.
var format18 = goose.NewGoMigration(101, &goose.GoFunc{RunTx: toFormat18}, nil)

func toFormat18(ctx context.Context, tx *sql.Tx) error {
	revs, err := manifestRevisions(ctx, tx)
	if err != nil {
		return err
	}
	err = renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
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
