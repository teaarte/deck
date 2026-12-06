package harness

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"deck2/internal/docs"
	"deck2/internal/store/db"
	"deck2/internal/upgrade"
)

// SQL runs a statement on the base past every command: old data, or a state deck reaches no other way.
func (e *Env) SQL(query string, args ...any) {
	e.T.Helper()
	if _, err := e.App.Store.DB.Exec(query, args...); err != nil {
		e.T.Fatalf("sql: %v\n%s", err, query)
	}
}

// Rewind takes the base back to before migration version by the Down of it and of every later one, as an older deck
// left it; the next Restart migrates it again.
func (e *Env) Rewind(version int64) {
	e.T.Helper()
	dir := os.DirFS(filepath.Join(Root, "internal", "store", "migrations"))
	p, err := goose.NewProvider(goose.DialectSQLite3, e.App.Store.DB, dir, goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(upgrade.Migrations...))
	if err == nil {
		_, err = p.DownTo(context.Background(), version-1)
	}
	if err != nil {
		e.T.Fatalf("rewind to before %d: %v", version, err)
	}
}

// OpenBase opens the base at path as the sqlite3 shell would, without deck and its migrations; the caller closes it.
func OpenBase(t *testing.T, path string) *sql.DB {
	t.Helper()
	b, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// SQLRow reads one row of what deck shows nowhere; its Scan fails the test on any error, no row too.
func (e *Env) SQLRow(query string, args ...any) *Row {
	return &Row{t: e.T, row: e.App.Store.DB.QueryRow(query, args...), query: query}
}

// NoRow reports whether query gives no row, failing the test on any other error.
func (e *Env) NoRow(query string, args ...any) bool {
	e.T.Helper()
	var skip any
	err := e.App.Store.DB.QueryRow(query, args...).Scan(&skip)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		e.T.Fatalf("sql: %v\n%s", err, query)
	}
	return errors.Is(err, sql.ErrNoRows)
}

// Row is one row SQLRow read.
type Row struct {
	t     testing.TB
	row   *sql.Row
	query string
}

// Scan copies the row into dest and fails the test on any error; e.NoRow asks for a missing row.
func (r *Row) Scan(dest ...any) {
	r.t.Helper()
	if err := r.row.Scan(dest...); err != nil {
		r.t.Fatalf("sql: %v\n%s", err, r.query)
	}
}

// SQLRows reads rows of what deck shows nowhere; the caller closes them.
func (e *Env) SQLRows(query string, args ...any) *sql.Rows {
	e.T.Helper()
	rows, err := e.App.Store.DB.Query(query, args...)
	if err != nil {
		e.T.Fatalf("sql: %v\n%s", err, query)
	}
	return rows
}

// PlantRevision saves text as the current revision of a document of project, of the workspace when project is "",
// past every check of a save, as a deck before left it: an older format or a manifest that no longer reads.
func (e *Env) PlantRevision(project, document, text string) {
	e.T.Helper()
	ctx := context.Background()
	scope := docs.Scope{Workspace: 1}
	if project != "" {
		p, err := e.App.Store.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: 1, Name: project})
		if err != nil {
			e.T.Fatalf("plant %s/%s: %v", project, document, err)
		}
		scope = docs.ProjectScope(p)
	}
	ref := docs.Ref{Scope: scope, Name: document}
	err := e.App.Store.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		kind := docKind(document)
		if d, err := q.FindDocument(ctx, ref.Find()); err == nil {
			kind = d.Kind
		}
		_, _, _, err := docs.Save(ctx, q, ref, kind, text, "deck", "a deck before")
		return err
	})
	if err != nil {
		e.T.Fatalf("plant %s/%s: %v", project, document, err)
	}
}

// docKind is the kind of a new document by its name.
func docKind(name string) string {
	switch {
	case name == docs.ManifestName:
		return docs.KindManifest
	case name == docs.PromptName:
		return docs.KindPrompt
	case strings.HasPrefix(name, "themes/"):
		return docs.KindTheme
	case strings.HasPrefix(name, "skills/"):
		return docs.KindSkill
	}
	return docs.KindDoc
}
