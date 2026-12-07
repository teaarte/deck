package frame

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// widgetRole is the role of the models that make the look of a module's widget; the master's model without one.
const widgetRole = "widget"

// widgetModels gives the model of the role widget for a module, else for the workspace; empty for the master's.
func (s *Service) widgetModels(ctx context.Context, workspace int64) func(project int64) string {
	as, _ := s.St.Q.ListAssignments(ctx, workspace)
	first := map[int64]string{}
	for _, a := range as {
		var models []string
		if a.Role == widgetRole && a.Command == "" && json.Unmarshal([]byte(a.Models), &models) == nil && len(models) > 0 {
			first[a.ProjectID.Int64] = models[0]
		}
	}
	return func(project int64) string {
		if m, ok := first[project]; ok {
			return m
		}
		return first[0]
	}
}

// lookOf gives the button of a module's card that asks the master in the chat for the look of its widget, a skin, on
// the model of the role widget for the module, else for the workspace, else the master's.
func (s *Service) lookOf(ctx context.Context, workspace int64, deckWords map[string]string) func(project int64) *manifest.Press {
	model := s.widgetModels(ctx, workspace)
	return func(project int64) *manifest.Press {
		params := map[string]any{"text": manifest.Tr(deckWords, "Make the look of the widget of this module, a skin in the theme deck wears.")}
		if m := model(project); m != "" {
			params["model"] = m
		}
		return &manifest.Press{Label: manifest.Tr(deckWords, "Deki makes its look"), Icon: "sparkles",
			Command: registry.Deck("chat_send"), Params: params, Chat: true}
	}
}

// Reskin starts the master's command on a revision of the worn theme once for each module's widget that has a skin,
// on the model of the role widget; the key of the widget, theme and revision keeps it to one run. spec: SCR-035
func (s *Service) Reskin(ctx context.Context, workspace int64, theme string, revision int64) {
	mp, err := access.Master(ctx, s.St.Q, workspace)
	if err != nil || mp.Paused == 1 {
		return
	}
	mm, err := docs.Manifest(ctx, s.St.Q, mp)
	if err != nil {
		return
	}
	command := mm.EventCommand(manifest.OnTheme)
	if mm.Command(command) == nil {
		return
	}
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, workspace)
	if err != nil {
		slog.Error("reskin: list the projects", "workspace", workspace, "err", err)
		return
	}
	model := s.widgetModels(ctx, workspace)
	for _, p := range ps {
		m, err := docs.Manifest(ctx, s.St.Q, p)
		if err != nil || m.Widget == nil || p.Paused == 1 {
			continue
		}
		if skin, err := docs.CurrentText(ctx, s.St.Q, docs.ProjectScope(p), docs.KindDoc, docs.SkinName(m.Widget.Name)); err != nil || skin == "" {
			continue
		}
		key := fmt.Sprintf("skin:%d.%s.%s.%d", p.ID, m.Widget.Name, theme, revision)
		_, err = s.St.Q.FindKeyedProcess(ctx, db.FindKeyedProcessParams{ProjectID: mp.ID, Command: command, RetryKey: key})
		if !errors.Is(err, sql.ErrNoRows) {
			continue
		}
		in := map[string]any{"project": p.Name, "widget": m.Widget.Name, "theme": theme, "revision": revision}
		if md := model(p.ID); md != "" {
			in["model"] = md
		}
		if _, err := s.Start(ctx, mp.ID, mm, command, in, process.Origin{Key: key}); err != nil {
			slog.Error("reskin: start the master", "project", p.Name, "err", err)
			text := fmt.Sprintf("deck did not start %s for the skin of %s in the theme %s: %v", command, p.Name, theme, err)
			err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
				return store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(s.St.Now()), ProjectID: mp.ID, Text: text})
			})
			if err != nil {
				slog.Error("reskin: note the start that failed", "project", p.Name, "err", err)
			}
		}
	}
}
