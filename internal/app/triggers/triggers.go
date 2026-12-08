// Package triggers keeps the schedule of projects as commands: the triggers of manifests and their pauses.
package triggers

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/trigger"
	"deck2/internal/words"
)

// Service keeps the triggers; the scheduler fires them, the gateway runs a trigger now.
type Service struct {
	St        *store.Store
	Scheduler *trigger.Scheduler
	Gateway   *gateway.Gateway
	// Works looks up the model that does the work of a command, on the models of a workspace, prices in a language.
	Works    func(ctx context.Context, workspace int64, lang string) func(projectID int64, command string) provider.Work
	Failures Failures
}

// Failures are the failures of processes as the cockpit keeps them.
type Failures interface {
	// FailedRuns is the one read of failures, a row a command, of a project or of every one for "".
	FailedRuns(ctx context.Context, act registry.Actor, project string) ([]process.FailedRun, error)
	// Tell hands the master a failure, such as a step after a process that did not start.
	Tell(ctx context.Context, f process.Failure, note string) error
}

// ownTrigger loads a trigger of the actor's workspace; agents reach only their own project.
func (s *Service) ownTrigger(ctx context.Context, act registry.Actor, id int64) (db.Trigger, db.Project, error) {
	t, err := s.St.Q.GetTrigger(ctx, id)
	return access.Owned(ctx, s.St.Q, act, t, err, t.ProjectID, registry.NotFound("no trigger %d", id))
}

type triggersListIn struct {
	Project string `type:"project" opt:"" desc:"Project name; without it an agent of a project gets its own, the owner and the master every project"`
	Lang    string `opt:"" desc:"Language of the words of the states, such as ru; English without one"`
}

// triggerView is a trigger with its next run, whose pause holds it, and how its last run ended.
type triggerView struct {
	ID      int64  `json:"id"`
	Project string `json:"project"`
	Command string `json:"command"`
	// Title is what the command does in the owner's words, its title or else its description; ProjectTitle its module.
	Title        string `json:"title"`
	Description  string `json:"description,omitempty"`
	ProjectTitle string `json:"project_title"`
	Kind         string `json:"kind"`
	Spec         string `json:"spec"`
	// Every is how often it runs in words, for a trigger that is no schedule.
	Every     string          `json:"every,omitempty"`
	Params    json.RawMessage `json:"params"`
	NextRunAt string          `json:"next_at"`
	// Paused is the trigger's own pause or its project's; ProjectPaused and OwnPaused say which.
	Paused        bool `json:"paused"`
	ProjectPaused bool `json:"project_paused"`
	OwnPaused     bool `json:"own_paused"`
	SkipMissed    bool `json:"skip_missed"`
	// Draft is a trigger of a draft, which no schedule or event starts; it has no next run then.
	Draft       bool   `json:"draft"`
	LastProcess int64  `json:"last_process"`
	LastState   string `json:"last_state"`
	// LastAt is when its last run started or came back.
	LastAt string `json:"last_at,omitempty"`
	// Failure is why its last run is an open failure, or why it did not start; empty while all is well. Failures is
	// how many open failures of its command that one stands for.
	Failure  string `json:"failure,omitempty"`
	Failures int64  `json:"failures,omitempty"`
	// Word and Tone say whether it runs; LastWord and LastTone how its last run ended.
	Word     string `json:"word"`
	Tone     string `json:"tone,omitempty"`
	LastWord string `json:"last_word,omitempty"`
	LastTone string `json:"last_tone,omitempty"`
	// Work is the model that does the work of an agent or a model command, with the models that could.
	provider.Work
	// Order puts the schedule in the order of a day: each command by the time of day it runs, then the commands that
	// run after it, Step deep in its chain; At is that time of day, empty for a chain no schedule starts.
	Order string `json:"order"`
	Step  int    `json:"step"`
	At    string `json:"at,omitempty"`
	// Held is a command after another whose chain's schedule is paused or of a draft: it does not run either.
	Held bool `json:"held,omitempty"`
}

func (s *Service) triggersList(ctx context.Context, act registry.Actor, in triggersListIn) ([]triggerView, error) {
	pid, err := access.Filter(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	ts, err := s.St.Q.ListWorkspaceTriggers(ctx, db.ListWorkspaceTriggersParams{WorkspaceID: act.Workspace, ProjectID: pid})
	if err != nil {
		return nil, err
	}
	fails, err := s.Failures.FailedRuns(ctx, act, in.Project)
	if err != nil && fault.Refusal(err) == nil {
		return nil, err
	}
	failed := map[string]process.FailedRun{}
	for _, f := range fails {
		failed[f.Project+"."+f.Command] = f
	}
	names := map[int64]db.Project{}
	manifests := map[int64]*manifest.Manifest{}
	works := map[string]provider.Work{}
	work := s.Works(ctx, act.Workspace, registry.Lang(ctx))
	ws := words.In(registry.Lang(ctx))
	tr := func(phrase string) string { return manifest.Tr(ws, phrase) }
	out := make([]triggerView, 0, len(ts))
	for _, t := range ts {
		p, ok := names[t.ProjectID]
		if !ok {
			if p, err = s.St.Q.GetProject(ctx, t.ProjectID); err != nil {
				return nil, err
			}
			names[t.ProjectID] = p
			manifests[t.ProjectID], _ = docs.Manifest(ctx, s.St.Q, p)
		}
		m := manifests[t.ProjectID]
		v := triggerView{ID: t.ID, Project: p.Name, Command: t.Command, Kind: t.Kind, Spec: t.Spec, Params: json.RawMessage(cmp.Or(t.Params, "null")),
			NextRunAt: t.NextRunAt.String, Paused: t.Paused == 1 || p.Paused == 1, ProjectPaused: p.Paused == 1, OwnPaused: t.Paused == 1,
			SkipMissed: t.SkipMissed == 1, Draft: p.Status != store.ProjectEnabled}
		if v.Draft {
			v.NextRunAt = ""
		}
		v.Title, v.ProjectTitle = t.Command, p.Name
		if m != nil {
			mws := manifest.Words(ws, m, registry.Lang(ctx))
			v.ProjectTitle, _, _ = manifest.Nav(p.Name, m, mws)
			if c := m.Command(t.Command); c != nil {
				v.Description = manifest.Tr(mws, c.Description)
				v.Title = cmp.Or(manifest.Tr(mws, c.Title), v.Description, t.Command)
			}
		}
		if t.Kind == trigger.KindAfter {
			v.Every = fmt.Sprintf(tr("after %s"), t.Spec)
		}
		key := fmt.Sprint(t.ProjectID, ".", t.Command)
		w, ok := works[key]
		if !ok {
			w = work(t.ProjectID, t.Command)
			works[key] = w
		}
		v.Work = w
		if t.LastProcessID.Valid {
			v.LastProcess = t.LastProcessID.Int64
			if lp, err := s.St.Q.GetProcess(ctx, v.LastProcess); err == nil {
				v.LastState = lp.State
				v.LastAt = cmp.Or(lp.ReopenedAt.String, lp.StartedAt)
				shown := process.Show(lp, "", false, tr)
				v.LastWord, v.LastTone = shown.Word, shown.Tone
				// A failure the cockpit no longer counts, closed, made good or old, is no red line here either.
				if v.LastTone == "error" {
					switch f, open := failed[p.Name+"."+t.Command]; {
					case open:
						v.Failure, v.Failures = manifest.TrText(ws, cmp.Or(f.Error, shown.Word)), f.Repeats
					case s.madeGood(ctx, lp.ID):
						v.LastWord, v.LastTone = tr("failed, fixed since"), "muted"
					default:
						v.LastTone = "muted"
					}
				}
			}
		}
		if h, err := health.Get(ctx, s.St.Q, health.Of{Workspace: act.Workspace}, health.Trigger(p.Name, t.Command)); err == nil && h.Status == health.Error && !v.Draft && !health.Seen(h) {
			v.Failure, v.LastWord, v.LastTone = manifest.TrText(ws, h.Error), tr("did not start"), "error"
		}
		switch {
		case v.Draft:
			v.Word, v.Tone = tr("draft: does not run"), "muted"
		case v.ProjectPaused:
			v.Word, v.Tone = tr("module paused"), "muted"
		case v.Paused:
			v.Word, v.Tone = tr("paused"), "muted"
		default:
			v.Word = tr("on")
		}
		out = append(out, v)
	}
	ordered(out, s.St.Now().In(settings.Zone(ctx, s.St.Q, act.Workspace)))
	return out, nil
}

// ordered gives each trigger its place in a day: a schedule by the time of day of its next run on the clock of now's zone,
// a trigger after another command under the schedule its chain starts from, a step deeper each link.
func ordered(ts []triggerView, now time.Time) {
	// The first slot of a day of a cron is the time of day it runs; that of a command with several, its earliest.
	day := func(t triggerView) string {
		y, m, d := now.Date()
		next, err := trigger.Next(t.Spec, time.Date(y, m, d, 0, 0, 0, 0, now.Location()).Add(-time.Second))
		if err != nil {
			return ""
		}
		at, err := time.Parse(time.RFC3339Nano, next)
		if err != nil {
			return ""
		}
		return at.In(now.Location()).Format("15:04")
	}
	byCommand := map[string]int{}
	for i, t := range ts {
		k := t.Project + "." + t.Command
		if j, ok := byCommand[k]; ok && (ts[j].Kind == trigger.KindCron && (t.Kind != trigger.KindCron || day(ts[j]) <= day(t))) {
			continue
		}
		byCommand[k] = i
	}
	for i := range ts {
		t := &ts[i]
		root, path := t, []string{t.Command}
		// A chain goes up to the schedule it starts from, never round a loop.
		for seen := map[string]bool{}; root.Kind == trigger.KindAfter && !seen[root.Project+"."+root.Command]; {
			seen[root.Project+"."+root.Command] = true
			j, ok := byCommand[root.Project+"."+root.Spec]
			if !ok {
				break
			}
			root = &ts[j]
			path = append([]string{root.Command}, path...)
		}
		t.Step = len(path) - 1
		at := ""
		if root.Kind == trigger.KindCron {
			at = day(*root)
		}
		if t.Step == 0 {
			t.At = at
		} else {
			t.Held = root.Paused || root.Draft
		}
		t.Order = cmp.Or(at, "~") + "|" + root.Project + "|" + strings.Join(path, "|")
	}
}

type triggerRunIn struct {
	Trigger int64 `desc:"Trigger id"`
}

// triggerRun starts the command of a schedule trigger now with its params, with the trigger's rights but not
// as its slot: its schedule stays, a run of it still going is returned, and only the owner's run passes a pause.
func (s *Service) triggerRun(ctx context.Context, act registry.Actor, in triggerRunIn) (any, error) {
	t, p, err := s.ownTrigger(ctx, act, in.Trigger)
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, p)
	}
	if err != nil {
		return nil, err
	}
	if t.Kind != trigger.KindCron {
		return nil, registry.Invalid("trigger %d starts on a %s; only schedule triggers run now", t.ID, t.Kind)
	}
	name := p.Name + "." + t.Command
	if !act.MayCall(name) {
		return nil, registry.Refuse("this caller may not call %s, so it does not run it now", name)
	}
	if act.Kind != registry.Owner && (t.Paused == 1 || p.Paused == 1) {
		return nil, registry.Invalid("%s was not started: its trigger or project is paused; only the owner runs it now", name)
	}
	params, err := manifest.DecodeObject([]byte(t.Params))
	if err != nil {
		return nil, err
	}
	if params == nil {
		params = map[string]any{}
	}
	delete(params, registry.RetryKey)
	raw, _ := json.Marshal(params)
	as := registry.TriggerOf(p.WorkspaceID, p.ID, t.ID, 0, true)
	return s.Gateway.Call(ctx, gateway.Call{Who: as, Command: name, Input: raw})
}

type triggerPauseIn struct {
	Trigger int64 `desc:"Trigger id"`
	Paused  bool  `desc:"Pause when true, resume when false"`
}

// triggerPause pauses one trigger; a cron trigger that goes on again skips the runs of its pause.
func (s *Service) triggerPause(ctx context.Context, act registry.Actor, in triggerPauseIn) (any, error) {
	t, p, err := s.ownTrigger(ctx, act, in.Trigger)
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, p)
	}
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := q.SetTriggerPaused(ctx, db.SetTriggerPausedParams{Paused: flag(in.Paused), ID: t.ID}); err != nil {
			return err
		}
		if in.Paused {
			return nil
		}
		return s.Scheduler.Rewind(ctx, q, t)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

type projectPauseIn struct {
	Project string `type:"project" desc:"Project name"`
	Paused  bool   `desc:"Pause when true, resume when false"`
}

// projectPause pauses every trigger of a project, including those it gets later.
func (s *Service) projectPause(ctx context.Context, act registry.Actor, in projectPauseIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, p)
	}
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := q.SetProjectPaused(ctx, db.SetProjectPausedParams{Paused: flag(in.Paused), ID: p.ID}); err != nil {
			return err
		}
		if in.Paused {
			return nil
		}
		ts, err := q.ListProjectTriggers(ctx, p.ID)
		if err != nil {
			return err
		}
		for _, t := range ts {
			if err := s.Scheduler.Rewind(ctx, q, t); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// Commands are the commands of triggers.
func (s *Service) Commands() []*registry.Command {
	return []*registry.Command{
		registry.Read("triggers_list", "Schedule",
			"Lists triggers with their next run, pause, the state of their last run and the model an agent command starts on.",
			registry.Everyone, s.triggersList).Brief("id", "title", "paused").On(events.Triggers, events.Processes, events.Models, events.Assignments, events.Projects, events.Documents, events.Health),
		registry.Def("trigger_pause", "Pause trigger",
			"Pauses or resumes one trigger; a resumed schedule does not catch up its pause.",
			registry.OwnerSide, s.triggerPause).Brings(registry.FromDeck).Stays(),
		registry.Def("trigger_run", "Run now",
			"Starts the command of a schedule trigger now with its params; its schedule stays, a run still going is returned, and only the owner starts one of a paused trigger or project.",
			registry.OwnerSide, s.triggerRun).Brings(registry.FromDeck).Stays(),
		registry.Def("project_pause", "Pause project",
			"Pauses or resumes every trigger of a project, including triggers added later.",
			registry.OwnerSide, s.projectPause).Brings(registry.FromDeck).Stays(),
	}
}

func (s *Service) madeGood(ctx context.Context, process int64) bool {
	good, err := s.St.Q.ProcessMadeGood(ctx, process)
	return err == nil && good.Bool
}
