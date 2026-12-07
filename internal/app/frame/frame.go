// Package frame holds the reads of deck's frame: the attention, the menu with its pulse, Today, the layout of the tiles
// and the list of commands.
package frame

import (
	"context"
	"slices"

	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Service reads the frame as the viewer through the registry and counts through the functions of the other services.
type Service struct {
	St       *store.Store
	Registry *registry.Registry
	// Call makes a call through the gateway, as Today reads deck's reads.
	Call func(ctx context.Context, call gateway.Call) (registry.Result, error)
	// Works looks up the model that does the work of a command; AgentWorks says some model may take an agent turn.
	Works      func(ctx context.Context, workspace int64, lang string) func(projectID int64, command string) provider.Work
	AgentWorks func(ctx context.Context, act registry.Actor) (bool, error)
	// Theme is the name of the theme the workspace wears.
	Theme func(ctx context.Context, workspace int64) string
	// Need is what a module needs of the machines: what no machine has, and the node off that alone has the rest.
	Need func(ctx context.Context, p db.Project, m *manifest.Manifest) (missing []string, waitsFor string)
	// Deck holds deck's screens of the menu and those it adds to every project; FormOf is the address of a command's
	// form; Lookup a command with the command of the manifest behind it.
	Deck   *manifest.Deck
	FormOf func(command, project string, m *manifest.Manifest) (string, []string)
	Lookup func(ctx context.Context, workspace int64, name string) (*registry.Command, *manifest.Command, error)
	// Start starts a command of a project, as a trigger does.
	Start func(ctx context.Context, projectID int64, m *manifest.Manifest, command string, input map[string]any, o process.Origin) (int64, error)
	// Topic is the chat topic a process of the master came from, 0 for none; Emit tells the clients of a show.
	Topic func(ctx context.Context, process int64) int64
	Emit  func(events.Event)

	shows shows
}

// Commands are the commands of the frame.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.attentionCommands(), s.menuCommands(), s.todayCommands(), s.layoutCommands(), s.commandsListCommands(),
		s.showCommands(), s.dockCommands())
}
