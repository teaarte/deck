package screens

import (
	"context"

	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Service draws deck's screens and forms: it reads as the viewer through the registry.
type Service struct {
	St       *store.Store
	Registry *registry.Registry
	// Deck is what deck declares: the reads its blocks make and the screens it ships.
	Deck *manifest.Deck
	// Call makes a call through the gateway, as a block reads its source.
	Call func(ctx context.Context, call gateway.Call) (registry.Result, error)
	// ScreenFailed and ScreenDrawn tell how a screen of a project drew, ScreenDrawn with the blocks that drew when it
	// read not all of them; File is a file a media block shows.
	ScreenFailed func(ctx context.Context, p db.Project, revision int64, name string, errs []string)
	ScreenDrawn  func(ctx context.Context, p db.Project, name string, good []string)
	File         func(ctx context.Context, p db.Project, ref any) (map[string]any, error)
}

// Commands are the commands of screens.
func (s *Service) Commands() []*registry.Command {
	return s.screenCommands()
}
