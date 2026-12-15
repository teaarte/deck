// Package triggers keeps the schedule of projects as commands: the triggers of manifests and their pauses.
package triggers

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/ask"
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
	// Title is what the command does in the owner's words, its title or else its description; ProjectTitle and
	// ProjectIcon its module.
	Title        string `json:"title"`
	Description  string `json:"description,omitempty"`
	ProjectTitle string `json:"project_title"`
	ProjectIcon  string `json:"project_icon,omitempty"`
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
	// PausedUntil is when the pause that holds it ends, its project's first; empty until resumed.
	PausedUntil string `json:"paused_until,omitempty"`
	SkipMissed  bool   `json:"skip_missed"`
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
	// Word and Tone say whether it runs; LastWord and LastTone how its last run ended, of a chain's head the worst
	// end of its chain's last run, LastProcess then the run that ended so.
	Word     string `json:"word"`
	Tone     string `json:"tone,omitempty"`
	LastWord string `json:"last_word,omitempty"`
	LastTone string `json:"last_tone,omitempty"`
	// Work is the model that does the work of an agent or a model command, with the models that could.
	provider.Work
	// Order puts the schedule in the order of an agenda: each command by its next run, then the commands that run
	// after it, Step deep in its chain; At is the time of day it runs, empty for a chain no schedule starts.
	Order string `json:"order"`
	Step  int    `json:"step"`
	At    string `json:"at,omitempty"`
	// Day is the heading of the agenda it stands under, the day of its chain's next run in the owner's words and zone.
	Day string `json:"day"`
	// Then are the titles of the commands its chain runs after it, in the agenda's order; only a chain's head has them.
	Then []string `json:"then,omitempty"`
	// unstarted is a command that did not start when it was to: its failure is newer than its last run.
	unstarted bool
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
	zone, titled := settings.Zone(ctx, s.St.Q, act.Workspace), docs.Titles(ctx, s.St.Q, act.Workspace)
	// until words a pause by its end in the owner's zone, or plainly when it holds until resumed.
	until := func(plain, timed, at string) string {
		if t, err := store.ParseTime(at); err == nil {
			return fmt.Sprintf(timed, t.In(zone).Format("2006-01-02 15:04"))
		}
		return plain
	}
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
		if v.ProjectPaused {
			v.PausedUntil = p.PausedUntil
		} else if v.OwnPaused {
			v.PausedUntil = t.PausedUntil
		}
		v.Title, v.ProjectTitle = t.Command, titled(p.ID)
		if m != nil {
			mws := manifest.Words(ws, m, registry.Lang(ctx))
			_, v.ProjectIcon, _ = manifest.Nav(p.Name, m, mws)
			if c := m.Command(t.Command); c != nil {
				v.Description = manifest.Tr(mws, c.Description)
				v.Title = cmp.Or(manifest.Tr(mws, c.Title), v.Description, t.Command)
			}
		}
		if t.Kind == trigger.KindAfter {
			after := t.Spec
			if m != nil {
				if c := m.Command(t.Spec); c != nil {
					after = cmp.Or(manifest.Tr(manifest.Words(ws, m, registry.Lang(ctx)), c.Title), t.Spec)
				}
			}
			v.Every = fmt.Sprintf(tr("after %s"), after)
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
				// A run that asks the owner waits for the owner, though its turn still goes.
				if asks, _ := s.St.Q.ListOpenAsksOfProcess(ctx, lp.ID); !lp.FinishedAt.Valid && slices.ContainsFunc(asks, func(a db.Ask) bool { return a.State == ask.StateOpen }) {
					v.LastWord, v.LastTone = tr("waits for you"), "warn"
				}
				// A failure closed leaves Did not pass but its run still failed; one made good since is no red.
				if v.LastTone == "error" {
					switch f, open := failed[p.Name+"."+t.Command]; {
					case open:
						v.Failure, v.Failures = manifest.TrText(ws, cmp.Or(f.Error, shown.Word)), f.Repeats
					case s.madeGood(ctx, lp.ID):
						v.LastWord, v.LastTone = tr("failed, fixed since"), "muted"
					}
				}
			}
		}
		if h, err := health.Get(ctx, s.St.Q, health.Of{Workspace: act.Workspace}, health.Trigger(p.Name, t.Command)); err == nil && h.Status == health.Error && !v.Draft && !health.Seen(h) {
			v.Failure, v.LastWord, v.LastTone, v.unstarted = manifest.TrText(ws, h.Error), tr("did not start"), "error", true
		}
		switch {
		case v.Draft:
			v.Word, v.Tone = tr("draft: does not run"), "muted"
		case v.ProjectPaused:
			v.Word, v.Tone = until(tr("module paused"), tr("module paused until %s"), v.PausedUntil), "muted"
		case v.Paused:
			v.Word, v.Tone = until(tr("paused"), tr("paused until %s"), v.PausedUntil), "muted"
		default:
			v.Word = tr("on")
		}
		out = append(out, v)
	}
	s.unstartedSteps(ctx, out, tr)
	ordered(out, s.St.Now().In(settings.Zone(ctx, s.St.Q, act.Workspace)), tr)
	return out, nil
}

// unstartedSteps say of a step after another command why it did not start after that command's last run: the call
// of it the run's finish made waits for the owner, the owner said no, or deck refused it.
func (s *Service) unstartedSteps(ctx context.Context, ts []triggerView, tr func(string) string) {
	last := map[string]triggerView{}
	for _, t := range ts {
		k := t.Project + "." + t.Command
		if had := last[k]; t.LastProcess != 0 && (had.LastProcess == 0 || before(had.LastAt, t.LastAt)) {
			last[k] = t
		}
	}
	for i := range ts {
		t := &ts[i]
		parent, ok := last[t.Project+"."+t.Spec]
		if t.Kind != trigger.KindAfter || !ok || t.unstarted || t.LastProcess != 0 && !before(t.LastAt, parent.LastAt) {
			continue
		}
		calls, err := s.St.Q.ListToolCalls(ctx, store.ID(parent.LastProcess))
		if err != nil {
			continue
		}
		for j := len(calls) - 1; j >= 0; j-- {
			c := calls[j]
			var by gateway.Ref
			if c.Tool != t.Project+"."+t.Command || json.Unmarshal([]byte(c.Who), &by) != nil || by.Trigger != t.ID {
				continue
			}
			switch {
			case c.Outcome == "waiting":
				t.LastWord, t.LastTone, t.unstarted = tr("waits for you"), "warn", true
			case c.Outcome == "rejected" && strings.Contains(c.Error, "the owner said no"):
				t.LastWord, t.LastTone, t.unstarted = tr("you said no"), "warn", true
			case c.Outcome == "rejected":
				t.LastWord, t.LastTone, t.unstarted = tr("did not start"), "error", true
			}
			break
		}
	}
}

// ordered gives each trigger its place in an agenda: a schedule by its next run on the clock of now's zone, under the
// heading of its day, a trigger after another command under the schedule its chain starts from, a step deeper each link.
func ordered(ts []triggerView, now time.Time, tr func(string) string) {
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
	// A schedule that runs comes by its next run; one paused or of a draft after them all, by its time of day.
	key := func(t triggerView) string {
		if at, err := time.Parse(time.RFC3339Nano, t.NextRunAt); err == nil && !t.Paused && !t.Draft {
			return "0|" + at.UTC().Format(time.RFC3339)
		}
		return "2|" + cmp.Or(day(t), "~")
	}
	byCommand := map[string]int{}
	for i, t := range ts {
		k := t.Project + "." + t.Command
		if j, ok := byCommand[k]; ok && (ts[j].Kind == trigger.KindCron && (t.Kind != trigger.KindCron || key(ts[j]) <= key(t))) {
			continue
		}
		byCommand[k] = i
	}
	chains := map[string][]int{}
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
		at, k := "", "1|~"
		if root.Kind == trigger.KindCron {
			at, k = day(*root), key(*root)
		}
		if t.Step == 0 {
			t.At = at
		}
		t.Day = agendaDay(*root, k, now, tr)
		t.Order = k + "|" + root.Project + "|" + strings.Join(path, "|")
		if t.Step > 0 {
			chains[root.Project+"."+root.Command] = append(chains[root.Project+"."+root.Command], i)
		}
	}
	for i := range ts {
		if ts[i].Step > 0 {
			continue
		}
		follow := chains[ts[i].Project+"."+ts[i].Command]
		slices.SortStableFunc(follow, func(a, b int) int { return strings.Compare(ts[a].Order, ts[b].Order) })
		worst := rank(ts[i])
		for _, j := range follow {
			ts[i].Then = append(ts[i].Then, ts[j].Title)
			// A step's run older than its head's last belongs to a run of the chain before.
			step := ts[j]
			if r := rank(step); r > worst && (step.unstarted || step.LastProcess != 0 && !before(step.LastAt, ts[i].LastAt)) {
				worst = r
				ts[i].LastWord, ts[i].LastTone = step.Title+": "+step.LastWord, step.LastTone
				if !step.unstarted {
					ts[i].LastProcess = step.LastProcess
				}
			}
		}
		// The time of the chain's last run, so a run of Run now shows in its row though it ended as the one before.
		if at, err := store.ParseTime(ts[i].LastAt); err == nil && ts[i].LastWord != "" {
			layout := "15:04"
			if y, m, d := at.In(now.Location()).Date(); y != now.Year() || m != now.Month() || d != now.Day() {
				layout = "2006-01-02 15:04"
			}
			ts[i].LastWord += " · " + at.In(now.Location()).Format(layout)
		}
	}
}

// rank is how badly the last run of a trigger ended: failed, waits for the owner, runs, stopped, done.
func rank(t triggerView) int {
	if t.Failure != "" {
		return 4
	}
	return map[string]int{"error": 4, "warn": 3, "": 2, "muted": 1}[t.LastTone]
}

// before says time a is earlier than time b, both as the store writes them.
func before(a, b string) bool {
	ta, err := store.ParseTime(a)
	tb, err2 := store.ParseTime(b)
	return err == nil && err2 == nil && ta.Before(tb)
}

// weekdays are the names of the days of the week, Sunday first as time.Weekday counts them.
var weekdays = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// agendaDay is the heading of a chain whose start is root, of the agenda key k: the day of its next run, today,
// tomorrow, a weekday of the week, or later; else that it is paused or waits for another command.
func agendaDay(root triggerView, k string, now time.Time, tr func(string) string) string {
	switch {
	case strings.HasPrefix(k, "2|"):
		return tr("Paused or a draft")
	case !strings.HasPrefix(k, "0|"):
		return tr("After another command")
	}
	at, _ := time.Parse(time.RFC3339Nano, root.NextRunAt)
	at = at.In(now.Location())
	y, m, d := now.Date()
	ay, am, ad := at.Date()
	days := int(time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC).Sub(time.Date(y, m, d, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	switch {
	case days <= 0:
		return tr("Today")
	case days == 1:
		return tr("Tomorrow")
	case days < 7:
		return tr(weekdays[at.Weekday()])
	}
	return tr("In a week or later")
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
	as.Now = true
	return s.Gateway.Call(ctx, gateway.Call{Who: as, Command: name, Input: raw})
}

type triggerPauseIn struct {
	Trigger int64  `desc:"Trigger id"`
	Paused  bool   `desc:"Pause when true, resume when false"`
	Until   string `type:"datetime" opt:"" desc:"When the pause ends; none holds it until resumed"`
}

// triggerPause pauses one trigger until a term or until resumed; a cron trigger that goes on again skips the runs of
// its pause.
func (s *Service) triggerPause(ctx context.Context, act registry.Actor, in triggerPauseIn) (any, error) {
	t, p, err := s.ownTrigger(ctx, act, in.Trigger)
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, p)
	}
	if err != nil {
		return nil, err
	}
	until, err := access.Term(in.Until, s.St.Now())
	if err == nil && !in.Paused && until != "" {
		err = registry.Invalid("until: a resume takes no term")
	}
	if err == nil {
		err = access.Lift(act, fmt.Sprintf("trigger %d", t.ID), t.Paused, t.PausedUntil, !in.Paused, until)
	}
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := q.SetTriggerPaused(ctx, db.SetTriggerPausedParams{Paused: flag(in.Paused), PausedUntil: until, ID: t.ID}); err != nil {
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
			"Pauses or resumes one trigger until a time or until resumed; a resumed schedule skips its pause.",
			registry.OwnerSide, s.triggerPause).Brings(registry.FromDeck).Stays(),
		registry.Def("trigger_run", "Run now",
			"Starts the command of a schedule trigger now with its params; its schedule stays, a run still going is returned, and only the owner starts one of a paused trigger or project.",
			registry.OwnerSide, s.triggerRun).Brings(registry.FromDeck).Stays(),
	}
}

func (s *Service) madeGood(ctx context.Context, process int64) bool {
	good, err := s.St.Q.ProcessMadeGood(ctx, process)
	return err == nil && good.Bool
}
