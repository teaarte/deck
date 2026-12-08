package asks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

// drafts keeps one open ask for each draft whose manifest loads, at that manifest's revision: a draft without one
// gets it, and the ask of a module enabled, deleted or at an older revision closes. spec: SCR-041, GATE-036
func (s *Service) drafts(ctx context.Context) error {
	ps, err := s.St.Q.ListProjects(ctx)
	if err != nil {
		return err
	}
	ids := map[int64]bool{}
	for _, p := range ps {
		if p.Status == store.ProjectDraft {
			ids[p.ID] = true
		}
	}
	ws, err := s.St.Q.ListWorkspaces(ctx)
	if err != nil {
		return err
	}
	for _, w := range ws {
		open, err := s.St.Q.ListWorkspaceOpenAsks(ctx, w)
		if err != nil {
			return err
		}
		for _, a := range open {
			if a.Kind == ask.KindEnable && a.ProjectID.Valid {
				ids[a.ProjectID.Int64] = true
			}
		}
	}
	for id := range ids {
		if due, err := draftAsk(ctx, s.St.Q, id, time.Time{}); err != nil || !due {
			if err != nil {
				return err
			}
			continue
		}
		if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			_, err := draftAsk(ctx, q, id, s.St.Now())
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// draftAsk says whether the asks of project id are not as its state wants them, and, with a time to write at, puts
// them so: one open ask at the revision of a draft's manifest, none for a module enabled or gone.
func draftAsk(ctx context.Context, q *db.Queries, id int64, now time.Time) (bool, error) {
	var rev int64
	p, err := q.GetProject(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return false, err
	case p.Status == store.ProjectDraft:
		if m, err := docs.Manifest(ctx, q, p); err == nil {
			rev = m.Revision
		}
	}
	open, err := q.ListOpenProjectAsks(ctx, store.ID(id))
	if err != nil {
		return false, err
	}
	var kept bool
	var stale []db.Ask
	for _, a := range open {
		if a.Kind != ask.KindEnable {
			continue
		}
		if pl, err := ask.Decode[ask.Enable](a.Payload); err == nil && rev != 0 && pl.Revision == rev && !kept {
			kept = true
			continue
		}
		stale = append(stale, a)
	}
	due := len(stale) > 0 || rev != 0 && !kept
	if !due || now.IsZero() {
		return due, nil
	}
	answer := ask.Enabled
	if rev != 0 && !kept {
		raw, _ := json.Marshal(ask.Enable{Revision: rev})
		a, err := ask.ForProject(ctx, q, p.WorkspaceID, p.ID, 0, ask.KindEnable, "Enable "+p.Name, string(raw), time.Time{})
		if err != nil {
			return false, err
		}
		answer = fmt.Sprintf("%s%d", ask.Replaced, a.ID)
	} else if p.Status == store.ProjectDraft {
		answer = ask.Stale
	}
	for _, a := range stale {
		if _, err := q.AnswerAsk(ctx, db.AnswerAskParams{Answer: answer, Now: store.Time(now), ID: a.ID}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// draftView is what the card of a draft says of it, as project_draft_list gives it.
type draftView struct {
	Title, Description, Lacks string
	Grants, First             []string
}

// draft is the ask of a draft in the words of lang, read from the card of the draft: enable it, headed by its title,
// why it is its description, what changes the rights enabling grants, and what it still lacks under its details.
func (s *Service) draft(ctx context.Context, act registry.Actor, lang string, r askView) askView {
	ws := words.In(lang)
	tr := func(text string) string { return manifest.TrText(ws, text) }
	var d draftView
	if s.Gateway != nil {
		raw, _ := json.Marshal(map[string]any{"project": r.Project})
		if got, err := s.Gateway.Call(registry.WithLang(ctx, lang), gateway.Call{Who: act, Command: registry.Deck("project_draft_list"),
			Input: raw, Inside: true}); err == nil {
			var ds []draftView
			if b, err := json.Marshal(got); err == nil && json.Unmarshal(b, &ds) == nil && len(ds) == 1 {
				d = ds[0]
			}
		}
	}
	title := d.Title
	if title == "" {
		title = r.Project
	}
	r.Headline = fmt.Sprintf(tr("Enable %s"), title)
	r.What, r.Why, r.Details = r.Headline, d.Description, d.Lacks
	lines := d.Grants
	if len(d.First) > 0 {
		lines = append(lines, fmt.Sprintf(tr("asks you the first time: %s"), strings.Join(d.First, ", ")))
	}
	r.Change = strings.Join(lines, "\n")
	return r
}

// enableButtons are those of a draft's ask: enable it at the revision asked, with the owner's fresh passkey, or
// review it on its screen first.
func enableButtons(r askView) []*manifest.Press {
	pl, _ := ask.Decode[ask.Enable](r.Payload)
	yes := manifest.Call("enable", registry.Deck("project_enable"), map[string]any{"project": r.Project, "revision": pl.Revision})
	yes.Primary = true
	review := &manifest.Press{Verb: "review", Screen: "draft", Params: map[string]any{"project": r.Project, "revision": pl.Revision}}
	return []*manifest.Press{yes, review}
}
