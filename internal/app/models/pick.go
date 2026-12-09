package models

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/provider/remote"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// For picks the provider a command starts on: the first of its assignment that fits and is up, else the suggestion of
// the manifest, else the main provider, else any that fits; an assignment none of which fits refuses the start.
func (s *Service) For(ctx context.Context, projectID int64, cmd *manifest.Command) (provider.Provider, error) {
	return s.Pick(ctx, projectID, cmd, "")
}

// Pick is For, or the named model of those For picks from, up or not: a start on a model that is down waits for it as
// For's does; a name that is not of them is refused with all of them (process.Router). spec: MST-033
func (s *Service) Pick(ctx context.Context, projectID int64, cmd *manifest.Command, named string) (provider.Provider, error) {
	ws, fits, assigned, err := s.fitting(ctx, projectID, cmd)
	if err != nil {
		return nil, err
	}
	if named == "" {
		return s.first(ctx, s.pool(ws), fits, assigned), nil
	}
	names := make([]string, 0, len(fits))
	for _, pv := range fits {
		if pv.Name() == named {
			return pv, nil
		}
		names = append(names, pv.Name())
	}
	return nil, registry.Invalid("model %q cannot run %s: it is not configured or does not fit it; the models that fit: %s",
		named, cmd.Name, strings.Join(names, ", "))
}

// first is the provider of fits a command starts on: the first, or of an assignment the first that is up, else its
// first.
func (s *Service) first(ctx context.Context, pl *pool, fits []provider.Provider, assigned bool) provider.Provider {
	for _, pv := range fits {
		if !assigned || pl.Up(ctx, pv.Name()) {
			return pv
		}
	}
	return fits[0]
}

// Chain is the assignment of a command (process.Router): the providers that fit it in order, each with whether a new
// start may pick it; empty when the owner assigned the command nothing.
func (s *Service) Chain(ctx context.Context, projectID int64, cmd *manifest.Command) []process.Candidate {
	ws, fits, assigned, err := s.fitting(ctx, projectID, cmd)
	if err != nil || !assigned {
		return nil
	}
	out, pl := make([]process.Candidate, 0, len(fits)), s.pool(ws)
	for _, pv := range fits {
		out = append(out, process.Candidate{Name: pv.Name(), Up: pl.Up(ctx, pv.Name())})
	}
	return out
}

// Able are the providers of a workspace that fit a command of project p, whether it is assigned to them or not.
func (s *Service) Able(ctx context.Context, p db.Project, cmd *manifest.Command) []string {
	out, _ := s.fitted(ctx, s.pool(p.WorkspaceID), p.ID, cmd)
	return out
}

// fitted are the names of the providers of a workspace that fit a command of a project, and why each that has what
// the command requires is left out, by its name.
func (s *Service) fitted(ctx context.Context, pl *pool, project int64, cmd *manifest.Command) (names []string, left []provider.Option) {
	all, _ := pl.All(ctx)
	names = []string{}
	for _, pv := range all {
		ok, why := s.fit(ctx, pl, project, cmd, pv)
		switch {
		case ok:
			names = append(names, pv.Name())
		case len(pv.Caps().Missing(cmd.Requires)) == 0:
			left = append(left, provider.Option{Value: pv.Name(), Label: why})
		}
	}
	return names, left
}

// fit is the one answer whether a model may do a command of a project: it has what the command requires, its
// module holds a subscription login it runs on and it takes the tools of a turn; why says what it lacks.
func (s *Service) fit(ctx context.Context, pl *pool, project int64, cmd *manifest.Command, pv provider.Provider) (bool, string) {
	if missing := pv.Caps().Missing(cmd.Requires); len(missing) > 0 {
		return false, fmt.Sprintf("%s lacks %s", pl.label(ctx, pv.Name(), same), strings.Join(missing, ", "))
	}
	if why := s.projectFit(ctx, pl, project, pv); why != "" {
		return false, why
	}
	po := pl.project(ctx, project)
	if most := pl.limit(ctx, pv.Name()); most > 0 && s.Tools != nil {
		if n := pl.tools(ctx, po.p, cmd) + turnTools(pv, cmd); int64(n) > most {
			return false, fmt.Sprintf("%s takes at most %d tools a request, and this work gives %d", pl.label(ctx, pv.Name(), same), most, n)
		}
	}
	return true, ""
}

// projectFit is why no work of a project may run on pv, by its module's login right; empty with no project.
func (s *Service) projectFit(ctx context.Context, pl *pool, project int64, pv provider.Provider) string {
	if project == 0 {
		return ""
	}
	po := pl.project(ctx, project)
	if po.gErr != nil {
		return po.gErr.Error()
	}
	return s.onLogin(ctx, pl, po, pv)
}

// onLogin is why the module of po may not run on the subscription login of pv, by manifest's check of the login
// right: it declares no login of its CLI, or the owner said no; empty when it may, or pv runs on none.
func (s *Service) onLogin(ctx context.Context, pl *pool, po projectOf, pv provider.Provider) string {
	sub, ok := pv.(provider.Subscribed)
	if !ok {
		return ""
	}
	login := sub.OnLogin()
	declared, denied := po.onLogin(pl.cli(ctx, login), login)
	on := fmt.Sprintf("%s runs on the subscription login %s", pl.label(ctx, pv.Name(), same), pl.label(ctx, login, same))
	if base, _, _ := provider.AtNode(pv.Name()); pv.Name() == login || base == login {
		on = fmt.Sprintf("%s is a subscription login", pl.label(ctx, pv.Name(), same))
	}
	switch {
	case !declared:
		return fmt.Sprintf("%s, which module %s does not declare: it declares login in rights with why, and the owner gives it", on, po.p.Name)
	case denied:
		return fmt.Sprintf("%s, which the owner said no to for module %s", on, po.p.Name)
	}
	return ""
}

// onLogin says whether the module of po declares login of the CLI cli, by manifest's check of the login right, and
// whether the owner said no to it.
func (po projectOf) onLogin(cli, login string) (declared, denied bool) {
	n, declared := po.m.LoginNeed(po.grants, cli, login)
	return declared, po.grants.Denies(n)
}

// same are the words of a line deck says to an agent and the owner alike, the agent's English.
func same(s string) string { return s }

// turnTools are the tools a turn on pv carries beside deck's commands: the permission tool of a provider that
// prompts with it, the question of the gateway, the result tool of a provider without output by schema, the agent's own.
func turnTools(pv provider.Provider, cmd *manifest.Command) int {
	n := 0
	if provider.Prompts(pv) {
		n++
	}
	if pv.QuestionTool() == provider.AskTool {
		n++
	}
	if len(cmd.Result) > 0 && !slices.Contains(pv.Caps(), provider.StructuredOutput) {
		n++
	}
	if t, ok := pv.(provider.Tooled); ok {
		n += t.OwnTools()
	}
	return n
}

// Fits are the providers a command may start on that are up: those of its assignment in order, else all that fit.
func (s *Service) Fits(ctx context.Context, projectID int64, cmd *manifest.Command) []string {
	ws, fits, _, err := s.fitting(ctx, projectID, cmd)
	if err != nil {
		return nil
	}
	var out []string
	pl := s.pool(ws)
	for _, pv := range fits {
		if pl.Up(ctx, pv.Name()) {
			out = append(out, pv.Name())
		}
	}
	return out
}

// fitting are the providers that run and fit a command, at least one: those of its assignment in order, else all
// with the suggestion of the manifest first; assigned says they come from an assignment.
func (s *Service) fitting(ctx context.Context, projectID int64, cmd *manifest.Command) (int64, []provider.Provider, bool, error) {
	p, err := s.St.Q.GetProject(ctx, projectID)
	if err != nil {
		return 0, nil, false, err
	}
	fits, assigned, err := s.candidates(ctx, s.pool(p.WorkspaceID), projectID, cmd)
	return p.WorkspaceID, fits, assigned, err
}

// candidates is fitting on what pl read of the workspace of the project: the choices where the folder of the command
// is, each that fit keeps; with none left the start is refused, as of a right when a login held one back.
func (s *Service) candidates(ctx context.Context, pl *pool, projectID int64, cmd *manifest.Command) ([]provider.Provider, bool, error) {
	po := pl.project(ctx, projectID)
	if po.err != nil {
		return nil, false, po.err
	}
	if po.gErr != nil {
		return nil, false, po.gErr
	}
	p := po.p
	names, err := pl.Assigned(ctx, p.ID, cmd.Name, RoleAgent)
	if err != nil {
		return nil, false, err
	}
	all, why, err := s.choices(ctx, pl, p, cmd, names)
	if err != nil {
		return nil, false, err
	}
	if all, err = s.atFolder(ctx, p, cmd, all); err != nil {
		return nil, false, err
	}
	var fits []provider.Provider
	login := false
	for _, pv := range all {
		ok, w := s.fit(ctx, pl, p.ID, cmd, pv)
		if ok {
			fits = append(fits, pv)
			continue
		}
		kind := len(pv.Caps().Missing(cmd.Requires)) == 0
		if kind || len(names) > 0 {
			why = append(why, w)
		}
		login = login || kind && s.onLogin(ctx, pl, po, pv) != ""
	}
	place := p.Name + "." + cmd.Name
	switch {
	case len(fits) > 0:
	case login:
		return nil, false, registry.Refuse("no model fits %s: %s", place, strings.Join(slices.Compact(why), "; "))
	case len(why) == 0:
		return nil, false, registry.Invalid("no provider fits %s, which requires %s; %s", place, strings.Join(cmd.Requires, ", "), s.change(ctx, pl, cmd.Requires))
	default:
		return nil, false, registry.Invalid("no model fits %s: %s; %s", place, strings.Join(why, "; "), s.change(ctx, pl, cmd.Requires))
	}
	if len(names) > 0 {
		return fits, true, nil
	}
	return fits, cmd.Provider == manifest.FreeProvider && s.Free(ctx, p.WorkspaceID, fits[0].Name()), nil
}

// atFolder are the providers of fits that run where the folder of an agent command is: on deck's machine, or each
// on the nodes that hold it, as claude-code@Mac.
func (s *Service) atFolder(ctx context.Context, p db.Project, cmd *manifest.Command, fits []provider.Provider) ([]provider.Provider, error) {
	if cmd.Executor.Folder.IsZero() || s.FolderNodes == nil {
		return fits, nil
	}
	nodes, deck, err := s.FolderNodes(ctx, p.ID, cmd.Executor.Folder)
	if err != nil {
		// A start says what is wrong with the folder itself.
		return fits, nil
	}
	var out []provider.Provider
	add := func(pv provider.Provider) {
		if !slices.ContainsFunc(out, func(o provider.Provider) bool { return o.Name() == pv.Name() }) {
			out = append(out, pv)
		}
	}
	for _, pv := range fits {
		if _, at, ok := provider.AtNode(pv.Name()); ok {
			if slices.Contains(nodes, at) {
				add(pv)
			}
			continue
		}
		if deck {
			add(pv)
		}
		for _, n := range nodes {
			if on, err := s.Providers.Provider(ctx, p.WorkspaceID, remote.Name(pv.Name(), n)); err == nil && len(on.Caps().Missing(cmd.Requires)) == 0 {
				add(on)
			}
		}
	}
	switch {
	case len(out) > 0:
	case len(nodes) == 0:
		return nil, registry.Invalid("deck: the folder of %s.%s is on deck's machine, where none of its models runs", p.Name, cmd.Name)
	default:
		return nil, registry.Invalid("deck: the folder of %s.%s is on node %s, where none of its models runs; the node runs an agent its owner allows with deck -join --allow, such as claude-code",
			p.Name, cmd.Name, strings.Join(nodes, ", "))
	}
	return out, nil
}

// choices are the providers that run for a command, in order: those of its assignment, with why each other one of it
// does not run, else all with the suggestion of the manifest first.
func (s *Service) choices(ctx context.Context, pl *pool, p db.Project, cmd *manifest.Command, names []string) ([]provider.Provider, []string, error) {
	place := p.Name + "." + cmd.Name
	if len(names) > 0 {
		var out []provider.Provider
		var why []string
		for _, name := range names {
			if off := pl.Off(ctx, name); off != "" {
				why = append(why, fmt.Sprintf("deck: %s is set to model %q, which is %s", place, name, map[string]string{health.Missing: "not installed on this machine", health.Off: "turned off in Settings → Models"}[off]))
				continue
			}
			pv, err := s.Providers.Provider(ctx, p.WorkspaceID, name)
			if err != nil {
				why = append(why, fmt.Sprintf("deck: %s is set to model %q, which does not run: %v", place, name, err))
				continue
			}
			out = append(out, pv)
		}
		return out, why, nil
	}
	all, err := pl.All(ctx)
	if err != nil {
		return nil, nil, err
	}
	if cmd.Provider == manifest.FreeProvider {
		var free, rest []provider.Provider
		for _, pv := range all {
			if s.Free(ctx, p.WorkspaceID, pv.Name()) {
				free = append(free, pv)
			} else {
				rest = append(rest, pv)
			}
		}
		return append(free, rest...), nil, nil
	}
	if i := slices.IndexFunc(all, func(pv provider.Provider) bool { return pv.Name() == cmd.Provider }); i > 0 {
		suggested := all[i]
		all = append([]provider.Provider{suggested}, slices.Delete(all, i, i+1)...)
	}
	return all, nil, nil
}

// change says where the owner changes the model of a command: the models of the workspace that have what it
// requires, or with none of them, that one is added.
func (s *Service) change(ctx context.Context, pl *pool, requires []string) string {
	all, _ := pl.All(ctx)
	var names []string
	for _, pv := range all {
		if len(pv.Caps().Missing(requires)) == 0 {
			names = append(names, pv.Name())
		}
	}
	if len(names) == 0 {
		return "add a model that has it in Settings → Models"
	}
	return "pick one that has it in the row of the command in the settings of the module: " + strings.Join(names, ", ")
}

const nodeAway = "its node %s is offline"

// why is one line of why the work does not go to the first of models, in words tr gives, and the model it is of: why
// the first one down up to using is not up; empty when the first does the work.
func (s *Service) why(ctx context.Context, pl *pool, models []string, using string, tr func(string) string) (down, line string) {
	for _, name := range models {
		said := pl.label(ctx, name, tr) + ": "
		if !pl.Exists(ctx, name) {
			return name, said + tr(noModel)
		}
		switch r := pl.Standing(ctx, name); {
		case r.Node != "":
			return name, said + fmt.Sprintf(tr(nodeAway), r.Node)
		case !r.Up && r.Why != "":
			return name, said + untrusted.Flat(tr(r.Why), 200)
		}
		if name == using {
			return "", ""
		}
	}
	return "", ""
}
