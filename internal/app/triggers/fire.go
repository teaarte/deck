package triggers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/trigger"
)

// Fire starts the command of a trigger through the gateway, keyed by its slot: a slot starts once, and a slot started
// already gives no process of its own.
func (s *Service) Fire(ctx context.Context, t db.Trigger, input map[string]any) (registry.Result, error) {
	return s.start(ctx, t, input, 0, fmt.Sprintf("trigger:%d:%s", t.ID, t.NextRunAt.String))
}

// Start starts the command of a trigger as the trigger, with parent as the process whose finish fired it.
func (s *Service) Start(ctx context.Context, t db.Trigger, input map[string]any, parent int64) (registry.Result, error) {
	return s.start(ctx, t, input, parent, "")
}

func (s *Service) start(ctx context.Context, t db.Trigger, input map[string]any, parent int64, key string) (registry.Result, error) {
	p, err := s.St.Q.GetProject(ctx, t.ProjectID)
	if err != nil {
		return registry.Result{}, err
	}
	if key != "" {
		delete(input, registry.RetryKey)
	}
	raw, _ := json.Marshal(input)
	act := registry.TriggerOf(p.WorkspaceID, p.ID, t.ID, parent, false)
	return s.Gateway.Call(ctx, gateway.Call{Who: act, Command: p.Name + "." + t.Command, Input: raw, Key: key})
}

// Hook fires the triggers that follow a command which handed in a result by its schema, or finished done with one;
// each starts once for its process.
func (s *Service) Hook() process.Hook { return following{s: s} }

type following struct {
	process.NoHook
	s *Service
}

func (h following) Closed(ctx context.Context, p db.Process) error {
	if p.State == process.StateDone && p.NotBySchema == 0 && p.Result != process.Empty && p.Alone == 0 {
		return h.s.after(ctx, p)
	}
	return nil
}

func (h following) Submitted(ctx context.Context, p db.Process) error {
	if p.Result != process.Empty && p.Alone == 0 {
		return h.s.after(ctx, p)
	}
	return nil
}

// after starts the commands that run when a command of the same project finishes, with its record when they take one;
// one that did not start is a note and an incident, and the error is of what deck could not read or write.
func (s *Service) after(ctx context.Context, done db.Process) error {
	p, err := s.St.Q.GetProject(ctx, done.ProjectID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && p.Paused == 1 {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		// A manifest that does not read is the project's health.
		slog.Error("after triggers", "project", p.Name, "err", err)
		return nil
	}
	rows, err := s.St.Q.ListProjectTriggers(ctx, p.ID)
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range m.Triggers {
		if t.After != done.Command {
			continue
		}
		row, ok := trigger.Find(rows, t)
		if !ok || row.Paused == 1 {
			continue
		}
		input := manifest.TriggerInput(t, done.ID)
		if c := m.Command(t.Command); c != nil && manifest.ObjectOf(c.Input).Types()["record"] == "integer" && input["record"] == nil {
			if record := s.recordOf(ctx, done); record != 0 {
				input["record"] = record
			}
		}
		if _, err := s.Start(ctx, row, input, done.ID); err != nil {
			slog.Error("after trigger", "project", p.Name, "command", t.Command, "after", done.ID, "err", err)
			text := fmt.Sprintf("deck did not start %s after process #%d of %s: %v", t.Command, done.ID, done.Command, err)
			if err := s.Failures.Tell(ctx, process.FailureOf(done, process.FailureIncident, process.IncidentAfter, text), ""); err != nil {
				errs = append(errs, err)
				continue
			}
			why := "it could not start"
			if r := (*gateway.Denial)(nil); errors.As(err, &r) {
				why = r.Owner
			}
			title := docs.Titles(registry.WithLang(ctx, "en"), s.St.Q, p.WorkspaceID)(p.ID)
			note := store.DeckNote{CreatedAt: store.Time(s.St.Now()), ProjectID: p.ID,
				Text: fmt.Sprintf("%s did not go on: %s", title, why), Details: text, Title: title}
			errs = append(errs, s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
				// A process heard again, after another hook of it failed, has its note already: its details name it.
				if had, err := store.HasDeckNote(ctx, q, note); err != nil || had {
					return err
				}
				return store.AddDeckNote(ctx, q, note)
			}))
		}
	}
	return errors.Join(errs...)
}

// recordOf is the record a finished process worked on: the record of its input, else the one record it created.
func (s *Service) recordOf(ctx context.Context, p db.Process) int64 {
	if record := process.RecordOf(p.Input); record != 0 {
		return record
	}
	ids, err := s.St.Q.CreatedRecords(ctx, db.CreatedRecordsParams{ProcessID: store.ID(p.ID), ProjectID: p.ProjectID})
	if err != nil || len(ids) != 1 {
		return 0
	}
	return ids[0]
}
