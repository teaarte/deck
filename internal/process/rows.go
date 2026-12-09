package process

import (
	"context"
	"log/slog"

	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// rows writes, for the gateway, the marks and the ceiling of the row of a process, of which process is the one writer.
type rows struct{ r *Runner }

func (w rows) MarkRead(ctx context.Context, q *db.Queries, process int64, text string, from untrusted.From) error {
	return mark(ctx, q, process, text, from)
}

func (w rows) MarkWrote(ctx context.Context, q *db.Queries, process int64) error {
	return q.MarkProcessWrote(ctx, process)
}

// Ceiling pauses the ceiling of a process while its calls wait for the owner and runs it again after; a call cut
// by deck's stop leaves it paused, as a crash would, for the resume to settle.
func (w rows) Ceiling(ctx context.Context, process int64, paused bool) {
	if !paused && w.r.ctx.Err() != nil {
		return
	}
	now := w.r.now().UnixMilli()
	err := w.r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if paused {
			return q.PauseCeiling(ctx, db.PauseCeilingParams{Now: now, ID: process})
		}
		return q.StartCeiling(ctx, db.StartCeilingParams{Now: now, ID: process})
	})
	if err != nil {
		slog.Error("the ceiling of a process", "process", process, "paused", paused, "err", err)
	}
}
