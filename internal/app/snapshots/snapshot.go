package snapshots

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"deck2/internal/events"
	"deck2/internal/health"
	"deck2/internal/home"
	"deck2/internal/registry"
	"deck2/internal/release"
	"deck2/internal/store"
	"deck2/internal/store/db"

	"github.com/google/uuid"
)

const (
	// snapshotsKept is how many snapshots of each kind stay in backups/.
	snapshotsKept = 7
	// workKept is how long the work folder of a finished agent process stays for rework.
	workKept = 7 * 24 * time.Hour
)

// Snapshot writes backups/deck-<time>.tar.gz with a copy of the base, files/, the model sessions deck keeps, the
// data folders of projects and the secrets and keys as they lie sealed, then keeps only the newest ones.
func (s *Service) Snapshot(ctx context.Context) (string, error) {
	return s.take(ctx, home.SnapshotDaily, 0)
}

// BeforeDelete is a snapshot before a project is deleted, kept in a turn of its own beside the daily ones: the base
// with the rows of the project, and only its stored files, data folder and sealed secrets.
func (s *Service) BeforeDelete(ctx context.Context, project int64) (string, error) {
	return s.take(ctx, home.SnapshotDelete, project)
}

// take writes a snapshot and says how it went in the health row snapshot: an error, the files it left out, or ok.
func (s *Service) take(ctx context.Context, kind string, project int64) (string, error) {
	path, left, err := s.write(ctx, kind, project)
	switch {
	case err != nil:
		if err := health.Write(ctx, s.St, health.Of{}, health.Snapshot, health.Error, fmt.Sprintf("the snapshot failed: %s", err)); err != nil {
			slog.Error("write health", "err", err)
		}
	case len(left.unread) > 0:
		if err := health.Write(ctx, s.St, health.Of{}, health.Snapshot, health.Warning, fmt.Sprintf("the snapshot left out %d files it could not read whole: %s",
			len(left.unread), strings.Join(left.unread[:min(len(left.unread), 5)], "; "))); err != nil {
			slog.Error("write health", "err", err)
		}
	case left.squeezed:
		text := fmt.Sprintf("the budget of snapshots, %d MB, keeps fewer than two daily snapshots; %s takes %d MB: move data out of deck",
			s.Budget>>20, filepath.Base(path), size(path)>>20)
		if left.over > 0 {
			text = fmt.Sprintf("%s, without %d MB of big files of data folders past %d MB", text, left.over>>20, s.Budget/2>>20)
		}
		if err := health.Write(ctx, s.St, health.Of{}, health.Snapshot, health.Warning, text); err != nil {
			slog.Error("write health", "err", err)
		}
	case left.over > 0:
		if err := health.Write(ctx, s.St, health.Of{}, health.Snapshot, health.OK, fmt.Sprintf("%s, without %d MB of big files of data folders past %d MB",
			filepath.Base(path), left.over>>20, s.Budget/2>>20)); err != nil {
			slog.Error("write health", "err", err)
		}
	default:
		if err := health.Write(ctx, s.St, health.Of{}, health.Snapshot, health.OK, filepath.Base(path)); err != nil {
			slog.Error("write health", "err", err)
		}
	}
	return path, err
}

// size is the size of the file at path, 0 when it cannot be read.
func size(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// write takes a snapshot of every project, or of one when project is not 0.
func (s *Service) write(ctx context.Context, kind string, project int64) (string, leftOut, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.Home.Backups()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", leftOut{}, err
	}
	stale, _ := filepath.Glob(filepath.Join(dir, ".*"))
	parts, _ := filepath.Glob(filepath.Join(dir, "*.part"))
	for _, p := range append(stale, parts...) {
		_ = os.RemoveAll(p)
	}
	id := uuid.NewString()
	copyDB := filepath.Join(dir, ".deck-"+id+".db")
	files := filepath.Join(dir, ".files-"+id)
	defer os.Remove(copyDB)
	defer os.RemoveAll(files)
	if err := s.hold(ctx, copyDB, files, project); err != nil {
		return "", leftOut{}, err
	}
	sealed, err := s.sealed(ctx, project)
	if err != nil {
		return "", leftOut{}, err
	}
	path, left, err := archive(s.Home, kind, s.St.Now(), id, copyDB, files, project, s.Budget/2, sealed...)
	if err != nil {
		return "", leftOut{}, err
	}
	left.squeezed = s.fit(dir, path)
	s.Emit(events.Event{Topic: events.Snapshots})
	return path, left, nil
}

// sealed are the folders of the secrets and keys a snapshot holds as they lie sealed: all, or those of the one project.
// spec: DATA-014
func (s *Service) sealed(ctx context.Context, project int64) ([]string, error) {
	if project == 0 {
		return []string{filepath.Dir(s.Home.Secrets(0)), filepath.Dir(s.Home.Keys(0))}, nil
	}
	p, err := s.St.Q.GetProject(ctx, project)
	if err != nil {
		return nil, err
	}
	return []string{filepath.Join(s.Home.Secrets(p.WorkspaceID), p.Name)}, nil
}

// BeforeUpdate keeps the base a start of deck migrates in backups/update-<time>.tar.gz; a start of the same deck
// again keeps the first one, but the tried start of an update put in place keeps its own and names it in the update.
func BeforeUpdate(h home.Layout, now func() time.Time) store.Before {
	return func(from, last int64, backup func(to string) error) error {
		p, pending := release.ReadPending(h.Update())
		pending = pending && p.Tried
		if b, err := os.ReadFile(h.UpdateKept()); err == nil && string(b) == fmt.Sprint(last) && !pending {
			return nil
		}
		if err := os.MkdirAll(h.Backups(), 0o700); err != nil {
			return err
		}
		id := uuid.NewString()
		copyDB := filepath.Join(h.Backups(), ".deck-"+id+".db")
		defer os.Remove(copyDB)
		if err := backup(copyDB); err != nil {
			return err
		}
		path, _, err := archive(h, home.SnapshotUpdate, now(), id, copyDB, "", -1, 0)
		if err != nil {
			return err
		}
		slog.Info("the base is kept before it is migrated", "from", from, "to", last, "snapshot", path)
		if pending {
			// The update's own snapshot, which its rollback puts back.
			p.Base = path
			if err := home.WriteFile(h.Update(), p.JSON()); err != nil {
				return err
			}
		}
		return home.WriteFile(h.UpdateKept(), []byte(fmt.Sprint(last)))
	}
}

// archive writes kind-<time>.tar.gz of the copy of the base, files and the folders whole to backups/ and keeps the
// newest of its kind but Plain; files "" and project -1 leave the base alone in it.
func archive(h home.Layout, kind string, at time.Time, id, copyDB, files string, project, budget int64, whole ...string) (string, leftOut, error) {
	dir := h.Backups()
	path := filepath.Join(dir, kind+"-"+at.UTC().Format(home.SnapshotLayout)+".tar.gz")
	part := path + "." + id + ".part"
	left, err := writeSnapshot(part, h, copyDB, files, project, budget, whole...)
	if err != nil {
		_ = os.Remove(part)
		return "", leftOut{}, err
	}
	if err := os.Rename(part, path); err != nil {
		return "", leftOut{}, err
	}
	if kind == Plain {
		return path, left, nil
	}
	old, _ := filepath.Glob(filepath.Join(dir, kind+"-*.tar.gz"))
	slices.Sort(old)
	for len(old) > snapshotsKept {
		_ = os.Remove(old[0])
		old = old[1:]
	}
	return path, left, nil
}

// Plain is the kind of a snapshot that holds the secrets and keys an older deck kept plain; deck never removes one.
const Plain = home.SnapshotPlain

// plainRow is the health row that names the snapshots of kind Plain until the owner deletes them.
const plainRow = health.Snapshot + ":plain"

// BeforeSeal keeps the base, the secrets and the keys as they lie in backups/secrets-<time>.tar.gz before deck seals them.
// spec: DATA-011, DDATA-012
func (s *Service) BeforeSeal(ctx context.Context) (string, error) {
	path, err := s.keepPlain(ctx)
	if err != nil {
		return "", err
	}
	// The tried start of an update names it in the update, whose rollback puts the plain secrets back.
	if p, ok := release.ReadPending(s.Home.Update()); ok && p.Tried && p.Plain == "" {
		p.Plain = path
		if err := home.WriteFile(s.Home.Update(), p.JSON()); err != nil {
			return "", err
		}
	}
	return path, s.Plain(ctx)
}

func (s *Service) keepPlain(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.Home.Backups()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	id := uuid.NewString()
	copyDB := filepath.Join(dir, ".deck-"+id+".db")
	defer os.Remove(copyDB)
	if err := s.St.Backup(ctx, copyDB); err != nil {
		return "", err
	}
	path, left, err := archive(s.Home, Plain, s.St.Now(), id, copyDB, "", -1, 0,
		filepath.Dir(s.Home.Secrets(0)), filepath.Dir(s.Home.Keys(0)))
	if err != nil {
		return "", err
	}
	if len(left.unread) > 0 {
		_ = os.Remove(path)
		return "", fmt.Errorf("the snapshot could not read whole: %s", strings.Join(left.unread, "; "))
	}
	s.Emit(events.Event{Topic: events.Snapshots})
	return path, nil
}

// Plain says in its health rows which snapshots hold plain secrets and which ~before folders of secrets an older
// deck left, for the owner to delete; none clears a row.
func (s *Service) Plain(ctx context.Context) error {
	if err := s.before(ctx); err != nil {
		return err
	}
	paths, _ := filepath.Glob(filepath.Join(s.Home.Backups(), Plain+"-*.tar.gz"))
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	slices.Sort(names)
	text := strings.Join(names, ", ")
	s.plainMu.Lock()
	defer s.plainMu.Unlock()
	if s.plainSaid != nil && *s.plainSaid == text {
		return nil
	}
	var err error
	if text == "" {
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return health.Clear(ctx, q, health.Of{}, plainRow) })
	} else {
		err = health.Write(ctx, s.St, health.Of{}, plainRow, health.Warning, fmt.Sprintf(
			"%s in %s hold the secrets and keys an older deck kept in plain text, kept to go back to it; once this deck runs well, delete them: rm %s (with Docker: docker compose exec deck rm and the same paths)",
			text, s.Home.Backups(), strings.Join(paths, " ")))
	}
	if err == nil {
		s.plainSaid = &text
	}
	return err
}

// beforeDir is the folder of a workspace's secrets a v0.2.0 deck moved aside when a manifest did not read.
const beforeDir = "~before"

// before names in its health row the secrets/<ws>/~before folders a v0.2.0 deck left; deck neither moves nor
// removes them. spec: OPS-014, DOPS-013
func (s *Service) before(ctx context.Context) error {
	paths, _ := filepath.Glob(filepath.Join(filepath.Dir(s.Home.Secrets(0)), "*", beforeDir))
	slices.Sort(paths)
	text := strings.Join(paths, " ")
	s.plainMu.Lock()
	defer s.plainMu.Unlock()
	if s.beforeSaid != nil && *s.beforeSaid == text {
		return nil
	}
	var err error
	if text == "" {
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return health.Clear(ctx, q, health.Of{}, health.SecretsBefore)
		})
	} else {
		err = health.Write(ctx, s.St, health.Of{}, health.SecretsBefore, health.Warning, fmt.Sprintf(
			"%s hold secrets a deck of v0.2.0 set aside when a manifest did not read; deck does not read them: give again the secrets a module asks for, then remove the folders by hand: rm -r %s (with Docker: docker compose exec deck rm -r and the same paths)",
			text, text))
	}
	if err == nil {
		s.beforeSaid = &text
	}
	return err
}

// hold copies the base and links the stored files into files while no file comes or goes, so the copy names
// only files the snapshot holds; the stored files never change, so the links are their copy.
func (s *Service) hold(ctx context.Context, copyDB, files string, project int64) error {
	defer s.Still()()
	if err := s.St.Backup(ctx, copyDB); err != nil {
		return err
	}
	if err := os.Mkdir(files, 0o700); err != nil {
		return err
	}
	stored, err := os.ReadDir(s.Home.Files())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var of map[string]bool
	if project != 0 {
		ids, err := s.St.Q.ListProjectFileIDs(ctx, project)
		if err != nil {
			return err
		}
		of = map[string]bool{}
		for _, id := range ids {
			of[fmt.Sprint(id)] = true
		}
	}
	for _, e := range stored {
		if e.Type().IsRegular() && (of == nil || of[e.Name()]) {
			if err := os.Link(filepath.Join(s.Home.Files(), e.Name()), filepath.Join(files, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// snapshot is a snapshot of the base and files in backups.
type snapshot struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	TakenAt string `json:"taken_at"`
	Path    string `json:"path"`
}

// list is the snapshots in dir, newest first by the time in their names.
func list(dir string) []snapshot {
	paths, _ := filepath.Glob(filepath.Join(dir, "*-*.tar.gz"))
	stamp := func(p string) string { _, t, _ := strings.Cut(filepath.Base(p), "-"); return t }
	slices.SortFunc(paths, func(a, b string) int { return strings.Compare(stamp(b), stamp(a)) })
	out := make([]snapshot, 0, len(paths))
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		at := ""
		if t, err := time.Parse(home.SnapshotLayout, strings.TrimSuffix(stamp(p), ".tar.gz")); err == nil {
			at = t.UTC().Format(time.RFC3339)
		}
		out = append(out, snapshot{Name: filepath.Base(p), Size: st.Size(), TakenAt: at, Path: p})
	}
	return out
}

// fit removes the oldest daily snapshots until all take at most the budget and says when fewer than two are left;
// kept, the one just taken, stays, as do those before a delete or an update, the one way back to what they hold.
func (s *Service) fit(dir, kept string) bool {
	snaps := list(dir)
	total, daily := int64(0), 0
	for _, sn := range snaps {
		total += sn.Size
		if strings.HasPrefix(sn.Name, home.SnapshotDaily+"-") {
			daily++
		}
	}
	removed := false
	for _, sn := range slices.Backward(snaps) {
		if total <= s.Budget {
			break
		}
		if sn.Path != kept && strings.HasPrefix(sn.Name, home.SnapshotDaily+"-") && os.Remove(sn.Path) == nil {
			total -= sn.Size
			daily--
			removed = true
		}
	}
	return removed && daily < 2
}

// leftOut is what a snapshot left out: files it could not read whole, and the bytes of data files past its budget.
type leftOut struct {
	unread []string
	over   int64
	// squeezed says the budget left fewer than two daily snapshots.
	squeezed bool
}

// writeSnapshot archives the base, the stored files, the folders whole and the data folders, or one project's, but for
// rebuilt folders and data past budget bytes; a file it cannot read whole is left out and named.
func writeSnapshot(path string, h home.Layout, copyDB, files string, project, budget int64, whole ...string) (leftOut, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return leftOut{}, err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	db, _ := filepath.Rel(string(h), h.DB())
	if _, err := addFile(tw, filepath.Dir(copyDB), filepath.Base(copyDB), filepath.ToSlash(db)); err != nil {
		return leftOut{}, err
	}
	stored, _ := filepath.Rel(string(h), h.Files())
	dirs := map[string]string{}
	if files != "" {
		dirs[files] = stored
	}
	for _, d := range whole {
		dirs[d], _ = filepath.Rel(string(h), d)
	}
	data, _ := filepath.Glob(filepath.Join(h.Projects(), "*", "data"))
	switch {
	case project < 0:
		data = nil
	case project != 0:
		data = []string{h.Data(project)}
	}
	for _, d := range data {
		dirs[d], _ = filepath.Rel(string(h), d)
	}
	var left leftOut
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if !os.IsNotExist(err) {
					left.unread = append(left.unread, fmt.Sprintf("%s: %v", p, err))
				}
				return nil
			}
			kept := dir == files || slices.Contains(whole, dir)
			if d.IsDir() && p != dir && !kept && home.Rebuilt(d.Name()) {
				return filepath.SkipDir
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if !kept {
				fi, err := d.Info()
				if err == nil && fi.Size() > budget {
					left.over += fi.Size()
					return nil
				}
				if err == nil {
					budget -= fi.Size()
				}
			}
			rel, _ := filepath.Rel(dir, p)
			name := filepath.ToSlash(filepath.Join(dirs[dir], rel))
			skip, err := addFile(tw, dir, rel, name)
			if skip != nil && !os.IsNotExist(skip) {
				left.unread = append(left.unread, fmt.Sprintf("%s: %v", name, skip))
			}
			return err
		})
		if err != nil {
			return leftOut{}, err
		}
	}
	if err := tw.Close(); err != nil {
		return leftOut{}, err
	}
	if err := gz.Close(); err != nil {
		return leftOut{}, err
	}
	return left, f.Close()
}

// addFile puts a file in the archive; one it cannot open, a link or no regular file, is skipped, one that shrinks
// while copied is padded with zeros and named. err is a failure of the archive itself.
func addFile(tw *tar.Writer, dir, rel, name string) (skip, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err, nil
	}
	defer root.Close()
	if err := home.Plain(root, rel); err != nil {
		return err, nil
	}
	src, err := home.OpenRegular(root, rel)
	if err != nil {
		return err, nil
	}
	defer src.Close()
	fi, err := src.Stat()
	if err != nil {
		return err, nil
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime(), Typeflag: tar.TypeReg}); err != nil {
		return nil, err
	}
	n, rerr := io.Copy(tw, io.LimitReader(src, fi.Size()))
	if n < fi.Size() {
		if _, err := io.CopyN(tw, zeros{}, fi.Size()-n); err != nil {
			return nil, err
		}
		return cmp.Or(rerr, errors.New("it changed while it was copied")), nil
	}
	return nil, nil
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func (s *Service) snapshotCreate(ctx context.Context, _ registry.Actor, _ struct{}) (any, error) {
	path, err := s.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"path": path}, nil
}
