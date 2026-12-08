package processes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// The states of a hand-over: the master's run started, or a note of deck in the owner's feed instead.
const (
	handoverStarted = "started"
	handoverNoted   = "noted"
)

// Hook hands the failed processes of projects to the master.
func (s *Service) Hook() process.Hook { return failures{s: s} }

type failures struct {
	process.NoHook
	s *Service
}

func (h failures) Closed(ctx context.Context, p db.Process) error {
	var err error
	if p.SubmittedAt.Valid && p.State != process.StateDone {
		text := fmt.Sprintf("process #%d of %s handed in its result, then closed as %s: %s", p.ID, p.Command, p.State, untrusted.Cut(p.Error, 300))
		err = h.s.Tell(ctx, process.FailureOf(p, process.FailureIncident, process.IncidentNotDone, text), text)
	}
	return errors.Join(err, h.s.toMaster(ctx, p))
}

// Tell hands a failure to the master, the one way deck tells it of one; note is what the owner's feed says when the
// master does not take it, nothing when empty. A failure of a trial process or of a project gone goes nowhere.
func (s *Service) Tell(ctx context.Context, f process.Failure, note string) error {
	if f.Trial {
		return nil
	}
	proj, err := s.St.Q.GetProject(ctx, f.ProjectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Project = proj.Name
	return s.handOver(ctx, proj, f, note)
}

// Due hands the master the processes that handed in their result and still run long after.
func (s *Service) Due(ctx context.Context, now time.Time) {
	ps, err := s.St.Q.ListSubmittedRunning(ctx, store.At(now.Add(-process.SubmittedLinger)))
	if err != nil {
		slog.Error("processes running with their result in", "err", err)
		return
	}
	for _, p := range ps {
		text := fmt.Sprintf("process #%d of %s handed in its result at %s and still runs", p.ID, p.Command, p.SubmittedAt.String)
		if err := s.Tell(ctx, process.FailureOf(p, process.FailureIncident, process.IncidentRunning, text), text); err != nil {
			slog.Error("hand the master a process running with its result in", "process", p.ID, "err", err)
		}
	}
}

// toMaster hands a failed process of a project to the master with the type of its failure: a script only on its
// third failure in a row, a model's limit or silence only past the chain.
func (s *Service) toMaster(ctx context.Context, p db.Process) error {
	failed := p.State == process.StateError || p.State == process.StateDone && p.NotBySchema == 1
	// A failure of deck is the owner's in health.
	if whose := fault.Whose(p.ErrorType); !failed || whose == fault.OfDeck {
		return nil
	} else if whose == fault.OfModel {
		if p.ErrorType != fault.ModelLimit && p.ErrorType != fault.ModelUnavailable {
			return nil
		}
		// A process handed on to the next model of its chain closes with a follower that goes on with its work.
		next, err := s.St.Q.ListFollowers(ctx, store.ID(p.ID))
		if err != nil || len(next) > 0 {
			return err
		}
	}
	if p.Kind == process.KindScript && p.State == process.StateError {
		states, err := s.St.Q.RecentOutcomes(ctx, db.RecentOutcomesParams{ProjectID: p.ProjectID, Command: p.Command})
		if err != nil {
			return err
		}
		if len(states) < 3 || states[0] != process.StateError || states[1] != process.StateError || states[2] != process.StateError {
			return nil
		}
	}
	// A failed process the master does not take stays among the failures of the cockpit, which the owner sees.
	return s.Tell(ctx, process.FailureOf(p, process.FailureFailed, p.ErrorType, untrusted.Cut(p.Error, 500)), "")
}

// Screen puts a block of a module screen that failed into the health of the module and hands it to the master.
func (s *Service) Screen(ctx context.Context, p db.Project, revision int64, name string, errs []string) {
	for _, e := range errs {
		subject := health.Screen(p.Name, name)
		err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			if _, err := health.Get(ctx, q, health.Project(p), subject); !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			_, err := health.Set(ctx, q, s.St.Now(), health.Project(p), subject, health.Error, e)
			return err
		})
		if err != nil {
			slog.Error("write health", "err", err)
		}
		f := process.Failure{Kind: process.FailureScreen, Project: p.Name, Screen: name, Text: e, ProjectID: p.ID}
		if err := s.handOver(ctx, p, f, ""); err != nil {
			slog.Error("hand the master a block that failed", "project", p.Name, "screen", name, "revision", revision, "err", err)
		}
	}
}

// ScreenDrawn clears the health of a screen of a project that drew without errors: all of it, or with good the
// blocks it read, among them the one its health names.
func (s *Service) ScreenDrawn(ctx context.Context, p db.Project, name string, good []string) {
	subject := health.Screen(p.Name, name)
	h, err := health.Get(ctx, s.St.Q, health.Project(p), subject)
	if err != nil {
		return
	}
	if block, _, _ := strings.Cut(h.Error, ": "); good != nil && !slices.Contains(good, block) {
		return
	}
	_ = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return health.Clear(ctx, q, health.Project(p), subject)
	})
}

// handOver gives a failure of a project to the master's command for its event, once an hour a project, event and
// command; a failure of that command itself, or one the master does not take (nor starts), goes to the owner's feed.
func (s *Service) handOver(ctx context.Context, proj db.Project, f process.Failure, note string) error {
	if _, err := docs.Manifest(ctx, s.St.Q, proj); err != nil {
		return nil
	}
	on, what := manifest.OnFailure, f.Command
	if f.Kind == process.FailureIncident {
		on = manifest.OnIncident
	}
	if f.Kind == process.FailureScreen {
		what = "screen:" + f.Screen
	}
	key := fmt.Sprintf("%d.%s.%s", proj.ID, on, what)
	now := s.St.Now()
	last, err := s.St.Q.GetMasterHandover(ctx, db.GetMasterHandoverParams{WorkspaceID: proj.WorkspaceID, Key: key})
	if err == nil {
		if t, err := store.ParseTime(last.At); err == nil && now.Sub(t) < time.Hour {
			return nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	row := func(state string, master int64) func(context.Context, *db.Queries) error {
		return func(ctx context.Context, q *db.Queries) error {
			return q.SetMasterHandover(ctx, db.SetMasterHandoverParams{WorkspaceID: proj.WorkspaceID, Key: key, ProjectID: proj.ID,
				Command: what, Kind: f.Kind, Type: f.Type, About: store.ID(f.Process), ProcessID: store.ID(master), State: state, At: store.Time(now)})
		}
	}
	noted := func(text string) error {
		return s.St.Tx(context.WithoutCancel(ctx), func(ctx context.Context, q *db.Queries) error {
			if err := row(handoverNoted, 0)(ctx, q); err != nil || text == "" {
				return err
			}
			return store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(now), ProjectID: proj.ID, Text: text})
		})
	}
	untaken := func(why string) error {
		if note == "" {
			return nil
		}
		return noted(fmt.Sprintf("%s; the master did not take it: %s", note, why))
	}
	mp, err := access.Master(ctx, s.St.Q, proj.WorkspaceID)
	if fault.Refusal(err) != nil {
		return untaken("there is no master")
	} else if err != nil {
		return err
	}
	mm, err := docs.Manifest(ctx, s.St.Q, mp)
	if err != nil {
		return untaken(fmt.Sprintf("its manifest does not read: %v", err))
	}
	command := mm.EventCommand(on)
	if proj.ID == mp.ID && (f.Command == mm.EventCommand(manifest.OnFailure) || f.Command == mm.EventCommand(manifest.OnIncident)) {
		// The command that handles failures never handles its own.
		if f.Kind == process.FailureFailed {
			note = fmt.Sprintf("The master's command %s failed: %s", f.Command, f.Text)
		}
		return noted(note)
	}
	switch {
	case mp.Paused == 1:
		return untaken("it is paused")
	case mm.Command(command) == nil:
		return untaken(fmt.Sprintf("it has no command for %s", on))
	}
	var input map[string]any
	raw, err := json.Marshal(f)
	if err == nil {
		err = json.Unmarshal(raw, &input)
	}
	if err != nil {
		return err
	}
	// The input quotes the failed process, or a block of the module's data: their mark follows. spec: GATE-008
	o := process.Origin{Key: "failure:" + key, From: []process.Source{process.NoteOf(f.Process)}}
	if f.Kind == process.FailureScreen {
		o.From = []process.Source{process.DataOf(proj.ID)}
	}
	// The row follows the start, so a crash between them may hand the failure over twice but never loses it; the key
	// keeps two failures at once to one run.
	id, err := s.Runner.Start(context.WithoutCancel(ctx), mp.ID, mm, command, input, o)
	if err != nil {
		slog.Error("hand a failure to the master", "project", proj.Name, "input", input, "err", err)
		return untaken(fmt.Sprintf("it did not start: %v", err))
	}
	return s.St.Tx(context.WithoutCancel(ctx), row(handoverStarted, id))
}

// FailedRuns is the one read of failures: a row a command of a project, of every project the actor sees for "", its
// newest failed run with how many it stands for and whether the master's run that took it works or waits for a sign-in.
func (s *Service) FailedRuns(ctx context.Context, act registry.Actor, project string) ([]process.FailedRun, error) {
	vs, err := s.processesList(ctx, act, processesListIn{Project: project, Failed: true, Limit: 500})
	if err != nil || len(vs) == 0 {
		return []process.FailedRun{}, err
	}
	onIt, err := s.St.Q.ListMasterOnIt(ctx, act.Workspace)
	if err != nil {
		return nil, err
	}
	names, err := access.Names(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	out := make([]process.FailedRun, 0, len(vs))
	for _, v := range vs {
		f := process.FailedRun{ID: v.ID, Project: v.Project, Command: v.Command, Title: v.Title, RecordTitle: v.RecordTitle,
			Error: v.Error, ErrorType: v.ErrorType, FinishedAt: v.FinishedAt, Retry: v.Retry, Repeats: v.Repeats}
		for _, h := range onIt {
			if h.Command != v.Command || names[h.ProjectID] != v.Project {
				continue
			}
			// The master is on a failure only while its run works, not while it waits for the owner or a model.
			if process.Waits(h.Process, process.WaitSignIn) {
				f.SignIn = true
			} else if !process.Show(h.Process, "", false, func(s string) string { return s }).Waits {
				f.OnIt = true
			}
		}
		f.SignIn = f.SignIn && !f.OnIt
		out = append(out, f)
	}
	return out, nil
}
