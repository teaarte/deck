package asks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"deck2/internal/ask"
	"deck2/internal/process"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// Hook hands the master an answer of the owner that its process did not act on: the process asked last, got
// the answer or not, and ended with nothing; the owner's feed says so.
func (s *Service) Hook() process.Hook { return answers{s: s} }

type answers struct {
	process.NoHook
	s *Service
}

func (h answers) Closed(ctx context.Context, p db.Process) error {
	if p.State != process.StateDone || p.Result != process.Empty || p.Kind != process.KindAgent {
		return nil
	}
	last, err := h.s.St.Q.LastAskOfProcess(ctx, store.ID(p.ID))
	if errors.Is(err, sql.ErrNoRows) || err == nil && (last.Kind != ask.KindQuestion || last.State != ask.StateAnswered) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.s.unheard(ctx, p, last, "it ended without doing anything after it")
}

// unheard hands the master an answer of the owner p did not act on, as a failure, and tells the owner's feed; the
// answer counts as delivered. An answer to the master's own process stays in its chat.
func (s *Service) unheard(ctx context.Context, p db.Process, a db.Ask, why string) error {
	proj, err := s.St.Q.GetProject(ctx, p.ProjectID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (proj.Builtin == 1 || p.Trial == 1) {
		return nil
	}
	if err != nil {
		return err
	}
	who := fmt.Sprintf("process #%d (%s.%s)", p.ID, proj.Name, p.Command)
	answer := answered(a.Answer)
	told, err := store.TxGet(s.St, context.WithoutCancel(ctx), func(ctx context.Context, q *db.Queries) (bool, error) {
		// A close heard again after a crash tells the master once.
		if n, err := q.TellUnheard(ctx, db.TellUnheardParams{ID: a.ID, Now: store.Time(s.St.Now())}); err != nil || n == 0 {
			return false, err
		}
		if n, err := q.DeliverAsk(ctx, db.DeliverAskParams{ID: a.ID, Now: store.Time(s.St.Now())}); err != nil || n == 0 && !a.DeliveredAt.Valid {
			return false, err
		}
		return true, store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(s.St.Now()), ProjectID: proj.ID,
			Text: fmt.Sprintf("%s ended with nothing after your answer %q.", who, untrusted.Cut(answer, 200))})
	})
	if err != nil || !told {
		return err
	}
	text := fmt.Sprintf("the owner answered a question of %s and %s; question %s, answer %s",
		who, why, untrusted.Line(a.Text, 500), untrusted.Line(answer, 500))
	return s.Failures.Tell(ctx, process.FailureOf(p, process.FailureUnheard, "", text), "")
}

// answered is the answer to a question as text: the answer to each question of a JSON object, else as it is.
func answered(raw string) string {
	var byQuestion map[string]string
	if json.Unmarshal([]byte(raw), &byQuestion) != nil || len(byQuestion) == 0 {
		return raw
	}
	parts := []string{}
	for _, k := range slices.Sorted(maps.Keys(byQuestion)) {
		parts = append(parts, byQuestion[k])
	}
	return strings.Join(parts, "; ")
}
