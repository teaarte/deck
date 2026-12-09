package project

import (
	"context"
	"log/slog"
	"time"

	"deck2/internal/access"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

type projectPauseIn struct {
	Project string `type:"project" desc:"Project name"`
	Paused  bool   `desc:"Pause when true, resume when false"`
	Until   string `type:"datetime" opt:"" desc:"When the pause ends; none holds it until resumed"`
}

// projectPause pauses a project, its triggers, those it gets later too, until a term or until resumed. spec: CMD-021
func (s *Service) projectPause(ctx context.Context, act registry.Actor, in projectPauseIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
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
		err = access.Lift(act, "module "+p.Name, p.Paused, p.PausedUntil, !in.Paused, until)
	}
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return s.setPaused(ctx, q, p.ID, in.Paused, until)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// setPaused writes a project's pause; a resume moves its cron triggers past the slots of the pause and forgets the
// owner's Got it to it.
func (s *Service) setPaused(ctx context.Context, q *db.Queries, project int64, paused bool, until string) error {
	flag := int64(0)
	if paused {
		flag = 1
	}
	if err := q.SetProjectPaused(ctx, db.SetProjectPausedParams{Paused: flag, PausedUntil: until, ID: project}); err != nil || paused {
		return err
	}
	if p, err := q.GetProject(ctx, project); err == nil {
		if err := settings.Unsee(ctx, q, p.WorkspaceID, settings.SeenPauses, settings.PauseSeen(p.Name, "")); err != nil {
			return err
		}
	}
	ts, err := q.ListProjectTriggers(ctx, project)
	if err != nil {
		return err
	}
	for _, t := range ts {
		if err := s.Scheduler.Rewind(ctx, q, t); err != nil {
			return err
		}
	}
	return nil
}

// Resume ends the pauses of projects and triggers whose term passed at now, as the tick finds them. spec: CMD-021
func (s *Service) Resume(ctx context.Context, now time.Time) {
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		ps, err := q.ListPausesEnded(ctx, store.Time(now))
		if err != nil {
			return err
		}
		for _, p := range ps {
			if err := s.setPaused(ctx, q, p.ID, false, ""); err != nil {
				return err
			}
		}
		ts, err := q.ListTriggerPausesEnded(ctx, store.Time(now))
		if err != nil {
			return err
		}
		for _, t := range ts {
			if err := q.SetTriggerPaused(ctx, db.SetTriggerPausedParams{ID: t.ID}); err != nil {
				return err
			}
			if err := s.Scheduler.Rewind(ctx, q, t); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		slog.Error("resume the pauses whose term passed", "err", err)
	}
}

func (s *Service) pauseCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("project_pause", "Pause project",
			"Pauses or resumes a project until a time or until resumed; deck leaves a paused project to the owner.",
			registry.OwnerSide, s.projectPause).Brings(registry.FromDeck).Stays(),
	}
}
