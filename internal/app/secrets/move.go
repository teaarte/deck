package secrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"

	"deck2/internal/home"
	"deck2/internal/store/db"
)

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
