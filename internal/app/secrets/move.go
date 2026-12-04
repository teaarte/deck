package secrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"deck2/internal/docs"
	"deck2/internal/home"
	"deck2/internal/store/db"
	"deck2/schemas"
)

// moved is the mark of a workspace whose secrets lie by module and whose keys of connections lie apart.
const moved = "secrets:moved"

// staged is the folder the secrets of a workspace wait in while they move; no project or secret has its name.
const staged = "~before"

// Move lays the old secrets of each workspace out once: a key of a connection to keys, a secret to each module that
// names it, one neither names to keys under its name or kept in ~before; while a manifest does not read, all wait.
func (s *Service) Move(ctx context.Context) error {
	spaces, err := s.St.Q.ListWorkspaces(ctx)
	if err != nil {
		return err
	}
	for _, ws := range spaces {
		if _, err := s.St.Q.GetMark(ctx, db.GetMarkParams{WorkspaceID: ws, Name: moved}); err == nil {
			continue
		}
		done, err := s.move(ctx, ws)
		if err != nil {
			return fmt.Errorf("deck: moving the secrets of workspace %d: %w", ws, err)
		}
		if !done {
			continue
		}
		if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return q.SetMark(ctx, db.SetMarkParams{WorkspaceID: ws, Name: moved, Value: "1"})
		}); err != nil {
			return err
		}
	}
	return nil
}

// move says whether it is done: not while a manifest does not read.
func (s *Service) move(ctx context.Context, ws int64) (bool, error) {
	dir := s.Home.Secrets(ws)
	wait := filepath.Join(dir, staged)
	es, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range es {
		if e.Type().IsRegular() {
			if err := os.MkdirAll(wait, 0o700); err != nil {
				return false, err
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return false, err
			}
			if err := home.WriteFile(filepath.Join(wait, e.Name()), b); err != nil {
				return false, err
			}
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return false, err
			}
		}
	}
	old, err := os.ReadDir(wait)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	to, unread, err := s.targets(ctx, ws)
	if err != nil {
		return false, err
	}
	for _, e := range old {
		name := e.Name()
		if len(to[name]) == 0 && !unread {
			if !schemas.ProjectName.MatchString(name) {
				slog.Warn("a secret no module names and no connection holds stays apart", "workspace", ws, "secret", name, "folder", wait)
				continue
			}
			to[name] = []string{filepath.Join(s.Home.Keys(ws), name)}
		}
		b, err := os.ReadFile(filepath.Join(wait, name))
		if err != nil {
			return false, err
		}
		for _, path := range to[name] {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return false, err
			}
			if _, err := os.Stat(path); err == nil {
				continue
			}
			if err := home.WriteFile(path, b); err != nil {
				return false, err
			}
		}
		if unread {
			continue
		}
		if err := os.Remove(filepath.Join(wait, name)); err != nil {
			return false, err
		}
	}
	if unread {
		return false, nil
	}
	if left, _ := os.ReadDir(wait); len(left) == 0 {
		return true, os.Remove(wait)
	}
	return true, nil
}

// sealedMark is the mark of a workspace whose secrets and keys lie sealed; its value names the snapshot of the plain ones.
const sealedMark = "secrets:sealed"

// Seal seals once per workspace the secrets and keys an older deck left plain, after keep holds them in a snapshot.
// spec: DATA-011, DDATA-012
func (s *Service) Seal(ctx context.Context, keep func(context.Context) (string, error)) error {
	if s.Sealer == nil {
		return nil
	}
	if err := s.match(); err != nil {
		return err
	}
	spaces, err := s.St.Q.ListWorkspaces(ctx)
	if err != nil {
		return err
	}
	plain := map[int64][]string{}
	var todo []int64
	found := false
	for _, ws := range spaces {
		if _, err := s.St.Q.GetMark(ctx, db.GetMarkParams{WorkspaceID: ws, Name: sealedMark}); err == nil {
			continue
		}
		paths, err := s.plain(ws)
		if err != nil {
			return fmt.Errorf("reading the secrets of workspace %d: %w", ws, err)
		}
		plain[ws], todo, found = paths, append(todo, ws), found || len(paths) > 0
	}
	snap := "none"
	if found {
		path, err := keep(ctx)
		if err != nil {
			return fmt.Errorf("keeping the plain secrets in a snapshot before they are sealed: %w", err)
		}
		snap = filepath.Base(path)
		slog.Info("the plain secrets are kept in a snapshot before they are sealed", "snapshot", path)
	}
	for _, ws := range todo {
		for _, path := range plain[ws] {
			if err := s.sealFile(path); err != nil {
				return fmt.Errorf("sealing a secret of workspace %d: %w", ws, err)
			}
		}
		if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return q.SetMark(ctx, db.SetMarkParams{WorkspaceID: ws, Name: sealedMark, Value: snap})
		}); err != nil {
			return err
		}
	}
	return nil
}

// match refuses secrets and keys sealed by another key than deck's, as a snapshot put back with another key lays them.
// spec: DATA-014
func (s *Service) match() error {
	for _, dir := range []string{filepath.Dir(s.Home.Secrets(0)), filepath.Dir(s.Home.Keys(0))} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			b, err := home.ReadIn(filepath.Dir(path), d.Name(), 1<<20)
			if err != nil {
				return err
			}
			rest, ok := bytes.CutPrefix(b, []byte(sealed))
			if id, _, _ := bytes.Cut(rest, []byte("\n")); ok && string(id) != s.Sealer.id {
				return fmt.Errorf("the key of secrets does not match: %s is sealed by the key %s, deck's key is %s; start deck with the key the secrets were sealed by",
					path, id, s.Sealer.id)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// plain are the files of secrets and keys of a workspace that lie plain.
func (s *Service) plain(ws int64) ([]string, error) {
	var out []string
	for _, dir := range []string{s.Home.Secrets(ws), s.Home.Keys(ws)} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			if temp, _ := filepath.Match(home.TempPattern, d.Name()); temp {
				return nil
			}
			b, err := home.ReadIn(filepath.Dir(path), d.Name(), 1<<20)
			if err != nil {
				return err
			}
			if !bytes.HasPrefix(b, []byte(sealed)) {
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// sealFile seals the plain file at path in place, whole or not at all.
func (s *Service) sealFile(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := home.ReadIn(filepath.Dir(path), filepath.Base(path), 1<<20)
	if err != nil || bytes.HasPrefix(b, []byte(sealed)) {
		return err
	}
	out, err := s.Sealer.seal(b)
	if err != nil {
		return err
	}
	return home.WriteFile(path, out)
}

// targets are where each old secret of a workspace goes: the key of a connection only to the keys of the connections
// that hold it, any other to each project that names it; unread says a manifest did not read, so the old files stay.
func (s *Service) targets(ctx context.Context, ws int64) (map[string][]string, bool, error) {
	to := map[string][]string{}
	conns, err := s.St.Q.ListConnections(ctx, ws)
	if err != nil {
		return nil, false, err
	}
	for _, c := range conns {
		if c.KeySecret != "" {
			to[c.KeySecret] = append(to[c.KeySecret], filepath.Join(s.Home.Keys(ws), c.Name))
		}
	}
	keys := map[string]bool{}
	for name := range to {
		keys[name] = true
	}
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, ws)
	if err != nil {
		return nil, false, err
	}
	unread := false
	for _, p := range ps {
		m, err := docs.Manifest(ctx, s.St.Q, p)
		if err != nil {
			slog.Warn("the manifest of a project does not read; the old secrets stay in ~before", "project", p.Name, "err", err)
			unread = true
			continue
		}
		for _, name := range m.Secrets() {
			if keys[name] {
				slog.Warn("a module names the key of a connection; the key stays the connection's", "project", p.Name, "secret", name)
				continue
			}
			path := filepath.Join(s.Home.Secrets(ws), p.Name, name)
			if !slices.Contains(to[name], path) {
				to[name] = append(to[name], path)
			}
		}
	}
	return to, unread, nil
}
