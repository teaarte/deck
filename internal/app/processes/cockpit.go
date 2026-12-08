package processes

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
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

// ofRecord names the record the input field record of a process gives, with its title.
func (s *Service) ofRecord(ctx context.Context, p db.Process, v *processView) {
	var in struct {
		Record int64 `json:"record"`
	}
	if json.Unmarshal([]byte(p.Input), &in) != nil || in.Record == 0 {
		return
	}
	v.Record = in.Record
	rec, err := s.St.Q.GetRecord(ctx, in.Record)
	if err != nil || rec.ProjectID != p.ProjectID {
		return
	}
	var c *manifest.Collection
	if proj, err := s.St.Q.GetProject(ctx, p.ProjectID); err == nil {
		if m, err := docs.Manifest(ctx, s.St.Q, proj); err == nil {
			c = m.Collection(rec.Collection)
		}
	}
	v.RecordTitle = c.RecordName(rec.Data, rec.Key)
}

// usualRuns is how many finished runs of a command it takes to know how long it usually works.
const usualRuns = 5

// shown says the state of a process in the words of lang; an open one with what it waits for, since when it works
// and the topic its reply answers.
func (s *Service) shown(ctx context.Context, act registry.Actor, p db.Process, v *processView, lang string) {
	var question string
	if !p.FinishedAt.Valid {
		v.Since = cmp.Or(p.ReopenedAt.String, p.StartedAt)
		v.Long = s.long(ctx, p, v.Since)
		asks, _ := s.St.Q.ListOpenAsksOfProcess(ctx, p.ID)
		i := slices.IndexFunc(asks, holds)
		// A parked process waits for every open ask, a frozen call too.
		if i < 0 && process.Waits(p, process.WaitAnswer) {
			i = slices.IndexFunc(asks, func(a db.Ask) bool { return a.State == ask.StateOpen })
		}
		if v.Wait != nil && v.Wait.Reason == process.WaitAnswer {
			v.Wait.On, v.Wait.Until = answerWait(asks)
		}
		if i >= 0 {
			v.Ask, v.Question = asks[i].ID, asks[i].Text
			if k := asks[i].Kind; k == ask.KindCall || k == ask.KindUnknown {
				// A request is said by its why; what it changes is on the request.
				why, _ := ask.Decode[struct{ Reason string }](asks[i].Payload)
				v.Question = why.Reason
			}
			question = untrusted.Cut(v.Question, 200)
		}
		if t, err := s.St.Q.TopicOfProcess(ctx, p.ID); err == nil {
			v.Topic, v.TopicID = t.Title, t.ID
		}
	}
	ws := words.In(lang)
	tr := func(phrase string) string { return manifest.Tr(ws, phrase) }
	v.Shown = process.Show(p, question, v.Long, tr)
	v.Read = manifest.TrText(ws, v.Read)
	v.Error = deckError(ws, p, v.Error)
	if process.Waits(p, process.WaitFolder) {
		s.heldBy(ctx, act, p, v, lang, tr)
	}
}

// heldBy says who holds the folder a process waits for and what that one waits for, its term and the button to its
// question; a holder the caller may not read, or of another workspace, is only another module.
func (s *Service) heldBy(ctx context.Context, act registry.Actor, p db.Process, v *processView, lang string, tr func(string) string) {
	id, err := s.St.Q.FolderLockHolder(ctx, p.WaitOn)
	if err != nil {
		return
	}
	h, err := s.St.Q.GetProcess(ctx, id)
	if err != nil || process.Waits(h, process.WaitFolder) {
		return
	}
	hp, err := s.St.Q.GetProject(ctx, h.ProjectID)
	if err != nil || hp.WorkspaceID != act.Workspace || !act.Within(h.ProjectID) {
		v.Word = fmt.Sprintf(tr("waits for folder %s, which another module holds"), p.Folder)
		return
	}
	held := procView(h, hp.Name)
	s.shown(ctx, act, h, &held, lang)
	v.HeldBy, v.HeldAsk = id, held.Ask
	if held.Wait != nil {
		v.HeldUntil = held.Wait.Until
	}
	v.Word = fmt.Sprintf(tr("waits for folder %s, which process #%d holds: %s"), p.Folder, id, held.Word)
}

// answerWait is what a process that waits for the owner waits on now: its first open ask and the first term of them.
func answerWait(asks []db.Ask) (on, until string) {
	for _, a := range asks {
		if a.State != ask.StateOpen {
			continue
		}
		if on == "" {
			on = fmt.Sprint(a.ID)
		}
		if a.ExpiresAt.Valid && (until == "" || a.ExpiresAt.String < until) {
			until = a.ExpiresAt.String
		}
	}
	return on, until
}

// deckError is the failure of p in the owner's words when deck wrote it; a script's own failure stays as it wrote it.
func deckError(ws map[string]string, p db.Process, text string) string {
	if p.Kind == process.KindScript && slices.Contains(fault.ByScript, p.ErrorType) {
		return text
	}
	return manifest.TrText(ws, text)
}

// long reports whether a running process works, since it was last opened, more than twice as long as its
// command's usual run, the median of its last runs, and over a minute.
func (s *Service) long(ctx context.Context, p db.Process, since string) bool {
	started, err := store.ParseTime(since)
	if err != nil || p.State != process.StateRunning {
		return false
	}
	took := s.St.Now().Sub(started)
	ms, err := s.St.Q.RecentDurations(ctx, db.RecentDurationsParams{ProjectID: p.ProjectID, Command: p.Command})
	if err != nil || len(ms) < usualRuns {
		return false
	}
	slices.Sort(ms)
	usual := time.Duration(ms[len(ms)/2]) * time.Millisecond
	return took > time.Minute && took > 2*usual
}

type processRetryIn struct {
	Process int64  `type:"process" desc:"Process id"`
	Model   string `opt:"" desc:"A model of the assignment of the process's agent command: the retry runs on it, then on the models after it"`
}

// processRetry starts the command of a failed process again with its input, on the model named when given.
func (s *Service) processRetry(ctx context.Context, act registry.Actor, in processRetryIn) (any, error) {
	p, err := s.failed(ctx, act, in.Process)
	if err != nil {
		return nil, err
	}
	proj, err := s.St.Q.GetProject(ctx, p.ProjectID)
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, proj)
	}
	if err == nil {
		err = s.unknown(ctx, p)
	}
	if err == nil && in.Model != "" {
		err = s.ofChain(ctx, act, p, proj.Name, in.Model)
	}
	if err != nil {
		return nil, err
	}
	input := json.RawMessage(p.Input)
	if !json.Valid(input) {
		input = json.RawMessage("{}")
	}
	// The retry repeats the command the process ran, which the caller's own list of calls need not name.
	who := act
	who.Commands, who.Model = nil, in.Model
	before := store.Time(s.St.Now())
	out, err := s.Gateway.Call(ctx, gateway.Call{Who: who, Command: fmt.Sprintf("%s.%s", proj.Name, p.Command), Input: input})
	if err != nil {
		return out, err
	}
	// A run already going under the same retry key is not one this retry started.
	if started := out.Process; out.Effect == registry.Started && started != p.ID && s.startedSince(ctx, started, before) {
		return out, s.Runner.Follows(ctx, started, p.ID)
	}
	return out, nil
}

// unknown refuses a process with a call of unknown outcome the owner has not decided. spec: PROC-005
func (s *Service) unknown(ctx context.Context, p db.Process) error {
	asks, err := s.St.Q.ListOpenAsksOfProcess(ctx, p.ID)
	if err != nil {
		return err
	}
	for _, a := range asks {
		if a.Kind == ask.KindUnknown && a.State == ask.StateOpen {
			return registry.Refuse("process %d made a call of unknown outcome; it is not run again until the owner says retry or consider it done", p.ID)
		}
	}
	return nil
}

// ofChain refuses a model that is not of the assignment of the agent command of a process, or that a new start may
// not take now. spec: GATE-008
func (s *Service) ofChain(ctx context.Context, act registry.Actor, p db.Process, project, model string) error {
	w := s.Works(ctx, act.Workspace, "")(p.ProjectID, p.Command)
	if p.Kind != process.KindAgent || w.Role != "agent" {
		return registry.Invalid("%s.%s is not an agent command: a retry names a model only for one", project, p.Command)
	}
	if !slices.Contains(w.Models, model) {
		return registry.Invalid("model %q is not in the assignment of %s.%s; its models: %s", model, project, p.Command, strings.Join(w.Models, ", "))
	}
	switch r := s.Standing(ctx, act.Workspace, model); {
	case r.Node != "":
		return registry.Refuse("model %q cannot take the retry: its node %s is offline", model, r.Node)
	case !r.Up && !r.Until.IsZero():
		return registry.Refuse("model %q cannot take the retry until %s: %s", model, r.Until.Format(time.RFC3339), untrusted.Flat(r.Why, 200))
	case !r.Up:
		return registry.Refuse("model %q cannot take the retry: %s", model, untrusted.Flat(r.Why, 200))
	}
	return nil
}

// failed is a process of the actor's workspace among those that did not work, as the cockpit lists them.
func (s *Service) failed(ctx context.Context, act registry.Actor, id int64) (db.Process, error) {
	p, err := s.ownProcess(ctx, act, id)
	if err != nil {
		return p, err
	}
	return p, s.stillFailed(ctx, s.St.Q, act, p)
}

// stillFailed refuses a process no longer among those that did not work.
func (s *Service) stillFailed(ctx context.Context, q *db.Queries, act registry.Actor, p db.Process) error {
	ps, err := q.ListFailedProcesses(ctx, s.failedParams(act, p.ProjectID, p.ID, 1))
	if err == nil && len(ps) == 0 {
		err = registry.Invalid("process %d is not among those that did not work", p.ID)
	}
	return err
}

// failedParams read the processes that did not work in the last week; a project or id of zero is any.
func (s *Service) failedParams(act registry.Actor, project, id, lim int64) db.ListFailedProcessesParams {
	return db.ListFailedProcessesParams{WorkspaceID: act.Workspace, ProjectID: project, ID: id, Since: store.Time(s.St.Now().Add(-7 * 24 * time.Hour)), Lim: lim}
}

type processDismissIn struct {
	Process int64 `type:"process" opt:"" desc:"Process id"`
	All     bool  `opt:"" desc:"Every failed process the cockpit shows instead of one; each stays in the history"`
}

// processDismiss takes a failed process off the cockpit, or every one it shows.
func (s *Service) processDismiss(ctx context.Context, act registry.Actor, in processDismissIn) (any, error) {
	if in.All == (in.Process != 0) {
		return nil, registry.Invalid("give one process, or all")
	}
	if in.All {
		return s.dismissAll(ctx, act)
	}
	p, err := s.ownProcess(ctx, act, in.Process)
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := s.stillFailed(ctx, q, act, p); err != nil {
			return err
		}
		return q.DismissSameFailures(ctx, db.DismissSameFailuresParams{ProjectID: p.ProjectID, Command: p.Command,
			ErrorType: p.ErrorType, Error: p.Error, ID: p.ID})
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// dismissAll takes every failed process the actor sees off the cockpit.
func (s *Service) dismissAll(ctx context.Context, act registry.Actor) (any, error) {
	pid, err := access.Filter(ctx, s.St.Q, act, "")
	if err != nil {
		return nil, err
	}
	n, err := store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) (int, error) {
		ps, err := q.ListFailedProcesses(ctx, s.failedParams(act, pid, 0, 2000))
		for _, p := range ps {
			if err != nil {
				break
			}
			err = q.DismissSameFailures(ctx, db.DismissSameFailuresParams{ProjectID: p.ProjectID, Command: p.Command,
				ErrorType: p.ErrorType, Error: p.Error, ID: p.ID})
		}
		return len(ps), err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "closed": n}, nil
}

// startedSince reports whether a process started at or after a time.
func (s *Service) startedSince(ctx context.Context, id int64, at string) bool {
	p, err := s.St.Q.GetProcess(ctx, id)
	return err == nil && p.StartedAt >= at
}

// IsFailure says whether a process is among the failed ones the cockpit counts.
func (s *Service) IsFailure(ctx context.Context, act registry.Actor, id int64) (bool, error) {
	ps, err := s.St.Q.ListFailedProcesses(ctx, s.failedParams(act, 0, id, 1))
	return len(ps) > 0, err
}

func (s *Service) cockpitCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("process_retry", "Run a failed process again",
			"Starts the command of a failed process again with the same input, as its caller calls it, on a model of its assignment when one is named; the master needs the right modules on its module. A process with a call of unknown outcome waits for the owner.",
			registry.OwnerSide, s.processRetry).Brings(registry.FromDeck).Stays(),
		registry.Def("process_dismiss", "Close a failed process",
			"Takes a failed process, or with all every one, off the cockpit; each stays in the history.",
			registry.OwnerOnly, s.processDismiss).Stays(),
	}
}

// FailedRuns are the open failures of a project, of every project the actor sees for "", as processes_list with
// failed lists them, its widest page.
func (s *Service) FailedRuns(ctx context.Context, act registry.Actor, project string) ([]process.FailedRun, error) {
	vs, err := s.processesList(ctx, act, processesListIn{Project: project, Failed: true, Limit: 500})
	out := make([]process.FailedRun, 0, len(vs))
	for _, v := range vs {
		out = append(out, process.FailedRun{ID: v.ID, Project: v.Project, Command: v.Command, Title: v.Title, RecordTitle: v.RecordTitle,
			Error: v.Error, ErrorType: v.ErrorType, FinishedAt: v.FinishedAt, Retry: v.Retry, Repeats: v.Repeats})
	}
	return out, err
}
