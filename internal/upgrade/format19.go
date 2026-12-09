package upgrade

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"github.com/pressly/goose/v3"
)

// format19 raises the stored manifests and those of open asks to format 19: a widget's out, in and actions become
// its blocks.
var format19 = goose.NewGoMigration(111, &goose.GoFunc{RunTx: toFormat19}, nil)

func toFormat19(ctx context.Context, tx *sql.Tx) error {
	revs, err := manifestRevisions(ctx, tx)
	if err != nil {
		return err
	}
	err = renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
		if _, ok := revs[id]; !ok {
			return v
		}
		return manifest19(v)
	})
	if err != nil {
		return err
	}
	return raiseAsks(ctx, tx, manifest19)
}

// out18 is a field of a widget's out in format 18.
type out18 struct {
	Title            string          `json:"title"`
	Type             string          `json:"type"`
	Format           string          `json:"format"`
	ContentMediaType string          `json:"contentMediaType"`
	Series           bool            `json:"series"`
	Source           json.RawMessage `json:"source"`
	Value            string          `json:"value"`
}

// manifest19 is a manifest of format 18 in format 19, its widget's fields laid as blocks by widget19; any other text
// as it is.
func manifest19(text string) string {
	top, ok := members([]byte(text))
	if !ok || !slices.ContainsFunc(top, func(m member) bool { return m.key == "version" && string(m.val) == "18" }) {
		return text
	}
	for i, m := range top {
		switch m.key {
		case "version":
			top[i].val = json.RawMessage("19")
		case "widget":
			if w, ok := widget19(m.val); ok {
				top[i].val = w
			}
		}
	}
	var buf bytes.Buffer
	if json.Indent(&buf, object(top), "", "  ") != nil {
		return text
	}
	return buf.String()
}

// widget19 is a widget of format 18 as blocks in the order of its out: a scalar a stat, a series a chart, an array a
// list; its buttons an actions block, and with an in a form of each button's command.
func widget19(raw json.RawMessage) (json.RawMessage, bool) {
	ms, ok := members(raw)
	if !ok {
		return nil, false
	}
	var blocks []json.RawMessage
	var in bool
	out := []member{}
	for _, m := range ms {
		switch m.key {
		case "out":
			var outs []out18
			if json.Unmarshal(m.val, &outs) != nil {
				return nil, false
			}
			for _, o := range outs {
				blocks = append(blocks, block19(o))
			}
		case "in":
			in = true
		case "actions":
		default:
			out = append(out, m)
		}
	}
	for _, m := range ms {
		if m.key != "actions" {
			continue
		}
		var acts []json.RawMessage
		if json.Unmarshal(m.val, &acts) != nil {
			return nil, false
		}
		var rest []json.RawMessage
		for _, a := range acts {
			var b struct{ Command, Label string }
			_ = json.Unmarshal(a, &b)
			command, label := b.Command, b.Label
			if in && command != "" {
				form := []member{{"type", quote("form")}, {"command", quote(command)}}
				if label != "" {
					form = append(form, member{"title", quote(label)})
				}
				blocks = append(blocks, object(form))
				continue
			}
			rest = append(rest, a)
		}
		if len(rest) > 0 {
			blocks = append(blocks, object([]member{{"type", quote("actions")}, {"actions", array(rest)}}))
		}
	}
	if blocks == nil {
		blocks = []json.RawMessage{}
	}
	return object(append(out, member{"blocks", array(blocks)})), true
}

// block19 is the block that shows a field of format 18 with the same values.
func block19(o out18) json.RawMessage {
	ms := []member{}
	titled := func(typ string) {
		ms = append(ms, member{"type", quote(typ)})
		if o.Title != "" {
			ms = append(ms, member{"title", quote(o.Title)})
		}
		ms = append(ms, member{"source", o.Source})
	}
	switch {
	case o.Series:
		titled("chart")
		var src struct{ Sort string }
		_ = json.Unmarshal(o.Source, &src)
		x := strings.TrimPrefix(src.Sort, "-")
		if x == "" {
			x = "_id"
		}
		ms = append(ms, member{"x", quote(x)}, member{"series", array([]json.RawMessage{object([]member{{"label", quote(o.Title)}, {"y", quote(o.Value)}})})})
	case o.Type == "array":
		titled("list")
		ms = append(ms, member{"item", object([]member{{"title", quote(o.Value)}})})
	default:
		titled("stat")
		if o.Value != "" {
			ms = append(ms, member{"value", quote(o.Value)})
		}
		if o.Format == "date-time" {
			ms = append(ms, member{"format", quote("datetime")})
		}
	}
	return object(ms)
}
