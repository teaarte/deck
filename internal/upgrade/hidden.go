package upgrade

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/pressly/goose/v3"
)

// hidden moves the folder of the modules taken off the home, which the client of v0.4.2 named More, to deck's key.
var hidden = goose.NewGoMigration(118, &goose.GoFunc{RunTx: toHiddenKey}, nil)

func toHiddenKey(ctx context.Context, tx *sql.Tx) error {
	return renameColumn(ctx, tx, "layout", "cards", func(_ int64, v string) string { return hiddenKeyed(v) })
}

// hiddenKeyed is a layout's cards with the folder More and the modules in it under deck:hidden; any other text as it is.
func hiddenKeyed(text string) string {
	var cards []map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &cards) != nil {
		return text
	}
	const old, key = `"More"`, `"deck:hidden"`
	changed := false
	for _, c := range cards {
		for _, k := range []string{"folder", "in"} {
			if string(c[k]) == old {
				c[k], changed = json.RawMessage(key), true
			}
		}
	}
	out, err := json.Marshal(cards)
	if !changed || err != nil {
		return text
	}
	return string(out)
}
