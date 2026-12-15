package upgrade

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/pressly/goose/v3"
)

// keep21 removes the terms of keeping a module had of its own: deck's terms are the workspace's only. spec: OPS-018
var keep21 = goose.NewGoMigration(119, &goose.GoFunc{RunTx: dropModuleTerms}, nil)

func dropModuleTerms(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT rowid, key FROM setting WHERE key LIKE 'setting:keep%'`)
	if err != nil {
		return err
	}
	var gone []int64
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			_ = rows.Close()
			return err
		}
		if moduleTerm(key) {
			gone = append(gone, id)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range gone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM setting WHERE rowid = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// moduleTerm says a key of a setting is a module's own term of keeping, setting:keep_<name>@<module id>.
func moduleTerm(key string) bool {
	rest, ok := strings.CutPrefix(key, "setting:keep_")
	if !ok {
		return false
	}
	name, id, ok := strings.Cut(rest, "@")
	n, err := strconv.ParseInt(id, 10, 64)
	return ok && name != "" && err == nil && n > 0
}
