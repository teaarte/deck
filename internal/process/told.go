package process

import (
	"context"
	"slices"
	"strings"
	"time"

	"deck2/internal/ask"
	"deck2/internal/gateway"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// told names the answers, expiries and remarks a resume carries; they count as delivered once the provider
// has the turn.
type told struct {
	Asks    []int64 `json:"asks,omitempty"`
	Remarks []int64 `json:"remarks,omitempty"`
}

func (t told) mark(ctx context.Context, q *db.Queries, now time.Time) error {
	for _, id := range t.Asks {
		if _, err := q.DeliverAsk(ctx, db.DeliverAskParams{ID: id, Now: store.Time(now)}); err != nil {
			return err
		}
	}
	for _, id := range t.Remarks {
		if err := q.MarkRemarkDelivered(ctx, db.MarkRemarkDeliveredParams{ID: id, Now: store.Time(now)}); err != nil {
			return err
		}
	}
	return nil
}

func (t told) add(more told) told {
	return told{Asks: append(t.Asks, more.Asks...), Remarks: append(t.Remarks, more.Remarks...)}
}

// remarksText is what the owner wrote to a process in the remarks named, for a fresh session that takes them.
func (r *Runner) remarksText(ctx context.Context, processID int64, ids []int64) string {
	remarks, _ := r.st.Q.ListUndeliveredRemarks(ctx, processID)
	var b strings.Builder
	for _, m := range remarks {
		if slices.Contains(ids, m.ID) {
			b.WriteString("\n" + remarkText(m) + "\n")
		}
	}
	return b.String()
}

// remarkText is a message to a process as it reads it: the owner's, deck's own, such as another call for its record, or
// one of a process above it, whose text names it.
func remarkText(m db.ProcessRemark) string {
	if m.Author == RemarkByDeck || m.Author == RemarkByProcess {
		return strings.TrimSpace(m.Text)
	}
	return "The owner wrote while you worked:\n" + strings.TrimSpace(m.Text)
}

// NoAnswer is what deck tells an agent whose question the owner left past its term.
const NoAnswer = "The owner did not answer your question in time:"

// RemarkByDeck is the author of a message deck gives a process itself.
const RemarkByDeck = "deck"

// RemarkByProcess is the author of a message a process sent to one it started, at any depth.
const RemarkByProcess = "process"

// untold is what a process has not been told yet: decisions with what deck made of a call, and remarks.
type untold struct {
	asks    []askRow
	remarks []db.ProcessRemark
}

// askRow is an untold ask with what its frozen call gave, held while deck holds it in memory.
type askRow struct {
	db.ListUndeliveredAsksRow
	answer gateway.Outcome
	held   bool
}

func (r *Runner) untold(ctx context.Context, processID int64) (untold, error) {
	rows, err := r.st.Q.ListUndeliveredAsks(ctx, processID)
	if err != nil {
		return untold{}, err
	}
	asks := make([]askRow, len(rows))
	for i, row := range rows {
		asks[i].ListUndeliveredAsksRow = row
		asks[i].answer, asks[i].held = r.gw.Answer(row.Ask.ID)
	}
	remarks, err := r.st.Q.ListUndeliveredRemarks(ctx, processID)
	return untold{asks, remarks}, err
}

func (u untold) empty() bool { return len(u.asks) == 0 && len(u.remarks) == 0 }

// forTheOwner says a process the owner still owes an answer is told only by processes: their messages are no answer
// and come with the owner's.
func (r *Runner) forTheOwner(ctx context.Context, processID int64, u untold) bool {
	if !u.byProcesses() {
		return false
	}
	open, err := r.st.Q.ListOpenAsksOfProcess(ctx, processID)
	return err != nil || len(open) > 0
}

// byProcesses says all that is untold are messages of processes, none of the owner or deck.
func (u untold) byProcesses() bool {
	return len(u.asks) == 0 && !slices.ContainsFunc(u.remarks, func(m db.ProcessRemark) bool { return m.Author != RemarkByProcess })
}

func (u untold) ids() told {
	var t told
	for _, a := range u.asks {
		t.Asks = append(t.Asks, a.Ask.ID)
	}
	for _, m := range u.remarks {
		t.Remarks = append(t.Remarks, m.ID)
	}
	return t
}

// except leaves out what a resume already carries, and asks of a kind.
func (u untold) except(t told, skip func(db.Ask) bool) untold {
	var out untold
	for _, a := range u.asks {
		if (skip == nil || !skip(a.Ask)) && !slices.Contains(t.Asks, a.Ask.ID) {
			out.asks = append(out.asks, a)
		}
	}
	for _, m := range u.remarks {
		if !slices.Contains(t.Remarks, m.ID) {
			out.remarks = append(out.remarks, m)
		}
	}
	return out
}

func (u untold) message() string {
	var b strings.Builder
	if u.byProcesses() {
		b.WriteString("deck: a process above you wrote to you.\n")
	} else {
		b.WriteString("deck: the owner has responded to what you were waiting for.\n")
	}
	for _, m := range u.remarks {
		b.WriteString("- " + remarkText(m) + "\n")
	}
	for _, row := range u.asks {
		a := row.Ask
		what := untrusted.Line(a.Text, 600)
		turn := a.Kind == ask.KindCall && gateway.TurnMakes(a.Payload)
		switch {
		case ask.Provider(a):
		case a.Kind == ask.KindCall && gateway.StartNeeds(a.Payload):
		case turn && a.State == ask.StateAnswered && a.Answer == gateway.AllowWork:
			b.WriteString("- Allowed for this work: " + what + ". Make the call again; calls of this tool go through for the rest of this work.\n")
		case turn && a.State == ask.StateAnswered && a.Answer == "allow":
			b.WriteString("- Allowed: " + what + ". Make exactly the same call again; it will go through.\n")
		case turn && a.State == ask.StateAnswered:
			b.WriteString("- Rejected: " + what + ". " + gateway.RejectMessage(a.Answer) + "\n")
		case turn:
			b.WriteString("- Expired: " + what + ". The call was not made.\n")
		case a.Kind == ask.KindQuestion && a.State == ask.StateAnswered:
			b.WriteString("- Question: " + untrusted.Line(a.Text, 1000) + "\n" + untrusted.Value("Answer", a.Answer, 500) + "\n")
		case a.Kind == ask.KindQuestion && a.State == ask.StateExpired:
			b.WriteString("- " + NoAnswer + " " + untrusted.Line(a.Text, 1000) + "\nGo on without the answer: decide what you " +
				"can yourself and finish with what you have, saying in your result what you assumed and what is left for the owner.\n")
		case a.Kind == ask.KindCall && a.State == ask.StateAnswered && row.Made:
			b.WriteString("- Allowed: " + what + ". deck made this call for you; do not make it again yourself. " + row.outcome() + "\n")
		case a.Kind == ask.KindCall && a.State == ask.StateAnswered:
			b.WriteString("- Rejected: " + what + ". " + gateway.RejectMessage(a.Answer) + "\n")
		case a.Kind == ask.KindCall:
			b.WriteString("- Expired: " + what + ". The owner did not answer in time; the call was not made.\n")
		case a.Kind == ask.KindUnknown && a.Answer == ask.UnknownRetry:
			b.WriteString("- The owner had deck retry a call of unknown outcome. " + row.outcome() + "\n")
		case a.Kind == ask.KindSignIn && a.State == ask.StateAnswered:
			b.WriteString("- The owner signed in: " + what + " Go on with the site.\n")
		case a.Kind == ask.KindUnknown:
			b.WriteString("- " + what + " The owner counts it as done; do not make it again.\n")
		default:
			b.WriteString("- Expired without an answer: " + what + "\n")
		}
	}
	b.WriteString("Continue the task.")
	return b.String()
}
