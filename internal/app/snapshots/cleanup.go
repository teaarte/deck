package snapshots

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"deck2/internal/home"
	"deck2/internal/provider/claudecode"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Daily takes a snapshot when the newest is a day old, trying at most once an hour, and runs the cleanup
// once a day by the deck clock, each on its own.
func (s *Service) Daily(ctx context.Context, now time.Time) {
	s.weigh(ctx, now)
	old, _ := filepath.Glob(filepath.Join(s.Home.Backups(), "deck-*.tar.gz"))
	slices.Sort(old)
	due := true
	if len(old) > 0 {
		stamp := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(old[len(old)-1]), "deck-"), ".tar.gz")
		t, err := time.Parse(home.SnapshotLayout, stamp)
		due = err != nil || now.Sub(t) >= 24*time.Hour
	}
	if due && now.Sub(s.snapTried) >= time.Hour {
		s.snapTried = now
		if _, err := s.Snapshot(ctx); err != nil {
			slog.Error("daily snapshot", "err", err)
		}
	}
	if now.Sub(s.cleaned) >= 24*time.Hour {
		s.cleaned = now
		s.cleanup(ctx, now)
	}
}

// thumbsKept is how long a light copy of a picture of a data folder stays; one asked for again is made again.
const thumbsKept = 30 * 24 * time.Hour

// cleanup removes expired records, files left without an owner, stale uploads, old journal rows and notify
// lines, caches of modules and old agent work folders, and cuts the input and result of old runs.
func (s *Service) cleanup(ctx context.Context, now time.Time) {
	s.Expire(ctx, now)
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		ws, err := q.ListWorkspaces(ctx)
		if err != nil {
			return err
		}
		for _, w := range ws {
			if err := purgeWorkspace(ctx, q, w, now); err != nil {
				return err
			}
		}
		if err := q.PurgeOrphanFiles(ctx); err != nil {
			return err
		}
		if err := q.PurgeTrash(ctx, now.Add(-24*time.Hour).Unix()); err != nil {
			return err
		}
		return q.PurgeStaleUploads(ctx, store.Time(now.Add(-24*time.Hour)))
	})
	if err != nil {
		slog.Error("purge files", "err", err)
	}
	s.keep(ctx, now)
	left, _ := filepath.Glob(filepath.Join(s.Home.Files(), home.TempPattern))
	for _, f := range left {
		if fi, err := os.Stat(f); err == nil && now.Sub(fi.ModTime()) > 24*time.Hour {
			_ = os.Remove(f)
		}
	}
	thumbs, _ := filepath.Glob(filepath.Join(s.Home.Thumbs(), "*"))
	for _, f := range thumbs {
		if fi, err := os.Stat(f); err == nil && now.Sub(fi.ModTime()) > thumbsKept {
			_ = os.Remove(f)
		}
	}
	s.tidyWork(ctx, now)
	runs, _ := os.ReadDir(s.Home.Runs())
	for _, r := range runs {
		id, err := strconv.ParseInt(r.Name(), 10, 64)
		if err != nil {
			continue
		}
		p, err := s.St.Q.GetProcess(ctx, id)
		if errors.Is(err, sql.ErrNoRows) || err == nil && p.FinishedAt.Valid && p.FinishedAt.String < store.Time(now.Add(-workKept)) {
			_ = os.RemoveAll(filepath.Join(s.Home.Runs(), r.Name()))
		}
	}
}

// purgeWorkspace removes by the workspace's terms of keeping the rows of no module's own: deleted chat topics with
// their summaries by keep_deleted_days; the journal of calls and spend and the feed's notes by keep_runs_days. spec: OPS-018
func purgeWorkspace(ctx context.Context, q *db.Queries, ws int64, now time.Time) error {
	deleted := store.At(now.Add(-days(settings.Keep(ctx, q, ws, 0, "keep_deleted_days"))))
	if err := q.PurgeTopicSummaries(ctx, db.PurgeTopicSummariesParams{WorkspaceID: ws, Before: deleted}); err != nil {
		return err
	}
	if err := q.PurgeDeletedTopics(ctx, db.PurgeDeletedTopicsParams{WorkspaceID: ws, Before: deleted}); err != nil {
		return err
	}
	journal := store.Time(now.Add(-days(settings.Keep(ctx, q, ws, 0, "keep_runs_days"))))
	return errors.Join(q.PurgeOldToolCalls(ctx, db.PurgeOldToolCallsParams{WorkspaceID: ws, Before: journal}),
		q.PurgeOldLLMCalls(ctx, db.PurgeOldLLMCallsParams{WorkspaceID: ws, Before: journal}),
		q.PurgeOldNotes(ctx, db.PurgeOldNotesParams{WorkspaceID: ws, Before: journal}))
}

// listedMark marks a workspace whose first pass of the terms of keeping only listed what they remove, by its time.
const listedMark = "keeping_listed"

// errListed takes back a pass of the terms of keeping that only counts.
var errListed = errors.New("listed only")

// kept counts what the terms of keeping removed, or would remove, by group.
type kept struct{ undo, runs, shrunk, documents, topics, asks, transcripts int64 }

func days(n int64) time.Duration { return time.Duration(n) * 24 * time.Hour }

// keep applies the terms of keeping of each module, its own or its workspace's; the first pass of a workspace only
// lists in Today what it would remove, and removes from the next day. spec: OPS-018
func (s *Service) keep(ctx context.Context, now time.Time) {
	ps, err := s.St.Q.ListProjects(ctx)
	if err != nil {
		slog.Error("terms of keeping", "err", err)
		return
	}
	by := map[int64][]db.Project{}
	for _, p := range ps {
		by[p.WorkspaceID] = append(by[p.WorkspaceID], p)
	}
	for ws, projects := range by {
		listed, err := s.St.Q.GetMark(ctx, db.GetMarkParams{WorkspaceID: ws, Name: listedMark})
		only := errors.Is(err, sql.ErrNoRows)
		if err != nil && !only {
			slog.Error("terms of keeping", "workspace", ws, "err", err)
			continue
		}
		if t, err := store.ParseTime(listed); !only && err == nil && now.Sub(t) < 24*time.Hour {
			continue
		}
		var n kept
		var gone []int64
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			n, gone = kept{}, nil
			for _, p := range projects {
				ids, err := keepModule(ctx, q, p, now, &n)
				if err != nil {
					return err
				}
				gone = append(gone, ids...)
			}
			// Documents of no module keep by the term of the workspace.
			d, err := q.PurgeDeletedDocuments(ctx, db.PurgeDeletedDocumentsParams{WorkspaceID: ws,
				Before: store.Time(now.Add(-days(settings.Keep(ctx, q, ws, 0, "keep_deleted_days"))))})
			n.documents += d
			if err == nil && only {
				return errListed
			}
			return err
		})
		if err != nil && !errors.Is(err, errListed) {
			slog.Error("terms of keeping", "workspace", ws, "err", err)
			continue
		}
		// The folders of runs go only with the rows a committed pass removed.
		for _, id := range gone {
			if !only {
				_ = os.RemoveAll(filepath.Join(s.Home.Runs(), strconv.FormatInt(id, 10)))
			}
		}
		for _, p := range projects {
			n.transcripts += s.transcripts(ctx, p, now, only)
		}
		if only {
			s.listKept(ctx, ws, projects, now, n)
		}
	}
}

// keepModule applies the terms of keeping of one module in the transaction of q, adding what goes to n; the ids are
// of the runs of triggers gone.
func keepModule(ctx context.Context, q *db.Queries, p db.Project, now time.Time, n *kept) ([]int64, error) {
	before := func(name string) string {
		return store.Time(now.Add(-days(settings.Keep(ctx, q, p.WorkspaceID, p.ID, name))))
	}
	undo, err := q.CutUndoCopies(ctx, db.CutUndoCopiesParams{ProjectID: p.ID, Before: before("keep_undo_days")})
	if err != nil {
		return nil, err
	}
	gone, err := q.PurgeTriggerRuns(ctx, db.PurgeTriggerRunsParams{ProjectID: p.ID,
		Kept: settings.Keep(ctx, q, p.WorkspaceID, p.ID, "keep_trigger_runs")})
	if err != nil {
		return nil, err
	}
	docs, err := q.PurgeDeletedDocuments(ctx, db.PurgeDeletedDocumentsParams{WorkspaceID: p.WorkspaceID, ProjectID: store.ID(p.ID),
		Before: before("keep_deleted_days")})
	if err != nil {
		return nil, err
	}
	// A run past its term keeps its row with the start of its input and result; revisions of documents stay whole.
	shrunk, err := q.CutOldProcesses(ctx, db.CutOldProcessesParams{ProjectID: p.ID, Before: before("keep_runs_days")})
	if err != nil {
		return nil, err
	}
	asks, err := q.CutOldAsks(ctx, db.CutOldAsksParams{ProjectID: p.ID, Before: before("keep_runs_days")})
	if err != nil {
		return nil, err
	}
	n.undo, n.runs, n.shrunk = n.undo+undo, n.runs+int64(len(gone)), n.shrunk+shrunk
	n.documents, n.asks = n.documents+docs, n.asks+asks
	if p.Builtin == 0 {
		return gone, nil
	}
	// The chat is the master's: a topic untouched past its term keeps only its summary.
	topics, err := q.ListStaleTopics(ctx, db.ListStaleTopicsParams{WorkspaceID: p.WorkspaceID, Before: before("keep_topics_days"), MasterID: p.ID})
	if err != nil {
		return nil, err
	}
	for _, t := range topics {
		if err := q.CutTopic(ctx, t); err != nil {
			return nil, err
		}
		if _, err := q.ArchiveTopic(ctx, db.ArchiveTopicParams{Archived: 1, ID: t}); err != nil {
			return nil, err
		}
	}
	n.topics += int64(len(topics))
	return gone, nil
}

// transcripts removes the transcripts the CLIs keep in the homes of a module past its term, but a session an open
// process holds, or only counts them; how many.
func (s *Service) transcripts(ctx context.Context, p db.Project, now time.Time, only bool) int64 {
	held, err := s.St.Q.HeldSessions(ctx, p.ID)
	if err != nil {
		slog.Error("sessions held", "project", p.ID, "err", err)
		return 0
	}
	before := now.Add(-days(settings.Keep(ctx, s.St.Q, p.WorkspaceID, p.ID, "keep_transcripts_days")))
	var n int64
	for _, t := range claudecode.Transcripts(s.Home, p.ID) {
		at := time.Time{}
		for _, name := range t.Names {
			at = newest(filepath.Join(t.Dir, name), at)
		}
		if slices.Contains(held, t.Session) || !at.Before(before) {
			continue
		}
		n++
		if only {
			continue
		}
		if err := home.RemoveIn(t.Dir, t.Names); err != nil {
			slog.Error("remove a transcript", "project", p.ID, "session", t.Session, "err", err)
		}
	}
	return n
}

// listKept tells the owner in Today what the terms of keeping remove from the next day, and marks the workspace.
func (s *Service) listKept(ctx context.Context, ws int64, projects []db.Project, now time.Time, n kept) {
	master := slices.IndexFunc(projects, func(p db.Project) bool { return p.Builtin == 1 })
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := q.SetMark(ctx, db.SetMarkParams{WorkspaceID: ws, Name: listedMark, Value: store.Time(now)}); err != nil {
			return err
		}
		if master < 0 || n == (kept{}) {
			return nil
		}
		return store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(now), ProjectID: projects[master].ID, Text: fmt.Sprintf(
			"From tomorrow the terms of keeping remove: %d copies to undo changes made without you, %d runs of triggers, %d old runs kept as their summaries, %d deleted documents, %d chat topics kept as their summaries, %d payloads of closed asks, %d transcripts of agents; Settings, Keeping sets the terms",
			n.undo, n.runs, n.shrunk, n.documents, n.topics, n.asks, n.transcripts)})
	})
	if err != nil {
		slog.Error("list what the terms of keeping remove", "workspace", ws, "err", err)
	}
}
