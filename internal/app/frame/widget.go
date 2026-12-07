package frame

import (
	"context"
	"encoding/json"

	"deck2/internal/manifest"
	"deck2/internal/registry"
)

// widgetRole is the role of the models that make the look of a module's widget; the master's model without one.
const widgetRole = "widget"

// lookOf gives the button of a module's card that asks the master in the chat for the look of its widget, a skin, on
// the model of the role widget for the module, else for the workspace, else the master's.
func (s *Service) lookOf(ctx context.Context, workspace int64, deckWords map[string]string) func(project int64) *manifest.Press {
	as, _ := s.St.Q.ListAssignments(ctx, workspace)
	first := map[int64]string{}
	for _, a := range as {
		var models []string
		if a.Role == widgetRole && a.Command == "" && json.Unmarshal([]byte(a.Models), &models) == nil && len(models) > 0 {
			first[a.ProjectID.Int64] = models[0]
		}
	}
	return func(project int64) *manifest.Press {
		params := map[string]any{"text": manifest.Tr(deckWords, "Make the look of the widget of this module, a skin in the theme deck wears.")}
		m, ok := first[project]
		if !ok {
			m = first[0]
		}
		if m != "" {
			params["model"] = m
		}
		return &manifest.Press{Label: manifest.Tr(deckWords, "Deki makes its look"), Icon: "sparkles",
			Command: registry.Deck("chat_send"), Params: params, Chat: true}
	}
}
