package asks

import (
	"context"
	"log/slog"
	"slices"

	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/store/db"
)

// quiet are the topics no subject of a frozen call follows; the rest may change one.
var quiet = []string{events.Processes, events.Log, events.Usage, events.Health, events.Feed, events.Chat, events.Collection, events.Files, events.Calls, events.Shown}

// Follow settles the calls waiting for the owner after any change their subjects may follow, in the background.
func (s *Service) Follow(bus *events.Bus) {
	topics := slices.DeleteFunc(slices.Clone(events.Topics), func(t string) bool { return slices.Contains(quiet, t) })
	bus.Follow(s.Go, topics, func(ctx context.Context, _ int64, _ []string) { s.Settle(ctx) })
}

// Settle closes the calls waiting for the owner that deck need not ask about any more, one in force already as done,
// one whose subject changed as out of date, each caller hearing it; and keeps the ask of each draft as it stands.
func (s *Service) Settle(ctx context.Context) {
	open, err := s.St.Q.ListOpenCallAsks(ctx)
	for _, a := range open {
		if _, e := s.settle(ctx, a, false); e != nil {
			err = e
		}
	}
	if e := s.drafts(ctx); e != nil {
		err = e
	}
	if err != nil && ctx.Err() == nil {
		slog.Error("settle asks", "err", err)
	}
}

// settle closes one call waiting for the owner when deck need not ask about it any more, and says what it became;
// answering probes what only a call out tells.
func (s *Service) settle(ctx context.Context, a db.Ask, answering bool) (int, error) {
	switch got := s.Gateway.Freshness(ctx, a, answering); got {
	case gateway.InForce:
		closed, err := s.Gateway.Done(ctx, a)
		if closed {
			s.LateAnswer(ctx, a)
			return got, err
		}
		return gateway.AsAsked, err
	case gateway.Refused:
		closed, err := s.Gateway.Refuse(ctx, a)
		if closed {
			return got, err
		}
		return gateway.AsAsked, err
	case gateway.Changed:
		// A save of a document is not lost: its text waits as deck's proposal, held with its close. spec: GATE-015
		closed, id, err := s.Gateway.Stale(ctx, a)
		switch {
		case !closed:
			return gateway.AsAsked, err
		case id != 0:
			return proposed, err
		}
		return got, err
	}
	return gateway.AsAsked, nil
}

// proposed is a stale request to save a document whose text deck keeps as its proposal.
const proposed = -1
