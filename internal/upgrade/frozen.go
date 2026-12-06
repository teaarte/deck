package upgrade

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

// frozen names the caller of a call an ask keeps by "who", as a deck before v0.3.2 named it by "caller", and gives
// a key kept before deck kept the effect of its call the effect done with what it kept as its data.
var frozen = goose.NewGoMigration(98, &goose.GoFunc{RunTx: toFrozen}, nil)

func toFrozen(ctx context.Context, tx *sql.Tx) error {
	steps := []string{
		`UPDATE ask SET payload = json_remove(CASE WHEN coalesce(json_extract(payload, '$.who.kind'), '') = ''
				THEN json_set(payload, '$.who', json(json_extract(payload, '$.caller'))) ELSE payload END, '$.caller')
			WHERE json_valid(payload) AND json_type(payload, '$.caller') = 'object'`,
		`UPDATE call_key SET result = json_object('effect', 'done', 'data', json(result))
			WHERE state = 'done' AND json_valid(result) AND (coalesce(json_type(result, '$.effect'), '') != 'text'
				OR json_extract(result, '$.effect') = '')`,
	}
	for _, q := range steps {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
