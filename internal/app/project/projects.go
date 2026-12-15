package project

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/files"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
	"deck2/schemas"
)

// folderView is a folder of the owner a project works in.
type folderView struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type projectView struct {
	ID            int64                 `json:"id"`
	Name          string                `json:"name"`
	Status        string                `json:"status" enum:"enabled|draft"`
	Paused        bool                  `json:"paused"`
	PausedUntil   string                `json:"paused_until,omitempty"`
	Builtin       bool                  `json:"builtin"`
	Description   string                `json:"description"`
	Screens       []manifest.ScreenLink `json:"screens"`
	ManifestError string                `json:"manifest_error"`
	// Rights are what enabling a draft at Revision of its manifest grants, in deck's words of the catalog.
	Rights []string `json:"rights"`
	// Asks are what a draft sends in the owner's name, which asks them the first time once it is enabled.
	Asks []string `json:"asks"`
	// Models are what the manifest declares it spends money through: connections, models and @kinds.
	Models   []string     `json:"models"`
	Revision int64        `json:"revision"`
	Folders  []folderView `json:"folders"`
	// Icon and Title are the icon and the name the owner sees that its manifest gives; Title is the name without one.
	Icon  string `json:"icon,omitempty"`
	Title string `json:"title"`
	// Cover is the picture of its card in the theme in use.
	Cover *files.Cover `json:"cover,omitempty"`
	// Meta is one line of its state, folders and what enabling a draft grants, in the language asked for.
	Meta string `json:"meta"`
	// State is its state in one phrase, which a screen says in the owner's language. spec: SCR-025
	State string `json:"state" enum:"works|paused|waits for you|failed"`
	// Untrusted is what wrote text from outside deck into its data, which marks the turns that read it; empty when none.
	Untrusted string `json:"untrusted"`
	// Missing are the agents, models and folders it uses that no machine has; WaitsFor is the node, off now, that alone
	// has what it needs, empty when none. spec: OPS-015
	Missing  []string `json:"missing"`
	WaitsFor string   `json:"waits_for,omitempty"`
	// Secrets are the names of the secrets its manifest has the owner set. spec: SCR-025
	Secrets []string `json:"secrets"`
}

type projectsListIn struct {
	Project string `type:"project" opt:"" desc:"Only this project"`
	Lang    string `opt:"" desc:"Language of the titles and words, such as ru; English without one"`
}

func (s *Service) projectsList(ctx context.Context, act registry.Actor, in projectsListIn) ([]projectView, error) {
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	if in.Project != "" {
		ps = slices.DeleteFunc(ps, func(p db.Project) bool { return p.Name != in.Project })
	}
	ms, failed := docs.All(ctx, s.St.Q, ps)
	pics, _ := s.St.Q.ListWorkspacePictures(ctx, db.ListWorkspacePicturesParams{WorkspaceID: act.Workspace, Slot: files.CoverSlot})
	theme := s.Theme(ctx, act.Workspace)
	needs := s.attention(ctx, act)
	// A module whose last run failed fails, as Health says, though the owner read the failure.
	runs, err := s.St.Q.ListLastRunsFailed(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	if needs == nil {
		needs = map[string]string{}
	}
	for _, r := range runs {
		if needs[r.Project] != "ask" {
			needs[r.Project] = "error"
		}
	}
	// So does a module whose check fails now, read or not. spec: SCR-023, SCR-025
	failing, err := health.Failing(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	for name := range failing {
		if needs[name] != "ask" {
			needs[name] = "error"
		}
	}
	out := make([]projectView, 0, len(ps))
	for _, p := range ps {
		v := s.viewProject(ctx, p, ms[p.ID], failed[p.ID], registry.Lang(ctx))
		v.Cover = files.CoverOf(pics, p.ID, theme)
		v.State = s.state(p, v, needs[p.Name])
		out = append(out, v)
	}
	return out, nil
}

// attention is the first state of what needs the owner of each project, by deck.attention_get, the one home of it;
// none when the caller may not read it.
func (s *Service) attention(ctx context.Context, act registry.Actor) map[string]string {
	got, err := s.Gateway.Call(ctx, gateway.Call{Who: act, Command: registry.Deck("attention_get"), Input: json.RawMessage(`{}`), Inside: true})
	if err != nil {
		return nil
	}
	var view struct {
		Items []struct{ Project, State string }
	}
	if b, err := json.Marshal(got); err != nil || json.Unmarshal(b, &view) != nil {
		return nil
	}
	out := map[string]string{}
	for _, it := range view.Items {
		if out[it.Project] == "" {
			out[it.Project] = it.State
		}
	}
	return out
}

// state is a project's state in one phrase: failed when its manifest does not load, its runs or checks fail or no
// machine has what it needs; waits for you for a draft, an ask, a secret not set or a node off. spec: SCR-025
func (s *Service) state(p db.Project, v projectView, need string) string {
	switch {
	case v.ManifestError != "":
		return "failed"
	case v.Paused:
		return "paused"
	case v.Status == store.ProjectDraft || need == "ask" || v.WaitsFor != "" ||
		slices.ContainsFunc(v.Secrets, func(k string) bool { return !s.Secrets.Has(p.WorkspaceID, p.Name, k) }):
		return "waits for you"
	case need == "error" || len(v.Missing) > 0:
		return "failed"
	}
	return "works"
}

// viewProject is a project as the owner sees it, with its manifest when that loads.
func (s *Service) viewProject(ctx context.Context, p db.Project, m *manifest.Manifest, err error, lang string) projectView {
	v := projectView{ID: p.ID, Name: p.Name, Title: p.Name, Status: p.Status, Paused: p.Paused == 1, PausedUntil: p.PausedUntil, Builtin: p.Builtin == 1, Screens: []manifest.ScreenLink{},
		Rights: []string{}, Asks: []string{}, Models: []string{}, Secrets: []string{}, Untrusted: manifest.TrText(words.In(lang), p.Untrusted)}
	fs, _ := s.St.Q.ListProjectFolders(ctx, p.ID)
	v.Folders = make([]folderView, 0, len(fs))
	var setup error
	v.Missing, v.WaitsFor, setup = s.nodeNeed(ctx, p.WorkspaceID, p.ID, m, fs)
	for _, f := range fs {
		v.Folders = append(v.Folders, folderView{Name: f.Name, Path: f.Path})
	}
	if prompt, err := docs.CurrentText(ctx, s.St.Q, docs.ProjectScope(p), docs.KindPrompt, docs.PromptName); err == nil {
		v.Description = docs.Description(prompt)
	}
	ws := maps.Clone(words.In(lang))
	if err != nil {
		v.ManifestError = err.Error()
		v.Meta = s.meta(words.In(lang), v, setup)
		return v
	}
	if lang != "" {
		if ws == nil {
			ws = map[string]string{}
		}
		maps.Copy(ws, m.I18n[lang])
		v.Description = manifest.Tr(ws, v.Description)
	}
	v.Revision = m.Revision
	v.Title, v.Icon, v.Screens = manifest.Nav(p.Name, m, ws)
	if p.Status == store.ProjectDraft {
		for _, r := range s.Rights(p, m, nil, func(t string) string { return t }) {
			switch {
			case r.Right == manifest.Send:
				v.Asks = append(v.Asks, r.Subject)
			case r.Key:
				v.Asks = append(v.Asks, r.Says)
			default:
				v.Rights = append(v.Rights, r.Says)
			}
		}
	}
	v.Models = append(v.Models, m.Uses()...)
	v.Secrets = append(v.Secrets, m.Keys()...)
	v.Meta = s.meta(words.In(lang), v, setup)
	return v
}

// meta is the line of a project under its title in deck's words alone: its state, its network, its folders and what
// enabling a draft grants and asks, and why its scripts have no machine to run on (setup).
func (s *Service) meta(ws map[string]string, v projectView, setup error) string {
	say := func(phrase string, a ...any) string { return fmt.Sprintf(manifest.Tr(ws, phrase), a...) }
	parts := []string{manifest.Tr(ws, v.Status)}
	if v.Paused {
		parts[0] = say("%s, paused", parts[0])
	}
	if len(v.Folders) > 0 {
		names := make([]string, 0, len(v.Folders))
		for _, f := range v.Folders {
			names = append(names, f.Name)
		}
		parts = append(parts, say("folders: %s", strings.Join(names, ", ")))
	}
	if v.Status == store.ProjectDraft && len(v.Rights) > 0 {
		parts = append(parts, say("enabling grants: %s", strings.Join(v.Rights, "; ")))
	}
	if v.Status == store.ProjectDraft && len(v.Asks) > 0 {
		parts = append(parts, say("asks you the first time: %s", strings.Join(v.Asks, ", ")))
	}
	if v.WaitsFor != "" {
		parts = append(parts, say("waits for node %s", v.WaitsFor))
	}
	if len(v.Missing) > 0 {
		parts = append(parts, say("no node has: %s", strings.Join(v.Missing, ", ")))
	}
	if setup != nil {
		parts = append(parts, setup.Error())
	}
	if v.Untrusted != "" {
		parts = append(parts, manifest.Tr(ws, "its data holds text from outside"))
	}
	return strings.Join(parts, " · ")
}

// emptyManifest is a project with nothing in it yet.
const emptyManifest = `{"version": %d}`

type projectCreateIn struct {
	Name     string `desc:"Project name: lowercase letters, digits and '-'"`
	Manifest string `type:"json" opt:"" desc:"Manifest JSON; an empty project when omitted"`
	Prompt   string `type:"text" opt:"" desc:"Project md prompt"`
}

func (s *Service) projectCreate(ctx context.Context, act registry.Actor, in projectCreateIn) (any, error) {
	if strings.TrimSpace(in.Manifest) == "" {
		in.Manifest = fmt.Sprintf(emptyManifest, manifest.FormatVersion)
	}
	p, err := s.CreateProject(ctx, act, in.Name, []byte(in.Manifest), in.Prompt)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": p.ID, "name": p.Name}, nil
}

func (s *Service) projectsCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("projects_list", "List projects",
			"Lists projects with their description (the first line of the md prompt), screens, folders, what enabling a draft grants, what no node has and the node off it waits for.",
			registry.OwnerSide, s.projectsList).Brief("id", "name", "status").On(events.Projects, events.Folders, events.Documents, events.Files, events.Settings, events.Models, events.Health,
			events.Asks, events.Feed, events.Secrets).Follows(registry.Deck("attention_get")),
		registry.Def("project_create", "Create module",
			"Creates a project from its name, an md prompt and a manifest; without a manifest it is empty.",
			registry.OwnerSide, s.projectCreate).Brings(registry.FromDeck).Stays(),
	}
}

// CreateProject validates the manifest, stores it and the prompt as first revisions and registers triggers.
// The owner's project is enabled; anyone else's is a draft.
func (s *Service) CreateProject(ctx context.Context, act registry.Actor, name string, raw []byte, prompt string) (db.Project, error) {
	status := store.ProjectDraft
	if act.Kind == registry.Owner {
		status = store.ProjectEnabled
	}
	return s.createProject(ctx, act, name, raw, prompt, status, nil)
}

// createProject stores a new project; more stores further documents in the same transaction before the checks.
func (s *Service) createProject(ctx context.Context, act registry.Actor, name string, raw []byte, prompt, status string,
	more func(ctx context.Context, q *db.Queries, p db.Project) error) (db.Project, error) {
	if !schemas.ProjectName.MatchString(name) || name == registry.Builtin {
		return db.Project{}, registry.Invalid("project name %q must be lowercase letters, digits and '-', start with a letter, and not be %q", name, registry.Builtin)
	}
	pm, err := s.parseManifest(raw, false)
	if err != nil {
		return db.Project{}, err
	}
	var p db.Project
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if _, err := q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: name}); err == nil {
			return registry.Invalid("project %q already exists", name)
		}
		if err := checkData(ctx, q, db.Project{WorkspaceID: act.Workspace, Name: name}, pm.m); err != nil {
			return err
		}
		if err := s.checkToolFit(ctx, q, act.Workspace, 0, pm.m); err != nil {
			return err
		}
		if p, err = q.CreateProject(ctx, db.CreateProjectParams{WorkspaceID: act.Workspace, Name: name, Status: status}); err != nil {
			return err
		}
		ref := docs.Ref{Scope: docs.ProjectScope(p), Name: docs.ManifestName}
		if _, _, _, err := docs.Save(ctx, q, ref, docs.KindManifest, string(pm.text), act.Author(), "create project"); err != nil {
			return err
		}
		if status == store.ProjectEnabled {
			if err := s.GrantDeclared(ctx, q, act, p, pm.m); err != nil {
				return err
			}
		}
		if prompt != "" {
			ref.Name = docs.PromptName
			if _, _, _, err := docs.Save(ctx, q, ref, docs.KindPrompt, prompt, act.Author(), "create project"); err != nil {
				return err
			}
		}
		if more != nil {
			if err := more(ctx, q, p); err != nil {
				return err
			}
		}
		return s.Scheduler.Sync(ctx, q, p.ID, pm.m)
	})
	if err != nil {
		return db.Project{}, err
	}
	s.PrepareLater(p.ID)
	return p, nil
}
