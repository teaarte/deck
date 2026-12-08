package asks

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"deck2/internal/ask"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// The times Later offers: in an hour, this evening, tomorrow morning. spec: SCR-036
const (
	LaterHour    = "hour"
	LaterEvening = "evening"
	LaterMorning = "morning"
)

// The hours of the owner's clock this evening and tomorrow morning come at.
const (
	eveningHour = 19
	morningHour = 9
)

type askLaterIn struct {
	Ask   int64  `type:"ask" desc:"Ask id"`
	Until string `opt:"" desc:"When it comes back: hour, evening (19:00) or morning (9:00) of the owner's clock; morning without one"`
}

// askLater sets an ask aside until the time the owner picked; it keeps its own term.
func (s *Service) askLater(ctx context.Context, act registry.Actor, in askLaterIn) (any, error) {
	q, err := s.St.Q.GetAsk(ctx, in.Ask)
	if errors.Is(err, sql.ErrNoRows) || err == nil && q.WorkspaceID != act.Workspace {
		return nil, registry.NotFound("no ask %d", in.Ask)
	}
	if err != nil {
		return nil, err
	}
	now := s.St.Now()
	until := laterAt(now.In(settings.Zone(ctx, s.St.Q, act.Workspace)), in.Until)
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		n, err := q.SetAskLater(ctx, db.SetAskLaterParams{Until: store.Time(until), ID: in.Ask})
		if err == nil && n == 0 {
			err = ask.ErrNotOpen
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	// The asks of its subject, one for the owner, go aside with it.
	if key, _ := s.subject(ctx, q); key != "" {
		open, err := s.St.Q.ListWorkspaceOpenAsks(ctx, act.Workspace)
		if err != nil {
			return nil, err
		}
		for _, o := range open {
			if k, _ := s.subject(ctx, o); o.ID != q.ID && k == key {
				if err := s.St.Tx(ctx, func(ctx context.Context, tq *db.Queries) error {
					_, err := tq.SetAskLater(ctx, db.SetAskLaterParams{Until: store.Time(until), ID: o.ID})
					return err
				}); err != nil {
					return nil, err
				}
			}
		}
	}
	return map[string]any{"ask": in.Ask, "later_until": store.Time(until)}, nil
}

// laterAt is when an ask set aside at now comes back: in an hour, or at the next evening or morning hour of now's zone.
func laterAt(now time.Time, until string) time.Time {
	hour := morningHour
	switch until {
	case LaterHour:
		return now.Add(time.Hour)
	case LaterEvening:
		hour = eveningHour
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if !at.After(now) {
		at = time.Date(now.Year(), now.Month(), now.Day()+1, hour, 0, 0, 0, now.Location())
	}
	return at
}

// aside says an ask is set aside at now: the island, the count, Today and the chat leave it out.
func aside(q db.Ask, now time.Time) bool {
	return q.LaterUntil.Valid && q.LaterUntil.String > store.Time(now)
}

// Back brings the asks set aside whose time came back, once; their change tells the clients, and nothing is pushed.
func (s *Service) Back(ctx context.Context, now time.Time) {
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		_, err := q.BringAsksBack(ctx, store.Time(now))
		return err
	})
	if err != nil && ctx.Err() == nil {
		slog.Error("bring asks set aside back", "err", err)
	}
}

func (s *Service) laterCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("ask_later", "Later",
			"Sets what waits for the owner aside until a time: in an hour, this evening or tomorrow morning. Until then it is out of the island, the count, Today and the chat on every device; it comes back once, with no push, and keeps its own term.",
			registry.OwnerOnly, s.askLater).Stays().NoTokens().Enum("until", LaterHour, LaterEvening, LaterMorning),
	}
}
