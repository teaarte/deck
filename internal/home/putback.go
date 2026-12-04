package home

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SnapshotPlain is the kind of a snapshot that holds the secrets and keys an older deck kept plain, taken before
// deck seals them.
const SnapshotPlain = "secrets"

// PutBack puts the base of the snapshot at path in place of deck's base, its journal files gone, with deck stopped,
// and the secrets sealed since it back plain (unseal); the next start that migrates it takes a snapshot again.
func (l Layout) PutBack(path string) error {
	if err := l.unseal(path); err != nil {
		return fmt.Errorf("the plain secrets before the update: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s holds no state/deck.db", path)
		}
		if err != nil {
			return err
		}
		if h.Name == "state/deck.db" && h.Typeflag == tar.TypeReg {
			break
		}
	}
	t, err := Create(l.State())
	if err != nil {
		return err
	}
	defer t.Drop()
	if _, err := io.Copy(t, tr); err != nil {
		return err
	}
	if err := t.Sync(); err != nil {
		return err
	}
	for _, f := range []string{l.DB() + "-wal", l.DB() + "-shm", l.UpdateKept()} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := t.Keep(l.DB()); err != nil {
		return err
	}
	// The base is in place on disk before the update that names its snapshot goes.
	dir, err := os.Open(l.State())
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// stamp is the time in the name of a snapshot, <kind>-<time>.tar.gz.
func stamp(path string) string {
	_, t, _ := strings.Cut(filepath.Base(path), "-")
	return strings.TrimSuffix(t, ".tar.gz")
}

// unseal writes the secrets and keys of the first snapshot of kind SnapshotPlain taken since the base at path back in
// place; none taken since leaves them as they lie.
func (l Layout) unseal(base string) error {
	plain, _ := filepath.Glob(filepath.Join(l.Backups(), SnapshotPlain+"-*.tar.gz"))
	plain = slices.DeleteFunc(plain, func(p string) bool { return stamp(p) < stamp(base) })
	if len(plain) == 0 {
		return nil
	}
	slices.SortFunc(plain, func(a, b string) int { return strings.Compare(stamp(a), stamp(b)) })
	f, err := os.Open(plain[0])
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	dirs := []string{filepath.Dir(l.Secrets(0)), filepath.Dir(l.Keys(0))}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		to := filepath.Join(string(l), filepath.FromSlash(h.Name))
		if h.Typeflag != tar.TypeReg || !slices.ContainsFunc(dirs, func(d string) bool { return to != d && Within(d, to) }) {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, 1<<20))
		if err != nil {
			return err
		}
		if err := WriteFile(to, b); err != nil {
			return err
		}
	}
}
