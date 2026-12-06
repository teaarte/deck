package store

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pressly/goose/v3"
	"modernc.org/sqlite"

	"deck2/internal/events"
	"deck2/internal/store/db"
	"deck2/internal/txguard"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store holds one SQLite connection for writes, so transactions run one at a time and never interleave, and
// connections that only read beside it; Q reads through those.
type Store struct {
	DB    *sql.DB
	Q     *db.Queries
	reads *sql.DB
	read  *atomic.Int64
	uri   string
	// Changed hears what each committed transaction changed, once it committed.
	Changed func(events.Event)
	// Wait is how long a transaction waits for the base before it fails.
	Wait    time.Duration
	now     func() time.Time
	changes *changes
}

// readers is how many connections read beside the writer: the owner's screens, a few at a time, and the loop.
const readers = 4

// TimeLayout is how deck stores times as text; the text sorts like the times.
const TimeLayout = "2006-01-02T15:04:05.000Z"

func Time(t time.Time) string { return t.UTC().Format(TimeLayout) }

// ParseTime reads a time deck stored: TimeLayout, or RFC 3339 with any fraction.
func ParseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339Nano, s) }

// At is a time of a column that may be NULL.
func At(t time.Time) sql.NullString { return sql.NullString{String: Time(t), Valid: true} }

// ID is a row id for a column that may point nowhere: 0 is NULL.
func ID(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: id != 0} }

// Bool is a flag as the base keeps it: 1 or 0.
func Bool(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// Cost is a price for a column that may be unknown: nil is NULL.
func Cost(f *float64) sql.NullFloat64 {
	if f == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *f, Valid: true}
}

// Project statuses: a draft runs only trial runs and no triggers until the owner enables it.
const (
	ProjectDraft   = "draft"
	ProjectEnabled = "enabled"
)

// Kinds of lines of the owner's feed: a note someone wrote with notify, a change made without the owner.
const (
	FeedNote   = "note"
	FeedChange = "change"
)

// guard fails loudly when code queries through the shared connection inside a transaction, which would wait
// forever for the connection the transaction holds, or writes through it outside one.
type guard struct {
	db *sql.DB
	n  *atomic.Int64
}

func check(ctx context.Context) {
	if txguard.In(ctx) {
		panic("store: query through Store.Q inside a transaction; use the transaction's queries")
	}
}

func checkRead(ctx context.Context, q string) {
	check(ctx)
	if write(q) {
		panic("store: write through Store.Q outside a transaction; use Store.Tx: " + strings.SplitN(q, "\n", 2)[0])
	}
}

// write reports whether a statement changes the base, past the comment lines sqlc puts first.
func write(q string) bool {
	for _, line := range strings.Split(q, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		verb, _, _ := strings.Cut(strings.ToUpper(line), " ")
		return verb == "INSERT" || verb == "UPDATE" || verb == "DELETE" || verb == "REPLACE"
	}
	return false
}

func (g guard) ExecContext(ctx context.Context, q string, a ...any) (sql.Result, error) {
	checkRead(ctx, q)
	g.n.Add(1)
	return g.db.ExecContext(ctx, q, a...)
}

func (g guard) PrepareContext(ctx context.Context, q string) (*sql.Stmt, error) {
	checkRead(ctx, q)
	g.n.Add(1)
	return g.db.PrepareContext(ctx, q)
}

func (g guard) QueryContext(ctx context.Context, q string, a ...any) (*sql.Rows, error) {
	checkRead(ctx, q)
	g.n.Add(1)
	return g.db.QueryContext(ctx, q, a...)
}

func (g guard) QueryRowContext(ctx context.Context, q string, a ...any) *sql.Row {
	checkRead(ctx, q)
	g.n.Add(1)
	return g.db.QueryRowContext(ctx, q, a...)
}

// Before is what Open does before it migrates a base an older deck left from its migration to the last: a copy of
// the base by backup, which writes it whole to a path.
type Before func(from, last int64, backup func(to string) error) error

// Sync is how a commit reaches the disk: SyncFull, deck's own base, waits for it; SyncOff, a test's throwaway base,
// does not, so a crash of the machine may lose its last commits.
type Sync int

const (
	SyncFull Sync = iota
	SyncOff
)

// Open opens the base at path and migrates it by its SQL migrations and the Go ones given, after before when there is
// something to migrate in a base of an older deck; a base a newer deck migrated it refuses.
func Open(path string, now func() time.Time, gos []*goose.Migration, sync Sync, before ...Before) (*Store, error) {
	if now == nil {
		now = Wall
	}
	if err := checkTopics(); err != nil {
		return nil, err
	}
	uri := "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)
	// A write takes the lock at BEGIN: a read before it in the same transaction cannot go stale and fail as busy.
	dsn := uri + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"
	if sync == SyncOff {
		dsn += "&_pragma=synchronous(OFF)"
	}
	base, err := sqlite.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	ch := &changes{}
	conn := sql.OpenDB(hooked{base, ch})
	conn.SetMaxOpenConns(1)
	dir, _ := fs.Sub(migrations, "migrations")
	up, err := goose.NewProvider(goose.DialectSQLite3, conn, dir, goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(gos...))
	if err != nil {
		return nil, err
	}
	if err := checkVersion(conn, up, path, before); err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := up.Up(context.Background()); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := ch.readColumns(conn); err != nil {
		return nil, err
	}
	// A reader keeps 16 MB of pages and maps up to 256 MB of the base; all four stay open, so their pages do too.
	reads, err := sql.Open("sqlite", uri+"?_pragma=query_only(1)&_pragma=busy_timeout(5000)&_pragma=cache_size(-16384)&_pragma=mmap_size(268435456)")
	if err != nil {
		return nil, err
	}
	reads.SetMaxOpenConns(readers)
	reads.SetMaxIdleConns(readers)
	n := &atomic.Int64{}
	return &Store{DB: conn, Q: db.New(guard{reads, n}), reads: reads, read: n, uri: uri, changes: ch, now: now}, nil
}

// checkVersion refuses a base of a newer deck and runs before ahead of the migrations of a base of an older one.
func checkVersion(conn *sql.DB, up *goose.Provider, path string, before []Before) error {
	var tables int
	if err := conn.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'`).Scan(&tables); err != nil || tables == 0 {
		return err
	}
	var from int64
	if err := conn.QueryRow(`SELECT COALESCE(max(version_id), 0) FROM goose_db_version`).Scan(&from); err != nil {
		return err
	}
	known := up.ListSources()
	last := known[len(known)-1].Version
	switch {
	case from > last:
		return fmt.Errorf("the base %s was migrated by a newer deck (migration %d; this deck knows up to %d): run that newer deck, "+
			"or restore the snapshot backups/update-<time>.tar.gz taken before it migrated the base (docs/install.md, \"Restoring a snapshot\")", path, from, last)
	case from == 0 || from == last:
		return nil
	}
	backup := func(to string) error {
		_, err := conn.Exec("VACUUM INTO ?", to)
		return err
	}
	for _, b := range before {
		if err := b(from, last, backup); err != nil {
			return fmt.Errorf("before the base is migrated: %w", err)
		}
	}
	return nil
}

// Reads are the statements read through Q since the base opened: what a read of deck costs the base.
func (s *Store) Reads() int64 { return s.read.Load() }

func (s *Store) Close() error { return cmp.Or(s.reads.Close(), s.DB.Close()) }

// Backup writes a copy of the base to path from a connection of its own, so writes go on meanwhile.
func (s *Store) Backup(ctx context.Context, path string) error {
	conn, err := sql.Open("sqlite", s.uri+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// Table is a table of the base, an index of it among them, with the bytes its pages take.
type Table struct {
	Name string
	Size int64
}

// Tables are the largest tables of the base, at most n, largest first, with the size of the whole base; it reads every
// page, so it is for a look once in a while.
func (s *Store) Tables(ctx context.Context, n int) ([]Table, int64, error) {
	rows, err := s.reads.QueryContext(ctx, `SELECT name, SUM(pgsize) AS size FROM dbstat GROUP BY name ORDER BY size DESC`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Table
	total := int64(0)
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.Name, &t.Size); err != nil {
			return nil, 0, err
		}
		total += t.Size
		if len(out) < n {
			out = append(out, t)
		}
	}
	return out, total, rows.Err()
}

// writer takes the connection that writes, waiting at most Wait: a transaction that waits longer is held by
// another, often one that called this through a context not of its own, and fails with its stack in the log.
func (s *Store) writer(ctx context.Context) (*sql.Conn, error) {
	wait := cmp.Or(s.Wait, 30*time.Second)
	wctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	conn, err := s.DB.Conn(wctx)
	if err != nil && ctx.Err() == nil && wctx.Err() != nil {
		slog.Error("store: a transaction waited too long for the base", "wait", wait, "stack", string(debug.Stack()))
		return nil, fmt.Errorf("store: a transaction waited %s for the base: another holds it, perhaps the one that called this with a context not of its own", wait)
	}
	return conn, err
}

// TxGet runs f in a transaction and returns what it gives.
func TxGet[T any](s *Store, ctx context.Context, f func(ctx context.Context, q *db.Queries) (T, error)) (T, error) {
	var out T
	err := s.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		var err error
		out, err = f(ctx, q)
		return err
	})
	return out, err
}

// writesKey carries what a call adds to the first transaction of its own that writes.
type writesKey struct{}

type writes struct {
	fn   func(ctx context.Context, q *db.Queries) error
	done atomic.Bool
}

// WithWrites is ctx whose first transaction that writes runs fn too, before it commits: what goes with a write of a
// call only when it writes.
func WithWrites(ctx context.Context, fn func(ctx context.Context, q *db.Queries) error) context.Context {
	return context.WithValue(ctx, writesKey{}, &writes{fn: fn})
}

// Tx runs f in one transaction and commits when it returns nil. Inside f, use only q and the ctx it gets.
func (s *Store) Tx(ctx context.Context, f func(ctx context.Context, q *db.Queries) error) error {
	check(ctx)
	conn, err := s.writer(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	in, end := txguard.Within(ctx)
	defer end()
	q := s.Q.WithTx(tx)
	err = f(in, q)
	w, _ := ctx.Value(writesKey{}).(*writes)
	ran := err == nil && w != nil && !w.done.Load() && s.changes.wrote()
	if ran {
		err = w.fn(in, q)
	}
	end()
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	ws, places := s.changes.open()
	cs := resolve(ctx, tx.QueryRowContext, ws, places)
	if err := tx.Commit(); err != nil {
		return err
	}
	if ran {
		w.done.Store(true)
	}
	// Writes of no transaction of deck's, such as a statement run on the base by hand, are found after their commit.
	cs = append(cs, resolve(ctx, s.reads.QueryRowContext, s.changes.take(), nil)...)
	conn.Close()
	if s.Changed == nil {
		return nil
	}
	for _, c := range cs {
		s.Changed(c)
	}
	return nil
}
