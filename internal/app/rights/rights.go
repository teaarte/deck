package rights

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/egress"
	"deck2/internal/events"
	"deck2/internal/files"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/tools"
	"deck2/internal/upgrade"
	"deck2/internal/words"
)

// uses are when the modules of a workspace last used each right on each subject: the journal, the logins of their
// turns and their paid model calls; a subject of the network covers the hosts it reached as egress does.
func uses(ctx context.Context, q *db.Queries, workspace int64) (Used, error) {
	rs, err := q.ListWorkspaceUses(ctx, workspace)
	if err != nil {
		return nil, err
	}
	others, err := q.ListWorkspaceOtherUses(ctx, workspace)
	if err != nil {
		return nil, err
	}
	return func(project int64, right, subject string) string {
		last := ""
		for _, r := range rs {
			if r.ProjectID.Int64 == project && r.Need == right && (r.Subject == subject || right == manifest.Network && egress.Covers(subject, r.Subject)) {
				last = max(last, r.UsedAt)
			}
		}
		for _, r := range others {
			if r.ProjectID == project && r.Need == right && (r.Subject == subject || right == manifest.Money) {
				last = max(last, r.UsedAt)
			}
		}
		return last
	}, nil
}

type rightsListIn struct {
	Project string `type:"project" opt:"" desc:"Project name; every module of the workspace when left out"`
	Lang    string `opt:"" desc:"Language of the words, such as ru; English without one"`
}

// rightsList is what each module declares it may ask for and the owner's answers, the like rights of a module folded
// into one row with the presses of its answers.
func (s *Service) rightsList(ctx context.Context, act registry.Actor, in rightsListIn) ([]RightRow, error) {
	var ps []db.Project
	if in.Project != "" || act.Confined() {
		p, err := access.Project(ctx, s.St.Q, act, in.Project)
		if err != nil {
			return nil, err
		}
		ps = []db.Project{p}
	} else {
		all, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
		if err != nil {
			return nil, err
		}
		ps = all
	}
	ws := words.In(registry.Lang(ctx))
	tr := func(t string) string { return manifest.Tr(ws, t) }
	usedAt, err := uses(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	paid, err := s.paid(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	now := s.St.Now()
	out := []RightRow{}
	for _, p := range ps {
		m, err := docs.Manifest(ctx, s.St.Q, p)
		if err != nil {
			if in.Project != "" {
				return nil, registry.Invalid("the manifest of %s does not load: %v", p.Name, err)
			}
			continue
		}
		gs, err := s.St.Q.ListGrants(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		rows := RightRows(p, m, gs, tr, usedAt)
		// spec: GATE-019, DGATE-012
		rows = slices.DeleteFunc(rows, func(r RightRow) bool { return r.Right == manifest.Money && !paid(r.Subject) })
		desc := s.description(ctx, p, m)
		for i, r := range rows {
			if upgrade.Traced(r.Why) {
				rows[i].Why = desc
			}
			switch {
			case r.Right == manifest.Data && !slices.Contains(m.Services(), r.Subject) && !r.posts:
				rows[i].shown = s.dataName(ctx, p.WorkspaceID, tr, r.Subject)
			case r.Right == manifest.Send:
				rows[i].shown = s.commandTitle(ctx, p, r.Subject)
			}
		}
		rows = Fold(p, rows, tr)
		for i, r := range rows {
			rows[i].presses(tr)
			rows[i].id, rows[i].icon = p.ID, m.Icon
			if last := max(r.Used, r.At); last != "" {
				if t, err := store.ParseTime(last); err == nil {
					rows[i].UnusedDays = max(0, int(now.Sub(t).Hours()/24))
				}
			}
		}
		if p.Untrusted != "" {
			rows = append(rows, trustRow(p, m, tr))
		}
		title := s.title(ctx, p, m)
		for i := range rows {
			rows[i].Module = title
		}
		out = append(out, rows...)
	}
	return out, nil
}

// trustRow is the data row of a module whose own data holds text from outside, which the owner trusts by its button
// once checked: deck says in words what the mark does.
func trustRow(p db.Project, m *manifest.Manifest, tr func(string) string) RightRow {
	return RightRow{Project: p.Name, Module: cmp.Or(m.Title, p.Name), Title: RightGroup(tr, manifest.Data), Right: manifest.Data,
		Subject: p.Name, Says: tr("its data holds text from outside"), Icon: "database", State: tr("from outside"),
		Why:     tr("A turn that reads it is marked: it asks you before it goes out of deck. Trust the data once you checked it, and its turns are no longer marked."),
		Actions: []*manifest.Press{{Verb: "trust", Confirm: true, Command: registry.Deck("project_trust"), Params: map[string]any{"project": p.Name}}}}
}

// commandTitle is a command a right of send names, by its title in the owner's words, the name when deck has none.
func (s *Service) commandTitle(ctx context.Context, p db.Project, name string) string {
	if s.Registry == nil {
		return name
	}
	full := name
	if !strings.Contains(name, ".") {
		full = p.Name + "." + name
	}
	if c, err := s.Registry.Lookup(ctx, p.WorkspaceID, full); err == nil {
		return cmp.Or(c.Titled(registry.Lang(ctx)), name)
	}
	return name
}

// paid says a subject of money may cost: free only for a local connection, or one whose models, or the model, are
// all free or local; a role or a subject deck has no model of may cost.
func (s *Service) paid(ctx context.Context, workspace int64) (func(subject string) bool, error) {
	ms, err := s.St.Q.ListModels(ctx, workspace)
	if err != nil {
		return nil, err
	}
	return func(subject string) bool {
		some := false
		for _, r := range ms {
			if r.Connection.Name != subject && r.Model.Name != subject {
				continue
			}
			if r.Connection.Name == subject && r.Connection.Local != 0 {
				return false
			}
			if r.Connection.Local == 0 && r.Model.Free == 0 {
				return true
			}
			some = true
		}
		if !some {
			c, err := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: workspace, Name: subject})
			return err != nil || c.Local == 0
		}
		return false
	}, nil
}

// description is the first line of the prompt of p in the language of the call: the why of a right whose why is
// what format 17 wrote.
func (s *Service) description(ctx context.Context, p db.Project, m *manifest.Manifest) string {
	prompt, err := docs.CurrentText(ctx, s.St.Q, docs.ProjectScope(p), docs.KindPrompt, docs.PromptName)
	if err != nil {
		return ""
	}
	d := docs.Description(prompt)
	if t, ok := m.I18n[registry.Lang(ctx)][d]; ok {
		return t
	}
	return d
}

// title names a module by its title in the owner's words, its name when it has none; deck's own is Deki. spec: SCR-034
func (s *Service) title(ctx context.Context, p db.Project, m *manifest.Manifest) string {
	lang := registry.Lang(ctx)
	if p.Builtin == 1 {
		return settings.MascotName(ctx, s.St.Q, p.WorkspaceID, lang)
	}
	t, _, _ := manifest.Nav(p.Name, m, manifest.Words(words.In(lang), m, lang))
	return t
}

// dataName is a subject of data by the module and the collection, document or records it names, not the pattern.
func (s *Service) dataName(ctx context.Context, workspace int64, tr func(string) string, subject string) string {
	name, rest, of := subject, "", ""
	if i := strings.IndexAny(subject, ".:/"); i > 0 {
		name, of, rest = subject[:i], subject[i:i+1], subject[i+1:]
	}
	title := tr("All modules")
	if name != "*" {
		title = name
		if p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: workspace, Name: name}); err == nil {
			if m, err := docs.Manifest(ctx, s.St.Q, p); err == nil {
				title = s.title(ctx, p, m)
			}
		}
	}
	switch {
	case rest == "":
		return title
	case of == ":":
		rest = tr(cmp.Or(map[string]string{"models": "Models", "runs": "Runs"}[rest], rest))
	}
	return title + " · " + rest
}

type rightSetIn struct {
	Project  string   `type:"project" desc:"Project name"`
	Right    string   `desc:"The right of the catalog"`
	Who      string   `opt:"" desc:"Of network: programs, the default, or agent" enum:"programs|agent|"`
	Subject  string   `desc:"What the right is on, as the module declares it: a host, a project, a command, a folder"`
	Subjects []string `opt:"" desc:"The subjects of a row of rights_list, answered alike with subject"`
	Answer   string   `desc:"always: the module uses it without asking; no: it does not, and does not ask; revoke: forget the answer, so it asks again" enum:"always|no|revoke"`
	Marked   string   `opt:"" desc:"Of the master's network with always: yes, it also reads pages after a turn read text from outside; no, it asks for each such page" enum:"yes|no|"`
}

// needs are the needs a call of right_set answers: one a subject, those of its row with it.
func (in rightSetIn) needs() ([]registry.Need, error) {
	subjects := []string{strings.TrimSpace(in.Subject)}
	for _, h := range in.Subjects {
		if h = strings.TrimSpace(h); !slices.Contains(subjects, h) {
			subjects = append(subjects, h)
		}
	}
	out := make([]registry.Need, 0, len(subjects))
	for _, sub := range subjects {
		out = append(out, registry.Need{Right: in.Right, Who: manifest.WhomOf(in.Right, in.Who), Subject: sub})
	}
	return out, nil
}

// rightSet keeps the owner's answer to a right of a module on each subject: always or no for one its manifest
// declares or that the owner answered before, revoke for any answer.
func (s *Service) rightSet(ctx context.Context, act registry.Actor, in rightSetIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	ns, err := in.needs()
	if err != nil {
		return nil, err
	}
	// spec: GATE-018, DGATE-011
	if in.Marked != "" && (p.Builtin != 1 || in.Right != manifest.Network || in.Answer != manifest.Always) {
		return nil, registry.Invalid("marked is of the master's network with the answer always alone")
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return nil, registry.Invalid("the manifest of %s does not load: %v", p.Name, err)
	}
	gs, err := s.St.Q.ListGrants(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	var todo []registry.Need
	for _, n := range ns {
		answered := slices.ContainsFunc(gs, func(g db.RightGrant) bool { return g.Name == n.Right && g.Who == n.Who && g.Subject == n.Subject })
		declared := slices.ContainsFunc(m.Rights, func(d manifest.Declared) bool {
			return d.Right == n.Right && d.Whom() == n.Who && slices.Contains(d.What, n.Subject)
		})
		switch {
		case in.Answer == "revoke" && !answered:
			continue
		case in.Answer != "revoke" && !declared && !answered:
			return nil, registry.Invalid("%s does not declare the right %s on %s; a module asks only for what its manifest declares", p.Name, n.Right, n.Subject)
		}
		n.Print = cmp.Or(m.PrintOf(n), s.printOf(ctx, p, n))
		todo = append(todo, n)
	}
	if len(todo) == 0 {
		return kept{OK: true, Unchanged: true}, nil
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		for _, n := range todo {
			if in.Answer == "revoke" {
				if _, err := q.DeleteGrant(ctx, db.DeleteGrantParams{ProjectID: p.ID, Name: n.Right, Who: n.Who, Subject: n.Subject}); err != nil {
					return err
				}
				continue
			}
			if err := docs.Grant(ctx, q, act, p.ID, n, in.Answer, nil, s.St.Now()); err != nil {
				return err
			}
			if in.Marked == "" {
				continue
			}
			marked := store.Bool(in.Marked == "yes")
			if _, err := q.SetGrantMarked(ctx, db.SetGrantMarkedParams{Marked: marked, ProjectID: p.ID, Name: n.Right, Who: n.Who, Subject: n.Subject}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if in.Answer != manifest.Always && (in.Right == manifest.Network || in.Right == manifest.Files) {
		// A running server keeps the box it started with: the next call starts it in the box of what is held now.
		for name := range m.Tools.MCP.Servers {
			s.StopServer(tools.ServerKey(p.ID, name))
		}
	}
	return map[string]any{"ok": true}, nil
}

// unusedDays are the days without a use after which a right is offered to revoke.
const unusedDays = 14

type rightRevokeIn struct {
	Project string `type:"project" opt:"" desc:"Project name; every module of the workspace when left out"`
	Right   string `opt:"" desc:"The right of the catalog whose unused answers go; every right when left out"`
}

// revoked is how many answers right_revoke forgot, of how many modules, and Line says it in the owner's words.
type revoked struct {
	OK      bool   `json:"ok"`
	Revoked int    `json:"revoked"`
	Modules int    `json:"modules"`
	Line    string `json:"line"`
}

func (a revoked) Effect() (registry.Effect, int64) {
	if a.Revoked == 0 {
		return registry.Unchanged, 0
	}
	return registry.Done, 0
}

// unused are the rows right_revoke takes: answers of always unused for unusedDays, of one right or all, but the master's.
func (s *Service) unused(ctx context.Context, act registry.Actor, in rightRevokeIn) ([]RightRow, error) {
	rows, err := s.rightsList(ctx, act, rightsListIn{Project: in.Project})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r RightRow) bool {
		return r.Builtin || r.Answer != manifest.Always || r.UnusedDays < unusedDays || in.Right != "" && string(r.Right) != in.Right
	}), nil
}

// rightRevoke forgets the answers of always of the rows of rights_list unused for unusedDays, but the master's: the
// card that gathers them revokes them at one press. spec: GATE-019
func (s *Service) rightRevoke(ctx context.Context, act registry.Actor, in rightRevokeIn) (any, error) {
	rows, err := s.unused(ctx, act, in)
	if err != nil {
		return nil, err
	}
	modules, count := map[string]bool{}, 0
	for _, r := range rows {
		if _, err := s.rightSet(ctx, act, rightSetIn{Project: r.Project, Right: string(r.Right), Who: r.Who, Subject: r.Subject, Subjects: r.Subjects, Answer: "revoke"}); err != nil {
			return nil, err
		}
		modules[r.Project], count = true, count+len(r.Subjects)
	}
	ws := words.In(registry.Lang(ctx))
	// Counted by subject, as the cards of right_groups_list count.
	out := revoked{OK: true, Revoked: count, Modules: len(modules),
		Line: manifest.Tr(ws, "Nothing to revoke: every right given was used in the last 14 days")}
	if out.Revoked > 0 {
		out.Line = fmt.Sprintf(manifest.Tr(ws, "Rights revoked: %d, of modules: %d; each asks again when it next needs it"), out.Revoked, out.Modules)
	}
	return out, nil
}

// part is a line of what right_revoke takes, as the owner's yes lists it before the call.
type part struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Project string `json:"project"`
}

// rightUnused lists what right_revoke takes with the same input, a line a row: its module and what it lets it do.
// spec: GATE-019
func (s *Service) rightUnused(ctx context.Context, act registry.Actor, in rightRevokeIn) ([]part, error) {
	rows, err := s.unused(ctx, act, in)
	if err != nil {
		return nil, err
	}
	out := make([]part, 0, len(rows))
	for _, r := range rows {
		out = append(out, part{Kind: "right", Name: r.Module + ": " + r.Says, Project: r.Project})
	}
	return out, nil
}

// always says a call of right_set answers always to a right whose always takes a fresh passkey, or lets the master
// read pages after text from outside; its asking again does not.
func (s *Service) always(ctx context.Context, act registry.Actor, input json.RawMessage) (bool, error) {
	var in rightSetIn
	if err := json.Unmarshal(input, &in); err != nil || in.Answer != manifest.Always {
		return false, nil
	}
	if in.Marked != "" {
		// The master's always is deck's own; rightSet refuses marked on any other.
		return in.Marked == "yes", nil
	}
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return false, nil
	}
	ns, err := in.needs()
	if err != nil {
		return false, nil
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	return err != nil || slices.ContainsFunc(ns, m.Keyed), nil
}

// printOf is the print of a tool of an MCP server of p as deck listed it, which only its running command knows; empty
// for any other subject.
func (s *Service) printOf(ctx context.Context, p db.Project, n registry.Need) string {
	if s.Registry == nil || n.Right == manifest.Network {
		return ""
	}
	c, err := s.Registry.Lookup(ctx, p.WorkspaceID, p.Name+"."+n.Subject)
	if err != nil || c.ProjectID != p.ID || c.Gate.Needs == nil || c.Gate.Subject == nil {
		return ""
	}
	sub := c.Gate.Subject(ctx, registry.At{Workspace: p.WorkspaceID, Project: p.ID}, nil)
	needs, err := c.Gate.Needs(ctx, registry.ModuleOf(p.WorkspaceID, p.ID), sub, nil)
	for _, got := range needs {
		if err == nil && got.Right == n.Right && got.Subject == n.Subject {
			return got.Print
		}
	}
	return ""
}

// GrantDeclared answers always to every right m declares whose always takes no fresh passkey, and to money on free
// models (grantFree), but those answered already: what enabling a module gives it; the rest asks when first used.
func (s *Service) GrantDeclared(ctx context.Context, q *db.Queries, act registry.Actor, p db.Project, m *manifest.Manifest) error {
	if err := s.Grant(ctx, q, act, p, m, func(n registry.Need) bool { return !m.Keyed(n) }); err != nil {
		return err
	}
	return s.grantFree(ctx, q, p, m)
}

// grantFree answers always on the print Free to each subject of money m declares whose models now are all free or
// local, but those answered already. spec: MDL-041, DMOD-014
func (s *Service) grantFree(ctx context.Context, q *db.Queries, p db.Project, m *manifest.Manifest) error {
	granted, err := docs.Grants(ctx, q, p.ID)
	if err != nil {
		return err
	}
	var give []registry.Need
	for _, subject := range m.Uses() {
		n := registry.Need{Right: manifest.Money, Subject: subject, Print: manifest.Free}
		if _, ok := granted.Answered(n); ok {
			continue
		}
		_, free, err := s.Models.OnMoney(ctx, q, p.WorkspaceID, p.ID, subject)
		if err != nil {
			return err
		}
		if len(free) > 0 && !slices.Contains(free, false) {
			give = append(give, n)
		}
	}
	return s.GiveFree(ctx, q, p, 0, give)
}

// GiveFree answers always to needs of module p, by deck with no passkey; the call of a process gets deck's line in
// the journal, enabling none, as its other grants. One writer of money on free models. spec: MDL-041, DGATE-029
func (s *Service) GiveFree(ctx context.Context, q *db.Queries, p db.Project, process int64, needs []registry.Need) error {
	now := s.St.Now()
	for _, n := range needs {
		if err := docs.Grant(ctx, q, registry.OwnerIn(p.WorkspaceID), p.ID, n, manifest.Always, nil, now); err != nil {
			return err
		}
		if process == 0 {
			continue
		}
		params, _ := json.Marshal(map[string]string{"project": p.Name, "right": n.Right, "subject": n.Subject, "answer": manifest.Always, "print": manifest.Free})
		if _, err := q.LogToolCall(ctx, db.LogToolCallParams{CreatedAt: store.Time(now), WorkspaceID: p.WorkspaceID, ProcessID: store.ID(process),
			ProjectID: store.ID(p.ID), Actor: "deck", Tool: registry.Deck("right_set"), Need: n.Right, Subject: n.Subject, Count: 1, Outcome: "done",
			Params: string(params)}); err != nil {
			return err
		}
	}
	return nil
}

// Grant answers always to the rights m declares that give says, but those the owner answered already.
func (s *Service) Grant(ctx context.Context, q *db.Queries, act registry.Actor, p db.Project, m *manifest.Manifest, give func(registry.Need) bool) error {
	gs, err := q.ListGrants(ctx, p.ID)
	if err != nil {
		return err
	}
	for _, d := range m.Rights {
		for _, subject := range d.What {
			n := registry.Need{Right: d.Right, Who: d.Whom(), Subject: subject}
			if !give(n) || slices.ContainsFunc(gs, func(g db.RightGrant) bool { return g.Name == n.Right && g.Who == n.Who && g.Subject == n.Subject }) {
				continue
			}
			n.Print = m.PrintOf(n)
			if err := docs.Grant(ctx, q, act, p.ID, n, manifest.Always, nil, s.St.Now()); err != nil {
				return err
			}
		}
	}
	return nil
}

// Ungranted are the rights m declares the owner has not answered, in deck's words: what the module asks for when it
// first needs it, or the owner grants in its settings.
func (s *Service) Ungranted(ctx context.Context, p db.Project, m *manifest.Manifest) []string {
	gs, err := s.St.Q.ListGrants(ctx, p.ID)
	if err != nil {
		return nil
	}
	var out []string
	for _, v := range RightRows(p, m, gs, func(t string) string { return t }, nil) {
		if v.Declared && v.Answer == "" {
			out = append(out, v.Says)
		}
	}
	return out
}

// TellRights writes once in the feed of the master of a workspace what format 17 did to the rights of its modules and
// migration 86 to its automation tokens.
func (s *Service) TellRights(ctx context.Context, workspace int64) {
	for _, mark := range []string{upgrade.Rights17, upgrade.RightsTokens} {
		s.tell(ctx, workspace, mark)
	}
}

// tell writes the text of a mark of a workspace once in the feed of its master.
func (s *Service) tell(ctx context.Context, workspace int64, mark string) {
	text, err := s.St.Q.GetMark(ctx, db.GetMarkParams{WorkspaceID: workspace, Name: mark})
	if err != nil {
		return
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		m, err := access.Master(ctx, q, workspace)
		if err != nil {
			return err
		}
		if err := store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(s.St.Now()), ProjectID: m.ID, Text: text}); err != nil {
			return err
		}
		return q.DeleteMark(ctx, db.DeleteMarkParams{WorkspaceID: workspace, Name: mark})
	})
	if err != nil {
		slog.Error("tell the rights of format 17", "err", err)
	}
}

// group is a right of the catalog, or a module, over the modules of a workspace: how many subjects the owner gave and
// how many of those went unused for unusedDays, in the owner's words.
type group struct {
	Right   manifest.RightName `json:"right,omitempty"`
	Project string             `json:"project,omitempty"`
	Title   string             `json:"title"`
	Icon    string             `json:"icon"`
	Cover   *files.Cover       `json:"cover,omitempty"`
	Given   int                `json:"given"`
	Unused  int                `json:"unused"`
	Text    string             `json:"text"`
}

type rightGroupsIn struct {
	Project string `type:"project" opt:"" desc:"Project name; every module of the workspace when left out"`
	By      string `opt:"" enum:"right|module" desc:"A group a right of the catalog, or a module; by right when left out"`
	Lang    string `opt:"" desc:"Language of the words, such as ru; English without one"`
}

// count adds a row given always to g, and to its unused when it went unused for unusedDays.
func (g *group) count(r RightRow) {
	if r.Builtin || r.Answer != manifest.Always {
		return
	}
	g.Given += len(r.Subjects)
	if r.UnusedDays >= unusedDays {
		g.Unused += len(r.Subjects)
	}
}

// rightGroups are the rights of the catalog, a group each, or the modules, counted over the rows of rights_list but
// deck's own. spec: GATE-019
func (s *Service) rightGroups(ctx context.Context, act registry.Actor, in rightGroupsIn) ([]group, error) {
	rows, err := s.rightsList(ctx, act, rightsListIn{Project: in.Project})
	if err != nil {
		return nil, err
	}
	ws := words.In(registry.Lang(ctx))
	tr := func(t string) string { return manifest.Tr(ws, t) }
	out := []group{}
	if in.By == "module" {
		pics, _ := s.St.Q.ListWorkspacePictures(ctx, db.ListWorkspacePicturesParams{WorkspaceID: act.Workspace, Slot: files.CoverSlot})
		theme := ""
		if s.Theme != nil {
			theme = s.Theme(ctx, act.Workspace)
		}
		at := map[string]int{}
		for _, r := range rows {
			if r.Builtin {
				continue
			}
			i, ok := at[r.Project]
			if !ok {
				i, at[r.Project] = len(out), len(out)
				out = append(out, group{Project: r.Project, Title: r.Module, Icon: cmp.Or(r.icon, "box"), Cover: files.CoverOf(pics, r.id, theme)})
			}
			out[i].count(r)
		}
	} else {
		for _, c := range manifest.Catalog {
			g := group{Right: manifest.RightName(c.Name), Title: tr(c.Title), Icon: icons[c.Name]}
			for _, r := range rows {
				if string(r.Right) == c.Name {
					g.count(r)
				}
			}
			out = append(out, g)
		}
	}
	for i, g := range out {
		out[i].Text = fmt.Sprintf(tr("given: %d · unused 14 days or more: %d"), g.Given, g.Unused)
	}
	return out, nil
}

func (s *Service) rightsCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("rights_list", "Rights of modules",
			"Lists the rights of deck's catalog each module declares it may ask for, the like subjects of one right and one answer in one row: what it lets the module do in deck's words, a command by its title, why in the module's, the owner's answer, always or no, or none while it asks when first used, the days it was not used and the presses of its answers; then the answers to rights no manifest names, such as a command of deck.",
			registry.OwnerSide, s.rightsList).Brief("key", "title", "state").On(events.Projects, events.Documents, events.Calls, events.Processes, events.Usage),
		registry.Read("right_groups_list", "Rights by group",
			"Lists the rights of deck's catalog over the modules, a group each, or by module a module each with its cover: how many subjects the owner gave a module always and how many of those went unused for 14 days or more; deck's own rights apart.",
			registry.OwnerOnly, s.rightGroups).Brief("right", "project", "title", "text").On(events.Projects, events.Documents, events.Calls, events.Processes, events.Usage, events.Files, events.Settings),
		registry.Read("right_unused_list", "Unused rights",
			"Lists what right_revoke with the same input takes, a line a row of rights: the module and what the right lets it do; the yes of a revoke lists it first.",
			registry.OwnerOnly, s.rightUnused).Brief("kind", "name").On(events.Projects, events.Documents, events.Calls, events.Processes, events.Usage),
		registry.Def("right_set", "Answer a right",
			"Keeps the owner's answer to a right of a module on one subject, or the hosts of a row: always, so it uses it without asking; no, so it does not and does not ask; or revoke, so it asks again when it next needs it.",
			registry.OwnerOnly, s.rightSet).Stays().Fresh(s.always).Enum("right", manifest.Names()...),
		registry.Def("right_revoke", "Revoke unused rights",
			"Forgets every answer of always of a module, or of every module, of one right or of all, that was not used for 14 days or more, so each asks again when it next needs it; the master's rights stay, deck grants them.",
			registry.OwnerOnly, s.rightRevoke).Stays().Enum("right", append(manifest.Names(), "")...),
		registry.Def("project_trust", "Trust the data of a module",
			"Takes off a module the mark that its data holds text from outside deck, once the owner checked it: turns that read its data are no longer marked for it. A turn marked already stays marked.",
			registry.OwnerOnly, s.projectTrust).Stays().Fresh(nil),
	}
}

type projectTrustIn struct {
	Project string `type:"project" desc:"The module whose data the owner checked"`
}

// projectTrust takes off a module the mark of untrusted text in its data, which only the owner does.
func (s *Service) projectTrust(ctx context.Context, act registry.Actor, in projectTrustIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	n, err := store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		n, err := q.ClearProjectUntrusted(ctx, db.ClearProjectUntrustedParams{ID: p.ID, WorkspaceID: p.WorkspaceID})
		if err != nil {
			return 0, err
		}
		// The marks of its documents go too, and of the workspace's, which the master holds. spec: GATE-018
		docs, err := q.ClearDocumentMarks(ctx, db.ClearDocumentMarksParams{WorkspaceID: p.WorkspaceID, ProjectID: store.ID(p.ID), WorkspaceToo: p.Builtin})
		return n + docs, err
	})
	if err != nil {
		return nil, err
	}
	return kept{OK: true, Unchanged: n == 0}, nil
}

// kept is the answer to a right that was kept, or changed nothing as it was so already.
type kept struct {
	OK        bool `json:"ok"`
	Unchanged bool `json:"unchanged"`
}

func (a kept) Effect() (registry.Effect, int64) {
	if a.Unchanged {
		return registry.Unchanged, 0
	}
	return registry.Done, 0
}
