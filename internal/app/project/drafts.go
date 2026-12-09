package project

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

type projectEnableIn struct {
	Project  string `type:"project" desc:"Project name"`
	Revision int64  `desc:"The manifest revision whose rights the owner looked at"`
}

// projectEnable turns a draft on at the manifest revision the owner saw: its triggers start from now, the rights
// that revision declares are granted always but those whose always takes a fresh passkey, and its ask closes.
func (s *Service) projectEnable(ctx context.Context, act registry.Actor, in projectEnableIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	var m *manifest.Manifest
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if m, err = docs.Manifest(ctx, q, p); err != nil {
			return registry.Invalid("the manifest of %s does not load: %v", p.Name, err)
		}
		if m.Revision != in.Revision {
			return registry.Conflict("the manifest of %s is at revision %d now, not %d; look at its rights again", p.Name, m.Revision, in.Revision)
		}
		n, err := q.SetProjectStatus(ctx, db.SetProjectStatusParams{Status: store.ProjectEnabled, ID: p.ID})
		if err != nil || n == 0 {
			if err == nil {
				err = registry.Conflict("project %s is already enabled", p.Name)
			}
			return err
		}
		if err := s.GrantDeclared(ctx, q, act, p, m); err != nil {
			return err
		}
		// spec: SCR-041
		if err := ask.CloseEnable(ctx, q, p.ID, ask.Enabled, s.St.Now()); err != nil {
			return err
		}
		rows, err := q.ListProjectTriggers(ctx, p.ID)
		if err != nil {
			return err
		}
		for _, t := range rows {
			if err := s.Scheduler.Rewind(ctx, q, t); err != nil {
				return err
			}
			if err := health.Clear(ctx, q, health.Project(p), health.Trigger(p.Name, t.Command)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"project": p.Name, "status": store.ProjectEnabled, "rights": s.Ungranted(ctx, p, m)}, nil
}

// enabling is the owner's words of enabling a module, by its title, which the passkey's touch confirms.
func (s *Service) enabling(ctx context.Context, act registry.Actor, input json.RawMessage) string {
	var in projectEnableIn
	if json.Unmarshal(input, &in) != nil {
		return ""
	}
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return ""
	}
	ms, _ := docs.All(ctx, s.St.Q, []db.Project{p})
	title := p.Name
	if m := ms[p.ID]; m != nil {
		lang := registry.Lang(ctx)
		title, _, _ = manifest.Nav(p.Name, m, manifest.Words(words.In(lang), m, lang))
	}
	return fmt.Sprintf("Enable the module %s", untrusted.Line(title, 80))
}

type commandTryIn struct {
	Command string `desc:"Command name, project.command"`
	Input   string `type:"json" opt:"" desc:"Command input: a JSON object"`
	Live    bool   `opt:"" desc:"The project is enabled: the trial writes into its real records"`
	Only    bool   `opt:"" desc:"Only this command: the commands that run after it do not start; the whole chain runs when omitted"`
}

// commandTry starts a trial run of a project command: a call that is not internal is declined or, for a tool,
// waits for the owner; a token that may try runs this way a command of a module its rights let it change.
func (s *Service) commandTry(ctx context.Context, act registry.Actor, in commandTryIn) (any, error) {
	probe := act
	probe.Kind, probe.Token, probe.Commands = act.As(), 0, nil
	c, input, err := s.Registry.Resolve(ctx, probe, in.Command, json.RawMessage(in.Input))
	switch {
	case err != nil:
		return nil, err
	case c.ProjectID == 0:
		return nil, registry.Invalid("only project commands have trial runs")
	case c.Gate.Subject != nil:
		return nil, registry.Invalid("%s is a tool, the call itself; only commands have trial runs", c.Name)
	}
	if err := access.Within(act, c.ProjectID); err != nil {
		return nil, err
	}
	if err := s.liveTrial(ctx, c, in.Live); err != nil {
		return nil, err
	}
	act.Trial, act.Alone = true, in.Only
	return c.Handler(ctx, act, input)
}

// liveTrial lets a trial into an enabled project only when asked for, and never beside a real run of the command.
func (s *Service) liveTrial(ctx context.Context, c *registry.Command, live bool) error {
	p, err := s.St.Q.GetProject(ctx, c.ProjectID)
	if err != nil || p.Status == store.ProjectDraft {
		return err
	}
	if !live {
		return registry.Invalid("%s is enabled: a trial writes into its real records and may run beside its own runs; "+
			"try the change in a draft copy (project_import of its folder under another name), or pass live to try it here", p.Name)
	}
	open, err := s.St.Q.ListOpenProcesses(ctx, db.ListOpenProcessesParams{WorkspaceID: p.WorkspaceID, ProjectID: p.ID})
	if err != nil {
		return err
	}
	for _, o := range open {
		if o.Command == strings.TrimPrefix(c.Name, p.Name+".") && o.Trial == 0 {
			return registry.Conflict("%s is running now (process %d); try it once that run is over", c.Name, o.ID)
		}
	}
	return nil
}

// updateDiff is the most of an update's diff its request shows; the rest is cut, and the request says so.
const updateDiff = 20000

// holdUpdate lays the update of an enabled module as a draft that waits for the owner's yes with its diff, which deck
// then makes as the owner; the same update already waiting is the same request. spec: MOD-030, DMOD-023
func (s *Service) holdUpdate(ctx context.Context, act registry.Actor, p db.Project, link, version, print, curManifest, nextManifest string, ups []fileUpdate) (int64, string, error) {
	input, _ := json.Marshal(map[string]any{"project": p.Name, "draft": print})
	f := gateway.Freeze(act, registry.Deck("project_update"), input)
	f.As, f.Target = gateway.AsOwner, p.Name
	size := 0
	add := func(name, old, next string) {
		d := strings.TrimRight(docs.Diff(old, next), "\n")
		if d == "" {
			return
		}
		added, removed := 0, 0
		for _, l := range strings.Split(d, "\n") {
			switch {
			case strings.HasPrefix(l, "+ "):
				added++
			case strings.HasPrefix(l, "- "):
				removed++
			}
		}
		f.Changes = append(f.Changes, fmt.Sprintf("Rewrite %s: %d lines added, %d removed", name, added, removed))
		for _, l := range append([]string{name + ":"}, strings.Split(d, "\n")...) {
			if size += len(l) + 1; size > updateDiff {
				f.Cut = true
				return
			}
			f.Diff = append(f.Diff, l)
		}
	}
	add(docs.ManifestName, curManifest, nextManifest)
	for _, up := range ups {
		if up.gone {
			f.Changes = append(f.Changes, fmt.Sprintf("Delete %s", up.name))
			continue
		}
		add(up.name, up.cur, up.merged)
	}
	what := "version " + version
	if version == "" {
		what = "the version"
	}
	text := fmt.Sprintf("deck holds the update of %s to %s at %s as a draft: your yes saves it with your edits kept, your no keeps the module as it is",
		p.Name, what, untrusted.Line(link, 300))
	id, err := store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		a, err := q.FindOpenCallAsk(ctx, db.FindOpenCallAskParams{ProjectID: p.ID, Payload: f.String(), ProcessID: act.ProcessID})
		if errors.Is(err, sql.ErrNoRows) {
			a, err = gateway.Hold(ctx, q, act, p.ID, act.ProcessID, ask.KindCall, "", text, f, time.Time{}, s.St.Now())
		}
		return a.ID, err
	})
	return id, fmt.Sprintf("%s is enabled, so its update waits for your yes to its diff (request %d); nothing changed yet", p.Name, id), err
}

// updatePrint is what an update of p writes, so a yes makes only the update whose diff the owner saw.
func updatePrint(p db.Project, link, version string, manifestRev int64, manifest []byte, ups []fileUpdate) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00%s\x00", link, version, manifestRev, manifest)
	for _, up := range ups {
		fmt.Fprintf(h, "%s\x00%d\x00%d\x00%t\x00%s\x00%s\x00", up.name, up.doc.ID, up.doc.Current, up.gone, up.next, up.merged)
	}
	return fmt.Sprintf("update of %s %x", p.Name, h.Sum(nil)[:12])
}

func (s *Service) draftsCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("project_enable", "Enable module",
			"Turns a draft on, with the owner's fresh passkey, as the draft is not the owner's own: its triggers start running and the rights its manifest declares are granted always but those whose always takes a passkey, which the module asks for when it first needs them or the owner gives in its rights; the result lists those.",
			registry.OwnerOnly, s.projectEnable).Stays().Fresh(nil).Confirms(s.enabling),
		registry.Def("command_try", "Try a command",
			"Runs a command of a project once as a trial to check it before a button or a schedule runs it: calls of commands that are not internal are declined; a call of a tool, or of a model that is neither free nor local, waits for the owner's yes on that call, internal or not.",
			registry.OwnerSide, s.commandTry).Brings(registry.FromData).Stays(),
	}
}
