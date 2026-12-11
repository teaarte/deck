package upgrade

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/pressly/goose/v3"
)

// filters moves the filters of the side panels of the stored manifests, and of those of open asks, to the top of their
// screens.
var filters = goose.NewGoMigration(115, &goose.GoFunc{RunTx: toFiltersOnTop}, nil)

func toFiltersOnTop(ctx context.Context, tx *sql.Tx) error {
	revs, err := manifestRevisions(ctx, tx)
	if err != nil {
		return err
	}
	err = renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
		if _, ok := revs[id]; !ok {
			return v
		}
		return filtersOnTop(v)
	})
	if err != nil {
		return err
	}
	return raiseAsks(ctx, tx, filtersOnTop)
}

// filtersOnTop is a manifest with the filters of each screen's side first in its blocks, in their order, and a side
// they leave empty gone; any other text as it is.
func filtersOnTop(text string) string {
	top, ok := members([]byte(text))
	if !ok {
		return text
	}
	changed := false
	for i, m := range top {
		var screens []json.RawMessage
		if m.key != "screens" || json.Unmarshal(m.val, &screens) != nil {
			continue
		}
		for j, s := range screens {
			if moved, ok := screenFiltersOnTop(s); ok {
				screens[j], changed = moved, true
			}
		}
		top[i].val = array(screens)
	}
	var buf bytes.Buffer
	if !changed || json.Indent(&buf, object(top), "", "  ") != nil {
		return text
	}
	return buf.String()
}

// screenFiltersOnTop is a screen with the filters of its side first in its blocks; false when its side has none.
func screenFiltersOnTop(raw json.RawMessage) (json.RawMessage, bool) {
	ms, ok := members(raw)
	if !ok {
		return nil, false
	}
	side, blocks := slices.IndexFunc(ms, func(m member) bool { return m.key == "side" }), slices.IndexFunc(ms, func(m member) bool { return m.key == "blocks" })
	var in, kept, moved []json.RawMessage
	if side < 0 || json.Unmarshal(ms[side].val, &in) != nil {
		return nil, false
	}
	for _, b := range in {
		var t struct{ Type string }
		if json.Unmarshal(b, &t) == nil && t.Type == "filter" {
			moved = append(moved, b)
		} else {
			kept = append(kept, b)
		}
	}
	if len(moved) == 0 {
		return nil, false
	}
	var rest []json.RawMessage
	if blocks >= 0 && json.Unmarshal(ms[blocks].val, &rest) != nil {
		return nil, false
	}
	if blocks >= 0 {
		ms[blocks].val = array(append(moved, rest...))
	} else {
		ms = append(ms, member{"blocks", array(moved)})
	}
	if len(kept) > 0 {
		ms[side].val = array(kept)
	} else {
		ms = slices.Delete(ms, side, side+1)
	}
	return object(ms), true
}
