// Package health lists the health of what deck runs or reaches in a workspace, worst first.
package health

import (
	"cmp"
	"context"
	"deck2/internal/events"
	"fmt"
	"slices"
	"strings"
	"sync"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

// healthRow is the health of something deck runs or reaches: a provider, a command, a tool, a server or a project.
type healthRow struct {
	Subject string `json:"subject"`
	// Project is the project the row is of, none for the machine and the workspace.
	Project string `json:"project,omitempty"`
	Status  string `json:"status" enum:"ok|warning|error|checking|paused|needs_login"`
	Error   string `json:"error"`
	// Text is the note of a row, such as the version found or a model's speed, or the details of a failure; Error holds
	// only a failure.
	Text    string `json:"text,omitempty"`
	Version string `json:"version"`
	// Verdict of a failed self-check: model when the model does not manage it, adapter when it broke.
	Verdict   string  `json:"verdict,omitempty"`
	Speed     float64 `json:"speed,omitempty"`
	UpdatedAt string  `json:"updated_at"`
	// Title is what the row checks in the owner's words: the title of a command or screen, else its name or kind.
	Title string `json:"title"`
	// SelfCheck marks a provider deck can check again.
	SelfCheck bool `json:"self_check"`
	// Seen marks a failing check the owner read since it last changed.
	Seen bool `json:"seen"`
	// Says is what a row not ok means for the owner, Hint what to do about it; Error and Text are its details.
	Says string `json:"says,omitempty"`
	Hint string `json:"hint,omitempty"`
	// Kind is what the row is of, the start of its subject: provider, model, command, trigger, secret, ….
	Kind kind `json:"kind"`
	// named is the name the owner gave the account the row names, read with the row.
	named string
}

// kind is the kind of a health row, one of health.Kinds.
type kind string

func (kind) Enum() []string { return health.Kinds }

// shownRow is a row of health with the work it stands for: the model of a command or its schedule, with Trigger its
// cron trigger; Places the work a model does, Fallbacks the work it stands in while another does it.
type healthView struct {
	healthRow
	Command string `json:"command,omitempty"`
	provider.Work
	Trigger   int64    `json:"trigger,omitempty"`
	Places    []string `json:"places,omitempty"`
	Fallbacks []string `json:"fallbacks,omitempty"`
}

// healthList shows what the machine runs, the providers, commands, tools and MCP servers of the actor's
// workspace, and a project whose manifest does not load; worst first.
type healthListIn struct {
	Project string `type:"project" opt:"" desc:"Only the commands, tools and servers of this project"`
	Machine bool   `opt:"" desc:"Only what the machine runs: providers, the disk, the sandbox, the runtime of scripts"`
	Lang    string `opt:"" desc:"Language of the prices of models and of the sentences of deck, such as ru; English without one"`
	// spec: CMD-033
	Problems bool `opt:"" desc:"Only the rows not ok"`
}

// shown is the health of the workspace with the model of each command and schedule and the work of each model.
func (s *Service) shown(ctx context.Context, act registry.Actor, in healthListIn) ([]healthView, error) {
	rows, err := s.list(ctx, act, in)
	if err != nil {
		return nil, err
	}
	vs, err := s.views(ctx, act, rows, true)
	if err != nil || in.Machine {
		return vs, err
	}
	failed, err := s.modulesFailing(ctx, act, in.Project, vs)
	return append(failed, vs...), err
}

// modulesFailing are the modules whose last run failed or whose check fails, by their titles, those of one project
// for project; read all closes the failures, not this. spec: SCR-031
func (s *Service) modulesFailing(ctx context.Context, act registry.Actor, project string, have []healthView) ([]healthView, error) {
	runs, err := s.St.Q.ListLastRunsFailed(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	ws, titles := words.In(registry.Lang(ctx)), docs.Titles(ctx, s.St.Q, act.Workspace)
	var out []healthView
	for _, r := range runs {
		broken := health.Manifest(r.Project)
		if project != "" && r.Project != project || slices.ContainsFunc(have, func(v healthView) bool { return v.Subject == broken }) {
			continue
		}
		title := titles(r.ProjectID)
		out = append(out, healthView{healthRow: healthRow{Subject: health.LastRun(r.Project), Project: r.Project, Status: health.Error,
			Error: manifest.Tr(ws, "Its last run failed"), Text: manifest.TrText(ws, r.Error), UpdatedAt: r.FinishedAt, Title: title,
			Kind: health.OfProject}})
	}
	// A module whose check fails fails now too, read or not. spec: SCR-023
	titled, at := docs.Titled(ctx, s.St.Q, act.Workspace), map[string]int{}
	for _, v := range have {
		broken := health.Manifest(v.Project)
		if v.Project == "" || v.Status != health.Error || v.Kind == health.OfProject ||
			slices.ContainsFunc(have, func(h healthView) bool { return h.Subject == broken && h.Project == v.Project }) {
			continue
		}
		i, ok := at[v.Project]
		if !ok {
			if slices.ContainsFunc(out, func(o healthView) bool { return o.Project == v.Project }) {
				continue
			}
			i, at[v.Project] = len(out), len(out)
			out = append(out, healthView{healthRow: healthRow{Subject: health.Checks(v.Project), Project: v.Project, Status: health.Error,
				UpdatedAt: v.UpdatedAt, Title: titled(0, v.Project), Kind: health.OfProject}})
		}
		c := &out[i]
		c.Error, c.Text = strings.TrimPrefix(c.Error+"; "+v.Says, "; "), strings.TrimPrefix(c.Text+"\n"+v.Error, "\n")
	}
	return out, nil
}

// views are rows with the model of each command and schedule and, when placed, the work of each model.
func (s *Service) views(ctx context.Context, act registry.Actor, rows []healthRow, placed bool) ([]healthView, error) {
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	ids, byName := map[string]int64{}, map[string]db.Project{}
	for _, p := range ps {
		ids[p.Name], byName[p.Name] = p.ID, p
	}
	ts, err := s.St.Q.ListWorkspaceTriggers(ctx, db.ListWorkspaceTriggersParams{WorkspaceID: act.Workspace})
	if err != nil {
		return nil, err
	}
	// The work of each command and model is read once a row needs it: both read the whole workspace.
	works := sync.OnceValue(func() func(int64, string) provider.Work { return s.Works(ctx, act.Workspace, registry.Lang(ctx)) })
	places := sync.OnceValue(func() map[string]provider.Placed { return s.Places(ctx, act.Workspace) })
	ws, named := words.In(registry.Lang(ctx)), settings.Named(ctx, s.St.Q, act.Workspace)
	titles := map[string]func(kind, name string) string{}
	out := make([]healthView, 0, len(rows))
	for _, r := range rows {
		r.Error, r.Text = manifest.TrText(ws, r.Error), manifest.TrText(ws, r.Text)
		if _, ok := titles[r.Project]; !ok {
			titles[r.Project] = s.titles(ctx, byName[r.Project], ws)
		}
		r.Title = titles[r.Project](string(r.Kind), health.Name(r.Subject))
		// spec: MDL-045
		if r.Kind == health.OfKey || r.Kind == health.OfConnection || r.Kind == health.OfProvider {
			r.Title = cmp.Or(r.named, r.Title)
		}
		if r.Title == "" {
			r.Title = manifest.Tr(ws, r.Subject)
		}
		if r.Status != health.OK {
			r.Says, r.Hint = named(ws, manifest.TrText(ws, health.Says(string(r.Kind), r.Subject, r.Title))), named(ws, manifest.TrText(ws, health.Hint(string(r.Kind))))
		}
		if r.Speed > 0 {
			speed := manifest.TrText(ws, fmt.Sprintf("the model answered at %.0f tokens/s", r.Speed))
			r.Text = strings.TrimPrefix(r.Text+"; "+speed, "; ")
		}
		v := healthView{healthRow: r}
		name := health.Name(r.Subject)
		switch {
		case r.Kind == health.OfCommand || r.Kind == health.OfTrigger:
			if id, ok := ids[r.Project]; ok {
				v.Command = strings.TrimPrefix(name, r.Project+".")
				v.Work = works()(id, v.Command)
				if i := slices.IndexFunc(ts, func(t db.Trigger) bool { return t.ProjectID == id && t.Command == v.Command && t.Kind == "cron" }); i >= 0 {
					v.Trigger = ts[i].ID
				}
			}
		case placed && (r.Kind == health.OfProvider || r.Kind == health.OfModel):
			v.Places, v.Fallbacks = places()[name].Now, places()[name].Fallback
		}
		out = append(out, v)
	}
	return out, nil
}

// titles names what a check of a project checks by the titles of its manifest, in the owner's language.
func (s *Service) titles(ctx context.Context, p db.Project, ws map[string]string) func(kind, name string) string {
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if p.ID == 0 || err != nil {
		return func(_, name string) string { return name }
	}
	mws := manifest.Words(ws, m, registry.Lang(ctx))
	return func(kind, name string) string {
		own := strings.TrimPrefix(name, p.Name+".")
		// A command's title by the words Command.Titled reads too (its Words are m.I18n), without a read of the registry.
		switch c, sc := m.Command(own), m.Screen(own); {
		case (kind == health.OfCommand || kind == health.OfTrigger) && c != nil:
			return cmp.Or(manifest.Tr(mws, c.Title), own)
		case kind == health.OfScreen && sc != nil:
			return cmp.Or(manifest.Tr(mws, sc.Title), own)
		}
		return own
	}
}

func (s *Service) list(ctx context.Context, act registry.Actor, in healthListIn) ([]healthRow, error) {
	hs, err := s.St.Q.ListHealth(ctx, store.ID(act.Workspace))
	if err != nil {
		return nil, err
	}
	pvs, err := s.Providers(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	mine, checked := map[string]bool{}, map[string]bool{}
	for _, pv := range pvs {
		_, checked[health.Provider(pv.Name())] = pv.(provider.SelfChecker)
		mine[health.Provider(pv.Name())] = true
	}
	models, err := s.St.Q.ListModels(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		mine[health.Provider(m.Model.Name)] = true
	}
	out := make([]healthRow, 0, len(hs))
	shown := func(project string) bool {
		return (in.Project == "" || project == in.Project) && (!in.Machine || project == "")
	}
	for _, hr := range hs {
		h := hr.Health
		if health.Kind(h.Subject) == health.OfProvider && !mine[h.Subject] || !shown(hr.Project) || in.Problems && h.Status == health.OK {
			continue
		}
		row := healthRow{Subject: h.Subject, Project: hr.Project, Status: h.Status, Error: h.Error, Version: h.Version,
			Verdict: h.Verdict, Speed: h.Speed, UpdatedAt: h.UpdatedAt, SelfCheck: checked[h.Subject], Seen: health.Seen(h), Kind: kind(health.Kind(h.Subject)), named: hr.Title}
		// The column error of an ok row holds its note; of a failing row, the failure and the details under it.
		if h.Status == health.OK {
			row.Text, row.Error = h.Error, ""
		} else {
			row.Error, row.Text = health.Details(h.Error)
		}
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(x, y healthRow) int {
		switch {
		case health.Worse(x.Status, y.Status):
			return -1
		case health.Worse(y.Status, x.Status):
			return 1
		}
		return 0
	})
	return out, nil
}

// Service lists health rows.
type Service struct {
	St *store.Store
	// Providers are the providers of a workspace.
	Providers func(ctx context.Context, workspace int64) ([]provider.Provider, error)
	// Secret reports whether a secret of a project is set.
	Secret func(workspace int64, project, name string) bool
	// Unassigned are the commands of a manifest no model takes, with what the owner does.
	Unassigned func(ctx context.Context, workspace, project int64, m *manifest.Manifest) map[string]string
	// NoSearch is what the owner does while no search is assigned, or "".
	NoSearch func(ctx context.Context, workspace int64) string
	// Missing are the names assignments hold that are no model of deck, with the places that name them.
	Missing func(ctx context.Context, workspace int64) map[string][]string
	// Works looks up the model that does the work of a command; Places the work each model does.
	Works  func(ctx context.Context, workspace int64, lang string) func(projectID int64, command string) provider.Work
	Places func(ctx context.Context, workspace int64) map[string]provider.Placed
	// Go runs work beside the calls unless deck stops.
	Go func(func(context.Context)) bool
	// Box is the status and text of the box of foreign programs: what to fix when deck cannot build one.
	Box func() (status, text string)
	// Image says deck runs from its container image, where 127.0.0.1 is the container itself.
	Image bool

	// deriving keeps one Derive at a time.
	deriving sync.Mutex
}

// Commands are the commands of health.
func (s *Service) Commands() []*registry.Command {
	return []*registry.Command{
		registry.Read("health_list", "Health",
			"Lists the health of providers and other dependencies with the last error, worst first.",
			registry.OwnerSide, s.shown).Brief("kind", "subject", "status").On(events.Health, events.Secrets, events.Projects, events.Models, events.Assignments, events.Triggers, events.Documents,
			events.Processes),
		registry.Def("health_mark_seen", "Mark a failing check read",
			"Marks a failing check read: it stops counting among the failing until its status or error changes.",
			registry.OwnerOnly, s.seen).Stays(),
	}
}

type healthMarkSeenIn struct {
	Subject string `desc:"Subject of a failing health row, such as tool:web.fetch"`
	Project string `type:"project" opt:"" desc:"Project of the row; none for the machine and the workspace"`
}

// seen marks a failing check read until its status or error changes.
func (s *Service) seen(ctx context.Context, act registry.Actor, in healthMarkSeenIn) (any, error) {
	var project int64
	if in.Project != "" {
		p, err := access.ByName(ctx, s.St.Q, act, in.Project)
		if err != nil {
			return nil, err
		}
		project = p.ID
	}
	n, err := store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		return q.SeeHealth(ctx, db.SeeHealthParams{Subject: in.Subject, WorkspaceID: store.ID(act.Workspace), ProjectID: store.ID(project), Now: store.Time(s.St.Now())})
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, registry.NotFound("no failing check %s", in.Subject)
	}
	return map[string]any{"ok": true}, nil
}

// FailingChecks are the failing checks of a project the owner has not read, of every project and the machine for "".
func (s *Service) FailingChecks(ctx context.Context, act registry.Actor, project string) ([]health.FailingCheck, error) {
	rows, err := s.list(ctx, act, healthListIn{Project: project, Problems: true})
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(r healthRow) bool { return r.Status != health.Error || r.Seen })
	vs, err := s.views(ctx, act, rows, false)
	var out []health.FailingCheck
	for _, v := range vs {
		out = append(out, health.FailingCheck{Subject: v.Subject, Title: v.Title, Kind: string(v.Kind), Project: v.Project, Error: v.Error,
			UpdatedAt: v.UpdatedAt, SelfCheck: v.SelfCheck, Role: v.Role, Command: v.Command, Model: v.Model, Choices: v.Choices,
			ChoiceGroups: v.ChoiceGroups, ChoiceLabels: labels(v.ChoiceOptions), Trigger: v.Trigger})
	}
	return out, err
}

// labels are the labels of options, in their order.
func labels(opts []provider.Option) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o.Label
	}
	return out
}
