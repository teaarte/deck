package upgrade

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pressly/goose/v3"
)

// older rewrites what v0.3.2 left in its own words: a message of deck that names its ask or run in its key keeps them
// in its state, and a why format 17 wrote then is Carried, in the stored manifests and those of open asks.
var older = goose.NewGoMigration(108, &goose.GoFunc{RunTx: toOlder}, nil)

func toOlder(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, process_id, retry_key, context FROM chat_message
		WHERE role = 'deck' AND (retry_key LIKE 'deck:%:ask:%' OR retry_key LIKE 'deck:%:end:%')`)
	if err != nil {
		return err
	}
	told := map[int64]string{}
	for rows.Next() {
		var id, process int64
		var key, state string
		if err := rows.Scan(&id, &process, &key, &state); err != nil {
			_ = rows.Close()
			return err
		}
		it := map[string]any{"state": ""}
		_ = json.Unmarshal([]byte(state), &it)
		var p, ask int64
		if _, err := fmt.Sscanf(key, "deck:%d:ask:%d", &p, &ask); err == nil && it["ask"] == nil {
			it["ask"] = ask
		}
		if run, ok := strings.CutPrefix(key, fmt.Sprintf("deck:%d:end:", process)); ok && it["run"] == nil {
			it["run"] = run
		}
		b, _ := json.Marshal(it)
		told[id] = string(b)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for id, state := range told {
		if _, err := tx.ExecContext(ctx, `UPDATE chat_message SET context = ? WHERE id = ?`, state, id); err != nil {
			return err
		}
	}
	revs, err := manifestRevisions(ctx, tx)
	if err != nil {
		return err
	}
	err = renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
		if _, ok := revs[id]; !ok {
			return v
		}
		return carried(v)
	})
	if err != nil {
		return err
	}
	return raiseAsks(ctx, tx, carried)
}

// carried is a manifest whose rights have Carried for a why format 17 of v0.3.2 wrote; any other text as it is.
func carried(text string) string {
	top, ok := members([]byte(text))
	if !ok {
		return text
	}
	changed := false
	for i, m := range top {
		var rights []json.RawMessage
		if m.key != "rights" || json.Unmarshal(m.val, &rights) != nil {
			continue
		}
		for j, r := range rights {
			fields, ok := members(r)
			if !ok {
				continue
			}
			for k, f := range fields {
				var why string
				if f.key == "why" && json.Unmarshal(f.val, &why) == nil && strings.HasSuffix(why, " in format 16") {
					fields[k].val, changed = quote(Carried), true
				}
			}
			rights[j] = object(fields)
		}
		top[i].val = array(rights)
	}
	var buf bytes.Buffer
	if !changed || json.Indent(&buf, object(top), "", "  ") != nil {
		return text
	}
	return buf.String()
}
