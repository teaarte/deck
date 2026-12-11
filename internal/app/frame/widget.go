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

// lookOf gives the button of a module's card that asks the master in the chat to make its widget live, on the model
// of the role widget for the module, else for the workspace, else the master's.
func (s *Service) lookOf(ctx context.Context, workspace int64, deckWords map[string]string, named func(map[string]string, string) string) func(project int64) *manifest.Press {
	model := s.widgetModels(ctx, workspace)
	return func(project int64) *manifest.Press {
		params := map[string]any{"text": manifest.Tr(deckWords, "Make the widget of this module live from its data by the widgets skill: its blocks and a skin of how it lives, never the card's shell.")}
		if m := model(project); m != "" {
			params["model"] = m
		}
		return &manifest.Press{Label: named(deckWords, manifest.Tr(deckWords, "Deki makes its look")), Icon: "sparkles",
			Command: registry.Deck("chat_send"), Params: params, Chat: true}
	}
}

// skinRun is the master and its command that makes the look of the cards; ok is false while the master is paused or
// has none.
func (s *Service) skinRun(ctx context.Context, workspace int64) (db.Project, *manifest.Manifest, string, bool) {
	mp, err := access.Master(ctx, s.St.Q, workspace)
	if err != nil || mp.Paused == 1 {
		return mp, nil, "", false
	}
	mm, err := docs.Manifest(ctx, s.St.Q, mp)
	if err != nil {
		return mp, nil, "", false
	}
	command := mm.EventCommand(manifest.OnTheme)
	return mp, mm, command, mm.Command(command) != nil
}

// livened are the names of the modules not paused with data or commands to make a live widget from; when skinned,
// those whose widget has a block and a skin.
func (s *Service) livened(ctx context.Context, workspace int64, skinned bool) ([]string, error) {
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, workspace)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range ps {
		m, err := docs.Manifest(ctx, s.St.Q, p)
		if err != nil || p.Paused == 1 {
			continue
		}
		if skinned && (m.Widget == nil || len(m.Widget.Blocks) == 0) || !skinned && (p.Builtin == 1 || len(m.Collections) == 0 && len(m.Commands) == 0) {
			continue
		}
		if skinned {
			if skin, err := docs.CurrentText(ctx, s.St.Q, docs.ProjectScope(p), docs.KindDoc, docs.SkinName(m.Widget.Name)); err != nil || skin == "" {
				continue
			}
		}
		out = append(out, p.Name)
	}
	return out, nil
}

// refreshOf is the button of the desktop being arranged that starts one run of the master making the look of every
// card with data or commands as one set; nil without such a card. spec: SCR-026
func (s *Service) refreshOf(ctx context.Context, workspace int64, deckWords map[string]string) *manifest.Press {
	mp, _, command, ok := s.skinRun(ctx, workspace)
	if !ok {
		return nil
	}
	names, err := s.livened(ctx, workspace, false)
	if err != nil || len(names) == 0 {
		return nil
	}
	params := map[string]any{"projects": names}
	if m := s.widgetModels(ctx, workspace)(0); m != "" {
		params["model"] = m
	}
	return &manifest.Press{Label: manifest.Tr(deckWords, "Refresh all cards"), Icon: "sparkles", Command: mp.Name + "." + command,
		Params: params}
}

// Reskin starts the master's command on a revision of the worn theme once for every module's widget that has a skin,
// all in one run on the model of the role widget; the key of the theme and revision keeps it to one. spec: SCR-035
func (s *Service) Reskin(ctx context.Context, workspace int64, theme string, revision int64) {
	mp, mm, command, ok := s.skinRun(ctx, workspace)
	if !ok {
		return
	}
	names, err := s.livened(ctx, workspace, true)
	if err != nil {
		slog.Error("reskin: list the projects", "workspace", workspace, "err", err)
		return
	}
	if len(names) == 0 {
		return
	}
	key := fmt.Sprintf("skin:%s.%d", theme, revision)
	if _, err := s.St.Q.FindKeyedProcess(ctx, db.FindKeyedProcessParams{ProjectID: mp.ID, Command: command, RetryKey: key}); !errors.Is(err, sql.ErrNoRows) {
		return
	}
	in := map[string]any{"projects": names, "theme": theme, "revision": revision}
	if md := s.widgetModels(ctx, workspace)(0); md != "" {
		in["model"] = md
	}
	if _, err := s.Start(ctx, mp.ID, mm, command, in, process.Origin{Key: key}); err != nil {
		slog.Error("reskin: start the master", "workspace", workspace, "err", err)
		text := fmt.Sprintf("deck did not start %s for the look of the cards in the theme %s: %v", command, theme, err)
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(s.St.Now()), ProjectID: mp.ID, Text: text})
		})
		if err != nil {
			slog.Error("reskin: note the start that failed", "workspace", workspace, "err", err)
		}
	}
}
