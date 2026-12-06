// Package secrets keeps the secrets of the modules of a workspace, each module's apart, and the keys of its connections
// as files only deck reads; tools, servers and providers get a value when a call needs it, agents and scripts never.
package secrets

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/schemas"
)

// Service keeps the secrets and the keys of connections.
type Service struct {
	St *store.Store
	// Emit tells deck's observers of a change no write of the store tells.
	Emit func(events.Event)
	Home home.Layout
	// Sealer seals every secret and key deck writes and opens those it reads.
	Sealer *Key
	mu     sync.Mutex
}

// path is the file of a secret of a project; a name that is no secret's is refused.
func (s *Service) path(workspace int64, project, name string) (string, error) {
	if !schemas.ValidSecret(name) {
		return "", registry.Invalid("bad secret name %q", name)
	}
	if !schemas.ProjectName.MatchString(project) {
		return "", registry.Invalid("bad project name %q", project)
	}
	return filepath.Join(s.Home.Secrets(workspace), project, name), nil
}

// Read is the value of a secret of a project, read when a call needs it; a module reads only its own. A name
// <name>.<field> no secret has is the field of the JSON object the secret <name> holds.
func (s *Service) Read(workspace int64, project, name string) (string, error) {
	v, err := s.read(workspace, project, name)
	if !errors.Is(err, fs.ErrNotExist) {
		return v, err
	}
	if base, field, ok := manifest.SecretField(name); ok {
		if v, err := s.read(workspace, project, base); err == nil {
			f, err := manifest.FieldOf(v, field)
			if err != nil {
				return "", registry.Invalid("secret %q of %s: the secret %q is set, but %v; the owner sets it again", name, project, base, err)
			}
			return f, nil
		}
	}
	return "", registry.Invalid("secret %q of %s is not set; the owner sets it with deck.secret_set", name, project)
}

func (s *Service) read(workspace int64, project, name string) (string, error) {
	p, err := s.path(workspace, project, name)
	if err != nil {
		return "", err
	}
	b, err := s.readFile(p)
	return strings.TrimRight(string(b), "\r\n"), err
}

// readFile is the value a file of a secret or key holds, opened by the key.
func (s *Service) readFile(path string) ([]byte, error) {
	b, err := home.ReadIn(filepath.Dir(path), filepath.Base(path), 1<<20)
	if err != nil {
		return nil, err
	}
	return s.Sealer.open(b)
}

// writeFile keeps value in path sealed by the key, whole or not at all.
func (s *Service) writeFile(path, value string) error {
	b, err := s.Sealer.seal([]byte(value))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return home.WriteFile(path, b)
}

// Has reports whether a secret of a project is set, or the field of a secret Read takes for its name.
func (s *Service) Has(workspace int64, project, name string) bool {
	p, err := s.path(workspace, project, name)
	if err != nil {
		return false
	}
	if _, err = os.Stat(p); err == nil {
		return true
	}
	_, err = s.Read(workspace, project, name)
	return err == nil
}

// Swap writes a secret only while it still holds old, the value deck read before; an unset secret holds "".
func (s *Service) Swap(workspace int64, project, name, old, value string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.path(workspace, project, name)
	if err != nil {
		return false, err
	}
	b, err := s.readFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if strings.TrimRight(string(b), "\r\n") != strings.TrimRight(old, "\r\n") {
		return false, nil
	}
	return true, s.write(workspace, p, value)
}

// Write stores a secret of a project as a file only deck reads, in one rename, apart from a Swap of it.
func (s *Service) Write(workspace int64, project, name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.path(workspace, project, name)
	if err != nil {
		return err
	}
	return s.write(workspace, p, value)
}

func (s *Service) write(workspace int64, path, value string) error {
	err := s.writeFile(path, value)
	if err == nil {
		s.Emit(events.Event{Workspace: workspace, Topic: events.Secrets})
	}
	return err
}

// Drop deletes every secret of a project, as the project is deleted.
func (s *Service) Drop(workspace int64, project string) error {
	if !schemas.ProjectName.MatchString(project) {
		return registry.Invalid("bad project name %q", project)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.RemoveAll(filepath.Join(s.Home.Secrets(workspace), project))
}

// Key is the API key of a connection, "" when it has none.
func (s *Service) Key(workspace int64, connection string) string {
	if !schemas.ProjectName.MatchString(connection) {
		return ""
	}
	b, err := s.readFile(filepath.Join(s.Home.Keys(workspace), connection))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("the key of a connection does not open", "connection", connection, "err", err)
	}
	return strings.TrimSpace(string(b))
}

// WriteKey keeps the API key of a connection; it outlives the connection, for one made again by its name.
func (s *Service) WriteKey(workspace int64, connection, key string) error {
	if !schemas.ProjectName.MatchString(connection) {
		return registry.Invalid("bad connection name %q", connection)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeFile(filepath.Join(s.Home.Keys(workspace), connection), key)
}

type secretSetIn struct {
	Project string `type:"project" desc:"The module whose tools and servers use the secret"`
	Name    string `desc:"Secret name, as in $secret.<name>"`
	Value   string `type:"secret" desc:"Secret value; it is never shown again"`
}

// secretSet writes a secret of a module in a file readable only by deck; the value never comes back out.
func (s *Service) secretSet(ctx context.Context, act registry.Actor, in secretSetIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	if !schemas.ValidSecret(in.Name) {
		return nil, registry.Invalid("a secret name is letters, digits, '.', '_' and '-'")
	}
	if err := s.Write(act.Workspace, p.Name, in.Name, in.Value); err != nil {
		return nil, err
	}
	return map[string]any{"project": p.Name, "name": in.Name}, nil
}

type secretDeleteIn struct {
	Project string `type:"project" desc:"The module of the secret"`
	Name    string `desc:"Secret name"`
}

// secretDelete removes a stored secret; the tools that name it fail until it is set again.
func (s *Service) secretDelete(ctx context.Context, act registry.Actor, in secretDeleteIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	path, err := s.path(act.Workspace, p.Name, in.Name)
	if err != nil {
		return nil, registry.Invalid("no secret %q the owner can delete", in.Name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err = os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, registry.NotFound("no secret %q of %s", in.Name, p.Name)
	}
	if err != nil {
		return nil, err
	}
	s.Emit(events.Event{Workspace: act.Workspace, Topic: events.Secrets})
	return map[string]any{"deleted": in.Name}, nil
}

// secretView is a secret of a module by name: whether it is set, whether its manifest names it, when it changed; its
// value never leaves deck.
type secretView struct {
	Project   string `json:"project"`
	Name      string `json:"name"`
	Set       bool   `json:"set"`
	Named     bool   `json:"named"`
	ChangedAt string `json:"changed_at,omitempty"`
}

type secretsListIn struct {
	Project string `type:"project" opt:"" desc:"The module whose tools and servers use the secrets; without it every module's"`
}

// secretsList are the secrets of a module, or of every module of the workspace: those its manifest names and those set
// that it does not name (yet).
func (s *Service) secretsList(ctx context.Context, act registry.Actor, in secretsListIn) ([]secretView, error) {
	if in.Project != "" {
		p, err := access.Project(ctx, s.St.Q, act, in.Project)
		if err != nil {
			return nil, err
		}
		m, err := docs.Manifest(ctx, s.St.Q, p)
		if err != nil {
			return nil, err
		}
		return s.listed(act.Workspace, p.Name, m.Secrets()), nil
	}
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	out := []secretView{}
	for _, p := range ps {
		var named []string
		if m, err := docs.Manifest(ctx, s.St.Q, p); err == nil {
			named = m.Secrets()
		}
		out = append(out, s.listed(act.Workspace, p.Name, named)...)
	}
	return out, nil
}

// listed are the secrets named of a project, each with whether it is set, then those set it does not name.
func (s *Service) listed(workspace int64, project string, named []string) []secretView {
	changed := map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(s.Home.Secrets(workspace), project))
	for _, e := range entries {
		if temp, _ := filepath.Match(home.TempPattern, e.Name()); temp {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && schemas.ValidSecret(e.Name()) {
			changed[e.Name()] = info.ModTime().UTC().Format(time.RFC3339)
		}
	}
	out := []secretView{}
	held := map[string]bool{}
	for _, n := range named {
		at, set := changed[n]
		if base, _, ok := manifest.SecretField(n); ok && !set {
			at, set = changed[base]
			held[base] = set
		}
		out = append(out, secretView{Project: project, Name: n, Set: set, Named: true, ChangedAt: at})
	}
	for _, n := range slices.Sorted(maps.Keys(changed)) {
		if !slices.Contains(named, n) && !held[n] {
			out = append(out, secretView{Project: project, Name: n, Set: true, ChangedAt: changed[n]})
		}
	}
	return out
}

// Commands are the commands of secrets.
func (s *Service) Commands() []*registry.Command {
	return []*registry.Command{
		registry.Def("secret_set", "Set a secret",
			"Stores a secret of a module for its tools (a header, or the whole URL of a private link) as a file only deck reads; no other module reads it.",
			registry.OwnerOnly, s.secretSet).Stays(),
		registry.Def("secret_delete", "Delete secret",
			"Deletes a stored secret of a module; the tools that name it fail until it is set again.",
			registry.OwnerOnly, s.secretDelete).Stays(),
		registry.Read("secrets_list", "Secrets",
			"Lists the secrets of a module, or of every module: those its manifest names and whether each is set, and those set it does not name; never their values.",
			registry.OwnerSide, s.secretsList).Brief("name", "project", "set").Brings(registry.FromDeck).On(events.Secrets).NoTokens(),
	}
}
