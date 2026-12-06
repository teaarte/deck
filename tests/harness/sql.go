package harness

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"deck2/internal/docs"
	"deck2/internal/store/db"
)

// SQL runs a statement on the base past every command: old data, or a state deck reaches no other way.
func (e *Env) SQL(query string, args ...any) {
	e.T.Helper()
	if _, err := e.App.Store.DB.Exec(query, args...); err != nil {
		e.T.Fatalf("sql: %v\n%s", err, query)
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

// SQLRow reads one row of what deck shows nowhere; its Scan fails the test on an error but sql.ErrNoRows.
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

// Scan copies the row into dest and fails the test on an error but sql.ErrNoRows, which it returns.
func (r *Row) Scan(dest ...any) error {
	r.t.Helper()
	err := r.row.Scan(dest...)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		r.t.Fatalf("sql: %v\n%s", err, r.query)
	}
	return err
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
