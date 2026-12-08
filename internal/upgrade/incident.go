package upgrade

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

// incident moves the owner's assignment of the master's on_incident, gone into on_error, to on_error where that has
// none of the same role; the rest of on_incident's goes.
var incident = goose.NewGoMigration(106, &goose.GoFunc{RunTx: toOneFailure}, nil)

func toOneFailure(ctx context.Context, tx *sql.Tx) error {
	const master = `SELECT id FROM project WHERE builtin = 1`
	steps := []string{
		`UPDATE assignment SET command = 'on_error' WHERE command = 'on_incident' AND project_id IN (` + master + `)
			AND NOT EXISTS (SELECT 1 FROM assignment b WHERE b.workspace_id = assignment.workspace_id
				AND b.project_id = assignment.project_id AND b.command = 'on_error' AND b.role = assignment.role)`,
		`DELETE FROM assignment WHERE command = 'on_incident' AND project_id IN (` + master + `)`,
	}
	for _, q := range steps {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
