package upgrade

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/pressly/goose/v3"
)

// renamed are deck's commands that took the place of others, by the old name, with the fields of their input renamed.
var renamed = map[string]struct {
	to     string
	fields map[string]string
}{
	"provider_switch": {"account_switch", map[string]string{"provider": "name"}},
}

// commands moves the stored manifests, and those of open asks, to the commands that took the place of those they call.
var commands = goose.NewGoMigration(116, &goose.GoFunc{RunTx: toCommandsRenamed}, nil)

func toCommandsRenamed(ctx context.Context, tx *sql.Tx) error {
	revs, err := manifestRevisions(ctx, tx)
	if err != nil {
		return err
	}
	err = renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
		if _, ok := revs[id]; !ok {
			return v
		}
		return commandsRenamed(v)
	})
	if err != nil {
		return err
	}
	return raiseAsks(ctx, tx, commandsRenamed)
}

// commandsRenamed is a manifest that calls deck's commands by their names now; any other text as it is.
func commandsRenamed(text string) string {
	raw, changed := renameIn(json.RawMessage(text))
	var buf bytes.Buffer
	if !changed || json.Indent(&buf, raw, "", "  ") != nil {
		return text
	}
	return buf.String()
}

// renameIn is a JSON value with each old name of a command in it renamed, and the fields of the input its calls give.
func renameIn(raw json.RawMessage) (json.RawMessage, bool) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return raw, false
	}
	switch t[0] {
	case '"':
		var s string
		if json.Unmarshal(t, &s) != nil || !strings.HasPrefix(s, deck) {
			return raw, false
		}
		r, ok := renamed[strings.TrimPrefix(s, deck)]
		if !ok {
			return raw, false
		}
		b, _ := json.Marshal(deck + r.to)
		return b, true
	case '[':
		var vs []json.RawMessage
		if json.Unmarshal(t, &vs) != nil {
			return raw, false
		}
		changed := false
		for i, v := range vs {
			if w, ok := renameIn(v); ok {
				vs[i], changed = w, true
			}
		}
		return array(vs), changed
	case '{':
		ms, ok := members(t)
		if !ok {
			return raw, false
		}
		var fields map[string]string
		for _, m := range ms {
			var s string
			if m.key == "command" && json.Unmarshal(m.val, &s) == nil && strings.HasPrefix(s, deck) {
				fields = renamed[strings.TrimPrefix(s, deck)].fields
			}
		}
		changed := false
		for i, m := range ms {
			if w, ok := renameIn(m.val); ok {
				ms[i].val, changed = w, true
			}
			if fields == nil || m.key != "params" && m.key != "values" {
				continue
			}
			if in, ok := members(ms[i].val); ok {
				for j, f := range in {
					if to, ok := fields[f.key]; ok {
						in[j].key, changed = to, true
					}
				}
				ms[i].val = object(in)
			}
		}
		return object(ms), changed
	}
	return raw, false
}
